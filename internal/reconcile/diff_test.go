package reconcile

import (
	"fmt"
	"strings"
	"testing"
)

func TestUnifiedDiff_ModifyLine(t *testing.T) {
	old := "[Container]\nImage=web.image\n"
	new := "[Container]\nImage=web-v2.image\n"
	got := unifiedDiff("cq-app-web.container", old, new)
	if !strings.Contains(got, "--- a/cq-app-web.container") {
		t.Errorf("missing old header: %q", got)
	}
	if !strings.Contains(got, "+++ b/cq-app-web.container") {
		t.Errorf("missing new header: %q", got)
	}
	if !strings.Contains(got, "-Image=web.image") || !strings.Contains(got, "+Image=web-v2.image") {
		t.Errorf("missing changed lines: %q", got)
	}
}

func TestUnifiedDiff_Created(t *testing.T) {
	got := unifiedDiff("cq-app-web.container", "", "[Container]\nImage=web.image\n")
	if !strings.Contains(got, "--- /dev/null") {
		t.Errorf("expected /dev/null old header: %q", got)
	}
	if !strings.Contains(got, "+Image=web.image") {
		t.Errorf("expected added line: %q", got)
	}
	if strings.Contains(got, "-") && !strings.Contains(got, "+++") {
		t.Errorf("unexpected removal in created diff: %q", got)
	}
}

func TestUnifiedDiff_Removed(t *testing.T) {
	got := unifiedDiff("cq-app-db.container", "[Container]\nImage=db.image\n", "")
	if !strings.Contains(got, "+++ /dev/null") {
		t.Errorf("expected /dev/null new header: %q", got)
	}
	if !strings.Contains(got, "-Image=db.image") {
		t.Errorf("expected removed line: %q", got)
	}
}

func TestUnifiedDiff_NoChange(t *testing.T) {
	got := unifiedDiff("cq-app-web.container", "[Container]\nImage=web.image\n", "[Container]\nImage=web.image\n")
	if got != "" {
		t.Errorf("expected empty diff, got %q", got)
	}
}

func TestUnifiedDiff_TrailingNewlineInsensitive(t *testing.T) {
	got := unifiedDiff("x", "a\nb\n", "a\nb")
	if got != "" {
		t.Errorf("trailing newline should not produce diff, got %q", got)
	}
}

// INT-20: pure-insertion hunks use the standard -0,0 form.
func TestUnifiedDiff_CreatedHunkHeader(t *testing.T) {
	got := unifiedDiff("cq-app-web.container", "", "[Container]\nImage=web.image\n")
	if !strings.Contains(got, "@@ -0,0 +1,2 @@") {
		t.Errorf("expected standard insertion header '@@ -0,0 +1,2 @@', got %q", got)
	}
}

// INT-20: pure-deletion hunks use the standard +0,0 form.
func TestUnifiedDiff_RemovedHunkHeader(t *testing.T) {
	got := unifiedDiff("cq-app-db.container", "[Container]\nImage=db.image\n", "")
	if !strings.Contains(got, "@@ -1,2 +0,0 @@") {
		t.Errorf("expected standard deletion header '@@ -1,2 +0,0 @@', got %q", got)
	}
}

// INT-20: a side that does not end with a newline gets the standard
// "\ No newline at end of file" marker after its last rendered line.
func TestUnifiedDiff_NoNewlineMarker(t *testing.T) {
	got := unifiedDiff("x", "a\nb\n", "a\nc")
	if !strings.Contains(got, "+c\n\\ No newline at end of file\n") {
		t.Errorf("expected no-newline marker after the new side, got %q", got)
	}
	if !strings.Contains(got, "\\ No newline at end of file") {
		t.Error("marker missing entirely")
	}
}

func TestUnifiedDiff_NoNewlineMarkerOldSide(t *testing.T) {
	got := unifiedDiff("x", "a\nb", "a\nb\n")
	if got != "" {
		t.Errorf("expected empty diff, got %q", got)
	}

	got = unifiedDiff("x", "a\nb", "a\nc\n")
	if !strings.Contains(got, "-b\n\\ No newline at end of file\n") {
		t.Errorf("expected no-newline marker after the old side, got %q", got)
	}
}

// INT-20: the diff must not build an O(n*m) DP table on large inputs. The
// common prefix/suffix is trimmed first and oversized middles degrade to a
// replacement hunk instead of exhausting memory. Sized so that even the
// untrimmed table stays survivable (~2000x2000 ints = 32 MB); the
// full-scale reproduction of the old behavior OOMs and was verified
// destructively, so this test only guards the fixed behavior.
func TestUnifiedDiff_LargeInputBounded(t *testing.T) {
	var oldB, newB strings.Builder
	const n = 2000
	for i := 0; i < n; i++ {
		fmt.Fprintf(&oldB, "line %d\n", i)
		if i == n/2 {
			fmt.Fprintf(&newB, "CHANGED\n")
		} else {
			fmt.Fprintf(&newB, "line %d\n", i)
		}
	}
	got := unifiedDiff("big", oldB.String(), newB.String())
	if !strings.Contains(got, "-line 1000") || !strings.Contains(got, "+CHANGED") {
		t.Errorf("expected replacement hunk for the changed line, got %d bytes", len(got))
	}
	if strings.Count(got, "\n") > 100 {
		t.Errorf("diff should be a bounded hunk, got %d lines", strings.Count(got, "\n"))
	}
}

func TestPlan_HasChanges(t *testing.T) {
	empty := Plan{}
	if empty.HasChanges() {
		t.Error("empty plan should have no changes")
	}
	changed := Plan{Files: []FilePlan{{Status: StatusChanged}}}
	if !changed.HasChanges() {
		t.Error("changed plan should report changes")
	}
	removed := Plan{Files: []FilePlan{{Status: StatusRemoved}}}
	if !removed.HasChanges() {
		t.Error("removed plan should report changes")
	}
	unchanged := Plan{Files: []FilePlan{{Status: StatusUnchanged}}}
	if unchanged.HasChanges() {
		t.Error("unchanged plan should report no changes")
	}
}
