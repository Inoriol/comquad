package orchestrator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"

	"github.com/Inoriol/comquad/internal/deploy"
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
)

type unitStatus struct {
	active string
	sub    string
}

type serviceRow struct {
	name   string
	status string
	image  string
	nets   []string
	vols   []string
}

type jobRow struct {
	name     string
	status   string
	image    string
	schedule string
	manual   bool
}

type resourceRow struct {
	name string
	kind string
	info string
}

func shortName(fileName, projectPrefix string) string {
	name := strings.TrimPrefix(fileName, projectPrefix)
	for _, ext := range []string{".container", ".image", ".network", ".volume", ".build", ".cq-secret", ".cq-image", ".cq-build", ".timer"} {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

func resolveImageFromQuadlet(files map[string]string, ref string) string {
	for path, content := range files {
		if filepath.Base(path) == ref {
			for _, line := range strings.Split(content, "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "Image=") {
					return strings.TrimPrefix(trimmed, "Image=")
				}
			}
		}
	}
	return ref
}

func displayImage(containerImage string, imageFiles map[string]string) string {
	if strings.HasSuffix(containerImage, ".image") {
		resolved := resolveImageFromQuadlet(imageFiles, containerImage)
		return displayImage(resolved, nil)
	}
	return shortenImage(containerImage)
}

func mountDestination(mountVal string) string {
	var src, dst string
	for _, part := range strings.Split(mountVal, ",") {
		if strings.HasPrefix(part, "source=") {
			src = strings.TrimPrefix(part, "source=")
		}
		if strings.HasPrefix(part, "destination=") {
			dst = strings.TrimPrefix(part, "destination=")
		}
	}
	if src == "" || dst == "" {
		return "?"
	}
	return src + ":" + dst
}

func shortenImage(img string) string {
	img = strings.TrimPrefix(img, "docker.io/library/")
	img = strings.TrimPrefix(img, "docker.io/")
	return img
}

// View shows systemd units for a project or the contents of a specific unit file.
func (o *Orchestrator) View(projectArg string) error {
	_, state, err := o.ensureProjectDeployed()
	if err != nil {
		return err
	}

	if projectArg == "" {
		return o.viewProject(state)
	}

	return o.viewUnit(state, projectArg)
}

func (o *Orchestrator) viewProject(state deploy.ProjectState) error {
	dbusMgr, err := o.newSystemd()
	if err != nil {
		return fmt.Errorf("failed to connect to systemd: %w", err)
	}
	defer dbusMgr.Close()

	allUnits, err := dbusMgr.ListAllUnits()
	if err != nil {
		return fmt.Errorf("failed to list units: %w", err)
	}

	composeProject, _ := o.loadComposeProject(o.resolveComposeFileLenient())
	jobNames := make(map[string]bool)
	if composeProject != nil {
		for name := range composeProject.Jobs {
			jobNames[name] = true
		}
	}

	prefix := "cq-" + o.projectName + "-"
	unitMap := make(map[string]unitStatus)
	for _, u := range allUnits {
		if strings.HasPrefix(u.Name, prefix) {
			unitMap[u.Name] = unitStatus{active: u.ActiveState, sub: u.SubState}
		}
	}

	if len(unitMap) == 0 {
		if output.IsJSONMode() {
			return output.PrintJSON(&output.ViewData{
				Project:    o.projectName,
				SourcePath: state.SourcePath,
				Status:     "unknown",
				Services:   []output.ServiceJSON{},
				Jobs:       []output.JobJSON{},
				Resources:  []output.ResourceJSON{},
			})
		}
		logger.Printf("No units found for project %s\n", o.projectName)
		return nil
	}

	fileContents := make(map[string]string)
	for _, f := range state.Files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		fileContents[f] = string(data)
	}

	var services []serviceRow
	var jobs []jobRow
	var resources []resourceRow
	var jsonServices []output.ServiceJSON
	var jsonJobs []output.JobJSON
	var jsonResources []output.ResourceJSON

	for _, f := range state.Files {
		base := filepath.Base(f)
		short := shortName(base, prefix)

		if strings.HasSuffix(base, ".container") {
			unitName := prefix + short + ".service"
			st := unitMap[unitName]
			status := st.active
			if status == "" {
				status = "unknown"
			}
			if st.sub == "running" {
				status = "running"
			} else if st.active == "active" {
				status = "up"
			} else if st.active == "inactive" {
				status = "stopped"
			} else if st.active == "failed" {
				status = "failed"
			}

			isJob := jobNames[short]

			content := fileContents[f]
			img := ""
			var nets, vols []string
			for _, line := range strings.Split(content, "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "Image=") {
					img = displayImage(strings.TrimPrefix(trimmed, "Image="), fileContents)
				}
				if strings.HasPrefix(trimmed, "Network=") {
					netRef := strings.TrimPrefix(trimmed, "Network=")
					netRef = strings.TrimSuffix(netRef, ".network")
					netShort := strings.TrimPrefix(netRef, prefix)
					nets = append(nets, netShort)
				}
				if strings.HasPrefix(trimmed, "Volume=") {
					volRef := strings.TrimPrefix(trimmed, "Volume=")
					parts := strings.SplitN(volRef, ":", 3)
					volName := strings.TrimSuffix(parts[0], ".volume")
					volShort := strings.TrimPrefix(volName, prefix)
					vols = append(vols, volShort)
				}
				if strings.HasPrefix(trimmed, "Mount=") {
					mountVal := strings.TrimPrefix(trimmed, "Mount=")
					dest := mountDestination(mountVal)
					vols = append(vols, dest)
				}
			}

			if isJob {
				schedule := ""
				manual := true
				if composeProject != nil {
					if job, ok := composeProject.Jobs[short]; ok {
						if job.Triggers != nil && len(job.Triggers.Schedule) > 0 {
							var parts []string
							for _, s := range job.Triggers.Schedule {
								parts = append(parts, s.Cron)
							}
							schedule = strings.Join(parts, ", ")
						}
						if job.Triggers.Manual != nil {
							manual = *job.Triggers.Manual
						}
					}
				}
				jobs = append(jobs, jobRow{name: short, status: status, image: img, schedule: schedule, manual: manual})
				jsonJobs = append(jsonJobs, output.JobJSON{Name: short, Status: status, Image: img, Schedule: schedule, Manual: manual})
			} else {
				row := serviceRow{name: short, status: status, image: img, nets: nets, vols: vols}
				services = append(services, row)
				jsonSvc := output.ServiceJSON{Name: short, Status: status, Image: img, Networks: nets, Volumes: vols}
				jsonServices = append(jsonServices, jsonSvc)
			}
		}

		if strings.HasSuffix(base, ".image") {
			img := ""
			for _, line := range strings.Split(fileContents[f], "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "Image=") {
					img = shortenImage(strings.TrimPrefix(strings.TrimSpace(line), "Image="))
					break
				}
			}
			resources = append(resources, resourceRow{name: short + ".image", kind: "image", info: img})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".image", Type: "image", Info: img})
		}

		if strings.HasSuffix(base, ".network") {
			resources = append(resources, resourceRow{name: short + ".network", kind: "network", info: "—"})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".network", Type: "network"})
		}

		if strings.HasSuffix(base, ".volume") {
			resources = append(resources, resourceRow{name: short + ".volume", kind: "volume", info: "—"})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".volume", Type: "volume"})
		}

		if strings.HasSuffix(base, ".build") {
			resources = append(resources, resourceRow{name: short + ".build", kind: "build", info: "—"})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".build", Type: "build"})
		}

		if strings.HasSuffix(base, ".cq-secret") {
			resources = append(resources, resourceRow{name: short + ".cq-secret", kind: "secret", info: "—"})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".cq-secret", Type: "secret"})
		}

		if strings.HasSuffix(base, ".cq-image") {
			img := ""
			for _, line := range strings.Split(fileContents[f], "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "Image=") {
					img = shortenImage(strings.TrimPrefix(strings.TrimSpace(line), "Image="))
					break
				}
			}
			resources = append(resources, resourceRow{name: short + ".cq-image", kind: "image", info: img})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".cq-image", Type: "image", Info: img})
		}

		if strings.HasSuffix(base, ".cq-build") {
			resources = append(resources, resourceRow{name: short + ".cq-build", kind: "build", info: "—"})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".cq-build", Type: "build"})
		}

		if strings.HasSuffix(base, ".timer") {
			timerUnit := prefix + short + ".timer"
			st := unitMap[timerUnit]
			timerStatus := st.active
			if timerStatus == "" {
				timerStatus = "unknown"
			} else if st.active == "active" {
				timerStatus = "active"
			} else if st.active == "inactive" {
				timerStatus = "inactive"
			}
			resources = append(resources, resourceRow{name: short + ".timer", kind: "timer", info: timerStatus})
			jsonResources = append(jsonResources, output.ResourceJSON{Name: short + ".timer", Type: "timer", Info: timerStatus})
		}
	}

	sort.Slice(services, func(i, j int) bool { return services[i].name < services[j].name })
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].name < jobs[j].name })
	sort.Slice(resources, func(i, j int) bool { return resources[i].name < resources[j].name })
	sort.Slice(jsonServices, func(i, j int) bool { return jsonServices[i].Name < jsonServices[j].Name })
	sort.Slice(jsonJobs, func(i, j int) bool { return jsonJobs[i].Name < jsonJobs[j].Name })
	sort.Slice(jsonResources, func(i, j int) bool { return jsonResources[i].Name < jsonResources[j].Name })

	activeCount := 0
	for _, s := range services {
		if s.status == "running" || s.status == "up" {
			activeCount++
		}
	}

	status := "healthy"
	if len(services) == 0 && len(jobs) == 0 {
		status = "up"
	} else if len(services) > 0 && activeCount == 0 {
		status = "stopped"
	} else if len(services) > 0 && activeCount < len(services) {
		status = "degraded"
	}

	if output.IsJSONMode() {
		return output.PrintJSON(&output.ViewData{
			Project:    o.projectName,
			SourcePath: state.SourcePath,
			Status:     status,
			Services:   jsonServices,
			Jobs:       jsonJobs,
			Resources:  jsonResources,
		})
	}

	logger.Printf("Project:  %s\n", o.projectName)
	logger.Printf("Source:   %s\n", state.SourcePath)
	logger.Printf("Status:   %s\n\n", status)

	if len(services) > 0 {
		logger.Print("SERVICES")
		tw := table.NewWriter()
		tw.SetStyle(table.StyleLight)
		tw.AppendHeader(table.Row{"NAME", "STATUS", "IMAGE", "NETWORKS", "VOLUMES"})
		for _, s := range services {
			netStr := strings.Join(s.nets, ", ")
			if netStr == "" {
				netStr = "—"
			}
			volStr := strings.Join(s.vols, ", ")
			if volStr == "" {
				volStr = "—"
			}
			tw.AppendRow(table.Row{s.name, s.status, s.image, netStr, volStr})
		}
		logger.Print(tw.Render())
	}

	if len(jobs) > 0 {
		logger.Print("JOBS")
		tw := table.NewWriter()
		tw.SetStyle(table.StyleLight)
		tw.AppendHeader(table.Row{"NAME", "STATUS", "IMAGE", "SCHEDULE", "MANUAL"})
		for _, j := range jobs {
			sched := j.schedule
			if sched == "" {
				sched = "—"
			}
			manualStr := "yes"
			if !j.manual {
				manualStr = "no"
			}
			tw.AppendRow(table.Row{j.name, j.status, j.image, sched, manualStr})
		}
		logger.Print(tw.Render())
	}

	if len(resources) > 0 {
		logger.Print("RESOURCES")
		tw := table.NewWriter()
		tw.SetStyle(table.StyleLight)
		tw.AppendHeader(table.Row{"NAME", "TYPE", "INFO"})
		for _, r := range resources {
			tw.AppendRow(table.Row{r.name, r.kind, r.info})
		}
		logger.Print(tw.Render())
	}

	return nil
}

func (o *Orchestrator) viewUnit(state deploy.ProjectState, arg string) error {
	if found := o.matchContainer(state, arg); found != "" {
		return o.printFile(found)
	}

	if found := o.matchQuadletResource(state, arg); found != "" {
		return o.printFile(found)
	}

	var suggestions []string
	for _, f := range state.Files {
		suggestions = append(suggestions, filepath.Base(f))
	}
	return fmt.Errorf("no unit found for '%s', did you mean: %s", arg, strings.Join(suggestions, ", "))
}

func (o *Orchestrator) matchContainer(state deploy.ProjectState, arg string) string {
	return MatchFirstContainer(o.projectName, state, arg)
}

func (o *Orchestrator) matchQuadletResource(state deploy.ProjectState, arg string) string {
	return MatchQuadletResource(o.projectName, state, arg)
}

func (o *Orchestrator) printFile(path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", path, err)
	}

	if output.IsJSONMode() {
		return output.PrintJSON(&output.UnitFileJSON{
			Filename: filepath.Base(path),
			Content:  string(content),
		})
	}

	logger.Printf("── %s ──\n", filepath.Base(path))
	logger.Printf("%s", string(content))
	if !strings.HasSuffix(string(content), "\n") {
		logger.Print("")
	}

	return nil
}
