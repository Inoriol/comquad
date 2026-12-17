package orchestrator

import (
	"os"
	"path/filepath"
	"testing"
)

// A fresh user account has no ~/.config/systemd/user directory yet; the
// deploy must still succeed and collect only the quadlet files.
func TestCollectProjectFiles_MissingSystemdUnitDir(t *testing.T) {
	dir := t.TempDir()
	quadletDir := filepath.Join(dir, "quadlet")
	if err := os.MkdirAll(quadletDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(quadletDir, "cq-proj-web.container"), []byte("[Container]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	systemdUnitDir := filepath.Join(dir, "nonexistent", "systemd", "user")

	o := newTestOrchestrator("proj", dir, newMockStateStore(nil), newMockSystemdClient())
	files, err := o.collectProjectFiles(quadletDir, systemdUnitDir)
	if err != nil {
		t.Fatalf("expected success, got: %v", err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "cq-proj-web.container" {
		t.Errorf("expected the quadlet file, got %v", files)
	}
}
