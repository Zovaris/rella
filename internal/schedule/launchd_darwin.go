//go:build darwin

package schedule

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"rella/internal/config"
)

type macScheduler struct{}

func Current() Scheduler { return macScheduler{} }

func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist")
}

func guiDomain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func launchctl(args ...string) ([]byte, error) {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func disabledLabels() map[string]bool {
	out, _ := exec.Command("launchctl", "print-disabled", guiDomain()).CombinedOutput()
	return parseDisabled(string(out))
}

func parseDisabled(out string) map[string]bool {
	labels := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([^"]+)"\s*=>\s*disabled`).FindAllSubmatch([]byte(out), -1) {
		labels[string(m[1])] = true
	}
	return labels
}

func inspectPlist(path string, disabled map[string]bool) JobInfo {
	info := JobInfo{}
	b, err := os.ReadFile(path)
	if err != nil {
		return info
	}
	if m := regexp.MustCompile(`(?s)<key>Label</key>\s*<string>(.*?)</string>`).FindSubmatch(b); m != nil {
		info.Label = html.UnescapeString(string(m[1]))
	} else {
		info.Label = strings.TrimSuffix(filepath.Base(path), ".plist")
	}
	if m := regexp.MustCompile(`(?s)<key>ProgramArguments</key>\s*<array>(.*?)</array>`).FindSubmatch(b); m != nil {
		args := regexp.MustCompile(`(?s)<string>(.*?)</string>`).FindAllSubmatch(m[1], -1)
		if len(args) > 0 {
			info.Binary = html.UnescapeString(string(args[0][1]))
		}
		if len(args) > 3 {
			info.ConfigPath = html.UnescapeString(string(args[3][1]))
		}
	}
	_, err = exec.Command("launchctl", "print", guiDomain()+"/"+info.Label).CombinedOutput()
	info.Loaded = err == nil
	info.Paused = disabled[info.Label]
	return info
}

func (macScheduler) Install(cfg config.Config, binary, configPath string) error {
	data, err := Render(cfg, binary, configPath)
	if err != nil {
		return err
	}
	path := plistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	bootout()
	launchctl("enable", guiDomain()+"/"+Label)
	_, err = launchctl("bootstrap", guiDomain(), path)
	return err
}

func (macScheduler) Uninstall() error {
	bootout()
	launchctl("disable", guiDomain()+"/"+Label)
	path := plistPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	return os.Remove(path)
}

func (macScheduler) Kickstart() error {
	_, err := launchctl("kickstart", "-k", guiDomain()+"/"+Label)
	return err
}

func (macScheduler) Installed() bool {
	_, err := os.Stat(plistPath())
	return err == nil
}

func (macScheduler) Inspect() (JobInfo, error) {
	if !Current().Installed() {
		return JobInfo{}, os.ErrNotExist
	}
	return inspectPlist(plistPath(), disabledLabels()), nil
}

func (macScheduler) List() ([]JobInfo, error) {
	home, _ := os.UserHomeDir()
	paths, err := filepath.Glob(filepath.Join(home, "Library", "LaunchAgents", "*rella*.plist"))
	if err != nil {
		return nil, err
	}
	disabled := disabledLabels()
	jobs := make([]JobInfo, 0, len(paths))
	for _, path := range paths {
		jobs = append(jobs, inspectPlist(path, disabled))
	}
	return jobs, nil
}

func (macScheduler) Pause() error {
	bootout()
	if _, err := launchctl("disable", guiDomain()+"/"+Label); err != nil {
		return err
	}
	return nil
}

func (macScheduler) Resume() error {
	if _, err := os.Stat(plistPath()); err != nil {
		return fmt.Errorf("no installed job to resume: %w", err)
	}
	if _, err := launchctl("enable", guiDomain()+"/"+Label); err != nil {
		return err
	}
	bootout()
	_, err := launchctl("bootstrap", guiDomain(), plistPath())
	return err
}

func (macScheduler) Paused() bool {
	return disabledLabels()[Label]
}

func (macScheduler) Describe() string { return "launchd agent" }

func bootout() {
	launchctl("bootout", guiDomain()+"/"+Label)
}
