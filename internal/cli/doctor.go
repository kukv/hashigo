package cli

import (
	"github.com/spf13/cobra"

	"github.com/kukv/hashigo/internal/doctor"
	"github.com/kukv/hashigo/internal/i18n"
)

func (a *app) doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "doctor [" + i18n.T("cli.arg.targets") + "]",
		Short:             i18n.T("cli.short.doctor"),
		ValidArgsFunction: a.completeTargets,
		RunE: func(c *cobra.Command, args []string) error {
			ctx := c.Context()
			cfg, _, err := a.load()
			if err != nil {
				return err
			}
			tunnels := cfg.Tunnels()
			if len(args) > 0 {
				if tunnels, err = cfg.Select(args); err != nil {
					return err
				}
			}
			rs := doctor.Run(ctx, doctor.Env{Host: a.d.Host, Config: cfg, Tunnels: tunnels, Runs: a.liveRuns(), Dial: dialOK})
			doctor.Print(c.OutOrStdout(), rs)
			if doctor.HasFail(rs) {
				return errQuiet
			}
			return nil
		},
	}
}
