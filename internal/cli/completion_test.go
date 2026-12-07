package cli

import (
	"strings"
	"testing"
)

func TestCompleteTargets(t *testing.T) {
	p := writeConfig(t, cmdYAML)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"全候補", []string{"up", "--config", p, ""}, "prod-db\nweb\n:4\n"},
		{"前方一致で絞る", []string{"status", "--config", p, "w"}, "web\n:4\n"},
		{"指定済みは除く", []string{"cmd", "--config", p, "web", ""}, "prod-db\n:4\n"},
		{"down も補完する", []string{"down", "--config", p, "p"}, "prod-db\n:4\n"},
		{"設定が読めなければ何も出さない", []string{"doctor", "--config", p + ".missing", ""}, ":4\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, _ := run(t, append([]string{"__complete"}, c.args...)...)
			if code != 0 || !strings.HasPrefix(out, c.want) {
				t.Errorf("code=%d out=%q, want prefix %q", code, out, c.want)
			}
		})
	}
}
