package serialization

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	c2q "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// Marshal renders a unit to ini text. Values containing newlines are a hard
// error (D12): a multi-line value could inject a new section header or
// directive into the unit file. Multi-line content must go through Secret=
// or files.
func Marshal(unit c2q.QuadletUnit) (string, error) {
	var b strings.Builder
	if err := writeUnit(&b, unit); err != nil {
		return "", err
	}
	return b.String(), nil
}

func Write(w io.Writer, units []c2q.QuadletUnit) error {
	for i, u := range units {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if err := writeUnit(w, u); err != nil {
			return err
		}
	}
	return nil
}

// WriteUnits writes all units to dir with atomic temp-file + rename writes.
// mode is the file mode (0644 default; 0600 for anything secret).
func WriteUnits(dir string, units []c2q.QuadletUnit) error {
	return WriteUnitsMode(dir, units, 0644)
}

func WriteUnitsMode(dir string, units []c2q.QuadletUnit, mode os.FileMode) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, u := range units {
		fileName := u.Name + "." + string(u.Type)
		path := filepath.Join(dir, fileName)
		content, err := Marshal(u)
		if err != nil {
			return err
		}
		if err := writeFileAtomic(path, content, mode); err != nil {
			return err
		}
	}
	return nil
}

// writeFileAtomic writes content to path via a temp file and rename so an
// interrupted write never leaves a partial unit file.
func writeFileAtomic(path, content string, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".comquad-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if _, err := tmp.WriteString(content); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// validateDirective rejects values with embedded newlines (D12) and keys
// with characters that would corrupt the ini format.
func validateDirective(unitName, section, key string, values []string) error {
	if key == "" {
		return fmt.Errorf("unit %s: section [%s]: empty directive key", unitName, section)
	}
	if strings.ContainsAny(key, "=[]\n\r") {
		return fmt.Errorf("unit %s: section [%s]: invalid directive key %q", unitName, section, key)
	}
	for _, v := range values {
		if strings.ContainsAny(v, "\n\r") {
			return fmt.Errorf("unit %s: section [%s]: %s= value contains a newline (multi-line values are not allowed in quadlet units)", unitName, section, key)
		}
	}
	return nil
}

func writeUnit(w io.Writer, unit c2q.QuadletUnit) error {
	first := true
	for _, sec := range unit.Sections {
		// C2Q-20: sections with zero directives still render their header.
		// A .network unit with only [Network] is accepted by quadlet and
		// produces a valid podman network create service (verified against
		// podman 6.2.0), while a completely empty file is not meaningful.
		if !first {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		first = false
		if _, err := io.WriteString(w, "["+sec.Name+"]\n"); err != nil {
			return err
		}
		for _, d := range sec.Directives {
			if err := validateDirective(unit.Name, sec.Name, d.Key, d.Values); err != nil {
				return err
			}
			if len(d.Values) == 0 {
				if _, err := io.WriteString(w, d.Key+"=\n"); err != nil {
					return err
				}
				continue
			}
			for _, v := range d.Values {
				if _, err := io.WriteString(w, d.Key+"="+v+"\n"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Unmarshal parses ini text into a unit. It is used by reconcile on
// user-edited files, so it is deliberately lenient:
//   - whitespace around keys and values is trimmed
//   - '#' and ';' comment lines are skipped (comments are not preserved
//     across Unmarshal→Marshal; documented limitation)
//   - a trailing '\' continues the value on the next line
//   - an empty value (Key=) clears previously accumulated values for that
//     key (systemd reset-list semantics) instead of appending an empty value
//
// Lines longer than 1 MB are still parsed (no Scanner cap), and
// scanner.Err() is surfaced through the error return.
func Unmarshal(data string, unitType c2q.UnitType, name string) (c2q.QuadletUnit, error) {
	u := c2q.QuadletUnit{Type: unitType, Name: name}
	scanner := bufio.NewScanner(strings.NewReader(data))
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)
	var cur *c2q.Section

	flush := func(key string, vals []string) {
		idx := -1
		for i := range cur.Directives {
			if cur.Directives[i].Key == key {
				idx = i
				break
			}
		}
		if len(vals) == 0 {
			// Key= with no value: reset any previously accumulated values
			// for the key; a first occurrence is a boolean flag directive.
			if idx >= 0 {
				cur.Directives[idx].Values = nil
			} else {
				cur.Directives = append(cur.Directives, c2q.Directive{Key: key})
			}
			return
		}
		if idx >= 0 {
			cur.Directives[idx].Values = append(cur.Directives[idx].Values, vals...)
			return
		}
		cur.Directives = append(cur.Directives, c2q.Directive{Key: key, Values: vals})
	}

	for scanner.Scan() {
		line := scanner.Text()
		// Handle '\' line continuation: the next line is appended.
		for strings.HasSuffix(line, "\\") && !strings.HasSuffix(line, "\\\\") {
			if !scanner.Scan() {
				break
			}
			line = line[:len(line)-1] + strings.TrimSpace(scanner.Text())
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			u.Sections = append(u.Sections, c2q.Section{Name: line[1 : len(line)-1]})
			cur = &u.Sections[len(u.Sections)-1]
			continue
		}
		if cur == nil {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := strings.TrimSpace(line[eq+1:])

		var vals []string
		if value != "" {
			vals = []string{value}
		}
		flush(key, vals)
	}
	if err := scanner.Err(); err != nil {
		return u, err
	}
	return u, nil
}
