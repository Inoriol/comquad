package orchestrator

import (
	"path/filepath"
	"strings"
	"testing"
)

// CLI-6: an explicit -f path that does not exist must error, not silently
// fall back to the current directory.
func TestResolveComposeFile_ExplicitMissingPathErrors(t *testing.T) {
	dir := t.TempDir()
	makeMinimalCompose(t, dir) // cwd has a compose file that must NOT be used
	o := newTestOrchestrator("myapp", dir, newMockStateStore(nil), newMockSystemdClient())
	o.cwd = dir
	o.composePath = filepath.Join(dir, "typo.yaml")

	_, err := o.resolveComposeFile()
	if err == nil {
		t.Fatal("expected error for missing explicit compose path")
	}
	if !strings.Contains(err.Error(), "typo.yaml") {
		t.Errorf("error should name the missing file: %v", err)
	}
}

func TestResolveComposeFile_ExplicitDirAndFile(t *testing.T) {
	dir := t.TempDir()
	makeMinimalCompose(t, dir)
	o := newTestOrchestrator("myapp", dir, newMockStateStore(nil), newMockSystemdClient())
	o.cwd = "/nonexistent"

	// Explicit directory: search inside it.
	o.composePath = dir
	got, err := o.resolveComposeFile()
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dir, "compose.yaml") {
		t.Errorf("resolveComposeFile() = %q", got)
	}

	// Explicit file: use it directly.
	o.composePath = filepath.Join(dir, "compose.yaml")
	got, err = o.resolveComposeFile()
	if err != nil {
		t.Fatal(err)
	}
	if got != o.composePath {
		t.Errorf("resolveComposeFile() = %q, want explicit path", got)
	}
}

// CLI-6: COMPOSE_FILE env with a single path is used when -f is unset.
func TestResolveComposeFile_ComposeFileEnv(t *testing.T) {
	dir := t.TempDir()
	makeMinimalCompose(t, dir)
	o := newTestOrchestrator("myapp", dir, newMockStateStore(nil), newMockSystemdClient())
	o.cwd = "/nonexistent"

	t.Setenv("COMPOSE_FILE", filepath.Join(dir, "compose.yaml"))
	got, err := o.resolveComposeFile()
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dir, "compose.yaml") {
		t.Errorf("resolveComposeFile() = %q", got)
	}

	t.Setenv("COMPOSE_FILE", "a.yaml:b.yaml")
	_, err = o.resolveComposeFile()
	if err == nil || !strings.Contains(err.Error(), "not supported yet") {
		t.Errorf("expected 'not supported yet' for multiple COMPOSE_FILE paths, got %v", err)
	}

	t.Setenv("COMPOSE_FILE", filepath.Join(dir, "missing.yaml"))
	_, err = o.resolveComposeFile()
	if err == nil || !strings.Contains(err.Error(), "COMPOSE_FILE") {
		t.Errorf("expected error naming COMPOSE_FILE, got %v", err)
	}
}

func TestResolveComposeFile_MissingInCwd(t *testing.T) {
	dir := t.TempDir()
	o := newTestOrchestrator("myapp", dir, newMockStateStore(nil), newMockSystemdClient())
	o.cwd = dir

	got, err := o.resolveComposeFile()
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("expected empty result, got %q", got)
	}
}
