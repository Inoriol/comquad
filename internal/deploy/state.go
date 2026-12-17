package deploy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
)

// ResourceInfo tracks Podman resources for a managed project
type ResourceInfo struct {
	Containers []string `json:"containers"`
	Networks   []string `json:"networks"`
	Volumes    []string `json:"volumes"`
	Images     []string `json:"images"`
	Builds     []string `json:"builds"`
	Secrets    []string `json:"secrets"`
	Timers     []string `json:"timers"`
}

// AutoNSRange tracks the UID range allocated for a project's AutoNS namespace
type AutoNSRange struct {
	BaseUID int    `json:"base_uid"`
	Size    int    `json:"size"`
	Anchor  string `json:"anchor"`
}

// ProjectState represents the state of a single managed project
type ProjectState struct {
	ProjectName string        `json:"project_name"`
	SourcePath  string        `json:"source_path"`
	Files       []string      `json:"files"`
	Jobs        []string      `json:"jobs,omitempty"`
	Resources   *ResourceInfo `json:"resources,omitempty"`
	AutoNSRange *AutoNSRange  `json:"autons_range,omitempty"`
}

// StateManager manages the persistence of project states in a JSON file
type StateManager struct {
	mu            sync.Mutex
	StateFilePath string
	Projects      map[string]ProjectState
}

// NewStateManager initializes a new state manager with a default path
func NewStateManager() (*StateManager, error) {
	statePath, err := stateFilePath()
	if err != nil {
		return nil, err
	}

	sm := &StateManager{
		StateFilePath: statePath,
		Projects:      make(map[string]ProjectState),
	}

	// Load existing state if it exists
	if err := sm.load(); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	sm.normalizeProjects()

	return sm, nil
}

// normalizeProjects guards against a JSON `null` state file, which leaves
// the Projects map nil and would panic on the next write.
func (sm *StateManager) normalizeProjects() {
	if sm.Projects == nil {
		sm.Projects = make(map[string]ProjectState)
	}
}

// stateFilePath resolves the projects.json path from XDG_STATE_HOME.
// Relative XDG values are ignored per the XDG Base Directory Specification.
func stateFilePath() (string, error) {
	stateDir := os.Getenv("XDG_STATE_HOME")
	if stateDir == "" || !filepath.IsAbs(stateDir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		stateDir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(stateDir, "comquad", "projects.json"), nil
}

func (sm *StateManager) load() error {
	data, err := os.ReadFile(sm.StateFilePath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &sm.Projects); err != nil {
		return err
	}
	sm.normalizeProjects()
	return nil
}

// withLock runs fn while holding an exclusive flock on a lock file next to
// the state file, and re-reads the state from disk first so the
// load-modify-save cycle is atomic across processes (INT-5).
func (sm *StateManager) withLock(fn func() error) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(sm.StateFilePath), 0700); err != nil {
		return err
	}

	lockPath := sm.StateFilePath + ".lock"
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN) }()

	// Re-read: another process may have modified the file since this
	// manager was created.
	sm.Projects = make(map[string]ProjectState)
	if err := sm.load(); err != nil && !os.IsNotExist(err) {
		return err
	}

	if err := fn(); err != nil {
		return err
	}
	return sm.save()
}

func (sm *StateManager) Save() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.save()
}

func (sm *StateManager) save() error {
	dir := filepath.Dir(sm.StateFilePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(sm.Projects, "", "  ")
	if err != nil {
		return err
	}

	// Write atomically: write to a temp file in the same directory, then rename.
	// This prevents a corrupted state file if the process is killed mid-write.
	tmp, err := os.CreateTemp(dir, ".projects-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}

	if err := os.Rename(tmpName, sm.StateFilePath); err != nil {
		os.Remove(tmpName)
		return err
	}

	return nil
}

func (sm *StateManager) RegisterProject(project ProjectState) error {
	return sm.withLock(func() error {
		sm.Projects[project.ProjectName] = project
		return nil
	})
}

func (sm *StateManager) UnregisterProject(projectName string) error {
	return sm.withLock(func() error {
		delete(sm.Projects, projectName)
		return nil
	})
}

// GetProject returns the state for the named project and whether it exists.
// This satisfies the StateStore interface without exposing the raw Projects map.
func (sm *StateManager) GetProject(name string) (ProjectState, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	p, ok := sm.Projects[name]
	return p, ok
}

// GetStateFilePath returns the path of the state file on disk.
func (sm *StateManager) GetStateFilePath() string {
	return sm.StateFilePath
}

func (sm *StateManager) ListProjects() []ProjectState {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	projects := make([]ProjectState, 0, len(sm.Projects))
	for _, p := range sm.Projects {
		projects = append(projects, p)
	}
	sort.Slice(projects, func(i, j int) bool {
		return projects[i].ProjectName < projects[j].ProjectName
	})
	return projects
}

// SetProject directly sets a project in the state without saving.
// This is used by RegenerateState to batch-populate the map before a single Save.
func (sm *StateManager) SetProject(name string, state ProjectState) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.Projects[name] = state
}
