package config

import (
	"testing"

	"golang.org/x/text/language"

	"github.com/kukv/hashigo/internal/i18n"
)

func TestValidationMessagesInJapanese(t *testing.T) {
	i18n.SetLanguage(language.Japanese)
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	_, ps := loadString(t, "hosts:\n  h: { user: u }\n")
	wantProblem(t, ps, "host がありません")
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name, yaml, want string
	}{
		{"via の循環", `
hosts:
  a: { host: a.example.com, via: b }
  b: { host: b.example.com, via: a }
`, "via cycle: a → b → a"},
		{"存在しない via", `
tunnels:
  t1: { via: nope, forwards: ["15432:db:5432"] }
`, `via host "nope" not found`},
		{"ポートの重複", `
tunnels:
  t1: { host: x, forwards: ["15432:db:5432"] }
environments:
  dev:
    tunnels:
      t2: { host: y, forwards: ["15432:db:5432"] }
`, "local port 15432 is also"},
		{"dynamic とポートの重複", `
tunnels:
  t1: { host: x, forwards: ["1080:db:5432"] }
  t2: { host: y, forwards: [{ type: dynamic, local: 1080 }] }
`, "local port 1080 is also"},
		{"remote の待ち受けの重複", `
tunnels:
  t1:
    host: x
    forwards:
      - { type: remote, remote: 8080, local: "localhost:3000" }
      - { type: remote, remote: 8080, local: "localhost:3001" }
`, "remote listen port 8080 is duplicated"},
		{"環境名とトンネル名の衝突", `
tunnels:
  dev: { host: x, forwards: ["15432:db:5432"] }
environments:
  dev: {}
`, `tunnel "dev" conflicts with an environment name`},
		{"グループ名とトンネル名の衝突", `
tunnels:
  web: { host: x, forwards: ["15432:db:5432"] }
groups:
  web: [web]
`, `group "web" conflicts with a tunnel name`},
		{"host と via の両方", `
hosts:
  b: { host: b }
tunnels:
  t1: { host: x, via: b, forwards: ["15432:db:5432"] }
`, "set exactly one of host or via"},
		{"host のないホスト", `
hosts:
  b: { user: u }
`, "host is required"},
		{"不正な type", `
tunnels:
  t1: { type: k8s, host: x, forwards: ["15432:db:5432"] }
`, `type must be ssh: "k8s"`},
		{"不正な keepalive", `
defaults:
  keepalive: 500ms
`, "keepalive must be a duration of at least 1s"},
		{"存在しないグループのメンバー", `
groups:
  g: [x]
`, `group member "x" not found`},
		{"hosts の host が - 始まり", `
hosts:
  h: { host: "-oProxyCommand=id" }
`, `host cannot start with "-": "-oProxyCommand=id"`},
		{"hosts の user が - 始まり", `
hosts:
  h: { host: h, user: "-oProxyCommand=id" }
`, `user cannot start with "-": "-oProxyCommand=id"`},
		{"トンネルの host が - 始まり", `
tunnels:
  t1: { host: "-oProxyCommand=id", forwards: ["15432:db:5432"] }
`, `host cannot start with "-": "-oProxyCommand=id"`},
		{"名前にドット", `
environments:
  a.b: {}
`, "name cannot contain"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ps := loadString(t, c.yaml)
			wantProblem(t, ps, c.want)
		})
	}
}

func TestValidateOK(t *testing.T) {
	mustLoad(t, envYAML)
	mustLoad(t, rootYAML)
	mustLoad(t, "tunnels:\n  t1: { type: ssh, host: x, forwards: [\"15432:db:5432\"] }\n")
	mustLoad(t, "tunnels:\n  t1: { host: x, forwards: [\"15432:db:5432\"] }\n")
	// remote はサーバー側で待ち受けるので、手元のポートとは衝突しない
	mustLoad(t, "tunnels:\n  t1: { host: x, forwards: [\"8080:db:80\"] }\n  t2: { host: y, forwards: [{ type: remote, remote: 8080, local: \"localhost:3000\" }] }\n")
	// 別トンネル同士の remote はサーバー側の話なので確かめない
	mustLoad(t, "tunnels:\n  t1: { host: x, forwards: [{ type: remote, remote: 8080, local: \"localhost:3000\" }] }\n  t2: { host: y, forwards: [{ type: remote, remote: 8080, local: \"localhost:3001\" }] }\n")
}
