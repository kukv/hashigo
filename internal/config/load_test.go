package config

import (
	"strings"
	"testing"
)

func TestPeekLanguage(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, content, want string
	}{
		{"ja", "language: ja\nhosts: {}\n", "ja"},
		{"キー無し", "hosts: {}\n", ""},
		{"未知のキーを許す", "language: en\nunknown_key: 1\n", "en"},
		{"壊れた YAML", "language: [\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := writeFile(t, dir, "peek.yaml", c.content)
			if got := PeekLanguage(p); got != c.want {
				t.Errorf("PeekLanguage = %q, want %q", got, c.want)
			}
		})
	}
	if got := PeekLanguage(dir + "/nope.yaml"); got != "" {
		t.Errorf("存在しないパス: %q", got)
	}
}

func TestLanguageValidation(t *testing.T) {
	for _, v := range []string{"de", "ja-JP", "JA"} {
		_, ps := loadString(t, "hosts: {}\nlanguage: "+v+"\n")
		wantProblem(t, ps, `language must be en or ja: "`+v+`"`)
		if len(ps) != 1 || ps[0].Line != 2 {
			t.Errorf("%s: 位置が language の行ではない: %+v", v, ps)
		}
	}
	for _, v := range []string{"en", "ja"} {
		if cfg := mustLoad(t, "language: "+v+"\n"); cfg.Language != v {
			t.Errorf("Language = %q, want %q", cfg.Language, v)
		}
	}
}

func TestLanguageInIncludedFile(t *testing.T) {
	_, ps := loadFiles(t, map[string]string{
		"main.yaml": "include: [a.yaml]\n",
		"a.yaml":    "language: ja\n",
	})
	wantProblem(t, ps, "language can only be set in the main config file")
	if len(ps) != 1 || !strings.HasSuffix(ps[0].File, "a.yaml") || ps[0].Line != 1 {
		t.Errorf("位置が include 先の language の行ではない: %+v", ps)
	}
}

const rootYAML = `
defaults:
  ssh: auto
  keepalive: 30s
  reconnect: true
hosts:
  bastion:
    host: bastion.example.com
    user: ec2-user
  inner:
    host: 10.0.1.10
    user: admin
    via: bastion
tunnels:
  prod-db:
    via: inner
    forwards:
      - 15432:db.internal:5432
      - 16379:redis.internal:6379
  web:
    host: app1
    forwards:
      - { local: "127.0.0.1:8080", remote: "localhost:80" }
groups:
  prod: [prod-db, web]
`

func TestLoadRoot(t *testing.T) {
	cfg := mustLoad(t, rootYAML)
	root := cfg.Envs[""]
	if root == nil {
		t.Fatal("ルート環境が無い")
	}
	db := root.Tunnels["prod-db"]
	if db == nil || db.Type != "ssh" || db.Via != "inner" || len(db.Forwards) != 2 {
		t.Fatalf("prod-db = %+v", db)
	}
	if db.ID() != "prod-db" {
		t.Errorf("ID = %q", db.ID())
	}
	if f := root.Tunnels["web"].Forwards[0]; f.Port != 8080 || f.DestHost != "localhost" {
		t.Errorf("web の forward = %+v", f)
	}
	if h := root.Hosts["inner"]; h.User != "admin" || h.Via != "bastion" {
		t.Errorf("inner = %+v", h)
	}
	if cfg.Defaults.Keepalive != "30s" {
		t.Errorf("defaults = %+v", cfg.Defaults)
	}
	if g := cfg.Groups["prod"]; g == nil || strings.Join(g.Members, ",") != "prod-db,web" {
		t.Errorf("groups = %+v", cfg.Groups)
	}
	if len(cfg.Files) != 1 {
		t.Errorf("Files = %v", cfg.Files)
	}
}

func TestLoadForwardTypes(t *testing.T) {
	cfg, ps := loadString(t, `
tunnels:
  t1:
    host: x
    forwards:
      - 15432:db:5432
      - { type: remote, remote: 8080, local: "localhost:3000" }
      - { type: dynamic, local: 1080 }
`)
	if len(ps) != 0 {
		t.Fatalf("問題があってはならない: %v", ps)
	}
	fs := cfg.Envs[""].Tunnels["t1"].Forwards
	want := []ForwardType{ForwardLocal, ForwardRemote, ForwardDynamic}
	if len(fs) != len(want) {
		t.Fatalf("forwards = %+v", fs)
	}
	for i, w := range want {
		if fs[i].Type != w {
			t.Errorf("forwards[%d].Type = %q, want %q", i, fs[i].Type, w)
		}
	}
}

func TestLoadEnvironments(t *testing.T) {
	cfg := mustLoad(t, `
environments:
  prod:
    protected: true
    ssh_config: /x/config
    hosts:
      bastion: { host: prod-bastion.example.com, user: ec2-user }
    tunnels:
      db:
        via: bastion
        forwards:
          - 25432:prod-db.internal:5432
`)
	prod := cfg.Envs["prod"]
	if prod == nil || !prod.Protected || prod.Settings.SSHConfig != "/x/config" {
		t.Fatalf("prod = %+v", prod)
	}
	if db := prod.Tunnels["db"]; db.ID() != "prod.db" || db.Env != "prod" {
		t.Errorf("db = %+v", db)
	}
	if prod.Hosts["bastion"].ID() != "prod.bastion" {
		t.Errorf("host ID = %q", prod.Hosts["bastion"].ID())
	}
}

func TestLoadProblems(t *testing.T) {
	_, ps := loadString(t, "tunnels:\n  t1:\n    hots: x\n")
	if len(ps) == 0 || !strings.Contains(ps[0].String(), "hashigo.yaml:3:") {
		t.Fatalf("未知のキーは3行目を指す: %v", ps)
	}

	_, ps = loadString(t, "tunnels:\n  t1:\n    host: x\n    forwards:\n      - 15432:db\n      - { local: 1, remote: db, extra: 1 }\n")
	wantProblem(t, ps, "local_port:dest_host:dest_port")
	wantProblem(t, ps, `unknown key "extra"`)
	if !strings.Contains(ps[0].String(), "hashigo.yaml:5:") {
		t.Errorf("forwards の問題は該当行を指す: %s", ps[0].String())
	}

	_, ps = loadString(t, "tunnels:\n  t1:\n    host: x\n")
	wantProblem(t, ps, "forwards is required")

	_, ps = loadString(t, "tunnels:\n  t1:\n    host: x\n    forwards: [~]\n")
	wantProblem(t, ps, "forwards entry is empty")
	_, ps = loadString(t, "tunnels:\n  t1:\n    host: x\n    forwards: [\"1:a:1\", ~]\n")
	wantProblem(t, ps, "forwards entry is empty")
}
