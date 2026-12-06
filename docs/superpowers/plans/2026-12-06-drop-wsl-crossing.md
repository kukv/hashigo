# WSL から Windows バイナリを操作する仕組みの廃止 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** WSL を特別扱いするコード（WSL 判定、Windows バイナリの操作、relay）を削除し、WSL 上の hashigo を普通の Linux 版として動かす。

**Architecture:** 設定 → CLI / doctor の利用側 → platform の順に削る。各タスクの終わりでビルドとテストが通る状態を保つ。新しい機能は足さない。残る挙動（Linux / macOS / Windows ネイティブ）は変えない。

**Tech Stack:** Go 1.27、cobra、goccy/go-yaml、golangci-lint（`unparam` 有効）、gotestsum

**Spec:** `docs/superpowers/specs/2026-12-06-drop-wsl-crossing-design.md`

## Global Constraints

- 破壊的変更は許容する。互換レイヤーや移行期間は設けない
- WSL の判定（`IsWSL` 相当）をコードに残さない。`WSL_DISTRO_NAME` などの環境変数を見て挙動を変えない
- WSL から Windows のコマンド（`cmd.exe`、`wslpath`、`wslinfo`、`powershell.exe`、`taskkill.exe`）や `ip`、`socat` を呼ぶコードを残さない
- `ssh_config` / `aws_config` の `windows` / `wsl` は全 OS でエラー。文言: `ssh_config: windows / wsl は廃止しました。auto かパスで指定してください`（aws_config も同形）
- `wsl:` セクションは `DisallowUnknownField` の既定エラーに任せる（専用の文言は作らない）
- AWS SDK への置き換えはしない
- `unparam` が有効なので、削除で使われなくなった引数（`ctx`、`bin`、`wslMode`）は外す
- 各タスクの完了条件: `go test ./...` と `golangci-lint run ./...` が通る。最後に `make check` が通る

## Review Focus

1. WSL 上（`WSL_DISTRO_NAME` が設定された環境）で `ssh: auto` → `ssh.exe` ではなく `ssh` を選ぶ（Task 3 の `TestSSHBinary` の「WSL 環境変数があっても ssh」）
2. WSL 上で `hosts` の確認が `/etc/hosts` だけを見る（Task 3 の `TestHostsFiles`）
3. WSL 上で設定ファイル探索が Windows ホームを候補に入れない（Task 3 の `TestFind`）
4. Windows ネイティブで `ssh_config: windows` がエラーになる（Task 1 の `TestValidate`）
5. `include` 先のファイルに `wsl:` がある場合もエラーになる（Task 1 の `TestLoadProblems` 系）

---

### Task 1: 設定から `wsl` と `windows` / `wsl` の値を削除する

**Files:**
- Modify: `internal/config/raw.go`（`rawWSL` と `WSL` フィールドを削除）
- Modify: `internal/config/load.go:18,106-115`（`hasWSL` と `wsl` の読み込みを削除）
- Modify: `internal/config/model.go:95,100`（`WSLMode`、`wslSrc` を削除）
- Modify: `internal/config/validate.go:66-69,86-93`（`wsl.mode` の検証を削除、`ssh_config` / `aws_config` の検証を置き換え）
- Test: `internal/config/validate_test.go`、`internal/config/load_test.go`
- Also commit: `docs/superpowers/specs/2026-12-06-drop-wsl-crossing-design.md`、この計画

**Interfaces:**
- Produces: `config.Config` から `WSLMode` が消える（Task 2 以降の呼び出し側はこれを使わなくなる）

- [ ] **Step 1: テストを書き換える**

`validate_test.go` の `TestValidate` から「Windows ネイティブの ssh_config: wsl」と「不正な wsl.mode」の行を消し、次を足す。

```go
{"ssh_config: windows（Linux）", "defaults:\n  ssh_config: windows\n", "linux", "ssh_config: windows / wsl は廃止しました。auto かパスで指定してください"},
{"ssh_config: windows（Windows ネイティブ）", "defaults:\n  ssh_config: windows\n", "windows", "ssh_config: windows / wsl は廃止しました。auto かパスで指定してください"},
{"aws_config: wsl", "defaults:\n  aws_config: wsl\n", "linux", "aws_config: windows / wsl は廃止しました。auto かパスで指定してください"},
{"環境の ssh_config: wsl", "environments:\n  prod:\n    ssh_config: wsl\n", "linux", "ssh_config: windows / wsl は廃止しました。auto かパスで指定してください"},
```

`validate_test.go:104` の `ssh_config: wsl` を使う既存ケースは、`ssh_config: /x/config` に置き換える（そのケースが見たいのは別の検証のため）。

`load_test.go` は、ルートの YAML から `wsl:` を消し、`cfg.WSLMode` の確認を消す。`TestLoadEnvironments` の `ssh_config: wsl` は `ssh_config: /x/config` にし、確認する値も合わせる。`wsl:` を書いたら未知のフィールドでエラーになることを確かめるケースを、`TestLoadProblems` か専用のテスト `TestLoadRejectsWSL` で足す（メイン、`include` 先の両方）。

- [ ] **Step 2: 失敗することを確かめる**

Run: `go test ./internal/config/...`
Expected: 新しいケースが FAIL（文言が出ない、`wsl:` が通ってしまう）

- [ ] **Step 3: 実装する**

`raw.go` / `load.go` / `model.go` から `wsl` を消す。`validate.go` の `checkSettings` は `goos` によらず、`s.SSHConfig` / `s.AWSConfig` が `windows` か `wsl` なら上の文言でエラーにする。`validator.goos` がこれで使われなくなるなら、ほかの参照を確かめてから外す。

- [ ] **Step 4: 通ることを確かめる**

Run: `go test ./internal/config/... && go build ./... `
Expected: PASS。`go build` は、`cfg.WSLMode` を参照している `internal/cli/build.go` と `internal/doctor/doctor.go` で失敗する。その2か所は暫定で `""` を渡す形にして通す（Task 2 / 3 で消える）

- [ ] **Step 5: lint とコミット**

Run: `golangci-lint run ./...`

```bash
git add docs/superpowers internal/config internal/cli internal/doctor
git commit -m "feat(config)!: wsl セクションと ssh_config / aws_config の windows / wsl を廃止する"
```

---

### Task 2: relay、Windows 側の監視と後始末、関連する doctor の項目を削除する

**Files:**
- Delete: `internal/driver/relay/`（パッケージごと）
- Modify: `internal/cli/build.go`（relay の組み立て、ECS / SSM の relay 拒否、`builder.socat`、`builder.mode`、`describeEnv` を削除）
- Modify: `internal/cli/up.go`（`warnExposed`、`cleanupWindows` と呼び出しを削除）
- Modify: `internal/cli/cmd.go:31`（`describeEnv` の代わりに `a.d.Host.GOOS` を出す）
- Modify: `internal/doctor/doctor.go`（項目 5 / 10 / 11 を外し、残りを 1〜8 に振り直す。`checker.mode` / `modeErr` を削除）
- Modify: `internal/doctor/checks.go`（`socat`、`ecsRelay`、`platform` の WSL 部分を削除）
- Modify: `internal/doctor/checks_more.go`（`lanExposure` を削除）
- Modify: `internal/platform/interop.go`、`internal/platform/interop_parse.go`（`DefaultGateway`、`powershell`、`WindowsListeners`、`CleanupWindows`、`procScript`、`Listener`、`WinProc`、`parseDefaultGateway`、`parseListeners`、`parseWinProcs`、`matchForwardProcs`、`procUsesPort` を削除。`lines` は `HostsHas` が使っていなければ削除。`HostsHas`、`HostsFile`、`HostsFiles` は残す）
- Test: `internal/cli/cli_test.go`、`internal/cli/up_test.go`、`internal/doctor/*_test.go`、`internal/platform/interop_test.go`

**Interfaces:**
- Consumes: Task 1 の `config.Config`（`WSLMode` なし）
- Produces:
  - `func (a *app) buildUnits(ctx context.Context, cfg *config.Config, tunnels []*config.Tunnel) ([]builtUnit, error)`（mode の戻り値を外す。`ctx` は `SSHConfigFor` / `AWSConfigFor` がまだ使うので残し、Task 3 で外す）
  - doctor の項目は次の8つ、この順: `実行環境`、`ssh`、`aws と session-manager-plugin`、`AWS の認証`、`ローカルポートの衝突`、`ssh / aws の config`、`鍵ファイル（IdentityFile）`、`hosts の設定漏れ`

- [ ] **Step 1: テストを書き換える**

- 削除: `TestCmdRelay`、`TestCmdRelayErrors`、`TestWarnExposed`、`TestWarnExposedSkipsWhenNoWindowsBinary`、`TestCleanupWindowsAfterUp`、`TestLANExposure`、`TestWSLRelayWithECS`、`interop_test.go` の削除対象パーサのテスト
- `TestAllElevenItems` を `TestAllItems` に改名し、`want` を上の8項目にする
- `TestCmdCmd` などで `# 実行環境:` の行を見ているなら、期待値を GOOS だけ（例: `# 実行環境: linux`）にする

- [ ] **Step 2: 失敗することを確かめる**

Run: `go test ./internal/doctor/... ./internal/cli/...`
Expected: `TestAllItems` が「項目の数 = 11」で FAIL

- [ ] **Step 3: 実装する**

上の Files のとおりに削除する。doctor の `platform()` は `OS: <GOOS>` の1行だけにする（タイトル `実行環境` は残す）。コメントの番号（`// 1.` など）も振り直す。この時点では `SSHBinary` / `AWSBinary` に `wslMode` として `""` を渡す（Task 3 で引数ごと消える）。

- [ ] **Step 4: 通ることを確かめる**

Run: `go test ./... && golangci-lint run ./...`
Expected: PASS、lint の指摘なし

- [ ] **Step 5: コミット**

```bash
git add -A internal
git commit -m "feat!: WSL の relay モードと Windows 側の監視・後始末を廃止する"
```

---

### Task 3: platform から WSL の判定とパス変換を削除する

**Files:**
- Modify: `internal/platform/host.go`（`IsWSL`、`CrossesToWindows`、`WindowsHome`、`winHome`、`NetworkMode`、`ResolveWSLMode`、`wslInterop`、`wslconfigMode`、`windowsSSH`、`windowsAWS`、`SSHConfigPath` を削除。`binary` から WSL 分岐と既定インストール先のフォールバックを削除）
- Modify: `internal/platform/configpath.go`（`ToWindowsPath`、`ToWSLPath`、`appendWSLENV` を削除。`SSHConfigFor` / `AWSConfigFor` を `auto` とパスだけにする）
- Modify: `internal/platform/interop.go`（`HostsFiles` の WSL 分岐を削除）
- Modify: `internal/config/search.go`（Windows ホームの候補を削除）
- Modify: `internal/cli/build.go`、`internal/cli/root.go`、`internal/cli/*.go`（新しいシグネチャに合わせる）
- Modify: `internal/doctor/checks.go`（`plugin` の `.exe` 探索と `windowsPlugin` を削除）、`internal/doctor/checks_more.go`（`localPath` を `~` の展開だけにし、`isWindowsAbs` を削除）
- Modify: `.golangci.yml` のコメント「platform は OS と WSL の差分を引き受ける」→「OS の差分を引き受ける」、`internal/platform/host.go` のパッケージコメントも同様
- Test: `internal/platform/host_test.go`、`internal/platform/configpath_test.go`、`internal/platform/interop_test.go`、`internal/config/search_test.go`、`internal/cli/cli_test.go`、`internal/doctor/*_test.go`

**Interfaces:**
- Consumes: Task 2 の `buildUnits`
- Produces（すべて `*platform.Host` のメソッド）:
  - `SSHBinary(setting string) (string, error)`
  - `AWSBinary(setting string) (string, error)`
  - `SSHConfigFor(setting string) (arg, display string, err error)`: `""` / `auto` → `("", ~/.ssh/config, nil)`、パス → `(パス, パス, nil)`
  - `AWSConfigFor(setting string) (env []string, display string, err error)`: `""` / `auto` → `(nil, $AWS_CONFIG_FILE か ~/.aws/config, nil)`、パス → `(["AWS_CONFIG_FILE=<パス>"], パス, nil)`
  - `func (a *app) buildUnits(cfg *config.Config, tunnels []*config.Tunnel) ([]builtUnit, error)`（`ctx` を外す）
  - `config.Find(explicit string, h *platform.Host) (string, error)`（`ctx` を外す）
  - `func (a *app) load() (*config.Config, string, error)`（`ctx` が不要になれば外す）

- [ ] **Step 1: テストを書き換える**

`host_test.go` の `TestSSHBinary` は `mode` 列を消し、次の行にする。

```go
{name: "auto", paths: paths, setting: "auto", want: "/usr/bin/ssh"},
{name: "WSL 環境変数があっても ssh", env: wslEnv, paths: paths, setting: "auto", want: "/usr/bin/ssh"},
{name: "ssh.exe の名前指定", paths: paths, setting: "ssh.exe", want: "/mnt/c/WINDOWS/System32/OpenSSH/ssh.exe"},
{name: "パスの指定", files: map[string]string{"/opt/ssh": ""}, setting: "/opt/ssh", want: "/opt/ssh"},
{name: "存在しないパス", setting: "/nope/ssh", wantErr: true},
{name: "見つからない", setting: "auto", wantErr: true},
```

`TestAWSBinary` も同様にする。`TestSSHConfigPath`、`IsWSL` / `NetworkMode` / `ResolveWSLMode` / `WindowsHome` のテストは削除する。

`configpath_test.go` は WSL のケースを消し、`auto` とパスのケースだけにする（`AWS_CONFIG_FILE` がある場合の `auto` も残す）。

`interop_test.go` の `TestHostsFiles` は、`WSL_DISTRO_NAME` があっても `[{Path: "/etc/hosts"}]` の1件になることを確かめる形にする。

`search_test.go` の `TestFind` は「WSL の Windows ホーム」の行を消し、代わりに「WSL 環境変数があっても Windows ホームは探さない」行（`env: wsl`、`exists: [win]`、エラーになり、エラー文に `win` を含まない）を足す。`mapRunner` / `wslpath` の偽物は不要になれば消す。

`TestCmdSSMOnWSLUsesAWSExe`、`TestIdentityFilesWindowsSide` は削除する。

- [ ] **Step 2: 失敗することを確かめる**

Run: `go test ./internal/platform/... ./internal/config/...`
Expected: コンパイルエラー（シグネチャ不一致）または新しいケースが FAIL

- [ ] **Step 3: 実装する**

上の Files のとおりに削除し、シグネチャを変える。`binary(kind, setting string)` の挙動: `""` / `auto` → `LookPath(kind)`。`kind` か `kind+".exe"` → `LookPath(setting)`。それ以外 → `Stat` で存在を確認してそのまま返す。エラー文言は現行のまま（`%s が見つかりません`、`%s に指定したファイルがありません: %s`）。`unparam` の指摘に従い、呼び出し側の `ctx` を連鎖的に外す。

- [ ] **Step 4: 残骸がないことを確かめる**

Run: `grep -rnE 'IsWSL|CrossesToWindows|WindowsHome|wslpath|wslinfo|powershell|taskkill|socat|WSLENV|relay' internal cmd`
Expected: 出力なし（`internal/doctor` の hosts のラベル `Windows` など、Windows ネイティブ用のものは対象外）

- [ ] **Step 5: 通ることを確かめる**

Run: `make check`
Expected: tidy-check、lint、fmt-check、test がすべて通る

Run: `make release-check` のうちクロスコンパイル3行（`GOOS=windows ...`、`GOOS=darwin ...`、`GOOS=linux ...`）
Expected: すべて成功

- [ ] **Step 6: コミット**

```bash
git add -A internal .golangci.yml
git commit -m "refactor(platform)!: WSL の判定とパス変換を削除する"
```

---

### Task 4: ドキュメントを更新する

**Files:**
- Modify: `README.md`、`README.ja.md`
- Modify: `docs/acceptance.md`
- Modify: `docs/superpowers/specs/2026-10-23-hashigo-design.md`

- [ ] **Step 1: README を書き換える（日英とも）**

- 冒頭の「WSL では Windows の `ssh.exe` を使う」を、「WSL では Linux 版として動く。Windows 側の鍵や AWS の SSO キャッシュを使いたいなら、WSL から `hashigo.exe` を実行する」に置き換える
- 必要なもの: `ssh.exe` / `aws.exe` / mirrored / `socat` / `wsl.mode` の記述を消し、上と同じ案内にする
- 設定ファイル探索の4番目（Windows ホーム）を消す
- 設定表から `wsl.mode` の行を消し、`ssh` を `auto` / 名前 / パス、`ssh_config` / `aws_config` を `auto` / パスにする
- ECS / SSM の「relay モードでは使えない」の文を消す
- `up` の「WSL では Windows 側に残った `ssh.exe` / `aws.exe` も片付けます」を消す
- `doctor` の説明から WSL のネットワークモード、socat、relay の LAN 公開を消す
- ロードマップに「WSL 対応の簡素化（relay と Windows バイナリの操作を廃止）」を足す
- WSL の `hashigo status` と `hashigo.exe status` は互いの `up` を見ないことを一文で書く

- [ ] **Step 2: acceptance.md を書き換える**

- relay（5章）と mirrored 前提の手順、`wsl.mode` / `ssh_config: windows` の手順を削除する
- 「WSL で Linux 版の hashigo」と「WSL から `hashigo.exe`」の2つの確認手順を足す。後者には「Ctrl+C で `hashigo.exe` と子プロセスの `ssh.exe` がすべて止まる」を確認項目として入れる

- [ ] **Step 3: 旧設計書に廃止の注記を入れる**

`2026-10-23-hashigo-design.md` を通読して WSL 関連の節（6.3、6.5 を含む）を洗い出し、各節の冒頭に `> 2026-12-06: この節は [WSL から Windows バイナリを操作する仕組みの廃止](2026-12-06-drop-wsl-crossing-design.md) で廃止した。` を入れる。

- [ ] **Step 4: 残骸がないことを確かめる**

Run: `grep -nE 'relay|mirrored|socat|wsl\.mode|ssh_config: windows|aws\.exe' README.md README.ja.md docs/acceptance.md`
Expected: ロードマップの廃止の記載以外は出力なし

- [ ] **Step 5: コミット**

```bash
git add README.md README.ja.md docs
git commit -m "docs: WSL 対応の簡素化に合わせて README と受け入れ手順を更新する"
```
