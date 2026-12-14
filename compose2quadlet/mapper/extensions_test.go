package mapper

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func TestExtractContainerExtensions(t *testing.T) {
	tests := []struct {
		name     string
		svc      types.ServiceConfig
		wantKey  string
		wantVal  string
		wantNone bool
	}{
		{
			name: "timezone extension",
			svc: types.ServiceConfig{
				Name: "web",
				Extensions: types.Extensions{
					"x-container": map[string]interface{}{
						"Timezone": "Europe/Berlin",
					},
				},
			},
			wantKey: "Timezone",
			wantVal: "Europe/Berlin",
		},
		{
			name: "notify extension",
			svc: types.ServiceConfig{
				Name: "web",
				Extensions: types.Extensions{
					"x-container": map[string]interface{}{
						"Notify": "healthy",
					},
				},
			},
			wantKey: "Notify",
			wantVal: "healthy",
		},
		{
			name: "boolean extension",
			svc: types.ServiceConfig{
				Name: "web",
				Extensions: types.Extensions{
					"x-container": map[string]interface{}{
						"EnvironmentHost": true,
					},
				},
			},
			wantKey: "EnvironmentHost",
			wantVal: "true",
		},
		{
			name: "no extension",
			svc: types.ServiceConfig{
				Name: "web",
			},
			wantNone: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := c2qtypes.DefaultConfig()
			dirs := ExtractContainerExtensions(tt.svc, cfg)

			if tt.wantNone {
				if len(dirs) != 0 {
					t.Fatalf("expected no directives, got %v", dirs)
				}
				return
			}

			found := false
			for _, d := range dirs {
				if d.Key == tt.wantKey {
					if len(d.Values) > 0 && d.Values[0] == tt.wantVal {
						found = true
						break
					}
				}
			}
			if !found {
				t.Fatalf("expected directive %s=%s, got %v", tt.wantKey, tt.wantVal, dirs)
			}
		})
	}
}

func TestExtractImageExtensions(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-image": map[string]interface{}{
				"AllTags":  true,
				"AuthFile": "/path/to/auth.json",
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractImageExtensions(svc, cfg)

	if len(dirs) != 2 {
		t.Fatalf("expected 2 directives, got %d", len(dirs))
	}

	assertDirective(t, dirs, "AllTags", "true")
	assertDirective(t, dirs, "AuthFile", "/path/to/auth.json")
}

func TestExtractBuildExtensions(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-build": map[string]interface{}{
				"DNS":         "8.8.8.8",
				"Environment": []interface{}{"BUILD_ENV=production"},
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractBuildExtensions(svc, cfg)

	if len(dirs) != 2 {
		t.Fatalf("expected 2 directives, got %d", len(dirs))
	}

	assertDirective(t, dirs, "DNS", "8.8.8.8")
	assertDirective(t, dirs, "Environment", "BUILD_ENV=production")
}

func TestExtractSystemdExtensions(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-systemd": map[string]interface{}{
				"Service": map[string]interface{}{
					"MemoryMax": "512M",
					"Restart":   "on-failure",
				},
				"Unit": map[string]interface{}{
					"After":         "network-online.target",
					"Documentation": "https://example.com",
				},
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	svcDirs, unitDirs := ExtractSystemdExtensions(svc, cfg)

	if len(svcDirs) != 2 {
		t.Fatalf("expected 2 service directives, got %d", len(svcDirs))
	}
	if len(unitDirs) != 2 {
		t.Fatalf("expected 2 unit directives, got %d", len(unitDirs))
	}

	assertDirective(t, svcDirs, "MemoryMax", "512M")
	assertDirective(t, svcDirs, "Restart", "on-failure")
	assertDirective(t, unitDirs, "After", "network-online.target")
	assertDirective(t, unitDirs, "Documentation", "https://example.com")
}

func TestExtractNetworkExtensions(t *testing.T) {
	nc := types.NetworkConfig{
		Extensions: types.Extensions{
			"x-network": map[string]interface{}{
				"ContainersConfModule": "/etc/containers/my.conf",
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractNetworkExtensions("frontend", nc, cfg)

	if len(dirs) != 1 {
		t.Fatalf("expected 1 directive, got %d", len(dirs))
	}

	assertDirective(t, dirs, "ContainersConfModule", "/etc/containers/my.conf")
}

func TestExtractVolumeExtensions(t *testing.T) {
	vc := types.VolumeConfig{
		Extensions: types.Extensions{
			"x-volume": map[string]interface{}{
				"User":  "1000",
				"Group": "1000",
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractVolumeExtensions("data", vc, cfg)

	if len(dirs) != 2 {
		t.Fatalf("expected 2 directives, got %d", len(dirs))
	}

	assertDirective(t, dirs, "User", "1000")
	assertDirective(t, dirs, "Group", "1000")
}

func TestMergeDirectives(t *testing.T) {
	base := []c2qtypes.Directive{
		{Key: "Image", Values: []string{"nginx"}},
		{Key: "Environment", Values: []string{"FOO=bar"}},
	}

	override := []c2qtypes.Directive{
		{Key: "Image", Values: []string{"redis"}},
		{Key: "Timezone", Values: []string{"UTC"}},
	}

	result := MergeDirectives(base, override)

	if len(result) != 3 {
		t.Fatalf("expected 3 directives, got %d", len(result))
	}

	assertDirective(t, result, "Image", "redis")
	assertDirective(t, result, "Environment", "FOO=bar")
	assertDirective(t, result, "Timezone", "UTC")
}

func TestMergeDirectives_EmptyBase(t *testing.T) {
	override := []c2qtypes.Directive{
		{Key: "Image", Values: []string{"nginx"}},
	}

	result := MergeDirectives(nil, override)

	if len(result) != 1 {
		t.Fatalf("expected 1 directive, got %d", len(result))
	}

	assertDirective(t, result, "Image", "nginx")
}

func TestMergeDirectives_EmptyOverride(t *testing.T) {
	base := []c2qtypes.Directive{
		{Key: "Image", Values: []string{"nginx"}},
	}

	result := MergeDirectives(base, nil)

	if len(result) != 1 {
		t.Fatalf("expected 1 directive, got %d", len(result))
	}

	assertDirective(t, result, "Image", "nginx")
}

func TestUnknownDirectiveWarning(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-container": map[string]interface{}{
				"UnknownDirective": "value",
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractContainerExtensions(svc, cfg)

	if len(dirs) != 1 {
		t.Fatalf("expected 1 directive, got %d", len(dirs))
	}

	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(cfg.Warnings))
	}

	if cfg.Warnings[0].Level != c2qtypes.WarningSkipped {
		t.Fatalf("expected WarningSkipped, got %d", cfg.Warnings[0].Level)
	}
}

func TestInvalidExtensionFormat(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-container": "not a map",
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractContainerExtensions(svc, cfg)

	if len(dirs) != 0 {
		t.Fatalf("expected 0 directives, got %d", len(dirs))
	}

	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(cfg.Warnings))
	}
}

func TestExtractExtensions_NumericValues(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-container": map[string]interface{}{
				"PidsLimit":  100,
				"ShmSize":    67108864,
				"FloatValue": 3.14,
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := ExtractContainerExtensions(svc, cfg)

	if len(dirs) != 3 {
		t.Fatalf("expected 3 directives, got %d", len(dirs))
	}

	assertDirective(t, dirs, "PidsLimit", "100")
	assertDirective(t, dirs, "ShmSize", "67108864")
	assertDirective(t, dirs, "FloatValue", "3.14")
}

func TestExtractSystemdExtensions_PartialService(t *testing.T) {
	tests := []struct {
		name          string
		extensions    types.Extensions
		wantSvcCount  int
		wantUnitCount int
	}{
		{
			name: "only service",
			extensions: types.Extensions{
				"x-systemd": map[string]interface{}{
					"Service": map[string]interface{}{
						"MemoryMax": "512M",
					},
				},
			},
			wantSvcCount:  1,
			wantUnitCount: 0,
		},
		{
			name: "only unit",
			extensions: types.Extensions{
				"x-systemd": map[string]interface{}{
					"Unit": map[string]interface{}{
						"After": "network.target",
					},
				},
			},
			wantSvcCount:  0,
			wantUnitCount: 1,
		},
		{
			name: "both service and unit",
			extensions: types.Extensions{
				"x-systemd": map[string]interface{}{
					"Service": map[string]interface{}{
						"MemoryMax": "512M",
					},
					"Unit": map[string]interface{}{
						"After": "network.target",
					},
				},
			},
			wantSvcCount:  1,
			wantUnitCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := types.ServiceConfig{
				Name:       "web",
				Extensions: tt.extensions,
			}
			cfg := c2qtypes.DefaultConfig()
			svcDirs, unitDirs := ExtractSystemdExtensions(svc, cfg)

			if len(svcDirs) != tt.wantSvcCount {
				t.Fatalf("expected %d service directives, got %d", tt.wantSvcCount, len(svcDirs))
			}
			if len(unitDirs) != tt.wantUnitCount {
				t.Fatalf("expected %d unit directives, got %d", tt.wantUnitCount, len(unitDirs))
			}
		})
	}
}

func TestExtractExtensions_InvalidSystemdFormat(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-systemd": "not a map",
		},
	}

	cfg := c2qtypes.DefaultConfig()
	svcDirs, unitDirs := ExtractSystemdExtensions(svc, cfg)

	if len(svcDirs) != 0 {
		t.Fatalf("expected 0 service directives, got %d", len(svcDirs))
	}
	if len(unitDirs) != 0 {
		t.Fatalf("expected 0 unit directives, got %d", len(unitDirs))
	}
	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(cfg.Warnings))
	}
}

func TestExtractExtensions_InvalidSectionFormat(t *testing.T) {
	svc := types.ServiceConfig{
		Name: "web",
		Extensions: types.Extensions{
			"x-systemd": map[string]interface{}{
				"Service": "not a map",
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	svcDirs, unitDirs := ExtractSystemdExtensions(svc, cfg)

	if len(svcDirs) != 0 {
		t.Fatalf("expected 0 service directives, got %d", len(svcDirs))
	}
	if len(unitDirs) != 0 {
		t.Fatalf("expected 0 unit directives, got %d", len(unitDirs))
	}
	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(cfg.Warnings))
	}
}

func TestContainerExtensions_OverrideBehavior(t *testing.T) {
	svc := types.ServiceConfig{
		Name:          "web",
		ContainerSpec: types.ContainerSpec{PidsLimit: 100},
		Extensions: types.Extensions{
			"x-container": map[string]interface{}{
				"PidsLimit": 200,
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := Container(svc, cfg)

	var pidsLimitValues []string
	for _, d := range dirs {
		if d.Key == "PidsLimit" {
			pidsLimitValues = append(pidsLimitValues, d.Values...)
		}
	}

	if len(pidsLimitValues) != 1 {
		t.Fatalf("expected exactly 1 PidsLimit directive, got %d: %v", len(pidsLimitValues), pidsLimitValues)
	}
	if pidsLimitValues[0] != "200" {
		t.Fatalf("expected PidsLimit=200 (from x-extension), got %s", pidsLimitValues[0])
	}
}

func TestServiceExtensions_OverrideBehavior(t *testing.T) {
	svc := types.ServiceConfig{
		Name:          "web",
		ContainerSpec: types.ContainerSpec{MemLimit: 536870912},
		Extensions: types.Extensions{
			"x-systemd": map[string]interface{}{
				"Service": map[string]interface{}{
					"MemoryMax": "1G",
				},
			},
		},
	}

	cfg := c2qtypes.DefaultConfig()
	dirs := Service(svc, cfg)

	var memoryMaxValues []string
	for _, d := range dirs {
		if d.Key == "MemoryMax" {
			memoryMaxValues = append(memoryMaxValues, d.Values...)
		}
	}

	if len(memoryMaxValues) != 1 {
		t.Fatalf("expected exactly 1 MemoryMax directive, got %d: %v", len(memoryMaxValues), memoryMaxValues)
	}
	if memoryMaxValues[0] != "1G" {
		t.Fatalf("expected MemoryMax=1G (from x-extension), got %s", memoryMaxValues[0])
	}
}

// MAP-29: extension values convert with an explicit type switch; nil,
// nested maps and newline values are rejected with a warning, never
// rendered as "<nil>" or "%v".
func TestFormatExtensionValue(t *testing.T) {
	if got, ok := formatExtensionValue(nil); ok {
		t.Errorf("nil should be rejected, got %v", got)
	}
	if got, ok := formatExtensionValue(map[string]interface{}{"a": "b"}); ok {
		t.Errorf("nested map should be rejected, got %v", got)
	}
	if got, ok := formatExtensionValue("multi\nline"); ok {
		t.Errorf("newline value should be rejected, got %v", got)
	}
	if got, ok := formatExtensionValue(uint(42)); !ok || got[0] != "42" {
		t.Errorf("uint = %v (ok=%v), want 42", got, ok)
	}
	if got, ok := formatExtensionValue(3.5); !ok || got[0] != "3.5" {
		t.Errorf("float = %v (ok=%v), want 3.5", got, ok)
	}
	if got, ok := formatExtensionValue(true); !ok || got[0] != "true" {
		t.Errorf("bool = %v (ok=%v), want true", got, ok)
	}
	if got, ok := formatExtensionValue([]interface{}{"a", "b"}); !ok || len(got) != 2 {
		t.Errorf("list = %v (ok=%v), want 2 items", got, ok)
	}
}

// MAP-1: repeated base keys must survive an x-extension override; only the
// overridden key is replaced.
func TestMergeDirectives_PreservesRepeatedKeys(t *testing.T) {
	base := []c2qtypes.Directive{
		{Key: "Label", Values: []string{"a=1"}},
		{Key: "Label", Values: []string{"b=2"}},
		{Key: "Label", Values: []string{"c=3"}},
		{Key: "Environment", Values: []string{"A=1"}},
		{Key: "Environment", Values: []string{"B=2"}},
		{Key: "PublishPort", Values: []string{"8080:80"}},
		{Key: "PublishPort", Values: []string{"8443:443"}},
		{Key: "PublishPort", Values: []string{"9090:90"}},
		{Key: "PublishPort", Values: []string{"9091:91"}},
		{Key: "Timezone", Values: []string{"UTC"}},
	}
	override := []c2qtypes.Directive{
		{Key: "Timezone", Values: []string{"Europe/Berlin"}},
		{Key: "Notify", Values: []string{"healthy"}},
	}

	out := MergeDirectives(base, override)

	count := func(key string) int {
		n := 0
		for _, d := range out {
			if d.Key == key {
				n++
			}
		}
		return n
	}
	if got := count("Label"); got != 3 {
		t.Errorf("Label count = %d, want 3", got)
	}
	if got := count("Environment"); got != 2 {
		t.Errorf("Environment count = %d, want 2", got)
	}
	if got := count("PublishPort"); got != 4 {
		t.Errorf("PublishPort count = %d, want 4", got)
	}
	// Overridden key replaced once with the override value.
	found := false
	for _, d := range out {
		if d.Key == "Timezone" {
			if d.Values[0] != "Europe/Berlin" {
				t.Errorf("Timezone not replaced: %v", d.Values)
			}
			found = true
		}
	}
	if !found {
		t.Error("Timezone directive missing")
	}
	if got := count("Notify"); got != 1 {
		t.Errorf("override-only key missing: Notify count = %d", got)
	}
}
