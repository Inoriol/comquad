package mapper

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func PremapSecrets(svc *types.ServiceConfig, secrets types.Secrets, configs types.Configs, cfg *c2qtypes.Config) ([]c2qtypes.Directive, []c2qtypes.QuadletUnit) {
	var containerDirs []c2qtypes.Directive
	var secretUnits []c2qtypes.QuadletUnit

	for _, ref := range svc.Secrets {
		def, ok := secrets[ref.Source]
		if !ok {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: svc.Name,
				Field:   "secrets." + ref.Source,
				Message: fmt.Sprintf("secret %s not defined in top-level secrets", ref.Source),
			})
			continue
		}
		dirs, units := processSecret(svc.Name, ref, def, cfg)
		containerDirs = append(containerDirs, dirs...)
		secretUnits = append(secretUnits, units...)
	}

	for _, ref := range svc.Configs {
		def, ok := configs[ref.Source]
		if !ok {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: svc.Name,
				Field:   "configs." + ref.Source,
				Message: fmt.Sprintf("config %s not defined in top-level configs", ref.Source),
			})
			continue
		}
		d := processConfig(svc.Name, ref, def, cfg)
		containerDirs = append(containerDirs, d...)
	}

	svc.Secrets = nil
	svc.Configs = nil

	return containerDirs, secretUnits
}

func processSecret(serviceName string, ref types.ServiceSecretConfig, def types.SecretConfig, cfg *c2qtypes.Config) ([]c2qtypes.Directive, []c2qtypes.QuadletUnit) {
	hasCustomPerms := ref.UID != "" || ref.GID != "" || ref.Mode != nil

	// compose-go resolves `secrets.<name>.environment: VAR` at load time by
	// keeping both the variable name and the resolved value in Content.
	// Such secrets go through the environment-variable protocol below; only
	// literal inline `content:` without an environment variable is
	// unsupported (never embed the plaintext in a unit file).
	if def.Content != "" && def.Environment == "" {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "secrets." + ref.Source,
			Message: "secrets with inline content are not supported; use a file or environment secret",
		})
		return nil, nil
	}

	xType, xTarget := extractSecretExtensions(ref, serviceName, cfg)

	if hasCustomPerms && xType == "env" {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "secrets." + ref.Source,
			Message: "x-type: env is incompatible with uid/gid/mode options",
		})
		xType = ""
		xTarget = ""
		ref.UID = ""
		ref.GID = ""
		ref.Mode = nil
	}

	if bool(def.External) {
		if !cfg.PodmanVersion.AtLeast(4, 5) {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningSkipped,
				Service: serviceName,
				Field:   "secrets." + ref.Source,
				Message: "external secrets require podman >= 4.5.0",
				Since:   "4.5.0",
			})
			return nil, nil
		}
		name := def.Name
		if name == "" {
			name = ref.Source
		}
		return []c2qtypes.Directive{{Key: "Secret", Values: []string{buildSecretValue(name, ref, xType, xTarget)}}}, nil
	}

	if !cfg.PodmanVersion.AtLeast(4, 5) {
		return processSecretVolumeFallback(serviceName, ref, def, cfg)
	}

	return processSecretPodman(serviceName, ref, def, cfg, xType, xTarget)
}

func extractSecretExtensions(ref types.ServiceSecretConfig, serviceName string, cfg *c2qtypes.Config) (xType, xTarget string) {
	if ref.Extensions == nil {
		return "", ""
	}

	if t, ok := ref.Extensions["x-type"]; ok {
		if ts, ok := t.(string); ok {
			if ts != "env" && ts != "mount" {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: serviceName,
					Field:   "secrets." + ref.Source,
					Message: fmt.Sprintf("x-type must be 'env' or 'mount', got %q", ts),
				})
			} else {
				xType = ts
			}
		}
	}

	if t, ok := ref.Extensions["x-target"]; ok {
		if ts, ok := t.(string); ok {
			xTarget = ts
		}
	}

	return xType, xTarget
}

func buildSecretValue(name string, ref types.ServiceSecretConfig, xType, xTarget string) string {
	var opts []string

	if xType == "env" {
		opts = append(opts, "type=env")
		if xTarget != "" {
			opts = append(opts, "target="+xTarget)
		}
	} else {
		if ref.Target != "" {
			target := ref.Target
			if !filepath.IsAbs(target) {
				target = "/run/secrets/" + target
			}
			opts = append(opts, "target="+target)
		} else if xTarget != "" {
			opts = append(opts, "target="+xTarget)
		}
		if ref.UID != "" {
			opts = append(opts, "uid="+ref.UID)
		}
		if ref.GID != "" {
			opts = append(opts, "gid="+ref.GID)
		}
		if ref.Mode != nil {
			opts = append(opts, fmt.Sprintf("mode=%04o", os.FileMode(*ref.Mode)))
		}
	}

	if len(opts) == 0 {
		return name
	}
	return name + "," + strings.Join(opts, ",")
}

func processSecretPodman(serviceName string, ref types.ServiceSecretConfig, def types.SecretConfig, cfg *c2qtypes.Config, xType, xTarget string) ([]c2qtypes.Directive, []c2qtypes.QuadletUnit) {
	if def.File != "" {
		secretUnit := c2qtypes.QuadletUnit{
			Type: c2qtypes.UnitCQSecret,
			Name: ref.Source,
			Sections: []c2qtypes.Section{
				{
					Name:       c2qtypes.SectionSecret,
					Directives: buildSecretDirectives("file", def.File, def.Environment, def.Driver, def.DriverOpts),
				},
			},
		}
		containerDir := c2qtypes.Directive{
			Key:    "Secret",
			Values: []string{buildSecretValue(ref.Source+".secretref", ref, xType, xTarget)},
		}
		return []c2qtypes.Directive{containerDir}, []c2qtypes.QuadletUnit{secretUnit}
	}

	if def.Environment != "" {
		secretUnit := c2qtypes.QuadletUnit{
			Type: c2qtypes.UnitCQSecret,
			Name: ref.Source,
			Sections: []c2qtypes.Section{
				{
					Name:       c2qtypes.SectionSecret,
					Directives: buildSecretDirectives("environment", def.File, def.Environment, def.Driver, def.DriverOpts),
				},
			},
		}
		containerDir := c2qtypes.Directive{
			Key:    "Secret",
			Values: []string{buildSecretValue(ref.Source+".secretref", ref, xType, xTarget)},
		}
		return []c2qtypes.Directive{containerDir}, []c2qtypes.QuadletUnit{secretUnit}
	}

	if def.Driver != "" {
		secretUnit := c2qtypes.QuadletUnit{
			Type: c2qtypes.UnitCQSecret,
			Name: ref.Source,
			Sections: []c2qtypes.Section{
				{
					Name:       c2qtypes.SectionSecret,
					Directives: buildDriverOnlyDirectives(def.Driver, def.DriverOpts),
				},
			},
		}
		containerDir := c2qtypes.Directive{
			Key:    "Secret",
			Values: []string{buildSecretValue(ref.Source+".secretref", ref, xType, xTarget)},
		}
		return []c2qtypes.Directive{containerDir}, []c2qtypes.QuadletUnit{secretUnit}
	}

	// No file, environment or driver source: nothing can produce the
	// secret (MAP-19).
	cfg.Warn(c2qtypes.Warning{
		Level:   c2qtypes.WarningSkipped,
		Service: serviceName,
		Field:   "secrets." + ref.Source,
		Message: "secret has no file, environment or driver source, skipped",
	})
	return nil, nil
}

func buildDriverOnlyDirectives(driver string, driverOpts map[string]string) []c2qtypes.Directive {
	dirs := []c2qtypes.Directive{
		{Key: "Source", Values: []string{"driver"}},
		{Key: "Driver", Values: []string{driver}},
	}
	if len(driverOpts) > 0 {
		opts := formatDriverOpts(driverOpts)
		dirs = append(dirs, c2qtypes.Directive{Key: "DriverOpts", Values: []string{opts}})
	}
	return dirs
}

func buildSecretDirectives(sourceType, filePath, envVar, driver string, driverOpts map[string]string) []c2qtypes.Directive {
	dirs := []c2qtypes.Directive{
		{Key: "Source", Values: []string{sourceType}},
	}
	if sourceType == "file" {
		dirs = append(dirs, c2qtypes.Directive{Key: "Path", Values: []string{filePath}})
	} else {
		dirs = append(dirs, c2qtypes.Directive{Key: "Environment", Values: []string{envVar}})
	}
	if driver != "" {
		dirs = append(dirs, c2qtypes.Directive{Key: "Driver", Values: []string{driver}})
	}
	if len(driverOpts) > 0 {
		opts := formatDriverOpts(driverOpts)
		dirs = append(dirs, c2qtypes.Directive{Key: "DriverOpts", Values: []string{opts}})
	}
	return dirs
}

func formatDriverOpts(opts map[string]string) string {
	keys := sortedKeys(opts)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+opts[k])
	}
	return strings.Join(parts, ",")
}

func processSecretVolumeFallback(serviceName string, ref types.ServiceSecretConfig, def types.SecretConfig, cfg *c2qtypes.Config) ([]c2qtypes.Directive, []c2qtypes.QuadletUnit) {
	// MAP-19: the volume fallback cannot honour uid/gid/mode or x-type: env.
	if ref.UID != "" || ref.GID != "" || ref.Mode != nil {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "secrets." + ref.Source,
			Message: "uid/gid/mode are dropped in the podman < 4.5.0 volume fallback",
		})
	}
	if xType, _ := extractSecretExtensions(ref, serviceName, cfg); xType == "env" {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "secrets." + ref.Source,
			Message: "x-type: env is dropped in the podman < 4.5.0 volume fallback",
		})
	}

	target := ref.Target
	if target == "" {
		target = "/run/secrets/" + ref.Source
	} else if !filepath.IsAbs(target) {
		target = "/run/secrets/" + target
	}

	if def.File != "" {
		return []c2qtypes.Directive{{Key: "Volume", Values: []string{def.File + ":" + target + ":ro"}}}, nil
	}

	if def.Environment != "" {
		if cfg.SecretsDir == "" {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningDegraded,
				Service: serviceName,
				Field:   "secrets." + ref.Source,
				Message: "environment secrets with podman < 4.5.0 require WithSecretsDirectory()",
			})
			return nil, nil
		}
		val := os.Getenv(def.Environment)
		if val == "" {
			cfg.Warn(c2qtypes.Warning{
				Level:   c2qtypes.WarningDegraded,
				Service: serviceName,
				Field:   "secrets." + ref.Source,
				Message: fmt.Sprintf("environment variable %q is not set or empty", def.Environment),
			})
			return nil, nil
		}
		sourcePath := filepath.Join(cfg.SecretsDir, ref.Source)
		if !cfg.DryRun {
			if err := os.MkdirAll(cfg.SecretsDir, 0700); err != nil {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningDegraded,
					Service: serviceName,
					Field:   "secrets." + ref.Source,
					Message: fmt.Sprintf("failed to create secrets directory: %v", err),
				})
				return nil, nil
			}
			if err := os.WriteFile(sourcePath, []byte(val), 0600); err != nil {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningDegraded,
					Service: serviceName,
					Field:   "secrets." + ref.Source,
					Message: fmt.Sprintf("failed to write secret file: %v", err),
				})
				return nil, nil
			}
		}
		return []c2qtypes.Directive{{Key: "Volume", Values: []string{sourcePath + ":" + target + ":ro"}}}, nil
	}

	return nil, nil
}

// processConfig maps compose configs to bind mounts.
//
// Note: environment-secret file writes (os.Getenv + os.WriteFile) also live
// in this mapper because the orchestrator only has post-transpile hooks;
// the config belongs to the mapper pipeline and is documented in
// compose2quadlet/ARCHITECTURE.md.
func processConfig(serviceName string, ref types.ServiceConfigObjConfig, def types.ConfigObjConfig, cfg *c2qtypes.Config) []c2qtypes.Directive {
	if def.Content != "" {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "configs." + ref.Source,
			Message: "configs with inline content are not supported; use a file config",
		})
		return nil
	}
	if def.Environment != "" {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "configs." + ref.Source,
			Message: "configs with environment sources are not supported",
		})
		return nil
	}

	target := ref.Target
	if target == "" {
		target = "/" + ref.Source
	}

	source := def.File
	if source == "" {
		source = def.Name
	}
	if source == "" {
		source = ref.Source
	}

	// MAP-18: uid/gid/mode are not valid options for podman --mount
	// type=bind; the mount must be read-only.
	if ref.UID != "" || ref.GID != "" || ref.Mode != nil {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "configs." + ref.Source,
			Message: "uid/gid/mode have no equivalent on podman --mount type=bind, dropped",
		})
	}

	mount := fmt.Sprintf("type=bind,source=%s,destination=%s,readonly", source, target)

	return []c2qtypes.Directive{{Key: "Mount", Values: []string{mount}}}
}
