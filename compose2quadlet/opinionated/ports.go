package opinionated

import (
	"fmt"
	"strconv"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func ApplyPortOffset(units []c2qtypes.QuadletUnit, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	if cfg.PortOffset == 0 {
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
				if d.Key != "PublishPort" {
					continue
				}
				for vi := range d.Values {
					original := d.Values[vi]
					d.Values[vi] = offsetPort(d.Values[vi], cfg.PortOffset)
					if cfg.Info != nil && d.Values[vi] != original {
						cfg.Info(fmt.Sprintf("Offset port in %s.container: %s → %s", units[ui].Name, original, d.Values[vi]))
					}
				}
			}
		}
	}

	return units
}

// offsetPort shifts the host port of a PublishPort= value when it is
// privileged (< 1024, C2Q-17). Ranges shift both ends; a bare container-only
// port is left unchanged because its host port is auto-assigned and thus
// unprivileged.
func offsetPort(port string, offset int) string {
	proto := ""
	if idx := strings.LastIndexByte(port, '/'); idx >= 0 {
		proto = port[idx:]
		port = port[:idx]
	}

	last := lastColonOutsideBrackets(port)
	if last < 0 {
		// Bare container port: no host port to shift.
		return port + proto
	}
	container := port[last+1:]
	prefix := port[:last]

	hostIdx := lastColonOutsideBrackets(prefix)
	var ip, hostPart string
	if hostIdx < 0 {
		hostPart = prefix
	} else {
		ip = prefix[:hostIdx]
		hostPart = prefix[hostIdx+1:]
	}

	if shifted := offsetPortValue(hostPart, offset); shifted != hostPart {
		hostPart = shifted
	} else {
		return port + proto
	}

	if hostIdx < 0 {
		return hostPart + ":" + container + proto
	}
	return ip + ":" + hostPart + ":" + container + proto
}

// lastColonOutsideBrackets returns the index of the last ':' that is not
// inside an [..] bracket group, or -1.
func lastColonOutsideBrackets(s string) int {
	depth := 0
	last := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
		case ':':
			if depth == 0 {
				last = i
			}
		}
	}
	return last
}

// offsetPortValue shifts a host port or "a-b" range when the value is
// privileged (< 1024). Returns the input unchanged when nothing qualifies.
func offsetPortValue(value string, offset int) string {
	if idx := strings.IndexByte(value, '-'); idx >= 0 {
		lo, loErr := strconv.Atoi(value[:idx])
		hi, hiErr := strconv.Atoi(value[idx+1:])
		if loErr != nil || hiErr != nil {
			return value
		}
		if lo >= 1024 && hi >= 1024 {
			return value
		}
		if lo < 1024 {
			lo += offset
		}
		if hi < 1024 {
			hi += offset
		}
		return strconv.Itoa(lo) + "-" + strconv.Itoa(hi)
	}
	n, err := strconv.Atoi(value)
	if err != nil || n >= 1024 {
		return value
	}
	return strconv.Itoa(n + offset)
}
