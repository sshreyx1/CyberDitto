//go:build linux

// Command labd is the CyberDitto lab daemon. It runs inside the lab
// container (deploy/lab/Dockerfile) next to QEMU/KVM; see docs/lab.md.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/labd"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	labDir := getenv("LABD_DIR", "/lab")
	token := strings.TrimSpace(os.Getenv("LABD_TOKEN"))
	if len(token) < 32 {
		log.Error("LABD_TOKEN must be set to a random value of at least 32 characters (shared with the control plane's CD_LAB_TOKEN)")
		os.Exit(1)
	}
	pki, err := labd.LoadOrCreatePKI(filepath.Join(labDir, "secrets"))
	if err != nil {
		log.Error("lab PKI", "error", err)
		os.Exit(1)
	}
	maxRunning, _ := strconv.Atoi(getenv("LABD_MAX_RUNNING", "1"))
	m := labd.NewManager(labd.Paths{
		Lab:      labDir,
		GuestDir: getenv("LABD_GUEST_DIR", "/opt/cyberditto/guest"),
		OVMFCode: getenv("LABD_OVMF_CODE", "/usr/share/OVMF/OVMF_CODE_4M.secboot.fd"),
	}, pki, maxRunning)
	if !m.GoldenReady() {
		log.Warn("golden image not built yet; twins cannot be created until `golden-build` finishes")
	}

	api := &labd.API{M: m, Token: token, Log: log}
	// Loopback unless told otherwise: the control API trusts its bearer
	// token, so it must not be reachable from a network by default. The
	// container images set LABD_ADDR=:7070 and publish it to loopback only.
	addr := getenv("LABD_ADDR", "127.0.0.1:7070")
	srv := &http.Server{Addr: addr, Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Info("labd listening", "addr", addr, "gateway_cert_sha256", pki.ServerSHA256)
	if err := srv.ListenAndServe(); err != nil {
		log.Error("labd exited", "error", err)
		os.Exit(1)
	}
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
