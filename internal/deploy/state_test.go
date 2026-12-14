package deploy

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// INT-5: concurrent RegisterProject calls from separate StateManager
// instances on the same state file must not lose updates.
func TestStateManager_ConcurrentRegister(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			mgr, err := NewStateManager()
			if err != nil {
				errs <- err
				return
			}
			if err := mgr.RegisterProject(ProjectState{ProjectName: "proj-" + string(rune('a'+i))}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	// All projects must be present at the end.
	mgr, err := NewStateManager()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(mgr.ListProjects()); got != n {
		t.Errorf("expected %d projects after concurrent registration, got %d", n, got)
	}
}

// A JSON `null` state file must not panic on the next write.
func TestStateManager_NullStateFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))

	statePath := filepath.Join(dir, "comquad", "projects.json")
	if err := os.MkdirAll(filepath.Dir(statePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}

	mgr, err := NewStateManager()
	if err != nil {
		t.Fatalf("NewStateManager: %v", err)
	}
	if err := mgr.RegisterProject(ProjectState{ProjectName: "p"}); err != nil {
		t.Fatalf("RegisterProject: %v", err)
	}
}
