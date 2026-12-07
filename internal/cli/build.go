package cli

import (
	"fmt"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/driver"
	"github.com/kukv/hashigo/internal/driver/ssh"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/supervisor"
)

// builtUnit は1トンネル分のドライバと、表示用の情報。
type builtUnit struct {
	ID        string
	Env       string
	Protected bool
	Reconnect bool
	Bin       string // 実行するバイナリ
	Config    string // 実際に読む ssh config のパス（表示用）
	Ports     []int  // ローカルポート
	Driver    driver.Driver
}

func (b builtUnit) unit() supervisor.Unit {
	return supervisor.Unit{ID: b.ID, Env: b.Env, Protected: b.Protected, Reconnect: b.Reconnect, Driver: b.Driver}
}

// buildUnits はトンネルごとにドライバを組み立てる。
func (a *app) buildUnits(cfg *config.Config, tunnels []*config.Tunnel) ([]builtUnit, error) {
	b := &builder{a: a, cfg: cfg}
	units := make([]builtUnit, 0, len(tunnels))
	for _, t := range tunnels {
		eff := cfg.Effective(t)
		u := builtUnit{ID: t.ID(), Env: t.Env, Protected: eff.Protected, Reconnect: eff.Reconnect}
		for _, f := range t.Forwards {
			u.Ports = append(u.Ports, f.Port)
		}
		if err := b.ssh(&u, t, eff); err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	return units, nil
}

type builder struct {
	a   *app
	cfg *config.Config
}

func (b *builder) ssh(u *builtUnit, t *config.Tunnel, eff config.Effective) error {
	h := b.a.d.Host
	bin, err := h.SSHBinary(eff.SSH)
	if err != nil {
		return fmt.Errorf("%s: %w", t.ID(), err)
	}
	route, err := b.cfg.Route(t)
	if err != nil {
		return err
	}
	arg, display, err := h.SSHConfigFor(eff.SSHConfig)
	if err != nil {
		if eff.SSHConfig != "auto" {
			return fmt.Errorf("%s: %w", t.ID(), err)
		}
		arg, display = "", i18n.T("cli.build.unknown")
	}
	d := ssh.New(ssh.Options{
		Tunnel: t.ID(), Bin: bin, Route: route, Forwards: t.Forwards, Keepalive: eff.Keepalive, ConfigFile: arg,
	})
	u.Bin, u.Config, u.Driver = bin, display, d
	return nil
}
