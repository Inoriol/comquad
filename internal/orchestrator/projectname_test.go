package orchestrator

import (
	"os"
	"path/filepath"
	"testing"
)

// CLI-15: cwd basenames with dots or spaces are sanitized like
// docker-compose, not rejected.
func TestSanitizeProjectName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"myapp", "myapp"},
		{"my.app", "my-app"},
		{"My App", "my-app"},
		{"my_app", "my_app"},
		{"my-app", "my-app"},
		{"UPPER", "upper"},
		{"a..b", "a--b"},
		{"  ", ""},
	}
	for _, tt := range tests {
		if got := sanitizeProjectName(tt.in); got != tt.want {
			t.Errorf("sanitizeProjectName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestNewOrchestrator_SanitizesCwdName(t *testing.T) {
	dir := t.TempDir()
	dir = filepath.Join(dir, "my.app")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWd)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	o, err := NewOrchestrator("")
	if err != nil {
		t.Fatalf("NewOrchestrator in %q failed: %v", dir, err)
	}
	if o.ProjectName() != "my-app" {
		t.Errorf("project name = %q, want my-app", o.ProjectName())
	}
}

func TestNewOrchestrator_ExplicitNameStrict(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	defer os.Chdir(oldWd)
	os.Chdir(dir)

	if _, err := NewOrchestrator("bad name"); err == nil {
		t.Error("explicit invalid name must still be rejected")
	}
	if _, err := NewOrchestrator("good-name"); err != nil {
		t.Errorf("explicit valid name rejected: %v", err)
	}
}

func TestNewInspectionOrchestrator_NoValidation(t *testing.T) {
	dir := t.TempDir()
	dir = filepath.Join(dir, "my.app")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	oldWd, _ := os.Getwd()
	defer os.Chdir(oldWd)
	os.Chdir(dir)

	if _, err := NewInspectionOrchestrator(""); err != nil {
		t.Errorf("inspection orchestrator must not fail on odd directory names: %v", err)
	}
}
