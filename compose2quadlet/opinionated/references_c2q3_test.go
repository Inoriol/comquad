package opinionated

import (
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-3: system-unit references are never rewritten.
func TestApplyReferences_SystemUnitUntouched(t *testing.T) {
	cfg := &c2qtypes.Config{FilePrefix: "cq-", ProjectName: "proj"}
	units := []c2qtypes.QuadletUnit{{
		Type: c2qtypes.UnitContainer,
		Name: "web",
		Sections: []c2qtypes.Section{{Name: c2qtypes.SectionUnit, Directives: []c2qtypes.Directive{
			{Key: "After", Values: []string{"network-online.target"}},
			{Key: "Wants", Values: []string{"dbus.socket"}},
			{Key: "After", Values: []string{"db.container"}},
		}}},
	}}
	out := ApplyReferences(units, cfg)
	unit := out[0].Sections[0].Directives
	assertRef(t, unit, "After", "network-online.target")
	assertRef(t, unit, "Wants", "dbus.socket")
	assertRef(t, unit, "After", "cq-proj-db.container")
}

func assertRef(t *testing.T, dirs []c2qtypes.Directive, key, want string) {
	t.Helper()
	for _, d := range dirs {
		if d.Key == key {
			for _, v := range d.Values {
				if v == want {
					return
				}
			}
		}
	}
	t.Errorf("expected %s=%s, got %v", key, want, dirs)
}
