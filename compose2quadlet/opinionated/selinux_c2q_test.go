package opinionated

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-5: hyphenated project names strip the full prefix.
func TestApplySELinux_HyphenatedProject(t *testing.T) {
	units := []c2qtypes.QuadletUnit{
		{Type: c2qtypes.UnitContainer, Name: "web", Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
				{Key: "Volume", Values: []string{"cq-my-proj-data.volume:/data"}},
			}},
		}},
	}
	cfg := c2qtypes.DefaultConfig()
	cfg.ProjectName = "my-proj"
	cfg.SharedVolumes = map[string]bool{"data": true}

	out := ApplySELinux(units, cfg)
	found := false
	for _, d := range out[0].Sections[0].Directives {
		if d.Key == "Volume" && d.Values[0] == "cq-my-proj-data.volume:/data:z" {
			found = true
		}
	}
	if !found {
		t.Errorf("shared volume with hyphenated project got wrong label: %v", out[0].Sections[0].Directives)
	}
}

// C2Q-6: options handling for Volume= labels.
func TestApplySELinux_VolumeOptions(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/a:/a", "/a:/a:Z"},
		{"/a:/a:ro", "/a:/a:ro,Z"},
		{"/a:/a:ro,z", "/a:/a:ro,z"},
	}
	for _, tt := range tests {
		units := []c2qtypes.QuadletUnit{
			{Type: c2qtypes.UnitContainer, Name: "web", Sections: []c2qtypes.Section{
				{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
					{Key: "Volume", Values: []string{tt.in}},
				}},
			}},
		}
		cfg := c2qtypes.DefaultConfig()
		cfg.ProjectName = "proj"
		out := ApplySELinux(units, cfg)
		got := out[0].Sections[0].Directives[0].Values[0]
		if got != tt.want {
			t.Errorf("ApplySELinux(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
