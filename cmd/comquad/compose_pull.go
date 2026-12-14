package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/orchestrator"
)

var composePullCmd = &cobra.Command{
	Use:   "pull [service...]",
	Short: "Pull service images",
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("service arguments are not supported yet")
		}
		o, err := orchestrator.NewOrchestrator(resolveComposeProjectName())
		if err != nil {
			return err
		}
		if composeFile != "" {
			o.WithComposeFile(composeFile)
		}
		o.WithProfiles(resolveProfiles())

		return o.Pull(orchestrator.PullOptions{
			PullStrategy: "always",
			DryRun:       dryRun,
			Services:     args,
		})
	},
}

func init() {
	composePullCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without pulling anything")
}
