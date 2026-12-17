package pseudo

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func TestConvertBuild_Basic(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "SetWorkingDirectory", Values: []string{"/app"}},
					{Key: "ImageTag", Values: []string{"myapp_app:latest"}},
				},
			},
		},
	}

	result := convertBuild(unit, nil, defaultConfig())

	if result.Type != c2qtypes.UnitCQBuild {
		t.Fatalf("expected cq-build type, got %s", result.Type)
	}
	if result.Name != "app" {
		t.Fatalf("expected name app, got %s", result.Name)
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
	hasWorkDir := false
	hasExec := false
	for _, d := range serviceSection.Directives {
		if d.Key == "Type" && len(d.Values) > 0 && d.Values[0] == "oneshot" {
			hasType = true
		}
		if d.Key == "RemainAfterExit" && len(d.Values) > 0 && d.Values[0] == "yes" {
			hasRemain = true
		}
		if d.Key == "WorkingDirectory" && len(d.Values) > 0 && d.Values[0] == "/app" {
			hasWorkDir = true
		}
		if d.Key == "ExecStart" && len(d.Values) > 0 {
			if strings.Contains(d.Values[0], "podman build") && strings.Contains(d.Values[0], "-t myapp_app:latest") {
				hasExec = true
			}
		}
	}
	if !hasType {
		t.Error("expected Type=oneshot")
	}
	if !hasRemain {
		t.Error("expected RemainAfterExit=yes")
	}
	if !hasWorkDir {
		t.Error("expected WorkingDirectory=/app")
	}
	if !hasExec {
		t.Error("expected ExecStart with podman build -t myapp_app:latest")
	}
}

func TestConvertBuild_WithDockerfile(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "SetWorkingDirectory", Values: []string{"/app"}},
					{Key: "File", Values: []string{"Dockerfile.prod"}},
					{Key: "ImageTag", Values: []string{"myapp:latest"}},
				},
			},
		},
	}

	result := convertBuild(unit, nil, defaultConfig())

	var serviceSection *c2qtypes.Section
	for i := range result.Sections {
		if result.Sections[i].Name == c2qtypes.SectionService {
			serviceSection = &result.Sections[i]
			break
		}
	}

	for _, d := range serviceSection.Directives {
		if d.Key == "ExecStart" && len(d.Values) > 0 {
			if !strings.Contains(d.Values[0], "-f Dockerfile.prod") {
				t.Error("expected ExecStart with -f Dockerfile.prod")
			}
		}
	}
}

func TestConvertBuild_WithNoCache(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "SetWorkingDirectory", Values: []string{"/app"}},
					{Key: "ImageTag", Values: []string{"myapp:latest"}},
					{Key: "PodmanArgs", Values: []string{"--no-cache"}},
				},
			},
		},
	}

	result := convertBuild(unit, nil, defaultConfig())

	var serviceSection *c2qtypes.Section
	for i := range result.Sections {
		if result.Sections[i].Name == c2qtypes.SectionService {
			serviceSection = &result.Sections[i]
			break
		}
	}

	for _, d := range serviceSection.Directives {
		if d.Key == "ExecStart" && len(d.Values) > 0 {
			if !strings.Contains(d.Values[0], "--no-cache") {
				t.Error("expected ExecStart with --no-cache")
			}
		}
	}
}

func TestConvertBuild_NoWorkDir(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "ImageTag", Values: []string{"myapp:latest"}},
				},
			},
		},
	}

	result := convertBuild(unit, nil, defaultConfig())

	var serviceSection *c2qtypes.Section
	for i := range result.Sections {
		if result.Sections[i].Name == c2qtypes.SectionService {
			serviceSection = &result.Sections[i]
			break
		}
	}

	for _, d := range serviceSection.Directives {
		if d.Key == "WorkingDirectory" {
			t.Error("should not have WorkingDirectory when not specified")
		}
	}
}

// C2Q-11: convertBuild must handle every directive the mapper emits for
// .build, and use the real context path instead of the hard-coded ".".
func TestConvertBuild_HandlesMapperDirectives(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "SetWorkingDirectory", Values: []string{"/home/user/app"}},
					{Key: "File", Values: []string{"Dockerfile"}},
					{Key: "ImageTag", Values: []string{"proj_app:latest"}},
					{Key: "Target", Values: []string{"builder"}},
					{Key: "Label", Values: []string{"com.example=1"}},
					{Key: "Secret", Values: []string{"id=mysecret,src=mysecret"}},
					{Key: "Pull", Values: []string{"missing"}},
				},
			},
		},
	}

	result := convertBuild(unit, nil, defaultConfig())
	exec := execStartOf(t, result)

	for _, want := range []string{
		"--target=builder",
		"--label=com.example=1",
		"--secret=id=mysecret,src=mysecret",
		"--pull=missing",
		"/home/user/app",
	} {
		if !strings.Contains(exec, want) {
			t.Errorf("ExecStart missing %q: %s", want, exec)
		}
	}
	if strings.HasSuffix(exec, " .") {
		t.Errorf("ExecStart should build the real context path, not '.': %s", exec)
	}
}

// C2Q-11: unknown .build directives are reported as warnings, never
// silently dropped.
func TestConvertBuild_UnknownDirectiveWarns(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "SetWorkingDirectory", Values: []string{"/app"}},
					{Key: "ImageTag", Values: []string{"proj_app:latest"}},
					{Key: "SomeFutureDirective", Values: []string{"x"}},
				},
			},
		},
	}

	_, warnings := ConvertPseudoUnitsDetailed([]c2qtypes.QuadletUnit{unit}, "")
	if len(warnings) == 0 {
		t.Fatal("expected a warning for the unknown directive")
	}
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

// C2Q-11: Network= on a .cq-build has no faithful podman build CLI
// equivalent; it must be reported, not dropped.
func TestConvertBuild_NetworkWarns(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQBuild,
		Name: "app",
		Sections: []c2qtypes.Section{
			{
				Name: c2qtypes.SectionBuild,
				Directives: []c2qtypes.Directive{
					{Key: "SetWorkingDirectory", Values: []string{"/app"}},
					{Key: "ImageTag", Values: []string{"proj_app:latest"}},
					{Key: "Network", Values: []string{"cq-proj-default.network"}},
				},
			},
		},
	}

	result, warnings := ConvertPseudoUnitsDetailed([]c2qtypes.QuadletUnit{unit}, "")
	exec := execStartOf(t, result[0])
	if strings.Contains(exec, "--network") {
		t.Errorf("Network= must not be passed to podman build unfaithfully: %s", exec)
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w.Message, "Network") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a warning for Network=, got %+v", warnings)
	}
}

func execStartOf(t *testing.T, unit c2qtypes.QuadletUnit) string {
	t.Helper()
	for i := range unit.Sections {
		if unit.Sections[i].Name != c2qtypes.SectionService {
			continue
		}
		for _, d := range unit.Sections[i].Directives {
			if d.Key == "ExecStart" && len(d.Values) > 0 {
				return d.Values[0]
			}
		}
	}
	t.Fatal("no ExecStart directive found")
	return ""
}
