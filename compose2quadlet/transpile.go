package compose2quadlet

import (
	"context"
	"errors"
	"path/filepath"
	"sort"

	"github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/Inoriol/comquad/compose2quadlet/mapper"
	"github.com/Inoriol/comquad/compose2quadlet/opinionated"
	"github.com/compose-spec/compose-go/v2/cli"
	composetypes "github.com/compose-spec/compose-go/v2/types"
)

// TranspileResult carries the generated units plus all warnings collected
// during the pipeline (C2Q-16), so callers can surface degraded or skipped
// mappings without wiring an Info callback.
type TranspileResult struct {
	Units    []QuadletUnit
	Warnings []Warning
}

// TranspileWithWarnings is Transpile with the warnings returned to the
// caller. The fatal-warning check runs after the opinionated transforms so
// warnings raised there also fail the transpile.
func TranspileWithWarnings(project *composetypes.Project, opts ...TranspileOption) (TranspileResult, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	units, err := transpile(project, cfg)
	if err != nil {
		return TranspileResult{}, err
	}
	return TranspileResult{Units: units, Warnings: cfg.Warnings}, nil
}

// Transpile converts a compose project into quadlet units.
func Transpile(project *composetypes.Project, opts ...TranspileOption) ([]QuadletUnit, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	return transpile(project, cfg)
}

func transpile(project *composetypes.Project, cfg *types.Config) ([]QuadletUnit, error) {
	if cfg.ExternalNetworks == nil {
		cfg.ExternalNetworks = make(map[string]string)
	}
	for name, network := range project.Networks {
		if network.External {
			actual := network.Name
			if actual == "" {
				actual = name
			}
			cfg.ExternalNetworks[name] = actual
		}
	}
	if cfg.ExternalVolumes == nil {
		cfg.ExternalVolumes = make(map[string]string)
	}
	for name, volume := range project.Volumes {
		if volume.External {
			actual := volume.Name
			if actual == "" {
				actual = name
			}
			cfg.ExternalVolumes[name] = actual
		}
	}

	cfg.SharedVolumes = analyzeSharedVolumes(project.Services)

	cfg.ContainerNames = make(map[string]string)
	for name, s := range project.Services {
		if s.ContainerName != "" {
			cfg.ContainerNames[name] = s.ContainerName
		}
	}

	cfg.JobNames = make(map[string]bool)
	for name := range project.Jobs {
		cfg.JobNames[name] = true
	}

	var units []QuadletUnit
	secretUnitMap := make(map[string]QuadletUnit)

	for _, name := range sortedServiceNames(project.Services) {
		svc := project.Services[name]

		// Work on a copy so the caller's project is never mutated (C2Q-2):
		// PremapSecrets strips secrets/configs from the service before field
		// mapping, which must not affect the input.
		svcMapped := svc
		secretDirs, secretUnits := mapper.PremapSecrets(&svcMapped, project.Secrets, project.Configs, cfg)
		svc = svcMapped

		for _, su := range secretUnits {
			if _, exists := secretUnitMap[su.Name]; !exists {
				secretUnitMap[su.Name] = su
			}
		}

		var sections []Section

		unitDirs := mapper.Unit(svc, cfg)
		unitDirs = append(unitDirs, mapper.RestartUnitDirectives(svc, cfg)...)
		if len(unitDirs) > 0 {
			sections = append(sections, Section{Name: SectionUnit, Directives: unitDirs})
		}

		containerDirs := mapper.Container(svc, cfg)
		hcDirs := mapper.Healthcheck(svc, cfg)
		containerDirs = append(containerDirs, hcDirs...)
		containerDirs = append(containerDirs, secretDirs...)

		if len(containerDirs) > 0 {
			sections = append(sections, Section{Name: SectionContainer, Directives: containerDirs})
		}

		serviceDirs := mapper.Service(svc, cfg)
		depServiceDirs := mapper.UnitService(svc, cfg)
		serviceDirs = append(serviceDirs, depServiceDirs...)
		if len(serviceDirs) > 0 {
			sections = append(sections, Section{Name: SectionService, Directives: serviceDirs})
		}

		if len(sections) == 0 {
			continue
		}

		units = append(units, QuadletUnit{
			Type:     UnitContainer,
			Name:     name,
			Sections: sections,
		})
	}

	for _, su := range sortedSecretUnits(secretUnitMap) {
		units = append(units, su)
	}

	imagUnits := mapper.Images(project.Services, cfg)
	units = append(units, imagUnits...)

	buildUnits := mapper.Builds(project.Services, cfg)
	units = append(units, buildUnits...)

	netUnits := mapper.Networks(project.Networks, cfg)
	units = append(units, netUnits...)

	volUnits := mapper.Volumes(project.Volumes, cfg)
	units = append(units, volUnits...)

	for _, jobName := range sortedJobNames(project.Jobs) {
		job := project.Jobs[jobName]
		name := jobName
		var sections []Section

		// Jobs share the service mapping (MAP-14): secrets, configs,
		// healthcheck, extensions and resource limits all apply.
		svcMapped := mapper.JobAsService(job)
		secretDirs, secretUnits := mapper.PremapSecrets(&svcMapped, project.Secrets, project.Configs, cfg)

		for _, su := range secretUnits {
			if _, exists := secretUnitMap[su.Name]; !exists {
				secretUnitMap[su.Name] = su
			}
		}

		unitDirs := mapper.JobUnit(job, cfg)
		unitDirs = append(unitDirs, mapper.JobUnitService(job, cfg)...)
		if len(unitDirs) > 0 {
			sections = append(sections, Section{Name: SectionUnit, Directives: unitDirs})
		}

		containerDirs := mapper.JobContainer(job, cfg)
		containerDirs = append(containerDirs, mapper.Healthcheck(svcMapped, cfg)...)
		containerDirs = append(containerDirs, secretDirs...)
		if len(containerDirs) > 0 {
			sections = append(sections, Section{Name: SectionContainer, Directives: containerDirs})
		}

		if len(sections) == 0 {
			continue
		}

		units = append(units, QuadletUnit{
			Type:     UnitContainer,
			Name:     name,
			Sections: sections,
		})
	}

	jobImageUnits := mapper.JobImages(project.Jobs, cfg)
	units = append(units, jobImageUnits...)

	jobBuildUnits := mapper.JobBuilds(project.Jobs, cfg)
	units = append(units, jobBuildUnits...)

	timerUnits := mapper.Timers(project.Jobs, cfg)
	units = append(units, timerUnits...)

	units = opinionated.Apply(units, cfg)

	// Deterministic slice order (C2Q-8): stable (type, name) sorting makes
	// repeated Transpile runs byte-identical.
	sort.SliceStable(units, func(i, j int) bool {
		if units[i].Type != units[j].Type {
			return units[i].Type < units[j].Type
		}
		return units[i].Name < units[j].Name
	})

	// Fatal warnings raised anywhere in the pipeline (including the
	// opinionated transforms) fail the transpile (C2Q-16).
	for _, w := range cfg.Warnings {
		if w.Level == WarningFatal {
			return nil, errors.New(w.Message)
		}
	}

	return units, nil
}

func TranspileFile(composePath string, opts ...TranspileOption) ([]QuadletUnit, error) {
	tmpCfg := defaultConfig()
	for _, opt := range opts {
		opt(tmpCfg)
	}

	project, err := LoadProjectWithProjectName(composePath, tmpCfg.ProjectName, tmpCfg.Profiles...)
	if err != nil {
		return nil, err
	}

	absPath, err := filepath.Abs(composePath)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)

	opts = append(opts,
		WithWorkingDirectory(dir),
	)

	return Transpile(project, opts...)
}

func LoadProject(composePath string, profiles ...string) (*composetypes.Project, error) {
	return LoadProjectWithProjectName(composePath, "", profiles...)
}

// LoadProjectWithProjectName loads the compose project with an explicit
// project name so top-level network/volume names derive from it (C2Q-9).
// An empty name falls back to the compose file's `name:` field and then the
// directory name (compose-go defaults).
func LoadProjectWithProjectName(composePath, projectName string, profiles ...string) (*composetypes.Project, error) {
	absPath, err := filepath.Abs(composePath)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)

	cliOpts := []cli.ProjectOptionsFn{
		cli.WithOsEnv,
		cli.WithDotEnv,
		cli.WithWorkingDirectory(dir),
		cli.WithDefaultProfiles(profiles...),
	}
	if projectName != "" {
		cliOpts = append(cliOpts, cli.WithName(projectName))
	}

	projectOpts, err := cli.NewProjectOptions(
		[]string{absPath},
		cliOpts...,
	)
	if err != nil {
		return nil, err
	}

	return projectOpts.LoadProject(context.Background())
}

// sortedServiceNames returns service names in deterministic (sorted) order.
func sortedServiceNames(services composetypes.Services) []string {
	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// sortedJobNames returns job names in deterministic (sorted) order.
func sortedJobNames(jobs composetypes.Jobs) []string {
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// sortedSecretUnits returns secret units sorted by name for a stable slice
// order (C2Q-8).
func sortedSecretUnits(m map[string]QuadletUnit) []QuadletUnit {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]QuadletUnit, 0, len(names))
	for _, name := range names {
		out = append(out, m[name])
	}
	return out
}

func analyzeSharedVolumes(services composetypes.Services) map[string]bool {
	namedVolRefs := make(map[string]int)
	bindMountRefs := make(map[string]int)

	for _, svc := range services {
		seenNamed := make(map[string]bool)
		seenBind := make(map[string]bool)
		for _, v := range svc.Volumes {
			if v.Type == composetypes.VolumeTypeBind {
				source := v.Source
				if !seenBind[source] {
					bindMountRefs[source]++
					seenBind[source] = true
				}
			} else if v.Type == composetypes.VolumeTypeVolume && v.Source != "" {
				// Only real named volumes count; anonymous volumes and
				// unsupported mount types (npipe, image, ...) are not
				// shared named volumes (C2Q-18).
				name := v.Source
				if !seenNamed[name] {
					namedVolRefs[name]++
					seenNamed[name] = true
				}
			}
		}
	}

	shared := make(map[string]bool)
	for name, count := range namedVolRefs {
		if count > 1 {
			shared[name] = true
		}
	}
	for path, count := range bindMountRefs {
		if count > 1 {
			shared[path] = true
		}
	}
	return shared
}
