package orchestrator

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
	"github.com/Inoriol/comquad/compose2quadlet/mapper"
	"github.com/Inoriol/comquad/compose2quadlet/pseudo"
	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
	"github.com/Inoriol/comquad/internal/reconcile"
)

// preparedDeployment holds the shared prepare phase of Up, Build and Pull:
// everything from compose file resolution through the reconciliation plan.
type preparedDeployment struct {
	composeFile    string
	units          []c2q.QuadletUnit
	targetDir      string
	systemdUnitDir string
	baselineDir    string
	prefix         string
	plan           reconcile.Plan
	autoNSRange    *deploy.AutoNSRange
	pullStrategy   string
	dryRun         bool
}

// prepareDeployment resolves the compose file, checks prerequisites,
// transpiles the compose project into quadlet units, and computes the
// reconciliation plan. When dryRun is true it prints the plan and stops.
func (o *Orchestrator) prepareDeployment(pullStrategy string, dryRun bool) (*preparedDeployment, error) {
	if !output.IsJSONMode() {
		logger.Action("Reading compose file...")
	}
	composeFile, err := o.resolveComposeFile()
	if err != nil {
		return nil, err
	}
	if composeFile == "" {
		return nil, fmt.Errorf("no compose file found in current directory (looked for compose.yaml, compose.yml, docker-compose.yaml, docker-compose.yml, podman-compose.yaml, podman-compose.yml)")
	}
	o.resolvedComposeDir = filepath.Dir(composeFile)

	if !dryRun {
		if !output.IsJSONMode() {
			logger.Action("Checking prerequisites...")
		}
		if err := deploy.ValidatePodmanVersion(); err != nil {
			return nil, fmt.Errorf("prerequisite check failed: %w", err)
		}
	}

	podmanVersion, versionErr := deploy.DetectPodmanVersion()
	if versionErr != nil {
		if !dryRun && !output.IsJSONMode() {
			logger.Warn("could not detect podman version, assuming latest: " + versionErr.Error())
		}
	}

	targetDir, err := o.resolveTargetDir()
	if err != nil {
		return nil, err
	}

	systemdUnitDir, err := o.resolveSystemdUnitDir()
	if err != nil {
		return nil, err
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
		logger.Action("SELinux detected, adding :z/:Z labels to volumes")
	}

	secretsDir, err := resolveSecretsDir(o.projectName)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve secrets directory: %w", err)
	}

	buildCacheDir, err := resolveBuildCacheDir(o.projectName)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve build cache directory: %w", err)
	}

	autoNSEnabled := os.Getenv("COMQUAD_AUTONS") == "1"
	var autoNSRange *deploy.AutoNSRange
	if autoNSEnabled {
		if isRootless {
			return nil, fmt.Errorf("COMQUAD_AUTONS=1 is only supported in rootful mode")
		}
		if versionErr == nil && !podmanVersion.AtLeast(4, 4) {
			return nil, fmt.Errorf("AutoNS requires podman >= 4.4.0 for idmap volume support")
		}
		if err := deploy.ValidateContainersEntry(); err != nil {
			return nil, err
		}

		subuidEntries, err := deploy.ParseSubuid()
		if err != nil {
			return nil, fmt.Errorf("failed to parse /etc/subuid: %w", err)
		}

		stateMgr, stateErr := o.newState()
		if stateErr != nil {
			// An unreadable state could hand out a UID range that is
			// already in use; fail loudly instead (CLI-21).
			return nil, fmt.Errorf("AutoNS requires the project state to allocate UID ranges: %w", stateErr)
		}
		usedBases := deploy.CollectUsedBases(stateMgr.ListProjects())
		stackBase, err := deploy.AllocateStackRange(subuidEntries, usedBases)
		if err != nil {
			return nil, err
		}

		composeProject, err := o.loadComposeProject(composeFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load compose project for AutoNS anchor selection: %w", err)
		}
		anchor := mapper.SelectAnchor(composeProject.Services)
		if anchor == "" {
			return nil, fmt.Errorf("AutoNS: no services found in compose file for anchor selection")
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
	if dryRun {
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
		return nil, fmt.Errorf("transpilation failed: %w", err)
	}

	runtimeSecretsDir, err := deploy.ResolveRuntimeSecretsDir()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve runtime secrets directory: %w", err)
	}
	units = pseudo.ConvertPseudoUnits(units, runtimeSecretsDir)

	strat, err := ParsePullStrategy(pullStrategy)
	if err != nil {
		return nil, err
	}
	setPolicyOnImageUnits(units, strat)
	setPolicyOnBuildUnits(units, strat)
	if versionErr == nil && !podmanVersion.AtLeast(5, 6) {
		if !output.IsJSONMode() {
			logger.Info("Policy= in .image units requires podman >= 5.6.0 — pull strategy may not be enforced")
		}
	}

	baselineDir, err := resolveBaselineDir(o.projectName)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve baseline directory: %w", err)
	}

	prefix := "cq-" + o.projectName + "-"
	plan, err := reconcile.ComputeOwned(targetDir, systemdUnitDir, baselineDir, prefix, units, o.ownershipCheck())
	if err != nil {
		return nil, fmt.Errorf("computing changes: %w", err)
	}

	prepared := &preparedDeployment{
		composeFile:    composeFile,
		units:          units,
		targetDir:      targetDir,
		systemdUnitDir: systemdUnitDir,
		baselineDir:    baselineDir,
		prefix:         prefix,
		plan:           plan,
		autoNSRange:    autoNSRange,
		pullStrategy:   pullStrategy,
		dryRun:         dryRun,
	}

	if dryRun {
		if err := o.printDryRun(units, targetDir, pullStrategy, plan); err != nil {
			return nil, err
		}
	}

	return prepared, nil
}

// appliedDeployment holds the shared apply phase results.
type appliedDeployment struct {
	result        reconcile.Result
	projectFiles  []string
	priorState    deploy.ProjectState
	hadPriorState bool
}

// rollback undoes an applied deployment after a later failure.
func (a *appliedDeployment) rollback(o *Orchestrator, prepared *preparedDeployment) {
	o.rollbackDeploy(prepared.plan, a.priorState, a.hadPriorState)
}

// applyDeployment shows the diff and asks for confirmation when showDiff is
// set and changes exist, then applies the plan: writes files, updates the
// baseline, registers state, and prepares units. On failure the touched
// files and baselines are rolled back.
func (o *Orchestrator) applyDeployment(prepared *preparedDeployment, showDiff bool) (*appliedDeployment, error) {
	if !prepared.dryRun && showDiff && !logger.IsQuiet() && o.projectDeployed() && prepared.plan.HasChanges() {
		if output.IsJSONMode() {
			// In JSON mode, skip diff and confirmation
		} else {
			fmt.Print(colorizeDiff(prepared.plan.Diff()))
			if isStdinInteractive() {
				proceed, err := confirmUpdate()
				if err != nil {
					return nil, err
				}
				if !proceed {
					logger.Print("Update cancelled — no changes applied.")
					return nil, nil
				}
			} else {
				// Never apply changes without confirmation from a script
				// or CI run (CLI-17).
				return nil, fmt.Errorf("changes detected but stdin is not interactive; re-run with --no-diff to apply without confirmation")
			}
		}
	}

	if !output.IsJSONMode() {
		logger.Action("Reconciling quadlet files...")
	}
	result, err := reconcile.Apply(prepared.targetDir, prepared.systemdUnitDir, prepared.baselineDir, prepared.plan)
	if err != nil {
		return nil, fmt.Errorf("reconciling quadlet files: %w", err)
	}
	o.reportReconcile(result)

	priorState, hadPriorState := o.getProjectState()

	projectFiles, err := o.collectProjectFiles(prepared.targetDir, prepared.systemdUnitDir)
	if err != nil {
		o.rollbackDeploy(prepared.plan, priorState, hadPriorState)
		return nil, err
	}

	if err := o.copyPseudoQuadlets(projectFiles); err != nil {
		o.rollbackDeploy(prepared.plan, priorState, hadPriorState)
		return nil, err
	}

	if err := o.registerState(projectFiles, prepared.autoNSRange); err != nil {
		o.rollbackDeploy(prepared.plan, priorState, hadPriorState)
		return nil, err
	}

	if !output.IsJSONMode() {
		logger.Action("Preparing units...")
	}
	if err := o.prepareUnits(projectFiles, result); err != nil {
		o.rollbackDeploy(prepared.plan, priorState, hadPriorState)
		return nil, err
	}

	return &appliedDeployment{result: result, projectFiles: projectFiles, priorState: priorState, hadPriorState: hadPriorState}, nil
}

// imagesFromProjectFiles returns the image unit short names in projectFiles.
func imagesFromProjectFiles(projectFiles []string, prefix string) []string {
	var images []string
	for _, f := range projectFiles {
		if strings.HasSuffix(f, ".image") {
			name := strings.TrimSuffix(filepath.Base(f), ".image")
			name = strings.TrimPrefix(name, prefix)
			images = append(images, name)
		}
	}
	return images
}
