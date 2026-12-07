package ui

import (
	"fmt"
	"os"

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
	path := schedule.PlistPath()
	if _, err := os.Stat(path); err == nil {
		fmt.Printf("Agent: installed (%s)\n", path)
	} else {
		fmt.Println("Agent: not installed — run 'rella install'")
	}
}
