// Package qemulab is the real LabProvider: twins are QEMU/KVM virtual
// machines run by labd (services/lab), on Linux, in WSL2 or in the lab
// container on Windows/macOS hosts (docs/adr/0017-qemu-kvm-lab-provider.md).
//
// This adapter is where the control plane's job-signing key lives. labd
// only relays signed jobs; the twin agent verifies every one against this
// key. Only catalog tests that already passed preflight reach Execute, and
// Execute only accepts a twin id (§6.4 invariants 1 and 6).
package qemulab

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/fidelity"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// Timeouts for the slow parts of a real lab.
var (
	AgentBootTimeout = 15 * time.Minute
	pollInterval     = 5 * time.Second
)

type Provider struct {
	baseURL string
	token   string
	key     ed25519.PrivateKey
	http    *http.Client
	log     *slog.Logger
	now     func() time.Time
}

// TLSFiles configures TLS to labd: CA verifies labd's certificate (empty:
// the system roots), Cert and Key are this client's certificate for
// mutual TLS (empty: none).
type TLSFiles struct{ CA, Cert, Key string }

// New connects to labd at baseURL. The signing key is loaded from keyFile,
// or created there (0600) on first use.
func New(baseURL, token, keyFile string, log *slog.Logger) (*Provider, error) {
	return NewWithTLS(baseURL, token, keyFile, TLSFiles{}, log)
}

// NewWithTLS is New with TLS settings for a labd served over https.
func NewWithTLS(baseURL, token, keyFile string, tf TLSFiles, log *slog.Logger) (*Provider, error) {
	if len(token) < 32 || strings.Contains(token, "CHANGE_ME") {
		return nil, errors.New("qemulab: CD_LAB_TOKEN must be a random value of at least 32 characters")
	}
	if err := CheckLabURL(baseURL); err != nil {
		return nil, err
	}
	key, err := loadOrCreateKey(keyFile)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.HasPrefix(baseURL, "https://") {
		cfg := &tls.Config{MinVersion: tls.VersionTLS13}
		if tf.CA != "" {
			pem, err := os.ReadFile(tf.CA)
			if err != nil {
				return nil, fmt.Errorf("qemulab: read lab CA: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, errors.New("qemulab: the lab CA file has no certificates")
			}
			cfg.RootCAs = pool
		}
		if tf.Cert != "" {
			c, err := tls.LoadX509KeyPair(tf.Cert, tf.Key)
			if err != nil {
				return nil, fmt.Errorf("qemulab: load lab client certificate: %w", err)
			}
			cfg.Certificates = []tls.Certificate{c}
		}
		transport.TLSClientConfig = cfg
	}
	return &Provider{baseURL: strings.TrimRight(baseURL, "/"), token: token, key: key,
		http: &http.Client{Timeout: 25 * time.Minute, Transport: transport}, log: log, now: time.Now}, nil
}

// CheckLabURL refuses plain HTTP to a lab that could be across a public
// network: the lab token would travel in the clear. http:// is accepted
// only for loopback, private and CGNAT (Tailscale) addresses, and names
// that only resolve inside a private network (a bare container or service
// name, *.svc, *.cluster.local, *.internal, *.local, *.ts.net).
func CheckLabURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("qemulab: CD_LAB_URL %q is not a URL", raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
	default:
		return fmt.Errorf("qemulab: CD_LAB_URL must be http or https, got %q", u.Scheme)
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.IsLoopback() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
			return nil
		}
		return fmt.Errorf("qemulab: CD_LAB_URL %s is a public address over plain http; serve labd over https (LABD_TLS_CERT) or reach it through a private tunnel", raw)
	}
	if host == "localhost" || !strings.Contains(host, ".") {
		return nil
	}
	for _, suffix := range []string{".svc", ".cluster.local", ".internal", ".local", ".ts.net", ".localhost"} {
		if strings.HasSuffix(host, suffix) {
			return nil
		}
	}
	return fmt.Errorf("qemulab: CD_LAB_URL %s is a public name over plain http; serve labd over https (LABD_TLS_CERT) or reach it through a private tunnel", raw)
}

func loadOrCreateKey(path string) (ed25519.PrivateKey, error) {
	if raw, err := os.ReadFile(path); err == nil {
		blk, _ := pem.Decode(raw)
		if blk == nil || blk.Type != "CYBERDITTO LAB SIGNING KEY" || len(blk.Bytes) != ed25519.SeedSize {
			return nil, fmt.Errorf("qemulab: %s is not a lab signing key", path)
		}
		return ed25519.NewKeyFromSeed(blk.Bytes), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CYBERDITTO LAB SIGNING KEY", Bytes: priv.Seed()})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	return priv, nil
}

// PublicKey is what labd writes into each twin's agent config.
func (p *Provider) PublicKey() string {
	return base64.StdEncoding.EncodeToString(p.key.Public().(ed25519.PublicKey))
}

// ---- labd HTTP ---------------------------------------------------------

type labStatus struct {
	Running        bool `json:"running"`
	Sealed         bool `json:"sealed"`
	AgentConnected bool `json:"agent_connected"`
}

func (p *Provider) call(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		return fmt.Errorf("lab daemon unreachable: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return fmt.Errorf("lab daemon: %s", e.Error)
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// Health reports labd's view of the host (used by the doctor/status page).
func (p *Provider) Health(ctx context.Context) (map[string]any, error) {
	var h map[string]any
	err := p.call(ctx, http.MethodGet, "/v1/health", nil, &h)
	return h, err
}

func (p *Provider) status(ctx context.Context, id uuid.UUID) (labStatus, error) {
	var s labStatus
	err := p.call(ctx, http.MethodGet, "/v1/twins/"+id.String(), nil, &s)
	return s, err
}

// job signs and sends one job and returns the agent's result.
func (p *Provider) job(ctx context.Context, twinID uuid.UUID, kind protocol.Kind, payload any, timeout time.Duration) (protocol.Result, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return protocol.Result{}, err
		}
		raw = b
	}
	now := p.now().UTC()
	j := protocol.Job{ID: "job-" + uuid.NewString(), TwinID: twinID.String(), Kind: kind,
		IssuedAt: now, ExpiresAt: now.Add(protocol.MaxJobLifetime), Payload: raw}
	sj, err := protocol.Sign(p.key, j)
	if err != nil {
		return protocol.Result{}, err
	}
	var res protocol.Result
	err = p.call(ctx, http.MethodPost, "/v1/twins/"+twinID.String()+"/jobs",
		map[string]any{"job": sj, "job_id": j.ID, "timeout_secs": int(timeout.Seconds())}, &res)
	if err != nil {
		return res, err
	}
	if !res.OK {
		return res, fmt.Errorf("agent: %s", res.Error)
	}
	return res, nil
}

func (p *Provider) waitForAgent(ctx context.Context, id uuid.UUID, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		st, err := p.status(ctx, id)
		if err != nil {
			return err
		}
		if st.AgentConnected {
			return nil
		}
		if !st.Running {
			return errors.New("twin VM stopped before its agent connected")
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("twin agent did not connect within %s", limit)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

// ensureRunning boots a sealed twin if needed and waits for its agent.
func (p *Provider) ensureRunning(ctx context.Context, id uuid.UUID) error {
	st, err := p.status(ctx, id)
	if err != nil {
		return err
	}
	if !st.Running {
		if err := p.call(ctx, http.MethodPost, "/v1/twins/"+id.String()+"/start", nil, nil); err != nil {
			return err
		}
	}
	return p.waitForAgent(ctx, id, AgentBootTimeout)
}

func (p *Provider) collect(ctx context.Context, id uuid.UUID) (asset.Document, error) {
	// Up to 20 minutes: right after a boot Windows can keep both vCPUs busy
	// with one-off background work, and every PowerShell start is slow.
	// The agent stops a job 20 minutes after it was issued anyway.
	res, err := p.job(ctx, id, protocol.KindCollect, nil, 20*time.Minute)
	if err != nil {
		return asset.Document{}, err
	}
	return asset.ParseDocument(res.Data)
}

// applyBatch is how many settings go in one signed apply_config job: a
// full host can need thousands, and one job must finish in its timeout.
const applyBatch = 400

// applySettings applies settings in phase order (accounts before the
// rights that name them, and so on), in jobs of at most applyBatch. It
// returns how many Windows refused and a sample of why.
func (p *Provider) applySettings(ctx context.Context, id uuid.UUID, settings []protocol.Setting) (int, []string, error) {
	ordered := append([]protocol.Setting(nil), settings...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return protocol.OpPhase[ordered[i].Op] < protocol.OpPhase[ordered[j].Op]
	})
	failures, seen := 0, map[string]bool{}
	var samples []string
	for start := 0; start < len(ordered); start += applyBatch {
		chunk := ordered[start:min(start+applyBatch, len(ordered))]
		res, err := p.job(ctx, id, protocol.KindApplyConfig, protocol.ApplyConfig{Settings: chunk}, 15*time.Minute)
		if err != nil {
			return failures, samples, err
		}
		var ar protocol.ApplyResult
		_ = json.Unmarshal(res.Data, &ar)
		for i, r := range ar.Results {
			if r.OK {
				continue
			}
			failures++
			msg := r.Error
			if i < len(chunk) {
				msg = describeSetting(chunk[i]) + ": " + r.Error
			}
			if len(samples) < 50 && !seen[msg] {
				seen[msg] = true
				samples = append(samples, msg)
			}
		}
	}
	return failures, samples, nil
}

func describeSetting(s protocol.Setting) string {
	switch {
	case s.Path != "" && s.Name != "":
		return s.Op + " " + s.Path + `\` + s.Name
	case s.Path != "":
		return s.Op + " " + s.Path
	case s.Group != "":
		return s.Op + " " + s.Group + " " + s.Name
	}
	return s.Op + " " + s.Name
}

// ---- LabProvider -------------------------------------------------------

func (p *Provider) Build(ctx context.Context, spec ports.BuildSpec, step ports.StepFunc) {
	id := spec.TwinID
	vmCreated := false
	fail := func(msg string, err error) {
		p.log.Error("twin build failed", "twin", id, "stage", msg, "error", err)
		// Power the VM off so a failed twin doesn't hold a lab slot and its
		// memory; the disk stays until the twin is deleted.
		if vmCreated {
			sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
			if serr := p.call(sctx, http.MethodPost, "/v1/twins/"+id.String()+"/stop", nil, nil); serr != nil && !strings.Contains(serr.Error(), "unknown twin") {
				p.log.Warn("stopping the failed twin's VM failed", "twin", id, "error", serr)
			}
			cancel()
		}
		_ = step(ctx, twin.StateFailed, fmt.Sprintf("%s: %v", msg, err))
	}
	if len(spec.Snapshot.Fields) == 0 {
		fail("build refused", errors.New("the twin's source snapshot could not be read"))
		return
	}

	var created labStatus
	if err := p.call(ctx, http.MethodPost, "/v1/twins", map[string]string{"twin_id": id.String(), "job_public_key": p.PublicKey()}, &created); err != nil {
		fail("create VM", err)
		return
	}
	vmCreated = true
	if step(ctx, twin.StateImaging, "copy-on-write disk created from the golden image; VM booting on an isolated network") != nil {
		return
	}

	if err := p.waitForAgent(ctx, id, AgentBootTimeout); err != nil {
		fail("wait for agent", err)
		return
	}
	res, err := p.job(ctx, id, protocol.KindPing, nil, time.Minute)
	if err != nil {
		fail("agent ping", err)
		return
	}
	var info map[string]string
	_ = json.Unmarshal(res.Data, &info)
	if step(ctx, twin.StateProvisioning, fmt.Sprintf("twin agent %s online (Windows build %s); jobs are signed and verified", info["agent_version"], info["os_build"])) != nil {
		return
	}

	baseline, err := p.collect(ctx, id)
	if err != nil {
		fail("baseline collection", err)
		return
	}
	plan := fidelity.Plan(spec.Snapshot, baseline)
	failures, planErrs, err := p.applySettings(ctx, id, plan)
	if err != nil {
		fail("apply configuration", err)
		return
	}
	if step(ctx, twin.StateApplying, fmt.Sprintf("applied the source configuration: %d settings, %d refused by Windows", len(plan), failures)) != nil {
		return
	}

	after, err := p.collect(ctx, id)
	if err != nil {
		fail("verification collection", err)
		return
	}
	report := fidelity.Measure(spec.Snapshot, after)
	report.PlanSize, report.PlanFailures, report.PlanErrors = len(plan), failures, planErrs
	rawReport, _ := json.Marshal(report)
	if spec.ReportFidelity != nil {
		if err := spec.ReportFidelity(ctx, report.Score, rawReport); err != nil {
			fail("record fidelity", err)
			return
		}
	}
	msg := "fidelity could not be measured (nothing comparable was readable)"
	if report.Score != nil {
		msg = fmt.Sprintf("fidelity %.1f%%: %d of %d compared settings match the source; %d known gaps", *report.Score, report.Matched, report.Compared, len(report.Gaps))
	}
	if step(ctx, twin.StateVerifying, msg) != nil {
		return
	}

	if _, err := p.job(ctx, id, protocol.KindShutdown, nil, 2*time.Minute); err != nil {
		fail("shutdown for sealing", err)
		return
	}
	if err := p.call(ctx, http.MethodPost, "/v1/twins/"+id.String()+"/seal", nil, nil); err != nil {
		fail("seal clean snapshot", err)
		return
	}
	_ = step(ctx, twin.StateReady, "clean snapshot sealed; every run starts from it and reverts to it")
}

func (p *Provider) Start(ctx context.Context, id uuid.UUID) error {
	return p.call(ctx, http.MethodPost, "/v1/twins/"+id.String()+"/start", nil, nil)
}

func (p *Provider) Stop(ctx context.Context, id uuid.UUID) error {
	return p.call(ctx, http.MethodPost, "/v1/twins/"+id.String()+"/stop", nil, nil)
}

func (p *Provider) Destroy(ctx context.Context, id uuid.UUID) error {
	err := p.call(ctx, http.MethodDelete, "/v1/twins/"+id.String(), nil, nil)
	if err != nil && strings.Contains(err.Error(), "unknown twin") {
		return nil // already gone (e.g. labd restarted); nothing left to delete
	}
	return err
}

// Collect runs the collector inside the twin.
func (p *Provider) Collect(ctx context.Context, id uuid.UUID) (asset.Document, error) {
	return p.collect(ctx, id)
}

// ApplyFixes applies reviewed fix settings to the running twin.
func (p *Provider) ApplyFixes(ctx context.Context, id uuid.UUID, settings []protocol.Setting) (int, []string, error) {
	return p.applySettings(ctx, id, settings)
}

func (p *Provider) Revert(ctx context.Context, id uuid.UUID) error {
	return p.call(ctx, http.MethodPost, "/v1/twins/"+id.String()+"/revert", nil, nil)
}

// VerifyIsolation needs both halves to pass: labd confirms the VM's only
// network is the restricted one, and the agent inside confirms nothing
// outside answers.
func (p *Provider) VerifyIsolation(ctx context.Context, id uuid.UUID) (emulation.IsolationReport, error) {
	if err := p.ensureRunning(ctx, id); err != nil {
		return emulation.IsolationReport{Verified: false, Detail: "twin not reachable for the isolation probe: " + err.Error()}, nil
	}
	var static struct {
		Verified bool   `json:"verified"`
		Detail   string `json:"detail"`
	}
	if err := p.call(ctx, http.MethodGet, "/v1/twins/"+id.String()+"/isolation", nil, &static); err != nil {
		return emulation.IsolationReport{}, err
	}
	if !static.Verified {
		return emulation.IsolationReport{Verified: false, Detail: "VM network check failed: " + static.Detail}, nil
	}
	res, err := p.job(ctx, id, protocol.KindEgressProbe, nil, 2*time.Minute)
	if err != nil {
		return emulation.IsolationReport{Verified: false, Detail: "egress probe failed to run: " + err.Error()}, nil
	}
	var probe protocol.EgressProbeResult
	if err := json.Unmarshal(res.Data, &probe); err != nil {
		return emulation.IsolationReport{Verified: false, Detail: "egress probe returned no result"}, nil
	}
	if !probe.Isolated() {
		var reached []string
		for _, a := range probe.Attempts {
			if a.Reached {
				reached = append(reached, a.Target)
			}
		}
		return emulation.IsolationReport{Verified: false, Detail: "the twin reached: " + strings.Join(reached, ", ")}, nil
	}
	return emulation.IsolationReport{Verified: true, Detail: fmt.Sprintf("%s; in-twin egress probe: all %d targets unreachable", static.Detail, len(probe.Attempts))}, nil
}

func (p *Provider) Execute(ctx context.Context, id uuid.UUID, t emulation.Test) emulation.Execution {
	e := emulation.Execution{TestGUID: t.GUID, TechniqueID: t.TechniqueID, TestName: t.Name, RiskTier: t.RiskTier, StartedAt: p.now()}
	done := func(o emulation.Outcome, detail string) emulation.Execution {
		e.Outcome, e.Detail, e.FinishedAt = o, detail, p.now()
		return e
	}
	if ctx.Err() != nil {
		return done(emulation.OutcomeSkipped, "run stopped before this test started")
	}
	cmd, cleanup, err := emulation.ResolveCommand(t)
	if err != nil {
		return done(emulation.OutcomeError, err.Error())
	}
	if err := p.ensureRunning(ctx, id); err != nil {
		if ctx.Err() != nil {
			return done(emulation.OutcomeSkipped, "run stopped before this test started")
		}
		return done(emulation.OutcomeError, "twin not ready: "+err.Error())
	}
	timeout := emulation.MaxTestDuration
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < timeout {
		timeout = time.Until(dl)
	}
	secs := int(timeout.Seconds()) - 10 // leave room for cleanup and telemetry
	if secs < 10 {
		secs = 10
	}
	payload := protocol.RunTest{RunID: "exec-" + uuid.NewString()[:8], TestGUID: t.GUID, TechniqueID: t.TechniqueID,
		Executor: t.Executor, Command: cmd, Cleanup: cleanup, TimeoutSecs: secs}
	// The agent's own timeout bounds the test; this context only bounds
	// waiting for the relay, so an abort still collects the result.
	res, err := p.job(context.WithoutCancel(ctx), id, protocol.KindRunTest, payload, emulation.MaxTestDuration+2*time.Minute)
	if err != nil {
		return done(emulation.OutcomeError, "test could not be run: "+err.Error())
	}
	var r protocol.RunTestResult
	if err := json.Unmarshal(res.Data, &r); err != nil {
		return done(emulation.OutcomeError, "agent returned an unreadable result")
	}
	c, ev := emulation.Classify(payload, r)
	e.Evidence, _ = json.Marshal(ev)
	e.StartedAt = r.StartedAt
	out := done(c.Outcome, c.Reason)
	out.FinishedAt = r.FinishedAt
	return out
}
