//go:build darwin

package schedule

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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
	bootout() // ignore: the job may not be loaded yet
	out, err := exec.Command("launchctl", "bootstrap", guiDomain(), path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl bootstrap: %w: %s", err, out)
	}
	return nil
}

func (macScheduler) Uninstall() error {
	bootout()
	path := plistPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	return os.Remove(path)
}

func (macScheduler) Kickstart() error {
	out, err := exec.Command("launchctl", "kickstart", "-k", guiDomain()+"/"+Label).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl kickstart: %w: %s", err, out)
	}
	return nil
}

func (macScheduler) Installed() bool {
	_, err := os.Stat(plistPath())
	return err == nil
}

func (macScheduler) Describe() string { return "launchd agent" }

func bootout() {
	exec.Command("launchctl", "bootout", guiDomain()+"/"+Label).CombinedOutput()
}
