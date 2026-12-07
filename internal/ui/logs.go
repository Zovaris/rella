package ui

import (
	"bufio"
	"fmt"
	"os"

	"rella/internal/schedule"
)

// Logs prints the last lines of one job's stdout and stderr logs.
func Logs(name string, lines int) int {
	if lines <= 0 {
		lines = 20
	}
	stdout, stderr := schedule.LogPaths(name)
	found := false
	for _, path := range []string{stdout, stderr} {
		tail, err := tailLines(path, lines)
		if err != nil {
			continue
		}
		found = true
		fmt.Printf("--- %s ---\n", path)
		for _, line := range tail {
			fmt.Println(line)
		}
		fmt.Println()
	}
	if !found {
		fmt.Printf("No logs for %s yet. They are created after the first scheduled run:\n  %s\n", name, stdout)
		return 0
	}
	return 0
}

func tailLines(path string, n int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]string, 0, n)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if len(buf) == n {
			copy(buf, buf[1:])
			buf[n-1] = line
			continue
		}
		buf = append(buf, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return buf, nil
}
