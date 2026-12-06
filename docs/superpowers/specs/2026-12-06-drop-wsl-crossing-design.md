# WSL から Windows バイナリを操作する仕組みの廃止

## 目的と背景

hashigo は WSL 上で動くとき、Windows 側の `ssh.exe` / `aws.exe` を子プロセスとして起動している。Linux のプロセスが Windows 側のプロセスを管理するため、境界をまたぐ後始末が大量に要る。

- パス変換（`wslpath`、`cmd.exe /c echo %USERPROFILE%`、`WSLENV`）
- Windows 側のポートとプロセスの監視・停止（`powershell.exe`、`taskkill.exe`）
- NAT モードの中継（relay、`socat`、`ip route`）
- 組み合わせの設定（`wsl.mode`、`ssh_config` / `aws_config` の `windows` / `wsl`）

これが保守と検証の負担になっているので、WSL を特別扱いするのをやめる。

## 決定事項（利用者と合意済み）

- **WSL 上の `hashigo` は普通の Linux 版として動く。** WSL の判定もしない。
- **Windows 側の鍵や AWS の SSO キャッシュを使いたい人は、Windows 版 `hashigo.exe` を使う。** WSL からは interop で `hashigo.exe up` と直接打てる。WSL 上の `hashigo` が `hashigo.exe` に処理を自動で任せることはしない。
- **破壊的変更は許容する。** 互換レイヤーや移行期間は設けない。

補足: WSL の NAT モードでも `localhostForwarding`（既定で有効）により、Windows 側のアプリは WSL の `127.0.0.1` で待ち受けたポートに届く。したがって Linux 版で動かせば、mirrored / NAT のどちらでも WSL・Windows 双方から使える。

## 検討した案

| 案 | 内容 | 結論 |
|---|---|---|
| 1. Windows 側で完結させる | WSL では `hashigo.exe` に処理を任せる | NAT モードで WSL から届かない。単独では不採用 |
| 2. WSL は普通の Linux | WSL では Linux 版の `ssh` / `aws` だけを使う | 採用 |
| 3. 現状のまま WSL のコードを1パッケージにまとめる | 整理のみ | 依存が減らないので不採用 |

1 + 2 の組み合わせのうち、WSL から `hashigo.exe` に任せる方法は次の2つを比べた。

- (a) 自動で任せる: 打ち方は今と同じ。ただし引数のパス変換、`hashigo.exe` の探索、バージョンの一致、interop をまたぐ Ctrl+C の伝わり方という不確かさが残る
- (b) 任せない: 利用者が `hashigo.exe` を直接打つ。WSL のコードがほぼゼロになる → **採用**

## ゴール

- コードから WSL 固有の処理と、WSL から Windows のコマンドを呼ぶ処理をなくす
- Linux / macOS / Windows ネイティブの挙動は変えない（下の「設定の変更」を除く）

## やらないこと

- AWS CLI の呼び出しを AWS SDK に置き換える（別の課題として後で扱う）
- `ssh` / `aws ssm start-session` / `session-manager-plugin` を子プロセスで起動する方式の変更
- WSL 上の `hashigo` から `hashigo.exe` への自動委譲

## 失敗とみなすもの

- Linux / macOS / Windows ネイティブで、今まで動いていた設定（下の「削除するもの」の値を除く）が動かなくなる
- 削除した設定が、エラーにならず黙って無視される

## 削除するもの

### 設定

- `wsl` セクション（`wsl.mode`）。`raw.go` から外す。`DisallowUnknownField` により未知のフィールドとしてエラーになる（既定のエラー文言のままでよい）。`include` 先での重複検出（`load.go` の `hasWSL`）と、`Config.WSLMode` / `wslSrc`、`validate.go` の `wsl.mode` の検証も消す。この3つ以外に参照はない
- `ssh_config` / `aws_config` の値 `windows` / `wsl`。**Windows ネイティブを含む全 OS で**エラーにする（Windows ネイティブの `windows` は `auto` と同じ意味だったので、削除すれば済む）。エラー文言の例: 「ssh_config: windows / wsl は廃止しました。auto かパスで指定してください」。現行の「Windows ネイティブでは ssh_config: wsl は使えません」の検証は、この検証に置き換える。`auto` とパス指定は残す
- 設定ファイル探索の4番目（WSL のみ: Windows ホームの `.config/hashigo/config.yaml`）

### コード

- `internal/driver/relay`（パッケージごと）
- `internal/platform`:
  - `IsWSL`、`CrossesToWindows`、`WindowsHome`、`NetworkMode`、`ResolveWSLMode`、`wslInterop`、`wslconfigMode`
  - `interop.go` の `DefaultGateway`、`powershell`、`WindowsListeners`、`CleanupWindows`、`procScript`
  - `interop_parse.go` のうち、上の関数だけが使うパーサ（`parseDefaultGateway`、`parseListeners`、`parseWinProcs`、`matchForwardProcs`、`Listener`、`WinProc` など）
  - `configpath.go` の `ToWindowsPath`、`ToWSLPath`、`appendWSLENV`
  - `binary` の Windows 既定インストール先へのフォールバック（`windowsSSH`、`windowsAWS`）
  - `HostsFiles` の WSL 分岐
- `internal/cli`:
  - `build.go` の relay の組み立て、ECS / SSM の relay 拒否、`socat` の探索、`builder.mode`、`describeEnv` の WSL 分岐
  - `up.go` の `warnExposed`、`cleanupWindows`
- `internal/doctor`:
  - 1（実行環境）の WSL 部分。OS の表示は残す
  - 5（socat）、10（LAN への公開）、11（ECS / SSM × relay）
  - 3 の `plugin` の `.exe` 探索と `windowsPlugin`
  - 8 の `localPath` の Windows パス変換（`~` の展開だけ残す）
  - `checker.mode` / `modeErr`
- 上記に対応するテスト

### 引数の変更

`SSHBinary` / `AWSBinary` などから `wslMode` 引数を外す。

## 残るものの挙動

- `ssh` / `aws` の `auto` は、PATH から `ssh` / `aws` を探す（Windows では `LookPath` が `.exe` を見つける）
- `ssh` / `aws` に `ssh` / `ssh.exe` / `aws` / `aws.exe` の名前を書いた場合は PATH から探し、それ以外はパスとして存在を確認する（現状どおり）
- `ssh_config: auto` は `~/.ssh/config` を表示用に返し、`-F` は付けない。パス指定は `-F <パス>`
- `aws_config: auto` は `AWS_CONFIG_FILE` があればそれを、無ければ `~/.aws/config` を表示用に返す。パス指定は `AWS_CONFIG_FILE=<パス>`
- WSL 上で `ssh: ssh.exe` や `/mnt/c/.../ssh.exe` を指定した場合も、検知も拒否もしない（WSL を判定しない方針のため）。`-F` などに Linux のパスがそのまま渡り、正しく動かない可能性がある。README で「WSL で Windows 側の ssh を使いたいなら `hashigo.exe` を使う」と案内して済ませる
- 状態ファイルは各 OS の場所のまま。WSL の `hashigo status` と Windows の `hashigo.exe status` は、互いの `up` を見ない

## 残る外部コマンド

`ssh`、`ssh -G`、`ssh -V`、`aws`（`ecs list-tasks` / `describe-tasks`、`ec2 describe-instances`、`sts get-caller-identity`、`ssm start-session`、`--version`）。

## ドキュメント

- `README.md` / `README.ja.md`: WSL の記述を「WSL では Linux 版として動く。Windows 側の鍵を使いたいなら WSL から `hashigo.exe` を実行する」に書き換える。設定表から `wsl.mode` と `windows` / `wsl` を外す。ロードマップに廃止を記載する
- `docs/acceptance.md`: relay と mirrored の手順を削除し、「WSL で Linux 版」と「WSL から `hashigo.exe`」の2つの確認手順に置き換える。後者では Ctrl+C で子プロセスまで止まることを確認項目にする
- `docs/superpowers/specs/2026-10-23-hashigo-design.md` の WSL 関連の節の冒頭に「本仕様で廃止」と書き、この文書へのリンクを付ける。対象の節は実装者が全文を読んで洗い出す（6.3、6.5 は確実に含まれる）

## 実装者に任せること

- 削除の順序とコミットの分け方
- テストの整理（削除したものに対応するテストを消し、残る挙動のテストが通ることを確認する）
- doctor の項目番号を詰めるかどうか（コメントで「仕様の番号」と書いている箇所と合わせる）。番号は doctor の出力には出ておらず、`docs/acceptance.md` も番号では参照していない
