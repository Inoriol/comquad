package opinionated

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-4: an empty project name must not produce "cq--" or leading-dash names.
func TestUnitPrefix(t *testing.T) {
	cases := []struct {
		name        string
		filePrefix  string
		projectName string
		want        string
	}{
		{name: "default", filePrefix: "cq-", projectName: "myproj", want: "cq-myproj-"},
		{name: "empty project", filePrefix: "cq-", projectName: "", want: "cq-"},
		{name: "no prefix", filePrefix: "", projectName: "myproj", want: "myproj-"},
		{name: "neither", filePrefix: "", projectName: "", want: ""},
		{name: "custom", filePrefix: "x-", projectName: "p", want: "x-p-"},
	}
	for _, tc := range cases {
		cfg := &c2qtypes.Config{FilePrefix: tc.filePrefix, ProjectName: tc.projectName}
		if got := unitPrefix(cfg); got != tc.want {
			t.Errorf("%s: unitPrefix = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// C2Q-4: container names and aliases must not start with a dash when the
// project name is empty.
func TestApplyContainerName_EmptyProjectName(t *testing.T) {
	cfg := &c2qtypes.Config{FilePrefix: "cq-", ProjectName: ""}
	units := []c2qtypes.QuadletUnit{{
		Type:     c2qtypes.UnitContainer,
		Name:     "web",
		Sections: []c2qtypes.Section{{Name: c2qtypes.SectionContainer}},
	}}
	out := ApplyContainerName(units, cfg)
	name := ""
	for _, s := range out[0].Sections {
		if s.Name == c2qtypes.SectionContainer {
			for _, d := range s.Directives {
				if d.Key == "ContainerName" {
					name = d.Values[0]
				}
			}
		}
	}
	if name == "" || name[0] == '-' {
		t.Errorf("ContainerName = %q, want a name without a leading dash", name)
	}
}
