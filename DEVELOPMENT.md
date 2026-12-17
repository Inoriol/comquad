# Development Reference

This document contains implementation details that are useful when changing comquad but are not needed to understand its high-level architecture.

## Package Responsibilities

### `cmd/comquad`

Defines the Cobra commands and their flags. Commands construct an orchestrator and pass command-specific options to it. The root command owns the persistent `--quiet`, `--verbose`, and `--json` flags.

### `compose2quadlet`

Loads Compose files through compose-go/v2, maps Compose resources to structured Quadlet units, applies conversion rules, and serializes the result. See its [architecture guide](./compose2quadlet/ARCHITECTURE.md) for package-level details.

### `internal/orchestrator`

Coordinates the deployment pipeline and implements project operations. The main responsibilities are:

- Reading the Compose file and invoking transpilation
- Computing and applying reconciliation plans
- Setting `Policy=` on `.image` units based on `--pull` flag
- Starting `.image` units via systemd to pull images
- Starting `.build` units via systemd to build images
- Starting, stopping, and restarting container units
- Resolving service names for command arguments
- Implementing logs, exec, view, edit, and project recovery

### `internal/reconcile`

Owns change detection independently from deployment side effects:

- `Compute` creates a read-only plan.
- `MergeUnit` performs directive-level three-way merging.
- `Apply` writes files, updates baselines, removes stale files, and rolls back touched files when possible.
- Diff rendering turns plans into human-readable output.

The plan/apply split is important: dry runs and confirmation prompts must be able to inspect changes without modifying the host.

### `internal/deploy`

Provides systemd D-Bus communication, Podman queries, target-directory selection, and project state storage. It also defines the interfaces used to replace external services in tests:

- `SystemdClient` abstracts the D-Bus operations used by the orchestrator.
- `StateStore` abstracts project state operations.

File storage follows the XDG Base Directory Specification:

- `XDG_STATE_HOME` (`~/.local/state` by default): Project state (`projects.json`) and baseline files.
- `XDG_DATA_HOME` (`~/.local/share` by default): Secret files (podman < 4.5.0 fallback).
- `XDG_CACHE_HOME` (`~/.cache` by default): Build cache for patched Dockerfiles.
- `XDG_RUNTIME_DIR` (`/run/user/<uid>` by default): Runtime secrets (environment secrets staged for podman secret create) in rootless mode.
- `XDG_CONFIG_HOME` (`~/.config` by default): Quadlet files and systemd unit files.

### `internal/logger`

Implements normal, verbose, quiet, and error output. `NO_COLOR` disables ANSI color output. Errors always go to stderr; quiet mode suppresses non-error output.

### `internal/output`

Provides JSON output formatting for machine-readable command output. Key components:

- `schemas.go` — JSON schema definitions with versioned API envelope
- `formatter.go` — `PrintJSON()`, `PrintError()`, and mode management via `SetJSONMode()`/`IsJSONMode()`

To add JSON support to a command:

1. Define the output struct in `schemas.go` (e.g., `ViewData`)
2. In the command or orchestrator method, check `output.IsJSONMode()`
3. Convert internal types to the JSON schema type
4. Call `output.PrintJSON(&output.Envelope{Version: output.APIVersion, Data: yourData})`

The `--json` flag is set in `PersistentPreRun` of the root command, so it is available to all subcommands.

## Compose-to-Quadlet Details

Most conversion behavior belongs in `compose2quadlet`. The orchestration layer performs only the post-processing needed to integrate generated units with comquad's naming and lifecycle model.

Profile filtering is handled by compose-go at load time. The `--profile` flag and `COMPOSE_PROFILES` env var are passed to `cli.WithDefaultProfiles()` which partitions services into `Services` (enabled) and `DisabledServices` (filtered out). Since `Transpile()` only iterates `project.Services`, profile-filtered services are automatically excluded from quadlet generation. The `include:` directive is similarly resolved by compose-go during loading.

The `WithoutServiceName()` option suppresses `ServiceName=` on container units so systemd uses the generated filename, such as `cq-myproject-web.service`, instead of naming the unit only after the Compose service.

The conversion layer also:

- Defaults container names to `<project>-<service>` unless `container_name` is set.
- Adds both service and project-qualified network aliases.
- Keeps `.image` references in container units so Quadlet can build dependencies.
- Preserves external network and volume names.
- Normalizes unqualified images through compose-go/v2. Image normalization can be disabled via `COMQUAD_SKIP_REGISTRY_NORMALIZATION` to respect `registries.conf`.
- Applies differentiated SELinux mount handling: `:Z` (private) for single-service volumes, `:z` (shared) for volumes used by multiple services.
- Optionally shortens paths using systemd specifiers (`%h` for `$HOME`) when `COMQUAD_SYSTEMD_SPECIFIERS` is set.
- Offsets privileged rootless ports using `ROOTLESS_PORT_OFFSET` and resolves internal port conflicts.
- Translates Compose secrets into native Podman secrets or `/run/secrets/<name>` mounts.

For exact field support and generated directives, use the [mapping reference](./compose2quadlet/doc/mapping.md) rather than duplicating that table here.

## Image and Build Units

Each service image is represented by an `.image` unit when applicable. Compose `image`, `pull_policy`, and `platform` values become `[Image]` directives. Containers refer to these units instead of duplicating the image configuration.

Compose `build:` blocks produce `.build` units. Dockerfile `FROM` references are adjusted where needed so locally built images and generated references remain consistent.

Image pulling is delegated to systemd via `.image` quadlet units. The `--pull` flag value (`always`/`missing`/`never`) is applied as `Policy=` on `.image` units during the `up` lifecycle, allowing quadlet to enforce the pull behavior natively (requires podman >= 5.6). On older podman versions, a verbose-mode warning is emitted and the `Policy=` directive is ignored.

The `comquad build` command provides explicit control over image building. It transpiles the compose file, reconciles quadlet files, and starts `.build` units via systemd without starting `.container` units. The default pull strategy is `always` to ensure base images are re-pulled during builds. The `--pull` strategy is applied to both `.image` units (`Policy=`) and `.build` units (`Pull=`, requires podman >= 5.2). Note: `.build` units are restarted on every `up`/`build`; detecting changed build contexts to skip unchanged builds is not implemented yet.

## Service Resolution

Commands accepting a service argument share matching logic. A service can generally be resolved by:

- Compose service name
- Quadlet filename or filename without its extension
- Generated systemd service name
- Short name after removing the `cq-<project>-` prefix
- Explicit `ContainerName=` value

`MatchAllContainers` returns all matching containers for commands that support multiple services. `exec` reports an error when a name is ambiguous because it requires exactly one container.

The `ensureProjectDeployed` helper centralizes state lookup for commands that require an existing deployed project.

## Logs and Status

`ps` queries Podman for managed containers and combines the result with systemd unit state. Podman supplies container metadata such as image, command, ports, and exit code; systemd supplies the current unit state. The output includes a TYPE column distinguishing services from jobs.

For running units, `logs` uses the unit's current invocation ID to avoid mixing logs from older container runs. For stopped or failed units, it shows historical journal output. Logs from multiple units are collected as JSON, sorted by timestamp, and prefixed with the unit name.

`view` shows a project overview with separate SERVICES and JOBS sections. Jobs display their schedule and manual trigger status. Timer resources are shown in the RESOURCES table.

`list` shows a JOBS column with job count and active timer count.

## Output Levels

| Mode | Flag | Output |
|---|---|---|
| Normal | None | Operational messages, actions, warnings, and errors |
| Verbose | `--verbose` | Normal output plus pipeline and transformation details |
| Quiet | `-q`, `--quiet` | Errors only |

Quiet mode takes precedence over verbose mode. Errors are not suppressed.

## Packaging and Release

### Local Testing

Test package builds locally without publishing:

```bash
# Generate completions
./scripts/completions.sh

# Build cockpit-comquad web assets
cd cockpit-comquad && npm run build && cd ..
mkdir -p cockpit-dist && cp -r cockpit-comquad/dist/* cockpit-dist/

# Run GoReleaser snapshot
goreleaser release --snapshot --clean --skip=publish

# Inspect packages
rpm -qlp dist/comquad_*.rpm
dpkg-deb -c dist/comquad_*.deb

# Inspect generated Homebrew cask
cat dist/homebrew/Casks/comquad.rb
```

Note: `homebrew_casks` requires GoReleaser v2.10+. The CI workflow uses `~> v2` which gets the latest version.

### Release Workflow

The release is triggered by pushing a tag matching `v*`:

```bash
git tag v0.5.5
git push origin v0.5.5
```

The GitHub Actions workflow (`.github/workflows/release.yml`):
1. Builds cockpit-comquad and creates a tarball
2. Runs GoReleaser to build binaries, packages, and Homebrew cask
3. Publishes cask to `Inoriol/homebrew-tap` (requires `HOMEBREW_TAP_TOKEN` secret)
4. Publishes the release with all artifacts (no draft; the Homebrew cask's asset URLs must resolve immediately)

### Package Configuration

Package metadata is defined in `.goreleaser.yml`:
- `nfpms` — RPM/DEB package configuration
- `homebrew_casks` — Homebrew cask configuration (Linux-only, amd64 + arm64)
- `builds` — Go build settings (trimpath, ldflags, architectures)
- `archives` — Tarball contents and naming
- `changelog` — Commit grouping and filtering

### Adding New Files to Packages

To include additional files in the packages:

1. Add to `nfpms.contents` in `.goreleaser.yml`:
   ```yaml
   contents:
     - src: ./path/to/file
       dst: /usr/share/comquad/file
       file_info:
         mode: 0644
   ```

2. For generated files (completions, man pages), add generation to `scripts/completions.sh` or a similar script.

3. Test locally with `goreleaser release --snapshot --clean --skip=publish`.

### Cockpit Plugin Tests

```bash
cd cockpit-comquad
npm ci          # once
npm test        # unit tests (vitest)
npm run eslint  # lint
npx tsc --noEmit
node build.js   # must succeed
```

Browser integration tests need a rootful container (`make integration-cockpit`
from the repository root); see `cockpit-comquad/TESTING.md` for details.
Translations: `make po-pot` / `make po-update` / `make po-build` inside
`cockpit-comquad/`, then `npm run build` to compile `po/*.po` to
`dist/po.<lang>.js`.

## Testing Architecture

The orchestrator uses injectable dependencies instead of constructing external clients inside every operation. Its factories include:

```go
newState       func() (deploy.StateStore, error)
newSystemd     func() (deploy.SystemdClient, error)
listContainers func(projectName string, all bool) ([]ContainerInfo, error)
newJournalCmd  func(name string, args ...string) *exec.Cmd
```

Unit tests replace these factories with in-memory state and systemd fakes. This allows command and reconciliation behavior to be tested without a live D-Bus session or Podman daemon.

Integration tests exercise the full Compose-to-running-container path with real Podman and systemd. They run in a privileged test container with systemd as PID 1, an isolated D-Bus session, and a pre-built comquad binary mounted from the host.

The integration test helpers cover:

- Running the CLI and capturing output
- Writing temporary Compose files
- Inspecting Podman containers, networks, and volumes
- Polling systemd unit state
- Reading project state
- Detecting SELinux support

## Local Verification

CI (`.github/workflows/test.yml`) runs: `go build`, `gofmt` check, `go vet`
(plus `go vet -tags integration ./tests/...`), one `go test -race` run with
a coverage profile, a `go mod tidy` drift check, a README/`go.mod` Go
version check, and a Cockpit job (`npm ci`, eslint, `tsc --noEmit`,
vitest, `node build.js`). An integration job is available on
`workflow_dispatch`. Equivalent Make targets:

```bash
make test-unit
make test-short
make test-race
make test-cover
```

The basic project checks are:

```bash
go build ./...
go vet ./...
go test -short ./...
```

Integration tests require Podman, systemd, and the test container setup described in `tests/integration/Containerfile`.

Running them locally:

```bash
make test-image          # build comquad-test:latest (container with Go, systemd, podman)
make integration-root    # run the suite as root inside a privileged container
make integration-rootless # run the suite as testuser (uid 1000) inside the same container
make integration         # both variants
```

The containers must run via a rootful podman (`make` uses `sudo -n podman`
when not running as root). A rootless-outer container cannot create nested
user namespaces with multiple uid mappings — `newuidmap` fails with EPERM,
which breaks the rootless variant. Hosts that invoke these targets
interactively therefore need passwordless sudo for podman, for example:

```
# /etc/sudoers.d/<user>-podman
<user> ALL=(ALL) NOPASSWD: /usr/bin/podman
```

The container boots systemd as PID 1; the suite is executed via
`podman exec` with `CQ_REQUIRE_SYSTEMD=1`, so skipped systemd tests fail
the run instead of silently passing. The binary for the container is
cross-compiled with `make build-linux` (part of the integration targets).

### Known rootless-variant limitations (nested containers)

The root variant is fully green in a fresh container (~6 min). The rootless
variant currently does **not** fully pass and the remaining failures are
environmental, not comquad bugs:

1. **Nested rootless namespace mapping** — rootless podman inside a
   rootless-outer container cannot create user namespaces with multiple uid
   mappings (`newuidmap: write to uid_map failed: Operation not permitted`).
   This is why the integration containers are run rootful (`sudo -n podman`).
2. **~30 s delay in the generated unit start path (rootless, nested)** —
   with a rootful-outer container, testuser's podman works and is fast
   (`podman run --rm alpine true` ≈ 0.5 s), but the comquad-generated
   container unit takes ~30 s to reach active state. The unit *is* started
   and runs (confirmed via journalctl — nginx active the whole time); it
   misses the helper's 30 s `AssertUnitActive` window, so ~12 tests fail
   with "did not reach state active within 30s". The delay is somewhere in
   the unit path beyond a bare `podman run` — most likely the
   `Network=`/published-port setup (pasta/netavark + aardvark-dns in
   nested rootless mode); the root variant with the same compose file is
   fast, so it is rootless-specific, not a general unit bug.

If the rootless suite is needed, either raise the helper's 30 s poll
deadline for rootless mode, or run the rootless variant on a host that
supports rootless podman natively instead of inside a nested container.
Bisecting the ~30 s unit-start delay (network/port setup vs unit
dependencies) is a possible follow-up.
