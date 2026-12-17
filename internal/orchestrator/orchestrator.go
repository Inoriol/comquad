package orchestrator

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
	"github.com/Inoriol/comquad/internal/reconcile"
	"github.com/compose-spec/compose-go/v2/cli"
	composetypes "github.com/compose-spec/compose-go/v2/types"
)

const (
	defaultPortOffset = 2000
	startUnitWaitTime = 10 * time.Second
)

type Orchestrator struct {
	projectName string
	cwd         string
	composePath string
	profiles    []string

	// resolvedComposeDir is set by prepareDeployment to the directory of the
	// resolved compose file; SourcePath is recorded from it instead of the
	// process cwd (CLI-6).
	resolvedComposeDir string

	removeNetworks func(projectName string) error
	removeVolumes  func(projectName string) error

	newState       func() (deploy.StateStore, error)
	newSystemd     func() (deploy.SystemdClient, error)
	listContainers func(projectName string, all bool) ([]ContainerInfo, error)
	newJournalCmd  func(name string, args ...string) *exec.Cmd
}

func (o *Orchestrator) WithComposeFile(path string) *Orchestrator {
	o.composePath = path
	return o
}

func (o *Orchestrator) WithProfiles(profiles []string) *Orchestrator {
	o.profiles = profiles
	return o
}

func NewOrchestrator(projectName string) (*Orchestrator, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get working directory: %w", err)
	}

	if projectName == "" {
		// Sanitize the cwd basename like docker-compose instead of failing
		// on directories with dots or spaces (CLI-15).
		projectName = sanitizeProjectName(filepath.Base(cwd))
	}

	if err := validateProjectName(projectName); err != nil {
		return nil, err
	}

	return newOrchestratorRaw(projectName)
}

// NewInspectionOrchestrator builds an orchestrator for commands that do not
// operate on a specific project (list, regenerate, check, completion); no
// project name validation (CLI-15).
func NewInspectionOrchestrator(projectName string) (*Orchestrator, error) {
	return newOrchestratorRaw(projectName)
}

func newOrchestratorRaw(projectName string) (*Orchestrator, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get working directory: %w", err)
	}

	if projectName == "" {
		projectName = sanitizeProjectName(filepath.Base(cwd))
	}

	return &Orchestrator{
		projectName: projectName,
		cwd:         cwd,
		newState: func() (deploy.StateStore, error) {
			return deploy.NewStateManager()
		},
		newSystemd: func() (deploy.SystemdClient, error) {
			return deploy.NewSystemdManager()
		},
		listContainers: func(projectName string, all bool) ([]ContainerInfo, error) {
			return listContainersFromPodman(projectName, all)
		},
		removeNetworks: deploy.RemoveNetworks,
		removeVolumes:  deploy.RemoveVolumes,
		newJournalCmd: func(name string, args ...string) *exec.Cmd {
			return exec.Command(name, args...)
		},
	}, nil
}

func (o *Orchestrator) ProjectName() string {
	return o.projectName
}

// ListProjectNames returns the deployed project names for shell completion.
func (o *Orchestrator) ListProjectNames() []string {
	sm, err := o.newState()
	if err != nil {
		return nil
	}
	var names []string
	for _, p := range sm.ListProjects() {
		names = append(names, p.ProjectName)
	}
	return names
}

// ListServiceNames returns the deployed project's service and job short
// names for shell completion.
func (o *Orchestrator) ListServiceNames() []string {
	sm, err := o.newState()
	if err != nil {
		return nil
	}
	state, ok := sm.GetProject(o.projectName)
	if !ok {
		return nil
	}
	prefix := "cq-" + o.projectName + "-"
	var names []string
	for _, f := range state.Files {
		base := filepath.Base(f)
		if !strings.HasSuffix(base, ".container") {
			continue
		}
		names = append(names, strings.TrimPrefix(strings.TrimSuffix(base, ".container"), prefix))
	}
	return names
}

func (o *Orchestrator) Up(upOpts UpOptions) error {
	prepared, err := o.prepareDeployment(upOpts.PullStrategy, upOpts.DryRun)
	if err != nil {
		return err
	}
	if prepared.dryRun {
		return nil
	}

	applied, err := o.applyDeployment(prepared, !upOpts.NoDiff)
	if err != nil {
		return err
	}
	if applied == nil {
		return nil // user declined the update
	}
	result, projectFiles := applied.result, applied.projectFiles

	if !output.IsJSONMode() {
		logger.Action("Handling images...")
	}
	if err := o.handleImages(projectFiles, prepared.units, upOpts.PullStrategy); err != nil {
		applied.rollback(o, prepared)
		return err
	}

	if !upOpts.SkipBuild {
		if !output.IsJSONMode() {
			logger.Action("Handling builds...")
		}
		if err := o.handleBuilds(projectFiles); err != nil {
			applied.rollback(o, prepared)
			return err
		}
	}

	deployTime := time.Now().Format("2006-01-02 15:04:05")

	var unitsStarted []string
	for _, f := range projectFiles {
		if strings.HasSuffix(f, ".container") {
			unitsStarted = append(unitsStarted, ContainerFileToUnitName(f))
		}
	}

	var filesWritten []string
	filesWritten = append(filesWritten, result.Created...)
	filesWritten = append(filesWritten, result.Changed...)

	upData := &output.UpData{
		Project:      o.projectName,
		SourcePath:   prepared.composeFile,
		FilesWritten: baseNames(filesWritten),
		FilesRemoved: baseNames(result.Removed),
		UnitsStarted: unitsStarted,
		Success:      true,
	}

	if upOpts.Follow {
		if !output.IsJSONMode() {
			logger.Print("Following logs for project: " + o.projectName)
		}
		logErrCh := make(chan error, 1)
		go func() {
			logErrCh <- o.FollowLogs(deployTime, "", false)
		}()

		time.Sleep(500 * time.Millisecond)

		if !output.IsJSONMode() {
			logger.Action("Starting services...")
		}
		anchorSvc := ""
		if prepared.autoNSRange != nil {
			anchorSvc = prepared.autoNSRange.Anchor
		}
		if err := o.startContainers(projectFiles, result, anchorSvc); err != nil {
			applied.rollback(o, prepared)
			return fmt.Errorf("failed to start services: %w", err)
		}

		if output.IsJSONMode() {
			return output.PrintJSON(upData)
		}

		return <-logErrCh
	}

	if !output.IsJSONMode() {
		logger.Action("Starting services...")
	}
	anchorSvc := ""
	if prepared.autoNSRange != nil {
		anchorSvc = prepared.autoNSRange.Anchor
	}
	if err := o.startContainers(projectFiles, result, anchorSvc); err != nil {
		applied.rollback(o, prepared)
		return fmt.Errorf("failed to start services: %w", err)
	}

	if output.IsJSONMode() {
		return output.PrintJSON(upData)
	}

	logger.Success("Successfully deployed project: " + o.projectName)
	return nil
}

func (o *Orchestrator) Build(upOpts UpOptions) error {
	prepared, err := o.prepareDeployment(upOpts.PullStrategy, upOpts.DryRun)
	if err != nil {
		return err
	}
	if prepared.dryRun {
		return nil
	}

	applied, err := o.applyDeployment(prepared, !upOpts.NoDiff)
	if err != nil {
		return err
	}
	if applied == nil {
		return nil // user declined the update
	}
	projectFiles := applied.projectFiles

	if !output.IsJSONMode() {
		logger.Action("Handling images...")
	}
	if err := o.handleImages(projectFiles, prepared.units, upOpts.PullStrategy); err != nil {
		applied.rollback(o, prepared)
		return err
	}

	if !output.IsJSONMode() {
		logger.Action("Handling builds...")
	}
	if err := o.handleBuilds(projectFiles); err != nil {
		applied.rollback(o, prepared)
		return err
	}

	deployTime := time.Now().Format("2006-01-02 15:04:05")

	if upOpts.Follow {
		logger.Print("Following logs for project: " + o.projectName)
		return o.FollowLogs(deployTime, "", false)
	}

	logger.Success("Successfully built project images: " + o.projectName)
	return nil
}

func (o *Orchestrator) getProjectState() (deploy.ProjectState, bool) {
	sm, err := o.newState()
	if err != nil {
		return deploy.ProjectState{}, false
	}
	return sm.GetProject(o.projectName)
}

// ownershipCheck returns the D8 ownership predicate: a quadlet file belongs
// to this project when the state file lists it, or its project label matches,
// or (fallback) its name prefix matches and no registered sibling project
// ("app" vs "app-db") claims it.
func (o *Orchestrator) ownershipCheck() func(name string) bool {
	var store deploy.StateStore
	if sm, err := o.newState(); err == nil {
		store = sm
	}
	return func(name string) bool {
		return deploy.OwnedByProject(store, name, o.projectName)
	}
}

// rollbackDeploy reverts the quadlet files and baseline touched by a reconcile
// back to their pre-deploy state, so a failed deploy leaves the previous
// deployment intact instead of tearing it down. Every error is logged; units
// that were already started are stopped best effort (CLI-21).
func (o *Orchestrator) rollbackDeploy(plan reconcile.Plan, priorState deploy.ProjectState, hadPriorState bool) {
	for _, fp := range plan.Files {
		if fp.Status == reconcile.StatusUnchanged {
			continue
		}
		switch fp.Status {
		case reconcile.StatusCreated:
			if err := os.Remove(fp.TargetPath); err != nil && !os.IsNotExist(err) {
				logger.Warn("rollback: failed to remove " + fp.TargetPath + ": " + err.Error())
			}
		case reconcile.StatusChanged:
			if err := os.WriteFile(fp.TargetPath, []byte(fp.OldContent), 0644); err != nil {
				logger.Warn("rollback: failed to restore " + fp.TargetPath + ": " + err.Error())
			}
		case reconcile.StatusRemoved:
			if fp.OldContent != "" {
				if err := os.WriteFile(fp.TargetPath, []byte(fp.OldContent), 0644); err != nil {
					logger.Warn("rollback: failed to restore " + fp.TargetPath + ": " + err.Error())
				}
			}
		}
		if fp.OldBaseline != "" {
			if err := os.WriteFile(fp.BasePath, []byte(fp.OldBaseline), 0644); err != nil {
				logger.Warn("rollback: failed to restore baseline " + fp.BasePath + ": " + err.Error())
			}
		} else {
			if err := os.Remove(fp.BasePath); err != nil && !os.IsNotExist(err) {
				logger.Warn("rollback: failed to remove baseline " + fp.BasePath + ": " + err.Error())
			}
		}
	}
	if sm, err := o.newState(); err == nil {
		if hadPriorState {
			if err := sm.RegisterProject(priorState); err != nil {
				logger.Warn("rollback: failed to restore project state: " + err.Error())
			}
		} else if err := sm.UnregisterProject(o.projectName); err != nil {
			logger.Warn("rollback: failed to unregister project: " + err.Error())
		}
	} else {
		logger.Warn("rollback: failed to access project state: " + err.Error())
	}

	// Stop container units that were started before the failure.
	if dbusMgr, err := o.newSystemd(); err == nil {
		defer dbusMgr.Close()
		for _, fp := range plan.Files {
			if fp.Status == reconcile.StatusCreated && strings.HasSuffix(fp.TargetPath, ".container") {
				if err := dbusMgr.StopUnit(ContainerFileToUnitName(fp.TargetPath)); err != nil {
					logger.Warn("rollback: failed to stop started unit: " + err.Error())
				}
			}
		}
		if err := dbusMgr.ReloadDaemon(); err != nil {
			logger.Warn("rollback: failed to reload systemd: " + err.Error())
		}
	}
}

func (o *Orchestrator) ensureProjectDeployed() (deploy.StateStore, deploy.ProjectState, error) {
	stateMgr, err := o.newState()
	if err != nil {
		return nil, deploy.ProjectState{}, fmt.Errorf("failed to initialize state manager: %w", err)
	}

	state, exists := stateMgr.GetProject(o.projectName)
	if !exists {
		return nil, deploy.ProjectState{}, fmt.Errorf("project %s is not deployed", o.projectName)
	}

	return stateMgr, state, nil
}

func (o *Orchestrator) projectDeployed() bool {
	stateMgr, err := o.newState()
	if err != nil {
		return false
	}
	_, exists := stateMgr.GetProject(o.projectName)
	return exists
}

func noColorDisabled() bool {
	_, found := os.LookupEnv("NO_COLOR")
	return found
}

func colorizeDiff(diff string) string {
	if !isStdoutInteractive() || noColorDisabled() {
		return diff
	}

	const (
		reset = "\033[0m"
		red   = "\033[31m"
		green = "\033[32m"
		cyan  = "\033[36m"
		bold  = "\033[1m"
	)

	lines := strings.Split(diff, "\n")
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			b.WriteString(bold + line + reset)
		case strings.HasPrefix(line, "@@"):
			b.WriteString(cyan + line + reset)
		case strings.HasPrefix(line, "+"):
			b.WriteString(green + line + reset)
		case strings.HasPrefix(line, "-"):
			b.WriteString(red + line + reset)
		default:
			b.WriteString(line)
		}
	}
	return b.String()
}

func confirmUpdate() (bool, error) {
	fmt.Print("Apply changes? [y/N]: ")
	reader := bufio.NewReader(os.Stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false, fmt.Errorf("failed to read input: %w", err)
	}
	response = strings.TrimSpace(strings.ToLower(response))
	return response == "y" || response == "yes", nil
}

func ContainerFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, ".container") + ".service"
}

func NetworkFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	nameWithoutExt := strings.TrimSuffix(base, ".network")
	return nameWithoutExt + "-network.service"
}

func VolumeFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	nameWithoutExt := strings.TrimSuffix(base, ".volume")
	return nameWithoutExt + "-volume.service"
}

func ImageFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	nameWithoutExt := strings.TrimSuffix(base, ".image")
	return nameWithoutExt + "-image.service"
}

func BuildFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	nameWithoutExt := strings.TrimSuffix(base, ".build")
	return nameWithoutExt + "-build.service"
}

func CQSecretFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, ".cq-secret") + "-secret.service"
}

func CQImageFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, ".cq-image") + "-image.service"
}

func CQBuildFileToUnitName(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, ".cq-build") + "-build.service"
}

func validateProjectName(name string) error {
	if name == "" {
		return fmt.Errorf("project name cannot be empty")
	}
	if strings.HasPrefix(name, ".") {
		return fmt.Errorf("project name cannot start with '.'")
	}
	if name == ".." {
		return fmt.Errorf("invalid project name: '..'")
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return fmt.Errorf("project name %q contains invalid character: %q (only letters, digits, hyphens, and underscores are allowed)", name, r)
		}
	}
	return nil
}

// sanitizeProjectName converts a directory basename to a compose-style
// project name: lowercased, invalid characters replaced with '-' (CLI-15).
func sanitizeProjectName(name string) string {
	name = strings.ToLower(name)
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// resolveComposeFile resolves the compose file: an explicit -f path, then
// COMPOSE_FILE (single path), then the current directory (CLI-6). An explicit
// path that does not exist is an error, not a silent cwd fallback.
func (o *Orchestrator) resolveComposeFile() (string, error) {
	if o.composePath != "" {
		info, err := os.Stat(o.composePath)
		if err != nil {
			return "", fmt.Errorf("compose file %q not found", o.composePath)
		}
		if info.IsDir() {
			found := findComposeFile(o.composePath)
			if found == "" {
				return "", fmt.Errorf("no compose file found in %s (looked for compose.yaml, compose.yml, docker-compose.yaml, docker-compose.yml, podman-compose.yaml, podman-compose.yml)", o.composePath)
			}
			return found, nil
		}
		return o.composePath, nil
	}

	if envPath := os.Getenv("COMPOSE_FILE"); envPath != "" {
		if strings.Contains(envPath, ":") {
			return "", fmt.Errorf("multiple compose files in COMPOSE_FILE are not supported yet")
		}
		info, err := os.Stat(envPath)
		if err != nil {
			return "", fmt.Errorf("compose file %q from COMPOSE_FILE not found", envPath)
		}
		if info.IsDir() {
			found := findComposeFile(envPath)
			if found == "" {
				return "", fmt.Errorf("no compose file found in %s (from COMPOSE_FILE)", envPath)
			}
			return found, nil
		}
		return envPath, nil
	}

	return findComposeFile(o.cwd), nil
}

// resolveComposeFileLenient is the old signature for inspection commands that
// re-parse the compose file opportunistically and ignore errors (CLI-7).
func (o *Orchestrator) resolveComposeFileLenient() string {
	f, err := o.resolveComposeFile()
	if err != nil {
		return ""
	}
	return f
}

// sourcePath returns the directory recorded as the project source: the
// resolved compose file's directory when a deployment ran, else the cwd.
func (o *Orchestrator) sourcePath() string {
	if o.resolvedComposeDir != "" {
		return o.resolvedComposeDir
	}
	return o.cwd
}

func findComposeFile(dir string) string {
	candidates := []string{
		"compose.yaml",
		"compose.yml",
		"docker-compose.yaml",
		"docker-compose.yml",
		"podman-compose.yaml",
		"podman-compose.yml",
	}
	for _, name := range candidates {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func resolveSecretsDir(projectName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dataDir := os.Getenv("XDG_DATA_HOME")
	if dataDir == "" {
		dataDir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dataDir, "comquad", "secrets", projectName), nil
}

func resolveStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	stateDir := os.Getenv("XDG_STATE_HOME")
	if stateDir == "" {
		stateDir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(stateDir, "comquad"), nil
}

func resolveBaselineDir(projectName string) (string, error) {
	stateDir, err := resolveStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(stateDir, "baseline", projectName), nil
}

func resolveBuildCacheDir(projectName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cacheDir := os.Getenv("XDG_CACHE_HOME")
	if cacheDir == "" {
		cacheDir = filepath.Join(home, ".cache")
	}
	return filepath.Join(cacheDir, "comquad", "builds", projectName), nil
}

func (o *Orchestrator) loadComposeProject(composePath string) (*composetypes.Project, error) {
	absPath, err := filepath.Abs(composePath)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)

	projectOpts, err := cli.NewProjectOptions(
		[]string{absPath},
		cli.WithOsEnv,
		cli.WithDotEnv,
		cli.WithWorkingDirectory(dir),
		cli.WithDefaultProfiles(o.profiles...),
	)
	if err != nil {
		return nil, err
	}

	return projectOpts.LoadProject(context.Background())
}
