package pseudo

import (
	"fmt"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func convertBuild(unit c2qtypes.QuadletUnit, rec *warningRecorder, cfg *config) c2qtypes.QuadletUnit {
	var buildSection *c2qtypes.Section
	for i := range unit.Sections {
		if unit.Sections[i].Name == c2qtypes.SectionBuild {
			buildSection = &unit.Sections[i]
			break
		}
	}

	var workDir, dockerfile string
	var imageTags []string
	var execFlags []string
	var contextPath string

	if buildSection != nil {
		for _, d := range buildSection.Directives {
			switch d.Key {
			case "SetWorkingDirectory":
				if len(d.Values) > 0 {
					workDir = d.Values[0]
				}
			case "File":
				if len(d.Values) > 0 {
					dockerfile = d.Values[0]
				}
			case "ImageTag":
				imageTags = append(imageTags, d.Values...)
			case "BuildArg":
				for _, v := range d.Values {
					execFlags = append(execFlags, "--build-arg", v)
				}
			case "Target":
				if len(d.Values) > 0 {
					execFlags = append(execFlags, "--target="+d.Values[0])
				}
			case "Label":
				for _, v := range d.Values {
					execFlags = append(execFlags, "--label="+v)
				}
			case "Secret":
				for _, v := range d.Values {
					execFlags = append(execFlags, "--secret="+v)
				}
			case "Pull":
				for _, v := range d.Values {
					execFlags = append(execFlags, "--pull="+v)
				}
			case "PodmanArgs":
				execFlags = append(execFlags, d.Values...)
			case "Network":
				// C2Q-11: podman build --network only takes a network mode,
				// not a quadlet .network reference, so it cannot be mapped
				// faithfully here.
				rec.warn(unit, "Network", fmt.Sprintf("pseudo-build cannot map [Build] Network= for unit %s; the directive is ignored (run steps use the default network)", unit.Name))
			default:
				rec.warn(unit, d.Key, fmt.Sprintf("pseudo-build ignores unknown [Build] directive %s= for unit %s", d.Key, unit.Name))
			}
		}
	}

	// C2Q-11: build the actual context path instead of the hard-coded ".".
	contextPath = "."
	if workDir != "" {
		contextPath = workDir
	}

	var execArgs []string
	execArgs = append(execArgs, cfg.podmanPath, "build")

	if dockerfile != "" {
		execArgs = append(execArgs, "-f", dockerfile)
	}

	for _, tag := range imageTags {
		execArgs = append(execArgs, "-t", tag)
	}

	execArgs = append(execArgs, execFlags...)
	execArgs = append(execArgs, contextPath)

	serviceDirs := []c2qtypes.Directive{
		{Key: "Type", Values: []string{"oneshot"}},
		{Key: "RemainAfterExit", Values: []string{"yes"}},
	}

	if workDir != "" {
		serviceDirs = append(serviceDirs, c2qtypes.Directive{
			Key:    "WorkingDirectory",
			Values: []string{workDir},
		})
	}

	serviceDirs = append(serviceDirs, c2qtypes.Directive{
		Key:    "ExecStart",
		Values: []string{systemdQuoteArgs(execArgs)},
	})

	unitDirs := []c2qtypes.Directive{
		{Key: "Description", Values: []string{fmt.Sprintf("comquad image build: %s", unit.Name)}},
	}

	// C2Q-12: the build runs at boot via default.target, so it needs
	// network-online ordering.
	unitDirs = append(unitDirs,
		c2qtypes.Directive{Key: "Wants", Values: []string{"network-online.target"}},
		c2qtypes.Directive{Key: "After", Values: []string{"network-online.target"}},
	)

	installDirs := []c2qtypes.Directive{
		{Key: "WantedBy", Values: []string{"default.target"}},
	}

	return c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: unit.Name,
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionUnit, Directives: unitDirs},
			{Name: c2qtypes.SectionService, Directives: serviceDirs},
			{Name: c2qtypes.SectionInstall, Directives: installDirs},
		},
	}
}
