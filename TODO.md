## 🗺️ Roadmap & Next Steps

For long-term goals, refer to the [roadmap](./ROADMAP.md).

### Follow-ups

- **Value-level merge** — Multi-value directives (`Environment=`, `Volume=`, `PublishPort=`) are merged at key granularity; independent additions to the same key currently conflict instead of being merged per line.
- **Diff rendering** — The unified diff implementation is homegrown; it could be replaced with `go-udiff` if richer output is ever needed.

### Verification follow-ups (live-system checks not yet re-run)

These behaviours are covered by unit/integration tests but were not
re-verified manually on a live host during the v0.6.0 hardening work:

- Sibling projects (`app`/`app-db`) deployed side by side, then `up` again in `app`.
- A weekday + timezone cron job against live `systemctl --user list-timers` / `systemd-analyze calendar`.
- `restart_policy`, `stop_grace_period`, multi-argument `entrypoint`, `security_opt`, healthcheck values in `podman inspect` / `systemd-analyze verify`.
- Jobs not starting at boot (`systemctl --user list-unit-files`).
- AutoNS: two stacks with non-overlapping ranges inside `/etc/subuid`, and behaviour when the pool is exhausted.
- Cockpit RPM/DEB install on a real machine (German locale, Jobs tab strings).
- `regenerate` after corrupting `projects.json` on a live host.
- Podman 4.4–4.7 host for the `.cq-image`/`.cq-build` pseudo-quadlet fallback (no such host was available; the rootless integration variant's remaining blocker is documented in DEVELOPMENT.md).

### Jobs Support (compose-spec v2.17.0+)

Jobs support is complete (unit generation, timers, `comquad run`, lifecycle/ps/view/list integration, JSON output, cockpit display, `compose run`); see the changelog for the releases that shipped it.

### Packaging & Distribution

- **Man pages** — Add man pages to the `comquad` package. Generate from CLI help or write manually. Include in nFPM `contents` section.

- Homebrew tap (Linux-only), deb packages, rpm packages, and riscv64 build targets are shipped (see `.goreleaser.yml` and the changelog): a `comquad` package with the CLI binary and shell completions (amd64, arm64, riscv64), a `cockpit-comquad` package with the plugin web assets at `/usr/share/cockpit/comquad/` (arch `all`, depends on `comquad`), and a `comquad` Homebrew cask published to `Inoriol/homebrew-tap` (amd64, arm64; cockpit-comquad excluded — immutable distros keep `/usr/share/cockpit/` read-only, so the plugin ships via RPM/DEB only).

### Quadlet Directives in Compose Files

- **Timers** — Service-level timer support via `x-timer`. Design decisions:
  - **Target**: `Target: "build"|"service"` (defaults to `"build"` if service has `build:`, else `"service"`)
  - **Restart behavior**: `RestartService: true` adds `BindsTo=` to container unit, causing automatic restart when build completes
  - **Warnings**:
    - Build timer without `RestartService: true` warns that container won't use rebuilt image
    - `Target: "service"` with `build:` present warns about stale image
  - **Structure**:
    ```yaml
    services:
      web:
        build: .
        x-timer:
          OnCalendar: "daily"
          Persistent: true
          Target: "build"
          RestartService: true
    ```
  - **Generated units**: `<service>.timer` with `[Timer]` section, targeting `.build` or `.service` unit
  - **Restart mechanism**: Uses `BindsTo=` (native systemd dependency) rather than `ExecStartPost=`
  - **Multiple timers**: Not supported (keep it simple)

- **Questionable future feature: Round-trip** — Make it possible to convert a project back into a Compose file.

---

## 🎛️ Cockpit Plugin (cockpit-comquad)

Web UI plugin for Cockpit to manage comquad projects as stacks, inspired by Portainer's stack management.

### Remaining Features

#### Logs viewer
- [ ] Create `src/LogsView.tsx` component
- [ ] Real-time log streaming via `cockpit.spawn()` with streaming output
- [ ] Display log entries in monospace font with syntax highlighting
- [ ] Filter by service (dropdown)
- [ ] Filter by priority (info/warning/error)
- [ ] Search within logs (text input with highlight)
- [ ] Auto-scroll toggle (follow new logs)
- [ ] Timestamp display with timezone handling
- [ ] Fetch via `client.projectLogs()` or direct `journalctl` call
- [ ] Handle log rotation and reconnection
- [ ] Add unit tests for log streaming and filtering

#### YAML/Compose editor
- [ ] Add in-browser compose.yaml editor with syntax highlighting (Monaco or CodeMirror)
- [ ] Compose spec validation before deployment (use compose-go parser via new JSON API)
- [ ] Diff view showing changes before applying (reuse existing dry-run preview)
- [ ] `.env` file editor alongside compose.yaml
- [ ] Save + deploy workflow (edit → validate → preview → deploy)
- [ ] Syntax error highlighting and inline validation messages
- [ ] Auto-save drafts to prevent data loss
- [ ] Add `comquad validate --json` command to validate compose files without deploying
- [ ] Unit tests for editor component and validation flow

#### Resource metrics
- [ ] **Prerequisite: New JSON API** - Add `comquad stats --json` using Podman stats
  - [ ] Add `StatsData`, `ServiceStats` schemas to `internal/output/schemas.go`
  - [ ] Add JSON branch to orchestrator stats method
  - [ ] Return structured data: CPU %, memory usage/limit, network I/O, block I/O
  - [ ] Support both single project and all projects mode
  - [ ] Test with `comquad stats --json`
- [ ] Create `src/ResourceMetrics.tsx` component
- [ ] CPU/memory usage graphs per service in project detail view (PatternFly charts)
- [ ] Real-time updates via polling or streaming
- [ ] Historical data collection (optional - start with point-in-time metrics)
- [ ] Resource usage summary cards (total CPU, memory, disk)
- [ ] Alert indicators for high resource usage (>80% threshold)
- [ ] Unit tests for metrics component and data formatting

#### Shell/Exec integration
- [ ] Add "Open Terminal" button to service rows in ProjectDetail.tsx
- [ ] Deep-link to cockpit-podman container detail page with terminal
- [ ] Construct cockpit-podman URL: `/podman/#/containers/<container-id>/console`
- [ ] Handle cases where cockpit-podman is not installed (show message)
- [ ] Add "Exec Command" quick action for one-off commands (optional enhancement)
- [ ] Unit tests for URL generation and link handling

### References

- cockpit-podman: https://github.com/cockpit-project/cockpit-podman
- Cockpit starter-kit: https://github.com/cockpit-project/starter-kit
- PatternFly: https://www.patternfly.org/
- Cockpit documentation: https://cockpit-project.org/guide/latest/

---

## 🍺 Appstore (brew-like app registry)

Brew-like appstore where anyone can host a git repo with apps that users can add to their comquad installation.

### Design Decisions

- **CLI-first**: Design CLI interface first, GUI will follow
- **Hierarchical structure**: Each app in its own directory with compose.yaml + optional metadata
- **Copy on install**: Apps copied to local project directory (consistent with existing workflow)
- **Per-app tracking**: Each installed app has its own app.json for origin/version tracking
- **Type validation**: CLI-side validation for environment variables (cockpit uses --json output)
- **Metadata optional**: Apps work without metadata; metadata enables better GUI experience

### Commands

#### Repository Management
```bash
comquad repo add <url> [--name <alias>] [--branch <branch>]
comquad repo remove <name|url>
comquad repo list
comquad repo update [name]
```

#### App Management
```bash
comquad app search <query>
comquad app install <app> [--version <version>] [--env KEY=VALUE ...] [-y]
comquad app info <app>
comquad app upgrade <app>
comquad app list [--installed|--available]
comquad app remove <app>
```

### Directory Structure

#### Repository Structure (source)
```
my-comquad-apps/
├── repo.yaml          # Optional repo metadata
├── apps/
│   ├── nginx-simple/
│   │   ├── compose.yaml
│   │   └── app.yaml   # Optional app metadata
│   ├── wordpress/
│   │   ├── compose.yaml
│   │   ├── app.yaml
│   │   └── .env.example
```

#### Installed Apps (local)
```
~/.local/share/comquad/apps/
├── wordpress/
│   ├── app.json      # { "repo": "...", "app": "wordpress", "version": "v1.0.0", "installed_at": "..." }
│   ├── compose.yaml
│   └── .env
└── nginx-simple/
    ├── app.json
    └── compose.yaml
```

### Metadata Format

#### repo.yaml (optional, repo-level)
```yaml
name: "Community Apps"
description: "Curated collection of comquad apps"
maintainer: "John Doe"
homepage: "https://github.com/..."
```

#### app.yaml (optional, app-level, GUI-focused)
```yaml
name: "WordPress"
description: "WordPress CMS with MySQL"
icon: "icon.svg"
categories: ["cms", "blog"]

# GUI field definitions + env defaults
environment:
  MYSQL_ROOT_PASSWORD:
    description: "MySQL root password"
    type: "password"
    required: true
  SITE_TITLE:
    description: "Site title"
    default: "My WordPress"
  PORT:
    description: "HTTP port"
    type: "number"
    default: 8080
```

### Environment Variable Handling

**Interactive mode (default):**
- Prompts for required variables
- Shows defaults for optional variables
- User can accept defaults or provide values

**Non-interactive mode:**
- `-y` flag: skip prompts, use defaults (fail if required missing)
- `--env KEY=VALUE`: provide specific values
- Can combine: `comquad app install wordpress -y --env MYSQL_ROOT_PASSWORD=secret`

**Type validation (CLI-side):**
- `password`: masked input, no validation
- `number`: numeric validation
- `url`: URL format validation
- Default (no type): string, no validation

### Versioning

- **Git tags** as source of truth (e.g., `wordpress-v1.0.0`)
- **Version field** in app.yaml optional (for display when no tag)
- Tag takes precedence if both exist

### Installation Flow

1. `comquad app install wordpress`
2. If `app.yaml` has environment vars → CLI prompts for required ones (or uses defaults with `-y`)
3. Copy `compose.yaml` to `~/.local/share/comquad/apps/wordpress/`
4. Write provided env vars to `.env` in project dir
5. Write `app.json` with repo origin and version
6. Run `comquad up` in that directory

### Future Scope (deferred)

- **x-init extension**: Post-install setup commands (init containers)
- **App dependencies**: Declare dependencies between apps
- **App groups**: Install multiple related apps together
- **Custom cockpit UI**: Render custom fields in cockpit plugin based on app.yaml

---
## 🔄 Podman Compose Compatibility Layer & Provider

Implemented: the `comquad compose` command layer (up/down/ps/logs/start/stop/restart/exec/build/pull/run) and provider mode (`docker-compose`/`podman-compose` symlink, `compose_providers` in `containers.conf`, or `PODMAN_COMPOSE_PROVIDER`). See README's [Compose Compatibility](./README.md#compose-compatibility) and ARCHITECTURE.md for behaviour and flag translation.

Open items (deferred from the original plan):

- Orphan detection (`--remove-orphans` semantics) — query podman for containers with the project label and stop those not in the current compose file.
- Service filtering for `up`/`build`/`pull [service...]` (arguments currently fail loudly with "not supported yet").
- `--env-file` support and `COMPOSE_FILE` multi-file support.
- `docker-compose.yml` legacy `version:` field handling.
- `watch` command (file watching).
- `scale` command (needs scaling support first).

### References

- podman compose source: https://github.com/containers/podman/blob/main/cmd/podman/compose.go
- docker compose docs: https://docs.docker.com/compose/reference/
- podman-compose: https://github.com/containers/podman-compose
