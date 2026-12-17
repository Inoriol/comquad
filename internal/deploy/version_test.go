package deploy

import (
	"strings"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet"
)

// INT-7 / D7: the minimum supported podman is 4.4 with the pseudo-quadlet
// fallback; the version check must no longer hard-fail below 4.8.
func TestValidatePodmanVersionValue(t *testing.T) {
	tests := []struct {
		version string
		wantErr bool
	}{
		{"4.3.0", true},
		{"4.4.0", false},
		{"4.7.5", false},
		{"4.8.0", false},
		{"5.2.3", false},
		{"6.0.0", false},
	}
	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			v, err := c2q.ParseVersion(tt.version)
			if err != nil {
				t.Fatal(err)
			}
			err = ValidatePodmanVersionValue(v)
			if tt.wantErr && err == nil {
				t.Errorf("expected error for %s", tt.version)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error for %s: %v", tt.version, err)
			}
			if tt.wantErr && err != nil && !strings.Contains(err.Error(), "4.4") {
				t.Errorf("error should name the 4.4 minimum: %v", err)
			}
		})
	}
}

func TestDetectPodmanVersion_Stubbed(t *testing.T) {
	orig := detectPodmanVersionCmd
	defer func() { detectPodmanVersionCmd = orig }()

	tests := []struct {
		name    string
		out     string
		err     error
		want    c2q.Version
		wantErr bool
	}{
		{name: "4.4", out: "4.4.0\n", want: c2q.Version{Major: 4, Minor: 4}},
		{name: "4.7", out: "4.7.5\n", want: c2q.Version{Major: 4, Minor: 7}},
		{name: "4.8", out: "4.8.0\n", want: c2q.Version{Major: 4, Minor: 8}},
		{name: "5.2", out: "5.2.3\n", want: c2q.Version{Major: 5, Minor: 2}},
		{name: "malformed", out: "garbage\n", wantErr: true},
		{name: "command error", out: "", err: errStub, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			detectPodmanVersionCmd = func() ([]byte, error) {
				return []byte(tt.out), tt.err
			}
			v, err := DetectPodmanVersion()
			if tt.wantErr && err == nil {
				t.Error("expected error")
			}
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if v.Major != tt.want.Major || v.Minor != tt.want.Minor {
					t.Errorf("got %d.%d, want %d.%d", v.Major, v.Minor, tt.want.Major, tt.want.Minor)
				}
			}
		})
	}
}

var errStub = &stubError{}

type stubError struct{}

func (e *stubError) Error() string { return "stub failure" }
