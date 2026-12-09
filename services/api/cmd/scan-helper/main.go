// Command scan-helper performs the console's "Scan this PC" when the
// CyberDitto API runs in a container or VM and so cannot open Windows'
// administrator prompt on this desktop. It runs on the PC as the signed-in
// user, asks the API for queued scans every couple of seconds, and for
// each one starts the collector through Windows' own elevation prompt:
// nothing is elevated, and nothing is read, unless the person at the PC
// clicks Yes. The collector only reads configuration (see its --help).
//
// It authenticates with CD_SCAN_HELPER_KEY and talks only to the server
// it was given, over https or to this machine over http.
//
//	scan-helper --server http://127.0.0.1:18080
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/localscan"
)

const poll = 2 * time.Second

func main() {
	server := flag.String("server", envOr("CD_HELPER_SERVER", "http://127.0.0.1:18080"), "the CyberDitto API this PC belongs to")
	collector := flag.String("collector", "", "the collector executable (default: next to this program)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	key := os.Getenv("CD_SCAN_HELPER_KEY")
	if len(key) < 32 {
		logger.Error("CD_SCAN_HELPER_KEY is not set (or too short)")
		os.Exit(2)
	}
	base, err := checkServer(*server)
	if err != nil {
		logger.Error("bad --server", "error", err)
		os.Exit(2)
	}
	dataDir := filepath.Join(envOr("LOCALAPPDATA", os.TempDir()), "CyberDitto")
	scanner := localscan.Scanner{CollectorPath: localscan.FindCollector(*collector), DataDir: dataDir}
	if ok, reason := scanner.Available(); !ok {
		logger.Error("cannot scan this PC", "reason", reason)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	h := &helper{base: base, key: key, scanner: scanner, client: &http.Client{Timeout: 30 * time.Second}, log: logger}
	logger.Info("waiting for scans", "server", base)
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		if err := h.once(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("scan helper", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// checkServer allows https anywhere and http only to this machine, since
// every request carries the helper's key.
func checkServer(s string) (string, error) {
	u, err := url.Parse(strings.TrimRight(s, "/"))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not a URL", s)
	}
	switch u.Scheme {
	case "https":
	case "http":
		host := u.Hostname()
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("plain http is allowed only to this machine; use https")
		}
	default:
		return "", fmt.Errorf("%q must be http(s)", s)
	}
	return u.String(), nil
}

type helper struct {
	base    string
	key     string
	scanner localscan.Scanner
	client  *http.Client
	log     *slog.Logger
}

func (h *helper) post(ctx context.Context, path string, body []byte, owner string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-CD-Helper-Key", h.key)
	req.Header.Set("Content-Type", "application/json")
	if owner != "" {
		req.Header.Set("X-CD-Scan-Owner", owner)
	}
	return h.client.Do(req)
}

// once asks for a queued scan and performs it.
func (h *helper) once(ctx context.Context) error {
	resp, err := h.post(ctx, "/api/v1/scan-helper/claim", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("claim: %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var c struct {
		ID    string `json:"id"`
		Owner string `json:"owner"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	h.log.Info("scanning this PC; approve the Windows prompt", "scan", c.ID)

	// The scan is not cut short by Ctrl+C: the person may be at the prompt.
	scanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), localscan.Timeout)
	defer cancel()
	data, err := h.scanner.Scan(scanCtx)
	if err != nil {
		h.log.Warn("scan failed", "scan", c.ID, "error", err)
		body, _ := json.Marshal(map[string]string{"error": err.Error()})
		r, perr := h.post(scanCtx, "/api/v1/scan-helper/scans/"+c.ID+"/fail", body, c.Owner)
		if perr != nil {
			return perr
		}
		r.Body.Close()
		return nil
	}
	r, err := h.post(scanCtx, "/api/v1/scan-helper/scans/"+c.ID+"/result", data, c.Owner)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 512))
		return fmt.Errorf("result: %s %s", r.Status, strings.TrimSpace(string(b)))
	}
	h.log.Info("scan sent", "scan", c.ID)
	return nil
}
