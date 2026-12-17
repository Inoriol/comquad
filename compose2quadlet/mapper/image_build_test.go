package mapper

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

// MAP-22: image: myorg/api:1 + build: . — the built image is tagged with
// the explicit image reference and no pull .image unit is emitted.
func TestImageWithBuild(t *testing.T) {
	services := types.Services{
		"api": types.ServiceConfig{Name: "api",
			ContainerSpec: types.ContainerSpec{Image: "myorg/api:1"},
			WorkloadSpec:  types.WorkloadSpec{Build: &types.BuildConfig{Context: "."}}},
	}

	cfg := c2qtypes.DefaultConfig()
	units := Builds(services, cfg)
	if len(units) != 1 {
		t.Fatalf("expected 1 build unit, got %d", len(units))
	}
	tag := ""
	for _, s := range units[0].Sections {
		for _, d := range s.Directives {
			if d.Key == "ImageTag" {
				tag = d.Values[0]
			}
		}
	}
	if tag != "docker.io/myorg/api:1" {
		t.Errorf("ImageTag = %q, want docker.io/myorg/api:1 (svc.Image, normalized)", tag)
	}

	imageUnits := Images(services, cfg)
	if len(imageUnits) != 0 {
		t.Errorf("no .image pull unit expected for build services, got %v", imageUnits)
	}
}
