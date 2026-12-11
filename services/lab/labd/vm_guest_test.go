//go:build linux

package labd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// recRunner records every command instead of running it.
type recRunner struct {
	mu    sync.Mutex
	calls []string
}

func (r *recRunner) Run(_ context.Context, name string, args ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	return nil
}

func (r *recRunner) Start(name string, args ...string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, "start "+name)
	return 0, nil
}

// Every boot of a sealed twin rebuilds its guest-tools CD from the
// current agent and collector, before QEMU starts, when the job key is
// pinned; without a pinned key the CD made at creation is kept.
func TestStartRefreshesGuestTools(t *testing.T) {
	for _, pinned := range []bool{true, false} {
		dir := t.TempDir()
		pki, err := LoadOrCreatePKI(filepath.Join(dir, "secrets"))
		if err != nil {
			t.Fatal(err)
		}
		rec := &recRunner{}
		m := NewManager(Paths{Lab: dir, GuestDir: filepath.Join(dir, "guest")}, pki, 1)
		m.run = rec
		if pinned {
			m.JobPublicKey = "job-key"
		}
		id := "debc9ae6-b110-4802-a60e-fbb6d6658560"
		tw := &Twin{ID: id, dir: m.paths.twinDir(id), mb: newMailbox(), sealed: true}
		m.twins[id] = tw
		if err := os.MkdirAll(tw.dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := m.Start(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		stopListener(tw)
		iso, qemu := -1, -1
		for i, c := range rec.calls {
			if strings.HasPrefix(c, "xorriso ") {
				iso = i
			}
			if c == "start qemu-system-x86_64" {
				qemu = i
			}
		}
		if pinned && (iso < 0 || qemu < 0 || iso > qemu) {
			t.Fatalf("pinned: guest CD not rebuilt before boot: %v", rec.calls)
		}
		if !pinned && iso >= 0 {
			t.Fatalf("unpinned: guest CD rebuilt: %v", rec.calls)
		}
	}
}

// A labd restart finds its sealed twins again; one still being built is
// left alone.
func TestReloadFindsSealedTwins(t *testing.T) {
	dir := t.TempDir()
	pki, err := LoadOrCreatePKI(filepath.Join(dir, "secrets"))
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(Paths{Lab: dir}, pki, 1)
	sealed, building := "debc9ae6-b110-4802-a60e-fbb6d6658560", "0ce4cd15-f704-42a1-951a-9e58f0e73b08"
	for _, id := range []string{sealed, building} {
		if err := os.MkdirAll(filepath.Join(m.paths.twinDir(id), "tpm"), 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(m.paths.twinDir(id), "clean.qcow2"), nil, 0o600)
	}
	_ = os.WriteFile(filepath.Join(m.paths.twinDir(sealed), "vars.clean.qcow2"), nil, 0o600)
	_ = os.MkdirAll(filepath.Join(m.paths.twinDir(sealed), "tpm.clean"), 0o700)
	_ = os.MkdirAll(filepath.Join(dir, "twins", "not-a-twin"), 0o700)

	ids, err := m.Reload()
	if err != nil || len(ids) != 1 || ids[0] != sealed {
		t.Fatalf("reload = %v, %v", ids, err)
	}
	if st, err := m.Status(sealed); err != nil || st.Running || !st.Sealed {
		t.Fatalf("sealed twin status = %+v, %v", st, err)
	}
	if _, err := m.Status(building); !errors.Is(err, ErrUnknownTwin) {
		t.Fatalf("twin being built: err = %v", err)
	}
	if ids, _ := m.Reload(); len(ids) != 0 {
		t.Fatalf("second reload registered %v again", ids)
	}
}
