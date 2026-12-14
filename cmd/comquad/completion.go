package main

import (
	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/orchestrator"
)

// completeProjectNames offers deployed project names for shell completion.
func completeProjectNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	o, err := orchestrator.NewInspectionOrchestrator("")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return o.ListProjectNames(), cobra.ShellCompDirectiveNoFileComp
}

// completeServiceNames offers the deployed project's service and job names
// for shell completion.
func completeServiceNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	o, err := orchestrator.NewOrchestrator(projectName)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return o.ListServiceNames(), cobra.ShellCompDirectiveNoFileComp
}

// registerServiceCompletion attaches service-name completion to a command's
// positional arguments.
func registerServiceCompletion(cmds ...*cobra.Command) {
	for _, c := range cmds {
		c.ValidArgsFunction = completeServiceNames
	}
}
