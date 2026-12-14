package orchestrator

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
)

// Down stops all units, removes quadlet files, removes networks, and unregisters the project.
// If downOpts.RemoveVolumes is true, also removes Podman volumes.
func (o *Orchestrator) Down(downOpts DownOptions) error {
	stateMgr, state, err := o.ensureProjectDeployed()
	if err != nil {
		return err
	}

	if downOpts.DryRun {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.DownData{
				Project:         o.projectName,
				RemovedFiles:    baseNames(state.Files),
				RemovedNetworks: o.collectResources(state, ".network"),
				Success:         true,
			})
		}
		logger.Printf("Dry run: project '%s' — would:\n", o.projectName)
		logger.Printf("  Stop %d unit(s)\n", len(state.Files))
		for _, f := range state.Files {
			logger.Print("    " + filepath.Base(f))
		}
		logger.Print("  Remove quadlet files and unregister project")
		logger.Print("  Remove podman networks")
		if downOpts.RemoveVolumes {
			logger.Print("  Remove podman volumes")
		}
		return nil
	}

	dbusMgr, err := o.newSystemd()
	if err != nil {
		return fmt.Errorf("failed to connect to systemd: %w", err)
	}
	defer dbusMgr.Close()

	if err := o.stopUnits(dbusMgr, state.Files); err != nil {
		logger.Warn("Some units failed to stop: " + err.Error())
	}

	if err := o.verifyUnitsStopped(dbusMgr, state.Files); err != nil {
		return fmt.Errorf("failed to stop all container units: %w", err)
	}

	var removedNetworks []string
	for _, f := range state.Files {
		if strings.HasSuffix(f, ".network") {
			unitName := NetworkFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop network unit " + unitName + ": " + err.Error())
			}
			removedNetworks = append(removedNetworks, strings.TrimSuffix(filepath.Base(f), ".network"))
		}
	}

	var removedVolumes []string
	for _, f := range state.Files {
		if strings.HasSuffix(f, ".volume") {
			unitName := VolumeFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop volume unit " + unitName + ": " + err.Error())
			}
			removedVolumes = append(removedVolumes, strings.TrimSuffix(filepath.Base(f), ".volume"))
		}
	}

	for _, f := range state.Files {
		if strings.HasSuffix(f, ".image") {
			unitName := ImageFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop image unit " + unitName + ": " + err.Error())
			}
		}
	}

	for _, f := range state.Files {
		if strings.HasSuffix(f, ".build") {
			unitName := BuildFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop build unit " + unitName + ": " + err.Error())
			}
		}
	}

	for _, f := range state.Files {
		if strings.HasSuffix(f, ".cq-secret") {
			unitName := CQSecretFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop secret unit " + unitName + ": " + err.Error())
			}
		}
	}

	for _, f := range state.Files {
		if strings.HasSuffix(f, ".cq-image") {
			unitName := CQImageFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop pseudo-image unit " + unitName + ": " + err.Error())
			}
		}
	}

	for _, f := range state.Files {
		if strings.HasSuffix(f, ".cq-build") {
			unitName := CQBuildFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop pseudo-build unit " + unitName + ": " + err.Error())
			}
		}
	}

	for _, f := range state.Files {
		if strings.HasSuffix(f, ".timer") {
			unitName := TimerFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Disabling and stopping timer: " + unitName)
			}
			if err := dbusMgr.DisableUnit(unitName); err != nil {
				logger.Warn("Failed to disable timer " + unitName + ": " + err.Error())
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				logger.Warn("Failed to stop timer " + unitName + ": " + err.Error())
			}
		}
	}

	for _, f := range state.Files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			logger.Warn("Failed to remove file " + f + ": " + err.Error())
		}
	}

	if err := o.removePseudoQuadletServices(state.Files); err != nil {
		logger.Warn("Failed to remove pseudo-quadlet service files: " + err.Error())
	}

	if err := dbusMgr.ReloadDaemon(); err != nil {
		return fmt.Errorf("failed to reload systemd daemon: %w", err)
	}

	// Network/volume removal failures keep the project registered so the
	// removal can be retried with a later down (CLI-16).
	var removalErrs []error
	if err := o.removeNetworks(o.projectName); err != nil {
		removalErrs = append(removalErrs, fmt.Errorf("failed to remove networks: %w", err))
	}

	if downOpts.RemoveVolumes {
		if err := o.removeVolumes(o.projectName); err != nil {
			removalErrs = append(removalErrs, fmt.Errorf("failed to remove volumes: %w", err))
		}
	}

	if err := errors.Join(removalErrs...); err != nil {
		logger.Warn("Some resources could not be removed; the project stays registered for retry")
		return err
	}

	if err := stateMgr.UnregisterProject(o.projectName); err != nil {
		return fmt.Errorf("failed to unregister project: %w", err)
	}

	if secretsDir, err := resolveSecretsDir(o.projectName); err == nil {
		os.RemoveAll(secretsDir)
	}

	if runtimeSecretsDir, err := deploy.ResolveRuntimeSecretsDir(); err == nil {
		prefix := "cq-" + o.projectName + "-"
		entries, _ := os.ReadDir(runtimeSecretsDir)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), prefix) {
				os.Remove(filepath.Join(runtimeSecretsDir, entry.Name()))
			}
		}
	}

	if buildCacheDir, err := resolveBuildCacheDir(o.projectName); err == nil {
		os.RemoveAll(buildCacheDir)
	}

	if baselineDir, err := resolveBaselineDir(o.projectName); err == nil {
		os.RemoveAll(baselineDir)
	}

	if output.IsJSONMode() {
		data := &output.DownData{
			Project:         o.projectName,
			RemovedFiles:    baseNames(state.Files),
			RemovedNetworks: removedNetworks,
			Success:         true,
		}
		if downOpts.RemoveVolumes {
			data.RemovedVolumes = removedVolumes
		}
		return output.PrintJSON(data)
	}

	logger.Success("Successfully removed project: " + o.projectName)
	return nil
}

func (o *Orchestrator) collectResources(state deploy.ProjectState, suffix string) []string {
	var resources []string
	for _, f := range state.Files {
		if strings.HasSuffix(f, suffix) {
			resources = append(resources, strings.TrimSuffix(filepath.Base(f), suffix))
		}
	}
	return resources
}

func baseNames(paths []string) []string {
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(p)
	}
	return names
}

func (o *Orchestrator) stopUnits(dbusMgr deploy.SystemdClient, projectFiles []string) error {
	var errs []error
	for _, f := range projectFiles {
		if strings.HasSuffix(f, ".container") {
			unitName := ContainerFileToUnitName(f)
			if !output.IsJSONMode() {
				logger.Print("Stopping unit: " + unitName)
			}
			if err := dbusMgr.StopUnit(unitName); err != nil {
				// Continue stopping the remaining units; report everything (CLI-16).
				errs = append(errs, fmt.Errorf("failed to stop unit %s: %w", unitName, err))
			}
		}
	}

	return errors.Join(errs...)
}

func (o *Orchestrator) verifyUnitsStopped(dbusMgr deploy.SystemdClient, projectFiles []string) error {
	var activeUnits []string
	var errs []error
	for _, f := range projectFiles {
		if !strings.HasSuffix(f, ".container") {
			continue
		}
		unitName := ContainerFileToUnitName(f)
		units, err := dbusMgr.ListUnitsByNames([]string{unitName})
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to check unit %s: %w", unitName, err))
			continue
		}
		if len(units) > 0 && units[0].ActiveState == "active" {
			activeUnits = append(activeUnits, unitName)
		}
	}

	if len(activeUnits) > 0 {
		return fmt.Errorf("units still active after stop: %s", strings.Join(activeUnits, ", "))
	}

	if len(errs) > 0 {
		return fmt.Errorf("failed to verify all units stopped: %w", errors.Join(errs...))
	}

	return nil
}
