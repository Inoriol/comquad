package orchestrator

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
	"github.com/Inoriol/comquad/compose2quadlet/mapper"
	"github.com/Inoriol/comquad/compose2quadlet/pseudo"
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
		projectName = filepath.Base(cwd)
	}

	if err := validateProjectName(projectName); err != nil {
		return nil, err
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
		newJournalCmd: func(name string, args ...string) *exec.Cmd {
			return exec.Command(name, args...)
		},
	}, nil
}

func (o *Orchestrator) ProjectName() string {
	return o.projectName
}

func (o *Orchestrator) Up(upOpts UpOptions) error {
	if !output.IsJSONMode() {
		logger.Action("Reading compose file...")
	}
	composeFile := o.resolveComposeFile()
	if composeFile == "" {
		return fmt.Errorf("no compose file found in current directory (looked for compose.yaml, compose.yml, docker-compose.yaml, docker-compose.yml, podman-compose.yaml, podman-compose.yml)")
	}

	if !upOpts.DryRun && !deploy.StateFileExists() {
		if !output.IsJSONMode() {
			logger.Action("First deployment detected — checking prerequisites...")
		}
		if err := deploy.ValidatePodmanVersion(); err != nil {
			return fmt.Errorf("prerequisite check failed: %w", err)
		}
	}

	podmanVersion, versionErr := deploy.DetectPodmanVersion()
	if versionErr != nil {
		if !upOpts.DryRun && !output.IsJSONMode() {
			logger.Warn("could not detect podman version, assuming latest: " + versionErr.Error())
		}
	}

	targetDir, err := o.resolveTargetDir()
	if err != nil {
		return err
	}

	systemdUnitDir, err := o.resolveSystemdUnitDir()
	if err != nil {
		return err
	}

	isRootless := deploy.IsRootless()
	selinuxEnabled := deploy.IsSELinuxEnabled()

	portOffset := 0
	if isRootless {
		portOffset = defaultPortOffset
		if envOffset := os.Getenv("ROOTLESS_PORT_OFFSET"); envOffset != "" {
			if parsed, err := strconv.Atoi(envOffset); err == nil && parsed > 0 {
				portOffset = parsed
			}
		}
	}

	if selinuxEnabled && !output.IsJSONMode() {
		logger.Action(fmt.Sprintf("SELinux detected, adding :z/:Z labels to volumes"))
	}

	secretsDir, err := resolveSecretsDir(o.projectName)
	if err != nil {
		return fmt.Errorf("failed to resolve secrets directory: %w", err)
	}

	buildCacheDir, err := resolveBuildCacheDir(o.projectName)
	if err != nil {
		return fmt.Errorf("failed to resolve build cache directory: %w", err)
	}

	autoNSEnabled := os.Getenv("COMQUAD_AUTONS") == "1"
	var autoNSRange *deploy.AutoNSRange
	if autoNSEnabled {
		if isRootless {
			return fmt.Errorf("COMQUAD_AUTONS=1 is only supported in rootful mode")
		}
		if versionErr == nil && !podmanVersion.AtLeast(4, 4) {
			return fmt.Errorf("AutoNS requires podman >= 4.4.0 for idmap volume support")
		}
		if err := deploy.ValidateContainersEntry(); err != nil {
			return err
		}

		subuidEntries, err := deploy.ParseSubuid()
		if err != nil {
			return fmt.Errorf("failed to parse /etc/subuid: %w", err)
		}

		stateMgr, stateErr := o.newState()
		var usedBases []int
		if stateErr == nil {
			usedBases = deploy.CollectUsedBases(stateMgr.ListProjects())
		}
		stackBase, err := deploy.AllocateStackRange(subuidEntries, usedBases)
		if err != nil {
			return err
		}

		composeProject, err := o.loadComposeProject(composeFile)
		if err != nil {
			return fmt.Errorf("failed to load compose project for AutoNS anchor selection: %w", err)
		}
		anchor := mapper.SelectAnchor(composeProject.Services)
		if anchor == "" {
			return fmt.Errorf("AutoNS: no services found in compose file for anchor selection")
		}

		autoNSRange = &deploy.AutoNSRange{
			BaseUID: stackBase,
			Size:    deploy.AutoNSRangeSize,
			Anchor:  anchor,
		}

		if !output.IsJSONMode() {
			logger.Action(fmt.Sprintf("AutoNS enabled: anchor=%s, uid_base=%d", anchor, stackBase))
		}
	}

	opts := []c2q.TranspileOption{
		c2q.WithProjectName(o.projectName),
		c2q.WithLabels(map[string]string{
			"com.comquad.managed": "true",
			"com.comquad.project": o.projectName,
		}),
		c2q.WithAutoUpdate(),
		c2q.WithSecretsDirectory(secretsDir),
		c2q.WithBuildCacheDir(buildCacheDir),
		c2q.WithDockerfileNormalization(),
		c2q.WithoutServiceName(),
	}

	if autoNSEnabled {
		opts = append(opts, c2q.WithAutoNS(autoNSRange.BaseUID, autoNSRange.Anchor))
	}

	if versionErr == nil {
		opts = append(opts, c2q.WithPodmanVersion(podmanVersion))
	}

	if portOffset > 0 {
		opts = append(opts, c2q.WithPortOffset(portOffset))
		if !output.IsJSONMode() {
			logger.Action(fmt.Sprintf("Applied port offset %d for rootless mode", portOffset))
		}
	}
	if !output.IsJSONMode() {
		opts = append(opts, c2q.WithInfo(logger.Action))
	}
	if !selinuxEnabled {
		opts = append(opts, c2q.WithoutSELinux())
	}
	if upOpts.DryRun {
		opts = append(opts, c2q.WithDryRun())
	}
	if os.Getenv("COMQUAD_SKIP_REGISTRY_NORMALIZATION") != "" {
		opts = append(opts, c2q.WithoutImageNormalization())
	}
	if os.Getenv("COMQUAD_SYSTEMD_SPECIFIERS") != "" {
		opts = append(opts, c2q.WithSystemdSpecifiers())
	}
	if len(o.profiles) > 0 {
		opts = append(opts, c2q.WithProfiles(o.profiles))
	}

	if !output.IsJSONMode() {
		logger.Action("Transpiling compose configuration...")
	}
	units, err := c2q.TranspileFile(composeFile, opts...)
	if err != nil {
		return fmt.Errorf("transpilation failed: %w", err)
	}

	runtimeSecretsDir, err := deploy.ResolveRuntimeSecretsDir()
	if err != nil {
		return fmt.Errorf("failed to resolve runtime secrets directory: %w", err)
	}
	units = pseudo.ConvertPseudoUnits(units, runtimeSecretsDir)

	strat, err := ParsePullStrategy(upOpts.PullStrategy)
	if err != nil {
		return err
	}
	setPolicyOnImageUnits(units, strat)
	if versionErr == nil && !podmanVersion.AtLeast(5, 6) {
		if !output.IsJSONMode() {
			logger.Info("Policy= in .image units requires podman >= 5.6.0 — pull strategy may not be enforced")
		}
	}

	baselineDir, err := resolveBaselineDir(o.projectName)
	if err != nil {
		return fmt.Errorf("failed to resolve baseline directory: %w", err)
	}

	prefix := "cq-" + o.projectName + "-"
	plan, err := reconcile.ComputeOwned(targetDir, systemdUnitDir, baselineDir, prefix, units, o.ownershipCheck())
	if err != nil {
		return fmt.Errorf("computing changes: %w", err)
	}

	if upOpts.DryRun {
		return o.printDryRun(units, targetDir, upOpts.PullStrategy, plan)
	}

	if !upOpts.NoDiff && o.projectDeployed() && plan.HasChanges() {
		if output.IsJSONMode() {
			// In JSON mode, skip diff and confirmation
		} else {
			fmt.Print(colorizeDiff(plan.Diff()))
			if isTerminal(os.Stdin) {
				proceed, err := confirmUpdate()
				if err != nil {
					return err
				}
				if !proceed {
					logger.Print("Update cancelled — no changes applied.")
					return nil
				}
			}
		}
	}

	if !output.IsJSONMode() {
		logger.Action("Reconciling quadlet files...")
	}
	result, err := reconcile.Apply(targetDir, systemdUnitDir, baselineDir, plan)
	if err != nil {
		return fmt.Errorf("reconciling quadlet files: %w", err)
	}
	o.reportReconcile(result)

	projectFiles, err := o.collectProjectFiles(targetDir, systemdUnitDir)
	if err != nil {
		return err
	}

	if err := o.copyPseudoQuadlets(projectFiles); err != nil {
		return err
	}

	priorState, hadPriorState := o.getProjectState()

	if err := o.registerState(projectFiles, autoNSRange); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return err
	}

	if !output.IsJSONMode() {
		logger.Action("Preparing units...")
	}
	if err := o.prepareUnits(projectFiles, result); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return err
	}

	if !output.IsJSONMode() {
		logger.Action("Handling images...")
	}
	if err := o.handleImages(projectFiles, units, upOpts.PullStrategy); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return err
	}

	if !upOpts.SkipBuild {
		if !output.IsJSONMode() {
			logger.Action("Handling builds...")
		}
		if err := o.handleBuilds(projectFiles); err != nil {
			o.rollbackDeploy(plan, priorState, hadPriorState)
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
		SourcePath:   composeFile,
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
		if autoNSRange != nil {
			anchorSvc = autoNSRange.Anchor
		}
		if err := o.startContainers(projectFiles, result, anchorSvc); err != nil {
			o.rollbackDeploy(plan, priorState, hadPriorState)
			return fmt.Errorf("failed to start services: %w", err)
		}

		if output.IsJSONMode() {
			return output.PrintJSON(upData)
		}

		logger.Success("Successfully deployed project: " + o.projectName)
		return <-logErrCh
	}

	if !output.IsJSONMode() {
		logger.Action("Starting services...")
	}
	anchorSvc := ""
	if autoNSRange != nil {
		anchorSvc = autoNSRange.Anchor
	}
	if err := o.startContainers(projectFiles, result, anchorSvc); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return fmt.Errorf("failed to start services: %w", err)
	}

	if output.IsJSONMode() {
		return output.PrintJSON(upData)
	}

	logger.Success("Successfully deployed project: " + o.projectName)
	return nil
}

func (o *Orchestrator) Build(upOpts UpOptions) error {
	logger.Action("Reading compose file...")
	composeFile := o.resolveComposeFile()
	if composeFile == "" {
		return fmt.Errorf("no compose file found in current directory (looked for compose.yaml, compose.yml, docker-compose.yaml, docker-compose.yml, podman-compose.yaml, podman-compose.yml)")
	}

	if !upOpts.DryRun && !deploy.StateFileExists() {
		logger.Action("First deployment detected — checking prerequisites...")
		if err := deploy.ValidatePodmanVersion(); err != nil {
			return fmt.Errorf("prerequisite check failed: %w", err)
		}
	}

	podmanVersion, versionErr := deploy.DetectPodmanVersion()
	if versionErr != nil {
		if !upOpts.DryRun {
			logger.Warn("could not detect podman version, assuming latest: " + versionErr.Error())
		}
	}

	targetDir, err := o.resolveTargetDir()
	if err != nil {
		return err
	}

	systemdUnitDir, err := o.resolveSystemdUnitDir()
	if err != nil {
		return err
	}

	isRootless := deploy.IsRootless()
	selinuxEnabled := deploy.IsSELinuxEnabled()

	portOffset := 0
	if isRootless {
		portOffset = defaultPortOffset
		if envOffset := os.Getenv("ROOTLESS_PORT_OFFSET"); envOffset != "" {
			if parsed, err := strconv.Atoi(envOffset); err == nil && parsed > 0 {
				portOffset = parsed
			}
		}
	}

	if selinuxEnabled {
		logger.Action(fmt.Sprintf("SELinux detected, adding :z/:Z labels to volumes"))
	}

	secretsDir, err := resolveSecretsDir(o.projectName)
	if err != nil {
		return fmt.Errorf("failed to resolve secrets directory: %w", err)
	}

	buildCacheDir, err := resolveBuildCacheDir(o.projectName)
	if err != nil {
		return fmt.Errorf("failed to resolve build cache directory: %w", err)
	}

	autoNSEnabled := os.Getenv("COMQUAD_AUTONS") == "1"
	var autoNSRange *deploy.AutoNSRange
	if autoNSEnabled {
		if isRootless {
			return fmt.Errorf("COMQUAD_AUTONS=1 is only supported in rootful mode")
		}
		if versionErr == nil && !podmanVersion.AtLeast(4, 4) {
			return fmt.Errorf("AutoNS requires podman >= 4.4.0 for idmap volume support")
		}
		if err := deploy.ValidateContainersEntry(); err != nil {
			return err
		}

		subuidEntries, err := deploy.ParseSubuid()
		if err != nil {
			return fmt.Errorf("failed to parse /etc/subuid: %w", err)
		}

		stateMgr, stateErr := o.newState()
		var usedBases []int
		if stateErr == nil {
			usedBases = deploy.CollectUsedBases(stateMgr.ListProjects())
		}
		stackBase, err := deploy.AllocateStackRange(subuidEntries, usedBases)
		if err != nil {
			return err
		}

		composeProject, err := o.loadComposeProject(composeFile)
		if err != nil {
			return fmt.Errorf("failed to load compose project for AutoNS anchor selection: %w", err)
		}
		anchor := mapper.SelectAnchor(composeProject.Services)
		if anchor == "" {
			return fmt.Errorf("AutoNS: no services found in compose file for anchor selection")
		}

		autoNSRange = &deploy.AutoNSRange{
			BaseUID: stackBase,
			Size:    deploy.AutoNSRangeSize,
			Anchor:  anchor,
		}

		logger.Action(fmt.Sprintf("AutoNS enabled: anchor=%s, uid_base=%d", anchor, stackBase))
	}

	opts := []c2q.TranspileOption{
		c2q.WithProjectName(o.projectName),
		c2q.WithLabels(map[string]string{
			"com.comquad.managed": "true",
			"com.comquad.project": o.projectName,
		}),
		c2q.WithSecretsDirectory(secretsDir),
		c2q.WithBuildCacheDir(buildCacheDir),
		c2q.WithDockerfileNormalization(),
		c2q.WithoutServiceName(),
	}

	if autoNSEnabled {
		opts = append(opts, c2q.WithAutoNS(autoNSRange.BaseUID, autoNSRange.Anchor))
	}

	if versionErr == nil {
		opts = append(opts, c2q.WithPodmanVersion(podmanVersion))
	}

	if portOffset > 0 {
		opts = append(opts, c2q.WithPortOffset(portOffset))
		logger.Action(fmt.Sprintf("Applied port offset %d for rootless mode", portOffset))
	}
	opts = append(opts, c2q.WithInfo(logger.Action))
	if !selinuxEnabled {
		opts = append(opts, c2q.WithoutSELinux())
	}
	if upOpts.DryRun {
		opts = append(opts, c2q.WithDryRun())
	}
	if os.Getenv("COMQUAD_SKIP_REGISTRY_NORMALIZATION") != "" {
		opts = append(opts, c2q.WithoutImageNormalization())
	}
	if os.Getenv("COMQUAD_SYSTEMD_SPECIFIERS") != "" {
		opts = append(opts, c2q.WithSystemdSpecifiers())
	}
	if len(o.profiles) > 0 {
		opts = append(opts, c2q.WithProfiles(o.profiles))
	}

	logger.Action("Transpiling compose configuration...")
	units, err := c2q.TranspileFile(composeFile, opts...)
	if err != nil {
		return fmt.Errorf("transpilation failed: %w", err)
	}

	runtimeSecretsDir, err := deploy.ResolveRuntimeSecretsDir()
	if err != nil {
		return fmt.Errorf("failed to resolve runtime secrets directory: %w", err)
	}
	units = pseudo.ConvertPseudoUnits(units, runtimeSecretsDir)

	strat, err := ParsePullStrategy(upOpts.PullStrategy)
	if err != nil {
		return err
	}
	setPolicyOnImageUnits(units, strat)
	if versionErr == nil && !podmanVersion.AtLeast(5, 6) {
		logger.Info("Policy= in .image units requires podman >= 5.6.0 — pull strategy may not be enforced")
	}

	baselineDir, err := resolveBaselineDir(o.projectName)
	if err != nil {
		return fmt.Errorf("failed to resolve baseline directory: %w", err)
	}

	prefix := "cq-" + o.projectName + "-"
	plan, err := reconcile.ComputeOwned(targetDir, systemdUnitDir, baselineDir, prefix, units, o.ownershipCheck())
	if err != nil {
		return fmt.Errorf("computing changes: %w", err)
	}

	if upOpts.DryRun {
		return o.printDryRun(units, targetDir, upOpts.PullStrategy, plan)
	}

	if !upOpts.NoDiff && o.projectDeployed() && plan.HasChanges() {
		fmt.Print(colorizeDiff(plan.Diff()))
		if isTerminal(os.Stdin) {
			proceed, err := confirmUpdate()
			if err != nil {
				return err
			}
			if !proceed {
				logger.Print("Update cancelled — no changes applied.")
				return nil
			}
		}
	}

	logger.Action("Reconciling quadlet files...")
	result, err := reconcile.Apply(targetDir, systemdUnitDir, baselineDir, plan)
	if err != nil {
		return fmt.Errorf("reconciling quadlet files: %w", err)
	}
	o.reportReconcile(result)

	projectFiles, err := o.collectProjectFiles(targetDir, systemdUnitDir)
	if err != nil {
		return err
	}

	if err := o.copyPseudoQuadlets(projectFiles); err != nil {
		return err
	}

	priorState, hadPriorState := o.getProjectState()

	if err := o.registerState(projectFiles, autoNSRange); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return err
	}

	logger.Action("Preparing units...")
	if err := o.prepareUnits(projectFiles, result); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return err
	}

	logger.Action("Handling images...")
	if err := o.handleImages(projectFiles, units, upOpts.PullStrategy); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
		return err
	}

	logger.Action("Handling builds...")
	if err := o.handleBuilds(projectFiles); err != nil {
		o.rollbackDeploy(plan, priorState, hadPriorState)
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
// deployment intact instead of tearing it down.
func (o *Orchestrator) rollbackDeploy(plan reconcile.Plan, priorState deploy.ProjectState, hadPriorState bool) {
	for _, fp := range plan.Files {
		if fp.Status == reconcile.StatusUnchanged {
			continue
		}
		switch fp.Status {
		case reconcile.StatusCreated:
			os.Remove(fp.TargetPath)
		case reconcile.StatusChanged:
			os.WriteFile(fp.TargetPath, []byte(fp.OldContent), 0644)
		case reconcile.StatusRemoved:
			if fp.OldContent != "" {
				os.WriteFile(fp.TargetPath, []byte(fp.OldContent), 0644)
			}
		}
		if fp.OldBaseline != "" {
			os.WriteFile(fp.BasePath, []byte(fp.OldBaseline), 0644)
		} else {
			os.Remove(fp.BasePath)
		}
	}
	if sm, err := o.newState(); err == nil {
		if hadPriorState {
			sm.RegisterProject(priorState)
		} else {
			sm.UnregisterProject(o.projectName)
		}
	}
	if dbusMgr, err := o.newSystemd(); err == nil {
		defer dbusMgr.Close()
		dbusMgr.ReloadDaemon()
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

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func noColorDisabled() bool {
	_, found := os.LookupEnv("NO_COLOR")
	return found
}

func colorizeDiff(diff string) string {
	if !isTerminal(os.Stdout) || noColorDisabled() {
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

func (o *Orchestrator) resolveComposeFile() string {
	if o.composePath != "" {
		info, err := os.Stat(o.composePath)
		if err == nil {
			if info.IsDir() {
				return findComposeFile(o.composePath)
			}
			return o.composePath
		}
	}
	return findComposeFile(o.cwd)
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
