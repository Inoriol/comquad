package compose2quadlet_test

import (
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
)

// C2Q-9: two different project names must produce different network/volume
// names, so -p a and -p b in one directory don't share podman resources.
func TestTranspileFile_ProjectNameNamesResources(t *testing.T) {
	load := func(projectName string) map[string]string {
		opts := []c2q.TranspileOption{
			c2q.WithProjectName(projectName),
			c2q.WithoutPrefix(), c2q.WithoutDefaultNetwork(), c2q.WithoutSELinux(),
			c2q.WithoutNetworkAliases(), c2q.WithoutInstallSection(),
		}
		units, err := c2q.TranspileFile("testdata/top-level.yaml", opts...)
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[string]string)
		for _, u := range units {
			if u.Type != "network" && u.Type != "volume" {
				continue
			}
			for _, s := range u.Sections {
				for _, d := range s.Directives {
					if d.Key == "NetworkName" || d.Key == "VolumeName" {
						out[d.Key] = d.Values[0]
					}
				}
			}
		}
		return out
	}

	a := load("alpha")
	b := load("beta")
	if len(a) == 0 {
		t.Fatal("fixture produced no network/volume units; test is meaningless")
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			t.Fatalf("project beta missing %s", k)
		}
		if va == vb {
			t.Errorf("%s identical for both projects: %q", k, va)
		}
	}
}
