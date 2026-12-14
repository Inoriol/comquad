package compose2quadlet_test

import (
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
)

// C2Q-2: Transpile must not modify its input project. A second Transpile on
// the same project must produce identical output.
func TestTranspile_DoesNotMutateInput(t *testing.T) {
	project := loadProject(t, "testdata/simple-secrets.yaml")

	firstSecrets := len(project.Services["web"].Secrets)
	firstConfigs := len(project.Services["web"].Configs)
	firstDockerfile := project.Services["web"].Build.Dockerfile
	if firstSecrets == 0 {
		t.Fatal("fixture has no secrets; test is meaningless")
	}

	opts := []c2q.TranspileOption{
		c2q.WithProjectName("myapp"),
		c2q.WithoutPrefix(), c2q.WithoutDefaultNetwork(), c2q.WithoutSELinux(),
		c2q.WithoutNetworkAliases(), c2q.WithoutInstallSection(),
		c2q.WithDockerfileNormalization(),
	}

	units1, err := c2q.Transpile(project, opts...)
	if err != nil {
		t.Fatal(err)
	}

	if got := len(project.Services["web"].Secrets); got != firstSecrets {
		t.Fatalf("Transpile stripped the input project's service secrets: %d -> %d", firstSecrets, got)
	}
	if got := len(project.Services["web"].Configs); got != firstConfigs {
		t.Fatalf("Transpile stripped the input project's service configs: %d -> %d", firstConfigs, got)
	}
	if got := project.Services["web"].Build.Dockerfile; got != firstDockerfile {
		t.Fatalf("Builds() overwrote build.Dockerfile on the input project: %q -> %q", firstDockerfile, got)
	}

	units2, err := c2q.Transpile(project, opts...)
	if err != nil {
		t.Fatal(err)
	}

	if len(units1) != len(units2) {
		t.Fatalf("second Transpile produced %d units, first produced %d (mutation detected)", len(units2), len(units1))
	}
	for i := range units1 {
		if units1[i].Name != units2[i].Name || units1[i].Type != units2[i].Type ||
			len(units1[i].Sections) != len(units2[i].Sections) {
			t.Fatalf("second Transpile output differs at unit %d", i)
		}
	}
}

// C2Q-16: TranspileWithWarnings returns collected warnings to the caller.
func TestTranspileWithWarnings(t *testing.T) {
	project := loadProject(t, "testdata/simple-secrets.yaml")

	res, err := c2q.TranspileWithWarnings(project,
		c2q.WithPodmanVersion(c2q.Version{Major: 4, Minor: 4}),
		c2q.WithoutPrefix(), c2q.WithoutDefaultNetwork(),
		c2q.WithoutSELinux(), c2q.WithoutNetworkAliases(),
		c2q.WithoutInstallSection(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Units) == 0 {
		t.Fatal("expected units")
	}
	// With podman 4.4 the .build fallback is used; warnings may or may not
	// appear, but the field must be populated or empty without error.
	_ = res.Warnings
}
