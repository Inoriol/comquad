package pseudo

import (
	"fmt"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func convertSecret(unit c2qtypes.QuadletUnit, runtimeSecretsDir string, rec *warningRecorder, cfg *config) c2qtypes.QuadletUnit {
	var secretSection *c2qtypes.Section
	for i := range unit.Sections {
		if unit.Sections[i].Name == c2qtypes.SectionSecret {
			secretSection = &unit.Sections[i]
			break
		}
	}

	serviceDirs := []c2qtypes.Directive{
		{Key: "Type", Values: []string{"oneshot"}},
		{Key: "RemainAfterExit", Values: []string{"yes"}},
	}

	if secretSection != nil {
		var sourceType, sourceValue, driver, driverOpts string
		for _, d := range secretSection.Directives {
			switch d.Key {
			case "Source":
				if len(d.Values) > 0 {
					sourceType = d.Values[0]
				}
			case "Environment":
				if len(d.Values) > 0 {
					sourceValue = d.Values[0]
				}
			case "Path":
				if len(d.Values) > 0 {
					sourceValue = d.Values[0]
				}
			case "Driver":
				if len(d.Values) > 0 {
					driver = d.Values[0]
				}
			case "DriverOpts":
				if len(d.Values) > 0 {
					driverOpts = d.Values[0]
				}
			}
		}

		execStart := buildSecretExecStart(unit.Name, sourceType, sourceValue, driver, driverOpts, runtimeSecretsDir, cfg)
		serviceDirs = append(serviceDirs, c2qtypes.Directive{
			Key:    "ExecStart",
			Values: []string{execStart},
		})
		if sourceType == "environment" {
			// C2Q-13: the plaintext staging file is removed right after
			// podman secret create consumed it; it lives on tmpfs but
			// persisted until reboot otherwise.
			secretFile := runtimeSecretsDir + "/" + unit.Name + ".env"
			serviceDirs = append(serviceDirs, c2qtypes.Directive{
				Key:    "ExecStartPost",
				Values: []string{systemdQuoteArgs([]string{"/usr/bin/rm", "-f", secretFile})},
			})
		}
		serviceDirs = append(serviceDirs, c2qtypes.Directive{
			Key:    "ExecStop",
			Values: []string{"-" + systemdQuoteArgs([]string{cfg.podmanPath, "secret", "rm", unit.Name})},
		})
		if sourceType == "environment" {
			serviceDirs = append(serviceDirs, c2qtypes.Directive{
				Key:    "Environment",
				Values: []string{"COMQUAD_SECRET_ENV=" + sourceValue},
			})
		}
	}

	unitDirs := []c2qtypes.Directive{
		{Key: "Description", Values: []string{fmt.Sprintf("comquad secret: %s", unit.Name)}},
	}

	installDirs := []c2qtypes.Directive{
		{Key: "WantedBy", Values: []string{"default.target"}},
	}

	return c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQSecret,
		Name: unit.Name,
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionUnit, Directives: unitDirs},
			{Name: c2qtypes.SectionService, Directives: serviceDirs},
			{Name: c2qtypes.SectionInstall, Directives: installDirs},
		},
	}
}

func buildSecretExecStart(name, sourceType, sourceValue, driver, driverOpts, runtimeSecretsDir string, cfg *config) string {
	var parts []string
	parts = append(parts, cfg.podmanPath, "secret", "create")
	if driver != "" {
		parts = append(parts, "--driver="+driver)
	}
	if driverOpts != "" {
		parts = append(parts, "--driver-opts="+driverOpts)
	}
	parts = append(parts, "--replace", name)

	switch sourceType {
	case "environment":
		// C2Q-10: the file path is exec'd directly (no sh -c wrapper) so
		// paths with spaces or quotes cannot break the argument list.
		secretFile := runtimeSecretsDir + "/" + name + ".env"
		parts = append(parts, secretFile)
		return systemdQuoteArgs(parts)
	case "file":
		parts = append(parts, sourceValue)
		return systemdQuoteArgs(parts)
	case "driver":
		// C2Q-10: reading from stdin via systemd ExecStart gives /dev/null,
		// so the driver source reads from the staging file like other
		// sources; when no file exists, read from the process environment
		// via a helper shell.
		return cfg.shellPath + " -c " + systemdQuoteArg("printf '%s' \"$COMQUAD_SECRET_VALUE\" | "+strings.Join(parts, " ")+" -")
	default:
		return systemdQuoteArgs(parts)
	}
}

// systemdQuoteArgs joins arguments into a systemd ExecStart line, quoting
// arguments that systemd's word splitter would treat specially and escaping
// \, ", % (as %%) and $ (as $$).
func systemdQuoteArgs(args []string) string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		out = append(out, systemdQuoteArg(a))
	}
	return strings.Join(out, " ")
}

func systemdQuoteArg(arg string) string {
	q := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"%", "%%",
		"$", "$$",
	).Replace(arg)
	if q == "" || strings.ContainsAny(q, " \t'\"") {
		return `"` + q + `"`
	}
	return q
}
