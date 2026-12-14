package mapper

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func Service(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	dirs = append(dirs, memory(svc, cfg)...)
	dirs = append(dirs, cpu(svc, cfg, svc.Deploy)...)
	dirs = append(dirs, tasksMax(svc, cfg, svc.Deploy)...)
	dirs = append(dirs, oom(svc, cfg)...)
	dirs = append(dirs, blkio(svc, cfg)...)
	dirs = append(dirs, restart(svc, cfg)...)
	dirs = append(dirs, ulimitsP2(svc, cfg)...)
	dirs = append(dirs, slice(svc, cfg)...)

	svcExt, _ := ExtractSystemdExtensions(svc, cfg)
	dirs = MergeDirectives(dirs, svcExt)

	return dirs
}

func memory(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	deployMemLimit := int64(0)
	if svc.Deploy != nil && svc.Deploy.Resources.Limits != nil && svc.Deploy.Resources.Limits.MemoryBytes > 0 {
		deployMemLimit = int64(svc.Deploy.Resources.Limits.MemoryBytes)
	}

	// MAP-20: when both mem_limit and deploy.resources.limits.memory are
	// set, prefer deploy and warn instead of emitting a duplicate MemoryMax.
	memLimit := int64(svc.MemLimit)
	if deployMemLimit > 0 {
		if memLimit > 0 && memLimit != deployMemLimit && cfg != nil {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: svc.Name,
				Field:   "mem_limit",
				Message: "mem_limit conflicts with deploy.resources.limits.memory; deploy value wins",
			})
		}
		memLimit = deployMemLimit
	}
	if memLimit > 0 && (!cfg.PodmanVersion.AtLeast(5, 5) || memLimit == deployMemLimit) {
		// svc.MemLimit switches to the container-side Memory= directive at
		// podman 5.5; the deploy-resource path keeps MemoryMax, which is
		// valid at every version and enforced by systemd.
		dirs = append(dirs, c2qtypes.Directive{Key: "MemoryMax", Values: []string{strconv.FormatInt(memLimit, 10)}})
	}
	if svc.MemReservation > 0 {
		dirs = append(dirs, c2qtypes.Directive{Key: "MemoryLow", Values: []string{strconv.FormatInt(int64(svc.MemReservation), 10)}})
	}
	if svc.Deploy != nil {
		if svc.Deploy.Resources.Reservations != nil && svc.Deploy.Resources.Reservations.MemoryBytes > 0 {
			dirs = append(dirs, c2qtypes.Directive{Key: "MemoryLow", Values: []string{strconv.FormatInt(int64(svc.Deploy.Resources.Reservations.MemoryBytes), 10)}})
		}
	}

	// MAP-20: compose memswap_limit is the TOTAL of memory + swap, while
	// systemd MemorySwapMax is the swap-only limit.
	if svc.MemSwapLimit != 0 {
		switch {
		case svc.MemSwapLimit == -1:
			dirs = append(dirs, c2qtypes.Directive{Key: "MemorySwapMax", Values: []string{"infinity"}})
		case svc.MemSwapLimit > 0:
			swap := int64(svc.MemSwapLimit)
			if memLimit > 0 {
				swap -= memLimit
			}
			if swap > 0 {
				dirs = append(dirs, c2qtypes.Directive{Key: "MemorySwapMax", Values: []string{strconv.FormatInt(swap, 10)}})
			}
		}
	}

	return dirs
}

func cpu(svc types.ServiceConfig, cfg *c2qtypes.Config, deploy *types.DeployConfig) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	if svc.CPUS > 0 {
		quota := int(math.Round(float64(svc.CPUS) * 100))
		dirs = append(dirs, c2qtypes.Directive{Key: "CPUQuota", Values: []string{fmt.Sprintf("%d%%", quota)}})
	}
	if svc.CPUShares > 0 {
		weight := max(1, int(svc.CPUShares*100/1024))
		dirs = append(dirs, c2qtypes.Directive{Key: "CPUWeight", Values: []string{strconv.Itoa(weight)}})
	}
	if svc.CPUPeriod > 0 {
		dirs = append(dirs, c2qtypes.Directive{Key: "CPUQuotaPeriodSec", Values: []string{fmt.Sprintf("%dms", svc.CPUPeriod/1000)}})
	}
	if svc.CPUQuota > 0 && svc.CPUS == 0 {
		// MAP-20: the percentage is quota/period*100 using the actual
		// period (default 100000us), never 0%.
		period := int64(svc.CPUPeriod)
		if period <= 0 {
			period = 100000
		}
		pct := int(math.Round(float64(svc.CPUQuota) * 100 / float64(period)))
		if pct < 1 {
			pct = 1
		}
		dirs = append(dirs, c2qtypes.Directive{Key: "CPUQuota", Values: []string{fmt.Sprintf("%d%%", pct)}})
	}
	if svc.CPUSet != "" {
		dirs = append(dirs, c2qtypes.Directive{Key: "AllowedCPUs", Values: []string{svc.CPUSet}})
	}

	if deploy != nil {
		if deploy.Resources.Limits != nil && deploy.Resources.Limits.NanoCPUs > 0 && svc.CPUS == 0 && svc.CPUQuota == 0 {
			quota := int(math.Round(float64(deploy.Resources.Limits.NanoCPUs) * 100 / 1e9))
			dirs = append(dirs, c2qtypes.Directive{Key: "CPUQuota", Values: []string{fmt.Sprintf("%d%%", quota)}})
		}
		if deploy.Resources.Reservations != nil && deploy.Resources.Reservations.NanoCPUs > 0 && svc.CPUShares == 0 {
			weight := max(1, int(math.Round(float64(deploy.Resources.Reservations.NanoCPUs)*100/1e9)))
			dirs = append(dirs, c2qtypes.Directive{Key: "CPUWeight", Values: []string{strconv.Itoa(weight)}})
		}
	}

	return dirs
}

func tasksMax(svc types.ServiceConfig, cfg *c2qtypes.Config, deploy *types.DeployConfig) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	if svc.PidsLimit > 0 {
		dirs = append(dirs, c2qtypes.Directive{Key: "TasksMax", Values: []string{strconv.FormatInt(svc.PidsLimit, 10)}})
	}
	if deploy != nil && deploy.Resources.Limits != nil && deploy.Resources.Limits.Pids > 0 {
		dirs = append(dirs, c2qtypes.Directive{Key: "TasksMax", Values: []string{strconv.FormatInt(deploy.Resources.Limits.Pids, 10)}})
	}

	return dirs
}

func oom(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	if svc.OomScoreAdj != 0 {
		dirs = append(dirs, c2qtypes.Directive{Key: "OOMScoreAdjust", Values: []string{strconv.FormatInt(svc.OomScoreAdj, 10)}})
	}

	return dirs
}

func blkio(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	if svc.BlkioConfig == nil {
		return nil
	}
	var dirs []c2qtypes.Directive

	if svc.BlkioConfig.Weight > 0 {
		dirs = append(dirs, c2qtypes.Directive{Key: "IOWeight", Values: []string{strconv.Itoa(int(svc.BlkioConfig.Weight))}})
	}
	for _, wd := range svc.BlkioConfig.WeightDevice {
		dirs = append(dirs, c2qtypes.Directive{Key: "IODeviceWeight", Values: []string{fmt.Sprintf("%s %d", wd.Path, wd.Weight)}})
	}
	for _, td := range svc.BlkioConfig.DeviceReadBps {
		dirs = append(dirs, c2qtypes.Directive{Key: "IOReadBandwidthMax", Values: []string{fmt.Sprintf("%s %d", td.Path, td.Rate)}})
	}
	for _, td := range svc.BlkioConfig.DeviceWriteBps {
		dirs = append(dirs, c2qtypes.Directive{Key: "IOWriteBandwidthMax", Values: []string{fmt.Sprintf("%s %d", td.Path, td.Rate)}})
	}
	for _, td := range svc.BlkioConfig.DeviceReadIOps {
		dirs = append(dirs, c2qtypes.Directive{Key: "IOReadIOPSMax", Values: []string{fmt.Sprintf("%s %d", td.Path, td.Rate)}})
	}
	for _, td := range svc.BlkioConfig.DeviceWriteIOps {
		dirs = append(dirs, c2qtypes.Directive{Key: "IOWriteIOPSMax", Values: []string{fmt.Sprintf("%s %d", td.Path, td.Rate)}})
	}

	return dirs
}

func restart(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	if svc.Deploy != nil && svc.Deploy.RestartPolicy != nil {
		rp := svc.Deploy.RestartPolicy
		// MAP-6: restart_policy without a condition defaults to "any", but
		// the top-level restart: value is honoured when present.
		if rp.Condition == "" && restartDirective(svc.Restart) {
			return resolveRestart(svc.Restart)
		}
		return deployRestart(rp, cfg)
	}
	if restartDirective(svc.Restart) {
		return resolveRestart(svc.Restart)
	}
	return nil
}

func restartDirective(restart string) bool {
	return restart != "" && restart != "no"
}

func resolveRestart(restart string) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive
	switch {
	case restart == "always":
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"always"}})
	case restart == "unless-stopped":
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"always"}})
	case restart == "on-failure":
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"on-failure"}})
	case strings.HasPrefix(restart, "on-failure:"):
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"on-failure"}})
		// MAP-5: the burst limit goes to [Unit] via RestartUnitDirectives.
	default:
		return nil
	}
	return dirs
}

func deployRestart(rp *types.RestartPolicy, cfg *c2qtypes.Config) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	switch rp.Condition {
	case "", "any", "always":
		// Compose defaults to condition "any" when unset (MAP-6).
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"always"}})
	case "on-failure":
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"on-failure"}})
	case "none", "no":
		dirs = append(dirs, c2qtypes.Directive{Key: "Restart", Values: []string{"no"}})
	default:
		if cfg != nil {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Field:   "deploy.restart_policy.condition",
				Message: fmt.Sprintf("unknown restart condition %q, no Restart= directive emitted", rp.Condition),
			})
		}
		return nil
	}
	if rp.Delay != nil {
		secs := max(1, int(math.Round(float64(*rp.Delay)/1e9)))
		dirs = append(dirs, c2qtypes.Directive{Key: "RestartSec", Values: []string{strconv.Itoa(secs)}})
	}
	// MAP-4: restart_policy.window decides whether a restart counts as
	// successful — it has no RuntimeMaxSec equivalent, which would kill a
	// healthy service periodically. It only feeds StartLimitIntervalSec in
	// RestartUnitDirectives.
	if rp.Window != nil && cfg != nil {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Field:   "deploy.restart_policy.window",
			Message: "restart_policy.window has no systemd equivalent and is ignored (it is not mapped to RuntimeMaxSec, which would kill the service)",
		})
	}

	return dirs
}

// RestartUnitDirectives returns the [Unit] directives for restart rate
// limiting (MAP-5): StartLimitBurst and StartLimitIntervalSec belong in
// [Unit], not [Service].
func RestartUnitDirectives(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	if svc.Deploy != nil && svc.Deploy.RestartPolicy != nil {
		rp := svc.Deploy.RestartPolicy
		if rp.MaxAttempts != nil && *rp.MaxAttempts > 0 {
			dirs = append(dirs, c2qtypes.Directive{Key: "StartLimitBurst", Values: []string{strconv.FormatUint(*rp.MaxAttempts, 10)}})
			if rp.Window != nil {
				secs := max(1, int(math.Round(float64(*rp.Window)/1e9)))
				dirs = append(dirs, c2qtypes.Directive{Key: "StartLimitIntervalSec", Values: []string{strconv.Itoa(secs)}})
			}
			// Without a window, leave the systemd default interval.
		}
	}

	if strings.HasPrefix(svc.Restart, "on-failure:") {
		if n := strings.TrimPrefix(svc.Restart, "on-failure:"); n != "" {
			dirs = append(dirs, c2qtypes.Directive{Key: "StartLimitBurst", Values: []string{n}})
		}
	}

	return dirs
}

// knownUlimitNames are the compose ulimit names systemd supports as
// LimitXXX keys (MAP-20).
var knownUlimitNames = map[string]bool{
	"core": true, "cpu": true, "data": true, "fsize": true, "locks": true,
	"memlock": true, "msgqueue": true, "nice": true, "nofile": true,
	"nproc": true, "rss": true, "rtprio": true, "rttime": true,
	"sigpending": true, "stack": true,
}

func ulimitsP2(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	if len(svc.Ulimits) == 0 {
		return nil
	}
	var dirs []c2qtypes.Directive
	for _, name := range sortedKeys(svc.Ulimits) {
		u := svc.Ulimits[name]
		if !knownUlimitNames[strings.ToLower(name)] {
			if cfg != nil {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: svc.Name,
					Field:   "ulimits." + name,
					Message: "unknown ulimit name, skipped",
				})
			}
			continue
		}
		// MAP-20: a -1 (unlimited) ulimit must use the container-side
		// Ulimit= directive (mapping.md:444); systemd LimitXXX= wants
		// "infinity" which cannot express soft:hard pairs here.
		if u.Single < 0 || u.Soft < 0 || u.Hard < 0 {
			soft, hard := u.Soft, u.Hard
			if u.Single != 0 {
				soft, hard = u.Single, u.Single
			}

			val := formatUlimitPair(soft, hard)
			dirs = append(dirs, c2qtypes.Directive{Key: "Ulimit", Values: []string{name + "=" + val}})
			continue
		}
		key := "Limit" + strings.ToUpper(name)
		var val string
		if u.Single > 0 {
			val = strconv.Itoa(u.Single)
		} else {
			val = formatUlimitPair(u.Soft, u.Hard)
		}
		dirs = append(dirs, c2qtypes.Directive{Key: key, Values: []string{val}})
	}
	return dirs
}

// formatUlimitPair renders a soft:hard pair, with -1 rendered as -1
// (podman's unlimited notation).
func formatUlimitPair(soft, hard int) string {
	return strconv.Itoa(soft) + ":" + strconv.Itoa(hard)
}

func slice(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	// MAP-11: cgroup_parent sets the cgroup the container runs in; the
	// systemd-idiomatic equivalent is Slice=.
	if svc.CgroupParent != "" {
		return []c2qtypes.Directive{{Key: "Slice", Values: []string{svc.CgroupParent}}}
	}
	return nil
}
