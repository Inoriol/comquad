package main

import (
	"os"
	"path/filepath"
	"strings"
)

// nativeOnlyCommands are commands that must never be rewritten to
// "compose ..." when provider mode comes from the PODMAN_COMPOSE_PROVIDER
// environment variable. A user typing these invoked comquad directly.
var nativeOnlyCommands = map[string]bool{
	"list":       true,
	"view":       true,
	"edit":       true,
	"regenerate": true,
	"check":      true,
	"completion": true,
	"help":       true,
	"compose":    true,
	"--version":  true,
	"--help":     true,
	"-h":         true,
}

// providerByBinaryName reports whether the binary was invoked under a
// docker-compose or podman-compose name (symlink or renamed binary).
func providerByBinaryName(arg0 string) bool {
	base := filepath.Base(arg0)
	binaryName := strings.TrimSuffix(base, filepath.Ext(base))
	return binaryName == "docker-compose" || binaryName == "podman-compose"
}

// providerByEnv reports whether the PODMAN_COMPOSE_PROVIDER environment
// variable selects comquad and the first argument is a compose verb rather
// than a native-only command.
func providerByEnv(firstArg string) bool {
	if os.Getenv("PODMAN_COMPOSE_PROVIDER") != "comquad" {
		return false
	}
	if firstArg == "" {
		return false
	}
	return !nativeOnlyCommands[firstArg]
}

// shouldRewriteToCompose reports whether the given argv (including argv[0])
// must be rewritten to insert the "compose" subcommand.
func shouldRewriteToCompose(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if providerByBinaryName(args[0]) {
		return true
	}
	firstArg := ""
	if len(args) > 1 {
		firstArg = args[1]
	}
	return providerByEnv(firstArg)
}

func isProviderMode() bool {
	return shouldRewriteToCompose(os.Args)
}
