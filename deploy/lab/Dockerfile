# CyberDitto lab runtime: QEMU/KVM + OVMF (Secure Boot) + swtpm, plus the
# lab daemon (labd). Twins run as QEMU processes inside this container, on a
# per-twin user-mode network with restrict=on: the guest has no route
# anywhere except one forwarded address that reaches labd's per-twin agent
# socket (docs/adr/0017-qemu-kvm-lab-provider.md, MASTER_PLAN §5.9).
#
# Needs /dev/kvm (`--device /dev/kvm`). On Windows hosts this works through
# Docker Desktop's WSL2 VM with nested virtualisation, which is how the lab
# runs on Windows 11 Home where Hyper-V is unavailable.

FROM golang:1.26.11-trixie AS build
WORKDIR /src
COPY services/lab/go.mod services/lab/go.sum* ./services/lab/
COPY services/collector/ ./services/collector/
COPY services/lab/ ./services/lab/
WORKDIR /src/services/lab
RUN CGO_ENABLED=0 go build -trimpath -o /out/labd ./cmd/labd \
 && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o /out/guest/agent.exe ./cmd/twin-agent
WORKDIR /src/services/collector
RUN CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o /out/guest/collector.exe ./cmd/collector

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      qemu-system-x86 qemu-utils ovmf swtpm swtpm-tools xorriso socat ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY deploy/lab/golden-build.sh /usr/local/bin/golden-build
COPY deploy/lab/unattend/ /opt/cyberditto/unattend/

FROM runtime
COPY --from=build /out/labd /usr/local/bin/labd
COPY --from=build /out/guest/ /opt/cyberditto/guest/
VOLUME /lab
# labd defaults to loopback; inside its container it must listen on the
# container interface, which compose publishes to the host's loopback only.
ENV LABD_ADDR=:7070
EXPOSE 7070
ENTRYPOINT ["/usr/local/bin/labd"]
