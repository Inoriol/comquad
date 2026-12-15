package pseudo

import (
	"fmt"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func convertImage(unit c2qtypes.QuadletUnit, rec *warningRecorder, cfg *config) c2qtypes.QuadletUnit {
	var imageSection *c2qtypes.Section
	for i := range unit.Sections {
		if unit.Sections[i].Name == c2qtypes.SectionImage {
			imageSection = &unit.Sections[i]
			break
		}
	}

	var imageName string
	var pullFlags []string

	if imageSection != nil {
		for _, d := range imageSection.Directives {
			switch d.Key {
			case "Image":
				if len(d.Values) > 0 {
					imageName = d.Values[0]
				}
			case "AllTags":
				if len(d.Values) > 0 && d.Values[0] == "true" {
					pullFlags = append(pullFlags, "--all-tags")
				}
			case "TLSVerify":
				if len(d.Values) > 0 {
					pullFlags = append(pullFlags, "--tls-verify="+d.Values[0])
				}
			case "AuthFile":
				if len(d.Values) > 0 {
					pullFlags = append(pullFlags, "--authfile="+d.Values[0])
				}
			case "Retry":
				if len(d.Values) > 0 {
					pullFlags = append(pullFlags, "--retry="+d.Values[0])
				}
			case "RetryDelay":
				if len(d.Values) > 0 {
					pullFlags = append(pullFlags, "--retry-delay="+d.Values[0])
				}
			case "Policy":
				// C2Q-12: a plain podman pull has no policy support, so
				// pull_policy cannot be enforced in pseudo-image mode.
				rec.warn(unit, "Policy", fmt.Sprintf("pseudo-image cannot enforce [Image] Policy= for unit %s; the image is always pulled", unit.Name))
			default:
				rec.warn(unit, d.Key, fmt.Sprintf("pseudo-image ignores unknown [Image] directive %s= for unit %s", d.Key, unit.Name))
			}
		}
	}

	serviceDirs := []c2qtypes.Directive{
		{Key: "Type", Values: []string{"oneshot"}},
		{Key: "RemainAfterExit", Values: []string{"yes"}},
	}

	if imageName != "" {
		args := []string{cfg.podmanPath, "pull"}
		args = append(args, pullFlags...)
		args = append(args, imageName)
		serviceDirs = append(serviceDirs, c2qtypes.Directive{
			Key:    "ExecStart",
			Values: []string{systemdQuoteArgs(args)},
		})
	}

	unitDirs := []c2qtypes.Directive{
		{Key: "Description", Values: []string{fmt.Sprintf("comquad image pull: %s", unit.Name)}},
	}

	// C2Q-12: the pull runs at boot via default.target, so it needs
	// network-online ordering or the first pull can run before the network
	// is up.
	unitDirs = append(unitDirs,
		c2qtypes.Directive{Key: "Wants", Values: []string{"network-online.target"}},
		c2qtypes.Directive{Key: "After", Values: []string{"network-online.target"}},
	)

	installDirs := []c2qtypes.Directive{
		{Key: "WantedBy", Values: []string{"default.target"}},
	}

	return c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: unit.Name,
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionUnit, Directives: unitDirs},
			{Name: c2qtypes.SectionService, Directives: serviceDirs},
			{Name: c2qtypes.SectionInstall, Directives: installDirs},
		},
	}
}
