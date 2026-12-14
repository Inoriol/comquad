package serialization

import (
	"strings"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-14: the ini parser is lenient and handles user-edited files.
func TestUnmarshal_TrimsWhitespace(t *testing.T) {
	u, err := Unmarshal("[Container]\n  Image =  nginx  \n", c2q.UnitContainer, "web")
	if err != nil {
		t.Fatal(err)
	}
	if v := u.Sections[0].Directives[0].Values[0]; v != "nginx" {
		t.Errorf("value = %q, want nginx", v)
	}
}

func TestUnmarshal_SkipsComments(t *testing.T) {
	u, err := Unmarshal("[Container]\n# comment\n; also a comment\nImage=nginx\n", c2q.UnitContainer, "web")
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Sections[0].Directives) != 1 {
		t.Errorf("comments not skipped: %v", u.Sections[0].Directives)
	}
}

func TestUnmarshal_LineContinuation(t *testing.T) {
	u, err := Unmarshal("[Container]\nExec=sh -c \\\n  'echo hi'\n", c2q.UnitContainer, "web")
	if err != nil {
		t.Fatal(err)
	}
	got := u.Sections[0].Directives[0].Values[0]
	if !strings.Contains(got, "echo hi") {
		t.Errorf("continuation not joined: %q", got)
	}
}

func TestUnmarshal_ResetSemantics(t *testing.T) {
	// Key= resets previously accumulated values (systemd list semantics).
	u, err := Unmarshal("[Container]\nEnvironment=A=1\nEnvironment=\nEnvironment=B=2\n", c2q.UnitContainer, "web")
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, d := range u.Sections[0].Directives {
		if d.Key == "Environment" {
			env = d.Values
		}
	}
	if len(env) != 1 || env[0] != "B=2" {
		t.Errorf("reset semantics failed: %v", env)
	}
}

// A 200 KB value must parse (no 64 KB Scanner cap).
func TestUnmarshal_LargeValue(t *testing.T) {
	big := strings.Repeat("x", 200*1024)
	u, err := Unmarshal("[Container]\nLabel="+big+"\n", c2q.UnitContainer, "web")
	if err != nil {
		t.Fatalf("large value failed: %v", err)
	}
	if got := len(u.Sections[0].Directives[0].Values[0]); got != len(big) {
		t.Errorf("value truncated: %d bytes", got)
	}
}
