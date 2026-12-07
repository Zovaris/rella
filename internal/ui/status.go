package ui

import (
	"fmt"

	"rella/internal/config"
	"rella/internal/schedule"
)

// Status shows the last recorded run and whether the launchd agent is installed.
func Status() {
	ShowLastRun()
	cfg, err := config.Load(config.Path())
	if err == nil {
		fmt.Printf("Schedule: %s at %02d:%02d\n", cfg.Schedule.Kind, cfg.Schedule.Hour, cfg.Schedule.Minute)
	}
	sched := schedule.Current()
	if sched.Installed() {
		fmt.Printf("Agent: installed with %s\n", sched.Describe())
	} else {
		fmt.Printf("Agent: not installed — run 'rella install' (%s)\n", sched.Describe())
	}
}
