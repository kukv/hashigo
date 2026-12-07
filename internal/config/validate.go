package config

import (
	"errors"
	"strconv"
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

func (v *validator) add(src Source, id string, data map[string]any) {
	v.problems = append(v.problems, Problem{File: src.File, path: src.Path, Msg: i18n.Tf(id, data)})
}

func (v *validator) language() {
	switch v.c.Language {
	case "", "en", "ja":
	default:
		v.add(v.c.languageSrc, "config.language_invalid", map[string]any{"Value": strconv.Quote(v.c.Language)})
	}
}

func (v *validator) names() {
	root := v.c.Envs[""]
	for name, e := range v.c.Envs {
		if name == "" {
			continue
		}
		if strings.Contains(name, ".") {
			v.add(e.Src, "config.name_has_dot", map[string]any{"Name": strconv.Quote(name)})
		}
		if t := root.Tunnels[name]; t != nil {
			v.add(t.Src, "config.tunnel_env_conflict", map[string]any{"Name": strconv.Quote(name)})
		}
		if g := v.c.Groups[name]; g != nil {
			v.add(g.Src, "config.group_env_conflict", map[string]any{"Name": strconv.Quote(name)})
		}
	}
	for _, t := range v.c.Tunnels() {
		if strings.Contains(t.Name, ".") {
			v.add(t.Src, "config.name_has_dot", map[string]any{"Name": strconv.Quote(t.Name)})
		}
	}
	for name, g := range v.c.Groups {
		if strings.Contains(name, ".") {
			v.add(g.Src, "config.name_has_dot", map[string]any{"Name": strconv.Quote(name)})
		}
		if root.Tunnels[name] != nil {
			v.add(g.Src, "config.group_tunnel_conflict", map[string]any{"Name": strconv.Quote(name)})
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
			v.add(src.child("keepalive"), "config.keepalive_invalid", map[string]any{"Value": strconv.Quote(s.Keepalive)})
		}
	}
}

func (v *validator) hosts() {
	for _, e := range v.c.Envs {
		for _, h := range e.Hosts {
			if h.Host == "" {
				v.add(h.Src, "config.host_missing", nil)
			}
			v.noDash(h.Src, "host", h.Host)
			v.noDash(h.Src, "user", h.User)
			if h.Via == "" {
				continue
			}
			if v.c.LookupHost(h.Env, h.Via) == nil {
				v.add(h.Src.child("via"), "config.via_host_not_found", map[string]any{"Name": strconv.Quote(h.Via)})
				continue
			}
			var ce *cycleError
			if _, err := v.c.hostChain(h); errors.As(err, &ce) {
				v.add(h.Src.child("via"), "config.via_cycle", map[string]any{"Path": strings.Join(ce.path, " → ")})
			}
		}
	}
}

// noDash は ssh のオプションとして解釈される - 始まりの値を拒否する。
func (v *validator) noDash(src Source, key, val string) {
	if strings.HasPrefix(val, "-") {
		v.add(src.child(key), "config.option_dash", map[string]any{"Key": key, "Value": strconv.Quote(val)})
	}
}

func (v *validator) tunnels() {
	for _, t := range v.c.Tunnels() {
		if t.Type != "ssh" {
			v.add(t.Src.child("type"), "config.type_ssh_only", map[string]any{"Value": strconv.Quote(t.Type)})
			continue
		}
		v.noDash(t.Src, "host", t.Host)
		if (t.Host == "") == (t.Via == "") {
			v.add(t.Src, "config.host_or_via", nil)
		}
		if t.Via != "" && v.c.LookupHost(t.Env, t.Via) == nil {
			v.add(t.Src.child("via"), "config.via_host_not_found", map[string]any{"Name": strconv.Quote(t.Via)})
		}
	}
}

func (v *validator) groups() {
	for _, g := range v.c.Groups {
		for i, m := range g.Members {
			if _, ok := v.c.lookupTarget(m, false); !ok {
				v.add(g.Src.child(i), "config.group_member_not_found", map[string]any{"Name": strconv.Quote(m)})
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
					v.add(t.Src.child("forwards"), "config.remote_port_duplicate", map[string]any{"Port": f.Port})
				}
				remote[f.Port] = true
				continue
			}
			if prev, ok := owner[f.Port]; ok {
				v.add(t.Src.child("forwards"), "config.local_port_duplicate", map[string]any{"Port": f.Port, "Prev": prev})
				continue
			}
			owner[f.Port] = t.ID()
		}
	}
}
