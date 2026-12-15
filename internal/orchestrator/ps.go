package orchestrator

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/coreos/go-systemd/v22/dbus"
	"github.com/jedib0t/go-pretty/v6/table"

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

	jobNames := o.jobNamesForState(o.jobState())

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

		created := formatCreated(c.CreatedAt, c.ExitTime(), c.State)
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

func formatCreated(createdAt, exitedAt time.Time, state string) string {
	if state == "exited" && !exitedAt.IsZero() {
		return formatTimeAgo(exitedAt)
	}
	return formatTimeAgo(createdAt)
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
