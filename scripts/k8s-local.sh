#!/usr/bin/env bash
# Runs CyberDitto on a local minikube cluster, with the real lab and the
# local model outside the cluster (docs/deploy.md, "Kubernetes and minikube").
#
#   scripts/k8s-local.sh up      build images, write secrets, deploy, open the console
#   scripts/k8s-local.sh open    start minikube if it stopped, (re)start the self-healing
#                                port-forward to https://cyberditto.localhost and the scan
#                                helper ("Scan this PC"); run it after a reboot
#   scripts/k8s-local.sh helper  (re)start only the scan helper
#   scripts/k8s-local.sh status  pods, jobs and the setup code
#   scripts/k8s-local.sh reset   wipe the cluster's data (fresh first-run setup)
#   scripts/k8s-local.sh down    remove CyberDitto from the cluster (keeps minikube)
#
# Needs: minikube started (minikube start --driver=docker --cni=cilium
# --addons=ingress,metrics-server), the lab running (deploy/compose/lab.yml),
# and optionally Ollama (deploy/compose/dev.yml --profile ai).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
NS=cyberditto
OVERLAY=deploy/k8s/overlays/minikube
SECRETS=deploy/k8s/base/secrets.env
LAB_IP=192.168.49.50
OLLAMA_IP=192.168.49.51
LAB_CONTAINER=cyberditto-lab-lab-1
OLLAMA_CONTAINER=cyberditto-dev-ollama-1

if command -v minikube >/dev/null 2>&1; then MK=minikube; else MK="/c/Program Files/Kubernetes/Minikube/minikube.exe"; fi
k() { "$MK" kubectl -- "$@"; }
PF_PID="${TMPDIR:-/tmp}/cyberditto-port-forward.pid"
PF_LOG="${TMPDIR:-/tmp}/cyberditto-port-forward.log"
# kill_saved FILE NAME: stops the process whose PID FILE saved, but only if
# it is still NAME. After a reboot the saved PID may belong to something
# else entirely (once, this very script), so a bare kill is unsafe.
kill_saved() {
  local pid
  [ -f "$1" ] || return 0
  pid="$(cat "$1")"
  if [ -n "$pid" ] && ps -p "$pid" 2>/dev/null | grep -qi -- "$2"; then kill "$pid" 2>/dev/null || true; fi
  rm -f "$1"
}
# forward NAME ARGS...: keeps one kubectl port-forward up. A port-forward
# ends whenever its pod restarts or the cluster stops (a Docker restart
# does both), which took https://cyberditto.localhost down in the middle of
# a twin build; this loop starts it again until stop_forward retires it.
# Each loop runs while the generation file still holds its own id, so a
# retired loop can never race a new one for the port.
forward() {
  local name=$1 gen
  shift
  gen="$(date +%s%N)-$RANDOM"
  echo "$gen" > "$PF_PID.$name.gen"
  nohup bash -c '
    gen=$1 genfile=$2 child=$3 mk=$4; shift 4
    while [ "$(cat "$genfile" 2>/dev/null)" = "$gen" ]; do
      "$mk" kubectl -- "$@" & echo $! > "$child"; wait $!
      sleep 2
    done' _ "$gen" "$PF_PID.$name.gen" "$PF_PID.$name" "$MK" "$@" >"$PF_LOG.$name" 2>&1 &
}
stop_forward() {
  local name
  for name in web scan; do
    rm -f "$PF_PID.$name.gen"
    kill_saved "$PF_PID.$name" minikube
  done
  kill_saved "$PF_PID" minikube # the layout before the keep-alive loop
}
# ensure_cluster: minikube stops when Docker restarts; start it again.
ensure_cluster() {
  if ! "$MK" status --format '{{.APIServer}}' 2>/dev/null | grep -q Running; then
    say "Cluster: minikube is stopped, starting it"
    "$MK" start
  fi
}
say() { printf '\n== %s\n' "$*"; }
rand() { openssl rand -hex 24; }

env_value() { # reads one key from .env without exporting the rest
  [ -f .env ] || return 0
  grep -E "^$1=" .env | tail -1 | cut -d= -f2- | sed -e 's/[[:space:]]*#.*$//' -e 's/^"//' -e 's/"$//'
}

ensure_signing_key() {
  local key=.secrets/lab-signing.key
  if [ ! -f "$key" ]; then
    mkdir -p .secrets
    { echo "-----BEGIN CYBERDITTO LAB SIGNING KEY-----"; openssl rand 32 | base64; echo "-----END CYBERDITTO LAB SIGNING KEY-----"; } > "$key"
    chmod 600 "$key"
  fi
  cp "$key" "$OVERLAY/lab-signing.key"
}

public_key() { # base64 Ed25519 public key of the PEM-wrapped seed
  local seed_hex
  seed_hex=$(sed -n '2p' .secrets/lab-signing.key | base64 -d | od -An -tx1 | tr -d ' \n')
  printf '302e020100300506032b657004220420%s' "$seed_hex" | xxd -r -p |
    openssl pkey -inform DER -pubout -outform DER | tail -c 32 | base64
}

ensure_secrets() {
  # A copy of secrets.env.example is not secrets: replace it.
  if [ -f "$SECRETS" ] && grep -q CHANGE_ME "$SECRETS"; then
    echo "  $SECRETS still has CHANGE_ME placeholders; generating real values"
    rm -f "$SECRETS"
  fi
  if [ ! -f "$SECRETS" ]; then
    local admin app token lab
    admin=$(rand); app=$(rand); token=$(rand)
    lab=$(env_value CD_LAB_TOKEN)
    [ -n "$lab" ] || { echo "CD_LAB_TOKEN is not set in .env (scripts/doctor -Fix sets it)"; exit 1; }
    cat > "$SECRETS" <<EOF
CD_DB_ADMIN_PASSWORD=$admin
CD_APP_DB_PASSWORD=$app
CD_DATABASE_URL=postgres://cyberditto:$admin@postgres:5432/cyberditto?sslmode=disable
CD_APP_DATABASE_URL=postgres://cyberditto_app:$app@postgres:5432/cyberditto?sslmode=disable
CD_SETUP_TOKEN=$token
CD_LAB_TOKEN=$lab
EOF
    chmod 600 "$SECRETS"
  fi
  # Added later: the key the scan helper on this PC uses.
  grep -q '^CD_SCAN_HELPER_KEY=' "$SECRETS" || echo "CD_SCAN_HELPER_KEY=$(rand)" >> "$SECRETS"
  # And the snapshot encryption key (docs/adr/0021).
  grep -q '^CD_SNAPSHOT_KEYS=' "$SECRETS" || echo "CD_SNAPSHOT_KEYS=k1:$(openssl rand -base64 32)" >> "$SECRETS"
}

on_windows() { case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) return 0 ;; *) return 1 ;; esac; }
HELPER_PID="${TMPDIR:-/tmp}/cyberditto-scan-helper.pid"
HELPER_LOG="${TMPDIR:-/tmp}/cyberditto-scan-helper.log"

stop_helper() { kill_saved "$HELPER_PID" scan-helper; }

# "Scan this PC" with the API in the cluster: the helper runs here as you,
# asks the API (over the loopback port-forward) for queued scans, and
# starts the read-only collector through Windows' approval prompt.
start_helper() {
  on_windows || { echo "  (not on Windows: no scan helper; add machines with the collector command)"; return 0; }
  say "Scan helper"
  stop_helper
  (cd services/api && GOOS=windows go build -trimpath -o ../../bin/scan-helper.exe ./cmd/scan-helper)
  (cd services/collector && GOOS=windows go build -trimpath -o ../../bin/collector.exe ./cmd/collector)
  CD_SCAN_HELPER_KEY="$(grep '^CD_SCAN_HELPER_KEY=' "$SECRETS" | cut -d= -f2)"     nohup bin/scan-helper.exe --server http://127.0.0.1:18080 >"$HELPER_LOG" 2>&1 &
  echo $! > "$HELPER_PID"
  echo "  running: the console's \"Scan this PC\" now works in one click (log: $HELPER_LOG)"
}

attach() { # container ip
  local c=$1 ip=$2
  docker inspect "$c" >/dev/null 2>&1 || { echo "  $c is not running; skipped"; return 0; }
  if docker inspect "$c" --format '{{range $n, $_ := .NetworkSettings.Networks}}{{$n}} {{end}}' | grep -qw minikube; then
    echo "  $c already on minikube's network"
  else
    docker network connect --ip "$ip" minikube "$c" && echo "  $c attached at $ip"
  fi
}

# build_lab rebuilds the lab image (labd, and the agent and collector
# every twin copies from its guest-tools CD at boot). wire_lab then
# recreates the container only if the image or its key changed; labd
# reloads sealed twins from the lab volume, so existing twins survive.
build_lab() {
  say "Lab: build the lab image (labd, twin agent, collector)"
  docker compose -f deploy/compose/lab.yml --env-file .env build
}

wire_lab() {
  say "Lab: pin the control plane's job key, attach lab and model to the cluster network"
  local pub
  pub=$(public_key)
  CD_LAB_JOB_PUBLIC_KEY="$pub" docker compose -f deploy/compose/lab.yml --env-file .env up -d
  attach "$LAB_CONTAINER" "$LAB_IP"
  attach "$OLLAMA_CONTAINER" "$OLLAMA_IP"
}

# Cilium on this WSL2 node detects no egress device and so installs no
# masquerade rule: pod packets would reach the lab with a pod address it
# cannot reply to. SNAT exactly pod -> lab and pod -> model, nothing else.
# The rule lives in the minikube node and is lost when it restarts, so
# `up` and `open` both re-check it.
snat_external() {
  local ip
  for ip in "$LAB_IP" "$OLLAMA_IP"; do
    "$MK" ssh -- "sudo iptables-legacy -t nat -C POSTROUTING -s 10.244.0.0/16 -d $ip/32 -j MASQUERADE 2>/dev/null || sudo iptables-legacy -t nat -I POSTROUTING -s 10.244.0.0/16 -d $ip/32 -j MASQUERADE"
  done
}

build_images() {
  say "Images: build and load into minikube"
  docker build -q -t cyberditto-api:dev -f deploy/docker/api.Dockerfile . >/dev/null
  docker build -q -t cyberditto-web:dev -f deploy/docker/web.Dockerfile . >/dev/null
  "$MK" image load cyberditto-api:dev cyberditto-web:dev --overwrite=true
}

deploy() {
  say "Deploy"
  k delete job cyberditto-migrate -n "$NS" --ignore-not-found >/dev/null 2>&1 || true
  k apply -k "$OVERLAY"
  k -n "$NS" wait --for=condition=complete job/cyberditto-migrate --timeout=300s
  k -n "$NS" rollout restart deployment api worker web >/dev/null
  for d in api worker web; do k -n "$NS" rollout status "deployment/$d" --timeout=300s; done
}

open_console() {
  say "Console"
  stop_forward
  forward web -n ingress-nginx port-forward svc/ingress-nginx-controller 443:443
  # "Scan this PC" uploads here: the API on loopback only (CD_THIS_PC_URL).
  forward scan -n "$NS" port-forward --address 127.0.0.1 svc/api 18080:8080
  sleep 3
  echo "  https://cyberditto.localhost  (self-signed certificate: accept it once)"
  echo "  http://127.0.0.1:18080        (this PC only: where \"Scan this PC\" uploads)"
}

status() {
  k -n "$NS" get pods -o wide
  echo
  echo "Setup code (first account only): $(grep '^CD_SETUP_TOKEN=' "$SECRETS" | cut -d= -f2)"
}

case "${1:-up}" in
  up)
    ensure_cluster; ensure_signing_key; ensure_secrets; build_lab; wire_lab; snat_external; build_images; deploy; open_console; start_helper; status ;;
  open) ensure_cluster; ensure_secrets; wire_lab; snat_external; open_console; start_helper ;;
  helper) ensure_secrets; start_helper ;;
  status) status ;;
  reset)
    say "Reset: delete the database and start fresh"
    k -n "$NS" delete statefulset postgres --wait=true
    k -n "$NS" delete pvc data-postgres-0 --wait=true
    deploy; status ;;
  down)
    stop_helper; stop_forward
    k delete -k "$OVERLAY" --ignore-not-found
    docker network disconnect minikube "$LAB_CONTAINER" 2>/dev/null || true
    docker network disconnect minikube "$OLLAMA_CONTAINER" 2>/dev/null || true ;;
  *) echo "usage: $0 up|open|helper|status|reset|down"; exit 2 ;;
esac
