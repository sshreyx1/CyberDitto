package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

const twinID = "11111111-2222-3333-4444-555555555555"

type fakeSys struct {
	applied   []protocol.Setting
	execs     []string
	written   map[string]string
	exitCode  int
	batches   []string
	protected int
}

func (f *fakeSys) Info(context.Context) map[string]string {
	return map[string]string{"hostname": "DITTO-TWIN"}
}
func (f *fakeSys) Collect(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{"schema_version":"1"}`), nil
}
func (f *fakeSys) Apply(_ context.Context, s protocol.Setting) error {
	f.applied = append(f.applied, s)
	return nil
}
func (f *fakeSys) ApplyBatch(_ context.Context, op string, settings []protocol.Setting) []error {
	f.batches = append(f.batches, op)
	errs := make([]error, len(settings))
	for i, s := range settings {
		f.applied = append(f.applied, s)
		if s.Name == "fail" {
			errs[i] = errors.New("boom")
		}
	}
	return errs
}
func (f *fakeSys) ProtectLab(context.Context) error { f.protected++; return nil }
func (f *fakeSys) Exec(_ context.Context, executor, script string, _ time.Duration) (int, string, string, bool, error) {
	f.execs = append(f.execs, executor+":"+script)
	return f.exitCode, "out", "", false, nil
}
func (f *fakeSys) WriteScript(path, _, body string) error {
	if f.written == nil {
		f.written = map[string]string{}
	}
	f.written[path] = body
	return nil
}
func (f *fakeSys) RemoveFile(string) {}
func (f *fakeSys) Telemetry(_ context.Context, s, e time.Time, marker string) protocol.Telemetry {
	return protocol.Telemetry{WindowStart: s, WindowEnd: e, DefenderEvents: []protocol.EventRecord{{EventID: 1116, Summary: marker}}}
}
func (f *fakeSys) EgressProbe(context.Context, []string) protocol.EgressProbeResult {
	return protocol.EgressProbeResult{Attempts: []protocol.EgressAttempt{{Target: "1.1.1.1:443", Error: "unreachable"}}}
}
func (f *fakeSys) Shutdown(context.Context) error { return nil }

func newAgent(t *testing.T, sys System) (*Agent, ed25519.PrivateKey, time.Time) {
	t.Helper()
	telemetrySettle = 0
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	a := &Agent{
		cfg: Config{TwinID: twinID, WorkDir: `C:\CyberDitto\work`},
		pub: pub, sys: sys, now: func() time.Time { return now },
		log: slog.New(slog.NewTextHandler(io.Discard, nil)), seen: map[string]time.Time{},
	}
	return a, priv, now
}

func signed(t *testing.T, priv ed25519.PrivateKey, now time.Time, id string, kind protocol.Kind, payload any) protocol.SignedJob {
	t.Helper()
	var raw json.RawMessage
	if payload != nil {
		raw, _ = json.Marshal(payload)
	}
	sj, err := protocol.Sign(priv, protocol.Job{ID: id, TwinID: twinID, Kind: kind, IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute), Payload: raw})
	if err != nil {
		t.Fatal(err)
	}
	return sj
}

func TestHandleRunsVerifiedTestAndCleanup(t *testing.T) {
	sys := &fakeSys{}
	a, priv, now := newAgent(t, sys)
	sj := signed(t, priv, now, "job-run-0001", protocol.KindRunTest, protocol.RunTest{
		RunID: "run-12345678", TestGUID: "0f8b0d39-3a5a-4b8a-9ac5-1c1a2b3c4d5e", TechniqueID: "T1003.001",
		Executor: "powershell", Command: "Write-Output test", Cleanup: "Remove-Item x", TimeoutSecs: 30,
	})
	res := a.Handle(context.Background(), sj)
	if !res.OK {
		t.Fatalf("result = %+v", res)
	}
	if len(sys.execs) != 2 || !strings.Contains(sys.execs[0], "cdrun-run-12345678-0f8b0d39.ps1") || !strings.Contains(sys.execs[1], "-cleanup.ps1") {
		t.Fatalf("execs = %v", sys.execs)
	}
	var out protocol.RunTestResult
	if err := json.Unmarshal(res.Data, &out); err != nil {
		t.Fatal(err)
	}
	if out.CleanupExit == nil || len(out.Telemetry.DefenderEvents) != 1 || out.Telemetry.DefenderEvents[0].Summary != "cdrun-run-12345678-0f8b0d39" {
		t.Fatalf("result = %+v", out)
	}
}

func TestHandleRefusesForgedJobWithoutExecuting(t *testing.T) {
	sys := &fakeSys{}
	a, _, now := newAgent(t, sys)
	_, attacker, _ := ed25519.GenerateKey(rand.Reader)
	sj := signed(t, attacker, now, "job-evil-0001", protocol.KindRunTest, protocol.RunTest{
		RunID: "run-12345678", TestGUID: "0f8b0d39-3a5a-4b8a-9ac5-1c1a2b3c4d5e", TechniqueID: "T1485",
		Executor: "command_prompt", Command: "format c: /q", TimeoutSecs: 30,
	})
	res := a.Handle(context.Background(), sj)
	if res.OK || !strings.HasPrefix(res.Error, "refused:") || res.JobID != "job-evil-0001" {
		t.Fatalf("result = %+v", res)
	}
	if len(sys.execs) != 0 || len(sys.written) != 0 {
		t.Fatalf("forged job touched the system: %v %v", sys.execs, sys.written)
	}
}

func TestHandleRefusesReplay(t *testing.T) {
	sys := &fakeSys{}
	a, priv, now := newAgent(t, sys)
	sj := signed(t, priv, now, "job-ping-0001", protocol.KindPing, nil)
	if res := a.Handle(context.Background(), sj); !res.OK {
		t.Fatalf("first = %+v", res)
	}
	if res := a.Handle(context.Background(), sj); res.OK || !strings.Contains(res.Error, "replay") {
		t.Fatalf("replay = %+v", res)
	}
}

func TestHandleApplyConfig(t *testing.T) {
	sys := &fakeSys{}
	a, priv, now := newAgent(t, sys)
	on := true
	sj := signed(t, priv, now, "job-apply-001", protocol.KindApplyConfig, protocol.ApplyConfig{Settings: []protocol.Setting{
		{Op: "registry_set", Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "RunAsPPL", Type: "REG_DWORD", Value: "0x1"},
		{Op: "firewall_profile", Profile: "Public", Enabled: &on, DefaultInbound: "Block"},
	}})
	res := a.Handle(context.Background(), sj)
	if !res.OK || len(sys.applied) != 2 {
		t.Fatalf("res = %+v applied = %v", res, sys.applied)
	}
}

func TestHandleApplyConfigPhasesAndBatches(t *testing.T) {
	sys := &fakeSys{}
	a, priv, now := newAgent(t, sys)
	on := true
	settings := []protocol.Setting{
		{Op: protocol.OpServiceStart, Name: "RemoteRegistry", Value: "4"},
		{Op: protocol.OpGroupMember, Group: "S-1-5-32-544", Name: "alice", Enabled: &on},
		{Op: protocol.OpLocalUser, Name: "alice", Enabled: &on},
		{Op: protocol.OpRegistrySet, Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "RunAsPPL", Type: "REG_DWORD", Value: "0x1"},
		{Op: protocol.OpLocalUser, Name: "fail", Enabled: &on},
	}
	for _, s := range settings {
		if err := s.Validate(); err != nil {
			t.Fatalf("fixture %+v invalid: %v", s, err)
		}
	}
	res := a.Handle(context.Background(), signed(t, priv, now, "job-apply-002", protocol.KindApplyConfig, protocol.ApplyConfig{Settings: settings}))
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
	var ar protocol.ApplyResult
	if err := json.Unmarshal(res.Data, &ar); err != nil || len(ar.Results) != 5 {
		t.Fatalf("output %s: %v", res.Data, err)
	}
	for i, r := range ar.Results {
		if want := i != 4; r.OK != want {
			t.Fatalf("result %d = %+v, want ok=%v", i, r, want)
		}
	}
	got := []string{}
	for _, s := range sys.applied {
		got = append(got, s.Op)
	}
	want := "registry_set,local_user,local_user,group_member,service_start"
	if strings.Join(got, ",") != want {
		t.Fatalf("order = %v, want %s", got, want)
	}
	if strings.Join(sys.batches, ",") != "local_user,group_member" || sys.protected != 1 {
		t.Fatalf("batches = %v protected = %d", sys.batches, sys.protected)
	}
}

func TestNewRejectsBadKey(t *testing.T) {
	if _, err := New(Config{TwinID: twinID, JobPublicKey: base64.StdEncoding.EncodeToString([]byte("short"))}, &fakeSys{}, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestCollectBudget(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if got := CollectBudget(context.Background(), now); got != 15*time.Minute {
		t.Fatalf("no deadline: %s", got)
	}
	ctx, cancel := context.WithDeadline(context.Background(), now.Add(20*time.Minute))
	defer cancel()
	if got := CollectBudget(ctx, now); got != 15*time.Minute {
		t.Fatalf("20m left: %s", got)
	}
	ctx2, cancel2 := context.WithDeadline(context.Background(), now.Add(10*time.Minute))
	defer cancel2()
	if got := CollectBudget(ctx2, now); got != 8*time.Minute {
		t.Fatalf("10m left: %s", got)
	}
	ctx3, cancel3 := context.WithDeadline(context.Background(), now.Add(90*time.Second))
	defer cancel3()
	if got := CollectBudget(ctx3, now); got != time.Minute {
		t.Fatalf("90s left: %s", got)
	}
}
