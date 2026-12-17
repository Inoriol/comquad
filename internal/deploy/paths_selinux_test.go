package deploy

import (
	"path/filepath"
	"testing"
)

// INT-18: relative XDG values are ignored per the XDG Base Directory Spec.
func TestStateFilePath_IgnoresRelativeXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_STATE_HOME", "relative/path")

	got, err := stateFilePath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, ".local", "state", "comquad", "projects.json")
	if got != want {
		t.Errorf("stateFilePath = %q, want %q", got, want)
	}
}

func TestStateFilePath_UsesXDGStateHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	got, err := stateFilePath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "comquad", "projects.json")
	if got != want {
		t.Errorf("stateFilePath = %q, want %q", got, want)
	}
}

// INT-17: the SELinux cache can be reset for testing.
func TestResetSELinuxCache(t *testing.T) {
	resetSELinuxCache()
	defer resetSELinuxCache()

	// Whatever the host reports, the reset must not panic and the second
	// call must be consistent with the first.
	a := IsSELinuxEnabled()
	resetSELinuxCache()
	b := IsSELinuxEnabled()
	if a != b {
		t.Errorf("SELinux detection unstable after reset: %v vs %v", a, b)
	}
}
