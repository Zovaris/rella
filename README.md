<div align="center">

# rella

**Scheduled development cache cleanup, without the cron guesswork.**

A small Go tool that cleans Go, Rust, Node, Homebrew and pnpm caches on a schedule you choose. Pick a preset, pick a time, and check the last run whenever you want.

[![CI](https://github.com/Zovaris/rella/actions/workflows/ci.yml/badge.svg)](https://github.com/Zovaris/rella/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zovaris/rella?style=flat-square)](https://github.com/Zovaris/rella/releases/latest)
![License](https://img.shields.io/badge/license-MIT-green)

[Install](#install) · [Quick start](#quick-start) · [Scheduling](#scheduling) · [Presets](#presets) · [Commands](#commands) · [Status, jobs and doctor](#status-jobs-and-doctor) · [Jobs and pausing](#jobs-and-pausing) · [For agents](#for-agents) · [Configuration](#configuration) · [Development](#development)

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
rella jobs add weekend --preset rust --schedule weekly --weekday 6 --hour 9
rella jobs manage          # interactive menu for jobs
rella history              # recent runs and their results
```

The wizard asks what the job should do, when it should run, and whether to preview or execute. It shows only the fields for the selected action and schedule. Press `Shift+Tab` to go back or `Esc` to leave without saving.

```bash
rella configure --preset rust --schedule weekly --weekday 6 --hour 3 --apply
rella configure --schedule custom --every 6
```

Non-interactive configuration writes the same TOML file and skips the form.

## Custom commands

Run `rella jobs add <name>` and select **Run my own command**. Enter the executable name or absolute path, then enter one argument per line. For example, enter `brew` as the program and `update` as its argument. Choose a daily schedule and **Execute on schedule** to enable it.

The equivalent non-interactive command is:

```bash
rella jobs add brew-update --schedule daily --hour 9 --apply -- brew update
```

Command jobs start in preview mode by default. `--apply` enables execution for that job and leaves the shared cleanup mode alone. Use `rella run --job <name> --dry-run` to preview a run. Rella passes arguments directly to the executable, uses the user's home directory as the working directory, and records the result and command output in the usual history and logs. Use an absolute executable path if the scheduler's PATH cannot find it.

In TOML and `jobs apply` JSON, define `command` as an array containing the executable followed by its arguments. Use `dry_run = false` in TOML or `"dry_run": false` in that job's JSON object to enable execution.

## Scheduling

| Platform | What `rella install` writes |
|---|---|
| macOS | `~/Library/LaunchAgents/dev.bryan.rella[.<job>].plist` (launchd) |
| Linux | `~/.config/systemd/user/dev.bryan.rella[.<job>].{service,timer}` (systemd user) |
| Windows | A scheduled task named `dev.bryan.rella[.<job>]` (Task Scheduler) |

`daily`, `weekly`, `monthly` and `custom` (every N hours) map to the native trigger on each platform. Jobs have names: the original `default` job keeps the plain `dev.bryan.rella` label, and every other job gets a `.name` suffix. Each scheduled command includes `--job <name>` so the right task list runs at the right time.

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
| `rella configure [--job]` | Interactive preset, task and schedule form |
| `rella edit [--job] [flags]` | Edit a job and reinstall it in one step |
| `rella run [--apply\|--dry-run] [--job]` | Run a job; the config decides whether it executes |
| `rella status [--json] [--job]` | Schedule summary: trigger, countdown to the next run, last result and details |
| `rella doctor [--fix]` | Check binary, config, state, scheduler, jobs and cleanup tools; `--fix` reinstalls stale jobs |
| `rella jobs` | List rella jobs with state, trigger, countdown and last result |
| `rella jobs manage` | Interactive menu: add, edit, remove, pause, resume and list jobs |
| `rella jobs add <name> [flags] [-- program args…]` | Add a named job and schedule it; with no flags it opens the form |
| `rella jobs edit <name> [flags]` | Edit a named job (`rella jobs edit <name> --hour 10`); with no flags it opens the form |
| `rella jobs rm <name>` | Remove a named job from the config and from the scheduler |
| `rella jobs apply [--file F\|-] [--prune] [--no-install] [--json]` | Apply a JSON job definition, save and reinstall in one call |
| `rella pause [--job]` | Disable a job without deleting it (persists across reboots) |
| `rella resume [--job]` | Re-enable a paused job |
| `rella install [--job] [--kickstart]` | Write and load the scheduled job(s), also re-enables paused jobs |
| `rella uninstall [--job]` | Remove scheduled job(s) |
| `rella history [--json] [-n N]` | Recent runs and their results |
| `rella logs [--job] [-n N]` | Tail the last lines of a job's logs |
| `rella update [--check]` | Update the binary from the latest GitHub release |
| `rella version` | Print the version |

Run `rella <command> -h` for the flags. `status`, `doctor`, `jobs`, `configure`, `edit`, `install`, `uninstall`, `pause` and `resume` accept `--config`; commands that take a job accept `--job`. `jobs apply` reads the JSON document from stdin when `--file` is omitted, and prints its result as JSON with `--json`.

## Status, jobs and doctor

`status` answers "what is scheduled and how did it go" for one job (`--job`, default by default):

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

The next-run time is computed in local time from the config. For `custom` schedules it is an estimate based on the job's last activation, because launchd counts the interval from when the job last ran. `status --json`, `jobs --json` and `history --json` produce machine-readable output with the same fields.

`doctor` answers "is everything actually working?" — it checks the running binary, config validity, the last run, the scheduler's loaded state, whether the scheduled binary and config still match, the tools required by your enabled tasks, and that the config/state directories are writable:

```
rella doctor

  ok    binary             /opt/homebrew/bin/rella · 0.3.0
  ok    config             ~/.config/rella/config.toml · valid · 1 job(s)
  ok    state              last run success · 11m ago
  ok    job default        launchd agent · installed, loaded
  ok    job default binary /opt/homebrew/bin/rella · matches
  warn  tools             cargo (rust) not found · task will be skipped
  ok    paths             config and state directories writable

  7 ok · 1 warning · 0 failed
```

Warnings still exit 0; a failed check exits 1. `rella doctor --fix` reinstalls jobs whose scheduled binary or config path is stale, then re-checks everything. Running `doctor` with `go run` reports a `job binary` failure because the temporary build is not the scheduled binary — run the installed binary instead.

## Jobs and pausing

You can run several jobs with different task lists and schedules. `rella jobs` lists every rella job the platform scheduler knows about:

```
rella jobs

  JOB       SCHEDULER       STATE    SCHEDULE                 NEXT               LAST RUN
  default   launchd agent   active   daily at 22:00           in 1h 1m           success · 1m ago
  weekend   launchd agent   active   weekly on Sat at 09:00   in 5d 12h 2m       —
```

`STATE` is `active`, `paused` or `not loaded`. Add, edit and remove jobs with:

```bash
rella jobs add weekend --preset rust --schedule weekly --weekday 6 --hour 9
rella jobs edit weekend --hour 10
rella edit --job default --hour 23          # save + reinstall in one step
rella jobs rm weekend                       # remove from config and scheduler
```

`rella edit` accepts the same flags as the non-interactive `configure` (`--preset`, `--tasks go,rust`, `--schedule`, `--hour`, `--minute`, `--weekday`, `--day`, `--every`, `--root`, `--older-than`, `--apply`, `--dry-run`, `--name` to rename). It reinstalls every configured job so the scheduler can never drift from the config; use `--no-install` to only save the file.

For a keyboard-driven flow, `rella jobs manage` opens a menu to add, edit, remove, pause, resume and list jobs. `rella jobs add <name>` and `rella jobs edit <name>` also open the same form when you give them no flags. `Esc` or `Ctrl+C` leaves any form without saving.

Pausing keeps the config, the plist/unit/task and the run history. It uses `launchctl disable` on macOS, `systemctl --user disable --now` on Linux and `schtasks /Change /DISABLE` on Windows, so it survives a reboot. `rella resume` reverses it, and `rella install` also clears a paused state. `rella uninstall` is the destructive option: it removes the scheduled job without touching the config.

```bash
rella pause --job weekend
rella resume --job weekend
rella pause                  # all configured jobs
```

## For agents

`rella jobs apply` is the declarative entry point: one call validates the jobs, saves the config and reinstalls them. It never prompts, so it works from a file or a pipe:

```bash
rella jobs apply --file jobs.json --json
cat jobs.json | rella jobs apply --json
```

```json
{
  "root": "/Users/me/Codes",
  "older_than_days": 30,
  "dry_run": false,
  "modcache": false,
  "jobs": [
    {
      "name": "default",
      "tasks": ["go", "rust"],
      "schedule": { "kind": "daily", "hour": 22 }
    },
    {
      "name": "weekend",
      "tasks": ["rust"],
      "schedule": { "kind": "weekly", "weekday": 6, "hour": 9 }
    }
  ]
}
```

Only `jobs` is required. Omitted global settings keep their current value; omitted schedule fields use the defaults (`daily`, 03:00, weekday 6, day 1, every 6 hours). Names must be lowercase letters, digits, `-` or `_`; unknown fields, unknown tasks and invalid values are rejected. `--prune` removes jobs that are not in the document; without it, the listed jobs are upserted and the rest are left alone. `--no-install` only saves the file.

The JSON result has a stable shape:

```json
{
  "ok": true,
  "config": "~/.config/rella/config.toml",
  "scheduler": "launchd agent",
  "root": "~/Codes",
  "older_than_days": 30,
  "dry_run": false,
  "modcache": false,
  "jobs": [
    { "name": "default", "label": "dev.bryan.rella", "runs": "daily at 22:00", "status": "installed" }
  ]
}
```

`ok` is `false` and the exit code is `1` on any validation, scheduler or save error. If a scheduler operation or the save fails, Rella attempts to undo the scheduler changes and reports any errors during recovery. `removed` lists jobs removed from the config, `uninstalled` lists those actually removed from the scheduler (empty with `--no-install`). Exit codes are consistent across commands: `0` success, `1` failure (including invalid input), `2` invalid command usage. For read-only checks, `status --json`, `jobs --json` and `history --json` expose the same fields as their text output. Point any command at an isolated config with `RELLA_CONFIG=/tmp/rella-test.toml` to try changes without touching the real one.

## Configuration

`~/.config/rella/config.toml` (override with `RELLA_CONFIG`):

```toml
root = "/Users/sthbryan/Codes"
older_than_days = 30
dry_run = false
modcache = false

[[jobs]]
  name = "default"
  tasks = ["go", "rust"]
  [jobs.schedule]
    kind = "daily"          # daily | weekly | monthly | custom
    hour = 22
    minute = 0
    weekday = 6             # 0=Sun ... 6=Sat, used by weekly
    day = 1                 # used by monthly
    interval_hours = 6      # used by custom (StartInterval)

[[jobs]]
  name = "weekend"
  tasks = ["rust"]
  [jobs.schedule]
    kind = "weekly"
    hour = 9
    weekday = 6
```

`root`, `older_than_days`, `dry_run` and `modcache` are shared by all jobs; each job owns only its `name`, `tasks` and `schedule`. Names must be lowercase letters, digits, `-` or `_` (max 32 chars). Configs written by v0.1/v0.2 with a top-level `tasks` and `[schedule]` are migrated automatically to a single job named `default` the next time rella saves the file.

`dry_run = true` logs actions without deleting anything. `older_than_days = 0` includes active projects; the default of 30 skips any project with a source change in the last month. `modcache = true` adds `go clean -modcache`, which forces re-downloads and is best kept off on a daily schedule.

The form writes this file through a temporary file and a rename, so a crash cannot leave a half-written config.

## State and logs

Every run writes `~/.local/state/rella/last-run.json` with start and end times, `success` / `failure` / `interrupted`, trigger, job name, freed bytes, selected tasks and errors. The last 50 runs are kept in `~/.local/state/rella/history.json` and shown by `rella history`. A file lock prevents overlapping runs, and a `running` record older than two hours is reported as `interrupted`.

On macOS, human-readable output goes to `~/Library/Logs/rella[.<job>].log` and `rella[.<job>].err.log`; on Linux and Windows it goes to the state directory. `rella logs [--job] [-n N]` tails the last lines of both files without opening them by hand.

## Development

```bash
go test ./...
go vet ./...
gofmt -l cmd internal
scripts/bootstrap.sh --kickstart   # build locally, install the agent, run once
```

```
cmd/rella           entry point and command dispatch
internal/config     TOML config, named jobs, defaults and validation
internal/tasks      task registry, presets and cleanup implementations
internal/schedule   launchd/systemd/Task Scheduler jobs, trigger rendering, log paths
internal/state      atomic run records, history, logs and the run lock
internal/ui         huh forms, job menu, apply, status, jobs, doctor, history and logs
internal/version    version injected by the release workflow
install.sh          released-binary installer
scripts/bootstrap.sh  local build and agent install
```

Tagged `v*` releases build macOS and Linux binaries for x64 and arm64 in CI, attach `SHA256SUMS`, and publish them on GitHub.

---

<p align="center">
  <sub>MIT License · © 2026 Bryan Villafuerte</sub>
</p>
