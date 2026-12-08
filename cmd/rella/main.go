package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	case "edit":
		code = editCmd(os.Args[2:])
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
	case "history":
		code = historyCmd(os.Args[2:])
	case "logs":
		code = logsCmd(os.Args[2:])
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
  rella configure                      interactive form for one job
  rella edit [--job] [flags]           edit a job and reinstall it in one step
  rella run [--apply|--dry-run] [--job]
                                       run a job; config decides dry-run by default
  rella status [--json] [--job]        schedule summary and last run
  rella doctor [--fix]                 check config, scheduler, binary and tools
  rella jobs                           list scheduled jobs and their state
  rella jobs manage                    interactive menu: add, edit, remove, pause
  rella jobs add <name> [flags] [-- program arg ...]
                                       add a job; no flags opens the form
  rella jobs edit <name> [flags]       edit a job; no flags opens the form
  rella jobs rm <name>                 remove a job from config and scheduler
  rella jobs apply [--file F|-] [--prune] [--no-install] [--json]
                                       apply a JSON job definition
  rella pause [--job]                  disable a job without deleting it
  rella resume [--job]                 re-enable a paused job
  rella install [--job]                write and load the scheduled job(s)
  rella uninstall [--job]              remove scheduled job(s)
  rella history [--json] [-n N]        recent runs and their results
  rella logs [--job] [-n N]            tail the last lines of a job's logs
  rella update [--check]               update the binary from the latest release
  rella version                        print the version

For agents:
  rella jobs apply --file jobs.json --json
  rella jobs apply --json < jobs.json
  stdin is read when --file is omitted; --prune removes jobs absent from the file.

Run 'rella <command> -h' for flags.`)
}

// parsed reports whether flag parsing succeeded and the exit code to use when
// it did not. Asking for help is a successful exit, not a usage error.
func parsed(err error) (bool, int) {
	if err == nil {
		return true, 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return false, 0
	}
	return false, 2
}

func runCmd(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	jobName := fs.String("job", "", "job to run")
	apply := fs.Bool("apply", false, "override dry_run and execute")
	dryRun := fs.Bool("dry-run", false, "override dry_run and only report")
	trigger := fs.String("trigger", "manual", "who started the run")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	job, ok := cfg.JobByName(*jobName)
	if !ok {
		fmt.Printf("rella: unknown job %q\n", *jobName)
		return 2
	}
	doApply := !job.IsDryRun(cfg)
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

	selected := selectedMap(job.Tasks)
	rec := state.Run{
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		Status:    "running",
		DryRun:    !doApply,
		Trigger:   *trigger,
		Job:       job.Name,
		Tasks:     tasks.SelectedIDs(selected),
		PID:       os.Getpid(),
	}
	if len(job.Command) > 0 {
		rec.Program = job.Command[0]
	}
	if err := state.Write(rec); err != nil {
		fmt.Println("rella:", err)
		return 1
	}

	var rep tasks.Report
	if len(job.Command) > 0 {
		if err := runCommand(job.Command, doApply); err != nil {
			fmt.Fprintln(os.Stderr, "rella:", err)
			rep.Errors = []string{err.Error()}
		}
	} else {
		home, _ := os.UserHomeDir()
		rep = tasks.Run(tasks.Options{
			Root:          cfg.Root,
			Home:          home,
			Selected:      selected,
			OlderThanDays: cfg.OlderThanDays,
			ModCache:      cfg.ModCache,
			Apply:         doApply,
		})
	}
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
	if err := state.AppendHistory(rec, 50); err != nil {
		fmt.Println("rella: could not record history:", err)
	}
	fmt.Printf("Job: %s | Status: %s | freed %s | errors %d\n", job.Name, rec.Status, tasks.Human(rep.FreedBytes), len(rep.Errors))
	if len(rep.Errors) > 0 {
		return 1
	}
	return 0
}

func runCommand(argv []string, apply bool) error {
	if !apply {
		fmt.Printf("[dry-run] would run %q\n", argv[0])
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find command working directory: %w", err)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = home
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run %q: %w", argv[0], err)
	}
	return nil
}

func configureCmd(args []string) int {
	fs := flag.NewFlagSet("configure", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	jobName := fs.String("job", "", "job to configure")
	preset := fs.String("preset", "", "preset name: all, go-rust, rust, go, quick, node")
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
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if !hasJobChanges(fs) {
		if err := ui.Configure(*cfgPath, cfg, *jobName); err != nil {
			if ui.Aborted(err) {
				return 0
			}
			fmt.Println("rella:", err)
			return 1
		}
		return 0
	}

	job, ok := cfg.JobByName(*jobName)
	if !ok {
		fmt.Printf("rella: unknown job %q\n", *jobName)
		return 2
	}
	if *preset != "" {
		p, ok := tasks.PresetByName(*preset)
		if !ok {
			fmt.Printf("rella: unknown preset %q\n", *preset)
			return 2
		}
		job.Tasks = p.Tasks
		job.Command, job.DryRun = nil, nil
	}
	if *kind != "" {
		job.Schedule.Kind = *kind
	}
	if *hour >= 0 {
		job.Schedule.Hour = *hour
	}
	if *minute >= 0 {
		job.Schedule.Minute = *minute
	}
	if *weekday >= 0 {
		job.Schedule.Weekday = *weekday
	}
	if *day >= 0 {
		job.Schedule.Day = *day
	}
	if *every >= 0 {
		job.Schedule.IntervalHours = *every
	}
	if *root != "" {
		cfg.Root = *root
	}
	if *older >= 0 {
		cfg.OlderThanDays = *older
	}
	setRunMode(&cfg, &job, *apply, *dryRun)
	cfg.UpsertJob(job)
	if err := config.Save(*cfgPath, cfg); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Saved %s (job %s); run 'rella install' to apply\n", *cfgPath, job.Name)
	return 0
}

func editCmd(args []string) int {
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	jobName := fs.String("job", "", "job to edit")
	newName := fs.String("name", "", "rename the job")
	preset := fs.String("preset", "", "preset name: all, go-rust, rust, go, quick, node")
	taskList := fs.String("tasks", "", "comma-separated task ids")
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
	noInstall := fs.Bool("no-install", false, "save config without reinstalling")
	flags, positional := splitFlags(fs, args)
	if ok, code := parsed(fs.Parse(flags)); !ok {
		return code
	}
	if len(positional) > 1 {
		fmt.Println("rella: usage: rella edit [--job name] [flags]")
		return 2
	}
	if len(positional) == 1 {
		if *jobName != "" && *jobName != positional[0] {
			fmt.Printf("rella: conflicting job names %q and %q\n", *jobName, positional[0])
			return 2
		}
		*jobName = positional[0]
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if !hasJobChanges(fs) {
		if err := ui.Configure(*cfgPath, cfg, *jobName); err != nil {
			if ui.Aborted(err) {
				return 0
			}
			fmt.Println("rella:", err)
			return 1
		}
		if !*noInstall {
			cfg, err = config.Load(*cfgPath)
			if err != nil {
				fmt.Println("rella:", err)
				return 1
			}
			return installAndReport(cfg, *cfgPath)
		}
		return 0
	}

	job, ok := cfg.JobByName(*jobName)
	if !ok {
		fmt.Printf("rella: unknown job %q\n", *jobName)
		return 2
	}
	oldName := job.Name

	if *preset != "" {
		p, ok := tasks.PresetByName(*preset)
		if !ok {
			fmt.Printf("rella: unknown preset %q\n", *preset)
			return 2
		}
		job.Tasks = p.Tasks
		job.Command, job.DryRun = nil, nil
	}
	if *taskList != "" {
		ids := []string{}
		for _, id := range strings.Split(*taskList, ",") {
			id = strings.TrimSpace(id)
			if id != "" {
				ids = append(ids, id)
			}
		}
		job.Tasks = ids
		job.Command, job.DryRun = nil, nil
	}
	if *kind != "" {
		job.Schedule.Kind = *kind
	}
	if *hour >= 0 {
		job.Schedule.Hour = *hour
	}
	if *minute >= 0 {
		job.Schedule.Minute = *minute
	}
	if *weekday >= 0 {
		job.Schedule.Weekday = *weekday
	}
	if *day >= 0 {
		job.Schedule.Day = *day
	}
	if *every >= 0 {
		job.Schedule.IntervalHours = *every
	}
	if *newName != "" {
		job.Name = *newName
	}
	if *root != "" {
		cfg.Root = *root
	}
	if *older >= 0 {
		cfg.OlderThanDays = *older
	}
	setRunMode(&cfg, &job, *apply, *dryRun)
	if job.Name != oldName {
		if _, exists := cfg.JobByName(job.Name); exists {
			fmt.Printf("rella: job %q already exists\n", job.Name)
			return 2
		}
		cfg.RemoveJob(oldName)
	}
	cfg.UpsertJob(job)
	if err := config.Save(*cfgPath, cfg); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Saved %s (job %s)\n", *cfgPath, job.Name)

	if !*noInstall {
		if code := installAndReport(cfg, *cfgPath); code != 0 {
			return code
		}
		if job.Name != oldName {
			if err := schedule.Current().Uninstall(schedule.LabelFor(oldName)); err != nil {
				fmt.Println("rella:", err)
				return 1
			}
		}
	}
	return 0
}

func hasJobChanges(fs *flag.FlagSet) bool {
	changed := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "config", "job", "no-install":
		default:
			changed = true
		}
	})
	return changed
}

func setRunMode(cfg *config.Config, job *config.Job, apply, dryRun bool) {
	if !apply && !dryRun {
		return
	}
	if len(job.Command) > 0 {
		job.DryRun = &dryRun
	} else {
		cfg.DryRun = dryRun
	}
}

func jobsFor(cfg config.Config, name string) ([]config.Job, error) {
	if name == "" {
		return cfg.Jobs, nil
	}
	job, ok := cfg.JobByName(name)
	if !ok {
		return nil, fmt.Errorf("unknown job %q", name)
	}
	return []config.Job{job}, nil
}

func installJobs(jobs []config.Job, binary, cfgPath string) error {
	sched := schedule.Current()
	for _, job := range jobs {
		if err := sched.Install(schedule.NewSpec(job, binary, cfgPath)); err != nil {
			return fmt.Errorf("install job %s: %w", job.Name, err)
		}
	}
	return nil
}

func installAndReport(cfg config.Config, cfgPath string) int {
	binary, err := schedule.BinaryPath()
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	absCfg, err := filepath.Abs(cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if err := installJobs(cfg.Jobs, binary, absCfg); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Reinstalled %d job(s) with %s\n", len(cfg.Jobs), schedule.Current().Describe())
	return 0
}

func installCmd(args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	jobName := fs.String("job", "", "job to install")
	kickstart := fs.Bool("kickstart", false, "run once right after installing")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	jobs, err := jobsFor(cfg, *jobName)
	if err != nil {
		fmt.Println("rella:", err)
		return 2
	}
	binary, err := schedule.BinaryPath()
	if err != nil || binary == "" {
		fmt.Println("rella: install the binary first (brew install sthbryan/tap/rella or scripts/install.sh)")
		return 1
	}
	if _, err := os.Stat(binary); err != nil {
		fmt.Println("rella: install the binary first (brew install sthbryan/tap/rella or scripts/install.sh)")
		return 1
	}
	absCfg, err := filepath.Abs(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if err := installJobs(jobs, binary, absCfg); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	sched := schedule.Current()
	fmt.Printf("Scheduled %d job(s) with %s\n", len(jobs), sched.Describe())
	for _, job := range jobs {
		fmt.Printf("  %s: %s | tasks: %v | dry_run: %t\n", schedule.LabelFor(job.Name), schedule.Describe(job.Schedule), job.Tasks, cfg.DryRun)
	}
	if *kickstart && len(jobs) > 0 {
		for _, job := range jobs {
			if err := sched.Kickstart(schedule.LabelFor(job.Name)); err != nil {
				fmt.Println("rella:", err)
				return 1
			}
		}
		fmt.Println("Test runs started; check 'rella status' and 'rella jobs'")
	}
	return 0
}

func uninstallCmd(args []string) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	jobName := fs.String("job", "", "job to remove")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	jobs, err := jobsFor(cfg, *jobName)
	if err != nil {
		fmt.Println("rella:", err)
		return 2
	}
	labels := []string{}
	for _, job := range jobs {
		labels = append(labels, schedule.LabelFor(job.Name))
	}
	if *jobName != "" && !cfgHasJob(cfg, *jobName) {
		labels = []string{schedule.LabelFor(*jobName)}
	}
	sched := schedule.Current()
	for _, label := range uniqueLabels(labels) {
		if err := sched.Uninstall(label); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
	}
	fmt.Printf("Removed %d job(s)\n", len(uniqueLabels(labels)))
	return 0
}

func cfgHasJob(cfg config.Config, name string) bool {
	_, ok := cfg.JobByName(name)
	return ok
}

func uniqueLabels(labels []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, label := range labels {
		if !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}
	return out
}

func pauseCmd(args []string) int {
	return toggleJobs("pause", args, func(label string) error { return schedule.Current().Pause(label) }, "Job paused; run 'rella resume' to re-enable it")
}

func resumeCmd(args []string) int {
	return toggleJobs("resume", args, func(label string) error { return schedule.Current().Resume(label) }, "Job resumed")
}

func toggleJobs(command string, args []string, action func(string) error, message string) int {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	jobName := fs.String("job", "", "job to target")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	jobs, err := jobsFor(cfg, *jobName)
	if err != nil {
		fmt.Println("rella:", err)
		return 2
	}
	count := 0
	for _, job := range jobs {
		if err := action(schedule.LabelFor(job.Name)); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		count++
	}
	fmt.Printf("%s (%d job(s))\n", message, count)
	return 0
}

func updateCmd(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	check := fs.Bool("check", false, "only report the latest version")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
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
	jobName := fs.String("job", "", "job to show")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	return ui.Status(*cfgPath, *jobName, *asJSON)
}

func doctorCmd(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	fix := fs.Bool("fix", false, "reinstall jobs with a stale binary or config")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	return ui.Doctor(*cfgPath, *fix)
}

func jobsCmd(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "add":
			return jobsAddCmd(args[1:])
		case "edit":
			return editCmd(args[1:])
		case "rm":
			return jobsRmCmd(args[1:])
		case "apply":
			return jobsApplyCmd(args[1:])
		case "manage", "ui":
			fs := flag.NewFlagSet("jobs manage", flag.ContinueOnError)
			cfgPath := fs.String("config", config.Path(), "config file")
			if ok, code := parsed(fs.Parse(args[1:])); !ok {
				return code
			}
			return ui.ManageJobs(*cfgPath)
		}
	}
	fs := flag.NewFlagSet("jobs", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	return ui.Jobs(*cfgPath, *asJSON)
}

// splitFlags separates flags (with their values) from positional arguments so
// subcommands accept `rella jobs add <name> --flag value` in any order.
func splitFlags(fs *flag.FlagSet, args []string) ([]string, []string) {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		if strings.Contains(arg, "=") {
			continue
		}
		f := fs.Lookup(strings.TrimLeft(arg, "-"))
		if f == nil {
			continue
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return flags, positional
}

func jobsApplyCmd(args []string) int {
	fs := flag.NewFlagSet("jobs apply", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	file := fs.String("file", "", "JSON file (- or omitted reads stdin)")
	prune := fs.Bool("prune", false, "remove jobs not listed in the JSON")
	noInstall := fs.Bool("no-install", false, "save config without reinstalling")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Println("rella: usage: rella jobs apply [--file F|-] [--prune] [--json]")
		return 2
	}
	data, err := readApplyInput(*file)
	if err != nil {
		return ui.ApplyFailure(*asJSON, err)
	}
	return ui.ApplyJobs(*cfgPath, data, *prune, *noInstall, *asJSON)
}

func readApplyInput(file string) ([]byte, error) {
	if file != "" && file != "-" {
		return os.ReadFile(file)
	}
	info, err := os.Stdin.Stat()
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeCharDevice != 0 {
		return nil, fmt.Errorf("no JSON on stdin; pass --file jobs.json or pipe JSON into rella")
	}
	return io.ReadAll(os.Stdin)
}

func jobsAddCmd(args []string) int {
	fs := flag.NewFlagSet("jobs add", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	preset := fs.String("preset", "go", "preset name")
	kind := fs.String("schedule", "daily", "daily, weekly, monthly, custom")
	hour := fs.Int("hour", 3, "0-23")
	minute := fs.Int("minute", 0, "0-59")
	weekday := fs.Int("weekday", 6, "0=Sun ... 6=Sat")
	day := fs.Int("day", 1, "1-31")
	every := fs.Int("every", 6, "interval in hours for custom")
	apply := fs.Bool("apply", false, "enable scheduled command execution")
	noInstall := fs.Bool("no-install", false, "save config without installing")
	var command []string
	if separator := slices.Index(args, "--"); separator >= 0 {
		command, args = args[separator+1:], args[:separator]
		if len(command) == 0 {
			fmt.Println("rella: expected a program after --")
			return 2
		}
	}
	flags, positional := splitFlags(fs, args)
	if ok, code := parsed(fs.Parse(flags)); !ok {
		return code
	}
	if len(positional) != 1 {
		fmt.Println("rella: usage: rella jobs add <name> [flags]")
		return 2
	}
	name := positional[0]
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if _, exists := cfg.JobByName(name); exists {
		fmt.Printf("rella: job %q already exists\n", name)
		return 2
	}
	presetSet := false
	fs.Visit(func(f *flag.Flag) { presetSet = presetSet || f.Name == "preset" })
	if len(command) > 0 && presetSet {
		fmt.Println("rella: choose --preset or a command after --")
		return 2
	}
	if len(command) == 0 && *apply {
		fmt.Println("rella: jobs add --apply requires a command after --")
		return 2
	}
	if len(command) == 0 && !hasJobChanges(fs) {
		if err := ui.NewJobForm(*cfgPath, cfg, name); err != nil {
			if ui.Aborted(err) {
				return 0
			}
			fmt.Println("rella:", err)
			return 1
		}
		if *noInstall {
			return 0
		}
		cfg, err = config.Load(*cfgPath)
		if err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		return installAndReport(cfg, *cfgPath)
	}
	job := config.Job{
		Name: name, Command: command,
		Schedule: config.Schedule{
			Kind: *kind, Hour: *hour, Minute: *minute, Weekday: *weekday,
			Day: *day, IntervalHours: *every,
		},
	}
	if len(command) == 0 {
		p, ok := tasks.PresetByName(*preset)
		if !ok {
			fmt.Printf("rella: unknown preset %q\n", *preset)
			return 2
		}
		job.Tasks = p.Tasks
	}
	setRunMode(&cfg, &job, *apply, false)
	if err := job.Validate(); err != nil {
		fmt.Println("rella:", err)
		return 2
	}
	cfg.UpsertJob(job)
	absCfg, err := filepath.Abs(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if err := config.Save(*cfgPath, cfg); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if *noInstall {
		fmt.Printf("Saved job %s; run 'rella install' to schedule it\n", name)
		return 0
	}
	binary, err := schedule.BinaryPath()
	if err == nil {
		if err := installJobs([]config.Job{job}, binary, absCfg); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		fmt.Printf("Added and scheduled job %s\n", name)
	} else {
		fmt.Printf("Added job %s; run 'rella install' to schedule it\n", name)
	}
	return 0
}

func jobsRmCmd(args []string) int {
	fs := flag.NewFlagSet("jobs rm", flag.ContinueOnError)
	cfgPath := fs.String("config", config.Path(), "config file")
	flags, positional := splitFlags(fs, args)
	if ok, code := parsed(fs.Parse(flags)); !ok {
		return code
	}
	if len(positional) != 1 {
		fmt.Println("rella: usage: rella jobs rm <name>")
		return 2
	}
	name := positional[0]
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if len(cfg.Jobs) == 1 {
		fmt.Println("rella: refusing to remove the last job; edit it instead")
		return 2
	}
	if _, exists := cfg.JobByName(name); !exists {
		fmt.Printf("rella: unknown job %q\n", name)
		return 2
	}
	base := cfg
	cfg.Jobs = append([]config.Job(nil), base.Jobs...)
	cfg.RemoveJob(name)
	if err := schedule.SyncJobs(schedule.Current(), *cfgPath, "", base, nil, []string{name}, func() error {
		return config.Save(*cfgPath, cfg)
	}); err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	fmt.Printf("Removed job %s\n", name)
	return 0
}

func historyCmd(args []string) int {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	n := fs.Int("n", 10, "number of runs to show")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	return ui.History(*n, *asJSON)
}

func logsCmd(args []string) int {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	jobName := fs.String("job", "", "job to show logs for")
	n := fs.Int("n", 20, "number of lines per log")
	if ok, code := parsed(fs.Parse(args)); !ok {
		return code
	}
	return ui.Logs(*jobName, *n)
}

func selectedMap(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}
