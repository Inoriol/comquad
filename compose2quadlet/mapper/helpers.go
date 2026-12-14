package mapper

import (
	"bytes"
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
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(parts); err != nil {
		return strings.Join(parts, " ")
	}
	return strings.TrimRight(buf.String(), "\n")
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
		// Quote anything that systemd's Exec= word splitter would treat
		// specially: whitespace, quotes, specifiers.
		if !isPlainSystemdArg(q) {
			out = append(out, `"`+q+`"`)
		} else {
			out = append(out, q)
		}
	}
	return strings.Join(out, " ")
}

// isPlainSystemdArg reports whether the (already escaped) string can appear
// unquoted in a systemd Exec= argument list.
func isPlainSystemdArg(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.' || r == '/' || r == '=' || r == ':' || r == '+' || r == '@':
		default:
			return false
		}
	}
	return true
}
