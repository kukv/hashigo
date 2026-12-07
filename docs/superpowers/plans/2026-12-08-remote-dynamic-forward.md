# リモートフォワード（-R）とダイナミックフォワード（-D）実装計画

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** forwards の詳細記法に `type: local | remote | dynamic` を足し、SSH トンネルで `-R` と `-D` を張れるようにする。

**Architecture:** `config.Forward` に種類を持たせ、待ち受け（Bind/Port）と宛先（DestHost/DestPort）の向きで表す。SSH ドライバは種類ごとに `-L` / `-R` / `-D` を組み立て、手元で待ち受けるもの（local と dynamic）だけを `ProcessSpec.Ports` に、remote は新しい `ProcessSpec.Remote` に入れる。ポートの確認（validate・起動前チェック・doctor・ヘルスチェック・status）は `Ports` / 手元で待ち受けるものだけを見る。

**Tech Stack:** Go、gopkg.in/yaml（既存）、`make test` / `make lint`

**Spec:** `docs/superpowers/specs/2026-12-08-remote-dynamic-forward-design.md`

## Global Constraints

- キー名は `local` = 手元側、`remote` = サーバー側で、`type` によらず固定する
- `type` 省略時は `local`。短縮記法の文字列は `-L` 専用のまま
- 手元の待ち受けアドレスの既定は `127.0.0.1`。`remote` の待ち受けアドレスを省略したら `-R` にアドレスを付けない
- `dynamic` に `remote` を書いたら validate エラー。`type` の未知の値も validate エラー
- `remote` の待ち受けポート 0 は対象外（今の `parsePort` が 1〜65535 以外を弾くので追加の対応は不要）
- エラーメッセージ・コメント・ドキュメントは既存に合わせた日本語（README.md は英語）
- 変更した行はすべてこの計画に辿れること（隣接コードの整形・リファクタはしない）

## Review Focus

1. 既存の設定（短縮記法・`{local, remote}`）の挙動が1ビットも変わらないこと → Task 1 の既存テストを残し、`type` 省略時が local になるテスト
2. `remote` だけのトンネルが `status` で `unhealthy` にならず、up のとき `up` と出ること → Task 4 のテスト
3. `remote` の待ち受けポートが別トンネルの local ポートと同じ番号でも validate エラーにならないこと（手元では衝突しない） → Task 2 のテスト
4. `dynamic` のポートが他トンネルの local ポートと重なれば validate エラーになること → Task 2 のテスト
5. 起動前チェックと doctor が `remote` の待ち受けポートに接続を試さないこと（手元で同じ番号のサーバーが動いていても誤って「使用中」にしない） → Task 4 のテスト

---

### Task 1: config.Forward に種類を持たせて詳細記法を読む

**Files:**
- Modify: `internal/config/forward.go`（型・パース）
- Modify: `internal/config/raw.go:47-78`（`rawForward.UnmarshalYAML`）
- Modify: `internal/config/load.go:171`（空要素の判定 `f.LocalPort == 0` → `f.Port == 0`）
- Modify（フィールド名の追従のみ）: `internal/config/validate.go`、`internal/driver/ssh/ssh.go`、`internal/doctor/checks.go`、`internal/cli/build.go`、`internal/cli/up.go`、`internal/cli/status.go`、各 `_test.go`
- Test: `internal/config/forward_test.go`、`internal/config/load_test.go`

**Interfaces:**
- Produces:
  ```go
  type ForwardType string
  const (
      ForwardLocal   ForwardType = "local"
      ForwardRemote  ForwardType = "remote"
      ForwardDynamic ForwardType = "dynamic"
  )
  type Forward struct {
      Type     ForwardType // パーサーが必ず埋める
      Bind     string      // 待ち受けアドレス。remote ではサーバー側で、省略なら ""
      Port     int         // 待ち受けポート
      DestHost string      // 宛先。dynamic では ""
      DestPort int         // 宛先。dynamic では 0
  }
  func (f Forward) LocalAddr() string        // 既存。Bind:Port を返す（名前はそのまま）
  func (f Forward) ListensLocally() bool     // Type != ForwardRemote
  func ParseForward(s string) (Forward, error)                         // 既存。Type=ForwardLocal を埋める
  func parseDetailedForward(typ, local, remote string) (Forward, error) // typ "" は local
  ```
  旧フィールドとの対応: `LocalPort → Port`、`RemoteHost → DestHost`、`RemotePort → DestPort`（local では意味が変わらない）。

- [ ] **Step 1: 失敗するテストを書く**（`forward_test.go`）

  既存の `TestParseForward` / `TestParseDetailedForward` / `TestLocalAddr` は新しいフィールド名・引数（`typ` に `""`）に直し、期待値に `Type: ForwardLocal` を足す。追加するケース:

  ```go
  func TestParseDetailedForwardTypes(t *testing.T) {
      cases := []struct{ typ, local, remote string; want Forward }{
          {"local", "15432", "db:5432", Forward{ForwardLocal, "127.0.0.1", 15432, "db", 5432}},
          {"remote", "localhost:3000", "8080", Forward{ForwardRemote, "", 8080, "localhost", 3000}},
          {"remote", "localhost:3000", "0.0.0.0:8080", Forward{ForwardRemote, "0.0.0.0", 8080, "localhost", 3000}},
          {"dynamic", "1080", "", Forward{ForwardDynamic, "127.0.0.1", 1080, "", 0}},
          {"dynamic", "0.0.0.0:1080", "", Forward{ForwardDynamic, "0.0.0.0", 1080, "", 0}},
      }
      // 各ケースで got == want、err == nil
      // エラーになる入力（err != nil と、メッセージに含む語）:
      //   ("dynamic", "1080", "db:1")          → "remote"   （dynamic に remote は書けない）
      //   ("remote", "3000", "8080")           → "local"    （remote の local は host:port 必須）
      //   ("remote", "localhost:3000", "")     → "remote"
      //   ("socks", "1080", "")                → "type"
      //   ("dynamic", "", "")                  → "local"
  }
  ```

  `load_test.go` に、YAML から読めることのテストを1つ足す（既存のヘルパーで読み込む）:

  ```yaml
  tunnels:
    t1:
      host: x
      forwards:
        - 15432:db:5432
        - { type: remote, remote: 8080, local: "localhost:3000" }
        - { type: dynamic, local: 1080 }
  ```
  期待: `t1.Forwards` の `Type` が順に `local, remote, dynamic`、問題（problems）は0件。`{ type: 1 }` のようなキーの種類違いはここでは扱わない。

- [ ] **Step 2: 失敗を確かめる**

  Run: `go test ./internal/config/ -run 'Forward|Load'`
  Expected: コンパイルエラー（`ForwardLocal` 未定義など）

- [ ] **Step 3: 実装する**
  - `parseDetailedForward` は `typ` で分岐する。待ち受け側の「`port` か `addr:port`」の解釈は今の `local` の処理を関数に切り出して3種類で使い回す（remote のときだけ既定アドレスを `""` にする）。宛先の `host:port` の解釈も今の `remote` の処理を使い回す。
  - `rawForward.UnmarshalYAML` は `type` キーを受け、`fmt.Sprint(val)` で文字列にして渡す。エラーメッセージ `forwards は文字列か {local, remote} で書きます` は `{type, local, remote}` に直す。
  - 他パッケージはフィールド名の追従だけ（挙動は Task 2〜4 で変える）。

- [ ] **Step 4: 通ることを確かめる**

  Run: `go test ./... && go vet ./...`
  Expected: PASS

- [ ] **Step 5: コミット**

  ```bash
  git commit -am "feat(config): forwards の詳細記法に type: remote | dynamic を足す"
  ```

### Task 2: validate のポート重複チェックを種類に合わせる

**Files:**
- Modify: `internal/config/validate.go:137-148`（`ports()`）
- Test: `internal/config/validate_test.go`

**Interfaces:**
- Consumes: `Forward.ListensLocally()`、`Forward.Type`、`Forward.Bind`、`Forward.Port`（Task 1）

- [ ] **Step 1: 失敗するテストを書く**（`TestValidate` の表に足す）
  - 「dynamic とポートの重複」: t1 `["1080:db:5432"]`、t2 `[{ type: dynamic, local: 1080 }]` → `"ローカルポート 1080 は"`
  - 「remote の待ち受けの重複」: t1 に `{ type: remote, remote: 8080, local: "localhost:3000" }` を2つ → `"リモートの待ち受けポート 8080 が重複しています"`

  `TestValidateOK` に足す:
  - t1 `["8080:db:80"]`、t2 `[{ type: remote, remote: 8080, local: "localhost:3000" }]` → エラーなし（手元では衝突しない）
  - 別トンネル同士で remote の 8080 → エラーなし（サーバー側の話なので確かめない）

- [ ] **Step 2: 失敗を確かめる**

  Run: `go test ./internal/config/ -run Validate`
  Expected: FAIL（remote が local の重複チェックに混ざる／remote の重複が検出されない）

- [ ] **Step 3: 実装する** — `ports()` は `ListensLocally()` のものだけを今の環境横断チェックに入れる。remote はトンネルごとの map（キーは `Port`）で重複を見て、`t.Src.child("forwards")` に `リモートの待ち受けポート %d が重複しています` を出す。

- [ ] **Step 4: 通ることを確かめる**

  Run: `go test ./internal/config/`
  Expected: PASS

- [ ] **Step 5: コミット** — `feat(config): remote の待ち受けをローカルポートの重複チェックから外す`

### Task 3: SSH ドライバで -R / -D を組み立てる

**Files:**
- Modify: `internal/driver/driver.go`（`ProcessSpec` にフィールド追加）
- Modify: `internal/driver/ssh/ssh.go`（`args()`、`Preview()`）
- Test: `internal/driver/ssh/ssh_test.go`

**Interfaces:**
- Consumes: `config.Forward`（Task 1）
- Produces: `driver.ProcessSpec.Remote []driver.Listen` — サーバー側で待ち受ける remote フォワード。接続の確認はしない（表示用）。`Addr` は省略時 `""`。

- [ ] **Step 1: 失敗するテストを書く**

  ```go
  func TestArgsRemoteAndDynamic(t *testing.T) {
      d := New(Options{Tunnel: "t", Bin: "ssh", Route: config.Route{Dest: "h"}, Keepalive: 30 * time.Second,
          Forwards: []config.Forward{
              {Type: config.ForwardLocal, Bind: "127.0.0.1", Port: 15432, DestHost: "db", DestPort: 5432},
              {Type: config.ForwardRemote, Bind: "", Port: 8080, DestHost: "localhost", DestPort: 3000},
              {Type: config.ForwardRemote, Bind: "0.0.0.0", Port: 8081, DestHost: "::1", DestPort: 3001},
              {Type: config.ForwardDynamic, Bind: "127.0.0.1", Port: 1080},
          }})
      sp := d.Preview()[0]
      // Args の -L/-R/-D 部分（並びは forwards の順）:
      //   -L 127.0.0.1:15432:db:5432 -R 8080:localhost:3000 -R 0.0.0.0:8081:[::1]:3001 -D 127.0.0.1:1080 -- h
      // sp.Ports  == []driver.Listen{{"127.0.0.1", 15432}, {"127.0.0.1", 1080}}
      // sp.Remote == []driver.Listen{{"", 8080}, {"0.0.0.0", 8081}}
  }
  ```

- [ ] **Step 2: 失敗を確かめる** — Run: `go test ./internal/driver/...` / Expected: FAIL（`Remote` 未定義）

- [ ] **Step 3: 実装する** — `args()` の forwards のループを `Type` で分岐。`-R` は `Bind` が空なら `port:host:port`、あれば `bracket(Bind):port:host:port`。`-D` は `bracket(Bind):port`。`Preview()` は `ListensLocally()` で `Ports` と `Remote` に振り分ける。

- [ ] **Step 4: 通ることを確かめる** — Run: `go test ./internal/driver/...` / Expected: PASS

- [ ] **Step 5: コミット** — `feat(ssh): forwards の種類に合わせて -R と -D を組み立てる`

### Task 4: 起動前チェック・doctor・status を remote に対応させる

**Files:**
- Modify: `internal/state/state.go:29-41`（`Slot` にフィールド追加）
- Modify: `internal/supervisor/supervisor.go:93,257`（`RemotePorts` を埋める）
- Modify: `internal/cli/up.go:137-160`（`checkPorts`）
- Modify: `internal/doctor/checks.go:41-60`（`ports()`）
- Modify: `internal/cli/status.go:72-138`（`statusRows`、`slotState`）
- Test: `internal/cli/status_test.go`、`internal/cli/up_test.go`、`internal/doctor/doctor_test.go`、`internal/supervisor` の既存テストに1ケース

**Interfaces:**
- Consumes: `driver.ProcessSpec.Remote`（Task 3）、`Forward.ListensLocally()`（Task 1）
- Produces: `state.Slot.RemotePorts []string` — JSON タグ `remote_ports,omitempty`。中身は `R:8080` / `R:0.0.0.0:8080` の形の表示用文字列。

表示形式を作る関数は supervisor 側に1つだけ置く（`remoteStrings(ls []driver.Listen) []string`、Addr が空なら `R:<port>`、あれば `R:` + `Listen.String()`）。設定から作る「停止」行の表示（status.go の状態ファイルが無い分岐）も同じ形にする。重複を避けるなら `driver.Listen` に `RemoteString()` メソッドを置き、両方から使う。

- [ ] **Step 1: 失敗するテストを書く**
  - status（`TestStatusRows` と同じ組み立て方で、remote だけのトンネル `rt` と、local+remote のトンネル `mix` を持つ YAML を用意）:
    - `{Tunnel: "rt", Ports: nil, RemotePorts: []string{"R:8080"}, State: state.Up}`、dial は全部 false → `State == "up"`、`Ports == "R:8080"`
    - 同じスロットで `State: state.Backoff`（NextRetryAt なし）→ `"backoff"`
    - `{Tunnel: "mix", Ports: []string{"127.0.0.1:15432"}, RemotePorts: []string{"R:8080"}, State: state.Up}`、15432 が開いている → `"up"`、`Ports == "127.0.0.1:15432,R:8080"`
    - 状態ファイルが無い `rt` → `State == "停止"`、`Ports == "R:8080"`（dial は呼ばれても remote には行かない：dial 関数が `8080` を含むアドレスで呼ばれたら `t.Errorf`）
  - `checkPorts`: remote の 8080 だけを持つトンネルで、手元の `127.0.0.1:8080` を実際に listen しておいても nil を返す
  - doctor `ports()`: 同じ条件で Warn の行が出ない（Dial のスタブが 8080 で true を返しても「衝突なし」）
  - supervisor: remote を含む Driver のスタブで起動し、スロットの `RemotePorts == []string{"R:8080"}`

- [ ] **Step 2: 失敗を確かめる**

  Run: `go test ./internal/cli/ ./internal/doctor/ ./internal/supervisor/`
  Expected: FAIL（`RemotePorts` 未定義）

- [ ] **Step 3: 実装する**
  - `checkPorts` と doctor の `ports()` は `!f.ListensLocally()` を飛ばす。
  - `slotState`: `len(s.Ports) == 0` のときはポートへの接続を見ず、`s.State == state.Up` なら `"up"`、それ以外は今の switch に任せる（`Unhealthy` は来ないが来たら今どおり `"unhealthy"`）。
  - `statusRows`: Ports 列は `s.Ports` の後に `s.RemotePorts` を続けて `,` でつなぐ。状態ファイルが無い分岐は、`ListensLocally()` のものだけ dial し、remote は表示文字列だけ足す。
  - supervisor のヘルスチェックは変更不要（`Ports` が空なら `unreachable` が `""` を返し up になる）。テストで確かめる。

- [ ] **Step 4: 通ることを確かめる**

  Run: `make test && make lint`
  Expected: PASS、lint 指摘なし

- [ ] **Step 5: コミット** — `feat(cli): remote の待ち受けをポートの確認から外し、status に表示する`

### Task 5: ドキュメント

**Files:**
- Modify: `README.md`（設定例の forwards、キー表の下の説明、ロードマップの Extensions 行から `-R` / `-D` を外して現在の行へ）
- Modify: `README.ja.md`（同じ箇所）
- Modify: `docs/acceptance.md`（`-R` / `-D` の確認手順: `ssh -p` 経由で SOCKS を `curl --socks5-hostname 127.0.0.1:1080` で通す、`-R` はサーバー側で `curl localhost:8080`、`status` の表示）
- Modify: `docs/superpowers/specs/2026-10-23-hashigo-design.md`（3.4・4.1・4.3・11 章に、既存の注記と同じ形式 `> 2026-12-08: ...` で新しい設計書へのリンクを添える）

- [ ] **Step 1: 書く** — README の例は設計書「設定」節の YAML から `-R` / `-D` の2行を足す。`GatewayPorts` が必要な旨を1文。
- [ ] **Step 2: 確かめる** — 例の YAML を一時ファイルにして `go run ./cmd/hashigo validate -c <file>` が通ること（`-c` が無ければ既存の `validate` の引数の渡し方に合わせる）。一時ファイルは scratchpad に置く。
- [ ] **Step 3: コミット** — `docs: -R と -D の書き方を README、受け入れ手順、設計書に足す`
