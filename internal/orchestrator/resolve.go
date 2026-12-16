package orchestrator

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Inoriol/comquad/internal/deploy"
)

// readContainerName reads the ContainerName= value from a .container quadlet file.
// Returns empty string if not found or if the file cannot be read.
func readContainerName(filePath string) string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ContainerName=") {
			return strings.TrimPrefix(line, "ContainerName=")
		}
	}
	return ""
}

// readImageValue returns the Image= directive of a .container unit. A
// reference to a companion `.image` unit has its suffix stripped so the
// value reads like the plain image reference podman would report.
func readImageValue(filePath string) string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Image=") {
			return strings.TrimSuffix(strings.TrimPrefix(line, "Image="), ".image")
		}
	}
	return ""
}

// matchAllContainers returns all container quadlet files from state that match arg.
// Six patterns are tried in order: exact base name, name without extension,
// name without .service suffix, short name (strip cq-<project>- prefix),
// internal Podman name (strip cq- prefix), ContainerName= directive in the unit file.
func matchAllContainers(projectName string, state deploy.ProjectState, arg string) []string {
	servicePrefix := "cq-" + projectName + "-"
	var matches []string

	for _, f := range state.Files {
		if !strings.HasSuffix(f, ".container") {
			continue
		}
		base := filepath.Base(f)
		nameWithoutExt := strings.TrimSuffix(base, ".container")

		if base == arg ||
			nameWithoutExt == arg ||
			strings.TrimSuffix(arg, ".service") == nameWithoutExt ||
			strings.TrimPrefix(nameWithoutExt, servicePrefix) == arg ||
			strings.TrimPrefix(nameWithoutExt, "cq-") == arg {
			matches = append(matches, f)
			continue
		}

		// Sixth pattern: ContainerName= directive in the unit file
		if cn := readContainerName(f); cn == arg {
			matches = append(matches, f)
		}
	}
	return matches
}

// MatchFirstContainer finds the first container quadlet file matching arg.
// Six patterns are tried: exact base name, name without extension,
// name without .service suffix, short name (strip cq-<project>- prefix),
// internal Podman name (strip cq- prefix), ContainerName= directive.
func MatchFirstContainer(projectName string, state deploy.ProjectState, arg string) string {
	matches := matchAllContainers(projectName, state, arg)
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

// MatchAllContainers finds all container quadlet files matching arg.
// Uses the same six matching patterns as MatchFirstContainer but returns
// all matches instead of just the first.
func MatchAllContainers(projectName string, state deploy.ProjectState, arg string) []string {
	return matchAllContainers(projectName, state, arg)
}

// quadletResourceSuffixes lists all non-container quadlet file extensions handled by comquad.
var quadletResourceSuffixes = []string{".network", ".volume", ".image", ".build", ".cq-secret", ".cq-image", ".cq-build", ".timer"}

// MatchQuadletResource finds a network, volume, image, or build quadlet file matching the given arg.
func MatchQuadletResource(projectName string, state deploy.ProjectState, arg string) string {
	servicePrefix := "cq-" + projectName + "-"

	for _, f := range state.Files {
		base := filepath.Base(f)

		var nameWithoutExt, serviceSuffix string
		matched := false
		for _, ext := range quadletResourceSuffixes {
			if strings.HasSuffix(base, ext) {
				nameWithoutExt = strings.TrimSuffix(base, ext)
				serviceSuffix = ext
				matched = true
				break
			}
		}
		if !matched {
			continue
		}

		serviceType := strings.TrimPrefix(serviceSuffix, ".")
		serviceUnitName := nameWithoutExt + "-" + serviceType + ".service"
		shortName := strings.TrimPrefix(nameWithoutExt, servicePrefix)

		if base == arg ||
			serviceUnitName == arg ||
			strings.TrimSuffix(arg, ".service") == nameWithoutExt+"-"+serviceType ||
			shortName == arg ||
			shortName+serviceSuffix == arg {
			return f
		}
	}
	return ""
}
