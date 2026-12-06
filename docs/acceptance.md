# hashigo 手動の受け入れ手順

単体テスト、偽バイナリの結合テスト、Docker E2E では確かめられない、実機の Linux（WSL を含む）・Windows・macOS・AWS での動きを確かめる手順です。各項目の「結果」に日付と OK / NG を書きます。NG のときは、[設計書](superpowers/specs/2026-10-23-hashigo-design.md) の 12 章「結果による変更」に従って設計とコードを直します。

## 0. 準備

- 3段以上の踏み台を経由して届く接続先と、そこからログインできる DB
- WSL2 と、その中の Linux 版 `ssh`。5章の確認には、Windows の OpenSSH（`ssh.exe`）と `hashigo.exe`
- ECS Exec が有効な ECS サービス、`aws` と `session-manager-plugin`、SSO のプロファイル。あれば AssumeRole＋MFA のプロファイル
- 設定ファイルは `~/.config/hashigo/config.yaml`（WSL では Linux 側）に置く。5章では Windows 側の `%USERPROFILE%\.config\hashigo\config.yaml` にも置く（WSL と Windows で共有はされない）。実在のホスト名を書いた設定はリポジトリに commit しない
- 最初に `hashigo doctor` を実行し、✗ が無いことを確かめる

## 1. MVP の受け入れ（WSL で Linux 版の hashigo）

2026-10-23 時点で未実施。

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 1-1 | 2段のトンネルを `hashigo up <対象>` で起動し、DB クライアントでローカルポートに接続する | DB にログインできる | |
| 1-2 | 3段以上の `via` のトンネルで同じことをする（未確認事項 #6） | ログインできる。できなければ `ProxyCommand` 方式を検討する | |
| 1-3 | `up` を Ctrl-C で止め、`pgrep -a ssh` を実行する | hashigo が起動した `ssh` が残っていない | |
| 1-4 | `hashigo cmd <対象>` の出力をそのまま端末で実行する | `up` と同じように転送が張れる | |
| 1-5 | WSL を NAT モード（`.wslconfig` の `networkingMode` を外す）にして `up` し、Windows 側のブラウザや DB クライアントから `127.0.0.1:<ポート>` に接続する | `localhostForwarding`（既定で有効）により、Windows 側からも届く | |

## 2. 再接続とヘルスチェック

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 2-1 | `up` 中に、途中の踏み台の sshd を再起動するか、Wi-Fi を一度切る | `[id] 終了しました` → `[id] 1s 後に再接続します` → 2s、4s … と間隔が延び、つながると `[id] 接続を確認しました` が出る | |
| 2-2 | 2-1 のあと 60 秒以上つながった状態で、もう一度切る | 再接続の待ちが 1s から始まる | |
| 2-3 | 転送先のサービス（DB など）だけを止める | `ssh` は動き続け、ローカルポートの接続確認が通る間は up のまま。ローカルポートが閉じると `unhealthy` と表示されるが、プロセスは kill されない | |

## 3. status

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 3-1 | 別の端末で `hashigo status` を実行する | 起動中のトンネルが `up`、起動していないものが `停止`。全部 up なら終了コード 0、それ以外は 1 | |
| 3-2 | 2-1 の再接続待ちの間に `status` を実行する | `backoff (次回 Ns 後)` と再接続の回数、最終エラーが出る | |
| 3-3 | hashigo とは別のプロセスでローカルポートを使い、`status` を実行する | `hashigo 外のプロセスが使用中` と出る | |
| 3-4 | 端末で実行したときと、`NO_COLOR=1 hashigo status`、`hashigo status \| cat` を比べる | 端末では環境名が色付きで、protected の環境は赤の太字。後の2つは色が付かない | |
| 3-5 | `up` を `kill -9` で止めてから `status` を実行する | 残った状態ファイルが残骸として削除され、`停止` と表示される | |

## 4. ssh_config / aws_config の切り替え

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 4-1 | `ssh_config` にパスを書いて `hashigo cmd` と `up` を実行する | `cmd` に `-F <パス>` が出て、`up` がつながる | |
| 4-2 | `aws_config` にパスを書いて ECS トンネルを `up` する | `AWS_CONFIG_FILE=<パス>` のプロファイルで接続できる | |
| 4-3 | `ssh_config: windows`、`aws_config: wsl` を書いて `validate` する（全 OS） | 「windows / wsl は廃止しました。auto かパスで指定してください」のエラーになる。`wsl:` セクションを書いた場合も、未知のキーとしてエラーになる | |
| 4-4 | `hashigo doctor` を実行する | 「ssh / aws の config」に、実際に読むパスが出る。「鍵ファイル（IdentityFile）」に実在する鍵が出る | |

## 5. WSL から hashigo.exe

Windows 側の鍵や AWS の SSO キャッシュを使うときの手順です。WSL の端末で、interop 経由で `hashigo.exe` を直接実行します。

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 5-1 | WSL の端末で `hashigo.exe doctor` を実行する | 動く。Windows 側の `ssh.exe` と、Windows 側の鍵・config が使われる | |
| 5-2 | `hashigo.exe up <対象>` を実行し、WSL と Windows の両方から `127.0.0.1:<ポート>` に接続する | どちらからも接続できる | |
| 5-3 | `up` を Ctrl+C で止め、PowerShell で `Get-CimInstance Win32_Process -Filter "Name='ssh.exe'"` を実行する | `hashigo.exe` と子プロセスの `ssh.exe` がすべて止まっている | |
| 5-4 | WSL の `hashigo status` と `hashigo.exe status` を、`hashigo.exe up` の最中に実行する | 状態ファイルは OS ごとなので、WSL の `hashigo status` には出ず、`hashigo.exe status` にだけ出る | |

## 6. ECS（SSM）

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 6-1 | `hashigo cmd <ECS トンネル>` を実行する | `<task-id>` / `<runtime-id>` のプレースホルダーと、それを解決する list-tasks / describe-tasks のコマンドが出る | |
| 6-2 | `hashigo up <ECS トンネル>` を実行し、宛先に接続する | 接続できる | |
| 6-3 | forward を2本にして起動し、片方だけを 20 分以上使わずに置く | アイドルタイムアウトで切れた方だけが張り直され、もう片方は止まらない | |
| 6-4 | `up` 中にサービスを強制デプロイしてタスクを入れ替える（未確認事項 #5） | 新しいタスクに張り直される。デプロイ中は `準備に失敗しました: RUNNING のタスクがありません` のあと再接続を待つ | |
| 6-5 | SSO のセッションが切れた状態で `up` 中の再接続を起こす | `failed: AWS の認証が切れています。<aws> sso login --profile <名前> を…` で止まり、再接続を繰り返さない | |
| 6-6 | AssumeRole＋MFA のプロファイルで `up` する | 起動前に一度だけ MFA コードを聞かれ、入力すると起動する。`doctor` では「要認証（MFA）」と出る。起動後 1 時間ほど経って再接続が起きると、無限に再試行せず「MFA の認証が切れました。hashigo up をもう一度実行して…」で終了する | |

## 7. Windows ネイティブ

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 7-1 | PowerShell で `hashigo up`、`status`、`doctor` を実行する | 動く。`status` の色が出る | |
| 7-2 | `up` を Ctrl-C で止める | `ssh.exe` が残らない | |
| 7-3 | タスクマネージャーで `hashigo.exe` を強制終了する | Job Object により、`ssh.exe`（ProxyJump の子も含む）が残らない | |
| 7-4 | `%LOCALAPPDATA%\hashigo\run\` を見る | `up` 中は `<pid>.json` があり、終了すると消える | |
| 7-5 | `ssh_config: windows` を書いて `validate` する | 「windows / wsl は廃止しました。auto かパスで指定してください」のエラーになる | |

## 8. macOS

| # | 手順 | 合格の条件 | 結果 |
|---|---|---|---|
| 8-1 | `hashigo up`、`status`、`doctor` を実行する | 動く。状態ファイルは `~/.local/state/hashigo/run/` | |
| 8-2 | `up` を `kill -9` で止めてから `status` を実行する | 残骸と判定されて削除される（`sysctl kern.proc.pid` で起動時刻を比べる） | |
