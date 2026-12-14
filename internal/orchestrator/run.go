package orchestrator

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
)

func (o *Orchestrator) Run(runOpts RunOptions) error {
	if runOpts.JobName == "" {
		return fmt.Errorf("job name is required")
	}

	stateMgr, state, err := o.ensureProjectDeployed()
	if err != nil {
		return err
	}
	_ = stateMgr

	prefix := "cq-" + o.projectName + "-"
	jobContainerFile := prefix + runOpts.JobName + ".container"
	jobServiceName := prefix + runOpts.JobName + ".service"

	found := false
	for _, f := range state.Files {
		if filepath.Base(f) == jobContainerFile {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("job %q not found in project %s", runOpts.JobName, o.projectName)
	}

	composeProject, err := o.loadComposeProject(o.resolveComposeFileLenient())
	if err != nil {
		return fmt.Errorf("failed to load compose project: %w", err)
	}

	job, exists := composeProject.Jobs[runOpts.JobName]
	if !exists {
		return fmt.Errorf("job %q not found in compose file", runOpts.JobName)
	}

	if job.Triggers != nil && job.Triggers.Manual != nil && !*job.Triggers.Manual {
		return fmt.Errorf("job %q has manual execution disabled", runOpts.JobName)
	}

	if runOpts.DryRun {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.RunData{
				Project: o.projectName,
				Job:     runOpts.JobName,
				Action:  "run",
				DryRun:  true,
			})
		}
		logger.Print(fmt.Sprintf("Would run job: %s", runOpts.JobName))
		return nil
	}

	dbusMgr, err := o.newSystemd()
	if err != nil {
		return fmt.Errorf("failed to initialize systemd client: %w", err)
	}
	defer dbusMgr.Close()

	if !output.IsJSONMode() {
		logger.Action(fmt.Sprintf("Running job: %s", runOpts.JobName))
	}

	if err := dbusMgr.StartUnit(jobServiceName); err != nil {
		return fmt.Errorf("failed to start job: %w", err)
	}

	if runOpts.Follow {
		deployTime := time.Now().Format("2006-01-02 15:04:05")
		return o.FollowLogs(deployTime, "", false, jobServiceName)
	}

	if output.IsJSONMode() {
		return output.PrintJSON(&output.RunData{
			Project: o.projectName,
			Job:     runOpts.JobName,
			Action:  "run",
			Success: true,
		})
	}

	logger.Success(fmt.Sprintf("Job %s started", runOpts.JobName))
	return nil
}

func TimerFileToUnitName(filePath string) string {
	base := filePath
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	return strings.TrimSuffix(base, ".timer") + ".timer"
}
