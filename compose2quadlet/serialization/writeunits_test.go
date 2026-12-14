package serialization

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-15: WriteUnits writes valid unit files atomically with a defined mode.
func TestWriteUnits(t *testing.T) {
	dir := t.TempDir()
	units := []c2q.QuadletUnit{
		{
			Type: c2q.UnitContainer,
			Name: "web",
			Sections: []c2q.Section{
				{Name: c2q.SectionContainer, Directives: []c2q.Directive{
					{Key: "Image", Values: []string{"nginx"}},
				}},
			},
		},
		{
			Type: c2q.UnitNetwork,
			Name: "net",
			Sections: []c2q.Section{
				{Name: c2q.SectionNetwork, Directives: []c2q.Directive{
					{Key: "Driver", Values: []string{"bridge"}},
				}},
			},
		},
	}

	if err := WriteUnits(dir, units); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "web.container"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Image=nginx") {
		t.Errorf("unexpected content: %s", data)
	}

	fi, err := os.Stat(filepath.Join(dir, "web.container"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0644 {
		t.Errorf("mode = %o, want 644", mode)
	}
}

func TestWriteUnitsMode_Secret(t *testing.T) {
	dir := t.TempDir()
	units := []c2q.QuadletUnit{{
		Type: c2q.UnitContainer,
		Name: "web",
		Sections: []c2q.Section{
			{Name: c2q.SectionContainer, Directives: []c2q.Directive{{Key: "Image", Values: []string{"nginx"}}}},
		},
	}}
	if err := WriteUnitsMode(dir, units, 0600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, "web.container"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0600 {
		t.Errorf("mode = %o, want 600", mode)
	}
}

func TestWriteUnits_RejectsNewlines(t *testing.T) {
	dir := t.TempDir()
	units := []c2q.QuadletUnit{{
		Type: c2q.UnitContainer,
		Name: "web",
		Sections: []c2q.Section{
			{Name: c2q.SectionContainer, Directives: []c2q.Directive{
				{Key: "Environment", Values: []string{"A=1\nB=2"}},
			}},
		},
	}}
	if err := WriteUnits(dir, units); err == nil {
		t.Fatal("expected newline rejection")
	}
	// No partial file or temp leftover must remain.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("leftover files after failed write: %v", entries)
	}
}
