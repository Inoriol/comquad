package mapper

import (
	"strings"
	"testing"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// MAP-9: both ':' and '=' separators, true/false values, and unknown
// options are handled; nothing is silently dropped.
func TestSecurityOpts_BothSeparatorsAndValues(t *testing.T) {
	cfg := c2qtypes.DefaultConfig()
	dirs := SecurityOpts([]string{
		"no-new-privileges:true",
		"no-new-privileges=false",
		"seccomp:unconfined",
		"label:disable",
		"label=filetype:container_file_t",
	}, "web", cfg)

	count := func(key string) int {
		n := 0
		for _, d := range dirs {
			if d.Key == key {
				n++
			}
		}
		return n
	}
	if count("NoNewPrivileges") != 1 {
		t.Errorf("NoNewPrivileges count = %d, want 1 (false variant emits nothing)", count("NoNewPrivileges"))
	}
	if count("SeccompProfile") != 1 {
		t.Errorf("seccomp:unconfined dropped: %v", dirs)
	}
	if count("SecurityLabelDisable") != 1 {
		t.Errorf("label:disable dropped: %v", dirs)
	}
	if count("SecurityLabelFileType") != 1 {
		t.Errorf("label=filetype dropped: %v", dirs)
	}
}

func TestSecurityOpts_UnknownWarned(t *testing.T) {
	cfg := c2qtypes.DefaultConfig()
	before := len(cfg.Warnings)
	SecurityOpts([]string{"bogus-option"}, "web", cfg)
	if len(cfg.Warnings) == before {
		t.Error("unknown security_opt must emit a warning")
	}
	found := false
	for _, w := range cfg.Warnings {
		if strings.Contains(w.Message, "bogus-option") {
			found = true
		}
	}
	if !found {
		t.Errorf("warning should name the option: %v", cfg.Warnings)
	}
}
