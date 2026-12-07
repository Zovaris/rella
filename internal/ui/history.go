package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"rella/internal/state"
)

// History prints the most recent runs, newest first.
func History(limit int, asJSON bool) int {
	runs, err := state.LoadHistory()
	if err != nil && !os.IsNotExist(err) {
		fmt.Println("rella:", err)
		return 1
	}
	if limit > 0 && len(runs) > limit {
		runs = runs[:limit]
	}
	if asJSON {
		if err := printJSON(runs); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		return 0
	}

	fmt.Println("rella history")
	fmt.Println()
	if len(runs) == 0 {
		fmt.Println("  No runs recorded yet. Run 'rella run' to create one.")
		return 0
	}
	fmt.Printf("  %-20s %-10s %-10s %-12s %-18s %-10s %s\n", "TIME", "STATUS", "DURATION", "JOB", "TASKS", "FREED", "TRIGGER")
	for _, r := range runs {
		start, err := time.Parse(time.RFC3339, r.StartedAt)
		end, err2 := time.Parse(time.RFC3339, r.FinishedAt)
		duration := "—"
		if err == nil && err2 == nil && !end.Before(start) {
			duration = HumanDuration(end.Sub(start))
		}
		job := r.Job
		if job == "" {
			job = "default"
		}
		fmt.Printf("  %-20s %-10s %-10s %-12s %-18s %-10s %s\n",
			start.Local().Format("2006-01-02 15:04"), r.Status, duration, job,
			truncate(strings.Join(r.Tasks, ","), 18), Bytes(r.FreedBytes), r.Trigger)
	}
	fmt.Println()
	fmt.Printf("  %d run(s) shown\n", len(runs))
	return 0
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n < 2 {
		return s[:n]
	}
	return s[:n-1] + "…"
}
