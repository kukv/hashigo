package config

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/kukv/hashigo/internal/i18n"
)

type loader struct {
	cfg         *Config
	data        map[string][]byte // ファイルごとの内容（位置の特定に使う）
	problems    Problems
	hasDefaults bool
	stack       []string        // 読み込み中のファイル（ループ検出用）
	seen        map[string]bool // 読み込み済みのファイル
}

// Load は設定ファイルを読み込み、正規化して返す。問題があれば Problems を返す。
func Load(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	l := &loader{cfg: newConfig(), data: map[string][]byte{}, seen: map[string]bool{}}
	l.loadFile(abs, Source{})
	if len(l.problems) == 0 {
		l.problems = append(l.problems, validate(l.cfg)...)
	}
	if len(l.problems) > 0 {
		return nil, l.finish()
	}
	return l.cfg, nil
}

// PeekLanguage は設定ファイルの一番上の language の値を返す。
// 読めない・壊れている・書かれていないときは "" を返す。
func PeekLanguage(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var r struct {
		Language string `yaml:"language"`
	}
	if err := yaml.Unmarshal(data, &r); err != nil {
		return ""
	}
	return r.Language
}

func (l *loader) problemf(src Source, id string, data map[string]any) {
	l.problemMsg(src, i18n.Tf(id, data))
}

// problemMsg は翻訳済みの文言をそのまま問題にする。
func (l *loader) problemMsg(src Source, msg string) {
	l.problems = append(l.problems, Problem{File: src.File, path: src.Path, Msg: msg})
}

func (l *loader) finish() Problems {
	for i := range l.problems {
		p := &l.problems[i]
		if p.Line == 0 && p.path != nil {
			p.Line, p.Col = locate(l.data[p.File], p.path)
		}
	}
	sortProblems(l.problems)
	return l.problems
}

func (l *loader) loadFile(path string, from Source) {
	if slices.Contains(l.stack, path) {
		l.problemf(from, "config.include_loop", map[string]any{"Path": strings.Join(append(l.stack, path), " → ")})
		return
	}
	if l.seen[path] {
		return
	}
	l.seen[path] = true

	data, err := os.ReadFile(path)
	if err != nil {
		l.problemf(from, "config.file_unreadable", map[string]any{"Error": err.Error()})
		return
	}
	l.cfg.Files = append(l.cfg.Files, path)
	l.data[path] = data

	var r rawFile
	if err := yaml.UnmarshalWithOptions(data, &r, yaml.DisallowUnknownField()); err != nil {
		l.problems = append(l.problems, syntaxProblem(path, err))
		return
	}
	l.merge(path, &r)

	l.stack = append(l.stack, path)
	defer func() { l.stack = l.stack[:len(l.stack)-1] }()
	for i, inc := range r.Include {
		p := inc
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(path), p)
		}
		l.loadFile(filepath.Clean(p), Source{File: path, Path: []any{"include", i}})
	}
}

func (l *loader) merge(file string, r *rawFile) {
	if r.Language != "" {
		src := Source{File: file, Path: []any{"language"}}
		if len(l.cfg.Files) > 1 {
			l.problemf(src, "config.language_in_include", nil)
		} else {
			l.cfg.Language = r.Language
			l.cfg.languageSrc = src
		}
	}
	if r.Defaults != nil {
		src := Source{File: file, Path: []any{"defaults"}}
		if l.hasDefaults {
			l.problemf(src, "config.defaults_duplicate", map[string]any{"File": l.cfg.defaultsSrc.File})
		} else {
			l.hasDefaults = true
			l.cfg.defaultsSrc = src
			l.cfg.Defaults = Settings(*r.Defaults)
		}
	}
	root := l.cfg.Envs[""]
	for name, h := range r.Hosts {
		l.addHost(root, name, h, Source{File: file, Path: []any{"hosts", name}})
	}
	for name, t := range r.Tunnels {
		l.addTunnel(root, name, t, Source{File: file, Path: []any{"tunnels", name}})
	}
	for name, e := range r.Environments {
		src := Source{File: file, Path: []any{"environments", name}}
		if old, ok := l.cfg.Envs[name]; ok {
			l.problemf(src, "config.env_duplicate", map[string]any{"Name": strconv.Quote(name), "File": old.Src.File})
			continue
		}
		env := &Env{
			Name:      name,
			Protected: e.Protected,
			Settings:  Settings(e.SettingsYAML),
			Hosts:     map[string]*Host{},
			Tunnels:   map[string]*Tunnel{},
			Src:       src,
		}
		l.cfg.Envs[name] = env
		for hn, h := range e.Hosts {
			l.addHost(env, hn, h, src.child("hosts", hn))
		}
		for tn, t := range e.Tunnels {
			l.addTunnel(env, tn, t, src.child("tunnels", tn))
		}
	}
	for name, members := range r.Groups {
		src := Source{File: file, Path: []any{"groups", name}}
		if old, ok := l.cfg.Groups[name]; ok {
			l.problemf(src, "config.group_duplicate", map[string]any{"Name": strconv.Quote(name), "File": old.Src.File})
			continue
		}
		l.cfg.Groups[name] = &Group{Name: name, Members: members, Src: src}
	}
}

func (l *loader) addHost(env *Env, name string, r rawHost, src Source) {
	if old, ok := env.Hosts[name]; ok {
		l.problemf(src, "config.host_duplicate", map[string]any{"Name": strconv.Quote(name), "File": old.Src.File})
		return
	}
	env.Hosts[name] = &Host{Name: name, Env: env.Name, Host: r.Host, User: r.User, Via: r.Via, Src: src}
}

func (l *loader) addTunnel(env *Env, name string, r rawTunnel, src Source) {
	if old, ok := env.Tunnels[name]; ok {
		l.problemf(src, "config.tunnel_duplicate", map[string]any{"Name": strconv.Quote(name), "File": old.Src.File})
		return
	}
	t := &Tunnel{
		Name: name, Env: env.Name, Type: r.Type,
		Host: r.Host, Via: r.Via,
		Hostname: r.Hostname,
		Settings: Settings(r.SettingsYAML),
		Src:      src,
	}
	if t.Type == "" {
		t.Type = "ssh"
	}
	if len(r.Forwards) == 0 {
		l.problemf(src, "config.forwards_missing", nil)
	}
	for i, f := range r.Forwards {
		if f.Err != nil {
			l.problemMsg(src.child("forwards", i), f.Err.Error())
			continue
		}
		if f.Port == 0 {
			l.problemf(src.child("forwards", i), "config.forwards_item_empty", nil)
			continue
		}
		t.Forwards = append(t.Forwards, f.Forward)
	}
	env.Tunnels[name] = t
}
