package opinionated

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-19: an anchor that has no container unit is a configuration error and
// must fail the transpile, not silently produce containers joining a
// nonexistent namespace.
func TestApplyAutoNS_MissingAnchorIsFatal(t *testing.T) {
	units := []c2qtypes.QuadletUnit{
		{
			Type: c2qtypes.UnitContainer,
			Name: "cq-myapp-web",
			Sections: []c2qtypes.Section{
				{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
					{Key: "ContainerName", Values: []string{"myapp-web"}},
				}},
			},
		},
	}
	cfg := &c2qtypes.Config{
		FilePrefix:  "cq-",
		ProjectName: "myapp",
		AutoNS: &c2qtypes.AutoNSConfig{
			StackBaseUID:  65535,
			AnchorService: "nosuch",
		},
	}

	ApplyAutoNS(units, cfg)

	found := false
	for _, w := range cfg.Warnings {
		if w.Level == c2qtypes.WarningFatal {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a fatal warning for the missing anchor, got %+v", cfg.Warnings)
	}
}

// C2Q-19: idmap detection must parse the options field of Mount=, not
// substring-match anywhere in the value.
func TestApplyAutoNS_MountIdmapOptionParsing(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{{
		name: "appends options field",
		in:   "type=bind,source=/host/data,destination=/container/data",
		want: "type=bind,source=/host/data,destination=/container/data,options=idmap",
	}, {
		name: "extends existing options field",
		in:   "type=bind,source=/host/data,destination=/container/data,options=rw",
		want: "type=bind,source=/host/data,destination=/container/data,options=rw,idmap",
	}, {
		name: "no duplicate when already present",
		in:   "type=bind,source=/host/data,destination=/container/data,options=rw,idmap",
		want: "type=bind,source=/host/data,destination=/container/data,options=rw,idmap",
	}, {
		name: "idmap in source path is not a false positive",
		in:   "type=bind,source=/host/idmap/data,destination=/container/data",
		want: "type=bind,source=/host/idmap/data,destination=/container/data,options=idmap",
	}}

	cfg := &c2qtypes.Config{
		FilePrefix:  "cq-",
		ProjectName: "myapp",
		AutoNS: &c2qtypes.AutoNSConfig{
			StackBaseUID:  65535,
			AnchorService: "web",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			units := []c2qtypes.QuadletUnit{{
				Type: c2qtypes.UnitContainer,
				Name: "cq-myapp-web",
				Sections: []c2qtypes.Section{
					{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
						{Key: "Mount", Values: []string{c.in}},
					}},
				},
			}}

			result := ApplyAutoNS(units, cfg)
			got := findSection(result[0], c2qtypes.SectionContainer).Directives[0].Values[0]
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// C2Q-18: containers whose image comes from a pseudo .cq-build must not get
// AutoUpdate=registry (the check previously only saw native .build refs).
func TestApplyAutoUpdate_SkipsPseudoBuildContainers(t *testing.T) {
	units := []c2qtypes.QuadletUnit{
		{
			Type: c2qtypes.UnitContainer,
			Name: "cq-proj-app",
			Sections: []c2qtypes.Section{
				{Name: c2qtypes.SectionUnit, Directives: []c2qtypes.Directive{
					{Key: "After", Values: []string{"cq-proj-app-build.service"}},
					{Key: "Requires", Values: []string{"cq-proj-app-build.service"}},
				}},
				{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
					{Key: "Image", Values: []string{"proj_app:latest"}},
				}},
			},
		},
		{
			Type: c2qtypes.UnitCQBuild,
			Name: "cq-proj-app",
			Sections: []c2qtypes.Section{
				{Name: c2qtypes.SectionBuild, Directives: []c2qtypes.Directive{
					{Key: "ImageTag", Values: []string{"proj_app:latest"}},
				}},
			},
		},
	}
	cfg := &c2qtypes.Config{AutoUpdate: true}

	result := ApplyAutoUpdate(units, cfg)

	for _, d := range findSection(result[0], c2qtypes.SectionContainer).Directives {
		if d.Key == "AutoUpdate" {
			t.Error("pseudo-build container must not get AutoUpdate=registry")
		}
	}
}

// C2Q-18: refKeys["Mount"] can never match a real Mount= value (the head
// never ends in a quadlet suffix); removing it must not change behaviour.
func TestApplyReferences_MountValuesUntouched(t *testing.T) {
	units := []c2qtypes.QuadletUnit{
		{
			Type: c2qtypes.UnitContainer,
			Name: "cq-proj-web",
			Sections: []c2qtypes.Section{
				{Name: c2qtypes.SectionContainer, Directives: []c2qtypes.Directive{
					{Key: "Mount", Values: []string{"type=bind,source=/host,destination=/ctr,relabel=private"}},
				}},
			},
		},
	}
	cfg := &c2qtypes.Config{FilePrefix: "cq-", ProjectName: "proj"}

	result := ApplyReferences(units, cfg)
	got := findSection(result[0], c2qtypes.SectionContainer).Directives[0].Values[0]
	if !strings.Contains(got, "relabel=private") || strings.Contains(got, "cq-proj-") {
		t.Errorf("Mount= value must be untouched, got %q", got)
	}
}
