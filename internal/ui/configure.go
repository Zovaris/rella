package ui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/huh/v2"

	"rella/internal/config"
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
	preset := currentPreset(job.Tasks)
	program, arguments := "", ""
	if len(job.Command) > 0 {
		preset = "command"
		program = job.Command[0]
		arguments = strings.Join(job.Command[1:], "\n")
	}
	originalArguments := arguments
	selected := slices.Clone(job.Tasks)
	kind := job.Schedule.Kind
	hour, minute := strconv.Itoa(job.Schedule.Hour), strconv.Itoa(job.Schedule.Minute)
	weekday := job.Schedule.Weekday
	day, interval := strconv.Itoa(job.Schedule.Day), strconv.Itoa(job.Schedule.IntervalHours)
	root, older := cfg.Root, strconv.Itoa(cfg.OlderThanDays)
	cleanupDryRun, commandDryRun := cfg.DryRun, job.IsDryRun(cfg)
	if len(job.Command) == 0 {
		commandDryRun = true
	}
	isCommand := func() bool { return preset == "command" }
	cleanupTasks := func() []string {
		if preset == "custom" {
			return selected
		}
		p, _ := tasks.PresetByName(preset)
		return p.Tasks
	}
	withoutProjectTasks := func() bool {
		ids := cleanupTasks()
		return isCommand() || (!slices.Contains(ids, "node") && !slices.Contains(ids, "rust"))
	}

	groups := []*huh.Group{
		huh.NewGroup(huh.NewSelect[string]().
			Title("What should " + job.Name + " do?").Options(presetOptions()...).Value(&preset)),
		huh.NewGroup(huh.NewMultiSelect[string]().
			Title("Cleanup tasks").Options(taskOptions(selected)...).Value(&selected).
			Validate(func(ids []string) error {
				if len(ids) == 0 {
					return fmt.Errorf("select at least one task")
				}
				return nil
			})).WithHideFunc(func() bool { return preset != "custom" }),
		huh.NewGroup(
			huh.NewInput().Title("Program").Description("Executable name or absolute path.").Value(&program).
				Validate(func(value string) error {
					if strings.TrimSpace(value) == "" {
						return fmt.Errorf("enter a program")
					}
					return nil
				}),
			huh.NewText().Title("Arguments").Description("One argument per line. Tab to continue.").
				Lines(3).ExternalEditor(false).Value(&arguments),
		).WithHideFunc(func() bool { return !isCommand() }),
		huh.NewGroup(huh.NewSelect[string]().Title("How often should it run?").
			Options(
				huh.NewOption("Daily", "daily"), huh.NewOption("Weekly", "weekly"),
				huh.NewOption("Monthly", "monthly"), huh.NewOption("Every N hours", "custom"),
			).Value(&kind)),
		huh.NewGroup(
			huh.NewInput().Title("Hour (0–23)").Value(&hour).Validate(inRange(0, 23)),
			huh.NewInput().Title("Minute (0–59)").Value(&minute).Validate(inRange(0, 59)),
		).WithHideFunc(func() bool { return kind == "custom" }),
		huh.NewGroup(huh.NewSelect[int]().Title("Day of the week").
			Options(weekdayOptions()...).Value(&weekday)).
			WithHideFunc(func() bool { return kind != "weekly" }),
		huh.NewGroup(huh.NewInput().Title("Day of the month (1–31)").Value(&day).Validate(inRange(1, 31))).
			WithHideFunc(func() bool { return kind != "monthly" }),
		huh.NewGroup(huh.NewInput().Title("Interval in hours").Value(&interval).Validate(atLeast(1))).
			WithHideFunc(func() bool { return kind != "custom" }),
		huh.NewGroup(
			huh.NewInput().Title("Projects root").Description("Shared by cleanup jobs.").Value(&root).
				Validate(func(value string) error {
					if strings.TrimSpace(value) == "" {
						return fmt.Errorf("enter a projects root")
					}
					return nil
				}),
			huh.NewInput().Title("Idle threshold in days").Description("0 includes active projects.").
				Value(&older).Validate(atLeast(0)),
		).WithHideFunc(withoutProjectTasks),
		huh.NewGroup(runModeField("Command run mode", &commandDryRun)).
			WithHideFunc(func() bool { return !isCommand() }),
		huh.NewGroup(runModeField("Cleanup run mode (shared across cleanup jobs)", &cleanupDryRun)).
			WithHideFunc(isCommand),
	}
	if err := newForm(groups...).Run(); err != nil {
		return err
	}

	job.Schedule.Kind = kind
	if kind == "custom" {
		job.Schedule.IntervalHours = atoi(interval)
	} else {
		job.Schedule.Hour, job.Schedule.Minute = atoi(hour), atoi(minute)
	}
	switch kind {
	case "weekly":
		job.Schedule.Weekday = weekday
	case "monthly":
		job.Schedule.Day = atoi(day)
	}

	if isCommand() {
		var args []string
		if len(job.Command) > 0 && arguments == originalArguments {
			args = job.Command[1:]
		} else if arguments != "" {
			args = strings.Split(arguments, "\n")
		}
		job.Command = append([]string{strings.TrimSpace(program)}, args...)
		job.Tasks, job.DryRun = nil, &commandDryRun
	} else {
		job.Tasks, job.Command, job.DryRun = cleanupTasks(), nil, nil
		cfg.DryRun = cleanupDryRun
		if !withoutProjectTasks() {
			cfg.Root, cfg.OlderThanDays = root, atoi(older)
		}
	}
	cfg.UpsertJob(job)
	if err := config.Save(path, cfg); err != nil {
		return err
	}
	fmt.Printf("Saved %s (job %s)\n", path, job.Name)
	return nil
}

func runModeField(title string, dryRun *bool) *huh.Select[bool] {
	return huh.NewSelect[bool]().Title(title).
		Options(huh.NewOption("Preview only (dry run)", true), huh.NewOption("Execute on schedule", false)).
		Value(dryRun)
}

func weekdayOptions() []huh.Option[int] {
	days := []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	options := make([]huh.Option[int], len(days))
	for i, day := range days {
		options[i] = huh.NewOption(day, i)
	}
	return options
}

func presetOptions() []huh.Option[string] {
	opts := []huh.Option[string]{huh.NewOption("Run my own command", "command"), huh.NewOption("Choose cleanup tasks", "custom")}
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
