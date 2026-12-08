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
)

type macScheduler struct{}

func Current() Scheduler { return macScheduler{} }

func plistPath(label string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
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
	info.Name = NameForLabel(info.Label)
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

func (macScheduler) Install(spec JobSpec) error {
	if err := EnsureLogDir(spec); err != nil {
		return err
	}
	data, err := Render(spec)
	if err != nil {
		return err
	}
	path := plistPath(spec.Label)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	bootout(spec.Label)
	if _, err := launchctl("enable", guiDomain()+"/"+spec.Label); err != nil {
		return err
	}
	_, err = launchctl("bootstrap", guiDomain(), path)
	return err
}

func (macScheduler) Uninstall(label string) error {
	bootout(label)
	launchctl("disable", guiDomain()+"/"+label)
	path := plistPath(label)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	return os.Remove(path)
}

func (macScheduler) Kickstart(label string) error {
	_, err := launchctl("kickstart", "-k", guiDomain()+"/"+label)
	return err
}

func (macScheduler) Installed(label string) bool {
	_, err := os.Stat(plistPath(label))
	return err == nil
}

func (macScheduler) Inspect(label string) (JobInfo, error) {
	if _, err := os.Stat(plistPath(label)); err != nil {
		return JobInfo{}, err
	}
	return inspectPlist(plistPath(label), disabledLabels()), nil
}

func (macScheduler) List() ([]JobInfo, error) {
	home, _ := os.UserHomeDir()
	paths, err := filepath.Glob(filepath.Join(home, "Library", "LaunchAgents", Label+"*.plist"))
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

func (macScheduler) Pause(label string) error {
	bootout(label)
	_, err := launchctl("disable", guiDomain()+"/"+label)
	return err
}

func (macScheduler) Resume(label string) error {
	path := plistPath(label)
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("no installed job to resume: %w", err)
	}
	if _, err := launchctl("enable", guiDomain()+"/"+label); err != nil {
		return err
	}
	bootout(label)
	_, err := launchctl("bootstrap", guiDomain(), path)
	return err
}

func (macScheduler) Paused(label string) bool {
	return disabledLabels()[label]
}

func (macScheduler) Describe() string { return "launchd agent" }

func bootout(label string) {
	launchctl("bootout", guiDomain()+"/"+label)
}
