package deploy

import (
	"os"
	"path/filepath"
	"strings"
)

// Labels written into every generated quadlet unit by the transpiler.
const (
	ManagedLabelKey = "com.comquad.managed"
	ProjectLabelKey = "com.comquad.project"
)

// ProjectFromUnitFile reads a quadlet unit file and returns the project name
// from its com.comquad.project label, or "" when the file carries no label.
func ProjectFromUnitFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Label=") {
			continue
		}
		rest := strings.TrimPrefix(line, "Label=")
		for _, value := range strings.Split(rest, " ") {
			if v, ok := strings.CutPrefix(value, ProjectLabelKey+"="); ok {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// OwnedByProject reports whether a unit file belongs to the project (D8).
// Decision order:
//  1. Fast path: the file is listed in the project's state Files.
//  2. Label: the file's com.comquad.project label equals the project.
//  3. Fallback: bare name prefix match, restricted so it excludes any other
//     registered project whose name extends this one ("app" vs "app-db").
func OwnedByProject(state StateStore, path, project string) bool {
	base := filepath.Base(path)

	if state != nil {
		if ps, ok := state.GetProject(project); ok {
			for _, f := range ps.Files {
				if filepath.Base(f) == base {
					return true
				}
			}
		}
	}

	if lp := ProjectFromUnitFile(path); lp != "" {
		return lp == project
	}

	prefix := "cq-" + project + "-"
	if !strings.HasPrefix(base, prefix) {
		return false
	}
	if state != nil {
		for _, p := range state.ListProjects() {
			if p.ProjectName == project {
				continue
			}
			if strings.HasPrefix(p.ProjectName, project+"-") &&
				strings.HasPrefix(base, "cq-"+p.ProjectName+"-") {
				return false
			}
		}
	}
	return true
}
