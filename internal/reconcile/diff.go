package reconcile

import (
	"fmt"
	"strings"
)

// Diff renders a unified diff of the plan for user display. It covers created,
// changed, and removed files; unchanged files produce no output.
func (p Plan) Diff() string {
	var b strings.Builder
	for _, fp := range p.Files {
		b.WriteString(fp.Diff())
	}
	return b.String()
}

// Diff renders the unified diff for a single file (empty if unchanged).
func (fp FilePlan) Diff() string {
	switch fp.Status {
	case StatusCreated:
		return unifiedDiff(fp.Name, "", fp.NewContent)
	case StatusChanged:
		return unifiedDiff(fp.Name, fp.OldContent, fp.NewContent)
	case StatusRemoved:
		return unifiedDiff(fp.Name, fp.OldContent, "")
	}
	return ""
}

type diffOp struct {
	kind byte
	line string
}

func splitLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// maxDPCells caps the LCS DP table; beyond it the middle degrades to a
// replacement hunk instead of exhausting memory (INT-20).
const maxDPCells = 4_000_000

func diffLines(oldLines, newLines []string) []diffOp {
	// INT-20: trim the common prefix and suffix so the DP table only
	// covers the changed middle. This keeps typical unit-file diffs
	// small regardless of total file size.
	p := 0
	for p < len(oldLines) && p < len(newLines) && oldLines[p] == newLines[p] {
		p++
	}
	s := 0
	for s < len(oldLines)-p && s < len(newLines)-p && oldLines[len(oldLines)-1-s] == newLines[len(newLines)-1-s] {
		s++
	}

	ops := make([]diffOp, 0, len(oldLines)+len(newLines))
	for i := 0; i < p; i++ {
		ops = append(ops, diffOp{' ', oldLines[i]})
	}
	ops = append(ops, midDiffOps(oldLines[p:len(oldLines)-s], newLines[p:len(newLines)-s])...)
	for i := len(oldLines) - s; i < len(oldLines); i++ {
		ops = append(ops, diffOp{' ', oldLines[i]})
	}
	return ops
}

// midDiffOps computes the diff ops for the changed middle section only.
func midDiffOps(oldLines, newLines []string) []diffOp {
	n, m := len(oldLines), len(newLines)
	if n == 0 {
		ops := make([]diffOp, 0, m)
		for _, l := range newLines {
			ops = append(ops, diffOp{'+', l})
		}
		return ops
	}
	if m == 0 {
		ops := make([]diffOp, 0, n)
		for _, l := range oldLines {
			ops = append(ops, diffOp{'-', l})
		}
		return ops
	}
	if n > maxDPCells/m {
		ops := make([]diffOp, 0, n+m)
		for _, l := range oldLines {
			ops = append(ops, diffOp{'-', l})
		}
		for _, l := range newLines {
			ops = append(ops, diffOp{'+', l})
		}
		return ops
	}

	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case oldLines[i] == newLines[j]:
				dp[i][j] = dp[i+1][j+1] + 1
			case dp[i+1][j] >= dp[i][j+1]:
				dp[i][j] = dp[i+1][j]
			default:
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case oldLines[i] == newLines[j]:
			ops = append(ops, diffOp{' ', oldLines[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, diffOp{'-', oldLines[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', newLines[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{'-', oldLines[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{'+', newLines[j]})
	}
	return ops
}

func hasChange(ops []diffOp) bool {
	for _, op := range ops {
		if op.kind != ' ' {
			return true
		}
	}
	return false
}

func unifiedDiff(name, old, new string) string {
	ops := diffLines(splitLines(old), splitLines(new))
	if !hasChange(ops) {
		return ""
	}

	// INT-20: a side that does not end with a newline gets the standard
	// "\ No newline at end of file" marker after its last rendered line.
	oldNoNL := old != "" && !strings.HasSuffix(old, "\n")
	newNoNL := new != "" && !strings.HasSuffix(new, "\n")
	lastOldOp, lastNewOp := -1, -1
	for i, op := range ops {
		if op.kind == '-' {
			lastOldOp = i
		}
		if op.kind == '+' {
			lastNewOp = i
		}
	}

	var b strings.Builder
	if old == "" {
		b.WriteString("--- /dev/null\n")
	} else {
		fmt.Fprintf(&b, "--- a/%s\n", name)
	}
	if new == "" {
		b.WriteString("+++ /dev/null\n")
	} else {
		fmt.Fprintf(&b, "+++ b/%s\n", name)
	}

	const ctx = 3

	var changes []int
	for i, op := range ops {
		if op.kind != ' ' {
			changes = append(changes, i)
		}
	}

	type span struct{ lo, hi int }
	var spans []span
	for _, c := range changes {
		if len(spans) > 0 && c <= spans[len(spans)-1].hi+2*ctx {
			spans[len(spans)-1].hi = c
		} else {
			spans = append(spans, span{c, c})
		}
	}

	oldEmpty := old == ""
	newEmpty := new == ""

	for _, s := range spans {
		lo := s.lo - ctx
		if lo < 0 {
			lo = 0
		}
		hi := s.hi + ctx
		if hi >= len(ops) {
			hi = len(ops) - 1
		}

		// INT-20: an empty side starts at line 0 (standard -0,0 / +0,0).
		oldStart, newStart := 1, 1
		if oldEmpty {
			oldStart = 0
		}
		if newEmpty {
			newStart = 0
		}
		for k := 0; k < lo; k++ {
			switch ops[k].kind {
			case ' ':
				oldStart++
				newStart++
			case '-':
				oldStart++
			case '+':
				newStart++
			}
		}

		oldCount, newCount := 0, 0
		for k := lo; k <= hi; k++ {
			switch ops[k].kind {
			case ' ':
				oldCount++
				newCount++
			case '-':
				oldCount++
			case '+':
				newCount++
			}
		}

		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for k := lo; k <= hi; k++ {
			b.WriteByte(ops[k].kind)
			b.WriteString(ops[k].line)
			b.WriteByte('\n')
			if (oldNoNL && k == lastOldOp) || (newNoNL && k == lastNewOp) {
				b.WriteString("\\ No newline at end of file\n")
			}
		}
	}

	return b.String()
}
