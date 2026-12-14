package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/orchestrator"
	"github.com/Inoriol/comquad/internal/output"
)

var version = "dev"

var quiet bool
var verbose bool
var jsonOutput bool
var projectName string
var dryRun bool
var profiles []string

var rootCmd = &cobra.Command{
	Use:              "comquad",
	Short:            "comquad is a developer-friendly CLI for deploying Podman Quadlets.",
	TraverseChildren: true,
	SilenceUsage:     true,
	SilenceErrors:    true,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		logger.SetQuiet(quiet)
		logger.SetVerbose(verbose)
		output.SetJSONMode(jsonOutput)
	},
}

func init() {
	if version == "dev" {
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
	}
	rootCmd.Version = version
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "Suppress all non-error output")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "Show detailed information about changes made during deployment")
	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "Output results in JSON format")
	rootCmd.PersistentFlags().StringArrayVar(&profiles, "profile", []string{}, "Specify a profile to enable")
}

func buildRoot() {
	if rootBuilt {
		return
	}
	rootBuilt = true

	rootCmd.AddCommand(upCmd)
	rootCmd.AddCommand(buildCmd)
	rootCmd.AddCommand(pullCmd)
	rootCmd.AddCommand(downCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(regenerateCmd)
	rootCmd.AddCommand(logsCmd)
	rootCmd.AddCommand(psCmd)
	rootCmd.AddCommand(checkCmd)
	rootCmd.AddCommand(viewCmd)
	rootCmd.AddCommand(editCmd)
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(restartCmd)
	rootCmd.AddCommand(execCmd)
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(composeCmd)

	for _, cmd := range []*cobra.Command{
		downCmd, listCmd, regenerateCmd, logsCmd, psCmd, checkCmd,
		viewCmd, editCmd, startCmd, stopCmd, restartCmd, execCmd,
	} {
		cmd.Flags().MarkHidden("profile")
	}
}

var rootBuilt bool

func main() {
	if shouldRewriteToCompose(os.Args) && len(os.Args) > 1 {
		newArgs := []string{os.Args[0], "compose"}
		newArgs = append(newArgs, os.Args[1:]...)
		os.Args = newArgs
	}

	buildRoot()

	if err := rootCmd.Execute(); err != nil {
		var exitErr *orchestrator.ExitError
		if errors.As(err, &exitErr) {
			// The container command's own output was already streamed;
			// exit with its code without printing anything else.
			os.Exit(exitErr.Code)
		}
		if output.IsJSONMode() {
			code, message := output.ErrorForEnvelope(err)
			output.PrintError(code, message)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
