package orchestrator

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ExitError propagates the exit code of a container command (CLI-13) so
// main can exit with the same code the command produced.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("command exited with code %d", e.Code)
}

// Exec runs a command inside a single running container via podman exec.
func (o *Orchestrator) Exec(service string, user string, tty bool, command []string) error {
	if len(command) == 0 {
		return fmt.Errorf("exec requires a command to run")
	}

	_, state, err := o.ensureProjectDeployed()
	if err != nil {
		return err
	}

	// Resolve service to container quadlet files
	var matches []string
	if service != "" {
		matches = MatchAllContainers(o.projectName, state, service)
		if len(matches) == 0 {
			if MatchQuadletResource(o.projectName, state, service) != "" {
				return fmt.Errorf("cannot exec into non-container unit '%s'", service)
			}
			return fmt.Errorf("no containers found matching '%s' for project '%s'", service, o.projectName)
		}
	} else {
		for _, f := range state.Files {
			if strings.HasSuffix(f, ".container") {
				matches = append(matches, f)
			}
		}
	}

	if len(matches) == 0 {
		return fmt.Errorf("no containers found for project '%s'", o.projectName)
	}

	if len(matches) > 1 {
		names := make([]string, 0, len(matches))
		for _, f := range matches {
			base := strings.TrimSuffix(filepath.Base(f), ".container")
			names = append(names, strings.TrimPrefix(base, "cq-"))
		}
		return fmt.Errorf("ambiguous service '%s', matched multiple containers: %s. Please specify a single container", service, strings.Join(names, ", "))
	}

	// Prefer an explicit ContainerName=, falling back to the generated filename.
	containerName := readContainerName(matches[0])
	if containerName == "" {
		base := strings.TrimSuffix(filepath.Base(matches[0]), ".container")
		containerName = strings.TrimPrefix(base, "cq-")
	}

	if _, err := exec.LookPath("podman"); err != nil {
		return fmt.Errorf("podman not found in PATH: %w", err)
	}

	// Build podman exec command
	cmdArgs := []string{"exec", "-i"}
	if tty {
		cmdArgs = append(cmdArgs, "-t")
	}
	if user != "" {
		cmdArgs = append(cmdArgs, "-u", user)
	}
	cmdArgs = append(cmdArgs, containerName)
	cmdArgs = append(cmdArgs, command...)

	cmd := exec.Command("podman", cmdArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	fmt.Fprintf(os.Stderr, "Executing in container '%s': podman exec %s\n", containerName, strings.Join(cmdArgs[2:], " "))

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return &ExitError{Code: exitErr.ExitCode()}
		}
		return err
	}
	return nil
}
