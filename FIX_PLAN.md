# comquad Fix Plan

This plan turns the findings in `REVIEW.md` into an ordered, executable work list. It is written for an executor (a cheaper model or a human) who has NOT seen the review conversation. `REVIEW.md` is the source of truth for the findings. Finding IDs (`CLI-1`, `INT-3`, `MAP-2`, …) refer to it. Always read the finding in `REVIEW.md` before starting its task.

Reviewed commit: `2c7a58c` on `main`. Go module: `github.com/Inoriol/comquad`. Cockpit plugin: `cockpit-comquad/`.

---

## 0. Rules for the executor (read first)

1. **Reproduce before fixing.** Many findings were reported by code reading. For every task: write a failing test (or a failing shell reproduction) first. If you cannot reproduce a finding, do NOT fix it. Write "could not reproduce: <what you tried>" in the task's status line and move on.
2. **One task = one commit.** Message format: `fix(<area>): <short summary> (<finding ids>)`. Use `feat`, `test`, `docs`, `ci` or `refactor` where fitting. Never batch unrelated tasks into one commit.
3. **Never push, never force-push, never amend, never skip hooks.** Local commits on a branch only. Branch naming: `fix/phase-<n>-<topic>`. Do not merge branches yourself.
4. **After every task run the gate** (see section 1). Do not start the next task while the gate is red.
5. **Do not widen scope.** No drive-by refactors, no renaming, no reformatting of files you did not need to touch (gofmt is done once, in Phase 0).
6. **Tests that assert wrong behaviour must be corrected**, not deleted. Several existing tests encode bugs (listed per task). Change the expectation and say so in the commit message.
7. **When blocked or when a task says `DECISION`**, use the default recommended in section 2 unless the user said otherwise, record it in the task status, and continue. If no default exists, stop and report.
8. **Keep the status checklist current** (section 15). Tick a box only after the gate passes and the commit exists.
9. Do not touch `go.mod`'s Go version, `go.sum` or `package-lock.json` except where a task says so.
10. Anything involving real podman, systemd or Cockpit (marked **[VM]**) cannot be validated in unit tests. Write the code and unit tests, then add the item to the manual checklist in section 14 instead of claiming it works.

---

## 1. Gate commands

Go (run from repo root):

```bash
gofmt -l .                      # must print nothing after Phase 0
go build ./...
go vet ./...
go vet -tags integration ./tests/...
go test ./... -count=1
go test -race ./... -count=1    # before closing each phase
```

Cockpit (from `cockpit-comquad/`, needs `npm ci` first):

```bash
npm ci
npm test
npx tsc --noEmit        # once CKP-27 is fixed
npx eslint src test     # once lint is clean
node build.js           # must succeed
```

Integration tests (needs podman with systemd; see Phase 10): `make integration`.

---

## 2. Decisions (already taken; follow them)

| # | Decision | Rationale |
|---|----------|-----------|
| D1 | `compose` mode must mirror docker-compose flags exactly. Native `comquad` commands may differ. | Compose mode exists as a drop-in replacement. |
| D2 | Remove the `-v` shorthand from the root `--verbose` flag. Keep `--verbose`. `compose down -v` means `--volumes`. | Matches docker-compose. Small breaking change for native users. Note in CHANGELOG. |
| D3 | `compose` flags `-f/--file`, `-p/--project-name`, `--dry-run` become local flags of the `compose` command with `TraverseChildren = true` on `rootCmd` and `composeCmd`. Subcommands may then define their own `-f` (follow) etc. | Matches `docker-compose -f file logs -f`. |
| D4 | Compose mode never prompts for diff confirmation (current behaviour, `NoDiff: true`). `compose up` attaches/follows unless `-d`. Fix the docs, not the code. | Drop-in behaviour. |
| D5 | Provider mode: if `argv[0]` basename is `docker-compose` or `podman-compose`, always rewrite to `compose …`. If only `PODMAN_COMPOSE_PROVIDER=comquad` is set, rewrite UNLESS the first argument is a native-only command (`list`, `view`, `edit`, `regenerate`, `check`, `completion`, `help`, `--version`, `--help`, `-h`). README must recommend a `docker-compose`/`podman-compose` symlink or `compose_providers` in `containers.conf` over exporting the env var. | Env var cannot distinguish podman-invoked from user-invoked. |
| D6 | Compose-only flags that are not implemented (`up --build`, `--force-recreate`, `--no-recreate`, `--remove-orphans`, `down --remove-orphans`, service arguments on `up`/`build`/`pull`) must return a clear error `"<flag> is not supported yet"` instead of being silently ignored. Implementing them is out of scope for this plan. | Honest failure beats silent wrong behaviour. |
| D7 | Podman version policy: the minimum is **4.4** with the pseudo-quadlet fallback (`.cq-image` for 4.4 to 4.7, `.cq-build` for 4.4 to 5.1). This was decided in CHANGELOG 0.5.0 ("Minimum Podman version: 4.8.0 → 4.4.0"), and README, `.goreleaser.yml`, `compose2quadlet/*` docs already say 4.4. The CODE is what is wrong: `ValidatePodmanVersion` (`internal/deploy/filesystem.go:61-72`) still hard-fails below 4.8. Fix the code, not the docs. Enforce the minimum on every `up`/`pull`/`build` (not only the first deploy) and in `check`. | The user's decision. The code never caught up. |
| D8 | Unit ownership (which files belong to a project) is decided by the project label in the unit, with the state file `Files` list as the fast path, never by a bare name prefix. See INT-1 task. | Fixes `app` vs `app-db` collisions. |
| D9 | Error-code vocabulary for JSON output: `COMMAND_FAILED`, `INVALID_ARGUMENT`, `NOT_FOUND`, `NOT_SUPPORTED`, `UNKNOWN`. Define as constants in `internal/output`. Lowercase codes such as `run_failed` are replaced. | Consistency. |
| D10 | Job containers (`.container` files for jobs) must not get `[Install]` or `AutoUpdate=`. | Jobs are started by timers or `comquad run`, not at boot. |
| D11 | systemd calendar format: weekday first, timezone last (`Mon..Fri *-*-* 09:00:00 Europe/Berlin`). | systemd.time(7). |
| D12 | Newlines (`\n`, `\r`) in any Quadlet value are a hard error from `Marshal`/`Write`, not escaped. Multi-line values (for example PEM) must go through `Secret=` or files. | Safe and simple. |

If the user changes any decision, they will say so in the task prompt.

---

## Phase 0: Baseline and formatting

Goal: a clean, reviewable baseline. Branch `fix/phase-0-baseline`.

- [ ] **0.1 Record the baseline.** Run the full gate and save the output of `go test ./... -count=1 -cover` into your notes (not into the repo). Confirm `git status` is clean.
- [ ] **0.2 Run `gofmt -w` once over the Go tree** (52 files per `gofmt -l .`). Commit ONLY the formatting: `style: gofmt all Go files`. Run `go test ./...` to confirm no behaviour change. Do this before any other change so later diffs stay small.
- [ ] **0.3 Add a gofmt check to CI** (`.github/workflows/test.yml`): a step `test -z "$(gofmt -l .)"`. (BLD-12)

Acceptance: `gofmt -l .` prints nothing; CI step exists.

---

## Phase 1: CLI crashers and flag contract

Branch `fix/phase-1-cli`. Files: `cmd/comquad/*.go`, README, ARCHITECTURE.md, TODO.md, CHANGELOG.md. Findings: CLI-1, CLI-2, CLI-3, CLI-4, CLI-11, CLI-12, CLI-29, CLI-D1/D2/D4.

- [ ] **1.1 Guard test first.** Add `cmd/comquad/commands_test.go` that builds the full command tree (move the `rootCmd.AddCommand(...)` calls from `main()` into a `buildRoot()` function so tests can call it) and, for every command in the tree including nested ones, executes `<cmd path> --help` and asserts no panic and exit success. This test must FAIL now on `compose build` (panic `unable to redefine 'f' shorthand`).
- [ ] **1.2 Flag restructure (D2, D3).**
  - `main.go`: remove the `-v` shorthand from `--verbose` (`BoolVar`, long name only). Set `rootCmd.TraverseChildren = true`.
  - `compose.go`: change `composeCmd.PersistentFlags()` to `composeCmd.Flags()` for `--file/-f`, `--project-name/-p`, `--dry-run`. Set `composeCmd.TraverseChildren = true`.
  - `compose_logs.go`: `--follow` gets shorthand `-f`.
  - `compose_down.go`: `--volumes` gets shorthand `-v`. Fix the help text to match.
  - `compose_build.go`: keep `-f` for `--follow` only if docker-compose build has no `-f` meaning (it does not; but verify the compose command's `-f/--file` is now local to `compose`, so no clash).
  - Re-run test 1.1; it must pass.
  - Add tests: `compose -f x.yaml logs -f` parses `file=x.yaml, follow=true`; `compose down -v` sets volumes; `compose -p foo up -d` sets project name.
  - `grep -rn '"-v"\|verbose' cmd internal tests README.md` and update any usage of `-v` as verbose (docs, tests, completion script `scripts/completions.sh`).
- [ ] **1.3 Provider mode (D5).** `provider.go`: split `isProviderMode()` into `providerByBinaryName()` and `providerByEnv()`. In `main.go` rewrite args as D5 says. Table-driven tests in `provider_test.go` for: `docker-compose up`, `podman-compose logs -f`, env set + `comquad up` (rewritten), env set + `comquad list` (not rewritten), env set + `comquad --version` (not rewritten), env unset + `comquad up` (not rewritten). Keep all existing provider tests green.
- [ ] **1.4 Fail loudly on unsupported flags (D6, CLI-4).** In `compose_up.go`, `compose_down.go`, `compose_build.go`, `compose_pull.go`, `up.go`, `down.go`, `pull.go`, `build.go`: where flags such as `--build`, `--force-recreate`, `--no-recreate`, `--remove-orphans` or positional `[service...]` are accepted but `UpOptions`/`DownOptions`/`PullOptions` fields are never read, return `fmt.Errorf("%s is not supported yet", flag)` when set. Keep the flag definitions so docker-compose scripts get a clear message instead of "unknown flag". Add a test per flag. Before editing, `grep -rn "ForceRecreate\|SkipRecreate\|RemoveOrphans\|ForceRebuild\|\.Services" internal/orchestrator` to confirm each field really is unread.
- [ ] **1.5 Silence duplicate errors (CLI-12).** `rootCmd.SilenceUsage = true`, `rootCmd.SilenceErrors = true`; `main.go` remains the single place that prints errors. Test with a command that returns an error: stderr must contain the message once and no usage text.
- [ ] **1.6 JSON error exit codes (CLI-11, D9).** Add error-code constants in `internal/output` and use them in `main.go`, `run.go` and anywhere `PrintError(` is called with a string literal (`grep -rn 'PrintError(' .`). `PrintError` call sites in commands must `return` an error (so exit code is non-zero) after printing, or the printing must move to `main.go` only. Test: `comquad run --json nosuchjob` exits non-zero.
- [ ] **1.7 Docs for this phase (CLI-D1, D2, D4).**
  - README "Key Differences" table and `compose.go` `Long` text: `compose up` follows logs unless `-d`; there is no diff/confirmation in compose mode (D4); no `--no-diff` in compose mode.
  - README provider section: recommend symlinks / `compose_providers` and describe the env-var behaviour from D5.
  - Replace "Use -v to remove them" wording where inaccurate; document `-v` is `--volumes` in compose mode and `--verbose` has no shorthand.
  - ARCHITECTURE.md: add `compose_run.go` and `run.go` to the file tree, fix the `isProviderMode()` description (line ~301), fix `down -v` row.
  - CHANGELOG `[Unreleased]`: "Removed `-v` shorthand for `--verbose` (use `--verbose`); `compose down -v` now removes volumes."
  - TODO.md: update the compose flag table (`logs -f`, `down -v`).

Acceptance: `comquad compose build --help`, `compose logs -f`, `compose down -v` work; the all-commands `--help` test is in the suite.

---

## Phase 2: Cockpit crashers

Branch `fix/phase-2-cockpit-crashers`. Run `npm ci` in `cockpit-comquad/` first. Findings: CKP-1, CKP-2, CKP-3 (see Phase 10 for packaging), CKP-5, CKP-6, CKP-7.

- [ ] **2.1 CKP-1.** `src/StackDeploy.tsx` (~line 121): `onChange={(_event, value) => setPath(value)}`. Check every other PatternFly input in `src/` for the same signature problem: `grep -rn "onChange=" src/`. Wrap `StackDeploy` in `ErrorBoundary` in `src/app.tsx` (~62-69). Add a test in `test/StackDeploy.test.tsx` that types a path with `userEvent.type` and asserts the field value and that the Preview button becomes enabled. The test must fail before the fix.
- [ ] **2.2 CKP-2 translation loading.** Cockpit serves `po.js` itself (generated from `po.<lang>.js` files found in the package directory). Verify against the Cockpit documentation in the repo's `TESTING.md`/README or known Cockpit packaging rules, then:
  - Delete the hand-written `po.js` generation in `build.js` (~60-85).
  - Ensure `src/index.html` includes `<script src="po.js"></script>` before the app bundle.
  - Ensure the compiled files are named `po.<lang>.js` where `<lang>` matches the Cockpit locale code (`pt_BR`, `zh_CN` etc., same as the `.po` file names).
  - Keep ONE `.po` → JS compiler. Keep the one in `build.js` and delete `po/compile.py` and the `po-build` Makefile target, or the other way round; choose the one that handles escapes correctly after step 2.3.
  - **[VM]** Add to the manual checklist: set Cockpit language to German and confirm translated strings.
- [ ] **2.3 CKP-12 PO compiler correctness.** The compiler must unescape PO string escapes (`\"`, `\\`, `\n`, `\t`) exactly once, support multi-line continuation strings, skip `fuzzy` entries and the empty header msgstr, emit the plural-forms header only if present. Write unit tests (`test/po-compile.test.ts`) with a fixture `.po` covering each case. Move the compiler into its own module (`po-compile.js`) so tests can import it.
- [ ] **2.4 CKP-5.** `src/client.ts` `runComquad`: use `.catch((ex, data) => …)`; when `data` parses as the CLI JSON error envelope (`{"error":{"message":...}}`; check `internal/output/formatter.go` for the exact shape), throw an `Error` with that message; otherwise fall back to `ex.message`/`ex.problem`/stderr. Add tests with a mocked `cockpit.spawn`.
- [ ] **2.5 CKP-6 / CKP-7.** `ProjectDetail.tsx:122`: use a template literal or, better, separate translated strings per action (`Failed to update project`, `Failed to stop project`, `Failed to remove project`). `ProjectDetail.tsx:~521`: one full msgid per action with `${name}` inside the sentence, so translators control word order. Update `po/comquad.pot` by hand for now (the extractor is fixed in Phase 9). Remove the bogus `Failed to ${action} project` msgid.

Acceptance: typing a path works; `npm test` passes with the new tests; `node build.js` produces `dist/po.<lang>.js` files and no custom `po.js`.

---

## Phase 3: State and data integrity (`internal/deploy`, `internal/reconcile`)

Branch `fix/phase-3-state`. Findings: INT-1 to INT-8, INT-11, INT-13, INT-16, INT-18, CLI-30.

- [ ] **3.1 INT-1 unit ownership (D8).**
  - First read `compose2quadlet/opinionated/labels.go` to find the exact project label key written into each unit. Also read `reconcile.go` `findStaleNames`, `deploy/dbus.go` (`RegenerateState`, line ~382), `orchestrator/pipeline.go:35-45` (`collectProjectFiles`) and `orchestrator/down.go:~195`.
  - Add a helper in `internal/deploy` (e.g. `OwnedByProject(path, project string) bool`) that reads the unit and checks the project label equals `project`. For files that cannot carry labels (`.timer`, `.cq-*` pseudo files, baseline copies), use the state `Files` list, and as a last resort the prefix match restricted so it excludes any other registered project whose name starts with `<project>-`.
  - Replace the bare prefix checks in all four places with the helper.
  - Tests: create projects `app` and `app-db` in a temp quadlet dir with a fake state; `Compute` for `app` must not mark `cq-app-db-*` as removed; `down app` must not delete them; `RegenerateState` must attribute them to `app-db`.
- [ ] **3.2 INT-3 timers.** Add `.timer` to `isQuadletFile` or, better, pass an allowed-extension set per directory (quadlet dir: container/network/volume/image/build/cq-*; systemd unit dir: timer). Test: removing a job removes its `.timer` file and baseline.
- [ ] **3.3 INT-4 rollback of removals.** In the stale `FilePlan` (`reconcile.go` ~194-201), capture the `exists` returns from `readFile` and set `OldTargetExists`/`OldBaselineExists`. Test with an injected write failure after a removal: after `rollbackApply`, the removed file is back with its old content and baseline.
- [ ] **3.4 INT-2 regenerate.** `RegenerateState`: start from an empty state manager; carry over `SourcePath`, `AutoNSRange`, `Secrets`, `Timers` from the previous state when it is readable; if `projects.json` is unreadable or corrupt, copy it to `projects.json.bak` and continue with an empty state; discover projects that have unit files even when they have no podman resources; also walk `.timer`, secret and `.cq-*` files. Do not delete baseline directories unless `--force` is given. Tests with a corrupt, empty and `null` state file, and with an existing `AutoNSRange` that must survive.
- [ ] **3.5 INT-5 state locking.** In `deploy/state.go`: take an exclusive `flock` (`syscall.Flock` on a lock file next to `projects.json`) around load-modify-save; re-read the file inside `RegisterProject`/`UnregisterProject`; after `json.Unmarshal` reset a nil `Projects` map; write the file atomically (temp file + rename, mode 0600, directory 0700). Test concurrent `RegisterProject` calls from several goroutines using separate `StateManager` instances on the same path; all projects must be present at the end.
- [ ] **3.6 INT-6 subuid ranges.** DECISION needed on real behaviour: read `deploy/subuid.go` and ARCHITECTURE.md:177-190. Implement: allocate within the `containers` entry's `[start, start+size)` range, fail with a clear error when exhausted, validate `/etc/subgid` too (`check.go`), never overlap existing allocations in state. Unit tests with fixture `/etc/subuid` content. **[VM]** Whether podman accepts a base outside the pool: add to the manual checklist, do not assume.
- [ ] **3.7 INT-7 podman version policy (D7).**
  - `internal/deploy/filesystem.go`: change `ValidatePodmanVersion` to require 4.4 (`v.AtLeast(4, 4)`), update its doc comment and the error text (drop "for .image quadlet support"). Name the minimum in one exported constant (e.g. `MinPodmanMajor`/`MinPodmanMinor`) and use it in the check, the error, and `check.go`.
  - Run the validation on every `up`, `pull`, `build` (remove the `!StateFileExists()` guard at `orchestrator.go:~96, ~424` and `pull.go:~32`). `cmd/comquad/check.go:40` keeps reporting it as a warning.
  - Verify the fallback really works at 4.4 to 4.7 before trusting it: with `WithPodmanVersion(4.4/4.7/5.1)` the transpiler must emit `.cq-image`/`.cq-build`, and the orchestrator must write them as `.service` units. `version_test.go` covers the transpiler; add an orchestrator-level test that stubs `DetectPodmanVersion` (make it a package variable) for 4.4, 4.7, 4.8 and 5.2.
  - Do NOT change README, `.goreleaser.yml` or the compose2quadlet docs; they already say 4.4. Only fix `ARCHITECTURE.md` if it still says 4.8 anywhere outside the version-boundary tables (it currently has the correct fallback description at line 149).
  - Tests with stubbed `podman version` output: 4.3 fails, 4.4 passes, 4.8 passes, malformed output returns an error.
  - **[VM]** Manual checklist item 11: on a host with Podman 4.4 to 4.7 (if available), `comquad up` of a compose file with an `image:` service works via `.cq-image`.
- [ ] **3.8 INT-8 timeouts.** Give `RestartUnit` the same timeout as `StartUnit`; make both configurable via a package variable for tests.
- [ ] **3.9 INT-11 file modes.** `writeFileAtomic` takes a mode parameter: 0644 for unit and baseline files, 0600 for anything under runtime secrets dirs and state. Add `fsync` of the file and, best effort, the parent directory. Clean up `.comquad-*.tmp` files on every failure path. Test the resulting modes.
- [ ] **3.10 INT-13 TOCTOU.** In `Apply`, re-read each target before writing and abort with an error naming the file if it no longer matches `plan.OldContent`. Do not create `systemdUnitDir` unless there is a timer file to write.
- [ ] **3.11 INT-16 / INT-15 / INT-14 cleanup.** Make directory-read errors in `RegenerateState` visible (return or warn, do not silently `continue`); fix the misleading comment in `dbus.go` about prefix removal; decide removal flags for `podman network rm` / `volume rm` (leave without `--force`, but report "in use" as a warning not an error); make `fileToServiceName` handle `.network` (`<name>-network.service`) and `.volume` (`<name>-volume.service`) and wait on them. Test `fileToServiceName` for every extension.
- [ ] **3.12 INT-17 / INT-18 paths.** `IsSELinuxEnabled`: return true when SELinux is enabled in either mode (read `/sys/fs/selinux/enforce` existence or `selinuxenabled` semantics, whichever the code base already uses), rename if the name misleads, and add a test hook to reset the cache. Centralise state path resolution in one function used by both `StateFileExists` and `NewStateManager`; use one UID source everywhere; ignore relative `XDG_*` values. Tests with `t.Setenv`.

Acceptance: new tests pass; `go test -race ./internal/...` clean; the `app`/`app-db` scenario has a regression test.

---

## Phase 4: Orchestrator and CLI behaviour

Branch `fix/phase-4-orchestrator`. Files: `internal/orchestrator/*`, `cmd/comquad/*`. Findings: CLI-5 to CLI-10, CLI-13 to CLI-28, CLI-31, CLI-D3, CLI-D5.

- [ ] **4.1 CLI-9 first: remove the copy-paste.** Extract the shared body of `Up`, `Build` and `Pull` (`orchestrator.go:~415-654`, `pull.go:19-274`) into one prepare/generate/reconcile/apply pipeline with options controlling what differs. This must be a pure refactor: all existing tests green before the next step. Then fix, inside the shared code: `Build` and `Pull` get `WithAutoUpdate()` consistently, JSON-mode output guards, diff display, and (decision) `pull` must show the diff and ask like `up` unless `NoDiff`.
- [ ] **4.2 CLI-6 compose file resolution.** `resolveComposeFile` must return an error when an explicit `-f` path does not exist; derive project name and `SourcePath` from the resolved file's directory; accept multiple `-f` only if trivial, otherwise return "multiple -f not supported yet"; support `COMPOSE_FILE` env (single path). Tests with temp dirs.
- [ ] **4.3 CLI-7 / CLI-8 job detection.** Persist job names in state at deploy time (new `Jobs []string` field in the project state entry, backward compatible when absent) or load the compose file from `state.SourcePath` (resolve the directory to its compose file first). Fix `list.go:75` to resolve the directory to a compose file. Use the same helper in `lifecycle.go`, `pipeline.go`, `ps.go`, `view.go`; surface load errors as warnings. Tests: `start -n proj` from another directory must not start job containers; `list` counts jobs correctly.
- [ ] **4.4 CLI-5 `run --follow`.** Give `FollowLogs` an explicit unit filter parameter and fix the call in `run.go:~82`. Test the journalctl argument list (inject the command runner).
- [ ] **4.5 CLI-14 `run`.** Add `-n/--name` to `run`, remove the dead `project-name` lookup, print one success line, reject `--detach` with `--follow`.
- [ ] **4.6 CLI-13 `exec`.** `execCmd.Flags().SetInterspersed(false)`; auto-detect TTY (use `-t` only when stdin is a terminal unless `--tty` is given explicitly); propagate the container command's exit code (`exec.ExitError` → `os.Exit(code)` from `main` through a typed error); print the "Executing in…" line to stderr; make `[service]` required or correctly optional with documented behaviour. Tests with a fake runner.
- [ ] **4.7 CLI-15 project names.** Global commands (`list`, `regenerate`, `check`, `completion`) must not validate or require a project name. For project commands, sanitise the cwd basename like docker-compose (lowercase, replace invalid characters with `-`) instead of failing, and keep an explicit `-n` strict. Tests for `my.app`.
- [ ] **4.8 CLI-16 `down`.** Aggregate errors from network/volume removal and `stopUnits` (continue after a failure, return a combined error, exit non-zero, do not unregister the project when removal failed). Make dry-run and real run report the same path form. Prompts go to stderr and are skipped when `--json`/`-q`/`-y`.
- [ ] **4.9 CLI-17 TTY detection.** One shared helper `isInteractive()` in `internal/orchestrator` (use `golang.org/x/term`'s `IsTerminal` or `os.ModeCharDevice` plus a `/dev/null` check; `x/term` is already an indirect dep via `x/sys`, adding it requires `go mod tidy`). Behaviour: on a non-TTY, `up` with changes fails with "changes detected, re-run with --no-diff or -y" instead of silently applying, and `down` without `-y` fails with a clear message. Update README accordingly. Replace both duplicated helpers.
- [ ] **4.10 CLI-18 lifecycle unit resolution.** `resolveUnits` for `start/stop/restart` must only match container units (and their timers where documented), never `.build`/`.image`/`.cq-*`. Remove the dead `f == timerFile` branch. Test: `restart web` produces exactly one restart of `cq-<project>-web.service`.
- [ ] **4.11 CLI-19 / CLI-20 logs.** Type-check journal fields (`string` or `[]interface{}`/array) instead of asserting; use a `bufio.Reader`-based line reader (no 64 KB cap) in the batch path; `--tail` default must match help text (`-n all` for non-follow; document 10 for follow, or pass `-n` explicitly); validate `--tail`; error on unknown service names; `logs -f --json` must emit JSON lines (check `output` for an existing line format; if none, emit the same entry object per line); use `sort.SliceStable`. Tests with synthetic journal JSON including array-valued fields and a 200 KB line.
- [ ] **4.12 CLI-21 rollback of deploy.** Make `rollbackDeploy` return and log every error; call it from the `collectProjectFiles`/`copyPseudoQuadlets` failure paths; stop units that were started; handle `o.newState()` errors in AutoNS mode instead of ignoring them.
- [ ] **4.13 CLI-22 ps and secrets.** In `ps.go:~51,66` derive the unit name from the generated file name or the container label, not from `cq-`+container name (read how `compose2quadlet` names `ServiceName` when `container_name` is set). In `processSecretFile`, return a clear error when the env var for an env-secret is unset or empty.
- [ ] **4.14 CLI-10 pull policy for builds.** Decide the minimal honest behaviour: if `build:` services cannot honour `--pull`, document that and make `build --pull` pass `--pull=<strategy>` to the `.build` unit (`Pull=` key; verify in `mapper/build.go` which Quadlet key exists; if none, document the limitation). Stop rebuilding all `.build` units on every `up`: only rebuild units whose generated content or build context changed (if too large, document and leave).
- [ ] **4.15 Small items.** CLI-25 (`-q` suppresses diffs; warnings in JSON mode go to stderr as JSON or are dropped), CLI-26 (`check` exits non-zero when any check failed, add `--json`), CLI-27 (ps column width on the COMMAND column), CLI-28 (`edit` does not restart job containers), CLI-23 (delete the dead functions in `run.go`; confirm unused with `grep` and `go vet`), `fmt.Sprintf` without arguments.
- [ ] **4.16 Docs (CLI-D3, D5).** ARCHITECTURE.md: which commands support `--json`; README `exec` usage and the `-t` default; document `comquad completion`; add dynamic completions for service names and project names in `scripts/completions.sh` (or via cobra `ValidArgsFunction`, preferred).

Acceptance: orchestrator coverage rises from 48% (target ≥ 65%); `Run`, `Build`, `Pull`, `Regenerate` each have at least one success-path unit test.

---

## Phase 5: Transpiler safety and determinism

Branch `fix/phase-5-transpiler-core`. Files: `compose2quadlet/*.go`, `serialization`, `opinionated`. Findings: C2Q-1, C2Q-2, C2Q-4, C2Q-8, C2Q-9, C2Q-14, C2Q-15, C2Q-16, MAP-13 (ordering), MAP-29, MAP-31, MAP-32.

- [ ] **5.1 C2Q-1 newline injection (D12).** In `serialization/ini.go` `Marshal`/`Write`/`writeUnit` return an error when any key or value contains `\n` or `\r`; propagate errors through `Transpile`/`WriteUnits`. Tests: the reproducer from the review (`MULTI: "a\n[Service]\nExecStartPre=/bin/evil"`) must produce an error naming the service and key. Also validate keys (no `=`, whitespace, brackets). Update README/mapping docs: multi-line values are rejected.
- [ ] **5.2 C2Q-2 input mutation.** `Transpile` must not modify its input project. Deep-copy the service (or at minimum copy `Secrets`/`Configs` before nil-ing) in `PremapSecrets`; stop writing `project.Services[name] = svc` back. Also fix MAP-32 (`Builds()` must not overwrite `build.Dockerfile` on the shared pointer; copy the struct). Test: call `Transpile` twice on the same project; outputs identical and input unchanged (`reflect.DeepEqual` against a clone made before).
- [ ] **5.3 Determinism (C2Q-8, MAP-13 ordering, MAP-31).** Sort keys before ranging in `transpile.go` (services, jobs, `secretUnitMap`), `mapper` (`Images`, `Builds`, `Networks`, `Volumes`, `Timers`, job `depends_on`), and warnings. Final `Transpile` result sorted by (type, name). Test: run `Transpile` 50 times on `testdata/multi-service.yaml` and a job fixture; all results byte-identical including warning order.
- [ ] **5.4 C2Q-4 empty project name.** Add one helper `unitPrefix(cfg)` in `opinionated` (and use it in `ApplyPrefix`, `containername.go`, `aliases.go`, `network.go`, `autons.go`, the job-skip check). Behaviour with empty project name must be defined: no double dash, `ContainerName` without leading `-`. Table test for empty, simple, hyphenated names, and `WithoutPrefix`.
- [ ] **5.5 C2Q-9 project name for network/volume names.** `LoadProject` must set the compose project name from `cfg.ProjectName` (compose-go `cli.WithName`) or from the compose file `name:`; `TranspileFile` falls back to the file's `name:` and then the directory. Test: two different project names produce different `NetworkName=`/`VolumeName=` values.
- [ ] **5.6 C2Q-14 INI parser.** `Unmarshal` must: trim whitespace around key and value, support `\` line continuation, skip `;` and `#` comments, treat an empty `Key=` as reset-the-list semantics (document), return `scanner.Err()`, raise the scanner buffer limit (≥ 1 MB). Preserve comments across `Unmarshal`→`Marshal` if feasible, else document the limitation in ARCHITECTURE.md and reconcile docs. Tests including a 100 KB value and user-edited files with comments.
- [ ] **5.7 C2Q-16 warnings API.** Return warnings to callers: add `TranspileWithWarnings` (or a result struct) without breaking the existing `Transpile` signature (keep `Transpile` as a thin wrapper). Move the fatal-warning check to after `opinionated.Apply`. Print `Warning.Since` where useful.
- [ ] **5.8 C2Q-15 `WriteUnits`.** Atomic writes (temp + rename), configurable mode with default 0644, honour unit metadata, test coverage from 0%.
- [ ] **5.9 MAP-29 extension values.** Convert extension values with an explicit type switch (`string`, bool, ints, floats, `[]interface{}` → multiple values); reject `nil` and nested maps with a clear error; reject newlines (D12).

Acceptance: injection test, double-`Transpile` test and determinism test exist and pass; `compose2quadlet` coverage root package ≥ 75%.

---

## Phase 6: Mapper semantics (`compose2quadlet/mapper`)

Branch `fix/phase-6-mapper`. For EVERY task: (a) write the expected Quadlet output from the systemd/Podman docs in a failing test first, (b) fix, (c) correct `doc/mapping.md`. Where a task says "tests encode the bug", change those tests. If unsure what Quadlet accepts, check the Podman `podman-systemd.unit(5)` man page and note the version in the doc. Findings: MAP-1 to MAP-33.

- [ ] **6.1 MAP-1 `MergeDirectives`.** Rewrite so repeated keys in `base` are preserved. Semantics: for each key present in `override`, replace all base directives with that key by the override ones; keys only in base stay as-is; order = base order then new override keys. Special case: list-valued keys listed in a package-level set (`Environment`, `Label`, `PublishPort`, `Volume`, `Mount`, `Tmpfs`, `Secret`, `Network`, `NetworkAlias`, `AddHost`, `Sysctl`, `PodmanArgs`, `DNS`, `Device`, `AddCapability`, `DropCapability`) append instead of replace when the extension uses a documented `+` form. DECISION default: replace (current documented behaviour in `mapping.md`); document it. Test: service with 3 labels, 2 env vars, 4 ports plus `x-container: {Timezone: UTC}` keeps all of them.
- [ ] **6.2 MAP-2 / MAP-3 / MAP-30 cron and timers (D11).** `cron.go`: weekday before date (`Sun *-*-* 03:00:00`), ranges `Mon..Fri`; `timer.go`: timezone appended last; support `@daily`/`@hourly`/`@weekly`/`@monthly`/`@yearly`/`@reboot` (`@reboot` → `OnBootSec=`); day-of-month plus day-of-week combination: systemd ANDs them, cron ORs them; either emit two `OnCalendar=` lines (OR semantics) or warn; reject out-of-range values; `*/2` invalid in day-of-week → error; month names and ranges; de-duplicate `dowNames`; remove the unused `max` parameter. Fix the tests at `cron_test.go:46,51` and `timer_test.go:83`.
- [ ] **6.3 MAP-4 / MAP-5 / MAP-6 restart policy.** `restart_policy.window` → no mapping, emit a warning (info level). `max_attempts` → `StartLimitBurst=<n>` and `StartLimitIntervalSec=` derived from `window` if given else leave systemd default; both go in `[Unit]`, not `[Service]` (check where `Service()` writes them). `restart: on-failure:N` → `Restart=on-failure` plus `StartLimitBurst=N` in `[Unit]`. Missing `condition` defaults to `any` → `Restart=always`. Top-level `restart:` is honoured when `restart_policy` has no condition. Tests per case.
- [ ] **6.4 MAP-7 `stop_grace_period`.** Emit integer seconds (`StopTimeout=30`), rounding up sub-second durations; fix `container.go:255` and `jobs.go:232`; fix `container_test.go:289`.
- [ ] **6.5 MAP-8 entrypoint and command.** Single-element entrypoint: as is. Multi-element: emit a JSON array string (`Entrypoint=["sh","-c","echo hi && exec nginx"]`) as Quadlet supports; the `PodmanArgs=--entrypoint` fallback must also use JSON. Share one helper between `container.go` and `jobs.go`. Same review for `Exec=` (MAP-24): do not wrap each argument in `'…'`; use systemd-compatible quoting (double quotes with `\"`/`\\` escapes, `%` → `%%`, `$` → `$$`); test an argument with `'`, spaces, `%`.
- [ ] **6.6 MAP-9 security options.** Parse `security_opt` entries accepting both `:` and `=` separators and `true`/`false`: `no-new-privileges[:true|=true]` → `NoNewPrivileges=true`; `no-new-privileges:false` → nothing; `label:disable`/`label=disable` → `SecurityLabelDisable=true`; `label:type:X` → `SecurityLabelType=X`; `label:level:X`, `label:filetype:X`; `seccomp:<path>`/`seccomp=<path>` → `SeccompProfile=`; `apparmor` → `PodmanArgs=--security-opt apparmor=…`; unknown → warning, never silently dropped. No directive may be emitted with an empty value (add an assertion in `Marshal`/`validation`: empty values for boolean keys are an error). Fix the tests that expect `NoNewPrivileges=`.
- [ ] **6.7 MAP-10 healthcheck.** `CMD-SHELL` string → `HealthCmd=<string>` unquoted shell string (Podman runs it via the shell); `CMD` array → JSON array form; `NONE`/`disable: true` → `HealthCmd=none`; `start_interval` → warning (different semantics) unless a startup check is configured; gate `HealthStartupInterval` etc. by Podman version warnings; reconcile the 4.5.0 vs 5.0.0 inconsistency in `mapping.md` using the man page. Fix `healthcheck_test.go:21`.
- [ ] **6.8 MAP-11 cgroup.** `cgroup: host|private` → `PodmanArgs=--cgroupns=<mode>` (or the Quadlet key `CgroupsMode=` if the man page says so; check), `cgroup_parent` → `Slice=` as the doc says. Fix `service_test.go:175`.
- [ ] **6.9 MAP-12 `dockerfile_inline`.** Warn and skip (consistent with `mapping.md:81`), or write to a temp Dockerfile in the output directory; choose warn+skip for now. Fix `build_test.go:70` and `jobs.go:699-701`.
- [ ] **6.10 MAP-14 refactor jobs onto shared code.** Make `jobs.go` use the same container/build/image mapping functions as services (`ContainerSpec`-style), so jobs get resource limits, healthcheck, secrets/configs, extensions, aliases, `ContainerName`, build args and warnings. Do this as pure refactor first (existing job tests green), then add missing-feature tests. Delete duplicated code. This also fixes MAP-15 (port formatting) and the `jobs.go` duplicates of MAP-7/8/21/24.
- [ ] **6.11 MAP-15 / MAP-16 ports.** One `formatPort` for services and jobs: keep protocol, bracket IPv6 host IPs (`[::1]:8081:81/tcp`; verify Quadlet accepts brackets, which it does for `PublishPort`), `HostIP` without published port → `ip::port`, `app_protocol` warning, `host_port` ranges. Test table.
- [ ] **6.12 MAP-17 volumes and mounts.** Anonymous volume `- /data` → `Volume=/data`; `type: image|npipe|cluster` → warning and skip; gate `Mount=`/`Tmpfs=` by Podman 4.5; handle `bind.create_host_path`; quote option values containing commas per Podman rules; reconcile `mapping.md` rows 158-163 with the code.
- [ ] **6.13 MAP-18 / MAP-19 configs and secrets.** `configs`: support `content:` and `environment:` via generated files/secrets or warn+skip explicitly; mount read-only; `uid/gid/mode` only where valid (use `Secret=` type=mount semantics or warn). `secrets`: never `nil, nil` silently: warn on `content:`/no source; fallback path (podman < 4.5) warns when `uid/gid/mode/x-type: env` are dropped; relative `target` gets the `/run/secrets/` prefix consistently; remove `os.Getenv` and file writes from the mapper (move to the orchestrator) if feasible, otherwise document why not.
- [ ] **6.14 MAP-20 resources.** `cpu_quota`/`cpu_period` → `CPUQuota=<quota/period*100>%` using the actual period (default 100000µs); never emit `0%`; `memswap_limit` → `MemorySwapMax = memswap_limit - mem_limit` (`-1` → `infinity`); do not emit duplicate `MemoryMax=` when both `mem_limit` and `deploy.resources.limits.memory` are set (prefer deploy, warn on conflict); `ulimits` -1 → container-side `Ulimit=<name>=-1:-1` (Quadlet `Ulimit=`), not systemd `Limit*`, per `mapping.md:444`; unknown ulimit names → error. Tests with the numbers from the review.
- [ ] **6.15 MAP-21 pull policy.** Map `always|missing|never|newer` to Quadlet `Pull=` values valid for the target Podman version; `daily|weekly|every_*|build` → warning, never passed through; keep `composePolicyToQuadlet` and the container path consistent (one function).
- [ ] **6.16 MAP-22 `image:` with `build:`.** The built image tag is `svc.Image` when given, else `<project>-<service>`; `Images()` must not emit a pull `.image` unit for services with `build:`. Test `image: myorg/api:1` + `build: .`.
- [ ] **6.17 MAP-23 `normalizeImage`.** Do not prefix names that contain a registry host (first path component has `.`/`:` or equals `localhost`); leave names containing `$` untouched.
- [ ] **6.18 MAP-25 network aliases.** Verify the Quadlet semantics of `NetworkAlias=` (applies to all networks listed with `Network=`), then emit plain aliases; if per-network aliases are needed, use `Network=<name>.network:alias=<a>`. Fix `container_test.go:565`. **[VM]** add to manual checklist.
- [ ] **6.19 MAP-26 silent drops.** Introduce one table of "unsupported compose keys" and emit a warning for each hit at transpile time (the keys listed in MAP-26). Implement `label_file` or remove it from `mapping.md`. Stop swallowing the Dockerfile `ReadFile` error in `build.go:45-46` (warn). Build secrets: emit `Secret=id=<name>,src=<source>` (check the `.build` man page; if unsupported, warn).
- [ ] **6.20 MAP-27 `service_healthy`.** The wait uses the actual container name (honour `container_name`), has a timeout, and warns when the dependency has no healthcheck.
- [ ] **6.21 MAP-28 / MAP-33 validation.** Update `knownContainerDirectives` / `knownUnitDirectives` / build lists from the man pages (add `PidsLimit`, `Secret`, `Ulimit`, `IgnoreFile`, `GlobalArgs`, `GroupAdd`; remove invalid `Internal=` from container list; remove `Restart=`/`WantedBy=` from unit list); unknown key warning level `Warning` (not "skipped"), message says it is still emitted; `warnP4Container` level `info`.
- [ ] **6.22 `mapping.md` pass.** Fix broken links (lines 17-21), remove non-compose fields from compose tables or move them to an "extension-only" table (`networks.dns`, `interface_name`, `disable_dns`, `delete_on_stop`, `volumes.uid/gid/copy/device/type`), network `Options=` version (code says 6.0.0), volume `driver_opts` mapping (`type`/`o`/`device` → `Type=`/`Options=`/`Device=`; implement in `volume.go`), the pseudo-quadlet naming in section 15-ish, jobs section (`Type=oneshot`, `Restart=no`: either generate or remove the claim), and the field counts in section 18 (compute with a script or remove).

Acceptance: every MAP finding is either fixed with a test or listed in the task status as "not reproducible"/"docs only". `go test ./compose2quadlet/...` green.

---

## Phase 7: Opinionated layer and pseudo units

Branch `fix/phase-7-opinionated`. Findings: C2Q-3, C2Q-5, C2Q-6, C2Q-7, C2Q-10 to C2Q-13, C2Q-17 to C2Q-21.

- [ ] **7.1 C2Q-3 references.** `ApplyReferences` rewrites only values that end with a generated unit suffix (`.container`, `.network`, `.volume`, `.image`, `.build`) or exactly match a known generated service name; leaves `*.target`, `*.service` (unless it is a generated container's service), `*.socket`, `*.mount` etc. alone. Handle the "already has the prefix" case by exact membership in the set of generated names, not `HasPrefix`. Tests: `After=network-online.target` unchanged; service named `app-db` in project `app` with `WithoutPrefix`.
- [ ] **7.2 C2Q-5 shared volumes.** `isSharedVolume`: strip exactly `cfg.FilePrefix + cfg.ProjectName + "-"` (via the helper from 5.4), or better, look up shared volumes from the pre-prefix project model. Test with project `my-proj`.
- [ ] **7.3 C2Q-6 volume options.** Parse `src:dst[:opts]` properly. Append `Z`/`z`/`idmap` to the third field with commas when options exist, else as `:<opt>`. `hasSELinuxContext` checks all comma-separated options. Tests: `/a:/a` → `/a:/a:Z`; `/a:/a:ro` → `/a:/a:ro,Z`; `/a:/a:ro,z` unchanged.
- [ ] **7.4 C2Q-7 / D10 jobs.** `ApplyInstall` and `ApplyAutoUpdate` skip job containers (`cfg.JobNames`). Test. **[VM]** confirm jobs no longer start at boot.
- [ ] **7.5 C2Q-10 pseudo secret ExecStart.** Build systemd `ExecStart` with a proper argument quoting helper (shared with 6.5): double-quote arguments containing whitespace or specials, escape `\`, `"`, `%`→`%%`, `$`→`$$`. Drop the `sh -c` wrapper where possible (`podman secret create --replace <name> <file>` can be exec'd directly). The `driver` source must read the value without relying on stdin from `/dev/null`: use `StandardInput=file:<path>` or `StandardInputText=`. Tests for paths with spaces, quotes and `%`.
- [ ] **7.6 C2Q-11 pseudo build.** `convertBuild` must handle every directive the mapper emits for `.build` (`Target`, `Label`, `Network`, `Secret`, `Pull`, `Arch`, `Variant` etc.). Unknown directive → warning (never silently dropped). Quote build args. Use the actual context path (absolute) instead of `.`. Fix `mapping.md`/ARCHITECTURE example `WorkingDirectory=./app` (must be absolute; C2Q-D9).
- [ ] **7.7 C2Q-12 pseudo network ordering.** Add `Wants=network-online.target` and `After=network-online.target` to pseudo image/build services; map `Retry`, `RetryDelay`, `TLSVerify`, `AuthFile` to `podman pull` flags.
- [ ] **7.8 C2Q-13 env-secret plaintext.** Add `ExecStartPost=-/usr/bin/rm -f <file>` to the pseudo secret unit that creates the secret from an env file; verify the orchestrator does not need the file afterwards (`pipeline.go:~360-392`). **[VM]** manual check.
- [ ] **7.9 C2Q-17 port offset.** Decide the rule (privileged = `< 1024`), implement for single ports, ranges and bare ports, document in README option text. Tests.
- [ ] **7.10 C2Q-18 / C2Q-19 / C2Q-20 dead code and validation.** Remove unused code in `autons.go`; make `ApplyAutoUpdate` skip `.cq-build` too; validate the AutoNS anchor against generated container names (error if missing); `idmap` detection must parse options, not substring-match; do not emit an empty `[Network]` section but still produce a valid default network unit (check Quadlet accepts it; if it needs a section, emit `[Network]` with no keys — test the serializer behaviour explicitly).
- [ ] **7.11 C2Q-21 binary paths.** Resolve `podman` and `sh` via configuration (`WithPodmanPath`, default `/usr/bin/podman`, and `/bin/sh`) rather than hard-coded literals scattered through pseudo units. Keep defaults so existing golden files do not change.

Acceptance: opinionated and pseudo packages' coverage does not drop; new tests for each task.

---

## Phase 8: Output and logger

Branch `fix/phase-8-output`. Findings: INT-9, INT-10, INT-19, INT-20, C2Q-D3.

- [ ] **8.1 INT-10 schemas.** `ExitedAt` becomes `*time.Time` (`omitempty`), `ExitCode` becomes `*int` (omit only when unknown), `RunData.Success` has no `omitempty`, nil slices always serialise as `[]` (use constructors or a custom marshal). Update `cockpit-comquad/src/types.ts` to match (`exited_at?: string`, `exit_code?: number | null`). Golden tests for each output type. Document the JSON schema (new section in ARCHITECTURE.md: every command's `data` shape, the error envelope, error-code list from D9).
- [ ] **8.2 INT-9 dead helpers.** Delete unused helpers (`FormatProjectList`, `FormatPS`, `FormatError`, `FormatErrorCode`, `PrintSuccess`) after `grep` confirms no non-test callers, or fix and use them. Adjust tests.
- [ ] **8.3 INT-19 logger.** Warnings, errors and progress go to stderr; data goes to stdout. Respect `NO_COLOR` only when non-empty; disable colour when stdout/stderr is not a TTY; read `NO_COLOR` once. `Error` in JSON mode writes JSON to stderr (or is returned to `main`, which prints the envelope; pick one and document). Add logger tests (quiet, JSON, colour).
- [ ] **8.4 INT-20 diff.** Use `-0,0` for empty-side hunks, emit `\ No newline at end of file`, label a missing file as `/dev/null` only when it does not exist, and avoid O(n·m) memory for large inputs (cap or use Myers diff). Tests with `patch`-compatible expectations.
- [ ] **8.5 Document the `COMQUAD_SECRET_ENV` protocol** (C2Q-D3) in `compose2quadlet/ARCHITECTURE.md` and `doc/comquad-secret.md`.

---

## Phase 9: Cockpit plugin (remaining)

Branch `fix/phase-9-cockpit`. Work in `cockpit-comquad/`. Findings: CKP-4, CKP-8 to CKP-11, CKP-13 to CKP-34, CKP-39, CKP-40, CKP-41 to CKP-43.

- [ ] **9.1 CKP-4 project identity.** Every `client.ts` command passes `--name <project.name>` (check each native command's flag name: `-n/--name`); `run` gets `--name` from Phase 4.5. Tests assert the spawned argv.
- [ ] **9.2 CKP-8 / CKP-18 / CKP-17 state handling.** Derive header badge/services/files from `viewData`; refresh the project list after actions; `loadData` toggles a "refreshing" flag without unmounting the page; dry-run fetch errors are shown; cancel stale dry-run requests with a request counter; disable Update while the preview is loading.
- [ ] **9.3 CKP-9 results.** Check `UpData.success`/`LifecycleData.success`, show errors, clear the 2 s timer on unmount/cancel; call `checkComposeFile` before deploy.
- [ ] **9.4 CKP-10 directory picker.** List only directories (`find "$dir" -maxdepth 1 -mindepth 1 -type d -printf '%f\n' | sort` or `ls -1p` filtered), start at `cockpit.user().home`, ignore stale responses, fix `useEffect` deps, make rows keyboard-accessible (`role=button`, `tabIndex=0`, Enter/Space) (CKP-25), fix `Current path::` (CKP-24).
- [ ] **9.5 CKP-11 `.pot` extraction.** Replace the `po-pot` Makefile rule with `xgettext --language=JavaScript --keyword=_ --from-code=UTF-8` (works for `.ts/.tsx` with `--language=JavaScript`; if JSX confuses it, extract with a small Node script using regexes for `_('...')` with single/double quotes and template literals). Regenerate `comquad.pot`, then `msgmerge --update` all 20 `.po` files so the 10 missing Jobs strings appear (untranslated). Fix `POTFILES.in`. Add a test that fails when a `_()` string in `src/` is missing from the `.pot`.
- [ ] **9.6 CKP-14/15 PatternFly 6.** Replace `--pf-v5-global--*` variables with PF6 tokens (`--pf-t--global--*`), replace `PageSection variant='light'` with the PF6 equivalent (`hasBodyWrapper`/default), `FormGroup helperText` → `FormHelperText`/`HelperText`. Check every import against PF6 exports with `npx tsc --noEmit`. **[VM]** visual check.
- [ ] **9.7 i18n polish (CKP-7 remaining, CKP-21, CKP-22, CKP-23, CKP-24).** Translate dynamic statuses with explicit msgids; remove `(-d flag)` from the UI text (and update all `.po` msgids via `msgmerge` — mark old translations fuzzy-free by editing msgids consistently); put colons inside translated strings; make `_()` throw/warn in dev when misused.
- [ ] **9.8 CKP-16/19/20 small UI.** Clear preview when the path changes; add in-flight state and disable double clicks for job Run, show result; port links use `window.location.hostname` when `host_ip` is `0.0.0.0`/`127.0.0.1`/`::`, bracket IPv6, skip links when `host_port` is 0.
- [ ] **9.9 CKP-27 types and lint.** One `declare` for the `cockpit` global in `src/cockpit.d.ts`, imported via `tsconfig` `include`; remove the duplicate `declare global` blocks; add a `"typecheck": "tsc --noEmit"` script; fix invalid test mock shapes in `test/`; run `eslint` and fix indentation (CKP-26) with `eslint --fix` in a dedicated commit; fix `jsx-a11y` findings; stylelint: remove the script/devDeps if there are no CSS files (CKP-31).
- [ ] **9.10 CKP-28/29 cleanup.** Remove unused exports and duplicate constants in `utils.ts`/`client.ts` (confirm with grep), fix `toggleSetItem`, `runComquad` API takes args without the program name, do not cache the fallback binary path when no candidate exists.
- [ ] **9.11 CKP-30/32/33/34 build files.** `cockpit-comquad/Makefile`: `npm ci`, `ln -sfn`, complete `.PHONY`, correct `test-browser-image` context, replace `grep -P` usage (made obsolete by 9.5). `package.json`: pin or consistently range dev dependencies, align version with the project version (or note independent versioning in README), engines `node >= 20` (verify vitest/stylelint requirements first). `build.js`: watch mode copies static files, `dist/` is cleaned before build, production flag controls minify/sourcemap and the release workflow sets it. `manifest.json`: add `requires` with the minimum Cockpit version after checking what Cockpit versions support the used APIs.
- [ ] **9.12 CKP-35/36/37 browser tests.** Fix the Containerfile and runner so systemd is PID 1 (mirror what Phase 10.1 does for the Go integration image), create a real test user with a password and log in as that user, replace `time.sleep` with explicit waits, replace the `"up"` substring assertion with an element-level assertion, and stop swallowing login exceptions. **[VM]**
- [ ] **9.13 CKP-39/40 unit tests.** Add tests: `client.ts` (`findComquad`, `runComquad` success/error/JSON-error, `parseResponse`, argv construction for every exported function); `ProjectDetail` (update/stop/remove modals, dry-run preview, job Run, port links, resource modal); `StackDeploy` (type path, preview, deploy success and failure, picker open). Remove unused imports in `StackDeploy.test.tsx`.
- [ ] **9.14 CKP-41/42/43 docs.** Correct `README.md` (what the UI actually offers; CLI commands used; Node version; translation workflow with `msginit`; install steps), `TESTING.md` (test counts computed by running the suite, LINGUAS/`.pot` facts, translation build description, make target names) — generate counts from commands, do not hand-type them.

---

## Phase 10: Build, release, CI and integration tests

Branch `fix/phase-10-release`. Findings: BLD-4 to BLD-17, CKP-3, CKP-13, BLD-8.

- [ ] **10.1 BLD-4 make the integration suite run.**
  - `tests/integration/Containerfile`: install a pinned Go toolchain (official tarball matching `go.mod`'s `go` line, checksum verified) instead of Fedora's `golang`, set `GOTOOLCHAIN=local`; install systemd, podman, dbus; `CMD ["/sbin/init"]`.
  - `Makefile` `integration*` targets: start the container detached with `--systemd=always` (or `--privileged` as needed), wait for `systemctl is-system-ready` (or a bounded poll), run `podman exec … go test -tags integration ./tests/integration/... -count=1`, then stop and remove the container (trap on failure).
  - Add `CQ_REQUIRE_SYSTEMD=1`: `helpers.SkipIfSystemdUnavailable` calls `t.Fatal` instead of `t.Skip` when it is set; the Makefile sets it.
  - Remove or fix `tests/integration/entrypoint.sh` (BLD-4): delete if unused after the above.
  - **[VM]** run it for real; paste the summary (pass/fail/skip counts) in the PR description. A run with skips > 0 is a failure.
- [ ] **10.2 Fix the tests that use non-existent flags.** `pull_compose_test.go:71-181` and `jobs_test.go:170-175`: replace `--name`, `-y`, `--no-diff` for `comquad compose …` with `-p` and the supported flags; `provider_mode_test.go`: add real tests for `compose build`, `compose logs -f`, `compose down -v`, and env-var provider mode per D5. Fix mixed indentation (BLD-17) via gofmt (done in Phase 0 for Go files).
- [ ] **10.3 BLD-7 cross-compile for the container.** Add `make build-linux` (`CGO_ENABLED=0 GOOS=linux GOARCH=<container arch>`), used by `integration*` targets. Document in DEVELOPMENT.md.
- [ ] **10.4 BLD-5 / CKP-3 cockpit package path.** In `.github/workflows/release.yml` extract so that `manifest.json` lands directly in `cockpit-dist/` (e.g. `--strip-components=2 … cockpit-comquad-*/dist/`), or point goreleaser `src` at `./cockpit-dist/dist/`; pick one and make `DEVELOPMENT.md`'s local snapshot steps identical. Add a CI step that lists the built package contents and fails if `usr/share/cockpit/comquad/manifest.json` is missing (`rpm -qlp`, `dpkg -c`). **[VM]**
- [ ] **10.5 BLD-6 `meta: true`.** Run `goreleaser release --snapshot --clean` (needs goreleaser) and inspect `dist/cockpit-comquad*.rpm` with `rpm -qlp`. If the package is empty or missing files, remove `meta: true`; fix the ARCHITECTURE.md:437 explanation either way. If goreleaser is not available, leave the item open with a note.
- [ ] **10.6 BLD-10 Homebrew vs draft release.** Choose one: set `release.draft: false` (publish on tag), or keep draft and gate the cask publication with `skip_upload: auto`/a separate workflow step after the release is published. Document the manual steps in DEVELOPMENT.md.
- [ ] **10.7 BLD-11 completion install path.** Use `packager`-specific `contents` entries: deb → `/usr/share/zsh/vendor-completions/_comquad`, rpm → `/usr/share/zsh/site-functions/_comquad`. Bash/fish paths verified for both formats too.
- [ ] **10.8 BLD-12 CI.**
  - `.github/workflows/test.yml`: Go job (build, vet, gofmt, test, race with coverage in ONE `go test -race -coverprofile` invocation instead of three runs), `go mod tidy` drift check (`go mod tidy -diff` where supported, else tidy then `git diff --exit-code go.mod go.sum`), Cockpit job (`npm ci`, `npm run lint`, `npx tsc --noEmit`, `npm test`, `node build.js`), and an optional manually-triggered integration job.
  - `release.yml`: depends on tests (`needs` or call the test workflow with `workflow_call`), Node version ≥ 20, `NODE_ENV=production` for the cockpit build, remove unused `fetch-depth`/`TARBALL`.
- [ ] **10.9 BLD-14 / BLD-15 goreleaser hygiene.** Remove the Windows `format_overrides`, remove `before.hooks: go mod tidy` (CI checks tidy instead), build the cockpit package once as `all`/`noarch` (nfpm `arch: all`/`noarch`) instead of per architecture, fix `.Arch` mapping (`x86_64`, `aarch64`, etc. via `file_name_template` overrides), make the Homebrew/CHANGELOG/TODO architecture statements match what is actually built (riscv64 included or excluded consistently).
- [ ] **10.10 BLD-8 / README Go version.** README requirement line → "Go 1.26 or newer when building from source" (read the real minimum from `go.mod`); CHANGELOG line 529 wording; DEVELOPMENT.md. Add a CI check that README's Go version equals `go.mod`'s major.minor (simple script in `scripts/`).
- [ ] **10.11 BLD-16 / BLD-18 / BLD-19 / BLD-20 / BLD-21 / BLD-22 / BLD-23 docs** (see Phase 11 for the editing rules). Do them here only if they relate to files changed in this phase; otherwise leave for Phase 11.

---

## Phase 11: Documentation consistency pass

Branch `fix/phase-11-docs`. Edit docs only. Rule: every statement you change must be checked against the code or a command output first; counts and versions come from commands, not memory.

- [ ] **11.1 README.md.** Requirements (Go; Podman stays "4.4 or newer", reword the "(4.8+ recommended for native `.image` quadlet support)" note to also mention `.build` needs 5.2 and that older versions use the fallback), compose-mode semantics (D4), provider section (D5), `exec` flags (`-t` default, `--tty=false`) (BLD-23), exit codes, `--json` support matrix, `-v` removal note, non-TTY behaviour (4.9), packaging install paths.
- [ ] **11.2 ARCHITECTURE.md.** File tree (`compose_run.go`, `run.go`, `compose_flags.go` description), rollback guarantees (accurate after 3.3), state file schema (fields, permissions 0700/0600, locking, regenerate behaviour), JSON schema and error codes (8.1), unit ownership (3.1), subuid allocation (3.6), packaging section (cosign claim removed unless implemented, `meta` explanation, cockpit layout), test counts via commands (BLD-19), supported commands table includes `run`.
- [ ] **11.3 compose2quadlet docs.** `README.md` (ConvertPseudoUnits signature, secret mount name/target (C2Q-D2), stdlib-only claim scoped, job network claim (C2Q-D7), `WithInfo`/warnings API (C2Q-D10), multi-line values rejected), `ARCHITECTURE.md` (the long list in C2Q-D5: duplicate `.cq-secret`, prefix mutation wording, `UnitType` comment, `cfg.Warn`, testdata tree, default network name, label rows, step-6 order and stray `│`; Tier 0 spec vs actual `Marshal` (C2Q-D6); env-secret `ExecStart` examples (C2Q-D4); absolute `WorkingDirectory` (C2Q-D9)), `doc/comquad-secret.md` (paths C2Q-D11, URL C2Q-D12, `COMQUAD_SECRET_ENV`), `doc/mapping.md` (done in 6.22; verify once more).
- [ ] **11.4 CHANGELOG.md.** Add `[0.5.4]` link and fix compare links (`[Unreleased]` from the latest tag, `[0.1.2]` from `v0.1.1`); decide whether `v0.1.1` and `v0.4.2` need sections (add short ones from `git log` if so); resolve the "Test files need updates (pending)" line against reality; fix "trixi" → "trixie"; add entries for every user-visible change from this plan under `[Unreleased]` (Added/Changed/Fixed/Removed).
- [ ] **11.5 TODO.md and ROADMAP.md.** Move completed checklists out of TODO.md (to CHANGELOG or delete), remove the non-existent `ports_test.go` entry, update the compose flag table; ROADMAP: current horizon, remove podlet/`internal/graft` references, fix typos ("compatability" → "compatibility", "syntex" → "syntax"), make it consistent with TODO and CHANGELOG.
- [ ] **11.6 DEVELOPMENT.md.** Release process (`git tag vX.Y.Z` example uses the next real version), what CI runs (accurate after 10.8), local snapshot build instructions (identical to CI layout), how to run integration tests (10.1), how to run Cockpit tests/translations.
- [ ] **11.7 Link check.** Run a markdown link checker over all `*.md` (for example `npx markdown-link-check`) and fix or remove dead links (including `compose2quadlet/doc/mapping.md` lines 17-21). Do not add the checker to CI unless asked.

---

## Phase 12: Final verification

- [ ] **12.1** Full Go gate including `-race`, `go vet -tags integration ./tests/...`, `gofmt -l .` empty.
- [ ] **12.2** Cockpit gate (section 1).
- [ ] **12.3** `go build -o /tmp/cq ./cmd/comquad` then run the smoke list: `/tmp/cq --version`, `/tmp/cq compose build --help`, `/tmp/cq compose logs --help`, `/tmp/cq compose down --help`, `PODMAN_COMPOSE_PROVIDER=comquad /tmp/cq --version`, `PODMAN_COMPOSE_PROVIDER=comquad /tmp/cq list --help`. Every command must exit 0 and print help. Remove `/tmp/cq` afterwards.
- [ ] **12.4** Work through the manual VM checklist (section 14). Anything unchecked must be listed in the final report as "not verified".
- [ ] **12.5** Re-read `REVIEW.md` finding by finding and fill the traceability table (section 15): fixed / docs-only / not reproducible / deferred, with the commit hash.
- [ ] **12.6** Write the final report: what changed, what was deferred and why, anything surprising. Do not push; the user decides.

---

## 13. Deferred / out of scope (do not start without asking)

- Implementing `up --build`, `--force-recreate`, `--no-recreate`, `--remove-orphans`, service filters (D6 only makes them fail loudly).
- Value-level merge of repeated Quadlet keys in reconcile (INT-12) — document the directive-level limitation in ARCHITECTURE.md instead.
- Rewriting the integration test strategy beyond Phase 10.1/10.2.
- Any change to the project's public library API beyond what 5.7 adds (additive only).

---

## 14. Manual VM checklist (cannot be proven by unit tests)

Status after Phase 12 (test machine: Bazzite, podman 6.2.0):

9. ✅ `make integration` root variant — **all tests pass in a fresh
   container (5m48s, zero skips)**; the rootless variant is deferred with
   documented environmental causes (DEVELOPMENT.md).

Not verified this session (need a follow-up session or dedicated host):

1. Two sibling projects (`app`/`app-db`) deployed side by side and updated
   in one — covered by unit regression tests (3.1), not re-run manually.
2. `comquad compose build` / `compose logs -f` / `compose down -v` /
   docker-compose symlink / `podman compose` provider flows end-to-end —
   covered by the root integration suite (provider_mode tests green), not
   repeated manually.
3. A weekday + timezone cron job verified via `systemctl --user
   list-timers` / `systemd-analyze calendar` — the calendar format is
   covered by mapper unit tests (6.2), not checked against live systemd.
4. `restart_policy`, `stop_grace_period`, multi-arg `entrypoint`,
   `security_opt`, healthcheck values in `podman inspect` /
   `systemd-analyze verify` — unit tests only.
5. Jobs do not start at boot (`list-unit-files` check) — covered by
   unit tests (D10), not live-verified.
6. Secret flows end-to-end with plaintext file removal — integration
   suite covers env/file secrets (root variant green), not re-run manually.
7. AutoNS: two stacks with non-overlapping ranges on a real host — not
   verified (no `containers` subuid entry configured during this session).
8. Cockpit RPM/DEB install on a real host + German locale + Jobs tab —
   browser suite is green (11/11), package contents verified via
   goreleaser snapshot; a real-machine RPM/DEB install was not performed.
10. `regenerate` after corrupting `projects.json` on a real host —
    unit tests cover corrupt/empty/null state files (3.4), not
    live-verified.
11. Podman 4.4–4.7 host for the `.cq-image`/`.cq-build` fallback — no
    such host available; not verified.

---

## 15. Status and traceability

Executor: update this table as you go.

| Phase | Branch | Status | Notes |
|-------|--------|--------|-------|
| 0 Baseline and formatting | fix/phase-0-baseline | done | 52 files gofmt'd; CI gofmt step added |
| 1 CLI crashers | fix/phase-1-cli | done | 1.1–1.7 complete; gate + race green |
| 2 Cockpit crashers | fix/phase-2-cockpit-crashers | done | 2.1–2.5 complete; VM item (German language) pending |
| 3 State and data integrity | fix/phase-3-state | done | 3.1–3.12 complete; gate + race green |
| 4 Orchestrator and CLI behaviour | fix/phase-4-orchestrator | done | 4.1–4.16 complete; gate + race green |
| 5 Transpiler core | fix/phase-5-transpiler-core | done | 5.1–5.9 complete; gate + race green |
| 6 Mapper semantics | fix/phase-6-mapper | done | 6.1–6.22 complete; gate + race green |
| 7 Opinionated and pseudo | fix/phase-7-opinionated | done | 7.1–7.11 complete; gate + race green |
| 8 Output and logger | fix/phase-8-output | done | 8.1–8.5 complete; gate + race green |
| 9 Cockpit remaining | fix/phase-9-cockpit | done | 9.1–9.14 complete (CKP-1–44); browser suite 11/11 green (3 consecutive runs on the test machine) |
| 10 Release, CI, integration | fix/phase-10-release | done (rootless deferred) | 10.1–10.8 done; **root variant fully green in a fresh container, 5m48s, zero skips**; 10.4–10.7 verified/closed; rootless variant blocked by nested-container environment issues (documented in DEVELOPMENT.md, deferred with follow-up pointers) |
| 11 Docs | fix/phase-11-docs | done | 11.1–11.7 complete (commit 8a03545); README JSON/exit-code/non-interactive sections, ARCHITECTURE state schema + ownership, compose2quadlet Tier-0 spec corrected, CHANGELOG links + missing sections, TODO/ROADMAP collapsed, cockpit counts from commands, link check clean |
| 12 Final verification | n/a | gates done | Go gate incl. -race green; cockpit gate green (124 tests, tsc, eslint, build); CLI smoke list all OK (compose build/logs/down --help, provider --version/list); VM checklist: integration root suite green, other manual items not verified (see notes) |

Finding coverage (finding → task). Anything not listed here is a Low/Docs item covered by the phase named in its `REVIEW.md` section; if you finish a phase and a finding from that area is untouched, add a task for it or mark it deferred with a reason.

| Findings | Task(s) |
|----------|---------|
| CLI-1, CLI-2, CLI-3 | 1.1 to 1.3 |
| CLI-4 | 1.4 |
| CLI-5 | 4.4 |
| CLI-6 | 4.2 |
| CLI-7, CLI-8 | 4.3 |
| CLI-9 | 4.1 |
| CLI-10 | 4.14 |
| CLI-11, CLI-12 | 1.5, 1.6 |
| CLI-13 | 4.6 |
| CLI-14 | 4.5 |
| CLI-15 | 4.7 |
| CLI-16 | 4.8 |
| CLI-17 | 4.9 |
| CLI-18 | 4.10 |
| CLI-19, CLI-20, CLI-31 | 4.11 |
| CLI-21 | 4.12 |
| CLI-22 | 4.13 |
| CLI-23 to CLI-28 | 4.15 |
| CLI-29 | 1.2 |
| CLI-30 | 3.5 |
| INT-1 | 3.1 |
| INT-2 | 3.4 |
| INT-3, INT-4 | 3.2, 3.3 |
| INT-5 | 3.5 |
| INT-6 | 3.6 |
| INT-7 | 3.7 |
| INT-8 | 3.8 |
| INT-9, INT-10 | 8.1, 8.2 |
| INT-11, INT-13 | 3.9, 3.10 |
| INT-12 | deferred (13) |
| INT-14 to INT-18 | 3.11, 3.12 |
| INT-19, INT-20 | 8.3, 8.4 |
| C2Q-1 | 5.1 |
| C2Q-2 | 5.2 |
| C2Q-3 | 7.1 |
| C2Q-4 | 5.4 |
| C2Q-5, C2Q-6 | 7.2, 7.3 |
| C2Q-7 | 7.4 |
| C2Q-8 | 5.3 |
| C2Q-9 | 5.5 |
| C2Q-10 to C2Q-13 | 7.5 to 7.8 |
| C2Q-14 | 5.6 |
| C2Q-15, C2Q-16 | 5.8, 5.7 |
| C2Q-17 to C2Q-21 | 7.9 to 7.11 |
| C2Q-22 | covered by tests in 5.x/7.x |
| C2Q-D1 to D12 | 11.3, 8.5 |
| MAP-1 | 6.1 |
| MAP-2, MAP-3, MAP-30 | 6.2 |
| MAP-4 to MAP-6 | 6.3 |
| MAP-7 | 6.4 |
| MAP-8, MAP-24 | 6.5 |
| MAP-9 | 6.6 |
| MAP-10 | 6.7 |
| MAP-11 | 6.8 |
| MAP-12 | 6.9 |
| MAP-13 | 5.3, 6.10 |
| MAP-14, MAP-15 | 6.10, 6.11 |
| MAP-16, MAP-17 | 6.11, 6.12 |
| MAP-18, MAP-19 | 6.13 |
| MAP-20 | 6.14 |
| MAP-21 | 6.15 |
| MAP-22, MAP-23 | 6.16, 6.17 |
| MAP-25 | 6.18 |
| MAP-26 | 6.19 |
| MAP-27 | 6.20 |
| MAP-28, MAP-33 | 6.21 |
| MAP-29, MAP-31, MAP-32 | 5.9, 5.3, 5.2 |
| MAP docs | 6.22 |
| CKP-1, CKP-2 | 2.1, 2.2 |
| CKP-3 | 10.4 |
| CKP-4 | 9.1 |
| CKP-5 | 2.4 |
| CKP-6, CKP-7 | 2.5, 9.7 |
| CKP-8 to CKP-10 | 9.2 to 9.4 |
| CKP-11 | 9.5 |
| CKP-12 | 2.3 |
| CKP-13 | 10.8 |
| CKP-14 to CKP-34 | 9.6 to 9.11 |
| CKP-35 to CKP-37 | 9.12 — done. Root cause of the green-suite blocker: cockpit embeds plugin pages in an iframe, so the tests were searching the shell document only. Fixed by switching into the plugin frame before lookups, retrying + verifying login (title contains `user@host`), matching tab buttons on string value, and auto-detecting XPath/CSS in `wait_for_element`. 11/11 pass, three consecutive runs verified on the test machine (rootful `cockpit-comquad-test` container, systemd PID 1, rootless podman deploy as `cqtest`). |

### Phase 9 verification notes (test machine, Bazzite, podman 6.2.0)

- `comquad-test:latest` and `cockpit-comquad-test:latest` build from the repo.
  The host user needed a `/etc/subuid`/`/etc/subgid` entry (`inoriol:524288:65536`)
  plus `podman system migrate` for rootless image builds to unpack layers.
- The test container is run **rootful** (`sudo podman run … /sbin/init`,
  privileged + `--cgroupns=host`): rootless-in-container podman (`newuidmap`)
  failed with EPERM when the outer container ran rootless.
- Browser suite root causes fixed in 9.12: (1) plugin pages render inside a
  cockpit iframe (`iframe[name='cockpit1:localhost/comquad']`) — all lookups
  must switch frames; (2) login under headless chromium is flaky (~50% in
  debug runs) — now verified by title and retried; (3) PatternFly tab text
  sits in a nested span, so `//button[contains(text(), …)]` never matched.
- Unit-test suite in the container: 124 vitest tests pass locally; browser
  suite: 11/11 pass, 3 consecutive green runs (~50 s each).
- Orphan fix picked up on the way: a fresh user account without
  `~/.config/systemd/user` no longer fails the deploy
  (`collectProjectFiles` treats a missing dir as empty; regression test).
- Gotcha: the prebuilt `comquad` binary mounted into the container was stale
  (built before the unit-dir fix); always `make build` + re-sync before runs.

### Phase 10 verification notes (test machine, day 2; session ended mid-investigation)

State: `make integration` root variant = **80/81 pass** in a fresh container.
Remaining problems, in priority order:

1. **TestProfiles_ProfileChange fails and appears to hang the run.**
   - Failure (reproduced, deterministic): the second `up` (profile removed)
     detects changes and correctly refuses on non-interactive stdin
     ("re-run with --no-diff") per the CLI-17 contract — the test needs
     `--no-diff` on both `up` calls in `tests/integration/profiles_test.go`
     (line ~77 and ~82). NOT YET COMMITTED.
   - Hang (unconfirmed): in full fresh-container runs the package hits its
     30m ceiling right after this failure with no further test output. Working
     theory: the failing test's `down -y` cleanup hangs on D-Bus unit stops
     (5-min StartUnit/RestartUnit timeouts × several units). Reproduction
     (run inside the integration container as root):
     ```bash
     mkdir -p /tmp/pc && cd /tmp/pc && cat > compose.yaml <<'EOF'
     name: pc
     services:
       web:
         image: docker.io/library/nginx:alpine
         ports: ["8084:80"]
       debug:
         image: docker.io/library/alpine:latest
         command: ["sh", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
         profiles: [debug]
     EOF
     comquad up --no-diff -n pc            # OK
     comquad up -n pc                      # refuses (non-TTY), exit 1
     time comquad down -y -n pc            # suspect: does this hang?
     ```
2. **Rootless variant never ran** — `make integration` aborts when the root
   variant fails, so `integration-rootless` is unverified. After fixing (1),
   check the rootless store pre-pull and subuid behaviour.
3. **Suite duration** — ~20 min warm, >30 min in a fresh container before the
   hang. If (1) fixes the hang, re-measure; consider a `-run` split or a
   faster fixture image if it stays above 30 min.

### Phase 10 verification notes (test machine, day 3)

Both problems from day 2 are resolved. Root suite: **all tests pass in
5m48s** in a fresh container (`ok … tests/integration 333.081s`,
`CQ_REQUIRE_SYSTEMD=1`, zero skips).

- **The "hang" was `TestEdit_NoReload_OpensWithoutRestart`.** The test's
  comment claimed `EDITOR=true` but never set it, so `comquad edit`
  auto-picked `vi`. vi hangs forever when stdout/stderr are pipes and stdin
  is not a terminal: it rewires its own fd0 to the stderr pipe's read end
  and blocks in `pselect6` (reproduced with a minimal Go runner locally and
  in the container; with file redirects vi exits on EOF instead). Fixed in
  commit `58a70f6`: `edit` fails fast when EDITOR is unset and stdin is not
  a terminal, and the test sets EDITOR=true. This also protects headless
  `comquad edit` from scripts/CI/cockpit.
- `TestProfiles_ProfileChange` fix committed as `dae5808` (`--no-diff` on
  both `up` calls per the CLI-17 contract).
- Day 2's "second up hangs in down -y" theory was wrong — the hang was the
  edit test eating the remaining package budget.
- Suite duration after the fix: ~6 min (was believed to be 20+ min; the
  hang dominated earlier measurements).
- Release-pipeline items closed: `meta: true` verified non-empty with a
  goreleaser snapshot (both formats ship `manifest.json` at the right path,
  arch `all`); release publishes immediately instead of drafting (cask URLs
  resolved); CI workflow state confirmed complete.
- **Rootless variant status (deferred, environmental).** Two independent
  nested-container issues, documented in DEVELOPMENT.md:
  1. rootless podman inside a rootless-outer container fails at
     `newuidmap` (EPERM) → the Makefile now runs integration containers
     rootful (`sudo -n podman`; passwordless podman sudoers entry added on
     the test machine) — commits `c81f4b1`, `c8c57c0`.
  2. even rootful-outer, the comquad-generated container unit takes ~30 s
     to reach active state for testuser. A bare rootless
     `podman run --rm alpine true` is fast (~0.5 s), so the delay is in
     the unit path beyond a bare run — most likely the
     `Network=`/published-port setup in nested rootless mode. The unit
     runs (journal confirms nginx active the whole time) but misses the
     helper's 30 s `AssertUnitActive` window, so ~12 tests fail with
     "did not reach state active within 30s". Follow-up if this matters:
     bisect the unit directives (network publish vs dependencies) with
     `systemd-analyze`/journal timestamps, or raise the rootless poll
     deadline.
- Debug-container lesson: systemd-as-PID1 containers die (SIGINT →
  ctrl-alt-del) when an attached `podman exec` ssh session is interrupted;
  run long suites detached (nohup) and keep debug execs short. Also: two
  image stores exist (root vs user) — the rootless-store image has only
  `/usr/local/go/bin` Go, so `su - testuser` login shells need that PATH
  entry (fixed in the Makefile rootless target).

Real code bugs found and fixed by running the suite (all committed on
`fix/phase-10-release`):

- `exec web -- cmd` passed the `--` separator to podman.
- Compose-spec `secrets.<name>.environment:` secrets were dropped as "inline
  content" (compose-go resolves them into `Content` while keeping
  `Environment`); only literal `content:` stays unsupported.
- An empty selinuxfs mount (containerized view) was treated as SELinux
  enabled, injecting `:Z`/`:z` podman could not honor.
- `ps -a` could never show exited containers (quadlet `--rm` removes them);
  stopped units are now synthesized from systemd state, and `created_at`
  became optional in the ps JSON (cockpit `types.ts` updated).

Test-only fixes: `sleep infinity` fixtures stop cleanly (PID 1 SIGTERM
semantics), `-y` on test cleanups, provider-mode assertions follow the
INT-19 stream split, secret mount paths use the compose name (C2Q-D2
behaviour), `podman secret inspect` driver is nested under `Spec.Driver`,
volume/network name expectations use compose-go naming, stale provider
flags (`--no-diff`) removed, help-text assertion updated, edit fixture no
longer corrupts its `Image=` reference.

Environment notes for future sessions:
- Sync with `rsync -a --delete … ./ inoriol@…:~/comquad/` (a bare
  `rsync -a tests/integration …:~/comquad/` lands in `~/comquad/integration`
  and silently no-ops the real target).
- The comquad binary inside a debug container must be re-`podman cp`ed after
  every code change; `go test` recompiles from /workspace automatically.
- If a debug session pruned podman networks, systemd-side `.network` units
  stay active (oneshot+RemainAfterExit) and later `up`s fail with
  "network not found" — stop the units (`clean2.sh`) before pruning.
- Sudo over non-tty ssh needs `echo pass | sudo -S` per call; merge the
  prompt line carefully (it eats the first output line when grepping).
| CKP-39, CKP-40 | 9.13 |
| CKP-41 to CKP-44 | 9.14, 10.4 |
| BLD-1 to BLD-3 | 1.x (duplicates of CLI-1/2/3) |
| BLD-4 | 10.1, 10.2 |
| BLD-5, BLD-6 | 10.4, 10.5 |
| BLD-7 | 10.3 |
| BLD-8 | 10.1, 10.10 |
| BLD-9 | 1.7 |
| BLD-10 | 10.6 |
| BLD-11 | 10.7 |
| BLD-12 | 0.3, 10.8 |
| BLD-13 | 9.11 |
| BLD-14, BLD-15 | 10.9 |
| BLD-16 to BLD-23 | 10.11, 11.x |
