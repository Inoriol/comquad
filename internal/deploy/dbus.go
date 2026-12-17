package deploy

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Inoriol/comquad/internal/logger"
	"github.com/coreos/go-systemd/v22/dbus"
)

const (
	unitStartTimeout   = 5 * time.Minute
	unitStopTimeout    = 30 * time.Second
	unitRestartTimeout = 5 * time.Minute
	waitForUnitTimeout = 15 * time.Second
	waitForUnitPoll    = 500 * time.Millisecond
)

// Timeouts are package variables so tests can shorten or override them.
var (
	UnitStartTimeout   = unitStartTimeout
	UnitStopTimeout    = unitStopTimeout
	UnitRestartTimeout = unitRestartTimeout
)

// SystemdManager handles direct communication with the systemd D-Bus
type SystemdManager struct {
	conn *dbus.Conn
}

// NewSystemdManager initializes a new connection to the systemd bus.
// Uses the user bus for rootless (non-root) and system bus for root.
func NewSystemdManager() (*SystemdManager, error) {
	var conn *dbus.Conn
	var err error

	if IsRootless() {
		conn, err = dbus.NewUserConnectionContext(context.Background())
	} else {
		conn, err = dbus.NewSystemConnectionContext(context.Background())
	}

	if err != nil {
		return nil, fmt.Errorf("failed to connect to systemd bus: %w", err)
	}

	return &SystemdManager{conn: conn}, nil
}

// Close closes the D-Bus connection
func (s *SystemdManager) Close() error {
	s.conn.Close()
	return nil
}

// ReloadDaemon triggers a systemd daemon-reload and waits for quadlet
// generators to produce units for the given file paths. systemd's Manager
// Reload call blocks until the generators have run, so the wait below is
// effectively an existence poll for the generated units.
func (s *SystemdManager) ReloadDaemon(filePaths ...string) error {
	if err := s.conn.Reload(); err != nil {
		return fmt.Errorf("failed to reload systemd daemon: %w", err)
	}

	if len(filePaths) == 0 {
		return nil
	}

	// Wait for quadlet-generated units to appear
	for _, f := range filePaths {
		base := filepath.Base(f)
		if !strings.HasSuffix(base, ".container") && !strings.HasSuffix(base, ".image") &&
			!strings.HasSuffix(base, ".build") && !strings.HasSuffix(base, ".network") &&
			!strings.HasSuffix(base, ".volume") {
			continue
		}
		unitName := fileToServiceName(base)
		if err := s.WaitForUnit(unitName, waitForUnitTimeout); err != nil {
			return fmt.Errorf("quadlet generator did not produce unit %s after reload: %w", unitName, err)
		}
	}

	return nil
}

// WaitForUnit polls systemd until the unit is known or timeout is reached.
// This is needed because the quadlet generator runs asynchronously after daemon-reload.
func (s *SystemdManager) WaitForUnit(unitName string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		units, err := s.conn.ListUnitsByNamesContext(context.Background(), []string{unitName})
		if err != nil {
			return fmt.Errorf("failed to list units: %w", err)
		}

		// Unit is known to systemd when it has a load state other than "not-found"
		if len(units) > 0 && units[0].LoadState != "not-found" {
			return nil
		}

		time.Sleep(waitForUnitPoll)
	}

	return fmt.Errorf("timed out waiting for unit %s to appear in systemd", unitName)
}

// StartUnit starts a specific systemd unit and waits for the job to complete.
// Returns an error if the unit fails to start or the job does not complete with "done".
func (s *SystemdManager) StartUnit(unitName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), UnitStartTimeout)
	defer cancel()

	ch := make(chan string, 1)
	_, err := s.conn.StartUnitContext(ctx, unitName, "replace", ch)
	if err != nil {
		return fmt.Errorf("failed to enqueue start job for unit %s: %w", unitName, err)
	}

	// Wait for the job result or context timeout.
	// Possible results: "done", "failed", "cancelled", "timeout", "dependency", "skipped"
	select {
	case result := <-ch:
		if result != "done" {
			return fmt.Errorf("unit %s failed to start, job result: %s", unitName, result)
		}
	case <-ctx.Done():
		return fmt.Errorf("timed out waiting for unit %s to start", unitName)
	}

	return nil
}

// StopUnit stops a specific systemd unit and waits for the job to complete.
// Returns an error if the unit fails to stop or the job does not complete with "done".
func (s *SystemdManager) StopUnit(unitName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), UnitStopTimeout)
	defer cancel()

	ch := make(chan string, 1)
	_, err := s.conn.StopUnitContext(ctx, unitName, "replace", ch)
	if err != nil {
		return fmt.Errorf("failed to enqueue stop job for unit %s: %w", unitName, err)
	}

	// Wait for the job result or context timeout.
	select {
	case result := <-ch:
		if result != "done" {
			return fmt.Errorf("unit %s failed to stop, job result: %s", unitName, result)
		}
	case <-ctx.Done():
		return fmt.Errorf("timed out waiting for unit %s to stop", unitName)
	}

	return nil
}

// RestartUnit restarts a specific systemd unit and waits for the job to complete.
// Unlike StartUnit, this always tears down and recreates the unit even if already active.
// The timeout matches StartUnit: restarting a unit whose ExecStartPre pulls or
// builds an image can take minutes (INT-8).
func (s *SystemdManager) RestartUnit(unitName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), UnitRestartTimeout)
	defer cancel()

	ch := make(chan string, 1)
	_, err := s.conn.RestartUnitContext(ctx, unitName, "replace", ch)
	if err != nil {
		return fmt.Errorf("failed to enqueue restart job for unit %s: %w", unitName, err)
	}

	// Wait for the job result or context timeout.
	// Possible results: "done", "failed", "cancelled", "timeout", "dependency", "skipped"
	select {
	case result := <-ch:
		if result != "done" {
			return fmt.Errorf("unit %s failed to restart, job result: %s", unitName, result)
		}
	case <-ctx.Done():
		return fmt.Errorf("timed out waiting for unit %s to restart", unitName)
	}

	return nil
}

// ListUnitsByNames returns the current state of the specified units.
func (s *SystemdManager) ListUnitsByNames(unitNames []string) ([]dbus.UnitStatus, error) {
	return s.conn.ListUnitsByNamesContext(context.Background(), unitNames)
}

// ListAllUnits returns all units known to systemd.
func (s *SystemdManager) ListAllUnits() ([]dbus.UnitStatus, error) {
	return s.conn.ListUnitsContext(context.Background())
}

// GetInvocationID returns the invocation ID of a specific unit as raw hex.
// Returns empty string if the unit is not found or has no invocation ID.
func (s *SystemdManager) GetInvocationID(unitName string) (string, error) {
	props, err := s.conn.GetUnitPropertiesContext(context.Background(), unitName)
	if err != nil {
		return "", fmt.Errorf("failed to get properties for unit %s: %w", unitName, err)
	}
	inv, ok := props["InvocationID"]
	if !ok {
		return "", nil
	}
	switch v := inv.(type) {
	case []byte:
		return hex.EncodeToString(v), nil
	case string:
		return v, nil
	}
	return "", nil
}

// EnableUnit enables a systemd unit so it starts on boot.
func (s *SystemdManager) EnableUnit(unitName string) error {
	_, _, err := s.conn.EnableUnitFilesContext(context.Background(), []string{unitName}, false, false)
	if err != nil {
		return fmt.Errorf("failed to enable unit %s: %w", unitName, err)
	}
	return nil
}

// DisableUnit disables a systemd unit so it does not start on boot.
func (s *SystemdManager) DisableUnit(unitName string) error {
	_, err := s.conn.DisableUnitFilesContext(context.Background(), []string{unitName}, false)
	if err != nil {
		return fmt.Errorf("failed to disable unit %s: %w", unitName, err)
	}
	return nil
}

// removePodmanResources lists and removes Podman resources of the given type
// (network or volume) that carry the com.comquad.managed=true label and the
// com.comquad.project=<projectName> label.
func removePodmanResources(resourceType, projectName string) error {
	var cmd *exec.Cmd
	switch resourceType {
	case "network":
		cmd = exec.Command("podman", "network", "ls",
			"--filter", "label=com.comquad.managed=true",
			"--filter", "label=com.comquad.project="+projectName,
			"--format", "{{.Name}}")
	case "volume":
		cmd = exec.Command("podman", "volume", "ls",
			"--filter", "label=com.comquad.managed=true",
			"--filter", "label=com.comquad.project="+projectName,
			"--format", "{{.Name}}")
	default:
		return fmt.Errorf("unknown resource type: %s", resourceType)
	}

	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to list %ss: %w", resourceType, err)
	}

	var names []string
	for _, name := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		name = strings.TrimSpace(name)
		if name != "" {
			names = append(names, name)
		}
	}

	if len(names) == 0 {
		return nil
	}

	var errs []error
	for _, name := range names {
		logger.Action(fmt.Sprintf("Removing %s: %s", resourceType, name))
		rmCmd := exec.Command("podman", resourceType, "rm", name)
		outBytes, err := rmCmd.CombinedOutput()
		if err != nil {
			rmErr := fmt.Errorf("failed to remove %s %s: %w", resourceType, name, err)
			// "In use" removals are reported as warnings, not errors: the
			// resource stays until its consumer goes away (INT-15).
			if strings.Contains(string(outBytes), "in use") {
				logger.Warn(fmt.Sprintf("%s %s is in use and was not removed", resourceType, name))
			} else {
				errs = append(errs, rmErr)
				logger.Error(rmErr.Error())
			}
		}
	}

	return errors.Join(errs...)
}

// RemoveNetworks removes all Podman networks with label com.comquad.managed=true
// and com.comquad.project=<projectName>.
func RemoveNetworks(projectName string) error {
	return removePodmanResources("network", projectName)
}

// RemoveVolumes removes all Podman volumes with label com.comquad.managed=true
// and com.comquad.project=<projectName>.
func RemoveVolumes(projectName string) error {
	return removePodmanResources("volume", projectName)
}

// fileToServiceName derives the systemd unit name from a quadlet file path.
func fileToServiceName(base string) string {
	switch {
	case strings.HasSuffix(base, ".container"):
		return strings.TrimSuffix(base, ".container") + ".service"
	case strings.HasSuffix(base, ".image"):
		return strings.TrimSuffix(base, ".image") + "-image.service"
	case strings.HasSuffix(base, ".build"):
		return strings.TrimSuffix(base, ".build") + "-build.service"
	case strings.HasSuffix(base, ".network"):
		return strings.TrimSuffix(base, ".network") + "-network.service"
	case strings.HasSuffix(base, ".volume"):
		return strings.TrimSuffix(base, ".volume") + "-volume.service"
	default:
		return strings.TrimSuffix(base, filepath.Ext(base)) + ".service"
	}
}

// PodmanResource represents a discovered Podman resource with its project label
type PodmanResource struct {
	Name        string
	ProjectName string
	Type        string // "container", "network", "volume"
}

// RegenerateState scans Podman for managed resources and reconstructs the state file.
// It starts from an empty state and carries over fields it cannot rebuild
// (SourcePath, AutoNSRange, secrets, timers) from the previous state file when
// it is readable. A corrupt state file is backed up to projects.json.bak and
// regeneration continues from scratch (INT-2).
func RegenerateState() (*StateManager, error) {
	statePath, err := stateFilePath()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve state file path: %w", err)
	}

	// Start from an empty manager; the previous state is only used for
	// field carryover so lost resources are not silently inherited.
	stateMgr := &StateManager{
		StateFilePath: statePath,
		Projects:      make(map[string]ProjectState),
	}

	prev := readPreviousProjects(statePath)

	var errs []error

	containers, err := discoverResources("container", ManagedLabelKey)
	if err != nil {
		errs = append(errs, err)
	}
	networks, err := discoverResources("network", ManagedLabelKey)
	if err != nil {
		errs = append(errs, err)
	}
	volumes, err := discoverResources("volume", ManagedLabelKey)
	if err != nil {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("failed to discover podman resources: %w", errors.Join(errs...))
	}

	projects := make(map[string]*ProjectState)

	ensure := func(projectName string) *ProjectState {
		ps, ok := projects[projectName]
		if !ok {
			ps = &ProjectState{ProjectName: projectName}
			// Preserve fields regenerate cannot rebuild.
			if old, ok := prev[projectName]; ok {
				ps.SourcePath = old.SourcePath
				ps.AutoNSRange = old.AutoNSRange
				ps.Jobs = old.Jobs
				if old.Resources != nil {
					if ps.Resources == nil {
						ps.Resources = &ResourceInfo{}
					}
					ps.Resources.Secrets = old.Resources.Secrets
					ps.Resources.Timers = old.Resources.Timers
				}
			}
			if ps.Resources == nil {
				ps.Resources = &ResourceInfo{}
			}
			projects[projectName] = ps
		}
		if ps.Resources == nil {
			ps.Resources = &ResourceInfo{}
		}
		return ps
	}

	// Group podman resources by project
	for _, r := range containers {
		ensure(r.ProjectName).Resources.Containers = append(projects[r.ProjectName].Resources.Containers, r.Name)
	}
	for _, r := range networks {
		ensure(r.ProjectName).Resources.Networks = append(projects[r.ProjectName].Resources.Networks, r.Name)
	}
	for _, r := range volumes {
		ensure(r.ProjectName).Resources.Volumes = append(projects[r.ProjectName].Resources.Volumes, r.Name)
	}

	// Resolve quadlet files for each project, including files-only projects.
	resolver := NewTargetDirResolver()
	quadletDir, err := resolver.GetSystemdPath()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve systemd path: %w", err)
	}

	if entries, err := os.ReadDir(quadletDir); err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to read quadlet directory %s: %w", quadletDir, err)
		}
	} else {
		for _, f := range entries {
			name := f.Name()
			if !isUnitFile(name) {
				continue
			}
			path := filepath.Join(quadletDir, name)
			projectName := ProjectFromUnitFile(path)
			if projectName == "" {
				projectName = ownerFromPreviousState(name, prev)
			}
			if projectName == "" {
				continue
			}
			ps := ensure(projectName)
			ps.Files = append(ps.Files, path)
			short := strings.TrimSuffix(strings.TrimPrefix(name, "cq-"+projectName+"-"), filepath.Ext(name))
			switch {
			case strings.HasSuffix(name, ".image") || strings.HasSuffix(name, ".cq-image"):
				ps.Resources.Images = append(ps.Resources.Images, short)
			case strings.HasSuffix(name, ".build") || strings.HasSuffix(name, ".cq-build"):
				ps.Resources.Builds = append(ps.Resources.Builds, short)
			case strings.HasSuffix(name, ".cq-secret"):
				ps.Resources.Secrets = append(ps.Resources.Secrets, short)
			}
		}
	}

	// Walk timer files in the systemd unit directory.
	unitDir, err := resolver.GetSystemdUnitPath()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve systemd unit path: %w", err)
	}
	if entries, err := os.ReadDir(unitDir); err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to read systemd unit directory %s: %w", unitDir, err)
		}
	} else {
		for _, f := range entries {
			name := f.Name()
			if !strings.HasSuffix(name, ".timer") {
				continue
			}
			projectName := ownerFromPreviousState(name, prev)
			if projectName == "" {
				continue
			}
			ps := ensure(projectName)
			path := filepath.Join(unitDir, name)
			ps.Files = append(ps.Files, path)
			short := strings.TrimSuffix(strings.TrimPrefix(name, "cq-"+projectName+"-"), ".timer")
			ps.Resources.Timers = append(ps.Resources.Timers, short)
		}
	}

	for name, ps := range projects {
		stateMgr.SetProject(name, *ps)
	}

	return stateMgr, nil
}

// isUnitFile reports whether the file name is a quadlet unit file comquad
// could have generated (native types plus pseudo-quadlet types).
func isUnitFile(name string) bool {
	for _, ext := range []string{".container", ".network", ".volume", ".image", ".build", ".cq-secret", ".cq-image", ".cq-build"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

// readPreviousProjects loads the existing state for carryover. A corrupt file
// is backed up to <statePath>.bak and treated as empty.
func readPreviousProjects(statePath string) map[string]ProjectState {
	prev := make(map[string]ProjectState)
	data, err := os.ReadFile(statePath)
	if err != nil {
		return prev
	}
	if err := json.Unmarshal(data, &prev); err != nil {
		backup := statePath + ".bak"
		if copyErr := os.WriteFile(backup, data, 0600); copyErr != nil {
			logger.Warn(fmt.Sprintf("Corrupt state file %s could not be backed up: %v", statePath, copyErr))
		} else {
			logger.Warn(fmt.Sprintf("Corrupt state file backed up to %s; regenerating from scratch", backup))
		}
		return prev
	}
	if prev == nil {
		prev = make(map[string]ProjectState)
	}
	return prev
}

// ownerFromPreviousState attributes a label-less file (timer, pseudo-quadlet)
// to a project using the previous state: exact Files match first, then the
// longest registered name prefix (so "app-db" wins over "app" for cq-app-db-*).
func ownerFromPreviousState(name string, prev map[string]ProjectState) string {
	for _, ps := range prev {
		for _, f := range ps.Files {
			if filepath.Base(f) == name {
				return ps.ProjectName
			}
		}
	}
	best := ""
	for projectName := range prev {
		if strings.HasPrefix(name, "cq-"+projectName+"-") {
			if best == "" || len(projectName) > len(best) {
				best = projectName
			}
		}
	}
	return best
}

// discoverResources queries Podman for resources of a given type with the managed label
func discoverResources(resourceType, label string) ([]PodmanResource, error) {
	var results []PodmanResource

	var cmd *exec.Cmd
	switch resourceType {
	case "container":
		cmd = exec.Command("podman", "ps", "-a", "--filter", "label="+label, "--format", "{{json .}}")
	case "network":
		cmd = exec.Command("podman", "network", "ls", "--filter", "label="+label, "--format", "{{json .}}")
	case "volume":
		cmd = exec.Command("podman", "volume", "ls", "--filter", "label="+label, "--format", "{{json .}}")
	default:
		return results, nil
	}

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list %ss: %w", resourceType, err)
	}

	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		switch resourceType {
		case "network":
			var net struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			}
			if err := json.Unmarshal([]byte(line), &net); err != nil {
				continue
			}
			if net.Name != "" && net.Labels != nil {
				if project, ok := net.Labels["com.comquad.project"]; ok && project != "" {
					results = append(results, PodmanResource{
						Name:        net.Name,
						ProjectName: project,
						Type:        resourceType,
					})
				}
			}
		case "volume":
			var vol struct {
				Name   string            `json:"Name"`
				Labels map[string]string `json:"Labels"`
			}
			if err := json.Unmarshal([]byte(line), &vol); err != nil {
				continue
			}
			if vol.Name != "" && vol.Labels != nil {
				if project, ok := vol.Labels["com.comquad.project"]; ok && project != "" {
					results = append(results, PodmanResource{
						Name:        vol.Name,
						ProjectName: project,
						Type:        resourceType,
					})
				}
			}
		default:
			var ctr struct {
				Names  []string          `json:"Names"`
				Labels map[string]string `json:"Labels"`
			}
			if err := json.Unmarshal([]byte(line), &ctr); err != nil {
				continue
			}
			if len(ctr.Names) > 0 && ctr.Labels != nil {
				if project, ok := ctr.Labels["com.comquad.project"]; ok && project != "" {
					name := ctr.Names[0]
					if name != "" {
						results = append(results, PodmanResource{
							Name:        name,
							ProjectName: project,
							Type:        resourceType,
						})
					}
				}
			}
		}
	}

	return results, nil
}
