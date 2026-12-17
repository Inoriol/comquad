package compose2quadlet_test

import (
	"strings"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
	"github.com/Inoriol/comquad/compose2quadlet/serialization"
)

// C2Q-8 / MAP-13 / MAP-31: repeated Transpile runs must produce byte-identical
// output (unit order, directive order, warning order per file).
func TestTranspile_DeterministicOutput(t *testing.T) {
	opts := []c2q.TranspileOption{
		c2q.WithProjectName("myproj"),
	}

	run := func(fixture string) string {
		project := loadProject(t, fixture)
		units, err := c2q.Transpile(project, opts...)
		if err != nil {
			t.Fatalf("%s: %v", fixture, err)
		}
		var sb strings.Builder
		for _, u := range units {
			out, err := serialization.Marshal(u)
			if err != nil {
				t.Fatal(err)
			}
			sb.WriteString(u.Name + "." + string(u.Type) + "\n")
			sb.WriteString(out)
			sb.WriteString("\n")
		}
		return sb.String()
	}

	for _, fixture := range []string{
		"testdata/multi-service.yaml",
		"testdata/edge-cases.yaml",
		"testdata/x-extensions.yaml",
		"testdata/simple-secrets.yaml",
	} {
		fixture := fixture
		t.Run(fixture, func(t *testing.T) {
			first := run(fixture)
			for i := 0; i < 49; i++ {
				if got := run(fixture); got != first {
					t.Fatalf("Transpile output differs on run %d", i+2)
				}
			}
		})
	}
}
