package deploy

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
)

// TargetDirResolver determines the correct Systemd directory based on UID
type TargetDirResolver struct{}

// NewTargetDirResolver creates a new resolver
func NewTargetDirResolver() *TargetDirResolver {
	return &TargetDirResolver{}
}

// isRootUID is the single UID source for rootful/rootless decisions (INT-18).
func isRootUID() bool {
	return os.Getuid() == 0
}

// GetSystemdPath returns either /etc/containers/systemd or $XDG_CONFIG_HOME/containers/systemd
// (default: ~/.config/containers/systemd)
func (r *TargetDirResolver) GetSystemdPath() (string, error) {
	if isRootUID() {
		return "/etc/containers/systemd", nil
	}

	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" || !filepath.IsAbs(configDir) {
		configDir = defaultUserConfigDir()
	}
	return filepath.Join(configDir, "containers", "systemd"), nil
}

// GetSystemdUnitPath returns the systemd unit directory where .timer files should be placed.
// For root: /etc/systemd/system
// For non-root: $XDG_CONFIG_HOME/systemd/user (default: ~/.config/systemd/user)
func (r *TargetDirResolver) GetSystemdUnitPath() (string, error) {
	if isRootUID() {
		return "/etc/systemd/system", nil
	}

	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" || !filepath.IsAbs(configDir) {
		configDir = defaultUserConfigDir()
	}
	return filepath.Join(configDir, "systemd", "user"), nil
}

// defaultUserConfigDir resolves ~/.config, preferring the passwd home over
// $HOME so root with a preserved HOME does not touch the invoking user's files.
func defaultUserConfigDir() string {
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		return filepath.Join(u.HomeDir, ".config")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config")
	}
	return ".config"
}

// Minimum podman version policy (D7): 4.4 with the pseudo-quadlet fallback
// (.cq-image for 4.4–4.7, .cq-build for 4.4–5.1).
const (
	MinPodmanMajor = 4
	MinPodmanMinor = 4
)

// ValidatePodmanVersion checks that podman meets the minimum required version.
// Returns nil if the version is sufficient, or an error describing the shortfall.
func ValidatePodmanVersion() error {
	v, err := DetectPodmanVersion()
	if err != nil {
		return err
	}
	return ValidatePodmanVersionValue(v)
}

func ValidatePodmanVersionValue(v c2q.Version) error {
	if !v.AtLeast(MinPodmanMajor, MinPodmanMinor) {
		return fmt.Errorf("podman %d.%d detected — comquad requires %d.%d+ (older versions have no pseudo-quadlet fallback)", v.Major, v.Minor, MinPodmanMajor, MinPodmanMinor)
	}
	return nil
}

// DetectPodmanVersion returns the installed podman version, parsed into a
// compose2quadlet.Version. The result is used to gate generated quadlet
// directives on features the installed podman actually supports.
// The command is a package variable so tests can stub it.
var detectPodmanVersionCmd = func() ([]byte, error) {
	return exec.Command("podman", "version", "--format", "{{.Version}}").Output()
}

func DetectPodmanVersion() (c2q.Version, error) {
	out, err := detectPodmanVersionCmd()
	if err != nil {
		return c2q.Version{}, fmt.Errorf("failed to detect podman version: %w", err)
	}
	return c2q.ParseVersion(strings.TrimSpace(string(out)))
}

// StateFileExists returns true if the comquad state file already exists on disk.
func StateFileExists() bool {
	statePath, err := stateFilePath()
	if err != nil {
		return false
	}
	_, err = os.Stat(statePath)
	return err == nil
}

// ResolveRuntimeSecretsDir returns the XDG-compliant runtime secrets directory.
// Rootless: $XDG_RUNTIME_DIR/comquad/secrets (default: /run/user/<uid>/comquad/secrets)
// Rootful: /run/comquad/secrets
func ResolveRuntimeSecretsDir() (string, error) {
	if isRootUID() {
		return "/run/comquad/secrets", nil
	}

	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" || !filepath.IsAbs(runtimeDir) {
		runtimeDir = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	return filepath.Join(runtimeDir, "comquad", "secrets"), nil
}
