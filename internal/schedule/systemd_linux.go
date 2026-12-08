//go:build linux

package schedule

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"rella/internal/config"
)

type linuxScheduler struct{}

func Current() Scheduler { return linuxScheduler{} }

func systemdDir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "systemd", "user")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user")
}

func unitQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, `%`, `%%`)
	return `"` + s + `"`
}

func unitPath(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

func systemd(args ...string) error {
	cmd := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func systemdOutput(args ...string) string {
	out, _ := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out))
}

func isPaused(state string) bool {
	switch state {
	case "disabled", "masked", "masked-runtime":
		return true
	}
	return false
}

func inspectUnit(label string) JobInfo {
	info := JobInfo{Label: label, Name: NameForLabel(label)}
	b, err := os.ReadFile(filepath.Join(systemdDir(), label+".service"))
	if err == nil {
		if m := regexp.MustCompile(`(?m)^ExecStart="([^"]+)" run --config "([^"]+)"`).FindSubmatch(b); m != nil {
			info.Binary = strings.ReplaceAll(string(m[1]), "%%", "%")
			info.ConfigPath = strings.ReplaceAll(string(m[2]), "%%", "%")
		}
	}
	info.Loaded = systemdOutput("is-active", label+".timer") == "active"
	info.Paused = isPaused(systemdOutput("is-enabled", label+".timer"))
	return info
}

func timerTrigger(s config.Schedule) (string, error) {
	clock := fmt.Sprintf("%02d:%02d:00", s.Hour, s.Minute)
	switch s.Kind {
	case "daily":
		return "OnCalendar=*-*-* " + clock, nil
	case "weekly":
		return "OnCalendar=" + weekdayNames[s.Weekday] + " " + clock, nil
	case "monthly":
		return fmt.Sprintf("OnCalendar=*-*-%02d %s", s.Day, clock), nil
	case "custom":
		return fmt.Sprintf("OnUnitActiveSec=%dh\nOnBootSec=%dh", s.IntervalHours, s.IntervalHours), nil
	default:
		return "", fmt.Errorf("unknown schedule kind %q", s.Kind)
	}
}

func (linuxScheduler) Install(spec JobSpec) error {
	if err := EnsureLogDir(spec); err != nil {
		return err
	}
	trigger, err := timerTrigger(spec.Schedule)
	if err != nil {
		return err
	}
	service := fmt.Sprintf(`[Unit]
Description=rella development cache cleanup (%s)

[Service]
Type=oneshot
Environment=PATH=%s
ExecStart=%s run --config %s --job %s --trigger systemd
StandardOutput=append:%s
StandardError=append:%s
`, spec.Name, strings.ReplaceAll(os.Getenv("PATH"), "%", "%%"),
		unitQuote(spec.Binary), unitQuote(spec.ConfigPath), unitQuote(spec.Name),
		unitPath(spec.Stdout), unitPath(spec.Stderr))
	timer := fmt.Sprintf(`[Unit]
Description=Run rella development cache cleanup (%s)

[Timer]
%s
Unit=%s.service

[Install]
WantedBy=timers.target
`, spec.Name, trigger, spec.Label)

	dir := systemdDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, spec.Label+".service"), []byte(service), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, spec.Label+".timer"), []byte(timer), 0o644); err != nil {
		return err
	}
	if err := systemd("daemon-reload"); err != nil {
		return err
	}
	return systemd("enable", "--now", spec.Label+".timer")
}

func (linuxScheduler) Uninstall(label string) error {
	systemd("disable", "--now", label+".timer") // ignore: it may not be enabled
	dir := systemdDir()
	for _, suffix := range []string{".timer", ".service"} {
		path := filepath.Join(dir, label+suffix)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	systemd("daemon-reload") // ignore: systemd may not be running
	return nil
}

func (linuxScheduler) Kickstart(label string) error {
	return systemd("start", label+".service")
}

func (linuxScheduler) Installed(label string) bool {
	_, err := os.Stat(filepath.Join(systemdDir(), label+".timer"))
	return err == nil
}

func (linuxScheduler) Inspect(label string) (JobInfo, error) {
	if _, err := os.Stat(filepath.Join(systemdDir(), label+".timer")); err != nil {
		return JobInfo{}, err
	}
	return inspectUnit(label), nil
}

func (linuxScheduler) List() ([]JobInfo, error) {
	paths, err := filepath.Glob(filepath.Join(systemdDir(), Label+"*.timer"))
	if err != nil {
		return nil, err
	}
	jobs := make([]JobInfo, 0, len(paths))
	for _, path := range paths {
		label := strings.TrimSuffix(filepath.Base(path), ".timer")
		jobs = append(jobs, inspectUnit(label))
	}
	return jobs, nil
}

func (linuxScheduler) Pause(label string) error {
	return systemd("disable", "--now", label+".timer")
}

func (linuxScheduler) Resume(label string) error {
	return systemd("enable", "--now", label+".timer")
}

func (linuxScheduler) Paused(label string) bool {
	return isPaused(systemdOutput("is-enabled", label+".timer"))
}

func (linuxScheduler) Describe() string { return "systemd user timer" }
