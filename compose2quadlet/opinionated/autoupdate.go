package opinionated

import (
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func ApplyAutoUpdate(units []c2qtypes.QuadletUnit, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	if !cfg.AutoUpdate {
		return units
	}

	for ui := range units {
		if units[ui].Type != c2qtypes.UnitContainer {
			continue
		}
		// D10: jobs are started manually or by timers, not auto-updated.
		if isJobUnit(units[ui], cfg) {
			continue
		}
		// C2Q-18: containers whose image comes from a build (native .build
		// reference or a pseudo .cq-build service dependency) are updated
		// by rebuilding, not by AutoUpdate.
		if dependsOnBuild(units, units[ui]) {
			continue
		}
		for si := range units[ui].Sections {
			if units[ui].Sections[si].Name != c2qtypes.SectionContainer {
				continue
			}
			found := false
			for _, d := range units[ui].Sections[si].Directives {
				if d.Key == "AutoUpdate" {
					found = true
					break
				}
			}
			if !found {
				units[ui].Sections[si].Directives = append(units[ui].Sections[si].Directives,
					c2qtypes.Directive{Key: "AutoUpdate", Values: []string{"registry"}})
			}
		}
	}

	return units
}

// dependsOnBuild reports whether the container unit references a build
// unit: a native .build reference in Image= or an After=/Requires= link to
// a pseudo .cq-build service (applied by ApplyReferences).
func dependsOnBuild(all []c2qtypes.QuadletUnit, u c2qtypes.QuadletUnit) bool {
	for si := range u.Sections {
		sec := &u.Sections[si]
		if sec.Name == c2qtypes.SectionContainer {
			for _, d := range sec.Directives {
				if d.Key == "Image" && len(d.Values) > 0 && strings.HasSuffix(d.Values[0], ".build") {
					return true
				}
			}
		}
		if sec.Name == c2qtypes.SectionUnit {
			pseudoBuilds := make(map[string]bool)
			for _, other := range all {
				if other.Type == c2qtypes.UnitCQBuild {
					pseudoBuilds[other.Name+"-build.service"] = true
				}
			}
			for _, d := range sec.Directives {
				if d.Key != "After" && d.Key != "Requires" && d.Key != "BindsTo" {
					continue
				}
				for _, v := range d.Values {
					if pseudoBuilds[v] {
						return true
					}
				}
			}
		}
	}
	return false
}
