package mapper

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func TestService_MemoryMax(t *testing.T) {
	cfg := c2qtypes.DefaultConfig()
	cfg.PodmanVersion = c2qtypes.Version{Major: 5, Minor: 4}
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{MemLimit: 1_073_741_824}}
	dirs := Service(svc, cfg)
	assertDirective(t, dirs, "MemoryMax", "1073741824")
}

func TestService_MemoryLow(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{MemReservation: 536_870_912}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "MemoryLow", "536870912")
}

func TestService_MemorySwapMax(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{MemSwapLimit: 2_147_483_648}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "MemorySwapMax", "2147483648")
}

func TestService_CPUQuota(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{CPUS: 2.5}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "CPUQuota", "250%")
}

func TestService_CPUWeight(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{CPUShares: 512}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "CPUWeight", "50")
}

func TestService_CPUQuotaPeriodSec(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{CPUPeriod: 50000}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "CPUQuotaPeriodSec", "50ms")
}

func TestService_CPUSet(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{CPUSet: "0,1"}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "AllowedCPUs", "0,1")
}

func TestService_TasksMax(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{PidsLimit: 500}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "TasksMax", "500")
}

func TestService_OOMKillDisable(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{OomKillDisable: true}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	for _, d := range dirs {
		if d.Key == "ManagedOOMMemoryPressure" || d.Key == "PodmanArgs" {
			t.Fatalf("OOM kill disable should not be mapped in [Service], got %s=%v", d.Key, d.Values)
		}
	}
}

func TestService_OOMScoreAdjust(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{OomScoreAdj: 500}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "OOMScoreAdjust", "500")
}

func TestService_Blkio(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{BlkioConfig: &types.BlkioConfig{Weight: 500}}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "IOWeight", "500")
}

func TestService_BlkioDevices(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{BlkioConfig: &types.BlkioConfig{
		WeightDevice:    []types.WeightDevice{{Path: "/dev/sda", Weight: 100}},
		DeviceReadBps:   []types.ThrottleDevice{{Path: "/dev/sda", Rate: 1048576}},
		DeviceWriteBps:  []types.ThrottleDevice{{Path: "/dev/sdb", Rate: 2097152}},
		DeviceReadIOps:  []types.ThrottleDevice{{Path: "/dev/sdc", Rate: 1000}},
		DeviceWriteIOps: []types.ThrottleDevice{{Path: "/dev/sdd", Rate: 2000}},
	}}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "IODeviceWeight", "/dev/sda 100")
	assertDirective(t, dirs, "IOReadBandwidthMax", "/dev/sda 1048576")
	assertDirective(t, dirs, "IOWriteBandwidthMax", "/dev/sdb 2097152")
	assertDirective(t, dirs, "IOReadIOPSMax", "/dev/sdc 1000")
	assertDirective(t, dirs, "IOWriteIOPSMax", "/dev/sdd 2000")
}

func TestService_Restart_Always(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "always"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "always")
}

func TestService_Restart_OnFailure(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "on-failure"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "on-failure")
}

func TestService_Restart_OnFailureWithCount(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "on-failure:3"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "on-failure")
	// MAP-5: StartLimitBurst belongs in [Unit].
	unitDirs := RestartUnitDirectives(svc, c2qtypes.DefaultConfig())
	assertDirective(t, unitDirs, "StartLimitBurst", "3")
}

func TestService_Restart_UnlessStopped(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "unless-stopped"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "always")
}

func TestService_Restart_No(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "no"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	if len(dirs) > 0 {
		t.Fatal("should not emit restart directives for restart: no")
	}
}

func TestService_DeployRestart(t *testing.T) {
	delay := types.Duration(10_000_000_000)
	maxAttempts := uint64(5)
	window := types.Duration(600_000_000_000)
	svc := types.ServiceConfig{Name: "web", Deploy: &types.DeployConfig{
		RestartPolicy: &types.RestartPolicy{
			Condition:   "on-failure",
			Delay:       &delay,
			MaxAttempts: &maxAttempts,
			Window:      &window,
		},
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "on-failure")
	assertDirective(t, dirs, "RestartSec", "10")
	// MAP-4: window is not mapped to RuntimeMaxSec (it would kill a healthy
	// service periodically).
	if hasDirective(dirs, "RuntimeMaxSec", "600") {
		t.Error("window must not produce RuntimeMaxSec")
	}
	// MAP-5: rate limiting belongs in [Unit].
	unitDirs := RestartUnitDirectives(svc, c2qtypes.DefaultConfig())
	assertDirective(t, unitDirs, "StartLimitBurst", "5")
	assertDirective(t, unitDirs, "StartLimitIntervalSec", "600")
}

func TestService_DeployResources(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Deploy: &types.DeployConfig{
		Resources: types.Resources{
			Limits:       &types.Resource{NanoCPUs: 2e9, MemoryBytes: 1_073_741_824, Pids: 100},
			Reservations: &types.Resource{NanoCPUs: 5e8, MemoryBytes: 536_870_912},
		},
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "CPUQuota", "200%")
	assertDirective(t, dirs, "MemoryMax", "1073741824")
	assertDirective(t, dirs, "TasksMax", "100")
	assertDirective(t, dirs, "CPUWeight", "50")
	assertDirective(t, dirs, "MemoryLow", "536870912")
}

func TestService_Ulimits_P2(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{Ulimits: map[string]*types.UlimitsConfig{
		"nofile": {Soft: 1024, Hard: 2048},
		"nproc":  {Single: 65535},
	}}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "LimitNOFILE", "1024:2048")
	assertDirective(t, dirs, "LimitNPROC", "65535")
}

func TestService_Slice(t *testing.T) {
	// MAP-11: cgroup_parent maps to Slice=.
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{CgroupParent: "/system.slice/myapp.slice"}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Slice", "/system.slice/myapp.slice")
}

func TestService_Slice_NoSliceForCgroup(t *testing.T) {
	// compose cgroup host|private is a namespace mode, not a slice.
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{Cgroup: "host"}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	if hasDirective(dirs, "Slice", "") {
		t.Fatal("should not emit Slice for cgroup: host")
	}
}

func TestService_Slice_SkipHost(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{Cgroup: "host"}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	if hasDirective(dirs, "Slice", "") {
		t.Fatal("should not emit Slice for cgroup: host")
	}
}

func TestService_Noop(t *testing.T) {
	svc := types.ServiceConfig{Name: "web"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	if len(dirs) > 0 {
		t.Fatalf("expected no directives for empty service, got %v", dirs)
	}
}

// MAP-6: restart_policy without condition defaults to "any", and the
// top-level restart: value is honoured when the policy has no condition.
func TestService_DeployRestart_NoCondition(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Deploy: &types.DeployConfig{
		RestartPolicy: &types.RestartPolicy{},
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "always")
}

func TestService_DeployRestart_NoConditionHonoursTopLevelRestart(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "on-failure", Deploy: &types.DeployConfig{
		RestartPolicy: &types.RestartPolicy{},
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "on-failure")
}

// MAP-5: restart: on-failure:N emits StartLimitBurst in [Unit].
func TestService_RestartOnFailureN(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", Restart: "on-failure:3"}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Restart", "on-failure")
	if hasDirective(dirs, "StartLimitBurst", "3") {
		t.Error("StartLimitBurst must not be in [Service]")
	}
	unitDirs := RestartUnitDirectives(svc, c2qtypes.DefaultConfig())
	assertDirective(t, unitDirs, "StartLimitBurst", "3")
}

// MAP-20: cpu_quota/period → percentage using the actual period.
func TestService_CPUQuotaWithPeriod(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		CPUQuota:  25000,
		CPUPeriod: 50000,
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "CPUQuota", "50%")
}

// MAP-20: small quota values never produce 0%.
func TestService_CPUQuotaNeverZero(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{CPUQuota: 500}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "CPUQuota", "1%")
}

// MAP-20: memswap_limit is memory+swap in compose; MemorySwapMax is swap only.
func TestService_MemSwapLimit(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		MemLimit:     536870912,
		MemSwapLimit: 1073741824,
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "MemorySwapMax", "536870912")
}

func TestService_MemSwapLimit_Unlimited(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		MemSwapLimit: -1,
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "MemorySwapMax", "infinity")
}

// MAP-20: mem_limit and deploy limits conflict → deploy wins with a
// warning, no duplicate MemoryMax.
func TestService_MemLimitConflict(t *testing.T) {
	svc := types.ServiceConfig{Name: "web",
		ContainerSpec: types.ContainerSpec{MemLimit: 536870912},
		Deploy: &types.DeployConfig{Resources: types.Resources{
			Limits: &types.Resource{MemoryBytes: 1073741824},
		}},
	}
	cfg := c2qtypes.DefaultConfig()
	dirs := Service(svc, cfg)
	count := 0
	for _, d := range dirs {
		if d.Key == "MemoryMax" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected exactly 1 MemoryMax, got %d", count)
	}
	assertDirective(t, dirs, "MemoryMax", "1073741824")
	found := false
	for _, w := range cfg.Warnings {
		if strings.Contains(w.Message, "conflicts") {
			found = true
		}
	}
	if !found {
		t.Error("expected a conflict warning")
	}
}

// MAP-20: -1 ulimits use the container-side Ulimit= directive; unknown
// names warn.
func TestService_Ulimits_Negative(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		Ulimits: map[string]*types.UlimitsConfig{"nofile": {Single: -1}},
	}}
	dirs := Service(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Ulimit", "nofile=-1:-1")
	if hasDirective(dirs, "LimitNOFILE", "-1:-1") {
		t.Error("systemd LimitNOFILE should not receive -1:-1")
	}
}

func TestService_Ulimits_UnknownNameWarns(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		Ulimits: map[string]*types.UlimitsConfig{"bogus": {Single: 100}},
	}}
	cfg := c2qtypes.DefaultConfig()
	Service(svc, cfg)
	found := false
	for _, w := range cfg.Warnings {
		if strings.Contains(w.Message, "unknown ulimit") {
			found = true
		}
	}
	if !found {
		t.Error("unknown ulimit name must warn")
	}
}
