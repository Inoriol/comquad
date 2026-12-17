package mapper

import (
	"strings"
	"testing"
)

// MAP-30: @-shorthand cron expressions map to systemd calendar expressions.
func TestCronToSystemdCalendar_Shorthands(t *testing.T) {
	tests := []struct{ cron, want string }{
		{"@daily", "*-*-* 00:00:00"},
		{"@hourly", "*-*-* *:00:00"},
		{"@weekly", "Sun *-*-* 00:00:00"},
		{"@monthly", "*-*-01 00:00:00"},
		{"@yearly", "*-*-01 00:00:00"},
	}
	for _, tt := range tests {
		got, err := CronToSystemdCalendar(tt.cron)
		if err != nil {
			t.Fatalf("%s: %v", tt.cron, err)
		}
		if got != tt.want {
			t.Errorf("%s = %q, want %q", tt.cron, got, tt.want)
		}
	}

	if _, err := CronToSystemdCalendar("@bogus"); err == nil {
		t.Error("unknown shorthand should fail")
	}
}

// MAP-30: dom+dow both restricted — cron ORs them, systemd ANDs them, so
// two OnCalendar expressions are returned separated by a newline.
func TestCronToSystemdCalendar_DomAndDow(t *testing.T) {
	got, err := CronToSystemdCalendar("0 3 1 * Sun")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 expressions for dom+dow OR, got %q", got)
	}
	if lines[0] != "*-*-01 03:00:00" || lines[1] != "Sun *-*-* 03:00:00" {
		t.Errorf("unexpected expressions: %q", got)
	}
}

// MAP-30: out-of-range values and dow steps are rejected.
func TestCronToSystemdCalendar_Rejections(t *testing.T) {
	if _, err := CronToSystemdCalendar("0 3 * * */2"); err == nil {
		t.Error("dow step should be rejected")
	}
	if _, err := CronToSystemdCalendar("0 25 * * *"); err == nil {
		t.Error("hour 25 should be rejected")
	}
	if _, err := CronToSystemdCalendar("61 3 * * *"); err == nil {
		t.Error("minute 61 should be rejected")
	}
}
