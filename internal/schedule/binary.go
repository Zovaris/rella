package schedule

import (
	"os"
	"path/filepath"
	"runtime"
)

// BinaryPath resolves the rella binary to schedule. It prefers the running
// executable when it still exists, so a brew install does not fall back to a
// stale copy in ~/.local/bin.
func BinaryPath() (string, error) {
	exe, err := os.Executable()
	if err == nil {
		if _, err := os.Stat(exe); err == nil {
			return exe, nil
		}
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		candidates := []string{}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "rella", "bin", "rella.exe"))
		}
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "rella.exe"))
		for _, candidate := range candidates {
			if _, err := os.Stat(candidate); err == nil {
				return candidate, nil
			}
		}
		return candidates[len(candidates)-1], nil
	}
	return filepath.Join(home, ".local", "bin", "rella"), nil
}
