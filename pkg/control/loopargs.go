package control

import (
	"os"
	"path/filepath"
	"strings"
)

// loopArgsFile records how the loop was last started continuously from the
// TUI, so Restart brings it back the same way: with --parallel N for split
// specs, or as a single-task loop.
const loopArgsFile = "loop.args"

// RememberLoopArgs saves args when they start a continuous loop. One-off runs
// (--once) and other commands (loop status, craft, ...) are not recorded, and
// --retry-blocked is dropped because it is a one-time action.
func RememberLoopArgs(colonyDir string, args []string) {
	if colonyDir == "" || len(args) == 0 || args[0] != "loop" {
		return
	}
	keep := []string{"loop"}
	for i, a := range args[1:] {
		if i == 0 && !strings.HasPrefix(a, "-") {
			return // a subcommand such as `loop status`
		}
		switch a {
		case "--once":
			return
		case "--retry-blocked":
			continue
		}
		keep = append(keep, a)
	}
	_ = os.WriteFile(filepath.Join(colonyDir, loopArgsFile), []byte(strings.Join(keep, "\n")+"\n"), 0644)
}

// LastLoopArgs returns the args recorded by RememberLoopArgs, or a plain
// `loop` when nothing usable was recorded.
func LastLoopArgs(colonyDir string) []string {
	data, err := os.ReadFile(filepath.Join(colonyDir, loopArgsFile))
	if colonyDir == "" || err != nil {
		return []string{"loop"}
	}
	args := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if args[0] != "loop" {
		return []string{"loop"}
	}
	return args
}
