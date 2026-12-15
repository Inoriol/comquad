package opinionated

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

func applyOffset(t *testing.T, values []string, offset int) []string {
	t.Helper()
	units := []c2qtypes.QuadletUnit{{
		Type: c2qtypes.UnitContainer,
		Name: "web",
		Sections: []c2qtypes.Section{{
			Name: c2qtypes.SectionContainer,
			Directives: []c2qtypes.Directive{
				{Key: "PublishPort", Values: values},
			},
		}},
	}}
	units = ApplyPortOffset(units, &c2qtypes.Config{PortOffset: offset})
	for _, s := range units[0].Sections {
		for _, d := range s.Directives {
			if d.Key == "PublishPort" {
				return d.Values
			}
		}
	}
	t.Fatal("PublishPort lost")
	return nil
}

// C2Q-17: port 1024 is not privileged, so it must not be shifted.
func TestPortOffset_1024NotShifted(t *testing.T) {
	got := applyOffset(t, []string{"1024:80"}, 2000)
	if got[0] != "1024:80" {
		t.Errorf("expected 1024:80 unchanged, got %s", got[0])
	}
}

// C2Q-17: ranges in the host port part must be shifted too.
func TestPortOffset_Ranges(t *testing.T) {
	got := applyOffset(t, []string{"80-90:80"}, 2000)
	if got[0] != "2080-2090:80" {
		t.Errorf("expected 2080-2090:80, got %s", got[0])
	}
	got = applyOffset(t, []string{"8080-8090:80"}, 2000)
	if got[0] != "8080-8090:80" {
		t.Errorf("unprivileged range must be unchanged, got %s", got[0])
	}
}

// C2Q-17: a bare port publishes to an auto-assigned (unprivileged) host
// port, so it is left unchanged.
func TestPortOffset_BarePortUnchanged(t *testing.T) {
	got := applyOffset(t, []string{"80"}, 2000)
	if got[0] != "80" {
		t.Errorf("bare port must stay bare, got %s", got[0])
	}
}

func TestPortOffset_HostIPAndIPv6(t *testing.T) {
	cases := []struct{ in, want string }{
		{"127.0.0.1:80:80", "127.0.0.1:2080:80"},
		{"[::1]:80:81", "[::1]:2080:81"},
		{"[::1]:8080:81", "[::1]:8080:81"},
		{"8080:80", "8080:80"},
		{"80:80/udp", "2080:80/udp"},
	}
	for _, c := range cases {
		got := applyOffset(t, []string{c.in}, 2000)
		if got[0] != c.want {
			t.Errorf("offset(%s) = %s, want %s", c.in, got[0], c.want)
		}
	}
}
