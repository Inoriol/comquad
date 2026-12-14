package orchestrator

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Inoriol/comquad/internal/deploy"
)

// CLI-7: running `start -n myapp` from a directory with no compose file must
// still skip job containers — job names come from the persisted state.
func TestResolveUnits_JobsFromPersistedState(t *testing.T) {
	dir := t.TempDir()
	// cwd has no compose file; state carries the job names.
	files := []string{
		filepath.Join(dir, "cq-myapp-web.container"),
		filepath.Join(dir, "cq-myapp-migrate.container"),
	}
	state := newMockStateStore(map[string]deploy.ProjectState{
		"myapp": {
			ProjectName: "myapp",
			SourcePath:  dir,
			Files:       files,
			Jobs:        []string{"migrate"},
		},
	})
	o := newTestOrchestrator("myapp", t.TempDir(), state, newMockSystemdClient())
	o.cwd = t.TempDir() // different directory, no compose file

	units, err := o.resolveUnits(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, u := range units {
		if strings.Contains(u, "migrate") {
			t.Errorf("job container started by resolveUnits: %v", units)
		}
	}
	if len(units) != 1 {
		t.Errorf("expected only the web service unit, got %v", units)
	}
}

// CLI-8: `list` must resolve the persisted source directory to its compose
// file when the current directory has none.
func TestJobNamesForState_FallsBackToSourcePath(t *testing.T) {
	srcDir := t.TempDir()
	writeFile(t, filepath.Join(srcDir, "compose.yaml"), "services:\n  web:\n    image: nginx\njobs:\n  backup:\n    image: busybox\n    triggers:\n      manual: true\n")

	state := deploy.ProjectState{
		ProjectName: "myapp",
		SourcePath:  srcDir,
		Files:       []string{filepath.Join(srcDir, "cq-myapp-web.container")},
	}

	o := newTestOrchestrator("myapp", t.TempDir(), newMockStateStore(map[string]deploy.ProjectState{"myapp": state}), newMockSystemdClient())
	o.cwd = t.TempDir() // no compose file here

	names := o.jobNamesForState(state)
	if !names["backup"] {
		t.Errorf("expected job 'backup' detected from persisted source path, got %v", names)
	}
}

func TestJobNamesForState_PersistedJobsWin(t *testing.T) {
	state := deploy.ProjectState{
		ProjectName: "myapp",
		SourcePath:  "/nonexistent",
		Jobs:        []string{"cleanup"},
	}
	o := newTestOrchestrator("myapp", t.TempDir(), newMockStateStore(nil), newMockSystemdClient())
	names := o.jobNamesForState(state)
	if !names["cleanup"] || len(names) != 1 {
		t.Errorf("expected persisted jobs to be used, got %v", names)
	}
}
