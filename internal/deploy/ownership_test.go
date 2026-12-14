package deploy

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeStore struct {
	projects map[string]ProjectState
}

func (f *fakeStore) GetProject(name string) (ProjectState, bool) {
	p, ok := f.projects[name]
	return p, ok
}
func (f *fakeStore) GetStateFilePath() string             { return "" }
func (f *fakeStore) ListProjects() []ProjectState         { return nil }
func (f *fakeStore) RegisterProject(p ProjectState) error { return nil }
func (f *fakeStore) UnregisterProject(name string) error  { return nil }
func (f *fakeStore) Save() error                          { return nil }

// INT-1: "app" must not claim files of "app-db" via the bare prefix.
func TestOwnedByProject_SiblingProjects(t *testing.T) {
	dir := t.TempDir()

	appFile := filepath.Join(dir, "cq-app-web.container")
	if err := os.WriteFile(appFile, []byte("[Container]\nImage=a\nLabel=com.comquad.project=app\n"), 0644); err != nil {
		t.Fatal(err)
	}
	appDBFile := filepath.Join(dir, "cq-app-db-web.container")
	if err := os.WriteFile(appDBFile, []byte("[Container]\nImage=b\nLabel=com.comquad.project=app-db\n"), 0644); err != nil {
		t.Fatal(err)
	}

	state := &fakeStore{projects: map[string]ProjectState{
		"app": {ProjectName: "app", Files: []string{appFile}},
	}}

	if !OwnedByProject(state, appFile, "app") {
		t.Error("app file should be owned by app")
	}
	if OwnedByProject(state, appDBFile, "app") {
		t.Error("app-db file must not be owned by app")
	}
	if OwnedByProject(state, appFile, "app-db") {
		t.Error("app file must not be owned by app-db")
	}
}

func TestProjectFromUnitFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.container")
	if err := os.WriteFile(p, []byte("[Container]\nImage=a\nLabel=com.comquad.managed=true\nLabel=com.comquad.project=my-proj\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := ProjectFromUnitFile(p); got != "my-proj" {
		t.Errorf("ProjectFromUnitFile = %q, want my-proj", got)
	}

	empty := filepath.Join(dir, "y.timer")
	if err := os.WriteFile(empty, []byte("[Timer]\nOnCalendar=daily\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := ProjectFromUnitFile(empty); got != "" {
		t.Errorf("ProjectFromUnitFile(timer) = %q, want empty", got)
	}
}

func TestProjectFromUnitFile_NilState(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cq-app-web.container")
	if err := os.WriteFile(p, []byte("[Container]\nImage=a\nLabel=com.comquad.project=app\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if !OwnedByProject(nil, p, "app") {
		t.Error("label match should work without state")
	}
	if OwnedByProject(nil, p, "app-db") {
		t.Error("label mismatch should not be owned")
	}
}
