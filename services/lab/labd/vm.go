//go:build linux

// Package labd is the lab daemon: it runs twins as QEMU/KVM virtual
// machines on an isolated user-mode network, relays signed jobs to the twin
// agents, and exposes a small authenticated control API to the control
// plane (docs/adr/0017-qemu-kvm-lab-provider.md).
package labd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Paths inside the lab volume and image.
type Paths struct {
	Lab      string // volume root, e.g. /lab
	GuestDir string // agent.exe and collector.exe, e.g. /opt/cyberditto/guest
	OVMFCode string
}

func (p Paths) golden() string           { return filepath.Join(p.Lab, "golden") }
func (p Paths) twinDir(id string) string { return filepath.Join(p.Lab, "twins", id) }

// Runner starts external programs; tests replace it.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) error
	// Start launches a long-running process and returns its pid.
	Start(name string, args ...string) (int, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (execRunner) Start(name string, args ...string) (int, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	go func() { _ = cmd.Wait() }() // reap
	return cmd.Process.Pid, nil
}

// Twin is one lab VM. Disk layout (all qcow2 overlays, so a twin costs
// only what it changes):
//
//	golden/base.qcow2 ← clean.qcow2 ← run.qcow2
//
// During the build the VM runs on clean.qcow2; sealing freezes it. Every
// later boot gets a fresh run.qcow2 on top, and Revert throws run.qcow2
// away — that is the "clean snapshot" of MASTER_PLAN §5.9.
type Twin struct {
	ID     string
	dir    string
	mb     *mailbox
	gw     *http.Server
	ln     net.Listener
	pid    int
	tpmPid int
	sealed bool
	netArg string // the exact -netdev argument this VM was started with
}

type Manager struct {
	paths      Paths
	pki        *PKI
	run        Runner
	maxRunning int
	// JobPublicKey is the pinned control-plane key. When set, every boot
	// rebuilds the twin's guest-tools CD from the current agent and
	// collector, so an existing twin picks up a fixed agent without being
	// rebuilt (the agent's bootstrap copies them from the CD at boot).
	JobPublicKey string

	mu    sync.Mutex
	twins map[string]*Twin
}

func NewManager(paths Paths, pki *PKI, maxRunning int) *Manager {
	if maxRunning < 1 {
		maxRunning = 1
	}
	return &Manager{paths: paths, pki: pki, run: execRunner{}, maxRunning: maxRunning, twins: map[string]*Twin{}}
}

// Reload registers the sealed twins found on the lab volume, so a labd
// restart (a Docker or host restart, an upgrade) does not orphan them: a
// twin is sealed once its clean disk, UEFI vars and TPM state are all on
// disk. None is running (the restart ended its VM); Start boots it clean.
// A twin that was still being built is left alone: it can't be resumed
// and is rebuilt from the console. It returns the twins registered.
func (m *Manager) Reload() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(m.paths.Lab, "twins"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || !twinIDPattern.MatchString(id) {
			continue
		}
		if _, known := m.twins[id]; known {
			continue
		}
		dir := m.paths.twinDir(id)
		sealed := true
		for _, f := range []string{"clean.qcow2", "vars.clean.qcow2", "tpm.clean"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				sealed = false
			}
		}
		if !sealed {
			continue
		}
		m.twins[id] = &Twin{ID: id, dir: dir, mb: newMailbox(), sealed: true}
		ids = append(ids, id)
	}
	return ids, nil
}

var twinIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var (
	ErrNoGolden     = errors.New("labd: golden image not built yet (run golden-build)")
	ErrUnknownTwin  = errors.New("labd: unknown twin")
	ErrExists       = errors.New("labd: twin already exists")
	ErrCapacity     = errors.New("labd: too many twins running for this host")
	ErrNotSealed    = errors.New("labd: twin is not sealed yet")
	ErrStillRunning = errors.New("labd: twin VM is still running")
	ErrBadTwinID    = errors.New("labd: twin id must be a lowercase UUID")
)

// GoldenReady reports whether the golden image finished building.
func (m *Manager) GoldenReady() bool {
	_, err := os.Stat(filepath.Join(m.paths.golden(), ".complete"))
	return err == nil
}

// Create lays out a new twin from the golden image, writes its guest-tools
// CD (agent, collector, per-twin config), and boots it for the build.
func (m *Manager) Create(ctx context.Context, twinID, jobPublicKey string) error {
	if !twinIDPattern.MatchString(twinID) {
		return ErrBadTwinID
	}
	if !m.GoldenReady() {
		return ErrNoGolden
	}
	m.mu.Lock()
	if _, ok := m.twins[twinID]; ok {
		m.mu.Unlock()
		return ErrExists
	}
	if m.runningLocked() >= m.maxRunning {
		m.mu.Unlock()
		return ErrCapacity
	}
	t := &Twin{ID: twinID, dir: m.paths.twinDir(twinID), mb: newMailbox()}
	m.twins[twinID] = t
	m.mu.Unlock()

	if err := m.layout(ctx, t, jobPublicKey); err != nil {
		m.forget(twinID)
		_ = os.RemoveAll(t.dir)
		return err
	}
	if err := m.boot(t, filepath.Join(t.dir, "clean.qcow2"), filepath.Join(t.dir, "vars.qcow2"), filepath.Join(t.dir, "tpm")); err != nil {
		m.forget(twinID)
		return err
	}
	return nil
}

func (m *Manager) layout(ctx context.Context, t *Twin, jobPublicKey string) error {
	g := m.paths.golden()
	if err := os.MkdirAll(filepath.Join(t.dir, "tpm"), 0o700); err != nil {
		return err
	}
	if err := m.run.Run(ctx, "qemu-img", "create", "-q", "-f", "qcow2", "-F", "qcow2", "-b", filepath.Join(g, "base.qcow2"), filepath.Join(t.dir, "clean.qcow2")); err != nil {
		return err
	}
	if err := m.run.Run(ctx, "cp", filepath.Join(g, "vars.qcow2"), filepath.Join(t.dir, "vars.qcow2")); err != nil {
		return err
	}
	if err := m.run.Run(ctx, "cp", "-r", filepath.Join(g, "tpm")+"/.", filepath.Join(t.dir, "tpm")); err != nil {
		return err
	}

	return m.writeGuestISO(ctx, t, jobPublicKey)
}

// writeGuestISO writes the twin's guest-tools CD: the current agent and
// collector, and the agent's config (its own client certificate and the
// key it accepts jobs from). The staging copy is removed: it holds the
// twin's client key.
func (m *Manager) writeGuestISO(ctx context.Context, t *Twin, jobPublicKey string) error {
	certPEM, keyPEM, err := m.pki.IssueClient(t.ID)
	if err != nil {
		return err
	}
	cfg := map[string]string{
		"twin_id":            t.ID,
		"gateway_url":        "https://10.0.2.100:443",
		"server_cert_sha256": m.pki.ServerSHA256,
		"client_cert_pem":    string(certPEM),
		"client_key_pem":     string(keyPEM),
		"job_public_key":     jobPublicKey,
		"collector_path":     `C:\CyberDitto\collector.exe`,
		"work_dir":           `C:\CyberDitto\work`,
	}
	stage := filepath.Join(t.dir, "guest-stage")
	gdir := filepath.Join(stage, "cyberditto", "guest")
	if err := os.MkdirAll(gdir, 0o700); err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(filepath.Join(gdir, "agent.json"), raw, 0o600); err != nil {
		return err
	}
	for _, f := range []string{"agent.exe", "collector.exe"} {
		if err := m.run.Run(ctx, "cp", filepath.Join(m.paths.GuestDir, f), filepath.Join(gdir, f)); err != nil {
			return err
		}
	}
	err = m.run.Run(ctx, "xorriso", "-as", "mkisofs", "-quiet", "-J", "-R", "-V", "CDGUEST", "-o", filepath.Join(t.dir, "guest.iso"), stage)
	_ = os.RemoveAll(stage) // holds the twin's client key
	return err
}

func (m *Manager) boot(t *Twin, disk, vars, tpmDir string) error {
	// The agent of this boot has not spoken yet, whatever the last boot did.
	t.mb.forget()
	sock := filepath.Join(t.dir, "agent.sock")
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	t.ln = ln
	t.gw = serveGateway(ln, m.pki, t.ID, t.mb)

	tpmSock := filepath.Join(t.dir, "swtpm.sock")
	tpmPid, err := m.run.Start("swtpm", "socket", "--tpm2", "--tpmstate", "dir="+tpmDir, "--ctrl", "type=unixio,path="+tpmSock, "--terminate")
	if err != nil {
		return err
	}
	t.tpmPid = tpmPid
	waitForFile(tpmSock, 5*time.Second)

	t.netArg = netdevArg(sock)
	pid, err := m.run.Start("qemu-system-x86_64", QEMUArgs(t.ID, m.paths.OVMFCode, disk, vars, tpmSock, filepath.Join(t.dir, "guest.iso"), filepath.Join(t.dir, "qmp.sock"), t.netArg)...)
	if err != nil {
		return err
	}
	t.pid = pid
	return nil
}

func waitForFile(path string, d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (m *Manager) get(id string) (*Twin, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.twins[id]
	if !ok {
		return nil, ErrUnknownTwin
	}
	return t, nil
}

func (m *Manager) forget(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.twins[id]; ok {
		stopListener(t)
		delete(m.twins, id)
	}
}

func stopListener(t *Twin) {
	if t.gw != nil {
		_ = t.gw.Close()
		t.gw = nil
	}
	if t.ln != nil {
		_ = t.ln.Close()
		t.ln = nil
	}
}

func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func (m *Manager) runningLocked() int {
	n := 0
	for _, t := range m.twins {
		if alive(t.pid) {
			n++
		}
	}
	return n
}

// Status is what the control plane polls.
type Status struct {
	TwinID         string    `json:"twin_id"`
	Running        bool      `json:"running"`
	Sealed         bool      `json:"sealed"`
	AgentConnected bool      `json:"agent_connected"`
	AgentLastSeen  time.Time `json:"agent_last_seen,omitzero"`
}

func (m *Manager) Status(id string) (Status, error) {
	t, err := m.get(id)
	if err != nil {
		return Status{}, err
	}
	seen := t.mb.LastSeen()
	running := alive(t.pid)
	return Status{TwinID: id, Running: running, Sealed: t.sealed, AgentLastSeen: seen,
		AgentConnected: running && !seen.IsZero() && time.Since(seen) < longPoll+15*time.Second}, nil
}

// Mailbox returns the twin's job relay.
func (m *Manager) Mailbox(id string) (*mailbox, error) {
	t, err := m.get(id)
	if err != nil {
		return nil, err
	}
	return t.mb, nil
}

// Seal freezes the build disk once the VM has powered itself off (after a
// signed shutdown job), keeping clean copies of the UEFI vars and TPM state.
func (m *Manager) Seal(ctx context.Context, id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	if err := waitExit(ctx, t.pid, 3*time.Minute); err != nil {
		return err
	}
	stopListener(t)
	killPid(t.tpmPid)
	if err := m.run.Run(ctx, "cp", filepath.Join(t.dir, "vars.qcow2"), filepath.Join(t.dir, "vars.clean.qcow2")); err != nil {
		return err
	}
	if err := m.run.Run(ctx, "cp", "-r", filepath.Join(t.dir, "tpm"), filepath.Join(t.dir, "tpm.clean")); err != nil {
		return err
	}
	t.sealed = true
	return nil
}

// waitExit waits for a VM to power itself off.
func waitExit(ctx context.Context, pid int, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for alive(pid) {
		if time.Now().After(deadline) {
			return ErrStillRunning
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil
}

// Start boots a sealed twin on a fresh run overlay.
func (m *Manager) Start(ctx context.Context, id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	if !t.sealed {
		return ErrNotSealed
	}
	if alive(t.pid) {
		return nil
	}
	m.mu.Lock()
	full := m.runningLocked() >= m.maxRunning
	m.mu.Unlock()
	if full {
		return ErrCapacity
	}
	run := filepath.Join(t.dir, "run.qcow2")
	vars := filepath.Join(t.dir, "vars.run.qcow2")
	tpm := filepath.Join(t.dir, "tpm.run")
	_ = os.Remove(run)
	_ = os.RemoveAll(tpm)
	if err := m.run.Run(ctx, "qemu-img", "create", "-q", "-f", "qcow2", "-F", "qcow2", "-b", filepath.Join(t.dir, "clean.qcow2"), run); err != nil {
		return err
	}
	if err := m.run.Run(ctx, "cp", filepath.Join(t.dir, "vars.clean.qcow2"), vars); err != nil {
		return err
	}
	if err := m.run.Run(ctx, "cp", "-r", filepath.Join(t.dir, "tpm.clean"), tpm); err != nil {
		return err
	}
	if m.JobPublicKey != "" {
		if err := m.writeGuestISO(ctx, t, m.JobPublicKey); err != nil {
			return err
		}
	}
	return m.boot(t, run, vars, tpm)
}

// Stop powers a twin off: ACPI first, then a hard kill after 60 s.
func (m *Manager) Stop(ctx context.Context, id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	if alive(t.pid) {
		_ = qmp(filepath.Join(t.dir, "qmp.sock"), `{"execute":"system_powerdown"}`)
		deadline := time.Now().Add(60 * time.Second)
		for alive(t.pid) && time.Now().Before(deadline) {
			time.Sleep(time.Second)
		}
	}
	killPid(t.pid)
	killPid(t.tpmPid)
	stopListener(t)
	return nil
}

// Revert is the kill switch: hard power-off, discard everything since the
// seal, and boot clean again (§6.4 invariant 5).
func (m *Manager) Revert(ctx context.Context, id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	killPid(t.pid)
	killPid(t.tpmPid)
	stopListener(t)
	if !t.sealed {
		return ErrNotSealed
	}
	return m.Start(ctx, id)
}

// Destroy kills the VM and deletes every file of the twin.
func (m *Manager) Destroy(ctx context.Context, id string) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	killPid(t.pid)
	killPid(t.tpmPid)
	m.forget(id)
	return os.RemoveAll(t.dir)
}

func (m *Manager) Isolation(id string) (Isolation, error) {
	t, err := m.get(id)
	if err != nil {
		return Isolation{}, err
	}
	if !alive(t.pid) {
		return Isolation{Verified: false, Detail: "twin VM is not running"}, nil
	}
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", t.pid))
	if err != nil {
		return Isolation{Verified: false, Detail: "cannot read the VM's command line: " + err.Error()}, nil
	}
	return CheckNetArgs(strings.Split(strings.TrimRight(string(cmdline), "\x00"), "\x00"), filepath.Join(t.dir, "agent.sock")), nil
}

func killPid(pid int) {
	if pid > 0 && alive(pid) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		for i := 0; i < 50 && alive(pid); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func qmp(sock, cmd string) error {
	c, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 4096)
	_, _ = c.Read(buf) // greeting
	if _, err := c.Write([]byte(`{"execute":"qmp_capabilities"}` + "\n")); err != nil {
		return err
	}
	_, _ = c.Read(buf)
	_, err = c.Write([]byte(cmd + "\n"))
	return err
}
