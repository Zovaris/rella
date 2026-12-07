package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"rella/internal/config"
	"rella/internal/schedule"
	"rella/internal/state"
	"rella/internal/tasks"
	"rella/internal/ui"
	"rella/internal/update"
	"rella/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	code := 0
	switch os.Args[1] {
	case "run":
		code = runCmd(os.Args[2:])
	case "configure":
		code = configureCmd(os.Args[2:])
	case "install":
		code = installCmd(os.Args[2:])
	case "uninstall":
		code = uninstallCmd(os.Args[2:])
	case "status":
		code = statusCmd(os.Args[2:])
	case "doctor":
		code = doctorCmd(os.Args[2:])
	case "jobs":
		code = jobsCmd(os.Args[2:])
	case "pause":
		code = pauseCmd(os.Args[2:])
	case "resume":
		code = resumeCmd(os.Args[2:])
	case "version":
		fmt.Println(version.Version)
	case "update":
		code = updateCmd(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		code = 2
	}
	os.Exit(code)
}

func usage() {
	fmt.Println(`rella — scheduled dev cache cleanup

Usage:
  rella configure              interactive form: preset, tasks, schedule
  rella run [--apply]           run cleanup; config decides dry-run by default
  rella status                  schedule summary and last run
  rella doctor                  check config, scheduler, binary and tools
  rella jobs                    list scheduled jobs and their state
  rella pause                   disable the job without deleting it
  rella resume                  re-enable a paused job
  rella install                 write and load the scheduled job
  rella uninstall               remove the scheduled job
  rella update [--check]         update the binary from the latest release
  rella version                 print the version

Run 'rella <command> -h' for flags.`)
}

func runCmd(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	apply := fs.Bool("apply", false, "override dry_run and delete")
	dryRun := fs.Bool("dry-run", false, "override dry_run and only report")
	trigger := fs.String("trigger", "manual", "who started the run")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	doApply := !cfg.DryRun
	if *apply {
		doApply = true
	}
	if *dryRun {
		doApply = false
	}

	unlock, err := state.Lock()
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	defer unlock()

	selected := selectedMap(cfg.Tasks)
	rec := state.Run{
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		Status:    "running",
		DryRun:    !doApply,
		Trigger:   *trigger,
		Tasks:     tasks.SelectedIDs(selected),
		PID:       os.Getpid(),
	}
	if err := state.Write(rec); err != nil {
		fmt.Println("rella:", err)
		return 1
	}

	home, _ := os.UserHomeDir()
	rep := tasks.Run(tasks.Options{
		Root:          cfg.Root,
		Home:          home,
		Selected:      selected,
		OlderThanDays: cfg.OlderThanDays,
		ModCache:      cfg.ModCache,
		Apply:         doApply,
	})
	rec.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	rec.Status = "success"
	if len(rep.Errors) > 0 {
		rec.Status = "failure"
	}
	rec.FreedBytes = rep.FreedBytes
	rec.Errors = rep.Errors
	if err := state.Write(rec); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Status: %s | freed %s | errors %d\n", rec.Status, tasks.Human(rep.FreedBytes), len(rep.Errors))
	if len(rep.Errors) > 0 {
		return 1
	}
	return 0
}

func configureCmd(args []string) int {
	fs := flag.NewFlagSet("configure", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	preset := fs.String("preset", "", "preset name: all, rust, go, quick, node")
	kind := fs.String("schedule", "", "daily, weekly, monthly, custom")
	hour := fs.Int("hour", -1, "0-23")
	minute := fs.Int("minute", -1, "0-59")
	weekday := fs.Int("weekday", -1, "0=Sun ... 6=Sat")
	day := fs.Int("day", -1, "1-31")
	every := fs.Int("every", -1, "interval in hours for custom")
	root := fs.String("root", "", "projects root")
	older := fs.Int("older-than", -1, "idle threshold in days")
	apply := fs.Bool("apply", false, "set dry_run = false")
	dryRun := fs.Bool("dry-run", false, "set dry_run = true")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if *preset == "" && *kind == "" {
		if err := ui.Configure(*cfgPath, cfg); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		return 0
	}

	next := cfg
	if *preset != "" {
		p, ok := tasks.PresetByName(*preset)
		if !ok {
			fmt.Printf("rella: unknown preset %q\n", *preset)
			return 2
		}
		next.Tasks = p.Tasks
	}
	if *kind != "" {
		next.Schedule.Kind = *kind
	}
	if *hour >= 0 {
		next.Schedule.Hour = *hour
	}
	if *minute >= 0 {
		next.Schedule.Minute = *minute
	}
	if *weekday >= 0 {
		next.Schedule.Weekday = *weekday
	}
	if *day >= 0 {
		next.Schedule.Day = *day
	}
	if *every >= 0 {
		next.Schedule.IntervalHours = *every
	}
	if *root != "" {
		next.Root = *root
	}
	if *older >= 0 {
		next.OlderThanDays = *older
	}
	if *apply {
		next.DryRun = false
	}
	if *dryRun {
		next.DryRun = true
	}
	if err := config.Save(*cfgPath, next); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Saved %s\n", *cfgPath)
	return 0
}

func installCmd(args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	kickstart := fs.Bool("kickstart", false, "run once right after installing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	home, _ := os.UserHomeDir()
	binary := installedBinary(home)
	if _, err := os.Stat(binary); err != nil {
		fmt.Println("rella: install the binary first (brew install sthbryan/tap/rella or scripts/install.sh)")
		return 1
	}
	absCfg, err := filepath.Abs(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	sched := schedule.Current()
	if err := sched.Install(cfg, binary, absCfg); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Scheduled with %s\n", sched.Describe())
	fmt.Printf("Schedule: %s | dry_run: %t | tasks: %v\n", cfg.Schedule.Kind, cfg.DryRun, cfg.Tasks)
	if *kickstart {
		if err := sched.Kickstart(); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		fmt.Println("Test run started; check 'rella status'")
	}
	return 0
}

func uninstallCmd(args []string) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := schedule.Current().Uninstall(); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Println("Schedule removed")
	return 0
}

func updateCmd(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	check := fs.Bool("check", false, "only report the latest version")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	latest, found, err := update.Check(version.Version)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if *check {
		fmt.Printf("Current: %s | Latest: %s\n", version.Version, latest)
		return 0
	}
	// Replacing a brew symlink would desync Homebrew's file list.
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil && strings.Contains(real, "/Cellar/") {
			fmt.Println("rella: installed with Homebrew; use 'brew upgrade sthbryan/tap/rella' instead")
			return 0
		}
	}
	if !found {
		fmt.Printf("Already up to date: %s\n", latest)
		return 0
	}
	installed, err := update.Apply(version.Version)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Updated to %s\n", installed)
	return 0
}

func statusCmd(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ui.Status(*cfgPath)
	return 0
}

func doctorCmd(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return ui.Doctor(*cfgPath)
}

func jobsCmd(args []string) int {
	fs := flag.NewFlagSet("jobs", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return ui.Jobs(*cfgPath)
}

func pauseCmd(args []string) int {
	fs := flag.NewFlagSet("pause", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := schedule.Current().Pause(); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Println("Job paused; run 'rella resume' to re-enable it")
	return 0
}

func resumeCmd(args []string) int {
	fs := flag.NewFlagSet("resume", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := schedule.Current().Resume(); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Println("Job resumed")
	return 0
}

func installedBinary(home string) string {
	// Schedule the binary that is actually running, so a brew install points
	// at the brew binary instead of a stale ~/.local/bin copy.
	if exe, err := os.Executable(); err == nil {
		if _, err := os.Stat(exe); err == nil {
			return exe
		}
	}
	if runtime.GOOS == "windows" {
		candidates := []string{}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "rella", "bin", "rella.exe"))
		}
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "rella.exe"))
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		return candidates[len(candidates)-1]
	}
	return filepath.Join(home, ".local", "bin", "rella")
}

func selectedMap(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}
