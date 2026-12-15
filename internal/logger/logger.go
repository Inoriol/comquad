package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/Inoriol/comquad/internal/output"

	"golang.org/x/term"
)

const (
	reset  = "\033[0m"
	red    = "\033[31m"
	green  = "\033[32m"
	yellow = "\033[33m"
	cyan   = "\033[36m"
	blue   = "\033[34m"
)

var (
	mu      sync.Mutex
	verbose = false
	quiet   = false
)

// isTTY reports whether the stream can display ANSI colors. It is a package
// variable so tests can stub it.
var isTTY = func(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

// noColor reads NO_COLOR once (INT-19); the variable only disables
// colors when set to a non-empty value.
var noColor struct {
	once  sync.Once
	value bool
}

func noColorEnabled() bool {
	noColor.once.Do(func() {
		v, ok := os.LookupEnv("NO_COLOR")
		noColor.value = ok && v != ""
	})
	return noColor.value
}

func SetVerbose(v bool) {
	mu.Lock()
	defer mu.Unlock()
	verbose = v
}

func IsVerbose() bool {
	mu.Lock()
	defer mu.Unlock()
	return verbose
}

// SetQuiet suppresses all non-error output. Takes precedence over verbose.
func SetQuiet(q bool) {
	mu.Lock()
	defer mu.Unlock()
	quiet = q
}

func IsQuiet() bool {
	mu.Lock()
	defer mu.Unlock()
	return quiet
}

// Print outputs a plain (uncolored, unprefixed) operational message.
// It is suppressed when quiet mode or JSON mode is active, but does not require verbose.
// Use this for normal runtime messages like "Starting unit: foo".
func Print(msg string) {
	mu.Lock()
	q := quiet
	mu.Unlock()
	if q || output.IsJSONMode() {
		return
	}
	fmt.Fprintln(os.Stdout, msg)
}

// Printf formats and prints a plain message, suppressed when quiet mode or JSON mode is active.
func Printf(format string, args ...interface{}) {
	mu.Lock()
	q := quiet
	mu.Unlock()
	if q || output.IsJSONMode() {
		return
	}
	fmt.Printf(format, args...)
}

// colorize wraps msg in ANSI color codes unless colors are disabled by
// NO_COLOR (non-empty) or the target stream is not a TTY (INT-19).
func colorize(w *os.File, colorCode, msg string) string {
	if noColorEnabled() || !isTTY(w) {
		return msg
	}
	return fmt.Sprintf("%s%s%s", colorCode, msg, reset)
}

func Info(msg string) {
	if !IsVerbose() || IsQuiet() || output.IsJSONMode() {
		return
	}
	fmt.Fprintln(os.Stderr, colorize(os.Stderr, cyan, "comquad: "+msg))
}

// Success reports an operation result. It goes to stderr (INT-19) so piped
// stdout only carries data.
func Success(msg string) {
	if IsQuiet() || output.IsJSONMode() {
		return
	}
	fmt.Fprintln(os.Stderr, colorize(os.Stderr, green, "comquad: "+msg))
}

// Warn goes to stderr (INT-19) so warnings never pollute piped output.
func Warn(msg string) {
	if IsQuiet() || output.IsJSONMode() {
		return
	}
	fmt.Fprintln(os.Stderr, colorize(os.Stderr, yellow, "comquad: "+msg))
}

// Error always prints to stderr regardless of verbose or quiet mode.
// In JSON mode it emits a JSON error line on stderr so the message is not
// lost while stdout stays clean for the final envelope (INT-19).
func Error(msg string) {
	if output.IsJSONMode() {
		line, err := json.Marshal(output.ErrorEnvelope{
			Version: output.APIVersion,
			Error: &output.ErrorInfo{
				Code:    output.CodeCommandFailed,
				Message: msg,
			},
		})
		if err == nil {
			fmt.Fprintln(os.Stderr, string(line))
			return
		}
		fmt.Fprintln(os.Stderr, msg)
		return
	}
	fmt.Fprintln(os.Stderr, colorize(os.Stderr, red, "comquad: "+msg))
}

// Action reports a progress step. It goes to stderr (INT-19).
func Action(msg string) {
	if IsQuiet() || output.IsJSONMode() {
		return
	}
	fmt.Fprintln(os.Stderr, colorize(os.Stderr, blue, "comquad: "+msg))
}
