package mapper

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

// MAP-15/16: one port formatter for services and jobs.
func TestFormatPort(t *testing.T) {
	tests := []struct {
		name string
		port types.ServicePortConfig
		want string
	}{
		{"simple", types.ServicePortConfig{Target: 80, Published: "8080"}, "8080:80"},
		{"udp protocol preserved", types.ServicePortConfig{Target: 53, Published: "53", Protocol: "udp"}, "53:53/udp"},
		{"protocol without published", types.ServicePortConfig{Target: 53, Protocol: "udp"}, "53/udp"},
		{"ipv6 bracketed", types.ServicePortConfig{Target: 81, Published: "8081", HostIP: "::1"}, "[::1]:8081:81"},
		{"host ip no published", types.ServicePortConfig{Target: 90, HostIP: "127.0.0.1"}, "127.0.0.1::90"},
		{"host ip ipv6 no published", types.ServicePortConfig{Target: 90, HostIP: "::1"}, "[::1]::90"},
		{"host ip and port", types.ServicePortConfig{Target: 81, Published: "82", HostIP: "127.0.0.1", Protocol: "tcp"}, "127.0.0.1:82:81"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatPort(tt.port); got != tt.want {
				t.Errorf("formatPort(%v) = %q, want %q", tt.port, got, tt.want)
			}
		})
	}
}

func TestFormatPort_AppProtocolWarns(t *testing.T) {
	cfg := c2qtypes.DefaultConfig()
	before := len(cfg.Warnings)
	FormatPortWithConfig(types.ServicePortConfig{Target: 80, Published: "80", AppProtocol: "http"}, "web", cfg)
	if len(cfg.Warnings) == before {
		t.Error("app_protocol must emit a warning")
	}
	// No warning when unset.
	cfg2 := c2qtypes.DefaultConfig()
	FormatPortWithConfig(types.ServicePortConfig{Target: 80, Published: "80"}, "web", cfg2)
	if len(cfg2.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", cfg2.Warnings)
	}
}

// MAP-17: anonymous volumes, unsupported volume types and bind options.
func TestContainer_AnonymousVolume(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		Volumes: []types.ServiceVolumeConfig{{Type: types.VolumeTypeVolume, Target: "/data"}},
	}}
	dirs := Container(svc, c2qtypes.DefaultConfig())
	assertDirective(t, dirs, "Volume", "/data")
}

func TestContainer_UnsupportedVolumeTypesWarn(t *testing.T) {
	for _, vt := range []string{types.VolumeTypeImage, types.VolumeTypeNamedPipe, types.VolumeTypeCluster} {
		cfg := c2qtypes.DefaultConfig()
		svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
			Volumes: []types.ServiceVolumeConfig{{Type: vt, Source: "x", Target: "/data"}},
		}}
		Container(svc, cfg)
		found := false
		for _, w := range cfg.Warnings {
			if strings.Contains(w.Message, vt) {
				found = true
			}
		}
		if !found {
			t.Errorf("volume type %s must warn", vt)
		}
	}
}

func TestContainer_CreateHostPathFalseWarns(t *testing.T) {
	svc := types.ServiceConfig{Name: "web", ContainerSpec: types.ContainerSpec{
		Volumes: []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: "/tmp/src", Target: "/data", Bind: &types.ServiceVolumeBind{CreateHostPath: false}}},
	}}
	cfg := c2qtypes.DefaultConfig()
	Container(svc, cfg)
	found := false
	for _, w := range cfg.Warnings {
		if strings.Contains(w.Field, "create_host_path") {
			found = true
		}
	}
	if !found {
		t.Error("create_host_path: false must warn")
	}
}
