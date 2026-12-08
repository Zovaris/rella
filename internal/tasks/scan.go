package tasks

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var artifactDirs = map[string]bool{
	"node_modules": true,
	"target":       true,
	".git":         true,
	"worktrees":    true,
	"dist":         true,
	"build":        true,
	".next":        true,
	"vendor":       true,
}

var lockfiles = []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb", "bun.lock"}

type artifact struct {
	path string
	kind string
}

// collect finds artifact directories, pruning them and non-project trees.
func collect(root string, selected map[string]bool) ([]artifact, error) {
	var found []artifact
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root && !d.IsDir() {
			return fmt.Errorf("%s is not a directory", root)
		}
		if !d.IsDir() {
			return nil
		}
		switch d.Name() {
		case "node_modules":
			if selected["node"] {
				found = append(found, artifact{path: path, kind: "node"})
			}
			return fs.SkipDir
		case "target":
			if selected["rust"] {
				found = append(found, artifact{path: path, kind: "rust"})
			}
			return fs.SkipDir
		}
		if artifactDirs[d.Name()] || (path != root && strings.HasPrefix(d.Name(), ".")) {
			return fs.SkipDir
		}
		return nil
	})
	return found, err
}

// recentFile reports the newest source mtime inside a project, ignoring artifacts.
func recentFile(project string, cutoff time.Time) (time.Time, error) {
	var newest time.Time
	err := filepath.WalkDir(project, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != project && d.IsDir() && (artifactDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
			return fs.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(cutoff) && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest, err
}

func hasLockfile(project string) bool {
	for _, name := range lockfiles {
		if info, err := os.Stat(filepath.Join(project, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func dirSize(path string) int64 {
	var size int64
	filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, e := d.Info(); e == nil {
			size += info.Size()
		}
		return nil
	})
	return size
}

func age(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// Human formats bytes for the terminal and the status report.
func Human(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	v := float64(n)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f%s", v, unit)
		}
	}
	return fmt.Sprintf("%.1fPB", v/1024)
}
