package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/orchestrator"
)

var execUser string
var execTTY bool

var execCmd = &cobra.Command{
	Use:   "exec SERVICE <command...>",
	Short: "Run a command inside a running container",
	Example: `  comquad exec web ls /app
  comquad exec web sh
  comquad exec -u root web bash
  comquad exec -t=false web cat /etc/hosts`,
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		o, err := orchestrator.NewOrchestrator(projectName)
		if err != nil {
			return err
		}

		service := args[0]
		command := args[1:]

		// An optional `--` separator after the service name is convention
		// in docker compose; podman exec must not see it.
		if len(command) > 0 && command[0] == "--" {
			command = command[1:]
		}
		if len(command) == 0 {
			return fmt.Errorf("no command given for service %q", service)
		}

		// TTY is only allocated when stdin is a terminal or --tty was
		// given explicitly; a piped stdin with the implicit default must
		// not request a TTY (CLI-13).
		tty := execTTY
		if !cmd.Flags().Changed("tty") {
			tty = isStdinTerminal()
		}

		return o.Exec(service, execUser, tty, command)
	},
}

func init() {
	registerServiceCompletion(execCmd)
	// Stop flag parsing at the first positional argument so the container
	// command and its own flags are passed through untouched:
	// `comquad exec web ls -l` must reach the container as `ls -l`.
	execCmd.Flags().SetInterspersed(false)
	execCmd.Flags().StringVarP(&projectName, "name", "n", "", "Override project name (default: current directory name)")
	execCmd.Flags().StringVarP(&execUser, "user", "u", "", "User to run as inside the container")
	execCmd.Flags().BoolVarP(&execTTY, "tty", "t", false, "Allocate a TTY (default: auto-detect from stdin)")
}
