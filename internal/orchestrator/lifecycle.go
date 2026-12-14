package orchestrator

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
)

// resolveUnits resolves unit names from the project state.
// If services is empty, all container units (excluding job containers) and timer units are returned.
// If services is non-empty, only matching container units and their associated timers are returned.
func (o *Orchestrator) resolveUnits(services []string) ([]string, error) {
	_, state, err := o.ensureProjectDeployed()
	if err != nil {
		return nil, err
	}

	composeProject, _ := o.loadComposeProject(o.resolveComposeFileLenient())
	jobNames := make(map[string]bool)
	if composeProject != nil {
		for name := range composeProject.Jobs {
			jobNames[name] = true
		}
	}
	prefix := "cq-" + o.projectName + "-"

	if len(services) == 0 {
		var units []string
		for _, f := range state.Files {
			if strings.HasSuffix(f, ".timer") {
				if unitName := fileToUnitName(f); unitName != "" {
					units = append(units, unitName)
				}
				continue
			}
			if strings.HasSuffix(f, ".container") {
				containerName := strings.TrimSuffix(filepath.Base(f), ".container")
				shortName := strings.TrimPrefix(containerName, prefix)
				if jobNames[shortName] {
					continue
				}
			}
			if strings.HasSuffix(f, ".container") || strings.HasSuffix(f, ".image") || strings.HasSuffix(f, ".build") ||
				strings.HasSuffix(f, ".cq-secret") || strings.HasSuffix(f, ".cq-image") || strings.HasSuffix(f, ".cq-build") {
				if unitName := fileToUnitName(f); unitName != "" {
					units = append(units, unitName)
				}
			}
		}
		return units, nil
	}

	seen := make(map[string]struct{})
	var units []string
	for _, svc := range services {
		matches := MatchAllContainers(o.projectName, state, svc)
		for _, f := range state.Files {
			base := filepath.Base(f)
			var nameWithoutExt, ext string
			if strings.HasSuffix(base, ".image") {
				nameWithoutExt = strings.TrimSuffix(base, ".image")
				ext = ".image"
			} else if strings.HasSuffix(base, ".build") {
				nameWithoutExt = strings.TrimSuffix(base, ".build")
				ext = ".build"
			} else if strings.HasSuffix(base, ".cq-secret") {
				nameWithoutExt = strings.TrimSuffix(base, ".cq-secret")
				ext = ".cq-secret"
			} else if strings.HasSuffix(base, ".cq-image") {
				nameWithoutExt = strings.TrimSuffix(base, ".cq-image")
				ext = ".cq-image"
			} else if strings.HasSuffix(base, ".cq-build") {
				nameWithoutExt = strings.TrimSuffix(base, ".cq-build")
				ext = ".cq-build"
			} else if strings.HasSuffix(base, ".timer") {
				nameWithoutExt = strings.TrimSuffix(base, ".timer")
				ext = ".timer"
			} else {
				continue
			}
			servicePrefix := "cq-" + o.projectName + "-"
			extName := strings.TrimPrefix(ext, ".")
			if base == svc ||
				nameWithoutExt == svc ||
				svc == nameWithoutExt+"-"+extName+".service" ||
				strings.TrimSuffix(svc, ".service") == nameWithoutExt+"-"+extName ||
				strings.TrimPrefix(nameWithoutExt, servicePrefix) == svc ||
				strings.TrimPrefix(nameWithoutExt, "cq-") == svc {
				matches = append(matches, f)
			}
		}
		if jobNames[svc] {
			timerFile := prefix + svc + ".timer"
			for _, f := range state.Files {
				if f == timerFile {
					matches = append(matches, f)
				}
			}
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("no units found matching service '%s' for project '%s'", svc, o.projectName)
		}
		for _, f := range matches {
			unitName := fileToUnitName(f)
			if unitName == "" {
				continue
			}
			if _, exists := seen[unitName]; !exists {
				seen[unitName] = struct{}{}
				units = append(units, unitName)
			}
		}
	}

	return units, nil
}

// fileToUnitName converts a quadlet file path to its systemd unit name.
func fileToUnitName(f string) string {
	switch {
	case strings.HasSuffix(f, ".container"):
		return ContainerFileToUnitName(f)
	case strings.HasSuffix(f, ".network"):
		return NetworkFileToUnitName(f)
	case strings.HasSuffix(f, ".volume"):
		return VolumeFileToUnitName(f)
	case strings.HasSuffix(f, ".image"):
		return ImageFileToUnitName(f)
	case strings.HasSuffix(f, ".build"):
		return BuildFileToUnitName(f)
	case strings.HasSuffix(f, ".cq-secret"):
		return CQSecretFileToUnitName(f)
	case strings.HasSuffix(f, ".cq-image"):
		return CQImageFileToUnitName(f)
	case strings.HasSuffix(f, ".cq-build"):
		return CQBuildFileToUnitName(f)
	case strings.HasSuffix(f, ".timer"):
		return TimerFileToUnitName(f)
	default:
		return ""
	}
}

// Start starts all units for the project, or specific services if provided.
func (o *Orchestrator) Start(services []string, dryRun bool) error {
	units, err := o.resolveUnits(services)
	if err != nil {
		return err
	}

	if dryRun {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.LifecycleData{
				Action:  "start",
				Project: o.projectName,
				Units:   units,
				Success: true,
			})
		}
		logger.Printf("Dry run: would start %d unit(s):\n", len(units))
		for _, unitName := range units {
			logger.Print("  " + unitName)
		}
		return nil
	}

	dbusMgr, err := o.newSystemd()
	if err != nil {
		return err
	}
	defer dbusMgr.Close()

	for _, unitName := range units {
		if !output.IsJSONMode() {
			logger.Print("Starting unit: " + unitName)
		}
		if err := dbusMgr.StartUnit(unitName); err != nil {
			return fmt.Errorf("failed to start unit %s: %w", unitName, err)
		}
	}

	if output.IsJSONMode() {
		return output.PrintJSON(&output.LifecycleData{
			Action:  "start",
			Project: o.projectName,
			Units:   units,
			Success: true,
		})
	}

	if len(services) == 0 {
		logger.Print("Successfully started project: " + o.projectName)
	} else {
		logger.Printf("Successfully started %d unit(s) for project: %s\n", len(units), o.projectName)
	}

	return nil
}

// Stop stops all units for the project, or specific services if provided.
func (o *Orchestrator) Stop(services []string, dryRun bool) error {
	units, err := o.resolveUnits(services)
	if err != nil {
		return err
	}

	if dryRun {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.LifecycleData{
				Action:  "stop",
				Project: o.projectName,
				Units:   units,
				Success: true,
			})
		}
		logger.Printf("Dry run: would stop %d unit(s):\n", len(units))
		for _, unitName := range units {
			logger.Print("  " + unitName)
		}
		return nil
	}

	dbusMgr, err := o.newSystemd()
	if err != nil {
		return err
	}
	defer dbusMgr.Close()

	for _, unitName := range units {
		if !output.IsJSONMode() {
			logger.Print("Stopping unit: " + unitName)
		}
		if err := dbusMgr.StopUnit(unitName); err != nil {
			return fmt.Errorf("failed to stop unit %s: %w", unitName, err)
		}
	}

	// Verify units are actually stopped (reuse the existing D-Bus connection)
	if err := o.verifyUnitsStoppedByNames(dbusMgr, units); err != nil {
		return err
	}

	if output.IsJSONMode() {
		return output.PrintJSON(&output.LifecycleData{
			Action:  "stop",
			Project: o.projectName,
			Units:   units,
			Success: true,
		})
	}

	if len(services) == 0 {
		logger.Print("Successfully stopped project: " + o.projectName)
	} else {
		logger.Printf("Successfully stopped %d unit(s) for project: %s\n", len(units), o.projectName)
	}

	return nil
}

// Restart restarts all units for the project, or specific services if provided.
func (o *Orchestrator) Restart(services []string, dryRun bool) error {
	units, err := o.resolveUnits(services)
	if err != nil {
		return err
	}

	if dryRun {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.LifecycleData{
				Action:  "restart",
				Project: o.projectName,
				Units:   units,
				Success: true,
			})
		}
		logger.Printf("Dry run: would restart %d unit(s):\n", len(units))
		for _, unitName := range units {
			logger.Print("  " + unitName)
		}
		return nil
	}

	dbusMgr, err := o.newSystemd()
	if err != nil {
		return err
	}
	defer dbusMgr.Close()

	for _, unitName := range units {
		if !output.IsJSONMode() {
			logger.Print("Restarting unit: " + unitName)
		}
		if err := dbusMgr.RestartUnit(unitName); err != nil {
			return fmt.Errorf("failed to restart unit %s: %w", unitName, err)
		}
	}

	if output.IsJSONMode() {
		return output.PrintJSON(&output.LifecycleData{
			Action:  "restart",
			Project: o.projectName,
			Units:   units,
			Success: true,
		})
	}

	if len(services) == 0 {
		logger.Print("Successfully restarted project: " + o.projectName)
	} else {
		logger.Printf("Successfully restarted %d unit(s) for project: %s\n", len(units), o.projectName)
	}

	return nil
}

// verifyUnitsStoppedByNames verifies that the given unit names are no longer active.
func (o *Orchestrator) verifyUnitsStoppedByNames(dbusMgr deploy.SystemdClient, unitNames []string) error {
	units, err := dbusMgr.ListUnitsByNames(unitNames)
	if err != nil {
		return fmt.Errorf("failed to list units: %w", err)
	}

	var activeUnits []string
	for _, u := range units {
		if u.ActiveState == "active" {
			activeUnits = append(activeUnits, u.Name)
		}
	}

	if len(activeUnits) > 0 {
		return fmt.Errorf("units still active after stop: %s", strings.Join(activeUnits, ", "))
	}

	return nil
}
