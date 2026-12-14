package main

import (
	"os"
	"testing"
)

// TestShouldRewriteToCompose covers the D5 provider-mode contract.
func TestShouldRewriteToCompose(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want bool
	}{
		{name: "docker-compose up", args: []string{"docker-compose", "up"}, want: true},
		{name: "podman-compose logs -f", args: []string{"podman-compose", "logs", "-f"}, want: true},
		{name: "docker-compose symlink with args", args: []string{"/usr/local/bin/docker-compose", "up", "-d"}, want: true},
		{name: "env set + comquad up (rewritten)", args: []string{"comquad", "up", "-d"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: true},
		{name: "env set + comquad logs (rewritten)", args: []string{"comquad", "logs", "-f"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: true},
		{name: "env set + comquad list (not rewritten)", args: []string{"comquad", "list"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad view (not rewritten)", args: []string{"comquad", "view"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad edit (not rewritten)", args: []string{"comquad", "edit"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad regenerate (not rewritten)", args: []string{"comquad", "regenerate", "--force"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad check (not rewritten)", args: []string{"comquad", "check"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad completion (not rewritten)", args: []string{"comquad", "completion", "bash"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad --version (not rewritten)", args: []string{"comquad", "--version"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad --help (not rewritten)", args: []string{"comquad", "--help"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env set + comquad compose up (not rewritten)", args: []string{"comquad", "compose", "up"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
		{name: "env unset + comquad up (not rewritten)", args: []string{"comquad", "up"}, want: false},
		{name: "env other provider + comquad up (not rewritten)", args: []string{"comquad", "up"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "docker-compose"}, want: false},
		{name: "env set + comquad no args", args: []string{"comquad"}, env: map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := shouldRewriteToCompose(tt.args); got != tt.want {
				t.Errorf("shouldRewriteToCompose(%v) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

// TestProviderByBinaryName tests the argv[0] detection directly.
func TestProviderByBinaryName(t *testing.T) {
	tests := []struct {
		arg0 string
		want bool
	}{
		{"docker-compose", true},
		{"podman-compose", true},
		{"/usr/local/bin/docker-compose", true},
		{"/home/user/.local/bin/podman-compose", true},
		{"comquad", false},
		{"/usr/local/bin/comquad", false},
	}
	for _, tt := range tests {
		t.Run(tt.arg0, func(t *testing.T) {
			if got := providerByBinaryName(tt.arg0); got != tt.want {
				t.Errorf("providerByBinaryName(%q) = %v, want %v", tt.arg0, got, tt.want)
			}
		})
	}
}

// TestIsProviderModeLegacy keeps the original os.Args-based table green.
func TestIsProviderModeLegacy(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		env      map[string]string
		expected bool
	}{
		{
			name:     "docker-compose",
			args:     []string{"docker-compose", "up", "-d"},
			expected: true,
		},
		{
			name:     "podman-compose",
			args:     []string{"podman-compose", "up", "-d"},
			expected: true,
		},
		{
			name:     "docker-compose with flags",
			args:     []string{"docker-compose", "-f", "compose.yaml", "up", "-d"},
			expected: true,
		},
		{
			name:     "docker-compose no args",
			args:     []string{"docker-compose"},
			expected: true,
		},
		{
			name:     "docker-compose with full path",
			args:     []string{"/usr/local/bin/docker-compose", "up", "-d"},
			expected: true,
		},
		{
			name:     "podman-compose with full path",
			args:     []string{"/home/user/.local/bin/podman-compose", "ps"},
			expected: true,
		},
		{
			name:     "PODMAN_COMPOSE_PROVIDER=comquad",
			args:     []string{"comquad", "up", "-d"},
			env:      map[string]string{"PODMAN_COMPOSE_PROVIDER": "comquad"},
			expected: true,
		},
		{
			name:     "comquad compose subcommand",
			args:     []string{"comquad", "compose", "up", "-d"},
			expected: false,
		},
		{
			name:     "comquad compose down",
			args:     []string{"comquad", "compose", "down"},
			expected: false,
		},
		{
			name:     "comquad compose ps",
			args:     []string{"comquad", "compose", "ps"},
			expected: false,
		},
		{
			name:     "comquad up",
			args:     []string{"comquad", "up"},
			expected: false,
		},
		{
			name:     "comquad down",
			args:     []string{"comquad", "down"},
			expected: false,
		},
		{
			name:     "comquad ps",
			args:     []string{"comquad", "ps"},
			expected: false,
		},
		{
			name:     "comquad logs",
			args:     []string{"comquad", "logs"},
			expected: false,
		},
		{
			name:     "comquad start",
			args:     []string{"comquad", "start"},
			expected: false,
		},
		{
			name:     "comquad stop",
			args:     []string{"comquad", "stop"},
			expected: false,
		},
		{
			name:     "comquad restart",
			args:     []string{"comquad", "restart"},
			expected: false,
		},
		{
			name:     "comquad exec",
			args:     []string{"comquad", "exec", "web", "ls"},
			expected: false,
		},
		{
			name:     "comquad build",
			args:     []string{"comquad", "build"},
			expected: false,
		},
		{
			name:     "comquad pull",
			args:     []string{"comquad", "pull"},
			expected: false,
		},
		{
			name:     "comquad list",
			args:     []string{"comquad", "list"},
			expected: false,
		},
		{
			name:     "comquad check",
			args:     []string{"comquad", "check"},
			expected: false,
		},
		{
			name:     "comquad no args",
			args:     []string{"comquad"},
			expected: false,
		},
		{
			name:     "comquad help flag",
			args:     []string{"comquad", "--help"},
			expected: false,
		},
		{
			name:     "comquad with flags before command",
			args:     []string{"comquad", "-f", "compose.yaml", "up", "-d"},
			expected: false,
		},
		{
			name:     "comquad with project name flag",
			args:     []string{"comquad", "-p", "myproject", "up", "-d"},
			expected: false,
		},
		{
			name:     "PODMAN_COMPOSE_PROVIDER not comquad",
			args:     []string{"comquad", "up", "-d"},
			env:      map[string]string{"PODMAN_COMPOSE_PROVIDER": "docker-compose"},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origArgs := os.Args
			origEnv := make(map[string]string)
			defer func() {
				os.Args = origArgs
				for k, v := range origEnv {
					os.Setenv(k, v)
				}
			}()

			for k, v := range tt.env {
				origEnv[k] = os.Getenv(k)
				os.Setenv(k, v)
			}

			os.Args = tt.args
			if got := isProviderMode(); got != tt.expected {
				t.Errorf("isProviderMode() = %v, want %v", got, tt.expected)
			}
		})
	}
}
