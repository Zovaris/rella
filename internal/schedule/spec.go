package schedule

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"rella/internal/config"
	"rella/internal/state"
)

// LogPaths returns the stdout and stderr log files for a job.
func LogPaths(name string) (string, string) {
	base := "rella"
	if name != "" && name != config.DefaultJobName {
		base = "rella-" + strings.ToLower(name)
	}
	dir := state.Dir()
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, "Library", "Logs")
		}
	}
	return filepath.Join(dir, base+".log"), filepath.Join(dir, base+".err.log")
}

// LabelFor maps a config job name to its platform job label. The default job
// keeps the original label so existing installations keep working.
func LabelFor(name string) string {
	if name == "" || name == config.DefaultJobName {
		return Label
	}
	return Label + "." + strings.ToLower(name)
}

// NameForLabel is the inverse of LabelFor.
func NameForLabel(label string) string {
	if label == Label {
		return config.DefaultJobName
	}
	return strings.TrimPrefix(label, Label+".")
}

// JobSpec is everything a scheduler needs to install one job.
type JobSpec struct {
	Label      string
	Name       string
	Schedule   config.Schedule
	Binary     string
	ConfigPath string
	Stdout     string
	Stderr     string
}

func NewSpec(job config.Job, binary, configPath string) JobSpec {
	stdout, stderr := LogPaths(job.Name)
	return JobSpec{
		Label:      LabelFor(job.Name),
		Name:       job.Name,
		Schedule:   job.Schedule,
		Binary:     binary,
		ConfigPath: configPath,
		Stdout:     stdout,
		Stderr:     stderr,
	}
}

// EnsureLogDir creates the parent directory so the scheduler can open the
// log files on its first activation.
func EnsureLogDir(spec JobSpec) error {
	return os.MkdirAll(filepath.Dir(spec.Stdout), 0o755)
}
