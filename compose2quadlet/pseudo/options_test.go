package pseudo

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func cqImageUnit() c2qtypes.QuadletUnit {
	return c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionImage, Directives: []c2qtypes.Directive{
				{Key: "Image", Values: []string{"docker.io/library/nginx:latest"}},
			}},
		},
	}
}

func cqBuildUnit() c2qtypes.QuadletUnit {
	return c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionBuild, Directives: []c2qtypes.Directive{
				{Key: "SetWorkingDirectory", Values: []string{"/app"}},
				{Key: "ImageTag", Values: []string{"proj_app:latest"}},
			}},
		},
	}
}

func cqEnvSecretUnit() c2qtypes.QuadletUnit {
	return c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQSecret,
		Name: "db_password",
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionSecret, Directives: []c2qtypes.Directive{
				{Key: "Source", Values: []string{"environment"}},
				{Key: "Environment", Values: []string{"DB_PASSWORD"}},
			}},
		},
	}
}

// C2Q-21: the podman binary path is configurable instead of hard-coded.
func TestConvertPseudoUnits_PodmanPath(t *testing.T) {
	units := []c2qtypes.QuadletUnit{cqImageUnit(), cqBuildUnit(), cqEnvSecretUnit()}

	result, _ := ConvertPseudoUnitsDetailed(units, "/run/comquad/secrets",
		WithPodmanPath("/usr/local/bin/podman"))

	for _, u := range result {
		for si := range u.Sections {
			if u.Sections[si].Name != c2qtypes.SectionService {
				continue
			}
			for _, d := range u.Sections[si].Directives {
				if d.Key == "ExecStart" && len(d.Values) > 0 && strings.Contains(d.Values[0], "podman") {
					if !strings.HasPrefix(d.Values[0], "/usr/local/bin/podman") {
						t.Errorf("%s: ExecStart does not use the configured podman path: %s", u.Name, d.Values[0])
					}
				}
				if d.Key == "ExecStop" && len(d.Values) > 0 && strings.Contains(d.Values[0], "podman") {
					if !strings.Contains(d.Values[0], "/usr/local/bin/podman secret rm") {
						t.Errorf("%s: ExecStop does not use the configured podman path: %s", u.Name, d.Values[0])
					}
				}
			}
		}
	}
}

// C2Q-21: the shell used for the driver secret source is configurable.
func TestConvertPseudoUnits_ShellPath(t *testing.T) {
	units := []c2qtypes.QuadletUnit{{
		Type: c2qtypes.UnitCQSecret,
		Name: "drv",
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionSecret, Directives: []c2qtypes.Directive{
				{Key: "Source", Values: []string{"driver"}},
				{Key: "Driver", Values: []string{"shell"}},
			}},
		},
	}}

	result, _ := ConvertPseudoUnitsDetailed(units, "/run/comquad/secrets",
		WithShellPath("/usr/bin/sh"))

	serviceSection := sectionOf(t, result[0], c2qtypes.SectionService)
	found := false
	for _, d := range serviceSection.Directives {
		if d.Key == "ExecStart" && len(d.Values) > 0 && strings.HasPrefix(d.Values[0], "/usr/bin/sh -c") {
			found = true
		}
	}
	if !found {
		t.Errorf("ExecStart must use the configured shell path: %+v", serviceSection.Directives)
	}
}

// Defaults keep the existing output unchanged.
func TestConvertPseudoUnits_DefaultPaths(t *testing.T) {
	units := []c2qtypes.QuadletUnit{cqImageUnit(), cqBuildUnit(), cqEnvSecretUnit()}

	result, _ := ConvertPseudoUnitsDetailed(units, "/run/comquad/secrets")

	for _, u := range result {
		for si := range u.Sections {
			if u.Sections[si].Name != c2qtypes.SectionService {
				continue
			}
			for _, d := range u.Sections[si].Directives {
				if (d.Key == "ExecStart" || d.Key == "ExecStop") && len(d.Values) > 0 &&
					strings.Contains(d.Values[0], "podman") &&
					!strings.HasPrefix(strings.TrimLeft(d.Values[0], "-"), "/usr/bin/podman") {
					t.Errorf("%s %s: expected default /usr/bin/podman: %s", u.Name, d.Key, d.Values[0])
				}
			}
		}
	}
}
