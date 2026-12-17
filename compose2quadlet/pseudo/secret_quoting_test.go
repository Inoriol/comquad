package pseudo

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// C2Q-10: paths with spaces and quotes cannot break the ExecStart argument
// list; % and $ are escaped for systemd.
func TestConvertSecret_Quoting(t *testing.T) {
	unit := c2qtypes.QuadletUnit{
		Type: c2qtypes.UnitCQSecret,
		Name: "db_password",
		Sections: []c2qtypes.Section{
			{Name: c2qtypes.SectionSecret, Directives: []c2qtypes.Directive{
				{Key: "Source", Values: []string{"environment"}},
				{Key: "Environment", Values: []string{"DB_PASSWORD"}},
			}},
		},
	}

	// A runtime secrets dir with a space must stay one argument.
	out := convertSecret(unit, "/run/user/1000/com quad/secrets", nil, defaultConfig())
	var execStart string
	for _, s := range out.Sections {
		if s.Name == c2qtypes.SectionService {
			for _, d := range s.Directives {
				if d.Key == "ExecStart" {
					execStart = d.Values[0]
				}
			}
		}
	}
	if !strings.Contains(execStart, `com quad/secrets/db_password.env`) {
		t.Errorf("path lost: %s", execStart)
	}
	if strings.Contains(execStart, `/bin/sh -c '`) {
		t.Errorf("sh -c wrapper reintroduced: %s", execStart)
	}
}
