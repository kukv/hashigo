package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kukv/hashigo/internal/i18n"
)

type validator struct {
	c        *Config
	problems []Problem
}

func validate(c *Config) []Problem {
	v := &validator{c: c}
	v.language()
	v.names()
	v.settings()
	v.hosts()
	v.tunnels()
	v.groups()
	v.ports()
	return v.problems
}

func (v *validator) add(src Source, format string, args ...any) {
	v.problems = append(v.problems, Problem{File: src.File, path: src.Path, Msg: fmt.Sprintf(format, args...)})
}

func (v *validator) language() {
	switch v.c.Language {
	case "", "en", "ja":
	default:
		v.add(v.c.languageSrc, "%s", i18n.Tf("config.language_invalid", map[string]any{"Value": v.c.Language}))
	}
}

func (v *validator) names() {
	root := v.c.Envs[""]
	for name, e := range v.c.Envs {
		if name == "" {
			continue
		}
		if strings.Contains(name, ".") {
			v.add(e.Src, "名前に . は使えません: %q", name)
		}
		if t := root.Tunnels[name]; t != nil {
			v.add(t.Src, "トンネル %q は環境名と衝突しています", name)
		}
		if g := v.c.Groups[name]; g != nil {
			v.add(g.Src, "グループ %q は環境名と衝突しています", name)
		}
	}
	for _, t := range v.c.Tunnels() {
		if strings.Contains(t.Name, ".") {
			v.add(t.Src, "名前に . は使えません: %q", t.Name)
		}
	}
	for name, g := range v.c.Groups {
		if strings.Contains(name, ".") {
			v.add(g.Src, "名前に . は使えません: %q", name)
		}
		if root.Tunnels[name] != nil {
			v.add(g.Src, "グループ %q はトンネル名と衝突しています", name)
		}
	}
}

func (v *validator) settings() {
	v.checkSettings(v.c.defaultsSrc, v.c.Defaults)
	for _, e := range v.c.Envs {
		if e.Name != "" {
			v.checkSettings(e.Src, e.Settings)
		}
	}
	for _, t := range v.c.Tunnels() {
		v.checkSettings(t.Src, t.Settings)
	}
}

func (v *validator) checkSettings(src Source, s Settings) {
	if s.Keepalive != "" {
		if d, err := time.ParseDuration(s.Keepalive); err != nil || d < time.Second {
			v.add(src.child("keepalive"), "keepalive は 30s のような 1 秒以上の時間で書きます: %q", s.Keepalive)
		}
	}
}

func (v *validator) hosts() {
	for _, e := range v.c.Envs {
		for _, h := range e.Hosts {
			if h.Host == "" {
				v.add(h.Src, "host がありません")
			}
			v.noDash(h.Src, "host", h.Host)
			v.noDash(h.Src, "user", h.User)
			if h.Via == "" {
				continue
			}
			if v.c.LookupHost(h.Env, h.Via) == nil {
				v.add(h.Src.child("via"), "via のホスト %q が見つかりません", h.Via)
				continue
			}
			var ce *cycleError
			if _, err := v.c.hostChain(h); errors.As(err, &ce) {
				v.add(h.Src.child("via"), "%v", err)
			}
		}
	}
}

// noDash は ssh のオプションとして解釈される - 始まりの値を拒否する。
func (v *validator) noDash(src Source, key, val string) {
	if strings.HasPrefix(val, "-") {
		v.add(src.child(key), "%s は - で始められません: %q", key, val)
	}
}

func (v *validator) tunnels() {
	for _, t := range v.c.Tunnels() {
		if t.Type != "ssh" {
			v.add(t.Src.child("type"), "type は ssh だけです: %q", t.Type)
			continue
		}
		v.noDash(t.Src, "host", t.Host)
		if (t.Host == "") == (t.Via == "") {
			v.add(t.Src, "host か via のどちらか一方を書きます")
		}
		if t.Via != "" && v.c.LookupHost(t.Env, t.Via) == nil {
			v.add(t.Src.child("via"), "via のホスト %q が見つかりません", t.Via)
		}
	}
}

func (v *validator) groups() {
	for _, g := range v.c.Groups {
		for i, m := range g.Members {
			if _, ok := v.c.lookupTarget(m, false); !ok {
				v.add(g.Src.child(i), "グループのメンバー %q が見つかりません（グループの入れ子はできません）", m)
			}
		}
	}
}

func (v *validator) ports() {
	owner := map[int]string{}
	for _, t := range v.c.Tunnels() {
		remote := map[int]bool{}
		for _, f := range t.Forwards {
			if !f.ListensLocally() {
				if remote[f.Port] {
					v.add(t.Src.child("forwards"), "リモートの待ち受けポート %d が重複しています", f.Port)
				}
				remote[f.Port] = true
				continue
			}
			if prev, ok := owner[f.Port]; ok {
				v.add(t.Src.child("forwards"), "ローカルポート %d は %s と重複しています", f.Port, prev)
				continue
			}
			owner[f.Port] = t.ID()
		}
	}
}
