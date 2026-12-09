# CyberDitto control plane: the API and its migration tool in one small
# image, plus the Windows collector it hands to machines being scanned. Both binaries are static (CGO off); the attack catalog, the intent
# model and the SQL migrations are embedded, so the image needs no files
# beyond the binaries and CA roots. Runs as a non-root user.
#
#   docker build -f deploy/docker/api.Dockerfile -t cyberditto-api .
#
# The build context is the repository root (go.work spans the services).

FROM golang:1.26.11-trixie AS build
WORKDIR /src
COPY go.work ./
COPY services/api/go.mod services/api/go.sum ./services/api/
COPY services/collector/go.mod services/collector/go.sum* ./services/collector/
COPY services/lab/go.mod services/lab/go.sum* ./services/lab/
RUN cd services/api && go mod download
COPY services/ ./services/
RUN cd services/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/cyberditto-api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/cyberditto-migrate ./cmd/migrate \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/cyberditto-mcp ./cmd/mcp
# The Windows collector, served to the machines being scanned
# (GET /api/v1/collector/download). The API finds it next to its binary.
RUN cd services/collector  && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o /out/collector.exe ./cmd/collector

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 --home-dir /var/lib/cyberditto --create-home cyberditto \
 && install -d -o 10001 -g 10001 -m 0700 /var/lib/cyberditto/secrets
COPY --from=build /out/ /usr/local/bin/
USER 10001
WORKDIR /var/lib/cyberditto
ENV CD_API_ADDR=:8080 \
    CD_LAB_SIGNING_KEY_FILE=/var/lib/cyberditto/secrets/lab-signing.key
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=6 CMD curl -fs http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/cyberditto-api"]
