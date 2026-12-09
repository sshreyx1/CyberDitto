package qemulab

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/fidelity"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	"github.com/sshreyx1/cyberditto/services/lab/agent"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// guest is a fake Windows guest behind a real agent.Agent: the agent's
// signature checks, replay protection and dispatch all run for real.
type guest struct {
	mu        sync.Mutex
	collects  []json.RawMessage
	applied   []protocol.Setting
	execs     int
	reachable bool
	stderr    string
	defender  []protocol.EventRecord
}

func (g *guest) Info(context.Context) map[string]string {
	return map[string]string{"agent_version": "test", "os_build": "26100"}
}
func (g *guest) Collect(context.Context, string) (json.RawMessage, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d := g.collects[0]
	if len(g.collects) > 1 {
		g.collects = g.collects[1:]
	}
	return d, nil
}
func (g *guest) Apply(_ context.Context, s protocol.Setting) error {
	g.applied = append(g.applied, s)
	return nil
}
func (g *guest) ApplyBatch(_ context.Context, _ string, settings []protocol.Setting) []error {
	g.applied = append(g.applied, settings...)
	return make([]error, len(settings))
}
func (g *guest) ProtectLab(context.Context) error { return nil }
func (g *guest) Exec(context.Context, string, string, time.Duration) (int, string, string, bool, error) {
	g.execs++
	if g.stderr != "" {
		return 1, "", g.stderr, false, nil
	}
	return 0, "ok", "", false, nil
}
func (g *guest) WriteScript(string, string, string) error { return nil }
func (g *guest) RemoveFile(string)                        {}
func (g *guest) Telemetry(_ context.Context, s, e time.Time, _ string) protocol.Telemetry {
	return protocol.Telemetry{WindowStart: s, WindowEnd: e, DefenderEvents: g.defender}
}
func (g *guest) EgressProbe(context.Context, []string) protocol.EgressProbeResult {
	return protocol.EgressProbeResult{Attempts: []protocol.EgressAttempt{{Target: "1.1.1.1:443", Reached: g.reachable}}}
}
func (g *guest) Shutdown(context.Context) error { return nil }

type fakeLabd struct {
	t       *testing.T
	token   string
	twinID  uuid.UUID
	g       *guest
	agent   *agent.Agent
	running bool
	sealed  bool
	calls   []string
	netOK   bool
}

func (f *fakeLabd) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	id := f.twinID.String()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/twins":
		var req struct {
			TwinID       string `json:"twin_id"`
			JobPublicKey string `json:"job_public_key"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		a, err := agent.New(agent.Config{TwinID: req.TwinID, GatewayURL: "https://unused", ServerCertSHA256: "00", JobPublicKey: req.JobPublicKey},
			f.g, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			f.t.Fatal(err)
		}
		f.agent, f.running = a, true
		json.NewEncoder(w).Encode(map[string]bool{"running": true})
	case r.URL.Path == "/v1/twins/"+id && r.Method == http.MethodGet:
		json.NewEncoder(w).Encode(map[string]bool{"running": f.running, "sealed": f.sealed, "agent_connected": f.running})
	case r.URL.Path == "/v1/twins/"+id+"/jobs":
		var req struct {
			Job protocol.SignedJob `json:"job"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res := f.agent.Handle(r.Context(), req.Job)
		json.NewEncoder(w).Encode(res)
	case r.URL.Path == "/v1/twins/"+id+"/seal":
		f.running, f.sealed = false, true
		w.Write([]byte(`{}`))
	case r.URL.Path == "/v1/twins/"+id+"/start", r.URL.Path == "/v1/twins/"+id+"/revert":
		f.running = true
		w.Write([]byte(`{}`))
	case r.URL.Path == "/v1/twins/"+id+"/isolation":
		json.NewEncoder(w).Encode(map[string]any{"verified": f.netOK, "detail": "restricted"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func fixture(t *testing.T, name string) (asset.Document, json.RawMessage) {
	raw, err := os.ReadFile("../../domain/compliance/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := asset.ParseDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	return doc, raw
}

func setup(t *testing.T) (*Provider, *fakeLabd) {
	t.Helper()
	pollInterval = 10 * time.Millisecond
	token := strings.Repeat("t", 40)
	f := &fakeLabd{t: t, token: token, twinID: uuid.New(), g: &guest{}, netOK: true}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p, err := New(srv.URL, token, filepath.Join(t.TempDir(), "lab-signing.key"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return p, f
}

func TestBuildAppliesConfigMeasuresFidelityAndSeals(t *testing.T) {
	p, f := setup(t)
	weak, weakRaw := fixture(t, "weak.json")
	_, hardRaw := fixture(t, "hardened.json")
	// Baseline collection is the hardened fixture; after apply, the twin
	// "re-collects" as the weak source (as if every setting took effect).
	f.g.collects = []json.RawMessage{hardRaw, weakRaw}

	var states []twin.State
	var gotScore *float64
	var gotReport fidelity.Report
	p.Build(context.Background(), ports.BuildSpec{
		TwinID: f.twinID, Snapshot: weak,
		ReportFidelity: func(_ context.Context, score *float64, report json.RawMessage) error {
			gotScore = score
			return json.Unmarshal(report, &gotReport)
		},
	}, func(_ context.Context, s twin.State, _ string) error {
		states = append(states, s)
		return nil
	})

	want := []twin.State{twin.StateImaging, twin.StateProvisioning, twin.StateApplying, twin.StateVerifying, twin.StateReady}
	if len(states) != len(want) {
		t.Fatalf("states = %v, want %v (calls %v)", states, want, f.calls)
	}
	for i := range want {
		if states[i] != want[i] {
			t.Fatalf("states = %v, want %v", states, want)
		}
	}
	if len(f.g.applied) == 0 || gotReport.PlanSize != len(f.g.applied) {
		t.Fatalf("applied %d settings, report says %d", len(f.g.applied), gotReport.PlanSize)
	}
	if gotScore == nil || *gotScore != 100 {
		t.Fatalf("score = %v", gotScore)
	}
	if !f.sealed {
		t.Fatal("twin was not sealed")
	}
}

func TestBuildRefusesWithoutSnapshot(t *testing.T) {
	p, f := setup(t)
	var last twin.State
	p.Build(context.Background(), ports.BuildSpec{TwinID: f.twinID}, func(_ context.Context, s twin.State, _ string) error {
		last = s
		return nil
	})
	if last != twin.StateFailed || len(f.calls) != 0 {
		t.Fatalf("last = %s, labd calls = %v", last, f.calls)
	}
}

// A build that fails once its VM exists powers the VM off, so a failed
// twin holds no lab slot.
func TestBuildFailureStopsTheVM(t *testing.T) {
	p, f := setup(t)
	weak, _ := fixture(t, "weak.json")
	f.g.collects = []json.RawMessage{json.RawMessage(`not a snapshot`)}
	var last twin.State
	p.Build(context.Background(), ports.BuildSpec{TwinID: f.twinID, Snapshot: weak},
		func(_ context.Context, s twin.State, _ string) error { last = s; return nil })
	if last != twin.StateFailed {
		t.Fatalf("last = %s, want failed (calls %v)", last, f.calls)
	}
	stop := "POST /v1/twins/" + f.twinID.String() + "/stop"
	if f.calls[len(f.calls)-1] != stop {
		t.Fatalf("last labd call = %s, want %s (calls %v)", f.calls[len(f.calls)-1], stop, f.calls)
	}
}

func testCase() emulation.Test {
	return emulation.Test{GUID: "0f8b0d39-3a5a-4b8a-9ac5-1c1a2b3c4d5e", TechniqueID: "T1003.001", Name: "dump",
		Executor: "powershell", Command: "Write-Output #{msg}", Inputs: map[string]emulation.Input{"msg": {Default: "hi"}},
		RiskTier: emulation.TierBenign, Origin: emulation.OriginCatalog}
}

func startedTwin(t *testing.T) (*Provider, *fakeLabd) {
	p, f := setup(t)
	_, raw := fixture(t, "weak.json")
	f.g.collects = []json.RawMessage{raw}
	// Create the VM (and the agent holding this provider's public key).
	if err := p.call(context.Background(), http.MethodPost, "/v1/twins", map[string]string{"twin_id": f.twinID.String(), "job_public_key": p.PublicKey()}, nil); err != nil {
		t.Fatal(err)
	}
	return p, f
}

func TestExecuteClassifiesRealResult(t *testing.T) {
	p, f := startedTwin(t)
	f.g.defender = []protocol.EventRecord{{EventID: 1117, Summary: "Defender quarantined"}}
	e := p.Execute(context.Background(), f.twinID, testCase())
	if e.Outcome != emulation.OutcomeBlocked || len(e.Evidence) == 0 || f.g.execs != 1 {
		t.Fatalf("execution = %+v, execs = %d", e, f.g.execs)
	}

	f.g.defender = nil
	e = p.Execute(context.Background(), f.twinID, testCase())
	if e.Outcome != emulation.OutcomeMissed {
		t.Fatalf("outcome = %s (%s)", e.Outcome, e.Detail)
	}
}

func TestExecuteRefusesUnresolvableInputs(t *testing.T) {
	p, f := startedTwin(t)
	tc := testCase()
	tc.Inputs = nil
	e := p.Execute(context.Background(), f.twinID, tc)
	if e.Outcome != emulation.OutcomeError || f.g.execs != 0 {
		t.Fatalf("execution = %+v", e)
	}
}

func TestVerifyIsolation(t *testing.T) {
	p, f := startedTwin(t)
	if iso, err := p.VerifyIsolation(context.Background(), f.twinID); err != nil || !iso.Verified {
		t.Fatalf("isolated twin: %+v %v", iso, err)
	}
	f.g.reachable = true
	if iso, _ := p.VerifyIsolation(context.Background(), f.twinID); iso.Verified {
		t.Fatal("a twin that reached the internet passed isolation")
	}
	f.g.reachable, f.netOK = false, false
	if iso, _ := p.VerifyIsolation(context.Background(), f.twinID); iso.Verified {
		t.Fatal("a VM with an unrestricted network passed isolation")
	}
}

func TestSigningKeyPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.pem")
	a, err := New("http://x", strings.Repeat("t", 40), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New("http://x", strings.Repeat("t", 40), path, nil)
	if err != nil || a.PublicKey() != b.PublicKey() {
		t.Fatalf("key not persisted: %v", err)
	}
	if _, err := New("http://x", "short", path, nil); err == nil {
		t.Fatal("short token accepted")
	}
}

func TestCheckLabURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"http://127.0.0.1:7070":                true,
		"http://lab:7070":                      true,
		"http://labd.cyberditto.svc:7070":      true,
		"http://100.101.102.103:7070":          true,
		"http://10.0.0.5:7070":                 true,
		"http://lab-host.tail1234.ts.net:7070": true,
		"https://lab.example.com:7070":         true,
		"http://lab.example.com:7070":          false,
		"http://203.0.113.10:7070":             false,
		"ftp://lab:7070":                       false,
		"not a url":                            false,
	} {
		if err := CheckLabURL(raw); (err == nil) != ok {
			t.Errorf("CheckLabURL(%q) = %v, want ok=%v", raw, err, ok)
		}
	}
}
