package cli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// completeTargets は対象の名前を設定ファイルから補完する。設定が読めなければ何も出さない。
func (a *app) completeTargets(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	cfg, _, err := a.load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, n := range cfg.TargetNames() {
		if strings.HasPrefix(n, toComplete) && !slices.Contains(args, n) {
			out = append(out, n)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}
