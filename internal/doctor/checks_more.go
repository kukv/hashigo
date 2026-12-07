package doctor

import (
	"path/filepath"
	"strings"

	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
)

// 5. IdentityFile の存在。ssh -G は既定の鍵も列挙するので、1つも存在しないときだけ警告する
func (c *checker) identityFiles() Result {
	title := i18n.T("doctor.title.identity_files")
	ts := c.e.Tunnels
	if len(ts) == 0 {
		return na(title)
	}
	r := ok(title)
	h := c.e.Host
	for _, t := range ts {
		eff := c.e.Config.Effective(t)
		bin, err := h.SSHBinary(eff.SSH)
		if err != nil {
			continue // 2 で報告する
		}
		route, err := c.e.Config.Route(t)
		if err != nil {
			continue
		}
		arg, _, err := h.SSHConfigFor(eff.SSHConfig)
		if err != nil {
			continue // 4 で報告する
		}
		args := []string{"-G"}
		if arg != "" {
			args = append(args, "-F", arg)
		}
		if len(route.Jumps) > 0 {
			args = append(args, "-J", strings.Join(route.Jumps, ","))
		}
		args = append(args, "--", route.Dest)
		out, err := h.Run.Output(c.ctx, bin, args...)
		if err != nil {
			r.line(Warn, "doctor.ssh_g_failed", map[string]any{"ID": t.ID(), "Err": platform.ErrText(err)})
			continue
		}
		var found, missing []string
		for _, p := range parseIdentityFiles(out) {
			lp := c.localPath(p)
			if _, err := h.Stat(lp); err == nil {
				found = append(found, lp)
			} else {
				missing = append(missing, lp)
			}
		}
		if len(found) == 0 {
			r.line(Warn, "doctor.no_key_files", map[string]any{"ID": t.ID(), "Missing": strings.Join(missing, ", ")})
		} else {
			r.line(OK, "doctor.key_files", map[string]any{"ID": t.ID(), "Files": strings.Join(found, ", ")})
		}
	}
	return r
}

// parseIdentityFiles は ssh -G の出力から identityfile の値を取り出す。
func parseIdentityFiles(out []byte) []string {
	var ps []string
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
		if v, ok := strings.CutPrefix(line, "identityfile "); ok {
			ps = append(ps, strings.TrimSpace(v))
		}
	}
	return ps
}

// localPath は、鍵のパスの先頭の ~ をホームに展開する。
func (c *checker) localPath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~"); ok {
		if home, err := c.e.Host.HomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}

// 6. hosts の設定漏れ。ブラウザなどが名前解決に使う hosts ファイルを確認する
func (c *checker) hosts() Result {
	title := i18n.T("doctor.title.hosts")
	var ts []string
	ids := map[string]string{}
	for _, t := range c.e.Tunnels {
		if t.Hostname != "" {
			ts = append(ts, t.Hostname)
			ids[t.Hostname] = t.ID()
		}
	}
	if len(ts) == 0 {
		return na(title)
	}
	r := ok(title)
	h := c.e.Host
	files := h.HostsFiles()
	for _, name := range ts {
		var missing []string
		for _, f := range files {
			data, err := h.ReadFile(f.Path)
			if err != nil {
				r.line(Warn, "doctor.hosts_unreadable", map[string]any{"Path": f.Path, "Err": err})
				continue
			}
			if !platform.HostsHas(data, name) {
				missing = append(missing, hostsLabel(f))
			}
		}
		if len(missing) > 0 {
			r.line(Warn, "doctor.hosts_missing", map[string]any{"Name": name, "Files": strings.Join(missing, i18n.T("doctor.hosts_join")), "ID": ids[name]})
		} else {
			r.line(OK, "doctor.hosts_ok", map[string]any{"Name": name})
		}
	}
	return r
}

func hostsLabel(f platform.HostsFile) string {
	if f.Label == "" {
		return f.Path
	}
	return i18n.Tf("doctor.hosts_label", map[string]any{"Label": f.Label, "Path": f.Path})
}
