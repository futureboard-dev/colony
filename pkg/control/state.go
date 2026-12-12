package control

import "github.com/futureboard-dev/colony/pkg/storage"

// CountByState tallies tasks per state for the dashboard queue summary.
func CountByState(tasks []storage.Task) map[string]int {
	counts := map[string]int{
		"open": 0, "needs-fix": 0, "blocked": 0, "done": 0, "in-progress": 0, "running": 0,
		StatePaused: 0,
	}
	for _, t := range tasks {
		counts[t.State]++
	}
	return counts
}

// StateOrder orders states for the "state" sort: open first, then in-progress,
// needs-fix, blocked, paused, done.
func StateOrder(state string) int {
	switch state {
	case "open":
		return 0
	case "in-progress", "building", "running":
		return 1
	case "needs-fix":
		return 2
	case "blocked":
		return 3
	case StatePaused:
		return 4
	case "done":
		return 5
	default:
		return 9
	}
}
