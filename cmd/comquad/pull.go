package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/orchestrator"
)

var pullNoDiff bool

var pullCmd = &cobra.Command{
	Use:   "pull [service...]",
	Short: "Pull images defined in compose.yaml without starting containers",
	Example: `  comquad pull
  comquad pull web db                        # Pull images for specific services
  comquad pull --dry-run                     # Preview without pulling
  comquad pull -n my-project                 # Override project name`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("service arguments are not supported yet")
		}
		o, err := orchestrator.NewOrchestrator(projectName)
		if err != nil {
			return err
		}
		o.WithProfiles(profiles)

		return o.Pull(orchestrator.PullOptions{
			PullStrategy: "always",
			DryRun:       dryRun,
			NoDiff:       pullNoDiff,
			Services:     args,
		})
	},
}

func init() {
	registerServiceCompletion(pullCmd)
	pullCmd.Flags().StringVarP(&projectName, "name", "n", "", "Override project name (default: current directory name)")
	pullCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without pulling anything")
	pullCmd.Flags().BoolVar(&pullNoDiff, "no-diff", false, "Apply changes without showing a diff or asking for confirmation")
}
