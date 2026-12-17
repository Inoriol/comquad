package serialization

import (
	"strings"
	"testing"

	c2q "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-1 / D12: a multi-line value must not be able to inject a new section
// header or directive into the unit file.
func TestMarshal_RejectsNewlineInjection(t *testing.T) {
	unit := c2q.QuadletUnit{
		Type: c2q.UnitContainer,
		Name: "cq-proj-web",
		Sections: []c2q.Section{
			{Name: c2q.SectionContainer, Directives: []c2q.Directive{
				{Key: "Environment", Values: []string{"MULTI=a\n[Service]\nExecStartPre=/bin/evil"}},
			}},
		},
	}

	_, err := Marshal(unit)
	if err == nil {
		t.Fatal("expected an error for a value containing newlines")
	}
	if !strings.Contains(err.Error(), "Environment") {
		t.Errorf("error should name the key: %v", err)
	}
	if !strings.Contains(err.Error(), "cq-proj-web") {
		t.Errorf("error should name the unit: %v", err)
	}
}

func TestMarshal_RejectsNewlineInKey(t *testing.T) {
	unit := c2q.QuadletUnit{
		Type: c2q.UnitContainer,
		Name: "cq-proj-web",
		Sections: []c2q.Section{
			{Name: c2q.SectionContainer, Directives: []c2q.Directive{
				{Key: "Bad\nKey", Values: []string{"v"}},
			}},
		},
	}
	if _, err := Marshal(unit); err == nil {
		t.Fatal("expected an error for a key containing a newline")
	}
}

func TestMarshal_RejectsInvalidKey(t *testing.T) {
	unit := c2q.QuadletUnit{
		Type: c2q.UnitContainer,
		Name: "cq-proj-web",
		Sections: []c2q.Section{
			{Name: c2q.SectionContainer, Directives: []c2q.Directive{
				{Key: "Image=x", Values: []string{"v"}},
			}},
		},
	}
	if _, err := Marshal(unit); err == nil {
		t.Fatal("expected an error for a key containing '='")
	}
}

func TestWrite_RejectsNewlines(t *testing.T) {
	unit := c2q.QuadletUnit{
		Type: c2q.UnitContainer,
		Name: "cq-proj-web",
		Sections: []c2q.Section{
			{Name: c2q.SectionContainer, Directives: []c2q.Directive{
				{Key: "Label", Values: []string{"note=line1\nline2"}},
			}},
		},
	}
	var sb strings.Builder
	if err := Write(&sb, []c2q.QuadletUnit{unit}); err == nil {
		t.Fatal("expected Write to reject newline values")
	}
}
