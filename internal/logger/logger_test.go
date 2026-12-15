package logger

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Inoriol/comquad/internal/output"
)

// capture swaps os.Stdout/os.Stderr for pipes and returns the captured text.
func capture(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	ro, wo, _ := os.Pipe()
	re, we, _ := os.Pipe()
	os.Stdout = wo
	os.Stderr = we
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
	}()
	fn()
	wo.Close()
	we.Close()
	ob, _ := io.ReadAll(ro)
	eb, _ := io.ReadAll(re)
	return string(ob), string(eb)
}

// INT-19: warnings, success and action messages go to stderr so piped
// stdout only carries data.
func TestStreams_WarnSuccessActionToStderr(t *testing.T) {
	var out, errOut string
	out, errOut = capture(t, func() {
		Warn("careful")
		Success("done")
		Action("doing things")
	})
	if out != "" {
		t.Errorf("expected nothing on stdout, got %q", out)
	}
	for _, want := range []string{"careful", "done", "doing things"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("expected %q on stderr, got %q", want, errOut)
		}
	}
}

// INT-19: errors go to stderr.
func TestStreams_ErrorToStderr(t *testing.T) {
	out, errOut := capture(t, func() {
		Error("boom")
	})
	if out != "" {
		t.Errorf("expected nothing on stdout, got %q", out)
	}
	if !strings.Contains(errOut, "boom") {
		t.Errorf("expected boom on stderr, got %q", errOut)
	}
}

// INT-19: NO_COLOR is only honoured when non-empty, and read once.
// The TTY check is stubbed and the once-reset hook is used so this test
// exercises only the env rule.
func TestNoColor_OnlyWhenNonEmpty(t *testing.T) {
	realIsTTY := isTTY
	isTTY = func(*os.File) bool { return true }
	defer func() { isTTY = realIsTTY }()

	resetNoColor := func() {
		noColor = struct {
			once  sync.Once
			value bool
		}{}
	}

	t.Setenv("NO_COLOR", "")
	resetNoColor()
	var out string
	out, _ = capture(t, func() {
		Print(colorize(os.Stdout, cyan, "test"))
	})
	if !strings.Contains(out, "\x1b[") {
		t.Errorf("empty NO_COLOR must not disable colors, got %q", out)
	}

	t.Setenv("NO_COLOR", "1")
	resetNoColor()
	out, _ = capture(t, func() {
		Print(colorize(os.Stdout, cyan, "test"))
	})
	if strings.Contains(out, "\x1b[") {
		t.Errorf("NO_COLOR=1 must disable colors, got %q", out)
	}
}

// INT-19: colors are disabled when the target stream is not a TTY.
func TestNoColor_NonTTY(t *testing.T) {
	out, _ := capture(t, func() {
		Print(colorize(os.Stdout, cyan, "test"))
	})
	if strings.Contains(out, "\x1b[") {
		t.Errorf("colors must be disabled on non-TTY stdout, got %q", out)
	}
}

// INT-19: in JSON mode logger.Error emits a JSON error line on stderr so
// the message is not lost; stdout stays clean for the final envelope.
func TestError_JSONModeWritesJSONToStderr(t *testing.T) {
	old := output.JSONMode
	output.SetJSONMode(true)
	defer output.SetJSONMode(old)

	out, errOut := capture(t, func() {
		Error("something failed")
	})
	if out != "" {
		t.Errorf("expected nothing on stdout, got %q", out)
	}
	var env struct {
		Version string `json:"version"`
		Error   struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(errOut)), &env); err != nil {
		t.Fatalf("stderr is not a JSON error line: %q: %v", errOut, err)
	}
	if env.Error.Message != "something failed" {
		t.Errorf("expected message in JSON error, got %+v", env)
	}
	if env.Error.Code == "" {
		t.Error("expected an error code")
	}
}

// Quiet mode suppresses non-error output but never errors.
func TestQuiet_SuppressesOutput(t *testing.T) {
	SetQuiet(true)
	defer SetQuiet(false)

	out, errOut := capture(t, func() {
		Print("visible")
		Warn("warned")
		Error("kept")
	})
	if strings.Contains(out, "visible") {
		t.Error("quiet mode must suppress plain output")
	}
	if !strings.Contains(errOut, "kept") {
		t.Error("errors are never suppressed")
	}
}
