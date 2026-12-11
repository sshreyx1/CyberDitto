//go:build linux

// Command labd is the CyberDitto lab daemon. It runs inside the lab
// container (deploy/lab/Dockerfile) next to QEMU/KVM; see docs/lab.md.
package main

import (
	"crypto/tls"
	"crypto/x509"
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
	if len(token) < 32 || strings.Contains(token, "CHANGE_ME") {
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
	if ids, err := m.Reload(); err != nil {
		log.Error("reload twins", "error", err)
	} else if len(ids) > 0 {
		log.Info("twins reloaded", "count", len(ids))
	}
	if !m.GoldenReady() {
		log.Warn("golden image not built yet; twins cannot be created until `golden-build` finishes")
	}

	api := &labd.API{M: m, Token: token, Log: log, JobPublicKey: strings.TrimSpace(os.Getenv("LABD_JOB_PUBLIC_KEY"))}
	m.JobPublicKey = api.JobPublicKey
	// Loopback unless told otherwise: the control API trusts its bearer
	// token, so it must not be reachable from a network by default. The
	// container images set LABD_ADDR=:7070 and publish it to loopback only.
	addr := getenv("LABD_ADDR", "127.0.0.1:7070")
	srv := &http.Server{Addr: addr, Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second}

	// A lab on another machine than the control plane serves its control
	// API over TLS, and with LABD_TLS_CLIENT_CA only to clients holding a
	// certificate from that CA (mutual TLS).
	certFile, keyFile := os.Getenv("LABD_TLS_CERT"), os.Getenv("LABD_TLS_KEY")
	if certFile != "" {
		cfg := &tls.Config{MinVersion: tls.VersionTLS13}
		if caFile := os.Getenv("LABD_TLS_CLIENT_CA"); caFile != "" {
			pem, err := os.ReadFile(caFile)
			if err != nil {
				log.Error("read LABD_TLS_CLIENT_CA", "error", err)
				os.Exit(1)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				log.Error("LABD_TLS_CLIENT_CA has no certificates")
				os.Exit(1)
			}
			cfg.ClientCAs, cfg.ClientAuth = pool, tls.RequireAndVerifyClientCert
		}
		srv.TLSConfig = cfg
	}
	log.Info("labd listening", "addr", addr, "tls", certFile != "", "mutual_tls", srv.TLSConfig != nil && srv.TLSConfig.ClientCAs != nil,
		"pinned_job_key", api.JobPublicKey != "", "gateway_cert_sha256", pki.ServerSHA256)
	var err2 error
	if certFile != "" {
		err2 = srv.ListenAndServeTLS(certFile, keyFile)
	} else {
		err2 = srv.ListenAndServe()
	}
	if err := err2; err != nil {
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
