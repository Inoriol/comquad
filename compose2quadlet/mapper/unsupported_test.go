package mapper

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

// MAP-26: unsupported compose keys emit warnings, never silent drops.
func TestWarnUnsupportedFields(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		ContainerSpec: types.ContainerSpec{
			Ipc:      "container:other",
			Pid:      "bogus-mode",
			Networks: map[string]*types.ServiceNetworkConfig{"net": {GatewayPriority: 5}},
			//nolint:staticcheck // promoted fields need go1.27
			UseAPISocket: true,
			EnvFiles:     []types.EnvFile{{Path: ".env", Format: "raw"}},
		},
		WorkloadSpec: types.WorkloadSpec{
			Build: &types.BuildConfig{CacheFrom: []string{"registry/x"}},
		},
	}
	cfg := c2qtypes.DefaultConfig()
	Container(svc, cfg)

	found := map[string]bool{}
	for _, w := range cfg.Warnings {
		found[w.Field] = true
	}
	for _, field := range []string{"ipc", "pid", "use_api_socket", "env_file.format", "build.cache_from"} {
		if !found[field] {
			t.Errorf("expected a warning for %s, got %v", field, cfg.Warnings)
		}
	}
}

// Common ipc/pid values must not warn.
func TestWarnUnsupportedFields_CommonValuesSilent(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		Ipc: "shareable",
		Pid: "host",
	}}
	cfg := c2qtypes.DefaultConfig()
	Container(svc, cfg)
	if len(cfg.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", cfg.Warnings)
	}
}
