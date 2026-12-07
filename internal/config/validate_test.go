package config

import "testing"

func TestValidate(t *testing.T) {
	cases := []struct {
		name, yaml, want string
	}{
		{"via の循環", `
hosts:
  a: { host: a.example.com, via: b }
  b: { host: b.example.com, via: a }
`, "via が循環しています: a → b → a"},
		{"存在しない via", `
tunnels:
  t1: { via: nope, forwards: ["15432:db:5432"] }
`, `via のホスト "nope" が見つかりません`},
		{"ポートの重複", `
tunnels:
  t1: { host: x, forwards: ["15432:db:5432"] }
environments:
  dev:
    tunnels:
      t2: { host: y, forwards: ["15432:db:5432"] }
`, "ローカルポート 15432 は"},
		{"dynamic とポートの重複", `
tunnels:
  t1: { host: x, forwards: ["1080:db:5432"] }
  t2: { host: y, forwards: [{ type: dynamic, local: 1080 }] }
`, "ローカルポート 1080 は"},
		{"remote の待ち受けの重複", `
tunnels:
  t1:
    host: x
    forwards:
      - { type: remote, remote: 8080, local: "localhost:3000" }
      - { type: remote, remote: 8080, local: "localhost:3001" }
`, "リモートの待ち受けポート 8080 が重複しています"},
		{"環境名とトンネル名の衝突", `
tunnels:
  dev: { host: x, forwards: ["15432:db:5432"] }
environments:
  dev: {}
`, `トンネル "dev" は環境名と衝突しています`},
		{"グループ名とトンネル名の衝突", `
tunnels:
  web: { host: x, forwards: ["15432:db:5432"] }
groups:
  web: [web]
`, `グループ "web" はトンネル名と衝突しています`},
		{"host と via の両方", `
hosts:
  b: { host: b }
tunnels:
  t1: { host: x, via: b, forwards: ["15432:db:5432"] }
`, "host か via のどちらか一方を書きます"},
		{"host のないホスト", `
hosts:
  b: { user: u }
`, "host がありません"},
		{"不正な type", `
tunnels:
  t1: { type: k8s, host: x, forwards: ["15432:db:5432"] }
`, `type は ssh だけです（ecs / ssm は廃止しました）: "k8s"`},
		{"type: ecs は廃止", `
tunnels:
  t1: { type: ecs, host: x, forwards: ["15432:db:5432"] }
`, `type は ssh だけです（ecs / ssm は廃止しました）: "ecs"`},
		{"type: ssm は廃止", `
tunnels:
  t1: { type: ssm, host: x, forwards: ["15432:db:5432"] }
`, `type は ssh だけです（ecs / ssm は廃止しました）: "ssm"`},
		{"不正な keepalive", `
defaults:
  keepalive: 500ms
`, "keepalive は 30s のような 1 秒以上の時間で書きます"},
		{"存在しないグループのメンバー", `
groups:
  g: [x]
`, `グループのメンバー "x" が見つかりません`},
		{"hosts の host が - 始まり", `
hosts:
  h: { host: "-oProxyCommand=id" }
`, `host は - で始められません: "-oProxyCommand=id"`},
		{"hosts の user が - 始まり", `
hosts:
  h: { host: h, user: "-oProxyCommand=id" }
`, `user は - で始められません: "-oProxyCommand=id"`},
		{"トンネルの host が - 始まり", `
tunnels:
  t1: { host: "-oProxyCommand=id", forwards: ["15432:db:5432"] }
`, `host は - で始められません: "-oProxyCommand=id"`},
		{"名前にドット", `
environments:
  a.b: {}
`, "名前に . は使えません"},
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
