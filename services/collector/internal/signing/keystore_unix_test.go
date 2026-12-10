//go:build !windows

package signing

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreate_RefusesAKeyOthersCanRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "collector-key")
	if _, err := LoadOrCreate(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, KeyFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir); err == nil {
		t.Fatal("a world-readable key must be refused")
	}
}
