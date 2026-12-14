package mapper

import (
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
