package opinionated

import (
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// unitPrefix returns the file name prefix for generated units (C2Q-4).
// With a project name: "<FilePrefix><ProjectName>-". Without one: just
// FilePrefix (which already ends with "-" by default), so no "cq--" or
// leading-dash names are produced. Matches ApplyPrefix exactly.
func unitPrefix(cfg *c2qtypes.Config) string {
	if cfg.ProjectName != "" {
		return cfg.FilePrefix + cfg.ProjectName + "-"
	}
	return cfg.FilePrefix
}

func ApplyPrefix(units []c2qtypes.QuadletUnit, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	prefix := unitPrefix(cfg)
	if prefix == "" {
		return units
	}
	for i := range units {
		units[i].Name = prefix + units[i].Name
	}
	return units
}

// isJobUnit reports whether the container unit belongs to a job (D10).
func isJobUnit(u c2qtypes.QuadletUnit, cfg *c2qtypes.Config) bool {
	if u.Type != c2qtypes.UnitContainer || cfg.JobNames == nil {
		return false
	}
	prefix := unitPrefix(cfg)
	svcName := strings.TrimPrefix(u.Name, prefix)
	return cfg.JobNames[svcName]
}
