package mapper

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func TestUnit_DependsOn(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{"db": {Condition: "service_started", Required: true}, "redis": {Condition: "service_started", Required: false}}}}
	cfg := c2qtypes.DefaultConfig()
	dirs := Unit(svc, cfg)

	assertDirective(t, dirs, "Requires", "db.container")
	assertDirective(t, dirs, "Wants", "redis.container")
	assertDirective(t, dirs, "After", "db.container")
	assertDirective(t, dirs, "After", "redis.container")
}

func TestUnit_DependsOnSortedOrder(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{
		"zdb": {Condition: "service_started", Required: true},
		"adb": {Condition: "service_started", Required: true},
		"mdb": {Condition: "service_started", Required: false},
	}}}
	cfg := c2qtypes.DefaultConfig()
	dirs := Unit(svc, cfg)

	var after []string
	for _, d := range dirs {
		if d.Key == "After" {
			after = append(after, d.Values...)
		}
	}
	want := []string{"adb.container", "mdb.container", "zdb.container"}
	if len(after) != len(want) {
		t.Fatalf("expected %d After values, got %v", len(want), after)
	}
	for i := range want {
		if after[i] != want[i] {
			t.Fatalf("expected sorted After %v, got %v", want, after)
		}
	}
}

func TestUnit_DependsOn_Restart(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{"db": {Condition: "service_started", Required: true, Restart: true}}}}
	cfg := c2qtypes.DefaultConfig()
	dirs := Unit(svc, cfg)

	assertDirective(t, dirs, "Requires", "db.container")
	assertDirective(t, dirs, "BindsTo", "db.container")
	assertDirective(t, dirs, "After", "db.container")
}

func TestUnit_DependsOn_Empty(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{}}}
	cfg := c2qtypes.DefaultConfig()
	dirs := Unit(svc, cfg)
	if len(dirs) != 0 {
		t.Fatalf("expected no directives, got %v", dirs)
	}
}

func TestUnit_DependsOn_ServiceHealthy(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{"db": {Condition: "service_healthy", Required: true}}}}
	cfg := c2qtypes.DefaultConfig()
	serviceDirs := UnitService(svc, cfg)
	if len(serviceDirs) == 0 {
		t.Fatal("expected ExecStartPre for service_healthy dependency")
	}
	// MAP-27: the poll has a 120s cap instead of blocking forever.
	found := false
	for _, d := range serviceDirs {
		if d.Key == "ExecStartPre" && strings.Contains(d.Values[0], "podman healthcheck run db") &&
			strings.Contains(d.Values[0], "seq 1 120") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a bounded health poll ExecStartPre, got %v", serviceDirs)
	}
}

func TestUnit_DependsOn_ServiceCompletedSuccessfully(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{"init": {Condition: "service_completed_successfully", Required: true}}}}
	cfg := c2qtypes.DefaultConfig()
	unitDirs := Unit(svc, cfg)

	assertDirective(t, unitDirs, "Requires", "init.container")
	assertDirective(t, unitDirs, "After", "init.container")

	serviceDirs := UnitService(svc, cfg)
	if len(serviceDirs) != 0 {
		t.Fatal("expected no health polling for service_completed_successfully")
	}
}

func TestUnit_DependsOn_MixedConditions(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{
		"db":    {Condition: "service_healthy", Required: true},
		"cache": {Condition: "service_started", Required: false},
	}}}
	cfg := c2qtypes.DefaultConfig()
	unitDirs := Unit(svc, cfg)
	assertDirective(t, unitDirs, "Requires", "db.container")
	assertDirective(t, unitDirs, "Wants", "cache.container")
	assertDirective(t, unitDirs, "After", "db.container")
	assertDirective(t, unitDirs, "After", "cache.container")

	serviceDirs := UnitService(svc, cfg)
	if len(serviceDirs) != 1 {
		t.Fatalf("expected 1 ExecStartPre, got %d", len(serviceDirs))
	}
	// MAP-27: the poll has a 120s cap instead of blocking forever.
	found := false
	for _, d := range serviceDirs {
		if d.Key == "ExecStartPre" && strings.Contains(d.Values[0], "podman healthcheck run db") &&
			strings.Contains(d.Values[0], "seq 1 120") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a bounded health poll ExecStartPre, got %v", serviceDirs)
	}
}

func TestUnit_PseudoImage_Deps(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{Image: "nginx:latest"}}
	cfg := c2qtypes.DefaultConfig()
	cfg.PodmanVersion = c2qtypes.Version{Major: 4, Minor: 6}
	cfg.PseudoQuadlet = true
	dirs := Unit(svc, cfg)
	assertDirective(t, dirs, "After", "web.cq-image")
	assertDirective(t, dirs, "Requires", "web.cq-image")
}

func TestUnit_PseudoBuild_Deps(t *testing.T) {
	svc := types.ServiceConfig{
		Name:         "app",
		WorkloadSpec: types.WorkloadSpec{Build: &types.BuildConfig{}},
	}
	cfg := c2qtypes.DefaultConfig()
	cfg.PodmanVersion = c2qtypes.Version{Major: 4, Minor: 8}
	cfg.PseudoQuadlet = true
	dirs := Unit(svc, cfg)
	assertDirective(t, dirs, "After", "app.cq-build")
	assertDirective(t, dirs, "Requires", "app.cq-build")
}

func TestUnit_NativeImage_NoPseudoDeps(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{Image: "nginx:latest"}}
	cfg := c2qtypes.DefaultConfig()
	cfg.PodmanVersion = c2qtypes.Version{Major: 4, Minor: 8}
	cfg.PseudoQuadlet = false
	dirs := Unit(svc, cfg)
	if hasDirective(dirs, "After", "web.cq-image") {
		t.Fatal("should not emit pseudo-quadlet deps for native image")
	}
}

func TestUnit_PseudoQuadletDisabled_NoDeps(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{Image: "nginx:latest"}}
	cfg := c2qtypes.DefaultConfig()
	cfg.PodmanVersion = c2qtypes.Version{Major: 4, Minor: 6}
	cfg.PseudoQuadlet = false
	dirs := Unit(svc, cfg)
	if len(dirs) != 0 {
		t.Fatalf("expected no directives when pseudo-quadlet disabled, got %v", dirs)
	}
}
