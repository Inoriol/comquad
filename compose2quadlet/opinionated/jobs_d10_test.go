package opinionated

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-7 / D10: job containers get no [Install] and no AutoUpdate.
func TestJobs_NoInstallNoAutoUpdate(t *testing.T) {
	cfg := c2qtypes.DefaultConfig()
	cfg.AutoUpdate = true
	cfg.JobNames = map[string]bool{"cleanup": true}

	units := []c2qtypes.QuadletUnit{
		{Type: c2qtypes.UnitContainer, Name: "cleanup", Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
				{Key: "Image", Values: []string{"busybox"}},
			}},
		}},
		{Type: c2qtypes.UnitContainer, Name: "web", Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
				{Key: "Image", Values: []string{"nginx"}},
			}},
		}},
	}

	out := ApplyInstallSection(ApplyAutoUpdate(units, cfg), cfg)

	for _, u := range out {
		for _, s := range u.Sections {
			if u.Name == "cleanup" {
				if s.Name == c2qtypes.SectionInstall {
					t.Error("job container must not get [Install]")
				}
				for _, d := range s.Directives {
					if d.Key == "AutoUpdate" {
						t.Error("job container must not get AutoUpdate")
					}
				}
			}
		}
	}
	// Services still get both.
	foundInstall, foundAuto := false, false
	for _, u := range out {
		if u.Name != "web" {
			continue
		}
		for _, s := range u.Sections {
			if s.Name == c2qtypes.SectionInstall {
				foundInstall = true
			}
			for _, d := range s.Directives {
				if d.Key == "AutoUpdate" {
					foundAuto = true
				}
			}
		}
	}
	if !foundInstall || !foundAuto {
		t.Errorf("service must keep [Install] and AutoUpdate: %v", out[1].Sections)
	}
}
