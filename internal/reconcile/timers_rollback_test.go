package reconcile

import (
	"os"
	"path/filepath"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
)

// INT-3: a job removed from compose leaves its .timer and baseline behind;
// the timer must be reported as removed so Apply deletes it.
func TestCompute_RemovesStaleTimer(t *testing.T) {
	quadletDir := t.TempDir()
	systemdUnitDir := t.TempDir()
	baselineDir := t.TempDir()

	timerName := "cq-myapp-cleanup.timer"
	if err := os.WriteFile(filepath.Join(systemdUnitDir, timerName), []byte("[Timer]\nOnCalendar=daily\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baselineDir, timerName), []byte("[Timer]\nOnCalendar=daily\n"), 0644); err != nil {
		t.Fatal(err)
	}

	units := []c2q.QuadletUnit{
		container("cq-myapp-web", sec("Container", dir("Image", "web.image"))),
	}

	plan, err := Compute(quadletDir, systemdUnitDir, baselineDir, "cq-myapp-", units)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, f := range plan.Files {
		if f.Name == timerName {
			if f.Status != StatusRemoved {
				t.Fatalf("timer status = %v, want StatusRemoved", f.Status)
			}
			if f.TargetPath != filepath.Join(systemdUnitDir, timerName) {
				t.Errorf("timer target path = %s, want systemd unit dir", f.TargetPath)
			}
			if !f.OldTargetExists || !f.OldBaselineExists {
				t.Errorf("timer plan missing rollback info: target=%v baseline=%v", f.OldTargetExists, f.OldBaselineExists)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("stale timer not included in the plan")
	}
}

// INT-4: a removal must be rolled back (restored with its old content and
// baseline) when a later write in the same Apply fails.
func TestApply_RollbackRestoresRemovedFiles(t *testing.T) {
	quadletDir := t.TempDir()
	baselineDir := t.TempDir()

	removedName := "cq-myapp-old.container"
	removedContent := "[Container]\nImage=old.image\n"
	if err := os.WriteFile(filepath.Join(quadletDir, removedName), []byte(removedContent), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baselineDir, removedName), []byte(removedContent), 0644); err != nil {
		t.Fatal(err)
	}

	// A file that will be created after the removal, with an unwritable target:
	// make the quadlet dir read-only AFTER computing the plan so the removal
	// succeeds but the creation fails.
	units := []c2q.QuadletUnit{
		container("cq-myapp-web", sec("Container", dir("Image", "web.image"))),
	}

	plan, err := Compute(quadletDir, quadletDir, baselineDir, "cq-myapp-", units)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(quadletDir, 0555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(quadletDir, 0755) }()

	_, applyErr := Apply(quadletDir, quadletDir, baselineDir, plan)
	if applyErr == nil {
		t.Fatal("expected Apply to fail writing into the read-only directory")
	}

	_ = os.Chmod(quadletDir, 0755)

	// The removed file must be restored with its old content.
	data, err := os.ReadFile(filepath.Join(quadletDir, removedName))
	if err != nil {
		t.Fatalf("removed file not restored: %v", err)
	}
	if string(data) != removedContent {
		t.Errorf("restored content = %q, want %q", data, removedContent)
	}
	if _, err := os.Stat(filepath.Join(baselineDir, removedName)); err != nil {
		t.Errorf("baseline not restored: %v", err)
	}
}

// INT-11: quadlet and baseline files are written 0644 (rootful units under
// /etc must be readable), not 0600 from CreateTemp's default.
func TestWriteFileAtomicModes(t *testing.T) {
	dir := t.TempDir()

	legacy := filepath.Join(dir, "legacy.container")
	if err := writeFileAtomic(legacy, "[Container]\n"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0644 {
		t.Errorf("writeFileAtomic mode = %o, want 644", mode)
	}

	secret := filepath.Join(dir, "secret.env")
	if err := writeFileAtomicMode(secret, "SECRET=1", 0600); err != nil {
		t.Fatal(err)
	}
	fi, err = os.Stat(secret)
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0600 {
		t.Errorf("writeFileAtomicMode mode = %o, want 600", mode)
	}

	// Interrupted runs leave no .comquad-*.tmp files behind.
	tmp := filepath.Join(dir, ".comquad-leftover.tmp")
	if err := os.WriteFile(tmp, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(dir, dir, dir, Plan{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("stale temp file not cleaned: %v", err)
	}
}
