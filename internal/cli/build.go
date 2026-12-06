package cli

import (
	"context"
	"fmt"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/driver"
	"github.com/kukv/hashigo/internal/driver/awscli"
	"github.com/kukv/hashigo/internal/driver/ecs"
	"github.com/kukv/hashigo/internal/driver/ssh"
	"github.com/kukv/hashigo/internal/driver/ssm"
	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/supervisor"
)

// builtUnit は1トンネル分のドライバと、表示用の情報。
type builtUnit struct {
	ID        string
	Env       string
	Protected bool
	Reconnect bool
	Type      string   // ssh / ecs / ssm
	Bin       string   // 実行するバイナリ
	Config    string   // 実際に読む ssh / aws config のパス（表示用）
	Profile   string   // ECS / SSM の AWS プロファイル
	Region    string   // ECS / SSM のリージョン（空ならプロファイルの値）
	AWSEnv    []string // ECS / SSM の aws に渡す環境変数
	Ports     []int    // ローカルポート
	Driver    driver.Driver
}

func (b builtUnit) unit() supervisor.Unit {
	return supervisor.Unit{ID: b.ID, Env: b.Env, Protected: b.Protected, Reconnect: b.Reconnect, Driver: b.Driver}
}

// buildUnits はトンネルごとにドライバを組み立てる。
func (a *app) buildUnits(ctx context.Context, cfg *config.Config, tunnels []*config.Tunnel) ([]builtUnit, error) {
	b := &builder{a: a, cfg: cfg}
	units := make([]builtUnit, 0, len(tunnels))
	for _, t := range tunnels {
		eff := cfg.Effective(t)
		u := builtUnit{ID: t.ID(), Env: t.Env, Protected: eff.Protected, Reconnect: eff.Reconnect, Type: t.Type}
		for _, f := range t.Forwards {
			u.Ports = append(u.Ports, f.LocalPort)
		}
		var err error
		if t.UsesAWS() {
			err = b.aws(ctx, &u, t, eff)
		} else {
			err = b.ssh(ctx, &u, t, eff)
		}
		if err != nil {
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

func (b *builder) ssh(ctx context.Context, u *builtUnit, t *config.Tunnel, eff config.Effective) error {
	h := b.a.d.Host
	bin, err := h.SSHBinary(eff.SSH, "")
	if err != nil {
		return fmt.Errorf("%s: %w", t.ID(), err)
	}
	route, err := b.cfg.Route(t)
	if err != nil {
		return err
	}
	arg, display, err := h.SSHConfigFor(ctx, bin, eff.SSHConfig)
	if err != nil {
		if eff.SSHConfig != "auto" {
			return fmt.Errorf("%s: %w", t.ID(), err)
		}
		arg, display = "", "(不明)"
	}
	d := ssh.New(ssh.Options{
		Tunnel: t.ID(), Bin: bin, Route: route, Forwards: t.Forwards, Keepalive: eff.Keepalive, ConfigFile: arg,
	})
	u.Bin, u.Config, u.Driver = bin, display, d
	return nil
}

// aws は ECS / SSM のトンネルを組み立てる。どちらも aws ssm start-session でつなぎ、--target だけが違う。
func (b *builder) aws(ctx context.Context, u *builtUnit, t *config.Tunnel, eff config.Effective) error {
	h := b.a.d.Host
	bin, err := h.AWSBinary(eff.AWS, "")
	if err != nil {
		return fmt.Errorf("%s: %w", t.ID(), err)
	}
	env, display, err := h.AWSConfigFor(ctx, bin, eff.AWSConfig)
	if err != nil {
		if eff.AWSConfig != "auto" {
			return fmt.Errorf("%s: %w", t.ID(), err)
		}
		env, display = nil, "(不明)"
	}
	profile := awscli.ResolveProfile(eff.Profile, h.Getenv)
	u.Bin, u.Config, u.Profile, u.Region, u.AWSEnv = bin, display, profile, eff.Region, env
	run := h.Runner(platform.RunOptions{Env: env})
	if t.Type == "ssm" {
		u.Driver = ssm.New(ssm.Options{
			Tunnel: t.ID(), Bin: bin, Run: run, Env: env,
			Profile: profile, Region: eff.Region,
			Target: t.Target, TargetTag: t.TargetTag,
			Forwards: t.Forwards,
		})
		return nil
	}
	u.Driver = ecs.New(ecs.Options{
		Tunnel: t.ID(), Bin: bin, Run: run, Env: env,
		Profile: profile, Region: eff.Region,
		Cluster: t.Cluster, Service: t.Service, Container: t.Container,
		Forwards: t.Forwards,
	})
	return nil
}
