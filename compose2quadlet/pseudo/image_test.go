package pseudo

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func TestConvertImage_Basic(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionImage,
				Directives: []c2qtypes.Directive{
					{Key: "Image", Values: []string{"docker.io/library/nginx:latest"}},
				},
			},
		},
	}

	result := convertImage(unit, nil, defaultConfig())

	if result.Type != c2qtypes.UnitCQImage {
		t.Fatalf("expected cq-image type, got %s", result.Type)
	}
	if result.Name != "web" {
		t.Fatalf("expected name web, got %s", result.Name)
	}

	var serviceSection *c2qtypes.Section
	for i := range result.Sections {
		if result.Sections[i].Name == c2qtypes.SectionService {
			serviceSection = &result.Sections[i]
			break
		}
	}
	if serviceSection == nil {
		t.Fatal("expected [Service] section")
	}

	hasType := false
	hasRemain := false
	hasExec := false
	for _, d := range serviceSection.Directives {
		if d.Key == "Type" && len(d.Values) > 0 && d.Values[0] == "oneshot" {
			hasType = true
		}
		if d.Key == "RemainAfterExit" && len(d.Values) > 0 && d.Values[0] == "yes" {
			hasRemain = true
		}
		if d.Key == "ExecStart" && len(d.Values) > 0 && d.Values[0] == "/usr/bin/podman pull docker.io/library/nginx:latest" {
			hasExec = true
		}
	}
	if !hasType {
		t.Error("expected Type=oneshot")
	}
	if !hasRemain {
		t.Error("expected RemainAfterExit=yes")
	}
	if !hasExec {
		t.Error("expected ExecStart=/usr/bin/podman pull docker.io/library/nginx:latest")
	}
}

func TestConvertImage_NoImage(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{
				Name:       c2qtypes.SectionImage,
				Directives: []c2qtypes.Directive{},
			},
		},
	}

	result := convertImage(unit, nil, defaultConfig())

	var serviceSection *c2qtypes.Section
	for i := range result.Sections {
		if result.Sections[i].Name == c2qtypes.SectionService {
			serviceSection = &result.Sections[i]
			break
		}
	}

	for _, d := range serviceSection.Directives {
		if d.Key == "ExecStart" {
			t.Error("should not have ExecStart when no image specified")
		}
	}
}

// C2Q-12: pseudo image/build services run before the network may be up
// (they are WantedBy=default.target), so they need network-online ordering.
func TestConvertImage_NetworkOnline(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{
				Name:       c2qtypes.SectionImage,
				Directives: []c2qtypes.Directive{{Key: "Image", Values: []string{"docker.io/library/nginx:latest"}}},
			},
		},
	}

	result := convertImage(unit, nil, defaultConfig())
	assertNetworkOnline(t, result)
}

func TestConvertBuild_NetworkOnline(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name:       c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{{Key: "ImageTag", Values: []string{"myapp:latest"}}},
			},
		},
	}

	result := convertBuild(unit, nil, defaultConfig())
	assertNetworkOnline(t, result)
}

// C2Q-12: Retry, RetryDelay, TLSVerify and AuthFile map to podman pull flags.
func TestConvertImage_PullFlags(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionImage,
				Directives: []c2qtypes.Directive{
					{Key: "Image", Values: []string{"docker.io/library/nginx:latest"}},
					{Key: "Retry", Values: []string{"3"}},
					{Key: "RetryDelay", Values: []string{"5s"}},
					{Key: "TLSVerify", Values: []string{"false"}},
					{Key: "AuthFile", Values: []string{"/path/auth.json"}},
					{Key: "AllTags", Values: []string{"true"}},
				},
			},
		},
	}

	result := convertImage(unit, nil, defaultConfig())
	exec := execStartOf(t, result)

	for _, want := range []string{
		"--retry=3",
		"--retry-delay=5s",
		"--tls-verify=false",
		"--authfile=/path/auth.json",
		"--all-tags",
	} {
		if !strings.Contains(exec, want) {
			t.Errorf("ExecStart missing %q: %s", want, exec)
		}
	}
}

// C2Q-12: Policy= cannot be enforced by a plain podman pull; warn instead of
// dropping it silently.
func TestConvertImage_PolicyWarns(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionImage,
				Directives: []c2qtypes.Directive{
					{Key: "Image", Values: []string{"docker.io/library/nginx:latest"}},
					{Key: "Policy", Values: []string{"missing"}},
				},
			},
		},
	}

	_, warnings := ConvertPseudoUnitsDetailed([]c2qtypes.QuadletUnit{unit}, "")
	found := false
	for _, w := range warnings {
		if strings.Contains(w.Message, "Policy") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a warning for Policy=, got %+v", warnings)
	}
}

// C2Q-12: unknown [Image] directives are reported, not silently dropped.
func TestConvertImage_UnknownDirectiveWarns(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQImage,
		Name: "web",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionImage,
				Directives: []c2qtypes.Directive{
					{Key: "Image", Values: []string{"docker.io/library/nginx:latest"}},
					{Key: "SomeFutureDirective", Values: []string{"x"}},
				},
			},
		},
	}

	_, warnings := ConvertPseudoUnitsDetailed([]c2qtypes.QuadletUnit{unit}, "")
	found := false
	for _, w := range warnings {
		if strings.Contains(w.Message, "SomeFutureDirective") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a warning naming SomeFutureDirective, got %+v", warnings)
	}
}

func assertNetworkOnline(t *testing.T, unit c2qtypes.QuadletUnit) {
	t.Helper()
	var unitSection *c2qtypes.Section
	for i := range unit.Sections {
		if unit.Sections[i].Name == c2qtypes.SectionUnit {
			unitSection = &unit.Sections[i]
			break
		}
	}
	if unitSection == nil {
		t.Fatal("expected [Unit] section")
	}
	hasWants, hasAfter := false, false
	for _, d := range unitSection.Directives {
		if d.Key == "Wants" && len(d.Values) > 0 && d.Values[0] == "network-online.target" {
			hasWants = true
		}
		if d.Key == "After" && len(d.Values) > 0 && d.Values[0] == "network-online.target" {
			hasAfter = true
		}
	}
	if !hasWants {
		t.Error("expected Wants=network-online.target")
	}
	if !hasAfter {
		t.Error("expected After=network-online.target")
	}
}
