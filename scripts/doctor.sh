#!/usr/bin/env bash
# CyberDitto requirements check and setup for Linux, macOS and WSL.
# Same checks as scripts/doctor.ps1 (Windows):
#
#   scripts/doctor.sh                 check only
#   scripts/doctor.sh --fix           check and do the safe repo-local setup
#   scripts/doctor.sh --fix --lab [--accept-windows-evaluation]
#
# It never installs system packages or changes kernel/BIOS settings; it
# prints the command instead. Downloading the Windows evaluation ISO needs
# --accept-windows-evaluation (Microsoft's 90-day evaluation licence).
set -uo pipefail
cd "$(dirname "$0")/.."

FIX=0 LAB=0 ACCEPT=0 MODEL=${CD_AI_MODEL:-qwen3:4b-instruct-2507-q4_K_M}
for a in "$@"; do
	case "$a" in
	--fix) FIX=1 ;; --lab) LAB=1 ;; --accept-windows-evaluation) ACCEPT=1 ;;
	*) echo "unknown option $a" >&2; exit 2 ;;
	esac
done

fails=0 warns=0
g=$'\e[32m' y=$'\e[33m' r=$'\e[31m' c=$'\e[36m' d=$'\e[90m' n=$'\e[0m'
pass() { echo "  ${g}[ok]${n}   $1"; }
warn() { warns=$((warns + 1)); echo "  ${y}[warn]${n} $1"; [ -n "${2:-}" ] && echo "         ${d}-> $2${n}"; }
fail() { fails=$((fails + 1)); echo "  ${r}[fail]${n} $1"; [ -n "${2:-}" ] && echo "         ${d}-> $2${n}"; }
section() { echo; echo "${c}$1${n}"; }
has() { command -v "$1" >/dev/null 2>&1; }

section Host
os=$(uname -s)
if [ "$os" = Darwin ]; then
	ram=$(($(sysctl -n hw.memsize) / 1073741824)); cores=$(sysctl -n hw.ncpu)
else
	ram=$((($(awk '/MemTotal/{print $2}' /proc/meminfo) + 524288) / 1048576)); cores=$(nproc)
fi
free=$(df -Pk . | awk 'NR==2{print int($4/1048576)}')
pass "$os, $cores CPUs, ${ram} GB RAM, ${free} GB free here"
[ "$ram" -ge 16 ] && pass "RAM ${ram} GB" || { [ "$ram" -ge 8 ] && warn "RAM ${ram} GB: tight for a lab twin (needs 4 GB)" || fail "RAM ${ram} GB is below 8 GB"; }
[ "$free" -ge 40 ] && pass "disk ${free} GB free" || warn "disk ${free} GB free; the lab needs about 25 GB"
if [ "$os" = Darwin ]; then
	warn "macOS: real twins need KVM, which macOS does not have" "Run the lab on a Linux box (CD_LAB_URL) or use CD_LAB_PROVIDER=fake"
fi

section Tools
dockerOK=0
if has docker && docker info >/dev/null 2>&1; then dockerOK=1; pass "Docker $(docker version --format '{{.Server.Version}}')"
elif has docker; then fail "Docker installed but the daemon is not reachable" "start Docker / add yourself to the docker group"
else fail "Docker is not installed" "https://docs.docker.com/engine/install/"; fi
want=$(awk '/^go /{print $2}' services/api/go.mod)
if has go; then pass "Go $(go env GOVERSION) (module wants go$want; newer toolchains download automatically)"
else fail "Go is not installed" "https://go.dev/dl/ (go$want)"; fi
if has node; then
	nv=$(node --version | sed 's/v//; s/\..*//')
	[ "$nv" -ge 24 ] && pass "Node $(node --version)" || fail "Node $(node --version); need 24+" "https://nodejs.org/"
else fail "Node.js is not installed" "https://nodejs.org/ (24+)"; fi
has pnpm && pass "pnpm $(pnpm --version)" || has npx && pass "pnpm not on PATH; scripts use npx pnpm@$(sed -n 's/.*"pnpm@\([^"]*\)".*/\1/p' package.json)"
has task && pass "Task runner" || warn "Task (taskfile.dev) not installed; optional" "https://taskfile.dev/installation/"

section Repository
hooks=$(git config core.hooksPath || true)
case "$hooks" in
*.githooks) pass "commit-msg hook enabled" ;;
*) fail "commit hooks not enabled" "git config core.hooksPath .githooks"; [ $FIX = 1 ] && git config core.hooksPath .githooks && echo "         ${d}fixed${n}" ;;
esac
case "$(git config user.email || true)" in
*users.noreply.github.com) pass "commit identity is a GitHub no-reply address" ;;
*) warn "commits would use a personal email" "git config --local user.email <id>+<user>@users.noreply.github.com" ;;
esac
if [ ! -f .env ]; then
	if [ $FIX = 1 ]; then
		tok=$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 48)
		sed -e 's|^CD_DATABASE_URL=.*|CD_DATABASE_URL=postgres://cyberditto:dev_only_password_change_me@localhost:5432/cyberditto?sslmode=disable|' \
			-e 's|^CD_APP_DATABASE_URL=.*|CD_APP_DATABASE_URL=postgres://cyberditto_app:dev_only_app_password_change_me@localhost:5432/cyberditto?sslmode=disable|' \
			-e "s|^CD_LAB_TOKEN=.*|CD_LAB_TOKEN=$tok|" .env.example >.env
		chmod 600 .env
		pass ".env written with a fresh random lab token"
	else fail ".env is missing" "re-run with --fix"; fi
else
	grep -Eq '^CD_LAB_TOKEN=.{32,}' .env && pass ".env present with a lab token" || warn ".env has no CD_LAB_TOKEN (needed for the real lab)"
fi

section Ports
mport=$(sed -n 's/^CD_AI_HOST_PORT=\([0-9][0-9]*\).*/\1/p' .env 2>/dev/null); mport=${mport:-11434}
for p in 3000:console 8080:API 5432:Postgres 7070:labd ${mport:-11434}:model; do
	port=${p%%:*} what=${p#*:}
	if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then warn "$port in use ($what needs it; fine if it is ours)"; else pass "$port free ($what)"; fi
done

if [ $dockerOK = 1 ]; then
	section Database
	if docker ps --format '{{.Names}}' | grep -q '^cyberditto-dev-postgres'; then pass "Postgres running"
	elif [ $FIX = 1 ]; then
		docker compose -f deploy/compose/dev.yml up -d --wait postgres >/dev/null && pass "Postgres started"
		(cd services/api && CD_DATABASE_URL='postgres://cyberditto:dev_only_password_change_me@localhost:5432/cyberditto?sslmode=disable' go run ./cmd/migrate up) && pass "migrations applied"
	else fail "Postgres not running" "docker compose -f deploy/compose/dev.yml up -d postgres"; fi

	section "Lab (real twins)"
	if docker run --rm --device /dev/kvm debian:trixie-slim test -c /dev/kvm >/dev/null 2>&1; then pass "KVM available to containers"
	else fail "containers cannot use /dev/kvm" "enable VT-x/AMD-V; on Linux: sudo usermod -aG kvm \$USER (and the docker daemon needs access)"; fi
	if docker image inspect cyberditto-lab:dev >/dev/null 2>&1; then pass "lab image built"
	elif [ $FIX = 1 ] && [ $LAB = 1 ]; then docker compose -f deploy/compose/lab.yml build && pass "lab image built"
	else warn "lab image not built" "docker compose -f deploy/compose/lab.yml build"; fi
	if docker run --rm -v cyberditto-lab:/lab debian:trixie-slim test -f /lab/golden/.complete >/dev/null 2>&1; then pass "golden Windows image built"
	elif docker ps --no-trunc --format '{{.Command}}' | grep -q golden-build; then pass "golden image build in progress"
	elif docker run --rm -v cyberditto-lab:/lab debian:trixie-slim test -s /lab/iso/win11-ltsc-eval.iso >/dev/null 2>&1; then
		warn "ISO present, golden image not built" "docker run --rm --device /dev/kvm -v cyberditto-lab:/lab --entrypoint golden-build cyberditto-lab:dev"
	else
		warn "no Windows evaluation ISO in the lab volume" "https://www.microsoft.com/evalcenter/download-windows-11-enterprise (LTSC, 90-day evaluation)"
		if [ $FIX = 1 ] && [ $LAB = 1 ] && [ $ACCEPT = 1 ]; then
			docker run --rm -v cyberditto-lab:/lab curlimages/curl:8.11.1 -fL --retry 5 --create-dirs -o /lab/iso/win11-ltsc-eval.iso \
				'https://go.microsoft.com/fwlink/?linkid=2289029&clcid=0x409&culture=en-us&country=us' && pass "ISO downloaded"
		fi
	fi

	section "Ditto Copilot (local model)"
	if curl -fs "http://127.0.0.1:$mport/api/tags" 2>/dev/null | grep -q "\"$MODEL\""; then pass "local model server up with $MODEL"
	elif [ $FIX = 1 ]; then
		docker compose -f deploy/compose/dev.yml --env-file .env --profile ai up -d ollama >/dev/null && sleep 5 &&
			docker compose -f deploy/compose/dev.yml --env-file .env --profile ai exec ollama ollama pull "$MODEL" && pass "pulled $MODEL"
	else warn "local model not running; the Copilot uses template answers" "docker compose -f deploy/compose/dev.yml --env-file .env --profile ai up -d ollama"; fi
fi

echo
if [ $fails = 0 ]; then echo "${g}Ready: $warns warning(s).${n}"; exit 0; fi
echo "${r}$fails problem(s), $warns warning(s).${n}"; exit 1
