# Architecture Guide

This document describes the internal design, conventions, and data flow of compose2quadlet. It is written for AI agents and new contributors reading the codebase for the first time. Keep it updated as the project evolves.

## Official Specification Links

| Spec | URL |
|---|---|
| **Compose Specification** | https://github.com/compose-spec/compose-spec/blob/master/spec.md |
| **Compose Build Spec** | https://github.com/compose-spec/compose-spec/blob/master/build.md |
| **Compose Deploy Spec** | https://github.com/compose-spec/compose-spec/blob/master/deploy.md |
| **Compose Jobs Spec** | https://github.com/compose-spec/compose-spec/blob/main/jobs.md |
| **Quadlet (podman-systemd.unit.5)** | https://github.com/podman-container-tools/podman/blob/main/docs/source/markdown/podman-systemd.unit.5.md |
| **systemd.unit** | https://github.com/systemd/systemd/blob/main/man/systemd.unit.xml |
| **systemd.service** | https://github.com/systemd/systemd/blob/main/man/systemd.service.xml |
| **systemd.resource-control** | https://github.com/systemd/systemd/blob/main/man/systemd.resource-control.xml |
| **systemd.exec** | https://github.com/systemd/systemd/blob/main/man/systemd.exec.html |
| **systemd.timer** | https://github.com/systemd/systemd/blob/main/man/systemd.timer.xml |
| **compose-go (Go types)** | https://github.com/compose-spec/compose-go |
| **Podman Release Notes up to v5.6.0** | https://github.com/podman-container-tools/podman/blob/main/RELEASE_NOTES.md |
| **Podman Release Notes after v5.6.0** | https://github.com/podman-container-tools/podman/releases |

## Version Tracking

Every compose→quadlet mapping is tracked with a minimum podman/systemd version in `doc/mapping.md`.
The `Since` column records when the target directive was introduced.

**Minimum baseline: Podman 4.4.0** (with pseudo-quadlet fallback for `.image` and `.build`).
Quadlet types by introduction: `.container`/`.network`/`.volume` 4.4.0, `.image` 4.8.0, `.build` 5.2.0.

For Podman versions below the native quadlet type requirements, the library generates pseudo-quadlet
units (`.cq-image`, `.cq-build`) that are converted to standard `.service` units by the pseudo-quadlet
generator. See [Pseudo-Quadlet Generator](#pseudo-quadlet-generator) for details.

When adding a new field mapping, check the [Podman Release Notes](https://github.com/podman-container-tools/podman/blob/main/RELEASE_NOTES.md)
to determine the minimum podman version. For systemd directives, the version is noted in the `Added in version X`
footer of each option in `systemd.resource-control`.

## Project Scope

**Library, not a CLI.** No `main()`, no cobra, no command-line interface. Two entry points: `Transpile()` for callers who already have a compose-go `*types.Project`, and `TranspileFile()` which loads the compose file and transpiles in one call.

**Narrow focus:** compose → quadlet only. No Kubernetes, no pods, no artifacts. Only quadlet types relevant to compose: `.container`, `.network`, `.volume`, `.image`, `.build`, `.timer`.

**Consumer:** [comquad](https://github.com/Inoriol/comquad) imports this library. comquad keeps the CLI, orchestration (`up`/`down`/`start`/`stop`/`logs`), state management, and D-Bus communication. The library absorbs the `internal/{preprocess,transpile,cook,graft}` pipeline.

## Package Structure

```
compose2quadlet/
├── ARCHITECTURE.md           # This file
├── README.md                 # End-user documentation
├── (module metadata is in the repository root go.mod)
│
├── types.go                  # Type aliases re-exporting from internal/types/
├── transpile.go              # Entry points: Transpile(project, opts...), TranspileFile(path, opts...)
├── options.go                # TranspileOption constructors, delegates to internal/types/
├── helpers_test.go           # Shared test helpers for root-level tests
├── version_test.go           # Tier 2 — version matrix tests
├── transpile_test.go         # Tier 3 — pipeline integration tests
│
├── testdata/                 # Test fixtures
│   ├── simple-web.yaml
│   ├── multi-service.yaml
│   ├── edge-cases.yaml
│   ├── top-level.yaml
│   ├── version-basic.yaml
│   ├── version-build.yaml
│   ├── version-features.yaml
│   ├── version-memory.yaml
│   └── serialization/        # Tier 0 — golden files
│       ├── container.golden
│       ├── network.golden
│       ├── volume.golden
│       ├── image.golden
│       └── build.golden
│
├── internal/
│   └── types/                # Shared types — no import cycles
│       ├── core.go           # QuadletUnit, Section, Directive, Warning, WarningLevel, UnitType, section constants
│       └── config.go         # Config, Version, Option, DefaultConfig(), Warn()
│
├── mapper/                   # Field mapping logic
│   ├── container.go          # Container(), t0Container(), t1Container(), t3Container() — P1 [Container] directives
│   ├── service.go            # Service() — P2 [Service] directives (memory, CPU, IO, restart, deploy)
│   ├── unit.go               # Unit(), UnitService() — depends_on → [Unit] deps + health polling
│   ├── healthcheck.go        # Healthcheck() — healthcheck directives
│   ├── security.go           # SecurityOpts() — security_opt parsing
│   ├── ports.go              # formatPort() helper
│   ├── image.go              # Images() — .image companion quadlets
│   ├── build.go              # Builds() — .build quadlets (fatal error pre-5.2.0)
│   ├── network.go            # Networks() — top-level .network quadlets
│   ├── volume.go             # Volumes() — top-level .volume quadlets
│   ├── jobs.go               # JobContainer(), JobImages(), JobBuilds(), JobUnit() — jobs support (Compose Spec v2.17.0+)
│   ├── timer.go              # Timers() — .timer units for scheduled jobs
│   ├── cron.go               # CronToSystemdCalendar() — cron → systemd calendar conversion
│   ├── secrets.go            # PremapSecrets() — secrets/configs pre-mapping interceptor; generates .cq-secret units and Secret= directives with options (target, uid, gid, mode, type)
│   ├── dockerfile.go         # PatchDockerfileFROM() — normalize bare image names in FROM lines
│   ├── extensions.go         # Extract*Extensions() — x-extension extraction for quadlet-only directives
│   ├── validation.go         # isValidDirective() — directive validation for x-extensions
│   ├── helpers.go            # sortedKeys() — deterministic map key ordering
│   └── anchor.go             # SelectAnchor() — pick root of depends_on DAG or alphabetically first service
│
├── opinionated/              # Opinionated transforms
│   ├── opinionated.go        # Apply() — orchestrates all transforms
│   ├── prefix.go             # ApplyPrefix() — cq-<project>- prefix on all unit names
│   ├── references.go         # ApplyReferences() — rewrite Network=, Volume=, Image=, Mount=, Secret= references; preserve external names; handle .secretref placeholders with options
│   ├── containername.go      # ApplyContainerName() — default ContainerName=<project>-<service>
│   ├── aliases.go            # ApplyNetworkAliases() — inject NetworkAlias=<service>, <project>-<service>
│   ├── selinux.go            # ApplySELinux() — add relabel=shared/private to Mount=, :z/:Z to Volume= based on shared volume analysis
│   ├── specifiers.go         # ApplySpecifiers() — replace $HOME prefix in paths with %h systemd specifier
│   ├── dangerous.go          # WarnDangerousBindMounts() — warn on SELinux relabeling of sensitive host paths
│   ├── labels.go             # ApplyLabels() — inject consumer-provided labels (Container/Network/Volume/Build only)
│   ├── network.go            # ApplyDefaultNetwork() — inject default network for services without explicit networks
│   ├── ports.go              # ApplyPortOffset() — apply port offset with Info callback logging
│   ├── autoupdate.go         # ApplyAutoUpdate() — add AutoUpdate=registry
│   ├── autons.go             # ApplyAutoNS() — add userns directives, systemd deps, volume idmap for rootful namespace isolation
│   └── install.go            # ApplyInstallSection() — add [Install] section
│
├── pseudo/                   # Pseudo-quadlet generator
│   ├── generator.go          # ConvertPseudoUnits() — converts .cq-* units to .service units
│   ├── secret.go             # convertSecret() — .cq-secret → .service with podman secret create
│   ├── image.go              # convertImage() — .cq-image → .service with ExecStart=podman pull
│   └── build.go              # convertBuild() — .cq-build → .service with ExecStart=podman build
│
├── serialization/            # Serialization / deserialization
│   └── ini.go                # Marshal(), Write(), WriteUnits(), Unmarshal()
│
└── doc/
    └── mapping.md            # Complete field-by-field mapping reference
```

## Core Types

```go
// UnitType identifies the kind of quadlet unit file.
type UnitType string  // "container" | "network" | "volume" | "image" | "build"

// QuadletUnit is a structured representation of a quadlet unit file
// before serialization to ini-format.
type QuadletUnit struct {
    Type     UnitType
    Name     string     // base name, before prefixing (e.g. "web", "db")
    Sections []Section
}

// Section represents an ini section like [Container], [Service], [Unit].
type Section struct {
    Name       string     // e.g. "Container", "Service", "Unit", "Install"
    Directives []Directive
}

// Directive is a single key-value entry. Values stores multiple
// values for directives that repeat on separate lines with the same key
// (e.g. Environment=, Volume=, PublishPort=).
type Directive struct {
    Key    string
    Values []string  // empty = key present with no value (boolean flag)
}
```

### Section Constants

Predefined section names used across the codebase:
```
SectionUnit      = "Unit"
SectionService   = "Service"
SectionInstall   = "Install"
SectionContainer = "Container"
SectionNetwork   = "Network"
SectionVolume    = "Volume"
SectionImage     = "Image"
SectionBuild     = "Build"
SectionSecret    = "Secret"
SectionTimer     = "Timer"
```

## Data Flow

```
compose.yaml
    │
    ▼
compose-go/loader.Load()  ← handles interpolation, env resolution, extension merging,
    │                         include: resolution, and profile filtering
    ▼
*types.Project   ← canonical, fully-resolved compose model
    │               (project.Services contains only profile-enabled services;
    │                project.DisabledServices contains profile-filtered services)
    ▼
Transpile(project, opts...)
    │
    ├── 1. Apply transpileConfig (defaults + user overrides from opts)
    │
    ├── 2. Secrets pre-mapping intercept
    │       secrets → Secret= with options (target, uid, gid, mode, type) in [Container]
    │       configs → Mount=type=bind in [Container]
    │       Environment-based secrets resolved when WithSecretsDirectory() is set (for Podman < 4.5.0 fallback)
    │       (strips secrets/configs from model before field mapping)
    │
    ├── 3. Field mapping phase (mapper/)
    │       For each service:
    │       ├── container.go: service fields → [Container] directives (P1/P3) ✅
    │       ├── unit.go: depends_on → [Unit] After=/Requires= + health polling ✅
    │       ├── healthcheck.go: healthcheck → HealthCmd= etc. ✅
    │       ├── service.go:  systemd resources/restart → [Service] directives (P2) ✅
    │       ├── image.go:    image → .image quadlet ✅
    │       └── build.go:    build → .build quadlet (with optional Dockerfile FROM normalization) ✅
    │
    ├── 4. Top-level networks/volumes → .network/.volume quadlets ✅
    │       ├── network.go:  project.Networks → .network units ✅
    │       └── volume.go:   project.Volumes → .volume units ✅
    │
    ├── 5. Jobs processing (Compose Spec v2.17.0+) ✅
    │       For each job:
    │       ├── jobs.go: JobContainer() → [Container] directives ✅
    │       ├── jobs.go: JobUnit() → [Unit] dependencies ✅
    │       ├── jobs.go: JobImages() → .image quadlets ✅
    │       ├── jobs.go: JobBuilds() → .build quadlets ✅
    │       └── timer.go: Timers() → .timer units for scheduled jobs ✅
    │
    ├── 6. Opinionated transforms (opinionated/) ✅
    │       ├── prefix.go:        cq-<project>- prefix on all unit names
    │       ├── references.go:    rewrite Network=, Volume=, Image=, Mount=, After= references
    │       ├── containername.go: default ContainerName=<project>-<service> when unspecified
    │       ├── aliases.go:       inject NetworkAlias=<service> (service name + project-service)
    │       ├── selinux.go:       add relabel=shared/private to Mount=, :z/:Z to Volume= based on shared volume analysis
    │       ├── dangerous.go:     warn on SELinux relabeling of sensitive host paths
    │       ├── specifiers.go:    replace $HOME prefix in paths with %h systemd specifier (opt-in)
    │       ├── labels.go:        inject consumer-provided labels (skips [Service], [Unit], [Image])
 │       ├── network.go:       inject default network for services without explicit networks
    │       ├── ports.go:         apply port offset
    │       ├── autoupdate.go:    add AutoUpdate=registry
    │       └── install.go:       add [Install] section
    │
    ▼
[]QuadletUnit   ← structured, typed output
    │
    ▼
serialization/ini.go    ← serialize to ini text format (optional; comquad may serialize itself)
    │
    ▼
foo.container, bar.network, baz.volume files written to disk
```

## Field Mapping Priority System

Every compose field maps to exactly one of four levels. This is documented exhaustively in `doc/mapping.md`.

| P | Name | Target | Example |
|---|---|---|---|
| **1** | Direct Quadlet | `[Container]`, `[Network]`, `[Volume]`, `[Image]`, `[Build]` | `ports` → `PublishPort=` |
| **2** | Systemd | `[Service]` (resource-control, restart) or `[Unit]` (deps) | `mem_limit` → `MemoryMax=` |
| **3** | PodmanArgs | `PodmanArgs=` in `[Container]` | `tty` → `PodmanArgs=--tty` |
| **4** | Unsupported | Ignored (or warned) | `deploy.replicas`, `extends` |
| — | Structural | Generates separate quadlet unit | `build` → `.build` unit |

Priority 2 fields go in the `[Service]` section of the container unit. Quadlet passes `[Service]` directives through to the generated `.service` file, so systemd enforces them at the cgroup level. This is superior to using `PodmanArgs` because systemd can enforce limits even if podman is bypassed.

Where both P1 and P2 directives exist for the same field (e.g. `ulimits` → `Ulimit=` P1 vs `LimitXXX=` P2), only P2 is emitted. The systemd enforcement path is always preferred over the equivalent quadlet directive.

## Version Awareness

The library tracks a target podman version (via `WithPodmanVersion()` or defaults to "latest"). Mappers gate output based on this version:

| Target version | `entrypoint:` behavior | `build:` behavior |
|---|---|---|
| Zero / latest | Emit `Entrypoint=` (P1) | Emit `.build` unit (P1) |
| `5.0.0` | Emit `Entrypoint=` (P1, since 5.0) | Emit `.build` unit (P1, since 5.2) |
| `4.8.0` | Emit `PodmanArgs=--entrypoint ...` (P3 fallback) | **Fatal error** — impossible |

The version check is centralized:

- **Inline in mapper functions** — Each field checks `cfg.PodmanVersion.AtLeast(...)` directly. Simple 1:1 fields use a version gate to emit the directive or a warning. Complex fields (e.g. `build` which produces a whole unit, `entrypoint` which has a non-trivial P3 format) emit different directive keys depending on the version.

Systemd versions are tracked only as documentation in `doc/mapping.md`. In practice, modern podman implies modern systemd, so the library collapses to a single podman version axis.

## Warning System

Every field that cannot be mapped is surfaced — there are **no silent skips**. Three severity levels:

| Level | Meaning | Example | Consumer impact |
|---|---|---|---|
| `WarningSkipped` | Feature unavailable at target podman version | `network_aliases` on podman 4.8.0 | Info: "field skipped, requires podman 5.2.0" |
| `WarningDegraded` | P3 PodmanArgs fallback instead of P1 | `entrypoint` on podman 4.8.0 | Warn: "mapped via PodmanArgs, upgrade to podman 5.0 for native support" |
| `WarningFatal` | Mapping is impossible at this version | `build:` on podman 4.8.0 | `Transpile()` returns error |

Warnings are collected in `Config.Warnings` during the pipeline. Non-fatal warnings are also sent through the `WithInfo` callback when configured; fatal warnings cause `Transpile()` to return an error. No separate error/warning channel is threaded through mapper signatures — the config acts as a shared collector.

```go
// Internal usage in a mapper:
cfg.warn(Warning{
    Level:   WarningDegraded,
    Service:  svc.Name,
    Field:    "entrypoint",
    Message:  "using PodmanArgs fallback",
    Since:    "5.0.0",
})
```

## Opinionated Defaults

All transforms are **enabled by default** and can be individually disabled via `TranspileOption`. This matches comquad's current behavior.

| Transform | Option to disable | What it does |
|---|---|---|
| File prefixing | `WithoutPrefix()` | Prepends `cq-<project>-` to unit filenames |
| Reference rewriting | *(always on)* | Rewrites `Network=`, `Volume=`, `Image=`, `After=`, `Requires=` to prefixed names; handles colon-separated values (e.g. `name.volume:/path`) |
| ContainerName injection | *(always on)* | Adds the default `ContainerName=<project>-<service>` only when `container_name` is unspecified |
| NetworkAlias injection | `WithoutNetworkAliases()` | Adds `NetworkAlias=<service>` and `NetworkAlias=<project>-<service>` for DNS-based service discovery |
| SELinux labeling | `WithoutSELinux()` | Appends `relabel=shared`/`relabel=private` to `Mount=` and `,z`/`,Z` to `Volume=` based on whether the volume is shared between services |
| Systemd specifiers | `WithSystemdSpecifiers()` | Replaces `$HOME` prefix in bind-mount paths with `%h` systemd specifier |
| Managed label | `WithLabels(map)` | Adds consumer-provided labels to `[Container]`, `[Network]`, `[Volume]`, `[Build]` sections (not `[Service]`, `[Unit]`, `[Image]` which don't support `Label=`) |
| Project label | `WithLabels(map)` + `WithProjectName` | Adds consumer-provided labels to every unit |
| Default network | `WithoutDefaultNetwork()` | Injects `cq-default.network` when a service lacks an explicit network |
| Port offset | `WithPortOffset(N)` | Adds offset to host-side published ports ≤ 1024; logs changes via `Info` callback |
| AutoUpdate | `WithAutoUpdate()` | Adds `AutoUpdate=registry` to containers |
| Install section | `WithoutInstallSection()` | Adds `[Install] WantedBy=default.target` |
| Image retry | `WithImageRetry(N)` / `WithImageRetryDelay(S)` | Sets `Retry=`/`RetryDelay=` on `.image` units (default: 3 / 5s; RetryDelay uses duration string format e.g. `5s`) |
| Image normalization | `WithoutImageNormalization()` | Normalizes bare image names (`nginx:latest` → `docker.io/library/nginx:latest`) in `.image` units and Dockerfile FROM lines |
| Working directory | `WithWorkingDirectory(path)` | Resolves relative bind-mount volume paths against this directory |
| Secrets directory | `WithSecretsDirectory(path)` | Enables environment-based secret resolution; writes managed files to this dir and warns on write failures |
| Dry run | `WithDryRun()` | Skips writing managed secret files to disk (still generates directives) |
| Dockerfile normalization | `WithDockerfileNormalization()` + `WithBuildCacheDir(path)` | Patches Dockerfile FROM lines to fully-qualified image names (respects `WithoutImageNormalization()`); writes patched copies to cache dir and warns on cache write failures |
| Info callback | `WithInfo(fn)` | Receives info-level messages and non-fatal mapping warnings for consumer logging |
| Version parsing | `ParseVersion(s)` | Parses `"5.2.0"` or `"v4.8"` into `Version` for `WithPodmanVersion()` |
| Batch write | `serialization.WriteUnits(dir, units)` | Writes all units to a directory with `<name>.<type>` filenames |
| AutoNS | `WithAutoNS(base, anchor)` | Adds `PodmanArgs=--userns=auto:uidmapping=0:<base>:65535` to anchor, `--userns=container:<anchor>` to others, `After=`/`Requires=` deps, and `idmap` to volumes |

## Quadlet-Specific Behaviors

### Image Quadlet Generation

Every service with `image:` gets a companion `.image` quadlet. The container unit references it via `Image=<name>.image`. This splits image pulling into a separate systemd unit, enabling dependency ordering.

### Quadlet Cross-Reference Syntax

Quadlet uses special extension syntax for unit references:
- `Network=<name>.network` — references a `.network` quadlet
- `Volume=<name>.volume` — references a `.volume` quadlet
- `Image=<name>.image` — references a `.image` quadlet
- `Image=<name>.build` — references a `.build` quadlet

The mapper must output these `.network`/`.volume`/`.image`/`.build` suffixes so that systemd dependency chains are created automatically.

### Dependency Translation

`[Unit]` directives (`After=`, `Requires=`, `Wants=`, `BindsTo=`, `PartOf=`) between quadlet units are automatically translated by the quadlet generator. For example, `After=db.container` in a `web.container` unit creates a proper systemd `After=db.service` dependency.

### Build ImageTag Defaulting

`.build` quadlet files require `ImageTag=` to be present. The `Builds()` mapper emits `ImageTag=` from `build.Tags`; if no tags are set, it defaults to `<project>_<service>:latest` (Docker Compose naming convention). Without this default, the quadlet generator silently skips `.build` files and produces no service unit.

### Dockerfile FROM Normalization

Podman resolves bare image names differently from Docker. When `WithDockerfileNormalization()` and `WithBuildCacheDir(path)` are set, `Builds()` calls `PatchDockerfileFROM()` to normalize `FROM` lines:
- `nginx:alpine` → `docker.io/library/nginx:alpine`
- `library/redis` → `docker.io/library/redis`
- Multi-stage build aliases are tracked and not normalized
- `--platform` flags are preserved
- `FROM scratch` is never normalized
- Normalization is skipped when `WithoutImageNormalization()` is set (respects `registries.conf`)
- Patched copies are written to `BuildCacheDir` as absolute paths before the `.build` quadlet is emitted
- During dry-run, content is computed but not written to disk

### Secret Handling

Secrets are handled via a pre-mapping interceptor (`PremapSecrets()`) that runs before container field mapping. The default behavior uses Podman's native secret store via `.cq-secret` pseudo-quadlet units:

**Default behavior (Podman secret store, requires Podman >= 4.5.0):**
- Environment secrets: Generates `.cq-secret` unit; during deployment, the env var value is written to the runtime secrets directory (configured via `WithRuntimeSecretsDirectory()`, typically `$XDG_RUNTIME_DIR/comquad/secrets/` for rootless or `/run/comquad/secrets/` for rootful) and loaded via `podman secret create`
- File secrets: Generates `.cq-secret` unit that loads the file directly via `podman secret create <name> <path>`
- Container mounts: `Secret=<name>[,target=<path>,uid=<uid>,gid=<gid>,mode=<mode>]` directive mounts the secret at `/run/secrets/<name>` in the container with optional custom permissions
- Environment variable exposure: `Secret=<name>,type=env,target=<VAR>` exposes the secret as an environment variable (via `x-type: env` extension)
- Secrets are deduplicated across services — a shared secret produces only one `.cq-secret` unit
- **Secret drivers**: Supports `driver` and `driver_opts` fields for Podman secret drivers (e.g., `pass` for GPG-encrypted secrets, `shell` for script-managed secrets)

**Fallback (Podman < 4.5.0):**
- Falls back to direct `Volume=<file>:<target>:ro` mount for all secrets
- Environment secrets require `WithSecretsDirectory()` to be configured

**External secrets:**
- Use native Podman `Secret=<name>` directive (requires Podman >= 4.5)
- Support the same options (target, uid, gid, mode) and x-extensions (x-type, x-target) as managed secrets

The `.cq-secret` units are converted to `.service` units by the pseudo-quadlet generator (`pseudo.ConvertPseudoUnits()`), which runs after transpilation. The generated service uses `Type=oneshot` and `RemainAfterExit=yes` to create the secret in Podman's secret store via `podman secret create`. An `ExecStop=-/usr/bin/podman secret rm <name>` directive ensures cleanup on project teardown.

Secret values reach the generated services through an env-var protocol (see
[doc/comquad-secret.md](./doc/comquad-secret.md)): `Environment=COMQUAD_SECRET_ENV=<VAR>`
marks environment secrets for the orchestrator, which stages the value into
`<runtime-secrets-dir>/<name>.env` before the service runs (removed again by
`ExecStartPost`); driver-source secrets read `COMQUAD_SECRET_VALUE` from the
service's own environment, which comquad does not inject.

### Secret Extensions

Secrets support x-extensions on the service reference for advanced configuration:

- `x-type: env` — Expose the secret as an environment variable instead of a file mount
- `x-target: <name>` — For `x-type: env`, sets the environment variable name; for file mounts, sets the target path

Example:
```yaml
services:
  web:
    secrets:
      - source: db_password
        x-type: env
        x-target: DB_PASSWORD
```

Generates: `Secret=cq-myapp-db_password,type=env,target=DB_PASSWORD`

**Note:** `x-type: env` is incompatible with `uid`, `gid`, and `mode` options. If both are specified, a warning is emitted and the options are ignored.

### Secret Drivers

Secrets support Podman's secret driver mechanism via the `driver` and `driver_opts` fields from the Compose spec (originally from Docker Swarm). The mapper extracts these fields and adds them to the `.cq-secret` unit's `[Secret]` section as `Driver=` and `DriverOpts=` directives. The pseudo-quadlet generator then passes these to `podman secret create` via `--driver` and `--driver-opts` flags.

Example:
```yaml
secrets:
  encrypted_secret:
    file: ./secret.txt.gpg
    driver: pass
  shell_secret:
    driver: shell
    driver_opts:
      list: /usr/local/bin/list.sh
      lookup: /usr/local/bin/lookup.sh
```

Supported drivers:
- `file` — Secret resides in a read-protected file (default)
- `pass` — Secret resides in a GPG-encrypted file
- `shell` — Secret is managed by custom scripts

When using the `shell` driver without a `file` or `environment` field, the secret is managed entirely by the driver scripts. The generated service uses `Source=driver` and reads from stdin (`-`) when creating the secret.

### X-Extensions

X-extensions allow setting Quadlet directives that have no Compose equivalent. They are extracted from the `Extensions` field of compose-go types (which captures `x-*` keys from YAML).

**Supported extensions:**
- `x-container` → `[Container]` directives
- `x-image` → `[Image]` directives
- `x-build` → `[Build]` directives
- `x-network` → `[Network]` directives
- `x-volume` → `[Volume]` directives
- `x-systemd` → `[Service]` and `[Unit]` directives (map with `Service` and/or `Unit` keys)

**Override behavior:** X-extensions override compose-generated directives when there's a conflict. The `MergeDirectives()` function handles this by replacing directives with the same key.

**Validation:** Directive names are validated against known Quadlet directives per section (defined in `mapper/validation.go`). Unknown directives emit a `WarningSkipped` warning but are still passed through for forward compatibility.

**Integration:** Each mapper function calls the appropriate `Extract*Extensions()` function and merges the results:
- `Container()` calls `ExtractContainerExtensions()`
- `Images()` calls `ExtractImageExtensions()`
- `Builds()` calls `ExtractBuildExtensions()`
- `Service()` calls `ExtractSystemdExtensions()` for `[Service]`
- `Unit()` calls `ExtractSystemdExtensions()` for `[Unit]`
- `Networks()` calls `ExtractNetworkExtensions()`
- `Volumes()` calls `ExtractVolumeExtensions()`

## Pseudo-Quadlet Generator

The `pseudo/` package converts custom unit types (`.cq-*`) into standard `.service` units. This enables features that require systemd service semantics but aren't native Quadlet types.

### Current Implementations

#### `.cq-secret` — Secure Secret Handling

**Input:** `.cq-secret` unit with `[Secret]` section:
```ini
[Secret]
Source=environment
Environment=DB_PASSWORD
```

**Output:** `.service` unit with `podman secret create`:
```ini
[Unit]
Description=comquad secret: db_password

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/bin/podman secret create --replace db_password <runtime-secrets-dir>/db_password.env
ExecStartPost=/usr/bin/rm -f <runtime-secrets-dir>/db_password.env
ExecStop=-/usr/bin/podman secret rm db_password

[Install]
WantedBy=default.target
```

For environment secrets, comquad writes the environment variable value to `<runtime-secrets-dir>/<name>.env` during deployment (the path is configured via `WithRuntimeSecretsDirectory()`). The secret service then loads this file into Podman's secret store, and `ExecStartPost` removes the plaintext staging file right after (C2Q-13).

#### `.cq-image` — Image Pull Fallback (Podman 4.4.0-4.7.x)

For Podman versions below 4.8.0 (when native `.image` quadlet was introduced), the library generates `.cq-image` units that are converted to `.service` units with `ExecStart=podman pull`.

**Input:** `.cq-image` unit with `[Image]` section:
```ini
[Image]
Image=docker.io/library/nginx:latest
```

**Output:** `.service` unit:
```ini
[Unit]
Description=comquad image pull: web
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/bin/podman pull docker.io/library/nginx:latest

[Install]
WantedBy=default.target
```

**Container references:** Container units use the actual image reference in `Image=` and add `After=`/`Requires=` dependencies:
```ini
[Container]
Image=docker.io/library/nginx:latest

[Unit]
After=cq-project-web-image.service
Requires=cq-project-web-image.service
```

This differs from native `.image` units where containers use `Image=web.image` and quadlet handles the dependency translation. The pseudo-quadlet approach allows containers to work with both native and fallback image sources without conditional logic.

**Service naming:** The service name follows the native quadlet convention: `cq-project-web-image.service` (matches what native `.image` would produce).

#### `.cq-build` — Image Build Fallback (Podman 4.4.0-5.1.x)

For Podman versions below 5.2.0 (when native `.build` quadlet was introduced), the library generates `.cq-build` units that are converted to `.service` units with `ExecStart=podman build`.

**Input:** `.cq-build` unit with `[Build]` section (compose-go resolves the
build context to an absolute path, so `SetWorkingDirectory` is absolute):
```ini
[Build]
SetWorkingDirectory=/home/user/myapp/app
ImageTag=myapp_app:latest
```

**Output:** `.service` unit:
```ini
[Unit]
Description=comquad image build: app
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=/home/user/myapp/app
ExecStart=/usr/bin/podman build -t myapp_app:latest /home/user/myapp/app

[Install]
WantedBy=default.target
```

**Container references:** Container units use the actual image tag in `Image=` and add `After=`/`Requires=` dependencies:
```ini
[Container]
Image=myapp_app:latest

[Unit]
After=cq-project-app-build.service
Requires=cq-project-app-build.service
```

**Service naming:** The service name follows the native quadlet convention: `cq-project-app-build.service` (matches what native `.build` would produce).

#### `.cq-secret` — Secure Secret Handling

The `.cq-secret` unit type manages secrets using Podman's native secret store. Secrets are created via `podman secret create` and mounted into containers at `/run/secrets/<name>`.

**Input:** `.cq-secret` unit with `[Secret]` section:
```ini
[Secret]
Source=environment
Environment=DB_PASSWORD
```

**Output:** `.service` unit:
```ini
[Unit]
Description=comquad secret: db_password

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/bin/podman secret create --replace db_password <runtime-secrets-dir>/db_password.env
ExecStartPost=/usr/bin/rm -f <runtime-secrets-dir>/db_password.env
ExecStop=-/usr/bin/podman secret rm db_password

[Install]
WantedBy=default.target
```

**Container references:** Container units reference the secret via `Secret=`:
```ini
[Container]
Secret=cq-project-db_password
```

Podman automatically mounts the secret at `/run/secrets/cq-project-db_password` inside the container.

**Service naming:** Unlike `.cq-image` and `.cq-build`, `.cq-secret` has no native quadlet equivalent. The service name uses `-secret.service` suffix for consistency: `cq-project-db_password-secret.service`.

**Secret types:**
- Environment secrets: Written to `<runtime-secrets-dir>/<name>.env` during deployment, then loaded via `podman secret create`
- File secrets: Loaded directly via `podman secret create <name> <path>`
- Custom permissions (`uid`/`gid`/`mode`): Passed to `Secret=` directive as options (requires Podman >= 4.5.0)
- Environment variable exposure: `x-type: env` extension exposes secret as env var via `Secret=<name>,type=env,target=<VAR>`

Secrets are deduplicated across services — a shared secret produces only one `.cq-secret` unit.

**Cleanup:** The `ExecStop=-/usr/bin/podman secret rm <name>` directive ensures secrets are removed from Podman's store when the project is torn down. The `-` prefix ensures the stop operation succeeds even if the secret doesn't exist.

### Disabling Pseudo-Quadlet

Use `WithoutPseudoQuadlet()` to disable the fallback. When disabled:
- `.image` units are not generated for Podman < 4.8.0
- `.build` units cause a fatal error for Podman < 5.2.0

### Usage

```go
units, _ := c2q.Transpile(project, opts...)
units, warnings := pseudo.ConvertPseudoUnitsDetailed(units, runtimeSecretsDir)
// Or: units = pseudo.ConvertPseudoUnits(units, runtimeSecretsDir)  // discards warnings
```

**Extensibility:** The generator is designed to support future pseudo types. Add new converters to `pseudo/` and update `ConvertPseudoUnits()`.

## Conventions

### Go Code Style
- Standard library only (plus compose-go/v2). No external process execution, no additional YAML libraries.
- Package name: `compose2quadlet` (not `main` — this is a library).
- No code comments in implementation files unless the logic is non-obvious. Mapping is self-documenting via directive names.
- Tests live in `*_test.go` files alongside the code they test.

### Naming
- `QuadletUnit.Name` is the **base name** before prefixing (e.g. `"web"`, `"db"`, `"default"`).
- The full filename is constructed as `<prefix><Name>.<type>` during serialization.
- Section names are PascalCase strings matching ini section headers: `"Container"`, `"Service"`, `"Unit"`.
- Directive keys are the exact quadlet/systemd directive names: `"PublishPort="`, `"MemoryMax="`.

### Directive Ordering
Directives within a section should follow the order from the quadlet spec where possible. Systemd `[Service]` directives go after all `[Container]` directives. `[Unit]` goes before `[Container]`, `[Install]` goes last.

### Deterministic Map Iteration
All map iteration must use the `sortedKeys()` helper from `mapper/helpers.go` (or sort keys explicitly). This includes labels, annotations, environment, sysctls, logging options, extra hosts, ulimits, build args, driver opts, storage opts, service networks (`svc.Networks`), and `depends_on`. The `opinionated.ApplyLabels` transform sorts injected label keys the same way. This ensures reproducible directive ordering and stable golden file tests.

## Testing Strategy

### Tier 0 — Serialization (`serialization/ini.go`)
QuadletUnit → ini text correctness:

- Section ordering (`[Unit]` → `[Container]` → `[Service]` → `[Install]`)
- Multi-value directive rendering (multiple `Volume=`, `Environment=` lines)
- Empty-value directives (boolean flags: `NoNewPrivileges=`)
- **Empty-default**: each unit type with only mandatory fields renders correctly (no trailing empty lines, no missing `\n`)
- **Empty section omission**: sections with zero directives are not rendered (no dangling `[Unit]\n` header)
- **Round-trip**: serialize → deserialize → identical `QuadletUnit`, for every unit type
- **Comment line**: `# FileName=<name>` header line present/absent in output

### Tier 1 — Mapper Unit Tests (`mapper/*_test.go`)
Each mapper function tested independently with table-driven tests.
Input: compose-go `types.ServiceConfig` (or relevant field subset).
Output: expected `[]Directive` (or `[]QuadletUnit` for structural mappers).

Tests focus on **correct output at latest podman version**. Version-gated behavior is tested in Tier 2.

### Opinionated Transform Tests (`opinionated/*_test.go`)
Each transform tested independently with input `[]QuadletUnit` slices and config, verifying correct mutations to unit names, directives, and sections. Covers all transforms: prefix, references, aliases, SELinux, labels, default network, port offset, auto-update, install section, and the full `Apply()` pipeline.

### Tier 2 — Version Matrix
A dedicated test file (`version_test.go`) that runs the same compose input through multiple target podman versions and asserts correct behavior per version boundary (4.8.0, 5.0.0, 5.2.0, 5.3.0, 5.5.0). Covers:

- Fields that promote from P3 PodmanArgs to P1 native directive (`entrypoint`, `stop_signal`, `extra_hosts`)
- Fields that become available at a boundary (`network_aliases`, `addhost`, `log_options`)
- Fields that switch section (`mem_limit`: `[Service] MemoryMax=` → `[Container] Memory=`)
- Structural blocks that cause fatal errors (`build` on < 5.2.0)
- Correct `Warning` collection at each severity level

### Tier 3 — Pipeline Integration
Full compose YAML → compose-go parse → `Transpile()` → verify `[]QuadletUnit` structure (`transpile_test.go`, `testdata/` fixtures):
- Single service, multi-service, no-service (top-level networks/volumes only)
- Option combinatorics: pairs of enable/disable on opinionated transforms
- Warning collection verification
- Edge cases: build-only service, external volumes/networks

```go
func TestTranspile_SimpleWeb(t *testing.T) {
    project := loadProject(t, "testdata/simple-web.yaml")
    units, err := Transpile(project, WithProjectName("test"),
        WithoutPrefix(), WithoutDefaultNetwork(), WithoutSELinux(),
        WithoutNetworkAliases(), WithoutInstallSection(),
    )
    if err != nil { t.Fatal(err) }
    unit, ok := findUnit(units, "test-web", UnitContainer)
    if !ok { t.Fatal("expected test-web.container unit") }
    sec, ok := hasSection(unit, SectionContainer)
    if !ok { t.Fatal("expected [Container] section") }
    assertDirectiveValue(t, sec.Directives, "PublishPort", "8080:80")
}
```

### Tier 4 — End-to-End (deferred to comquad)
comquad's existing `tests/integration/` harness. The library itself does not start podman or systemd.

### Test Conventions
- Fixture compose files live in `testdata/` at the package root.
- Table-driven tests use `t.Run()` for each entry with descriptive names.
- Golden files for serialization live in `testdata/serialization/` with `.golden` extension.
- Test helper functions (`loadProject`, `findUnit`, `hasSection`, `hasDirectiveValue`) are shared in `helpers_test.go` at the package root.
- No external test dependencies beyond the standard library and compose-go/v2.
- **Empty-default pattern**: every unit type gets a test verifying that a `QuadletUnit` with only mandatory fields serializes correctly — catches section rendering bugs early.
- **Round-trip pattern**: for serialization, every test verifying serialization should also verify deserialization produces the same struct.

## Key Design Decisions

### Why structured output instead of text?
Podlet emits ini text. Manipulating text is fragile (regex, line parsing). `QuadletUnit` structs allow programmatic modification — rename files, rewrite references, inject labels, offset ports — before serialization. This eliminates comquad's entire strip/cook/graft pipeline.

### Why not use quadlet directives for everything?
Some compose fields have better systemd equivalents. For example, `mem_limit` could be `PodmanArgs=--memory ...` (P3) but `MemoryMax=` in `[Service]` (P2) is enforced at the cgroup level by systemd itself. Priority 2 always wins over priority 3 when both are possible.

### Why separate `.image` quadlets?
Splitting image pulls into a separate unit enables proper dependency ordering. The `.image` unit completes before the `.container` unit starts. This also enables `AutoUpdate=registry` on the image unit, triggering updates independently.

### Why pre-mapping intercept for secrets?
Secrets and configs need different handling depending on their type (external vs file vs environment). Intercepting them before the field mapper runs avoids collision with the volume mapper and ensures correct `Secret=` vs `Volume=` routing.

### Why normalize Dockerfile FROM lines?
Podman resolves `FROM nginx:latest` as `localhost/nginx:latest` (treating bare names as local registry), while Docker resolves it as `docker.io/library/nginx:latest`. The build will fail without normalization. Patching in the library avoids forcing every consumer to know about this podman-specific quirk.
