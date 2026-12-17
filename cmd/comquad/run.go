package main

import (
	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/orchestrator"
)

var runFollow bool
var runDryRun bool

var runCmd = &cobra.Command{
	Use:   "run JOB",
	Short: "Run a job manually",
	Long: `Run a job defined in compose.yaml manually.

Jobs are one-shot containers that run to completion. Unlike services which
are long-running, jobs execute a task and then exit.

A job can be triggered manually regardless of whether it also has automated
triggers (schedules) configured, unless the job has manual execution
explicitly disabled with 'manual: false'.

Examples:
  comquad run db-migration
  comquad run backup --follow
  comquad run cleanup --dry-run`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		orch, err := orchestrator.NewOrchestrator(projectName)
		if err != nil {
			return err
		}

		runOpts := orchestrator.RunOptions{
			JobName: args[0],
			Follow:  runFollow,
			DryRun:  runDryRun,
		}

		return orch.Run(runOpts)
	},
}

func init() {
	runCmd.Flags().StringVarP(&projectName, "name", "n", "", "Override project name (default: current directory name)")
	runCmd.Flags().BoolVarP(&runFollow, "follow", "f", false, "Follow job logs after starting")
	runCmd.Flags().BoolVar(&runDryRun, "dry-run", false, "Preview without running the job")
}
