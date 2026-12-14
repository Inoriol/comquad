package mapper

import (
	"encoding/json"
	"sort"
	"strings"
)

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// formatEntrypoint renders a compose entrypoint list for Quadlet (MAP-8):
// a single element stays as-is, multiple elements become a JSON array
// string, which Podman parses as an argv vector.
func formatEntrypoint(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	b, err := json.Marshal(parts)
	if err != nil {
		return strings.Join(parts, " ")
	}
	return string(b)
}

// formatCommand renders a compose command list as systemd Exec= arguments
// (MAP-24): arguments are joined with spaces and quoted with
// systemd-compatible double quotes, escaping \, ", % (as %%) and $ (as $$).
// Wrapping every argument in single quotes broke arguments containing '.
func formatCommand(parts []string) string {
	var out []string
	for _, p := range parts {
		q := strings.NewReplacer(
			`\`, `\\`,
			`"`, `\"`,
			"%", "%%",
			"$", "$$",
		).Replace(p)
		if q == "" || strings.ContainsAny(q, " \t") || strings.Contains(q, `"`) {
			out = append(out, `"`+q+`"`)
		} else {
			out = append(out, q)
		}
	}
	return strings.Join(out, " ")
}
