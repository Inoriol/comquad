package opinionated

import (
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func ApplySELinux(units []c2qtypes.QuadletUnit, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	if !cfg.SelinuxContext {
		return units
	}

	for ui := range units {
		if units[ui].Type != c2qtypes.UnitContainer {
			continue
		}
		for si := range units[ui].Sections {
			if units[ui].Sections[si].Name != c2qtypes.SectionContainer {
				continue
			}
			for di := range units[ui].Sections[si].Directives {
				d := &units[ui].Sections[si].Directives[di]

				if d.Key == "Volume" || d.Key == "Mount" {
					for vi := range d.Values {
						if hasSELinuxContext(d.Values[vi]) {
							continue
						}
						if d.Key == "Mount" {
							if isSharedMount(d.Values[vi], cfg.SharedVolumes) {
								d.Values[vi] = d.Values[vi] + ",relabel=shared"
							} else {
								d.Values[vi] = d.Values[vi] + ",relabel=private"
							}
						} else {
							if isSharedVolume(d.Values[vi], cfg.SharedVolumes, cfg) {
								d.Values[vi] = appendVolumeLabel(d.Values[vi], "z")
							} else {
								d.Values[vi] = appendVolumeLabel(d.Values[vi], "Z")
							}
						}
					}
				}
			}
		}
	}

	return units
}

// appendVolumeOption appends an SELinux label to a Volume= value, adding it
// to the options field (after the second colon) instead of blindly joining
// with a comma (C2Q-6): "/a:/a" becomes "/a:/a:Z", "/a:/a:ro" becomes
// "/a:/a:ro,Z".
func appendVolumeLabel(value, label string) string {
	first := strings.IndexByte(value, ':')
	if first < 0 {
		// No colon: bare named-volume reference "name" → "name:Z"? Quadlet
		// Volume= needs src:dst; leave untouched for safety.
		return value
	}
	second := strings.IndexByte(value[first+1:], ':')
	if second < 0 {
		// src:dst without options → src:dst:label
		return value + ":" + label
	}
	// src:dst:opts → src:dst:opts,label
	return value + "," + label
}

func isSharedMount(value string, shared map[string]bool) bool {
	sourceIdx := strings.Index(value, "source=")
	if sourceIdx == -1 {
		return false
	}
	rest := value[sourceIdx+7:]
	commaIdx := strings.Index(rest, ",")
	var source string
	if commaIdx == -1 {
		source = rest
	} else {
		source = rest[:commaIdx]
	}
	return shared[source]
}

// isSharedVolume reports whether the volume referenced by a Volume= value
// is shared between services. The value is the already-prefixed name
// ("cq-<project>-<volume>.volume:/path"); the logical name is looked up in
// the pre-prefix SharedVolumes map (C2Q-5: no hardcoded "cq-" or
// first-dash splitting).
func isSharedVolume(value string, shared map[string]bool, cfg *c2qtypes.Config) bool {
	colonIdx := strings.Index(value, ":")
	if colonIdx == -1 {
		return false
	}
	volName := value[:colonIdx]
	if strings.HasSuffix(volName, ".volume") {
		volName = strings.TrimSuffix(volName, ".volume")
	}
	// Strip the unit prefix (unitPrefix) to get the logical volume name.
	prefix := unitPrefix(cfg)
	volName = strings.TrimPrefix(volName, prefix)

	// A volume name that itself contains the project name (external
	// volumes) is checked as-is; otherwise the logical name is shared.
	if shared[volName] {
		return true
	}
	return shared[strings.TrimPrefix(volName, cfg.ProjectName+"-")]
}

func hasSELinuxContext(v string) bool {
	if strings.Contains(v, "relabel=") {
		return true
	}
	// Check all comma-separated options of the last field (C2Q-6: "ro,z"
	// must not be treated as unlabeled).
	lastColon := strings.LastIndex(v, ":")
	if lastColon == -1 {
		return false
	}
	rest := v[lastColon+1:]
	for _, opt := range strings.Split(rest, ",") {
		if opt == "z" || opt == "Z" {
			return true
		}
	}
	return false
}
