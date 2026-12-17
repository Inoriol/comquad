package mapper

import (
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// splitSecurityOpt splits a compose security_opt entry accepting both ':'
// and '=' as separators (MAP-9): "no-new-privileges:true" and
// "no-new-privileges=true" are equivalent.
func splitSecurityOpt(opt string) (key, value string, ok bool) {
	// The key is the first ':' or '=' segment; prefer the earliest separator.
	ci := strings.IndexByte(opt, ':')
	ei := strings.IndexByte(opt, '=')
	idx := -1
	switch {
	case ci >= 0 && ei >= 0:
		if ci < ei {
			idx = ci
		} else {
			idx = ei
		}
	case ci >= 0:
		idx = ci
	case ei >= 0:
		idx = ei
	}
	if idx < 0 {
		return opt, "", false
	}
	return opt[:idx], opt[idx+1:], true
}

func SecurityOpts(opts []string, serviceName string, cfg *c2qtypes.Config) []c2qtypes.Directive {
	var dirs []c2qtypes.Directive

	for _, opt := range opts {
		opt = strings.TrimSpace(opt)
		key, value, hasValue := splitSecurityOpt(opt)

		switch key {
		case "no-new-privileges":
			// Bare form and explicit true enable it; explicit false emits
			// nothing (the podman default).
			if !hasValue || value == "true" {
				dirs = append(dirs, c2qtypes.Directive{Key: "NoNewPrivileges", Values: []string{"true"}})
			}

		case "label":
			if !hasValue {
				warnUnknownSecurityOpt(cfg, serviceName, opt)
				continue
			}
			lkey, lvalue, lhas := splitSecurityOpt(value)
			switch lkey {
			case "disable":
				dirs = append(dirs, c2qtypes.Directive{Key: "SecurityLabelDisable", Values: []string{"true"}})
			case "nested":
				if cfg.PodmanVersion.AtLeast(4, 6) {
					dirs = append(dirs, c2qtypes.Directive{Key: "SecurityLabelNested", Values: []string{"true"}})
				} else {
					cfg.Warn(c2qtypes.Warning{
						Level:   c2qtypes.WarningSkipped,
						Service: serviceName,
						Field:   "security_opt",
						Message: "label=nested requires podman >= 4.6.0",
						Since:   "4.6.0",
					})
				}
			case "type":
				if lhas && lvalue != "" {
					dirs = append(dirs, c2qtypes.Directive{Key: "SecurityLabelType", Values: []string{lvalue}})
				}
			case "level":
				if lhas && lvalue != "" {
					dirs = append(dirs, c2qtypes.Directive{Key: "SecurityLabelLevel", Values: []string{lvalue}})
				}
			case "filetype":
				if lhas && lvalue != "" {
					dirs = append(dirs, c2qtypes.Directive{Key: "SecurityLabelFileType", Values: []string{lvalue}})
				}
			default:
				warnUnknownSecurityOpt(cfg, serviceName, opt)
			}

		case "seccomp":
			if hasValue && value != "" {
				dirs = append(dirs, c2qtypes.Directive{Key: "SeccompProfile", Values: []string{value}})
			}

		case "mask":
			if !hasValue {
				warnUnknownSecurityOpt(cfg, serviceName, opt)
				continue
			}
			if cfg.PodmanVersion.AtLeast(4, 6) {
				dirs = append(dirs, c2qtypes.Directive{Key: "Mask", Values: []string{value}})
			} else {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: serviceName,
					Field:   "security_opt",
					Message: "mask requires podman >= 4.6.0",
					Since:   "4.6.0",
				})
			}

		case "unmask":
			if !hasValue {
				warnUnknownSecurityOpt(cfg, serviceName, opt)
				continue
			}
			if cfg.PodmanVersion.AtLeast(4, 6) {
				dirs = append(dirs, c2qtypes.Directive{Key: "Unmask", Values: []string{value}})
			} else {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: serviceName,
					Field:   "security_opt",
					Message: "unmask requires podman >= 4.6.0",
					Since:   "4.6.0",
				})
			}

		case "apparmor":
			if hasValue && cfg.PodmanVersion.AtLeast(5, 8) {
				dirs = append(dirs, c2qtypes.Directive{Key: "AppArmor", Values: []string{value}})
			} else {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: serviceName,
					Field:   "security_opt",
					Message: "apparmor requires podman >= 5.8.0",
					Since:   "5.8.0",
				})
			}

		default:
			warnUnknownSecurityOpt(cfg, serviceName, opt)
		}
	}

	return dirs
}

// warnUnknownSecurityOpt reports unknown options instead of silently
// dropping them (MAP-9).
func warnUnknownSecurityOpt(cfg *c2qtypes.Config, serviceName, opt string) {
	cfg.Warn(c2qtypes.Warning{
		Level:   c2qtypes.WarningSkipped,
		Service: serviceName,
		Field:   "security_opt",
		Message: "unknown security_opt " + opt + ", skipped",
	})
}
