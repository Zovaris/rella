<div align="center">

# rella

**Scheduled development cache cleanup, without the cron guesswork.**

A small Go tool that cleans Go, Rust, Node, Homebrew and pnpm caches on a schedule you choose. Pick a preset, pick a time, and check the last run whenever you want.

[![CI](https://github.com/Zovaris/rella/actions/workflows/ci.yml/badge.svg)](https://github.com/Zovaris/rella/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zovaris/rella?style=flat-square)](https://github.com/Zovaris/rella/releases/latest)
![License](https://img.shields.io/badge/license-MIT-green)

[Install](#install) · [Quick start](#quick-start) · [Scheduling](#scheduling) · [Presets](#presets) · [Commands](#commands) · [Status and doctor](#status-and-doctor) · [Configuration](#configuration) · [Development](#development)

</div>

---

## Why

Build caches grow quietly until a disk is full. Deleting them by hand is tedious, and a raw cron job has no idea which projects are still in use or whether the last run worked.

rella keeps the safe rules in one place: only idle projects, only restorable `node_modules`, one explicit dry-run switch, and a status record you can read. Scheduling uses `launchd`, so missed runs execute when the Mac wakes up.

## What it does

- **Go** — `go clean -cache -testcache`; the module cache is opt-in.
- **Rust** — `target/` of idle projects and downloaded `.crate` archives. Extracted sources stay in place, so builds keep working.
- **Node** — `node_modules/` of idle projects **with a lockfile**, restorable with `npm ci` or `pnpm install --frozen-lockfile`.
- **Homebrew** — `brew cleanup -s`.
- **pnpm** — `pnpm store prune`. Tools that are not installed are skipped.
- **Presets** — named task sets, so choosing "Rust cache only" is one selection.
- **Status** — the last run's time, result, freed bytes and errors, written atomically on every run.

## Install

| | |
|---|---|
| **Homebrew** (macOS, Linux) | `brew install sthbryan/tap/rella` |
| **Install script** (macOS, Linux) | `curl -fsSL https://raw.githubusercontent.com/Zovaris/rella/main/install.sh \| sh` |
| **Released binary** | `rella-{macos,linux,windows}-{x64,arm64}` from the [latest release](https://github.com/Zovaris/rella/releases/latest) |
| **From source** | `go build -o ~/.local/bin/rella ./cmd/rella`, with Go 1.26+ |

The script downloads the binary for your OS and architecture, verifies it against `SHA256SUMS`, clears the macOS quarantine flag and installs it to `~/.local/bin`. Set `INSTALL_DIR` to change the destination or `RELLA_VERSION=v0.1.0` to pin a version. Homebrew installs are upgraded with `brew upgrade sthbryan/tap/rella`; `rella update` deliberately leaves them alone so Homebrew's file list stays in sync.

> [!NOTE]
> Scheduling uses each platform's native scheduler: launchd on macOS, a systemd user timer on Linux, and Task Scheduler on Windows. Run `rella install` on the machine you want to schedule.

## Quick start

```bash
rella configure            # pick a preset, a schedule and the idle threshold
rella install --kickstart  # write the launchd agent and run once
rella status               # schedule summary, next run and last result
rella doctor               # verify config, scheduler, binary and tools
```

The form shows the last run first. Choose `rust` and you only choose when it runs; choose `custom` to pick tasks yourself. Press `Esc` or `Ctrl+C` to leave the form without saving.

```bash
rella configure --preset rust --schedule weekly --weekday 6 --hour 3 --apply
rella configure --schedule custom --every 6
```

Non-interactive configuration writes the same TOML file and skips the form.

## Scheduling

| Platform | What `rella install` writes |
|---|---|
| macOS | `~/Library/LaunchAgents/dev.bryan.rella.plist` (launchd) |
| Linux | `~/.config/systemd/user/rella.service` and `rella.timer` (systemd user) |
| Windows | A scheduled task named `rella` (Task Scheduler) |

`daily`, `weekly`, `monthly` and `custom` (every N hours) map to the native trigger on each platform. `rella uninstall` removes the job; `rella status` shows the trigger, the countdown to the next run and the last result.

## Presets

| Preset | Tasks |
|---|---|
| `all` | Go, Rust, Node, Homebrew, pnpm |
| `go-rust` | Go build cache and Rust cache |
| `rust` | Rust cache only |
| `go` | Go build cache only |
| `quick` | Go, Homebrew, pnpm |
| `node` | `node_modules` only |

A preset seeds the `tasks` list; the config stores only the resulting list, so editing the file by hand never fights the form.

## Commands

| Command | Effect |
|---|---|
| `rella configure` | Interactive preset, task and schedule form |
| `rella run [--apply\|--dry-run]` | Run cleanup; the config decides whether files are deleted |
| `rella status` | Schedule summary: trigger, countdown to the next run, last result and details |
| `rella doctor` | Check binary, config, state, scheduler, scheduled job and cleanup tools |
| `rella jobs` | List rella jobs with state, trigger, countdown and last result |
| `rella pause` | Disable the job without deleting it (persists across reboots) |
| `rella resume` | Re-enable a paused job |
| `rella install [--kickstart]` | Write and load the scheduled job, also re-enables a paused job |
| `rella uninstall` | Remove the scheduled job |
| `rella update [--check]` | Update the binary from the latest GitHub release |
| `rella version` | Print the version |

Run `rella <command> -h` for the flags. `status`, `doctor` and `jobs` accept `--config`.

## Status and doctor

`status` answers "what is scheduled and how did it go":

```
rella status

  Scheduler    launchd agent · installed, loaded
  Job          dev.bryan.rella
  Runs         daily at 22:00
  Next         in 1h 32m (Sun 06 Dec 22:00)
  Last run     2026-12-07T02:15:39Z · success · 11m ago
               tasks go, rust · freed 0 B · trigger launchd
  Config       ~/.config/rella/config.toml
  Binary       /opt/homebrew/bin/rella
  Scope        root ~/Codes · idle 30d · live cleanup
```

The next-run time is computed in local time from the config. For `custom` schedules it is an estimate based on the last activation, because launchd counts the interval from when the job last ran.

`doctor` answers "is everything actually working?" — it checks the running binary, config validity, the last run, the scheduler's loaded state, whether the scheduled binary and config still match, the tools required by your enabled tasks, and that the config/state directories are writable:

```
rella doctor

  ok    binary      /opt/homebrew/bin/rella · 0.1.0
  ok    config      ~/.config/rella/config.toml · valid
  ok    state       last run success · 11m ago
  ok    scheduler   launchd agent · installed, loaded
  ok    job binary  /opt/homebrew/bin/rella · matches
  warn  tools       cargo (rust) not found · task will be skipped
  ok    paths       config and state directories writable

  6 ok · 1 warning · 0 failed
```

Warnings still exit 0; a failed check exits 1. Running `doctor` with `go run` reports a `job binary` failure because the temporary build is not the scheduled binary — run the installed binary instead.

## Jobs and pausing

`rella jobs` lists every rella job the platform scheduler knows about:

```
rella jobs

  JOB                SCHEDULER           STATE    SCHEDULE             NEXT           LAST RUN
  dev.bryan.rella    launchd agent       active   daily at 22:00       in 1h 14m      success · 29m ago

  1 job(s) · 'rella pause' disables, 'rella resume' re-enables
```

`STATE` is `active`, `paused` or `not loaded`. Pausing keeps the config, the plist/unit/task and the last-run history. It uses `launchctl disable` on macOS, `systemctl --user disable --now` on Linux and `schtasks /Change /DISABLE` on Windows, so it survives a reboot. `rella resume` reverses it, and `rella install` also clears a paused state.

```bash
rella pause     # stop running the job; nothing is deleted
rella resume    # run it on its normal schedule again
```

`rella uninstall` is the destructive option: it removes the job entirely.

## Configuration

`~/.config/rella/config.toml` (override with `RELLA_CONFIG`):

```toml
root = "/Users/sthbryan/Codes"
tasks = ["go", "rust", "node", "brew", "pnpm"]
older_than_days = 30
dry_run = false
modcache = false

[schedule]
kind = "daily"          # daily | weekly | monthly | custom
hour = 3
minute = 0
weekday = 6             # 0=Sun ... 6=Sat, used by weekly
day = 1                 # used by monthly
interval_hours = 6      # used by custom (StartInterval)
```

`dry_run = true` logs actions without deleting anything. `older_than_days = 0` includes active projects; the default of 30 skips any project with a source change in the last month. `modcache = true` adds `go clean -modcache`, which forces re-downloads and is best kept off on a daily schedule.

The form writes this file through a temporary file and a rename, so a crash cannot leave a half-written config.

## State and logs

Every run writes `~/.local/state/rella/last-run.json` with start and end times, `success` / `failure` / `interrupted`, trigger, freed bytes, selected tasks and errors. A file lock prevents overlapping runs, and a `running` record older than two hours is reported as `interrupted`.

Human-readable output goes to `~/Library/Logs/rella.log` and `~/Library/Logs/rella.err.log`.

## Development

```bash
go test ./...
go vet ./...
gofmt -l cmd internal
scripts/bootstrap.sh --kickstart   # build locally, install the agent, run once
```

```
cmd/rella           entry point and command dispatch
internal/config     TOML config, defaults and validation
internal/tasks      task registry, presets and cleanup implementations
internal/schedule   launchd plist rendering and agent management
internal/state      atomic run records and the run lock
internal/ui         huh forms and status output
internal/version    version injected by the release workflow
install.sh          released-binary installer
scripts/bootstrap.sh  local build and agent install
```

Tagged `v*` releases build macOS and Linux binaries for x64 and arm64 in CI, attach `SHA256SUMS`, and publish them on GitHub.

---

<p align="center">
  <sub>MIT License · © 2026 Bryan Villafuerte</sub>
</p>
