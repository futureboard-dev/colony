package control

import (
	"sort"
	"strings"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

// QueueFilter captures the client-side queue view configuration.
type QueueFilter struct {
	State  string // "" = all, otherwise a task state
	Sort   string // "created" | "updated" | "state"
	Search string // fuzzy description search
}

// Apply reads all tasks and filters/sorts them client-side into the view model.
func Apply(tasks []storage.Task, f QueueFilter) []storage.Task {
	filtered := make([]storage.Task, 0, len(tasks))
	for _, t := range tasks {
		if f.State != "" && t.State != f.State {
			continue
		}
		if f.Search != "" && !fuzzyMatch(t.Description, f.Search) {
			continue
		}
		filtered = append(filtered, t)
	}

	switch f.Sort {
	case "updated":
		sort.SliceStable(filtered, func(i, j int) bool {
			// Tasks without an updated_at fall back to created_at.
			return TaskTimestamp(filtered[i]).After(TaskTimestamp(filtered[j]))
		})
	case "state":
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].State != filtered[j].State {
				return StateOrder(filtered[i].State) < StateOrder(filtered[j].State)
			}
			return filtered[i].CreatedAt.Before(filtered[j].CreatedAt)
		})
	default: // "created"
		sort.SliceStable(filtered, func(i, j int) bool {
			return filtered[i].CreatedAt.Before(filtered[j].CreatedAt)
		})
	}
	return filtered
}

// SessionsFilter captures the client-side Sessions view configuration.
type SessionsFilter struct {
	Type   string // "" = all, otherwise a SessionType value
	Status string // "" = all, otherwise a session status
	Sort   string // "started" | "duration" | "status"
	TaskID string // "" = all tasks, otherwise scope to one task
}

// SessionType classifies a session by its ID prefix. The loop names sessions
// "loop-", "retry-gate-" and "escalation-"; anything else is a standalone
// mission run.
func SessionType(s storage.Session) string {
	switch {
	case strings.HasPrefix(s.ID, "retry-gate-"):
		return "retry-gate"
	case strings.HasPrefix(s.ID, "escalation-"):
		return "escalation"
	case strings.HasPrefix(s.ID, "loop-"):
		return "loop"
	default:
		return "mission"
	}
}

// ApplySessions filters and sorts sessions for the Sessions view.
func ApplySessions(sessions []storage.Session, f SessionsFilter) []storage.Session {
	filtered := make([]storage.Session, 0, len(sessions))
	for _, s := range sessions {
		if f.Type != "" && SessionType(s) != f.Type {
			continue
		}
		if f.Status != "" && s.Status != f.Status {
			continue
		}
		if f.TaskID != "" && s.TaskID != f.TaskID {
			continue
		}
		filtered = append(filtered, s)
	}

	switch f.Sort {
	case "duration":
		sort.SliceStable(filtered, func(i, j int) bool {
			return SessionDuration(filtered[i].StartedAt, filtered[i].FinishedAt) >
				SessionDuration(filtered[j].StartedAt, filtered[j].FinishedAt)
		})
	case "status":
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].Status != filtered[j].Status {
				return filtered[i].Status < filtered[j].Status
			}
			return filtered[i].StartedAt.After(filtered[j].StartedAt)
		})
	default: // "started" — newest first
		sort.SliceStable(filtered, func(i, j int) bool {
			return filtered[i].StartedAt.After(filtered[j].StartedAt)
		})
	}
	return filtered
}

// TaskTimestamp prefers UpdatedAt and falls back to CreatedAt.
func TaskTimestamp(t storage.Task) time.Time {
	if t.UpdatedAt != nil {
		return *t.UpdatedAt
	}
	return t.CreatedAt
}

// fuzzyMatch is a client-side fuzzy search on description. It succeeds when all
// query tokens appear in order (case-insensitive), tolerating gaps.
func fuzzyMatch(description, query string) bool {
	hay := strings.ToLower(description)
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return true
	}
	pos := 0
	for _, term := range terms {
		idx := strings.Index(hay[pos:], term)
		if idx < 0 {
			return false
		}
		pos += idx + len(term)
	}
	return true
}

// SessionDuration returns a session's elapsed time, using now for live runs.
func SessionDuration(startedAt time.Time, finishedAt *time.Time) time.Duration {
	if finishedAt != nil {
		return finishedAt.Sub(startedAt)
	}
	if startedAt.IsZero() {
		return 0
	}
	return time.Since(startedAt)
}
