package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/BurntSushi/toml"

	"rella/internal/tasks"
)

// Schedule maps directly to a launchd trigger.
type Schedule struct {
	Kind          string `toml:"kind"` // daily | weekly | monthly | custom
	Hour          int    `toml:"hour"`
	Minute        int    `toml:"minute"`
	Weekday       int    `toml:"weekday"` // 0=Sun ... 6=Sat
	Day           int    `toml:"day"`
	IntervalHours int    `toml:"interval_hours"`
}

type Config struct {
	Root          string   `toml:"root"`
	Tasks         []string `toml:"tasks"`
	OlderThanDays int      `toml:"older_than_days"`
	DryRun        bool     `toml:"dry_run"`
	ModCache      bool     `toml:"modcache"`
	Schedule      Schedule `toml:"schedule"`
}

// Path deliberately uses ~/.config on macOS: os.UserConfigDir() points
// to ~/Library/Application Support there.
func Path() string {
	if p := os.Getenv("RELLA_CONFIG"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "rella", "config.toml")
	}
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "rella", "config.toml")
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "AppData", "Roaming", "rella", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "rella", "config.toml")
}

func Default() Config {
	home, _ := os.UserHomeDir()
	return Config{
		Root:          filepath.Join(home, "Codes"),
		Tasks:         tasks.KnownIDs(),
		OlderThanDays: 30,
		DryRun:        true,
		Schedule: Schedule{
			Kind:          "daily",
			Hour:          3,
			Minute:        0,
			Weekday:       6,
			Day:           1,
			IntervalHours: 6,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return cfg, nil
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return cfg, err
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if c.Root == "" {
		return fmt.Errorf("root must not be empty")
	}
	if len(c.Tasks) == 0 {
		return fmt.Errorf("at least one task is required")
	}
	for _, id := range c.Tasks {
		if !tasks.IsKnown(id) {
			return fmt.Errorf("unknown task %q", id)
		}
	}
	if c.OlderThanDays < 0 {
		return fmt.Errorf("older_than_days must be >= 0")
	}
	s := c.Schedule
	switch s.Kind {
	case "daily", "weekly", "monthly", "custom":
	default:
		return fmt.Errorf("unknown schedule kind %q", s.Kind)
	}
	if s.Hour < 0 || s.Hour > 23 || s.Minute < 0 || s.Minute > 59 {
		return fmt.Errorf("hour must be 0-23 and minute 0-59")
	}
	if s.Weekday < 0 || s.Weekday > 6 {
		return fmt.Errorf("weekday must be 0-6 (0=Sunday)")
	}
	if s.Day < 1 || s.Day > 31 {
		return fmt.Errorf("day must be 1-31")
	}
	if s.IntervalHours < 1 {
		return fmt.Errorf("interval_hours must be >= 1")
	}
	return nil
}

func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := toml.NewEncoder(tmp).Encode(cfg); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
