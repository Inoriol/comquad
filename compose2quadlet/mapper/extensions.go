package mapper

import (
	"fmt"
	"strconv"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func ExtractContainerExtensions(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return extractExtensions(svc.Extensions, "x-container", c2qtypes.SectionContainer, svc.Name, cfg)
}

func ExtractImageExtensions(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return extractExtensions(svc.Extensions, "x-image", c2qtypes.SectionImage, svc.Name, cfg)
}

func ExtractBuildExtensions(svc types.ServiceConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return extractExtensions(svc.Extensions, "x-build", c2qtypes.SectionBuild, svc.Name, cfg)
}

func ExtractSystemdExtensions(svc types.ServiceConfig, cfg *c2qtypes.Config) (service []c2qtypes.Directive, unit []c2qtypes.Directive) {
	ext, ok := svc.Extensions["x-systemd"]
	if !ok {
		return nil, nil
	}

	extMap, ok := ext.(map[string]interface{})
	if !ok {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: svc.Name,
			Field:   "x-systemd",
			Message: "must be a map with Service and/or Unit keys",
		})
		return nil, nil
	}

	if svcSection, ok := extMap["Service"]; ok {
		service = extractDirectivesFromMap(svcSection, c2qtypes.SectionService, svc.Name, cfg)
	}

	if unitSection, ok := extMap["Unit"]; ok {
		unit = extractDirectivesFromMap(unitSection, c2qtypes.SectionUnit, svc.Name, cfg)
	}

	return service, unit
}

func ExtractNetworkExtensions(name string, nc types.NetworkConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return extractExtensions(nc.Extensions, "x-network", c2qtypes.SectionNetwork, name, cfg)
}

func ExtractVolumeExtensions(name string, vc types.VolumeConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	return extractExtensions(vc.Extensions, "x-volume", c2qtypes.SectionVolume, name, cfg)
}

func extractExtensions(extensions types.Extensions, key, section, serviceName string, cfg *c2qtypes.Config) []c2qtypes.Directive {
	ext, ok := extensions[key]
	if !ok {
		return nil
	}

	return extractDirectivesFromMap(ext, section, serviceName, cfg)
}

func extractDirectivesFromMap(ext interface{}, section, serviceName string, cfg *c2qtypes.Config) []c2qtypes.Directive {
	extMap, ok := ext.(map[string]interface{})
	if !ok {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   section,
			Message: fmt.Sprintf("x-extension must be a map for section [%s]", section),
		})
		return nil
	}

	var dirs []c2qtypes.Directive
	for _, key := range sortedKeys(extMap) {
		value := extMap[key]
		directiveKey := strings.TrimSuffix(key, "=")

		if !isValidDirective(section, directiveKey+"=") {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: serviceName,
				Field:   directiveKey,
				Message: fmt.Sprintf("unknown directive for [%s], may require newer podman", section),
			})
		}

		values, ok := formatExtensionValue(value)
		if !ok {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: serviceName,
				Field:   directiveKey,
				Message: fmt.Sprintf("x-extension value for %s= cannot be represented as a directive value (nil, nested map, or unsupported type)", directiveKey),
			})
			continue
		}
		dirs = append(dirs, c2qtypes.Directive{
			Key:    directiveKey,
			Values: values,
		})
	}

	return dirs
}

// formatExtensionValue converts an x-extension YAML value into directive
// values with an explicit type switch (MAP-29). nil and nested maps cannot
// be represented; newlines are rejected (D12). The ok return is false when
// the value must be dropped with a warning.
func formatExtensionValue(value interface{}) ([]string, bool) {
	switch v := value.(type) {
	case nil:
		return nil, false
	case string:
		if strings.ContainsAny(v, "\n\r") {
			return nil, false
		}
		return []string{v}, true
	case bool:
		if v {
			return []string{"true"}, true
		}
		return []string{"false"}, true
	case int:
		return []string{strconv.Itoa(v)}, true
	case int32:
		return []string{strconv.FormatInt(int64(v), 10)}, true
	case int64:
		return []string{strconv.FormatInt(v, 10)}, true
	case uint:
		return []string{strconv.FormatUint(uint64(v), 10)}, true
	case uint32:
		return []string{strconv.FormatUint(uint64(v), 10)}, true
	case uint64:
		return []string{strconv.FormatUint(v, 10)}, true
	case float32:
		return []string{strconv.FormatFloat(float64(v), 'g', -1, 32)}, true
	case float64:
		return []string{strconv.FormatFloat(v, 'g', -1, 64)}, true
	case []interface{}:
		var result []string
		for _, item := range v {
			switch it := item.(type) {
			case string:
				if strings.ContainsAny(it, "\n\r") {
					return nil, false
				}
				result = append(result, it)
			case bool:
				if it {
					result = append(result, "true")
				} else {
					result = append(result, "false")
				}
			case int:
				result = append(result, strconv.Itoa(it))
			case float64:
				result = append(result, strconv.FormatFloat(it, 'g', -1, 64))
			default:
				return nil, false
			}
		}
		return result, true
	default:
		// Nested maps and unknown types cannot be represented as directive
		// values.
		return nil, false
	}
}

// MergeDirectives merges x-extension overrides into the compose-generated
// directives (MAP-1). For each key present in override, ALL base directives
// with that key are replaced by the override ones (documented replace
// semantics; multi-value keys like Environment= are replaced wholesale, not
// appended). Keys only in base stay as-is, in base order; override-only keys
// are appended in override order.
func MergeDirectives(base, override []c2qtypes.Directive) []c2qtypes.Directive {
	if len(override) == 0 {
		return base
	}
	if len(base) == 0 {
		return override
	}

	overrideByKey := make(map[string][]c2qtypes.Directive)
	var overrideKeys []string
	for _, d := range override {
		if _, ok := overrideByKey[d.Key]; !ok {
			overrideKeys = append(overrideKeys, d.Key)
		}
		overrideByKey[d.Key] = append(overrideByKey[d.Key], d)
	}

	var result []c2qtypes.Directive
	emitted := make(map[string]bool)
	for _, d := range base {
		if repl, ok := overrideByKey[d.Key]; ok {
			if !emitted[d.Key] {
				result = append(result, repl...)
				emitted[d.Key] = true
			}
			continue
		}
		result = append(result, d)
	}
	for _, k := range overrideKeys {
		if !emitted[k] {
			result = append(result, overrideByKey[k]...)
		}
	}
	return result
}
