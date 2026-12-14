package reconcile

import (
	"os"
	"path/filepath"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
)

// INT-1: with projects "app" and "app-db" deployed, Compute for "app" must
// not mark "cq-app-db-*" units as stale/removable. The ownership predicate
// (D8) decides removal.
func TestComputeOwned_DoesNotTouchSiblingProjectFiles(t *testing.T) {
	quadletDir := t.TempDir()
	baselineDir := t.TempDir()

	siblingContent := "[Container]\nImage=other.image\nLabel=com.comquad.project=app-db\n"
	sibling := "cq-app-db-web.container"
	if err := os.WriteFile(filepath.Join(quadletDir, sibling), []byte(siblingContent), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baselineDir, sibling), []byte(siblingContent), 0644); err != nil {
		t.Fatal(err)
	}

	units := []c2q.QuadletUnit{
		container("cq-app-web", sec("Container", dir("Image", "web.image"))),
	}

	owned := func(name string) bool {
		return name != sibling // app-db files belong to the other project
	}

	plan, err := ComputeOwned(quadletDir, quadletDir, baselineDir, "cq-app-", units, owned)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range plan.Files {
		if f.Name == sibling && f.Status == StatusRemoved {
			t.Fatalf("sibling project file %s marked as removed", sibling)
		}
	}
}

// With no ownership predicate, the bare prefix match applies (legacy behavior).
func TestCompute_PrefixFallbackStillRemoves(t *testing.T) {
	quadletDir := t.TempDir()
	baselineDir := t.TempDir()

	sibling := "cq-app-db-web.container"
	if err := os.WriteFile(filepath.Join(quadletDir, sibling), []byte("[Container]\nImage=x\n"), 0644); err != nil {
		t.Fatal(err)
	}

	units := []c2q.QuadletUnit{
		container("cq-app-web", sec("Container", dir("Image", "web.image"))),
	}

	plan, err := Compute(quadletDir, quadletDir, baselineDir, "cq-app-", units)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, f := range plan.Files {
		if f.Name == sibling && f.Status == StatusRemoved {
			found = true
		}
	}
	if !found {
		t.Fatal("expected prefix fallback to still mark the sibling as removed")
	}
}
