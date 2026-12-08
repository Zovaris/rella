package ui

import (
	"errors"
	"fmt"

	"charm.land/huh/v2"

	"rella/internal/config"
	"rella/internal/schedule"
)

// ManageJobs is an interactive menu for the whole job set. It uses the same
// config file and scheduler as the CLI commands, so either entry point can be
// used interchangeably.
func ManageJobs(cfgPath string) int {
	for {
		cfg, err := config.Load(cfgPath)
		if err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		action := ""
		err = newForm(huh.NewGroup(
			huh.NewSelect[string]().
				Title("Jobs").
				Description(fmt.Sprintf("%d configured job(s) · %s", len(cfg.Jobs), schedule.Current().Describe())).
				Options(
					huh.NewOption("Add a job", "add"),
					huh.NewOption("Edit a job", "edit"),
					huh.NewOption("Remove a job", "remove"),
					huh.NewOption("Pause or resume a job", "toggle"),
					huh.NewOption("Show jobs", "list"),
					huh.NewOption("Quit", "quit"),
				).
				Value(&action),
		)).Run()
		if errors.Is(err, huh.ErrUserAborted) {
			return 0
		}
		if err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		if action == "quit" {
			return 0
		}

		switch action {
		case "add":
			err = manageAdd(cfgPath, cfg)
		case "edit":
			err = manageEdit(cfgPath, cfg)
		case "remove":
			err = manageRemove(cfgPath, cfg)
		case "toggle":
			err = manageToggle(cfgPath, cfg)
		case "list":
			if code := Jobs(cfgPath, false); code != 0 {
				return code
			}
		}
		if errors.Is(err, huh.ErrUserAborted) {
			continue
		}
		if err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		fmt.Println()
	}
}

func manageAdd(cfgPath string, cfg config.Config) error {
	name := ""
	err := newForm(huh.NewGroup(
		huh.NewInput().
			Title("Job name").
			Description("Lowercase letters, digits, '-' or '_' (max 32).").
			Value(&name).
			Validate(func(s string) error {
				if !config.ValidJobName(s) {
					return fmt.Errorf("use 1-32 lowercase letters, digits, '-' or '_'")
				}
				if _, exists := cfg.JobByName(s); exists {
					return fmt.Errorf("job %q already exists", s)
				}
				return nil
			}),
	)).Run()
	if err != nil || name == "" {
		return err
	}
	if err := NewJobForm(cfgPath, cfg, name); err != nil {
		return err
	}
	return reloadAndInstall(cfgPath)
}

func manageEdit(cfgPath string, cfg config.Config) error {
	name, err := selectJob(cfg, "Edit which job?")
	if err != nil || name == "" {
		return err
	}
	if err := Configure(cfgPath, cfg, name); err != nil {
		return err
	}
	return reloadAndInstall(cfgPath)
}

func manageRemove(cfgPath string, cfg config.Config) error {
	if len(cfg.Jobs) == 1 {
		fmt.Println("rella: refusing to remove the last job; edit it instead")
		return nil
	}
	name, err := selectJob(cfg, "Remove which job?")
	if err != nil || name == "" {
		return err
	}
	confirm := false
	err = newForm(huh.NewGroup(
		huh.NewConfirm().
			Title(fmt.Sprintf("Remove job %q?", name)).
			Description("Deletes the scheduled job; cached files are not touched.").
			Value(&confirm),
	)).Run()
	if err != nil || !confirm {
		return err
	}
	next, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	base := next
	next.Jobs = append([]config.Job(nil), base.Jobs...)
	next.RemoveJob(name)
	if err := schedule.SyncJobs(schedule.Current(), cfgPath, "", base, nil, []string{name}, func() error {
		return config.Save(cfgPath, next)
	}); err != nil {
		return err
	}
	fmt.Printf("Removed job %s\n", name)
	return nil
}

func manageToggle(cfgPath string, cfg config.Config) error {
	name, err := selectJob(cfg, "Pause or resume which job?")
	if err != nil || name == "" {
		return err
	}
	label := schedule.LabelFor(name)
	info, inspectErr := schedule.Current().Inspect(label)
	paused := inspectErr == nil && info.Paused
	action := "pause"
	if paused {
		action = "resume"
	}
	confirm := false
	err = newForm(huh.NewGroup(
		huh.NewConfirm().
			Title(fmt.Sprintf("%s job %q?", action, name)).
			Value(&confirm),
	)).Run()
	if err != nil || !confirm {
		return err
	}
	if paused {
		err = schedule.Current().Resume(label)
	} else {
		err = schedule.Current().Pause(label)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Job %s %s\n", name, action)
	return nil
}

func selectJob(cfg config.Config, title string) (string, error) {
	opts := make([]huh.Option[string], 0, len(cfg.Jobs))
	for _, job := range cfg.Jobs {
		opts = append(opts, huh.NewOption(job.Name+" — "+schedule.Describe(job.Schedule), job.Name))
	}
	name := ""
	err := newForm(huh.NewGroup(
		huh.NewSelect[string]().Title(title).Options(opts...).Value(&name),
	)).Run()
	return name, err
}

func reloadAndInstall(cfgPath string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if err := installConfiguredJobs(cfgPath, cfg); err != nil {
		return err
	}
	fmt.Printf("Reinstalled %d job(s) with %s\n", len(cfg.Jobs), schedule.Current().Describe())
	return nil
}
