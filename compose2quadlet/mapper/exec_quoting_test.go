package mapper

import (
	"testing"
)

// MAP-8: multi-element entrypoints render as a JSON array; single elements
// stay as-is.
func TestFormatEntrypoint(t *testing.T) {
	if got := formatEntrypoint([]string{"nginx"}); got != "nginx" {
		t.Errorf("single = %q", got)
	}
	if got := formatEntrypoint([]string{"sh", "-c", "echo hi && exec nginx"}); got != `["sh","-c","echo hi && exec nginx"]` {
		t.Errorf("multi = %q", got)
	}
}

// MAP-24: systemd-compatible Exec= quoting; an argument containing ' must
// not break, and % and $ are escaped.
func TestFormatCommand(t *testing.T) {
	tests := []struct {
		name  string
		parts []string
		want  string
	}{
		{"plain", []string{"npm", "start"}, "npm start"},
		{"single arg", []string{"nginx"}, "nginx"},
		{"space arg", []string{"sh", "-c", "echo hi"}, `sh -c "echo hi"`},
		{"quote arg", []string{"echo", "it's"}, `echo "it's"`},
		{"percent", []string{"echo", "100%"}, `echo "100%%"`},
		{"dollar", []string{"echo", "$HOME"}, `echo "$$HOME"`},
		{"empty arg", []string{"echo", ""}, `echo ""`},
		{"backslash", []string{"echo", `a\b`}, `echo "a\\b"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatCommand(tt.parts); got != tt.want {
				t.Errorf("formatCommand(%v) = %q, want %q", tt.parts, got, tt.want)
			}
		})
	}
}
