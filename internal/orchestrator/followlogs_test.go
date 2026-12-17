package orchestrator

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Inoriol/comquad/internal/deploy"
)

// CLI-5: `run --follow` must follow only the job's unit, not pass the job
// name as a journalctl -n tail argument.
func TestFollowLogs_JobUnitFilter(t *testing.T) {
	dir := t.TempDir()
	state := newMockStateStore(map[string]deploy.ProjectState{
		"myapp": {
			ProjectName: "myapp",
			SourcePath:  dir,
			Files: []string{
				dir + "/cq-myapp-web.container",
				dir + "/cq-myapp-migrate.container",
				dir + "/cq-myapp-migrate.timer",
			},
		},
	})

	var captured [][]string
	o := newTestOrchestrator("myapp", dir, state, newMockSystemdClient())
	o.newJournalCmd = func(name string, args ...string) *exec.Cmd {
		captured = append(captured, args)
		return exec.Command("true")
	}

	// runJournalctlFollow starts the command; use a command that exits
	// immediately so FollowLogs returns.
	if err := o.FollowLogs("", "", false, "cq-myapp-migrate.service"); err != nil {
		t.Fatalf("FollowLogs: %v", err)
	}

	if len(captured) != 1 {
		t.Fatalf("expected 1 journalctl invocation, got %d", len(captured))
	}
	args := captured[0]
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "-n migrate") || strings.Contains(joined, "-n=cq-myapp-migrate") {
		t.Errorf("job name leaked into journalctl args as tail: %v", args)
	}
	if !strings.Contains(joined, "-u cq-myapp-migrate.service") {
		t.Errorf("expected only the job unit followed: %v", args)
	}
	if strings.Contains(joined, "-u cq-myapp-web.service") {
		t.Errorf("other units must not be followed: %v", args)
	}
}
