package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kukv/hashigo/internal/i18n"
)

func (a *app) cmdCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "cmd <" + i18n.T("cli.arg.targets") + ">",
		Short:             i18n.T("cli.short.cmd"),
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: a.completeTargets,
		RunE: func(c *cobra.Command, args []string) error {
			cfg, _, err := a.load()
			if err != nil {
				return err
			}
			tunnels, err := cfg.Select(args)
			if err != nil {
				return err
			}
			units, err := a.buildUnits(cfg, tunnels)
			if err != nil {
				return err
			}
			w := c.OutOrStdout()
			_, _ = fmt.Fprintf(w, "# %s\n", i18n.Tf("cli.cmd.environment", map[string]any{"OS": a.d.Host.GOOS}))
			for _, u := range units {
				_, _ = fmt.Fprintf(w, "# %s  ssh=%s  ssh_config=%s\n", u.ID, u.Bin, u.Config)
				for _, sp := range u.Driver.Preview() {
					_, _ = fmt.Fprintln(w, shellJoin(append([]string{sp.Path}, sp.Args...)))
				}
			}
			return nil
		},
	}
}

var safeArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellJoin は引数をシェルに貼り付けられる形でつなぐ。
func shellJoin(args []string) string {
	quoted := make([]string, len(args))
	for i, s := range args {
		if safeArg.MatchString(s) {
			quoted[i] = s
		} else {
			quoted[i] = "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
	}
	return strings.Join(quoted, " ")
}
