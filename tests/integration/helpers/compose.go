//go:build integration

package helpers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// WriteCompose writes a compose.yaml to a temp directory and returns
// the directory path and the project name declared in the compose file.
// The directory is automatically removed when the test ends.
func WriteCompose(t *testing.T, content string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "compose.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write compose.yaml: %v", err)
	}
	return dir, extractProjectName(content)
}

// extractProjectName parses the project name from a compose file string.
// It reads the top-level "name:" field, falling back to "unknown" if absent.
func extractProjectName(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "name:") {
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "name:"))
			if name != "" {
				return name
			}
		}
	}
	return "unknown"
}

// WriteFile writes an arbitrary file into an existing directory.
// Useful for placing Dockerfiles next to compose.yaml.
func WriteFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", name, err)
	}
}

// --- Reusable compose templates ---

// SimpleCompose returns a minimal single-service compose with a named project.
// The project name is injected so each test gets isolated unit names.
func SimpleCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/nginx:alpine
    ports:
      - "8080:80"
`
}

// MultiServiceCompose returns a two-service compose sharing a network.
func MultiServiceCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/nginx:alpine
    ports:
      - "8081:80"
    depends_on:
      - api
  api:
    image: docker.io/library/alpine:latest
    # PID 1 ignores SIGTERM without a handler, so a plain "sleep infinity"
    # is only stopped by SIGKILL (exit 137), which systemd reports as a
    # failed stop. Install a TERM handler so the service stops cleanly.
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
`
}

// WithVolumeCompose returns a compose with a named volume.
func WithVolumeCompose(project string) string {
	return `name: ` + project + `
services:
  db:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    volumes:
      - dbdata:/data
volumes:
  dbdata:
`
}

// MultiNetworkCompose returns a compose with two services on different
// networks — they should not be able to resolve each other.
func MultiNetworkCompose(project string) string {
	return `name: ` + project + `
services:
  alpha:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    networks:
      - alpha-net
  beta:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    networks:
      - beta-net
networks:
  alpha-net:
  beta-net:
`
}

// FailingCompose returns a compose with a service that will fail to start
// because the command exits immediately with a non-zero code.
func FailingCompose(project string, image string) string {
	return `name: ` + project + `
services:
  failer:
    image: ` + image + `
    command: ["sh", "-c", "exit 1"]
`
}

// SecretEnvCompose returns a compose with an environment-based secret.
func SecretEnvCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    secrets:
      - db_password
secrets:
  db_password:
    environment: DB_PASSWORD
`
}

// SecretFileCompose returns a compose with a file-based secret.
func SecretFileCompose(project, secretPath string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    secrets:
      - api_key
secrets:
  api_key:
    file: ` + secretPath + `
`
}

// SecretMultiCompose returns a compose with multiple services sharing a secret.
func SecretMultiCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    secrets:
      - shared_secret
  api:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    secrets:
      - shared_secret
secrets:
  shared_secret:
    environment: SHARED_SECRET
`
}

// SecretCustomPermsCompose returns a compose with a secret that has custom permissions.
func SecretCustomPermsCompose(project, secretPath string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    secrets:
      - source: custom_secret
        target: /run/secrets/custom_secret
        uid: "1000"
        mode: 0400
secrets:
  custom_secret:
    file: ` + secretPath + `
`
}

// JobCompose returns a compose with a service and a manual job.
func JobCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/nginx:alpine
    ports:
      - "8082:80"
jobs:
  migrate:
    image: docker.io/library/alpine:latest
    command: ["echo", "migration complete"]
    triggers:
      manual: true
`
}

// JobScheduledCompose returns a compose with a scheduled job.
func JobScheduledCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/nginx:alpine
    ports:
      - "8083:80"
jobs:
  cleanup:
    image: docker.io/library/alpine:latest
    command: ["echo", "cleanup done"]
    triggers:
      manual: true
      schedule:
        - cron: "0 3 * * *"
`
}

// ProfilesCompose returns a compose with profile-gated services.
func ProfilesCompose(project string) string {
	return `name: ` + project + `
services:
  web:
    image: docker.io/library/nginx:alpine
    ports:
      - "8084:80"
  debug:
    image: docker.io/library/alpine:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    profiles:
      - debug
  test:
    image: docker.io/library/busybox:latest
    command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
    profiles:
      - test
`
}
