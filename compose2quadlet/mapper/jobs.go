package mapper

import (
	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

// jobAsService converts a JobConfig into a ServiceConfig so jobs share the
// service mapping code (MAP-14): resource limits, healthcheck, secrets,
// configs, x-extensions, container naming, build args, entrypoint/command
// formatting, ports and pull policy now all behave the same as services.
// Job-only fields (Triggers) are handled by the Timers mapper.
func jobAsService(job types.JobConfig) types.ServiceConfig {
	return types.ServiceConfig{
		Name:          job.Name,
		ContainerSpec: job.ContainerSpec,
		WorkloadSpec:  job.WorkloadSpec,
		Extensions:    job.Extensions,
	}
}

// JobAsService is the exported form of jobAsService, used by the transpile
// pipeline to premap secrets for jobs.
func JobAsService(job types.JobConfig) types.ServiceConfig {
	return jobAsService(job)
}

// jobsAsServices converts a whole job map for the shared structural mappers.
func jobsAsServices(jobs types.Jobs) types.Services {
	services := make(types.Services, len(jobs))
	for name, job := range jobs {
		services[name] = jobAsService(job)
	}
	return services
}

// JobContainer maps job configuration to [Container] directives using the
// shared service mapping (MAP-14).
func JobContainer(job types.JobConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return Container(jobAsService(job), cfg)
}

// JobUnit generates [Unit] dependencies for jobs via the shared service
// mapping (depends_on with health polling and x-systemd extensions).
func JobUnit(job types.JobConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return Unit(jobAsService(job), cfg)
}

// JobUnitService generates [Service] directives for jobs via the shared
// service mapping (resource limits), plus the health-poll hooks from
// depends_on.
func JobUnitService(job types.JobConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return append(UnitService(jobAsService(job), cfg), Service(jobAsService(job), cfg)...)
}

// JobImages generates .image companion units for jobs via the shared mapper.
func JobImages(jobs types.Jobs, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	return Images(jobsAsServices(jobs), cfg)
}

// JobBuilds generates .build companion units for jobs via the shared mapper.
func JobBuilds(jobs types.Jobs, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	return Builds(jobsAsServices(jobs), cfg)
}
