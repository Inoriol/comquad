//go:build integration

package integration

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Inoriol/comquad/tests/integration/helpers"
)

func TestProfiles_NoProfile(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	helpers.MustSucceed(t, dir, "up", "--name", project)

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-web.service", project), false)
	helpers.AssertContainerRunning(t, fmt.Sprintf("%s-web", project))

	helpers.AssertUnitInactive(t, fmt.Sprintf("cq-%s-debug.service", project), false)
	helpers.AssertUnitInactive(t, fmt.Sprintf("cq-%s-test.service", project), false)
}

func TestProfiles_SingleProfile(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	helpers.MustSucceed(t, dir, "up", "--name", project, "--profile", "debug")

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-web.service", project), false)
	helpers.AssertContainerRunning(t, fmt.Sprintf("%s-web", project))

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-debug.service", project), false)
	helpers.AssertContainerRunning(t, fmt.Sprintf("%s-debug", project))

	helpers.AssertUnitInactive(t, fmt.Sprintf("cq-%s-test.service", project), false)
}

func TestProfiles_MultipleProfiles(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	helpers.MustSucceed(t, dir, "up", "--name", project, "--profile", "debug", "--profile", "test")

	for _, svc := range []string{"web", "debug", "test"} {
		helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-%s.service", project, svc), false)
		helpers.AssertContainerRunning(t, fmt.Sprintf("%s-%s", project, svc))
	}
}

func TestProfiles_ProfileChange(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	helpers.MustSucceed(t, dir, "up", "--name", project, "--profile", "debug", "--no-diff")

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-web.service", project), false)
	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-debug.service", project), false)

	helpers.MustSucceed(t, dir, "up", "--name", project, "--no-diff")

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-web.service", project), false)
	helpers.AssertUnitInactive(t, fmt.Sprintf("cq-%s-debug.service", project), false)
	helpers.AssertContainerGone(t, fmt.Sprintf("%s-debug", project))
}

func TestProfiles_ComposeCompatibility(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "compose", "-p", project, "down")
	})

	helpers.MustSucceed(t, dir, "compose", "-p", project, "--profile", "debug", "up", "-d")

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-web.service", project), false)
	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-debug.service", project), false)
}

func TestProfiles_ComposeProfilesEnv(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	t.Cleanup(func() {
		helpers.Comquad(t, dir, "down", "-y", "--name", project)
	})

	result := helpers.ComquadWithEnv(t, dir, map[string]string{"COMPOSE_PROFILES": "debug"}, "up", "--name", project)
	if result.ExitCode != 0 {
		t.Fatalf("comquad up with COMPOSE_PROFILES failed (exit %d):\nstdout: %s\nstderr: %s",
			result.ExitCode, result.Stdout, result.Stderr)
	}

	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-web.service", project), false)
	helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-debug.service", project), false)
	helpers.AssertUnitInactive(t, fmt.Sprintf("cq-%s-test.service", project), false)
}

func TestProfiles_DownRemovesAll(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	helpers.MustSucceed(t, dir, "up", "--name", project, "--profile", "debug", "--profile", "test")

	for _, svc := range []string{"web", "debug", "test"} {
		helpers.AssertUnitActive(t, fmt.Sprintf("cq-%s-%s.service", project, svc), false)
	}

	helpers.MustSucceed(t, dir, "down", "-y", "--name", project)

	for _, svc := range []string{"web", "debug", "test"} {
		helpers.AssertUnitInactive(t, fmt.Sprintf("cq-%s-%s.service", project, svc), false)
	}
}

func TestProfiles_DryRun(t *testing.T) {
	helpers.SkipIfSystemdUnavailable(t)
	project := helpers.ProjectName(t)
	dir, _ := helpers.WriteCompose(t, helpers.ProfilesCompose(project))

	result := helpers.MustSucceed(t, dir, "up", "--name", project, "--profile", "debug", "--dry-run")
	out := result.Stdout

	// The generated project name embeds the test name, so plain "test"
	// would match the project name too. Match the service unit names.
	if !strings.Contains(out, "-debug.container") {
		t.Fatal("expected dry-run output to mention debug service")
	}
	if strings.Contains(out, "-test.container") {
		t.Fatal("expected dry-run output to NOT mention test service")
	}
}
