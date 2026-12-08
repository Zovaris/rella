package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"

	"rella/internal/tasks"
)

// DefaultJobName is the job used by configs written before named jobs existed.
const DefaultJobName = "default"

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// ValidJobName reports whether name can be used as a job name.
func ValidJobName(name string) bool {
	return validName.MatchString(name)
}

// Schedule maps directly to a platform trigger.
type Schedule struct {
	Kind          string `toml:"kind"` // daily | weekly | monthly | custom
	Hour          int    `toml:"hour"`
	Minute        int    `toml:"minute"`
	Weekday       int    `toml:"weekday"` // 0=Sun ... 6=Sat
	Day           int    `toml:"day"`
	IntervalHours int    `toml:"interval_hours"`
}

func (s Schedule) Validate() error {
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

// Job is one independently scheduled set of cleanup tasks.
type Job struct {
	Name     string   `toml:"name"`
	Tasks    []string `toml:"tasks,omitempty"`
	Schedule Schedule `toml:"schedule"`
	Command  []string `toml:"command,omitempty"`
	DryRun   *bool    `toml:"dry_run,omitempty"`
}

func (j Job) Validate() error {
	if !ValidJobName(j.Name) {
		return fmt.Errorf("name must be 1-32 lowercase letters, digits, '-' or '_' and start with a letter or digit")
	}
	if len(j.Command) > 0 {
		if len(j.Tasks) > 0 {
			return fmt.Errorf("choose cleanup tasks or a command")
		}
		if strings.TrimSpace(j.Command[0]) == "" {
			return fmt.Errorf("command requires a program")
		}
		for _, arg := range j.Command {
			if strings.ContainsRune(arg, 0) {
				return fmt.Errorf("command arguments cannot contain NUL")
			}
		}
	} else {
		if len(j.Tasks) == 0 {
			return fmt.Errorf("at least one task or a command is required")
		}
		if j.DryRun != nil {
			return fmt.Errorf("job dry_run is only supported for command jobs")
		}
	}
	for _, id := range j.Tasks {
		if !tasks.IsKnown(id) {
			return fmt.Errorf("unknown task %q", id)
		}
	}
	return j.Schedule.Validate()
}

func (j Job) IsDryRun(cfg Config) bool {
	if len(j.Command) == 0 {
		return cfg.DryRun
	}
	return j.DryRun == nil || *j.DryRun
}

type Config struct {
	Root          string `toml:"root"`
	OlderThanDays int    `toml:"older_than_days"`
	DryRun        bool   `toml:"dry_run"`
	ModCache      bool   `toml:"modcache"`
	Jobs          []Job  `toml:"jobs"`

	// Fields from configs written by v0.1/v0.2. Load migrates them into
	// Jobs[0] and clears them, so Save never writes the old shape again.
	LegacyTasks    []string  `toml:"tasks,omitempty"`
	LegacySchedule *Schedule `toml:"schedule,omitempty"`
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

func DefaultSchedule() Schedule {
	return Schedule{Kind: "daily", Hour: 3, Minute: 0, Weekday: 6, Day: 1, IntervalHours: 6}
}

func Default() Config {
	home, _ := os.UserHomeDir()
	return Config{
		Root:          filepath.Join(home, "Codes"),
		OlderThanDays: 30,
		DryRun:        true,
		Jobs: []Job{{
			Name:     DefaultJobName,
			Tasks:    tasks.KnownIDs(),
			Schedule: DefaultSchedule(),
		}},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return cfg, nil
	}
	meta, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return cfg, err
	}
	if !meta.IsDefined("jobs") && (len(cfg.LegacyTasks) > 0 || cfg.LegacySchedule != nil) {
		job := Job{Name: DefaultJobName, Tasks: cfg.LegacyTasks, Schedule: DefaultSchedule()}
		if cfg.LegacySchedule != nil {
			job.Schedule = *cfg.LegacySchedule
		}
		cfg.Jobs = []Job{job}
	}
	cfg.LegacyTasks = nil
	cfg.LegacySchedule = nil
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if c.Root == "" {
		return fmt.Errorf("root must not be empty")
	}
	if c.OlderThanDays < 0 {
		return fmt.Errorf("older_than_days must be >= 0")
	}
	if len(c.Jobs) == 0 {
		return fmt.Errorf("at least one job is required")
	}
	seen := map[string]bool{}
	for i, job := range c.Jobs {
		if err := job.Validate(); err != nil {
			return fmt.Errorf("jobs[%d] (%s): %w", i, job.Name, err)
		}
		if seen[job.Name] {
			return fmt.Errorf("duplicate job name %q", job.Name)
		}
		seen[job.Name] = true
	}
	return nil
}

// JobByName resolves a name from the CLI. An empty name selects the default
// job, or the only job when there is just one.
func (c Config) JobByName(name string) (Job, bool) {
	if name == "" {
		name = DefaultJobName
	}
	for _, job := range c.Jobs {
		if job.Name == name {
			return job, true
		}
	}
	if name == DefaultJobName && len(c.Jobs) == 1 {
		return c.Jobs[0], true
	}
	return Job{}, false
}

// UpsertJob adds or replaces a job by name.
func (c *Config) UpsertJob(job Job) {
	for i := range c.Jobs {
		if c.Jobs[i].Name == job.Name {
			c.Jobs[i] = job
			return
		}
	}
	c.Jobs = append(c.Jobs, job)
}

// RemoveJob deletes a job by name and reports whether it existed.
func (c *Config) RemoveJob(name string) bool {
	for i, job := range c.Jobs {
		if job.Name == name {
			c.Jobs = append(c.Jobs[:i], c.Jobs[i+1:]...)
			return true
		}
	}
	return false
}

func Save(path string, cfg Config) error {
	cfg.LegacyTasks = nil
	cfg.LegacySchedule = nil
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
