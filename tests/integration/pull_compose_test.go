//go:build integration

package integration

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Inoriol/comquad/tests/integration/helpers"
)

func TestPull_SimpleService(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	// Pull images without starting containers
	output := helpers.MustSucceed(t, dir, "pull", "--name", project)

	if !strings.Contains(output.Output(), "Successfully pulled images") {
		t.Errorf("expected success message, got: %s", output.Output())
	}

	// The compose file pins the image; pull fetches exactly that image.
	imageName := "docker.io/library/nginx:alpine"
	if !helpers.ImageExists(t, imageName) {
		t.Errorf("expected image %q to exist after pull", imageName)
	}

	// Container should not be running
	containerName := fmt.Sprintf("%s-web", project)
	if helpers.ContainerRunning(t, containerName) {
		t.Error("container should not be running after pull")
	}
}

func TestPull_DryRun(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	// Dry run should not pull anything
	output := helpers.MustSucceed(t, dir, "pull", "--name", project, "--dry-run")

	if !strings.Contains(output.Stdout, "Dry run") {
		t.Errorf("expected dry run output, got: %s", output.Stdout)
	}

	// Image should not exist after dry run
	imageName := fmt.Sprintf("%s-web:latest", project)
	if helpers.ImageExists(t, imageName) {
		t.Errorf("image %q should not exist after dry run", imageName)
	}
}

func TestCompose_Up_Detach(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	// compose up -d should detach
	helpers.MustSucceed(t, dir, "compose", "-p", project, "up", "-d")

	unitName := fmt.Sprintf("cq-%s-web.service", project)
	helpers.AssertUnitActive(t, unitName, false)
}

func TestCompose_Down_Volumes(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.WithVolumeCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	helpers.MustSucceed(t, dir, "compose", "-p", project, "up", "-d")

	volumeName := fmt.Sprintf("%s_dbdata", project)
	if !helpers.VolumeExists(t, volumeName) {
		t.Fatalf("expected volume %q to exist after up", volumeName)
	}

	// compose down --volumes should remove volumes
	helpers.MustSucceed(t, dir, "compose", "-p", project, "down", "--volumes")

	if helpers.VolumeExists(t, volumeName) {
		t.Error("volume should be removed after compose down --volumes")
	}
}

func TestCompose_Ps(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	helpers.MustSucceed(t, dir, "compose", "-p", project, "up", "-d")

	// compose ps should show running containers
	output := helpers.MustSucceed(t, dir, "compose", "-p", project, "ps")

	if !strings.Contains(output.Stdout, "web") {
		t.Errorf("expected 'web' service in ps output, got: %s", output.Stdout)
	}
}

func TestCompose_Logs(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	helpers.MustSucceed(t, dir, "compose", "-p", project, "up", "-d")

	// compose logs should show container logs
	output := helpers.MustSucceed(t, dir, "compose", "-p", project, "logs", "--tail", "5")

	// Just verify it doesn't error - actual log content depends on the container
	if output.Stdout == "" {
		t.Error("expected some log output")
	}
}

func TestCompose_Exec(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	helpers.MustSucceed(t, dir, "compose", "-p", project, "up", "-d")

	// Wait for container to be ready
	helpers.WaitForContainer(t, fmt.Sprintf("%s-web", project))

	// compose exec should run command in container
	output := helpers.MustSucceed(t, dir, "compose", "-p", project, "exec", "web", "echo", "hello")

	if !strings.Contains(output.Stdout, "hello") {
		t.Errorf("expected 'hello' in exec output, got: %s", output.Stdout)
	}
}

func TestCompose_Lifecycle(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.SimpleCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	helpers.MustSucceed(t, dir, "compose", "-p", project, "up", "-d")

	unitName := fmt.Sprintf("cq-%s-web.service", project)
	helpers.AssertUnitActive(t, unitName, false)

	// Stop
	helpers.MustSucceed(t, dir, "compose", "-p", project, "stop", "web")
	helpers.AssertUnitInactive(t, unitName, false)

	// Start
	helpers.MustSucceed(t, dir, "compose", "-p", project, "start", "web")
	helpers.AssertUnitActive(t, unitName, false)

	// Restart
	helpers.MustSucceed(t, dir, "compose", "-p", project, "restart", "web")
	helpers.AssertUnitActive(t, unitName, false)
}
