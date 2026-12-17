package deploy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func setStatePath(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	path := filepath.Join(dir, "comquad", "projects.json")
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func writeUnit(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fakePodmanResources(t *testing.T) {
	t.Helper()
	// discoverResources shells out to podman; stub it via PATH.
	bindir := t.TempDir()
	script := "#!/bin/sh\nexit 0\n"
	for _, name := range []string{"podman"} {
		if err := os.WriteFile(filepath.Join(bindir, name), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	_ = script
	// podman with no output for all queries
	stub := "#!/bin/sh\ncase \"$1\" in\n  ps|network|volume) printf '' ;;\n  *) exit 0 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bindir, "podman"), []byte(stub), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bindir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// INT-2: regenerate must survive a corrupt projects.json by backing it up.
func TestRegenerateState_CorruptStateFile(t *testing.T) {
	statePath := setStatePath(t, "{not valid json")
	defer os.Chmod(filepath.Dir(statePath), 0755)
	fakePodmanResources(t)

	mgr, err := RegenerateState()
	if err != nil {
		t.Fatalf("RegenerateState failed on corrupt state: %v", err)
	}
	if len(mgr.Projects) != 0 {
		t.Errorf("expected empty projects, got %v", mgr.Projects)
	}
	backup, err := os.ReadFile(statePath + ".bak")
	if err != nil {
		t.Fatalf("corrupt state not backed up: %v", err)
	}
	if string(backup) != "{not valid json" {
		t.Errorf("backup content = %q", backup)
	}
}

func TestRegenerateState_NullAndEmptyState(t *testing.T) {
	for _, content := range []string{"", "null"} {
		statePath := setStatePath(t, content)
		fakePodmanResources(t)

		mgr, err := RegenerateState()
		if err != nil {
			t.Fatalf("RegenerateState failed on %q state: %v", content, err)
		}
		if len(mgr.Projects) != 0 {
			t.Errorf("expected empty projects for %q, got %v", content, mgr.Projects)
		}
		// Saving must not panic (nil map guard).
		if err := mgr.RegisterProject(ProjectState{ProjectName: "p"}); err != nil {
			t.Fatalf("RegisterProject failed: %v", err)
		}
		_ = statePath
	}
}

// INT-2: AutoNSRange, SourcePath and timers from the readable previous state
// must survive regeneration.
func TestRegenerateState_CarriesOverFields(t *testing.T) {
	statePath := setStatePath(t, "")
	fakePodmanResources(t)

	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	_ = statePath

	prev := map[string]ProjectState{
		"myapp": {
			ProjectName: "myapp",
			SourcePath:  "/home/user/myapp",
			AutoNSRange: &AutoNSRange{BaseUID: 10000000, Size: 65535, Anchor: "db"},
			Files:       []string{filepath.Join(home, "cq-myapp-web.container")},
		},
	}
	data, _ := json.Marshal(prev)
	if err := os.MkdirAll(filepath.Dir(statePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0600); err != nil {
		t.Fatal(err)
	}

	cfgDir := filepath.Join(home, ".config", "containers", "systemd")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}

	labeled := writeUnit(t, cfgDir, "cq-myapp-web.container",
		"[Container]\nImage=web\nLabel=com.comquad.project=myapp\n")
	pseudo := writeUnit(t, cfgDir, "cq-myapp-secret.cq-secret",
		"[Service]\nType=oneshot\n")

	mgr, err := RegenerateState()
	if err != nil {
		t.Fatalf("RegenerateState: %v", err)
	}

	ps, ok := mgr.GetProject("myapp")
	if !ok {
		t.Fatalf("project myapp not discovered; projects=%v", mgr.Projects)
	}
	if ps.SourcePath != "/home/user/myapp" {
		t.Errorf("SourcePath lost: %q", ps.SourcePath)
	}
	if ps.AutoNSRange == nil || ps.AutoNSRange.BaseUID != 10000000 {
		t.Errorf("AutoNSRange lost: %+v", ps.AutoNSRange)
	}

	found := map[string]bool{}
	for _, f := range ps.Files {
		found[filepath.Base(f)] = true
	}
	if !found[filepath.Base(labeled)] {
		t.Errorf("labeled unit file missing from Files: %v", ps.Files)
	}
	if !found[filepath.Base(pseudo)] {
		t.Errorf("pseudo-quadlet file missing from Files: %v", ps.Files)
	}
}

// Files-only projects (no podman resources) are discovered from unit files.
func TestRegenerateState_FilesOnlyProject(t *testing.T) {
	setStatePath(t, "")
	fakePodmanResources(t)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cfgDir := filepath.Join(home, ".config", "containers", "systemd")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeUnit(t, cfgDir, "cq-orphan-web.container",
		"[Container]\nImage=web\nLabel=com.comquad.project=orphan\n")

	mgr, err := RegenerateState()
	if err != nil {
		t.Fatalf("RegenerateState: %v", err)
	}
	ps, ok := mgr.GetProject("orphan")
	if !ok {
		t.Fatalf("files-only project not discovered; projects=%v", mgr.Projects)
	}
	if len(ps.Files) != 1 {
		t.Errorf("Files = %v", ps.Files)
	}
}

// INT-14: fileToServiceName handles every quadlet extension.
func TestFileToServiceName(t *testing.T) {
	tests := []struct{ base, want string }{
		{"cq-app-web.container", "cq-app-web.service"},
		{"cq-app-web.image", "cq-app-web-image.service"},
		{"cq-app-app.build", "cq-app-app-build.service"},
		{"cq-app-net.network", "cq-app-net-network.service"},
		{"cq-app-data.volume", "cq-app-data-volume.service"},
	}
	for _, tt := range tests {
		if got := fileToServiceName(tt.base); got != tt.want {
			t.Errorf("fileToServiceName(%q) = %q, want %q", tt.base, got, tt.want)
		}
	}
}
