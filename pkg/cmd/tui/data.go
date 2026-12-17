package tui

// Session type and status values the filter bar cycles through. "" leads each
// list so cycling always returns to "all".
var (
	sessionTypes    = []string{"", "loop", "retry-gate", "escalation", "mission"}
	sessionStatuses = []string{"", "running", "completed", "failed", "interrupted"}
	sessionSorts    = []string{"started", "duration", "status"}
)

// cycle returns the value after cur in values, wrapping at the end. An unknown
// cur restarts the cycle.
func cycle(values []string, cur string) string {
	for i, v := range values {
		if v == cur {
			return values[(i+1)%len(values)]
		}
	}
	return values[0]
}
