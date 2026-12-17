package orchestrator

import (
	"os"

	"golang.org/x/term"
)

// isStdinInteractive reports whether stdin is an interactive terminal
// (CLI-17). It uses term.IsTerminal so /dev/null and pipes are correctly
// reported as non-interactive, unlike a ModeCharDevice check.
func isStdinInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// isStdoutInteractive reports whether stdout is an interactive terminal.
func isStdoutInteractive() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}
