package orchestrator

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Inoriol/comquad/internal/deploy"
)

// CLI-22: containers with a custom container_name still map to their unit.
func TestPs_CustomContainerNameMapsToUnit(t *testing.T) {
	dir := t.TempDir()
	webFile := filepath.Join(dir, "cq-myapp-web.container")
	writeFile(t, webFile, "[Container]\nImage=nginx\nContainerName=custom-web\n")
	state := newMockStateStore(map[string]deploy.ProjectState{
		"myapp": makeProjectState("myapp", dir, []string{webFile}),
	})
	sys := newMockSystemdClient()
	sys.units = []unitRecord{
		{name: "cq-myapp-web.service", activeState: "active", subState: "running"},
	}
	o := newTestOrchestrator("myapp", dir, state, sys)

	var returned []ContainerInfo
	o.listContainers = func(string, bool) ([]ContainerInfo, error) {
		returned = []ContainerInfo{{Name: "custom-web", Image: "nginx:latest", State: "running", Status: "Up 1m"}}
		return returned, nil
	}

	if err := o.Ps(false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if returned[0].DBusActive != "active" || returned[0].DBusSub != "running" {
		t.Errorf("custom-named container did not merge systemd state: %+v", returned[0])
	}
}

// CLI-22: processSecretFile errors on an unset env-secret variable instead
// of silently skipping it.
func TestProcessSecretFile_UnsetEnvVar(t *testing.T) {
	o := newTestOrchestrator("myapp", t.TempDir(), newMockStateStore(nil), newMockSystemdClient())
	content := []byte("[Service]\nType=oneshot\nEnvironment=COMQUAD_SECRET_ENV=API_KEY\nExecStart=/bin/sh -c '/usr/bin/podman secret create --replace cq-myapp-api_key /run/comquad/secrets/cq-myapp-api_key.env'\n")
	t.Setenv("API_KEY", "")

	_, err := o.processSecretFile(content, "cq-myapp-api_key.service", "/run/comquad/secrets")
	if err == nil || !strings.Contains(err.Error(), "API_KEY") {
		t.Fatalf("expected error naming the unset variable, got %v", err)
	}
}
