package orchestrator

import (
	"sort"

	composetypes "github.com/compose-spec/compose-go/v2/types"

	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
)

// jobState returns the persisted project state for job detection, best effort.
func (o *Orchestrator) jobState() deploy.ProjectState {
	if s, ok := o.getProjectState(); ok {
		return s
	}
	return deploy.ProjectState{}
}

// composeProjectForState loads the compose project for a persisted state,
// preferring the persisted source path over the current directory.
func (o *Orchestrator) composeProjectForState(state deploy.ProjectState) (*composetypes.Project, error) {
	composePath := o.resolveComposeFileLenient()
	if composePath == "" && state.SourcePath != "" {
		composePath = findComposeFile(state.SourcePath)
	}
	return o.loadComposeProject(composePath)
}

// composeProjectForStateBestEffort loads the compose project for a persisted
// state, resolving the directory to its compose file first (CLI-8).
func (o *Orchestrator) composeProjectForStateBestEffort(state deploy.ProjectState) *composetypes.Project {
	composePath := ""
	if state.SourcePath != "" {
		composePath = findComposeFile(state.SourcePath)
	}
	if composePath == "" {
		composePath = o.resolveComposeFileLenient()
	}
	if composePath == "" {
		return nil
	}
	p, err := o.loadComposeProject(composePath)
	if err != nil {
		return nil
	}
	return p
}

// jobNamesForState returns the set of job names for a deployed project
// (CLI-7/CLI-8). The persisted state is authoritative; when it has no Jobs
// list (older state files), the compose file is re-parsed — from the
// persisted source path when the current directory is different. Load
// failures are surfaced as warnings so commands never silently treat jobs
// as services.
func (o *Orchestrator) jobNamesForState(state deploy.ProjectState) map[string]bool {
	names := make(map[string]bool)
	if len(state.Jobs) > 0 {
		for _, j := range state.Jobs {
			names[j] = true
		}
		return names
	}

	composePath := o.resolveComposeFileLenient()
	if composePath == "" && state.SourcePath != "" {
		composePath = findComposeFile(state.SourcePath)
	}
	if composePath == "" {
		logger.Warn("could not find a compose file to detect jobs; job containers may be started by start/stop/restart")
		return names
	}

	composeProject, err := o.loadComposeProject(composePath)
	if err != nil {
		logger.Warn("could not load compose file for job detection: " + err.Error())
		return names
	}
	for name := range composeProject.Jobs {
		names[name] = true
	}
	return names
}

func sortedKeysSet(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
