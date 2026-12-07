package doctor

import (
	"github.com/kukv/hashigo/internal/driver"
	"github.com/kukv/hashigo/internal/state"
)

// 1. OS
func (c *checker) platform() Result {
	r := ok("実行環境")
	r.line(OK, "OS: %s", c.e.Host.GOOS)
	return r
}

// 2. ssh バイナリの場所と -V
func (c *checker) ssh() Result {
	const title = "ssh"
	ts := c.e.Tunnels
	if len(ts) == 0 {
		return na(title)
	}
	r := ok(title)
	seen := map[string]bool{}
	for _, t := range ts {
		bin, err := c.e.Host.SSHBinary(c.e.Config.Effective(t).SSH)
		if err != nil {
			r.line(Fail, "%s: %v", t.ID(), err)
			continue
		}
		if seen[bin] {
			continue
		}
		seen[bin] = true
		l, s := c.version(bin, "-V")
		r.line(l, "%s", s)
	}
	return r
}

// 3. ローカルポートの衝突（TCP 接続と状態ファイルで確認）
func (c *checker) ports() Result {
	r := ok("ローカルポートの衝突")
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
				r.line(OK, "%s: %s（pid %d の up）が使用中", l, s.Tunnel, run.PID)
			} else {
				r.line(Warn, "%s（%s）: hashigo 外のプロセスが使用中", l, t.ID())
			}
		}
	}
	if len(r.Lines) == 0 {
		r.line(OK, "衝突なし")
	}
	return r
}

// 4. 実際に読む ssh config のパス
func (c *checker) configPaths() Result {
	const title = "ssh の config"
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
			r.line(Fail, "ssh (%s, ssh_config: %s): %v", bin, eff.SSHConfig, err)
		} else {
			r.line(OK, "ssh (%s, ssh_config: %s): %s", bin, eff.SSHConfig, display)
		}
	}
	return r
}
