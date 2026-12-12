package control

import (
	"strings"
	"testing"
)

func TestRememberLoopArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"parallel run is remembered", []string{"loop", "--parallel", "3"}, "loop --parallel 3"},
		{"plain run is remembered", []string{"loop"}, "loop"},
		{"retry-blocked is dropped", []string{"loop", "--retry-blocked", "--parallel", "2"}, "loop --parallel 2"},
		{"once is not remembered", []string{"loop", "--once"}, "loop --parallel 4"},
		{"subcommand is not remembered", []string{"loop", "status"}, "loop --parallel 4"},
		{"other command is not remembered", []string{"craft", "--spec", "x"}, "loop --parallel 4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			RememberLoopArgs(dir, []string{"loop", "--parallel", "4"})
			RememberLoopArgs(dir, tc.args)
			if got := strings.Join(LastLoopArgs(dir), " "); got != tc.want {
				t.Errorf("LastLoopArgs = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("nothing recorded falls back to plain loop", func(t *testing.T) {
		if got := LastLoopArgs(t.TempDir()); len(got) != 1 || got[0] != "loop" {
			t.Errorf("LastLoopArgs = %v", got)
		}
	})
}
