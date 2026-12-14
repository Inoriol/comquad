package orchestrator

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Inoriol/comquad/internal/deploy"
)

// CLI-13: exec propagates the container command's exit code through a typed
// error, which main maps to os.Exit.
func TestExec_PropagatesExitCode(t *testing.T) {
	dir := t.TempDir()
	files := []string{filepath.Join(dir, "cq-myapp-web.container")}
	state := newMockStateStore(map[string]deploy.ProjectState{
		"myapp": makeProjectState("myapp", dir, files),
	})

	o := newTestOrchestrator("myapp", dir, state, newMockSystemdClient())
	// Shadow podman with a stub that exits 7.
	bindir := t.TempDir()
	script := "#!/bin/sh\nexit 7\n"
	writeFile(t, filepath.Join(bindir, "podman"), script)
	if err := os.Chmod(filepath.Join(bindir, "podman"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bindir+string(filepath.ListSeparator)+t.TempDir())

	err := o.Exec("web", "", false, []string{"false"})
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected *ExitError, got %v", err)
	}
	if exitErr.Code != 7 {
		t.Errorf("exit code = %d, want 7", exitErr.Code)
	}
}

func TestExec_AmbiguousName(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		filepath.Join(dir, "cq-myapp-web.container"),
		filepath.Join(dir, "cq-myapp-db.container"),
	}
	state := newMockStateStore(map[string]deploy.ProjectState{
		"myapp": makeProjectState("myapp", dir, files),
	})
	o := newTestOrchestrator("myapp", dir, state, newMockSystemdClient())

	// Empty service arg with multiple containers -> ambiguous.
	err := o.Exec("", "", false, []string{"ls"})
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("unexpected error: %v", err)
	}
}
