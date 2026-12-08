package doctor

import (
	"github.com/kukv/hashigo/internal/driver"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/state"
)

// 1. OS
func (c *checker) platform() Result {
	r := ok(i18n.T("doctor.title.platform"))
	r.line(OK, "doctor.os", map[string]any{"OS": c.e.Host.GOOS})
	return r
}

// 2. ssh バイナリの場所と -V
func (c *checker) ssh() Result {
	title := i18n.T("doctor.title.ssh")
	ts := c.e.Tunnels
	if len(ts) == 0 {
		return na(title)
	}
	r := ok(title)
	seen := map[string]bool{}
	for _, t := range ts {
		bin, err := c.e.Host.SSHBinary(c.e.Config.Effective(t).SSH)
		if err != nil {
			r.line(Fail, "doctor.tunnel_error", map[string]any{"ID": t.ID(), "Err": err})
			continue
		}
		if seen[bin] {
			continue
		}
		seen[bin] = true
		l, id, data := c.version(bin, "-V")
		r.line(l, id, data)
	}
	return r
}

// 3. ローカルポートの衝突（TCP 接続と状態ファイルで確認）
func (c *checker) ports() Result {
	r := ok(i18n.T("doctor.title.ports"))
	for _, t := range c.e.Tunnels {
		for _, f := range t.Forwards {
			if !f.ListensLocally() {
				continue
			}
			l := driver.Listen{Addr: f.Bind, Port: f.Port}
			if !c.e.Dial(l.DialAddr()) {
				continue
			}
			if run, s, found := state.FindPort(c.e.Runs, l.String()); found {
				r.line(OK, "doctor.port_in_use_hashigo", map[string]any{"Listen": l.String(), "Tunnel": s.Tunnel, "PID": run.PID})
			} else {
				r.line(Warn, "doctor.port_in_use_other", map[string]any{"Listen": l.String(), "ID": t.ID()})
			}
		}
	}
	if len(r.Lines) == 0 {
		r.line(OK, "doctor.no_conflicts", nil)
	}
	return r
}

// 4. 実際に読む ssh config のパス
func (c *checker) configPaths() Result {
	title := i18n.T("doctor.title.ssh_config")
	if len(c.e.Tunnels) == 0 {
		return na(title)
	}
	r := ok(title)
	h := c.e.Host
	seen := map[string]bool{}
	for _, t := range c.e.Tunnels {
		eff := c.e.Config.Effective(t)
		bin, err := h.SSHBinary(eff.SSH)
		if err != nil || seen["ssh\x00"+bin+"\x00"+eff.SSHConfig] {
			continue // バイナリが無いことは 2 で報告する
		}
		seen["ssh\x00"+bin+"\x00"+eff.SSHConfig] = true
		if _, display, err := h.SSHConfigFor(eff.SSHConfig); err != nil {
			r.line(Fail, "doctor.ssh_config_line", map[string]any{"Bin": bin, "Config": eff.SSHConfig, "Detail": err})
		} else {
			r.line(OK, "doctor.ssh_config_line", map[string]any{"Bin": bin, "Config": eff.SSHConfig, "Detail": display})
		}
	}
	return r
}
