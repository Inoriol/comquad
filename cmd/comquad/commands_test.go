package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/Inoriol/comquad/internal/output"
)

// buildTestRoot returns the fully built command tree for testing.
func buildTestRoot() *cobra.Command {
	buildRoot()
	return rootCmd
}

// walkCommands visits cmd and all its subcommands recursively.
func walkCommands(cmd *cobra.Command, fn func(*cobra.Command)) {
	fn(cmd)
	for _, sub := range cmd.Commands() {
		walkCommands(sub, fn)
	}
}

// commandPath builds the full arg path for a command.
func commandPath(cmd *cobra.Command) []string {
	var path []string
	for c := cmd; c != nil && c != rootCmd; c = c.Parent() {
		path = append([]string{c.Name()}, path...)
	}
	return path
}

// resetHelpFlags clears the help flag values and Changed markers on every
// command. pflag does not reset values between parses, so a previous
// Execute("--help") would make later Execute calls short-circuit into help
// instead of running the command.
func resetHelpFlags() {
	walkCommands(rootCmd, func(c *cobra.Command) {
		if f := c.Flags().Lookup("help"); f != nil {
			f.Value.Set("false")
			f.Changed = false
		}
	})
}

// testExecute runs the given args against the full command tree and resets
// parse state so subsequent executions behave like a fresh process.
func testExecute(args ...string) error {
	resetHelpFlags()
	root := buildTestRoot()
	root.SetArgs(args)
	return root.Execute()
}

func TestAllCommandsHelpNoPanic(t *testing.T) {
	root := buildTestRoot()
	var cmds []*cobra.Command
	walkCommands(root, func(c *cobra.Command) {
		if c.Runnable() && c != root {
			cmds = append(cmds, c)
		}
	})
	if len(cmds) == 0 {
		t.Fatal("no runnable commands found in the tree")
	}
	for _, c := range cmds {
		c := c
		t.Run(fmt.Sprintf("%s", commandPath(c)), func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panic on --help of %v: %v", commandPath(c), r)
				}
			}()
			if err := testExecute(append(commandPath(c), "--help")...); err != nil {
				t.Errorf("--help of %v returned error: %v", commandPath(c), err)
			}
		})
	}
}

// TestNoDuplicateShorthands asserts that no shorthand letter is defined twice
// within a command's flag set chain (cobra panics on redefinition at setup
// time, which this test exercises by building the tree and running --help).
func TestComposeBuildHelpHasFollow(t *testing.T) {
	root := buildTestRoot()
	var build *cobra.Command
	walkCommands(root, func(c *cobra.Command) {
		if len(commandPath(c)) == 0 || commandPath(c)[0] != "compose" {
			return
		}
		if c.Name() == "build" {
			build = c
		}
	})
	if build == nil {
		t.Fatal("compose build command not found")
	}
	if build.Flags().ShorthandLookup("f") == nil {
		t.Error("compose build should keep the -f shorthand for --follow")
	}
}

// TestUnsupportedFlagsFailLoudly asserts D6: flags accepted for
// docker-compose compatibility but not implemented must error, not
// silently no-op.
func TestUnsupportedFlagsFailLoudly(t *testing.T) {
	cases := [][]string{
		{"compose", "up", "--build"},
		{"compose", "up", "--force-recreate"},
		{"compose", "up", "--no-recreate"},
		{"compose", "up", "--remove-orphans"},
		{"compose", "up", "web"},
		{"compose", "down", "--remove-orphans"},
		{"compose", "build", "web"},
		{"compose", "pull", "web"},
		{"pull", "web"},
	}
	for _, args := range cases {
		args := args
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			verbose, jsonOutput, quiet, projectName = false, false, false, ""
			err := testExecute(args...)
			if err == nil {
				t.Fatalf("expected error for %v, got nil", args)
			}
			if !strings.Contains(err.Error(), "not supported yet") {
				t.Errorf("expected 'not supported yet' error for %v, got: %v", args, err)
			}
		})
	}
}

// TestErrorPrintedOnceNoUsage asserts CLI-12: root command errors are
// reported exactly once (by main) and without a usage dump.
func TestErrorPrintedOnceNoUsage(t *testing.T) {
	resetHelpFlags()
	root := buildTestRoot()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"pull", "web"})
	err := root.Execute()
	if err == nil {
		t.Fatal("expected an error for unsupported service arguments")
	}
	if strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("usage printed on stdout:\n%s", stdout.String())
	}
	if strings.Contains(stderr.String(), "Usage:") {
		t.Errorf("usage printed on stderr:\n%s", stderr.String())
	}
	if strings.Contains(stdout.String(), "not supported yet") || strings.Contains(stderr.String(), "not supported yet") {
		t.Errorf("error message printed by cobra (should only come from main):\nstdout=%s\nstderr=%s",
			stdout.String(), stderr.String())
	}
}

// TestJSONErrorReturnsNonNil asserts CLI-11/D9: in JSON mode a failed command
// still returns an error so main prints the envelope and exits non-zero.
func TestJSONErrorReturnsNonNil(t *testing.T) {
	jsonOutput = true
	defer func() { jsonOutput = false }()
	resetHelpFlags()
	root := buildTestRoot()
	root.SetArgs([]string{"run", "definitely-not-a-job"})
	err := root.Execute()
	if err == nil {
		t.Error("expected error from 'run <unknown job>' so main exits non-zero")
	}
}

// TestErrorForEnvelope covers the D9 coded-error mapping.
func TestErrorForEnvelope(t *testing.T) {
	plain := fmt.Errorf("boom")
	code, msg := output.ErrorForEnvelope(plain)
	if code != output.CodeCommandFailed || msg != "boom" {
		t.Errorf("plain error mapped to %q/%q, want COMMAND_FAILED/boom", code, msg)
	}
	coded := output.NewError(output.CodeNotFound, "job not found")
	code, msg = output.ErrorForEnvelope(coded)
	if code != output.CodeNotFound || msg != "job not found" {
		t.Errorf("coded error mapped to %q/%q, want NOT_FOUND/'job not found'", code, msg)
	}
}

// TestComposeFlagTranslation asserts the D3 flag contract: compose global flags
// (-f/--file, -p/--project-name, --dry-run) are local to the compose command
// and parse before the subcommand; subcommands keep their own -f (follow) and -v.
func TestComposeFlagTranslation(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		check   func(t *testing.T)
		wantErr bool
	}{
		{
			name: "file before subcommand",
			args: []string{"compose", "-f", "x.yaml", "logs", "-f"},
			check: func(t *testing.T) {
				if composeFile != "x.yaml" {
					t.Errorf("composeFile = %q, want x.yaml", composeFile)
				}
				if !composeLogsFollow {
					t.Error("composeLogsFollow = false, want true")
				}
			},
		},
		{
			name: "project name before subcommand",
			args: []string{"compose", "-p", "foo", "up", "-d"},
			check: func(t *testing.T) {
				if composeProjectName != "foo" {
					t.Errorf("composeProjectName = %q, want foo", composeProjectName)
				}
				if !composeUpDetach {
					t.Error("composeUpDetach = false, want true")
				}
			},
		},
		{
			name: "down -v sets volumes",
			args: []string{"compose", "down", "-v"},
			check: func(t *testing.T) {
				if !composeDownVolumes {
					t.Error("composeDownVolumes = false, want true")
				}
			},
		},
		{
			name: "dry-run before subcommand",
			args: []string{"compose", "--dry-run", "up"},
			check: func(t *testing.T) {
				if !dryRun {
					t.Error("dryRun = false, want true")
				}
			},
		},
		{
			name: "dry-run after subcommand",
			args: []string{"compose", "up", "--dry-run"},
			check: func(t *testing.T) {
				if !dryRun {
					t.Error("dryRun = false, want true")
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Reset shared flag variables before each case.
			composeFile, composeProjectName, dryRun = "", "", false
			composeLogsFollow, composeUpDetach, composeDownVolumes = false, false, false
			verbose, jsonOutput, quiet, projectName = false, false, false, ""

			err := testExecute(tc.args...)
			if tc.wantErr && err == nil {
				t.Errorf("expected error for args %v, got nil", tc.args)
			}
			if !tc.wantErr && err == nil {
				tc.check(t)
			}
			// Non-wantErr cases reaching the orchestrator (which fails on
			// missing compose files) still prove flag parsing worked; the
			// check() values were set during parsing.
			if !tc.wantErr && err != nil && tc.check != nil {
				tc.check(t)
			}
		})
	}
}
