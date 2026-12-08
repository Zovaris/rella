package tasks

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Options are the resolved inputs for one cleanup run.
type Options struct {
	Root          string
	Home          string
	Selected      map[string]bool
	OlderThanDays int
	ModCache      bool
	Apply         bool
}

// Report feeds the status record written after a run.
type Report struct {
	FreedBytes int64
	Errors     []string
	Tasks      []string
}

func Run(o Options) Report {
	rep := Report{Tasks: SelectedIDs(o.Selected)}
	suffix := " [dry-run]"
	if o.Apply {
		suffix = ""
	}
	cutoff := time.Now().AddDate(0, 0, -o.OlderThanDays)

	if o.Selected["node"] || o.Selected["rust"] {
		found, err := collect(o.Root, o.Selected)
		if err != nil {
			rep.Errors = append(rep.Errors, "scan: "+err.Error())
			found = nil
		}
		for _, a := range found {
			project := filepath.Dir(a.path)
			if a.kind == "node" && !hasLockfile(project) {
				fmt.Printf("[node] skip %s (no lockfile)\n", a.path)
				continue
			}
			last, err := recentFile(project, cutoff)
			if err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s: check activity in %s: %v", a.kind, project, err))
				continue
			}
			if !last.IsZero() {
				fmt.Printf("[%s] skip %s (active, last change %s ago)\n", a.kind, a.path, age(last))
				continue
			}
			size := dirSize(a.path)
			if o.Apply {
				if err := os.RemoveAll(a.path); err != nil {
					fmt.Printf("[%s] ERROR %s: %v\n", a.kind, a.path, err)
					rep.Errors = append(rep.Errors, a.kind+": "+err.Error())
					continue
				}
			}
			fmt.Printf("[%s] clean %s (%s)%s\n", a.kind, a.path, Human(size), suffix)
			rep.FreedBytes += size
		}
	}

	if o.Selected["go"] || o.Selected["brew"] || o.Selected["pnpm"] {
		rep.Errors = append(rep.Errors, globals(o.Selected, o.Apply, o.ModCache)...)
	}
	if o.Selected["rust"] {
		freed, errs := cargoRegistry(o.Home, o.Apply)
		rep.FreedBytes += freed
		rep.Errors = append(rep.Errors, errs...)
	}
	return rep
}

func SelectedIDs(selected map[string]bool) []string {
	ids := []string{}
	for id, on := range selected {
		if on && IsKnown(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// cargoRegistry removes downloaded .crate archives; extracted sources stay in place.
func cargoRegistry(home string, apply bool) (int64, []string) {
	dir := filepath.Join(home, ".cargo", "registry", "cache")
	var freed int64
	var errs []string
	if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && os.IsNotExist(err) {
				return nil
			}
			errs = append(errs, "rust: "+err.Error())
			return nil
		}
		if !entry.Type().IsRegular() || filepath.Ext(path) != ".crate" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			errs = append(errs, "rust: "+err.Error())
			return nil
		}
		if apply {
			if err := os.Remove(path); err != nil {
				fmt.Printf("[rust] ERROR %s: %v\n", path, err)
				errs = append(errs, "rust: "+err.Error())
				return nil
			}
		}
		freed += info.Size()
		return nil
	}); err != nil {
		errs = append(errs, "rust: "+err.Error())
	}
	if freed > 0 {
		suffix := " [dry-run]"
		if apply {
			suffix = ""
		}
		fmt.Printf("[rust] clean %s (%s)%s\n", dir, Human(freed), suffix)
	}
	return freed, errs
}

func globals(selected map[string]bool, apply, modcache bool) []string {
	var cmds [][]string
	if selected["go"] {
		if _, err := exec.LookPath("go"); err == nil {
			c := []string{"go", "clean", "-cache", "-testcache"}
			if modcache {
				c = append(c, "-modcache")
			}
			cmds = append(cmds, c)
		}
	}
	if selected["brew"] {
		if _, err := exec.LookPath("brew"); err == nil {
			cmds = append(cmds, []string{"brew", "cleanup", "-s"})
		}
	}
	if selected["pnpm"] {
		if _, err := exec.LookPath("pnpm"); err == nil {
			cmds = append(cmds, []string{"pnpm", "store", "prune"})
		}
	}

	var errs []string
	for _, c := range cmds {
		line := strings.Join(c, " ")
		id := c[0]
		if !apply {
			fmt.Printf("[%s] run %s [dry-run]\n", id, line)
			continue
		}
		out, err := exec.Command(c[0], c[1:]...).CombinedOutput()
		// go clean can race with a concurrent build holding the cache directory.
		if err != nil && id == "go" && strings.Contains(string(out), "directory not empty") {
			for i := 0; i < 2 && err != nil; i++ {
				time.Sleep(500 * time.Millisecond)
				out, err = exec.Command(c[0], c[1:]...).CombinedOutput()
			}
		}
		if err != nil {
			if strings.Contains(string(out), "Volta error") || strings.Contains(string(out), "Could not find executable") {
				fmt.Printf("[%s] skip %s (not installed in the active toolchain)\n", id, line)
				continue
			}
			fmt.Printf("[%s] ERROR %s: %v\n%s\n", id, line, err, strings.TrimSpace(string(out)))
			errs = append(errs, id+": "+err.Error())
		} else {
			fmt.Printf("[%s] ok %s\n", id, line)
		}
	}
	return errs
}
