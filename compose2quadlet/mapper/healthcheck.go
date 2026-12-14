package mapper

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func Healthcheck(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	if svc.HealthCheck == nil {
		return nil
	}
	hc := svc.HealthCheck
	if hc.Disable {
		// HealthCmd=none disables an image-defined HEALTHCHECK too (MAP-10).
		return []c2qtypes.Directive{{Key: "HealthCmd", Values: []string{"none"}}}
	}
	var dirs []c2qtypes.Directive

	if len(hc.Test) > 0 {
		switch {
		case strings.EqualFold(hc.Test[0], "NONE"):
			dirs = append(dirs, c2qtypes.Directive{Key: "HealthCmd", Values: []string{"none"}})
		case strings.EqualFold(hc.Test[0], "CMD-SHELL"):
			// Podman runs HealthCmd via the shell; the raw string is passed
			// through unquoted and without a /bin/sh prefix (MAP-10).
			cmd := strings.Join(hc.Test[1:], " ")
			dirs = append(dirs, c2qtypes.Directive{Key: "HealthCmd", Values: []string{cmd}})
		case strings.EqualFold(hc.Test[0], "CMD"):
			dirs = append(dirs, c2qtypes.Directive{Key: "HealthCmd", Values: []string{formatHealthCmd(hc.Test[1:])}})
		default:
			// No CMD/CMD-SHELL prefix: the list is the argv.
			dirs = append(dirs, c2qtypes.Directive{Key: "HealthCmd", Values: []string{formatHealthCmd(hc.Test)}})
		}
	}

	if hc.Interval != nil {
		dirs = append(dirs, c2qtypes.Directive{Key: "HealthInterval", Values: []string{time.Duration(*hc.Interval).String()}})
	}
	if hc.Timeout != nil {
		dirs = append(dirs, c2qtypes.Directive{Key: "HealthTimeout", Values: []string{time.Duration(*hc.Timeout).String()}})
	}
	if hc.Retries != nil {
		dirs = append(dirs, c2qtypes.Directive{Key: "HealthRetries", Values: []string{strconv.FormatUint(*hc.Retries, 10)}})
	}
	if hc.StartPeriod != nil {
		dirs = append(dirs, c2qtypes.Directive{Key: "HealthStartPeriod", Values: []string{time.Duration(*hc.StartPeriod).String()}})
	}
	if hc.StartInterval != nil {
		if cfg.PodmanVersion.AtLeast(5, 0) {
			dirs = append(dirs, c2qtypes.Directive{Key: "HealthStartupInterval", Values: []string{time.Duration(*hc.StartInterval).String()}})
		} else {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: svc.Name,
				Field:   "healthcheck.start_interval",
				Message: "HealthStartupInterval (startup healthchecks) requires podman >= 5.0.0",
				Since:   "5.0.0",
			})
		}
	}

	return dirs
}

// formatHealthCmd renders a healthcheck argv: single element as-is,
// multiple elements as a JSON array (podman --health-cmd accepts it).
func formatHealthCmd(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	b, err := json.Marshal(parts)
	if err != nil {
		return strings.Join(parts, " ")
	}
	return string(b)
}
