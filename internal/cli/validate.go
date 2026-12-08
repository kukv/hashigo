package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kukv/hashigo/internal/i18n"
)

func (a *app) validateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: i18n.T("cli.short.validate"),
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			_, p, err := a.load()
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(c.OutOrStdout(), "OK:", p)
			return nil
		},
	}
}
