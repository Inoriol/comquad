package opinionated

import (
	"fmt"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

const autoNSRangeSize = 65535

func ApplyAutoNS(units []c2qtypes.QuadletUnit, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	if cfg.AutoNS == nil {
		return units
	}

	prefix := unitPrefix(cfg)
	anchorUnitName := prefix + cfg.AutoNS.AnchorService
	anchorServiceRef := anchorUnitName + ".service"
	anchorContainerName := resolveContainerName(units, anchorUnitName, cfg.AutoNS.AnchorService, cfg)

	// C2Q-19: a missing anchor means every other container would join a
	// nonexistent container namespace. Fail loudly instead.
	anchorFound := false
	for _, u := range units {
		if u.Type == c2qtypes.UnitContainer && u.Name == anchorUnitName {
			anchorFound = true
			break
		}
	}
	if !anchorFound {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningFatal,
			Service: cfg.AutoNS.AnchorService,
			Field:   "autons.anchor",
			Message: fmt.Sprintf("AutoNS anchor service %q has no generated container unit", cfg.AutoNS.AnchorService),
		})
		return units
	}

	autoNSAnchorArg := fmt.Sprintf("--userns=auto:uidmapping=0:%d:%d", cfg.AutoNS.StackBaseUID, autoNSRangeSize)
	autoNSJoinArg := fmt.Sprintf("--userns=container:%s", anchorContainerName)
	idmapOpt := "idmap"

	for ui := range units {
		if units[ui].Type != c2qtypes.UnitContainer {
			continue
		}

		isAnchor := units[ui].Name == anchorUnitName

		for si := range units[ui].Sections {
			sec := &units[ui].Sections[si]

			if sec.Name == c2qtypes.SectionContainer {
				for di := range sec.Directives {
					d := &sec.Directives[di]
					if d.Key == "Volume" {
						for vi := range d.Values {
							d.Values[vi] = appendVolumeOption(d.Values[vi], idmapOpt)
						}
					}
					if d.Key == "Mount" {
						for vi := range d.Values {
							d.Values[vi] = appendMountOption(d.Values[vi], idmapOpt)
						}
					}
				}

				if isAnchor {
					sec.Directives = append(sec.Directives,
						c2qtypes.Directive{Key: "PodmanArgs", Values: []string{autoNSAnchorArg}})
				} else {
					sec.Directives = append(sec.Directives,
						c2qtypes.Directive{Key: "PodmanArgs", Values: []string{autoNSJoinArg}})
				}
			}

			if sec.Name == c2qtypes.SectionUnit && !isAnchor {
				sec.Directives = append(sec.Directives,
					c2qtypes.Directive{Key: "After", Values: []string{anchorServiceRef}})
				sec.Directives = append(sec.Directives,
					c2qtypes.Directive{Key: "Requires", Values: []string{anchorServiceRef}})
			}
		}

		if !isAnchor {
			hasUnitSection := false
			for si := range units[ui].Sections {
				if units[ui].Sections[si].Name == c2qtypes.SectionUnit {
					hasUnitSection = true
					break
				}
			}
			if !hasUnitSection {
				units[ui].Sections = append([]c2qtypes.Section{{
					Name: c2qtypes.SectionUnit,
					Directives: []c2qtypes.Directive{
						{Key: "After", Values: []string{anchorServiceRef}},
						{Key: "Requires", Values: []string{anchorServiceRef}},
					},
				}}, units[ui].Sections...)
			}
		}
	}

	return units
}

func resolveContainerName(units []c2qtypes.QuadletUnit, unitName string, composeServiceName string, cfg *c2qtypes.Config) string {
	for ui := range units {
		if units[ui].Name != unitName || units[ui].Type != c2qtypes.UnitContainer {
			continue
		}
		for si := range units[ui].Sections {
			if units[ui].Sections[si].Name != c2qtypes.SectionContainer {
				continue
			}
			for di := range units[ui].Sections[si].Directives {
				if units[ui].Sections[si].Directives[di].Key == "ContainerName" && len(units[ui].Sections[si].Directives[di].Values) > 0 {
					return units[ui].Sections[si].Directives[di].Values[0]
				}
			}
		}
	}
	return cfg.ProjectName + "-" + composeServiceName
}

// appendVolumeOption appends the idmap option to a Volume= value, adding
// it to the options field when one exists (C2Q-6) and skipping when the
// option list already carries idmap.
func appendVolumeOption(value string, opt string) string {
	first := strings.IndexByte(value, ':')
	if first < 0 {
		return value
	}
	second := strings.IndexByte(value[first+1:], ':')
	if second < 0 {
		return value + ":" + opt
	}
	if hasVolumeOption(value, "idmap") {
		return value
	}
	return value + "," + opt
}

// appendMountOption appends the idmap option to a Mount= value. Mount= is a
// comma-separated field list; the option may appear as a bare field or
// inside an options= list, both of which are checked as whole fields rather
// than substrings (C2Q-19).
func appendMountOption(value string, opt string) string {
	fields := strings.Split(value, ",")
	optionsIdx := -1
	for i, f := range fields {
		if f == opt {
			return value
		}
		if strings.HasPrefix(f, "options=") {
			optionsIdx = i
		}
	}
	if optionsIdx == -1 {
		return value + ",options=" + opt
	}
	fields[optionsIdx] = fields[optionsIdx] + "," + opt
	return strings.Join(fields, ",")
}

// hasVolumeOption reports whether the options field contains the option.
func hasVolumeOption(value, opt string) bool {
	first := strings.IndexByte(value, ':')
	if first < 0 {
		return false
	}
	second := strings.IndexByte(value[first+1:], ':')
	if second < 0 {
		return false
	}
	rest := value[first+second+2:]
	for _, o := range strings.Split(rest, ",") {
		if o == opt {
			return true
		}
	}
	return false
}
