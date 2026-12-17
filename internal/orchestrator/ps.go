package orchestrator

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/coreos/go-systemd/v22/dbus"
	"github.com/jedib0t/go-pretty/v6/table"

	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
)

// Ps shows the current state of containers for the project.
func (o *Orchestrator) Ps(all bool) error {
	_, state, err0 := o.ensureProjectDeployed()
	if err0 != nil {
		return err0
	}

	containers, err := o.listContainers(o.projectName, all)
	if err != nil {
		return err
	}

	jobNames := o.jobNamesForState(o.jobState())

	// Quadlet runs containers with --rm, so a stopped or failed unit
	// leaves no `podman ps -a` entry. With -a, synthesize entries for
	// the project's units that systemd still knows about but that have
	// no podman container.
	if all {
		dbusMgr0, err := o.newSystemd()
		if err != nil {
			return fmt.Errorf("failed to connect to systemd: %w", err)
		}
		stopped, err := o.stoppedProjectContainers(dbusMgr0, state, containers)
		if err != nil {
			return fmt.Errorf("failed to resolve stopped units: %w", err)
		}
		containers = append(containers, stopped...)
	}

	if len(containers) == 0 {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.PSData{Containers: []output.ContainerJSON{}})
		}
		logger.Printf("No containers found for project %s\n", o.projectName)
		return nil
	}

	dbusMgr, err := o.newSystemd()
	if err != nil {
		return fmt.Errorf("failed to connect to systemd: %w", err)
	}
	defer dbusMgr.Close()

	// Map container names to their generated unit names via the quadlet
	// files, so containers with a custom container_name still match their
	// unit (CLI-22).
	unitByContainer := make(map[string]string)
	for _, f := range state.Files {
		if !strings.HasSuffix(f, ".container") {
			continue
		}
		name := readContainerName(f)
		if name == "" {
			base := strings.TrimSuffix(filepath.Base(f), ".container")
			name = strings.TrimPrefix(base, "cq-")
		}
		unitByContainer[name] = ContainerFileToUnitName(f)
	}

	var unitNames []string
	for _, c := range containers {
		unitName, ok := unitByContainer[c.Name]
		if !ok {
			unitName = "cq-" + c.Name + ".service"
		}
		unitNames = append(unitNames, unitName)
	}

	if len(unitNames) > 0 {
		units, err := dbusMgr.ListUnitsByNames(unitNames)
		if err != nil {
			return fmt.Errorf("failed to list units: %w", err)
		}

		unitStateMap := make(map[string]dbus.UnitStatus)
		for _, u := range units {
			unitStateMap[u.Name] = u
		}

		for i := range containers {
			unitName, ok := unitByContainer[containers[i].Name]
			if !ok {
				unitName = "cq-" + containers[i].Name + ".service"
			}
			if u, found := unitStateMap[unitName]; found {
				containers[i].DBusActive = u.ActiveState
				containers[i].DBusSub = u.SubState
			}
		}
	}

	if all {
		// Quadlet runs containers with --rm, so a stopped or failed unit
		// leaves no `podman ps -a` entry. With -a, synthesize entries for
		// the project's units that systemd still knows about but that have
		// no podman container.
		stopped, err := o.stoppedProjectContainers(dbusMgr, state, containers)
		if err != nil {
			return fmt.Errorf("failed to resolve stopped units: %w", err)
		}
		containers = append(containers, stopped...)
	}

	sort.SliceStable(containers, func(i, j int) bool {
		if containers[i].State == "running" && containers[j].State != "running" {
			return true
		}
		if containers[i].State != "running" && containers[j].State == "running" {
			return false
		}
		if containers[i].State == "exited" && containers[j].State != "exited" && containers[j].State != "running" {
			return true
		}
		if containers[i].State != "exited" && containers[i].State != "running" && containers[j].State == "exited" {
			return false
		}
		return strings.ToLower(containers[i].Name) < strings.ToLower(containers[j].Name)
	})

	if output.IsJSONMode() {
		jsonContainers := make([]output.ContainerJSON, len(containers))
		for i, c := range containers {
			ports := make([]output.PortJSON, len(c.Ports))
			for j, p := range c.Ports {
				ports[j] = output.PortJSON{
					Protocol:      p.Protocol,
					ContainerPort: p.ContainerPort,
					HostIP:        p.HostIP,
					HostPort:      p.HostPort,
				}
			}
			containerType := "service"
			shortName := strings.TrimPrefix(c.Name, o.projectName+"-")
			if jobNames[shortName] {
				containerType = "job"
			}
			jsonContainers[i] = output.ContainerJSON{
				Name:         c.Name,
				Image:        c.Image,
				Command:      c.Command,
				Service:      c.Service,
				Type:         containerType,
				State:        c.State,
				Status:       c.Status,
				Ports:        ports,
				ExposedPorts: c.ExposedPorts,
				Networks:     c.Networks,
				Mounts:       c.Mounts,
				CreatedAt:    c.CreatedAt,
				ExitedAt:     c.ExitedAt,
				ExitCode:     c.ExitCode,
				DBusActive:   c.DBusActive,
				DBusSub:      c.DBusSub,
			}
		}
		return output.PrintJSON(&output.PSData{Containers: jsonContainers})
	}

	printPsTable(containers, o.projectName, jobNames)

	return nil
}

func printPsTable(containers []ContainerInfo, projectName string, jobNames map[string]bool) {
	tw := table.NewWriter()
	tw.SetStyle(table.StyleLight)
	tw.SetColumnConfigs([]table.ColumnConfig{
		{Number: 3, WidthMax: 30}, // COMMAND
	})
	tw.AppendHeader(table.Row{"NAME", "IMAGE", "COMMAND", "TYPE", "SERVICE", "CREATED", "STATUS", "PORTS"})

	cmdMaxLen := 30 * 2

	for _, c := range containers {
		status := c.Status
		if c.State == "exited" && c.ExitCode != nil && *c.ExitCode != 0 {
			status = fmt.Sprintf("Exited (%d) %s", *c.ExitCode, c.Status)
		} else if c.State == "dead" {
			status = "Dead"
		}

		created := formatCreated(createdAtValue(c.CreatedAt), c.ExitTime(), c.State)
		portStr := formatPorts(c.Ports, c.ExposedPorts)

		command := c.Command
		if len(command) > cmdMaxLen {
			command = command[:cmdMaxLen-3] + "..."
		}

		containerType := "service"
		shortName := strings.TrimPrefix(c.Name, projectName+"-")
		if jobNames[shortName] {
			containerType = "job"
		}

		tw.AppendRow(table.Row{
			c.Name,
			c.Image,
			command,
			containerType,
			c.Service,
			created,
			status,
			portStr,
		})
	}

	logger.Print(tw.Render())
}

func formatPorts(ports []PortInfo, exposedPorts []string) string {
	var parts []string
	for _, ep := range exposedPorts {
		parts = append(parts, ep)
	}
	for _, p := range ports {
		ip := p.HostIP
		if ip == "" {
			ip = "0.0.0.0"
		}
		parts = append(parts, fmt.Sprintf("%s:%d->%d/%s", ip, p.HostPort, p.ContainerPort, p.Protocol))
	}
	return strings.Join(parts, ", ")
}

func formatCreated(createdAt time.Time, exitedAt time.Time, state string) string {
	if state == "exited" && !exitedAt.IsZero() {
		return formatTimeAgo(exitedAt)
	}
	if createdAt.IsZero() {
		return "—"
	}
	return formatTimeAgo(createdAt)
}

func createdAtValue(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// stoppedProjectContainers synthesizes ps entries for the project's units
// whose containers no longer exist in podman. Quadlet runs containers with
// --rm, so a stopped or failed unit leaves no `podman ps -a` entry; the
// systemd unit state is the only remaining record.
func (o *Orchestrator) stoppedProjectContainers(dbusMgr deploy.SystemdClient, state deploy.ProjectState, running []ContainerInfo) ([]ContainerInfo, error) {
	present := make(map[string]bool, len(running))
	for _, c := range running {
		present[c.Name] = true
	}

	var unitNames []string
	infoByUnit := make(map[string]stoppedUnitInfo)
	for _, f := range state.Files {
		if !strings.HasSuffix(f, ".container") {
			continue
		}
		unitName := ContainerFileToUnitName(f)
		if _, seen := infoByUnit[unitName]; seen {
			continue
		}
		name := readContainerName(f)
		if name == "" {
			base := strings.TrimSuffix(filepath.Base(f), ".container")
			name = strings.TrimPrefix(base, "cq-")
		}
		if present[name] {
			continue
		}
		infoByUnit[unitName] = stoppedUnitInfo{
			name:      name,
			image:     readImageValue(f),
			shortName: strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "cq-"+o.projectName+"-"), ".container"),
		}
		unitNames = append(unitNames, unitName)
	}
	if len(unitNames) == 0 {
		return nil, nil
	}

	units, err := dbusMgr.ListUnitsByNames(unitNames)
	if err != nil {
		return nil, fmt.Errorf("failed to list units: %w", err)
	}

	var stopped []ContainerInfo
	for _, u := range units {
		if u.ActiveState != "inactive" && u.ActiveState != "failed" {
			continue
		}
		info, ok := infoByUnit[u.Name]
		if !ok {
			continue
		}
		status := "Exited"
		if u.ActiveState == "failed" {
			status = "Failed"
		}
		stopped = append(stopped, ContainerInfo{
			Name:       info.name,
			Image:      info.image,
			Service:    info.shortName,
			State:      "exited",
			Status:     status,
			DBusActive: u.ActiveState,
			DBusSub:    u.SubState,
		})
	}
	return stopped, nil
}

type stoppedUnitInfo struct {
	name      string
	image     string
	shortName string
}

func formatTimeAgo(t time.Time) string {
	d := time.Since(t)
	if d < 0 {
		return t.Format("Jan 02 2006")
	}
	if d < time.Minute {
		s := int(d.Seconds())
		if s == 0 {
			return "just now"
		}
		return fmt.Sprintf("%ds ago", s)
	}
	if d < time.Hour {
		m := int(d.Minutes())
		if m == 1 {
			return "1m ago"
		}
		return fmt.Sprintf("%dm ago", m)
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		if h == 1 {
			return "1h ago"
		}
		return fmt.Sprintf("%dh ago", h)
	}
	if d < 7*24*time.Hour {
		days := int(d.Hours() / 24)
		if days == 1 {
			return "1d ago"
		}
		return fmt.Sprintf("%dd ago", days)
	}
	return t.Format("Jan 02 2006")
}
