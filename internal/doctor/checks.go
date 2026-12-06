package doctor

import (
	"errors"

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
	ts := c.tunnels("ssh")
	if len(ts) == 0 {
		return na(title)
	}
	r := ok(title)
	seen := map[string]bool{}
	for _, t := range ts {
		bin, err := c.e.Host.SSHBinary(c.e.Config.Effective(t).SSH, "")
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

const windowsPlugin = "/mnt/c/Program Files/Amazon/SessionManagerPlugin/bin/session-manager-plugin.exe"

// 3. aws バイナリの場所とバージョン、session-manager-plugin の有無（ECS / SSM トンネルがある場合）
func (c *checker) aws() Result {
	const title = "aws と session-manager-plugin"
	ts := c.awsTunnels()
	if len(ts) == 0 {
		return na(title)
	}
	r := ok(title)
	seen := map[string]bool{}
	for _, t := range ts {
		bin, err := c.e.Host.AWSBinary(c.e.Config.Effective(t).AWS, "")
		if err != nil {
			r.line(Fail, "%s: %v", t.ID(), err)
			continue
		}
		if seen[bin] {
			continue
		}
		seen[bin] = true
		l, s := c.version(bin, "--version")
		r.line(l, "%s", s)
		if p, err := c.plugin(bin); err != nil {
			r.line(Fail, "session-manager-plugin が見つかりません（%s 用）。AWS のドキュメントに従って入れてください", bin)
		} else {
			r.line(OK, "session-manager-plugin: %s", p)
		}
	}
	return r
}

// plugin は bin と同じ側の session-manager-plugin を探す。
func (c *checker) plugin(bin string) (string, error) {
	h := c.e.Host
	if !h.CrossesToWindows(bin) {
		return h.LookPath("session-manager-plugin")
	}
	if p, err := h.LookPath("session-manager-plugin.exe"); err == nil {
		return p, nil
	}
	if _, err := h.Stat(windowsPlugin); err == nil {
		return windowsPlugin, nil
	}
	return "", errors.New("session-manager-plugin.exe が見つかりません")
}

// 5. ローカルポートの衝突（TCP 接続と状態ファイルで確認）
func (c *checker) ports() Result {
	r := ok("ローカルポートの衝突")
	for _, t := range c.e.Tunnels {
		for _, f := range t.Forwards {
			l := driver.Listen{Addr: f.Bind, Port: f.LocalPort}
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

// 6. 実際に読む ssh / aws config のパス
func (c *checker) configPaths() Result {
	const title = "ssh / aws の config"
	if len(c.e.Tunnels) == 0 {
		return na(title)
	}
	r := ok(title)
	h := c.e.Host
	seen := map[string]bool{}
	for _, t := range c.e.Tunnels {
		eff := c.e.Config.Effective(t)
		if t.UsesAWS() {
			bin, err := h.AWSBinary(eff.AWS, "")
			if err != nil || seen["aws\x00"+bin+"\x00"+eff.AWSConfig] {
				continue // バイナリが無いことは 3 で報告する
			}
			seen["aws\x00"+bin+"\x00"+eff.AWSConfig] = true
			if _, display, err := h.AWSConfigFor(c.ctx, bin, eff.AWSConfig); err != nil {
				r.line(Fail, "aws (%s, aws_config: %s): %v", bin, eff.AWSConfig, err)
			} else {
				r.line(OK, "aws (%s, aws_config: %s): %s", bin, eff.AWSConfig, display)
			}
			continue
		}
		bin, err := h.SSHBinary(eff.SSH, "")
		if err != nil || seen["ssh\x00"+bin+"\x00"+eff.SSHConfig] {
			continue // バイナリが無いことは 2 で報告する
		}
		seen["ssh\x00"+bin+"\x00"+eff.SSHConfig] = true
		if _, display, err := h.SSHConfigFor(c.ctx, bin, eff.SSHConfig); err != nil {
			r.line(Fail, "ssh (%s, ssh_config: %s): %v", bin, eff.SSHConfig, err)
		} else {
			r.line(OK, "ssh (%s, ssh_config: %s): %s", bin, eff.SSHConfig, display)
		}
	}
	return r
}
