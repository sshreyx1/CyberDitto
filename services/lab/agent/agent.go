// Package agent is the twin agent's logic (MASTER_PLAN §5.11): it pulls
// signed jobs from labd's per-twin gateway, verifies each one against the
// control plane's public key, executes only the allow-listed job kinds, and
// posts the result back. It never listens on a port.
//
// The Windows-specific work (processes, reg.exe, event logs) goes through
// the System interface so this package's decisions are unit-testable on
// any OS; cmd/twin-agent wires the real Windows implementation.
package agent

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// Version is reported by ping.
const Version = "0.1.0"

// Config is agent.json, written per twin by labd onto the guest-tools CD.
type Config struct {
	TwinID string `json:"twin_id"`
	// GatewayURL is the only address the twin can reach: a QEMU guestfwd
	// that ends at labd's socket for this twin.
	GatewayURL string `json:"gateway_url"`
	// ServerCertSHA256 pins labd's gateway certificate (hex of the DER).
	ServerCertSHA256 string `json:"server_cert_sha256"`
	ClientCertPEM    string `json:"client_cert_pem"`
	ClientKeyPEM     string `json:"client_key_pem"`
	// JobPublicKey is the control plane's Ed25519 key (base64).
	JobPublicKey  string `json:"job_public_key"`
	CollectorPath string `json:"collector_path"`
	WorkDir       string `json:"work_dir"`
}

func LoadConfig(path string) (Config, error) {
	var c Config
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, err
	}
	if c.TwinID == "" || c.GatewayURL == "" || c.ServerCertSHA256 == "" || c.JobPublicKey == "" {
		return c, errors.New("agent: config is missing twin_id, gateway_url, server_cert_sha256 or job_public_key")
	}
	return c, nil
}

// Agent is one running twin agent.
type Agent struct {
	cfg    Config
	pub    ed25519.PublicKey
	sys    System
	client *http.Client
	now    func() time.Time
	log    *slog.Logger

	mu   sync.Mutex
	seen map[string]time.Time // job id -> expiry, for replay protection
}

func New(cfg Config, sys System, log *slog.Logger) (*Agent, error) {
	pub, err := base64.StdEncoding.DecodeString(cfg.JobPublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("agent: job_public_key is not a base64 Ed25519 public key")
	}
	client, err := gatewayClient(cfg)
	if err != nil {
		return nil, err
	}
	return &Agent{cfg: cfg, pub: pub, sys: sys, client: client, now: time.Now, log: log, seen: map[string]time.Time{}}, nil
}

// gatewayClient presents the twin's client certificate and accepts only
// the pinned gateway certificate (no CA, no hostname: the pin is the trust).
func gatewayClient(cfg Config) (*http.Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS13}
	if cfg.ClientCertPEM != "" {
		cert, err := tls.X509KeyPair([]byte(cfg.ClientCertPEM), []byte(cfg.ClientKeyPEM))
		if err != nil {
			return nil, fmt.Errorf("agent: client certificate: %w", err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}
	want := strings.ToLower(cfg.ServerCertSHA256)
	tlsCfg.InsecureSkipVerify = true // replaced by the pin check below
	tlsCfg.VerifyPeerCertificate = func(raw [][]byte, _ [][]*x509.Certificate) error {
		if len(raw) == 0 {
			return errors.New("agent: gateway presented no certificate")
		}
		sum := sha256.Sum256(raw[0])
		if hex.EncodeToString(sum[:]) != want {
			return errors.New("agent: gateway certificate does not match the pin")
		}
		return nil
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg}, Timeout: 40 * time.Second}, nil
}

// Run polls for jobs until ctx ends, backing off on errors.
func (a *Agent) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		sj, ok, err := a.next(ctx)
		if err != nil {
			a.log.Warn("poll failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		if !ok {
			continue
		}
		res := a.Handle(ctx, sj)
		if err := a.post(ctx, res); err != nil {
			a.log.Warn("post result failed", "job", res.JobID, "error", err)
		}
	}
}

func (a *Agent) next(ctx context.Context) (protocol.SignedJob, bool, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.GatewayURL+"/agent/v1/next", nil)
	resp, err := a.client.Do(req)
	if err != nil {
		return protocol.SignedJob{}, false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return protocol.SignedJob{}, false, nil
	case http.StatusOK:
		var sj protocol.SignedJob
		err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&sj)
		return sj, err == nil, err
	default:
		return protocol.SignedJob{}, false, fmt.Errorf("gateway returned %s", resp.Status)
	}
}

func (a *Agent) post(ctx context.Context, res protocol.Result) error {
	body, _ := json.Marshal(res)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.GatewayURL+"/agent/v1/result", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("gateway returned %s", resp.Status)
	}
	return nil
}

// Handle verifies and executes one job. Every refusal is reported back as
// a failed result naming the reason, so the control plane can show it.
func (a *Agent) Handle(ctx context.Context, sj protocol.SignedJob) protocol.Result {
	job, err := protocol.Verify(a.pub, a.cfg.TwinID, sj, a.now())
	if err != nil {
		return protocol.Result{JobID: unverifiedID(sj), OK: false, Error: "refused: " + err.Error()}
	}
	if !a.markSeen(job) {
		return protocol.Result{JobID: job.ID, OK: false, Error: "refused: job already executed (replay)"}
	}
	a.log.Info("executing job", "id", job.ID, "kind", job.Kind)

	// No job outlives the control plane's interest in it: one stuck past
	// its expiry plus one more lifetime is stopped, so it can't block
	// every job after it (the agent runs them one at a time).
	jctx, cancel := context.WithDeadline(ctx, job.ExpiresAt.Add(protocol.MaxJobLifetime))
	defer cancel()
	data, err := a.execute(jctx, job)
	if err != nil {
		return protocol.Result{JobID: job.ID, OK: false, Error: err.Error(), Data: data}
	}
	return protocol.Result{JobID: job.ID, OK: true, Data: data}
}

// unverifiedID extracts a job id for correlating a refusal; it is never
// used for anything else.
func unverifiedID(sj protocol.SignedJob) string {
	raw, err := base64.StdEncoding.DecodeString(sj.Body)
	if err != nil {
		return ""
	}
	var j struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &j)
	if len(j.ID) > 64 {
		return ""
	}
	return j.ID
}

func (a *Agent) markSeen(j protocol.Job) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for id, exp := range a.seen {
		if now.After(exp.Add(2 * time.Minute)) {
			delete(a.seen, id)
		}
	}
	if _, dup := a.seen[j.ID]; dup {
		return false
	}
	a.seen[j.ID] = j.ExpiresAt
	return true
}

func (a *Agent) execute(ctx context.Context, j protocol.Job) (json.RawMessage, error) {
	switch j.Kind {
	case protocol.KindPing:
		return marshal(a.sys.Info(ctx))
	case protocol.KindCollect:
		return a.sys.Collect(ctx, a.cfg.CollectorPath)
	case protocol.KindApplyConfig:
		p, err := protocol.DecodePayload[protocol.ApplyConfig](j)
		if err != nil {
			return nil, err
		}
		res := a.apply(ctx, p.Settings)
		if err := a.sys.ProtectLab(ctx); err != nil && a.log != nil {
			a.log.Warn("lab protection", "error", err)
		}
		// Partial application is reported, not hidden; fidelity
		// measurement afterwards shows exactly what differs.
		return marshal(res)
	case protocol.KindRunTest:
		p, err := protocol.DecodePayload[protocol.RunTest](j)
		if err != nil {
			return nil, err
		}
		return marshal(RunTest(ctx, a.sys, a.cfg.WorkDir, p, a.now))
	case protocol.KindEgressProbe:
		return marshal(a.sys.EgressProbe(ctx, protocol.EgressTargets))
	case protocol.KindShutdown:
		go func() {
			time.Sleep(3 * time.Second)
			_ = a.sys.Shutdown(context.Background())
		}()
		return marshal(map[string]string{"status": "shutting down"})
	}
	return nil, fmt.Errorf("unsupported job kind %q", j.Kind)
}

// apply runs settings phase by phase (accounts before rights, rights
// before services and so on); inside a phase, single settings run one by
// one and batch ops run once per op. Results keep the original order.
func (a *Agent) apply(ctx context.Context, settings []protocol.Setting) protocol.ApplyResult {
	results := make([]protocol.SettingResult, len(settings))
	order := make([]int, len(settings))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(x, y int) bool {
		return protocol.OpPhase[settings[order[x]].Op] < protocol.OpPhase[settings[order[y]].Op]
	})
	set := func(i int, err error) {
		if err != nil {
			results[i] = protocol.SettingResult{OK: false, Error: err.Error()}
		} else {
			results[i] = protocol.SettingResult{OK: true}
		}
	}
	for k := 0; k < len(order); {
		op := settings[order[k]].Op
		if !BatchOps[op] {
			set(order[k], a.sys.Apply(ctx, settings[order[k]]))
			k++
			continue
		}
		var idx []int
		var group []protocol.Setting
		for ; k < len(order) && settings[order[k]].Op == op; k++ {
			idx = append(idx, order[k])
			group = append(group, settings[order[k]])
		}
		errs := a.sys.ApplyBatch(ctx, op, group)
		for j, i := range idx {
			var err error
			if j < len(errs) {
				err = errs[j]
			} else {
				err = fmt.Errorf("%s: no result", op)
			}
			set(i, err)
		}
	}
	return protocol.ApplyResult{Results: results}
}

func marshal(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	return b, err
}

// CollectBudget is how long the collector may take inside a job with
// ctx's deadline: up to 15 minutes, ending 2 minutes before the deadline
// so the snapshot (partial if Windows is slow, say just after a boot)
// still reaches the control plane before it stops waiting. Never below
// one minute.
func CollectBudget(ctx context.Context, now time.Time) time.Duration {
	budget := 15 * time.Minute
	if dl, ok := ctx.Deadline(); ok {
		budget = min(budget, dl.Sub(now)-2*time.Minute)
	}
	return max(budget, time.Minute)
}
