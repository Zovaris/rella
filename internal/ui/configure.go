package ui

import (
	"errors"
	"fmt"
	"strconv"

	"charm.land/huh/v2"

	"rella/internal/config"
	"rella/internal/state"
	"rella/internal/tasks"
)

// Aborted reports whether an interactive form was cancelled by the user.
func Aborted(err error) bool {
	return errors.Is(err, huh.ErrUserAborted)
}

// Configure runs the form wizard for one job and writes the config file.
func Configure(path string, cfg config.Config, jobName string) error {
	job, ok := cfg.JobByName(jobName)
	if !ok {
		return fmt.Errorf("unknown job %q", jobName)
	}
	return jobForm(path, cfg, job)
}

// NewJobForm runs the form wizard for a job that does not exist yet.
func NewJobForm(path string, cfg config.Config, name string) error {
	if !config.ValidJobName(name) {
		return fmt.Errorf("name must be 1-32 lowercase letters, digits, '-' or '_' and start with a letter or digit")
	}
	if _, exists := cfg.JobByName(name); exists {
		return fmt.Errorf("job %q already exists", name)
	}
	preset, _ := tasks.PresetByName("go")
	return jobForm(path, cfg, config.Job{
		Name:     name,
		Tasks:    preset.Tasks,
		Schedule: config.DefaultSchedule(),
	})
}

func jobForm(path string, cfg config.Config, job config.Job) error {
	ShowLastRun()
	fmt.Println()
	preset := currentPreset(job.Tasks)

	presetForm := newForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Preset").
			Description("A preset picks the tasks; you only choose the schedule.").
			Options(presetOptions()...).
			Value(&preset),
	))
	if err := presetForm.Run(); err != nil {
		return err
	}

	selected := job.Tasks
	if preset != "custom" {
		p, _ := tasks.PresetByName(preset)
		selected = p.Tasks
	}

	kind := job.Schedule.Kind
	hour := strconv.Itoa(job.Schedule.Hour)
	minute := strconv.Itoa(job.Schedule.Minute)
	weekday := strconv.Itoa(job.Schedule.Weekday)
	day := strconv.Itoa(job.Schedule.Day)
	interval := strconv.Itoa(job.Schedule.IntervalHours)
	root := cfg.Root
	older := strconv.Itoa(cfg.OlderThanDays)
	dryRun := cfg.DryRun

	fields := []huh.Field{
		huh.NewSelect[string]().
			Title("Schedule").
			Options(
				huh.NewOption("daily", "daily"),
				huh.NewOption("weekly", "weekly"),
				huh.NewOption("monthly", "monthly"),
				huh.NewOption("custom (every N hours)", "custom"),
			).
			Value(&kind),
		huh.NewInput().Title("Hour (0-23)").Value(&hour).Validate(inRange(0, 23)),
		huh.NewInput().Title("Minute (0-59)").Value(&minute).Validate(inRange(0, 59)),
		huh.NewInput().Title("Weekday (0=Sun ... 6=Sat, weekly only)").Value(&weekday).Validate(inRange(0, 6)),
		huh.NewInput().Title("Day of month (1-31, monthly only)").Value(&day).Validate(inRange(1, 31)),
		huh.NewInput().Title("Interval in hours (custom only)").Value(&interval).Validate(atLeast(1)),
		huh.NewInput().Title("Projects root").Value(&root),
		huh.NewInput().Title("Idle threshold in days (0 = include active projects)").Value(&older).Validate(atLeast(0)),
		huh.NewConfirm().Title("Dry run (log actions without deleting)").Value(&dryRun),
	}
	if preset == "custom" {
		fields = append(fields, huh.NewMultiSelect[string]().
			Title("Tasks").
			Description("Space to toggle, Enter to confirm.").
			Options(taskOptions(job.Tasks)...).
			Value(&selected))
	}

	if err := newForm(huh.NewGroup(fields...)).Run(); err != nil {
		return err
	}

	next := cfg
	next.Root = root
	next.OlderThanDays = atoi(older)
	next.DryRun = dryRun
	next.UpsertJob(config.Job{
		Name:  job.Name,
		Tasks: selected,
		Schedule: config.Schedule{
			Kind:          kind,
			Hour:          atoi(hour),
			Minute:        atoi(minute),
			Weekday:       atoi(weekday),
			Day:           atoi(day),
			IntervalHours: atoi(interval),
		},
	})
	if err := config.Save(path, next); err != nil {
		return err
	}
	fmt.Printf("Saved %s\n", path)
	return nil
}

func presetOptions() []huh.Option[string] {
	opts := []huh.Option[string]{huh.NewOption("custom — choose tasks yourself", "custom")}
	for _, p := range tasks.Presets {
		opts = append(opts, huh.NewOption(p.Name+" — "+p.Description, p.Name))
	}
	return opts
}

func taskOptions(selected []string) []huh.Option[string] {
	on := map[string]bool{}
	for _, id := range selected {
		on[id] = true
	}
	opts := make([]huh.Option[string], 0, len(tasks.Registry))
	for _, t := range tasks.Registry {
		opts = append(opts, huh.NewOption(t.Name+" — "+t.Description, t.ID).Selected(on[t.ID]))
	}
	return opts
}

func currentPreset(selected []string) string {
	for _, p := range tasks.Presets {
		if len(p.Tasks) != len(selected) {
			continue
		}
		same := true
		for i := range p.Tasks {
			if p.Tasks[i] != selected[i] {
				same = false
				break
			}
		}
		if same {
			return p.Name
		}
	}
	return "custom"
}

func inRange(lo, hi int) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("must be a number")
		}
		if n < lo || n > hi {
			return fmt.Errorf("must be %d-%d", lo, hi)
		}
		return nil
	}
}

func atLeast(lo int) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("must be a number")
		}
		if n < lo {
			return fmt.Errorf("must be >= %d", lo)
		}
		return nil
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// ShowLastRun prints the state record; called before non-interactive commands.
func ShowLastRun() {
	r, err := state.Load()
	if err != nil {
		fmt.Println("Last run: none yet")
		return
	}
	fmt.Printf("Last run: %s | %s | freed %s | trigger %s\n", r.StartedAt, r.Status, tasks.Human(r.FreedBytes), r.Trigger)
	if r.FinishedAt != "" {
		fmt.Printf("Finished: %s\n", r.FinishedAt)
	}
	for _, e := range r.Errors {
		fmt.Printf("  error: %s\n", e)
	}
}
