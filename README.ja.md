# hashigo

<p align="center"><img src="docs/assets/hashigo_2.png" width="420" alt="hashigo"></p>

[English](README.md)

YAML に定義したポートフォワードを、多段の SSH 踏み台を経由して、まとめて起動・停止・監視する CLI です。

hashigo（梯子）は、踏み台を一段ずつ登る作業を代わりに行います。SSH 自体は実装していません。手元の `ssh` を子プロセスとして起動し、`-J` と `-L` を組み立てて渡すだけです。そのため、`~/.ssh/config`、`ProxyJump`、`ssh-agent`、鍵はそのまま使えます。WSL では Linux 版として動きます。Windows 側の鍵を使いたいときは、WSL から `hashigo.exe` を実行してください。

> **状態: 安定化。** 再接続、ヘルスチェック、`status`、`doctor`、Windows ネイティブに対応しています。実機での確認の手順は [docs/acceptance.md](docs/acceptance.md) にあります。

## 必要なもの

- OpenSSH: `ssh`（Windows では Windows 版 OpenSSH の `ssh.exe`）
- 対話なしで使える鍵（ssh-agent か、パスフレーズのない鍵）。hashigo は `ssh` を `BatchMode=yes` で動かすため、パスフレーズやホスト鍵の確認には答えられません。最初に一度、`ssh <host>` を手で実行してホスト鍵を登録しておいてください。
- WSL では hashigo は Linux 版として動き、Linux の `ssh` を使います。Windows 側の鍵を使いたいときは、WSL から interop で `hashigo.exe`（`hashigo.exe up <対象>`）を実行します。Linux 版の `hashigo` が `hashigo.exe` に処理を任せることはありません。NAT ネットワークでも、WSL の `localhostForwarding`（既定で有効）により、Windows のアプリは Linux 版が `127.0.0.1` で待ち受けるポートに届きます。

## インストール

### mise

[mise](https://mise.jdx.dev/) で、GitHub Releases の配布バイナリを入れられます。

    mise use -g github:kukv/hashigo@latest

### 手動でダウンロード

[リリースページ](https://github.com/kukv/hashigo/releases) から自分の環境のアーカイブを取得して展開し、`hashigo` を `PATH` の通った場所に置きます。

    tar xzf hashigo_<version>_linux_amd64.tar.gz
    install -m 0755 hashigo ~/.local/bin/

Windows では zip を展開し、`hashigo.exe` を `PATH` の通ったディレクトリに置きます。

アーカイブと一緒に `checksums.txt` も公開しています。

    sha256sum -c checksums.txt --ignore-missing

### go install

    go install github.com/kukv/hashigo/cmd/hashigo@latest

### ソースからビルド

    git clone https://github.com/kukv/hashigo.git
    cd hashigo
    make build   # bin/hashigo

### シェル補完

`hashigo completion <shell>` が補完スクリプトを出力します。サブコマンドとフラグに加えて、`up` / `cmd` / `down` / `logs` / `status` / `doctor` の対象（`環境.名前`、環境名、グループ名、トップレベルのトンネル名）を設定ファイルから補完します。`--config` を指定していればそのファイルを読みます。設定ファイルが読めないときは、対象の候補を出しません。

    # bash（bash-completion が必要）
    echo 'source <(hashigo completion bash)' >> ~/.bashrc
    # zsh（compinit を有効にしておく）
    echo 'source <(hashigo completion zsh)' >> ~/.zshrc
    # fish
    hashigo completion fish > ~/.config/fish/completions/hashigo.fish
    # PowerShell
    Add-Content $PROFILE 'hashigo completion powershell | Out-String | Invoke-Expression'

## 設定ファイル

次の順に探し、最初に見つかったファイルを使います。

1. `--config <path>`
2. カレントディレクトリの `hashigo.yaml`
3. `$XDG_CONFIG_HOME/hashigo/config.yaml`（未設定なら `~/.config/hashigo/config.yaml`。Windows では `%USERPROFILE%\.config\hashigo\config.yaml`）

`language`（`en` か `ja`）で表示言語を決めます。メインの設定ファイルの一番上の階層にだけ書けます（include されたファイルには書けません）。省略すると `LC_ALL`、`LC_MESSAGES`、`LANG` の順に最初に設定されているものを使い、どれも無ければ OS の言語設定（macOS / Windows）を使い、それも分からなければ英語です。

```yaml
language: ja                         # 省略可。en か ja。メインのファイルの一番上の階層に書く
hosts:
  bastion: { host: bastion.example.com, user: ec2-user }
  inner:   { host: 10.0.1.10, user: admin, via: bastion }   # via で多段にする

tunnels:
  prod-db:
    via: inner                       # ssh -J ec2-user@bastion.example.com admin@10.0.1.10
    forwards:
      - 15432:db.internal:5432       # ローカルポート:宛先ホスト:宛先ポート
      - { local: "127.0.0.1:16379", remote: "redis.internal:6379" }
  web:
    host: app1                       # ~/.ssh/config のエイリアスも使える
    forwards:
      - "8080:localhost:80"
      - { type: remote, remote: 9000, local: "localhost:3000" }   # -R: サーバーの 9000 -> 手元の 3000
      - { type: dynamic, local: 1080 }                            # -D: 127.0.0.1:1080 で SOCKS プロキシ

groups:
  prod: [prod-db, web]
```

複数の環境は `environments` の下に書きます。名前は `環境.名前` で参照します。環境の中の `via` は、まず同じ環境のホストを探し、無ければトップレベルを探します。

```yaml
environments:
  dev:
    hosts:
      bastion: { host: dev-bastion.example.com, user: ec2-user }
    tunnels:
      db: { via: bastion, forwards: ["15432:dev-db.internal:5432"] }
  prod:
    protected: true                  # up の前に確認を出す
    hosts:
      bastion: { host: prod-bastion.example.com, user: ec2-user }
    tunnels:
      db: { via: bastion, forwards: ["25432:prod-db.internal:5432"] }

groups:
  all-db: [dev.db, prod.db]
```

| キー | 置ける場所 | 内容 |
|---|---|---|
| `include` | トップレベル | 一緒に読み込むファイル。読み込んだファイルからの相対パス |
| `defaults` | トップレベル | `ssh`（`auto` / `ssh` / `ssh.exe` / パス）、`ssh_config`（`auto` / パス）、`keepalive`（既定 `30s`）、`reconnect`（既定 `true`）。下の階層に継承する |
| `hosts.<名前>` | トップレベル、環境 | `host`（必須）、`user`、`via` |
| `tunnels.<名前>` | トップレベル、環境 | `via` か `host`（どちらか一方）、`forwards`、`hostname`、`keepalive`、`ssh`、`ssh_config`、`type`（`ssh` だけ。省略できる） |
| `groups.<名前>` | トップレベル | `環境.名前`、環境名、トップレベルのトンネル名の一覧 |
| `environments.<名前>` | トップレベル | `protected`、`hosts`、`tunnels`、その環境のトンネルに継承する設定 |

短縮記法は常に `-L` です。詳細記法では `type: local`（既定）、`remote`、`dynamic` を選べます。`type` によらず、`local` は手元側、`remote` はサーバー側を指します。`type: remote` では `remote` が待ち受け（`8080` か `アドレス:8080`）、`local` が宛先（`ホスト:ポート`）になります。`type: dynamic` で書けるのは `local`（待ち受け）だけです。`remote` の待ち受けをループバック以外にするには、サーバー側の `GatewayPorts` が必要です。hashigo は `remote` の待ち受けポートを確認せず、`status` には `R:8080` と表示します。

フォワードは、アドレスを指定しない限り `127.0.0.1` で待ち受けます。`hashigo validate` は、未知のキー、存在しない参照、`via` の循環、環境をまたいだローカルポートの重複などを、`ファイル:行:列` 付きですべて報告します。

実際のホスト名を書いた `hashigo.yaml` は、共有リポジトリに commit しないでください。

## 使い方

```sh
hashigo validate                 # 設定を検証する
hashigo cmd prod-db              # 実行する ssh コマンドを表示する
hashigo up prod-db               # トンネルを起動する。Ctrl-C で全部止まる
hashigo up dev                   # 環境内の全トンネル
hashigo up dev prod              # 複数をまとめて
hashigo up dev.db                # 環境内の1本だけ
hashigo up all-db --yes          # protected 環境の確認を省略する
hashigo up -d dev                # バックグラウンドで起動する
hashigo logs -f dev              # バックグラウンドの up の出力を追いかける
hashigo down dev                 # dev を含むバックグラウンドの up を止める（対象なしなら全部）
hashigo status                   # 状態を表示する（全部 up なら終了コード 0）
hashigo doctor                   # 実行環境と設定の前提を確かめる
hashigo version
```

対象は `環境.名前` → 環境名 → グループ名 → トップレベルのトンネル名 の順に照合します。どのコマンドも `--config <path>` を受け付けます。

`up` はフォアグラウンドで動きます。ローカルポートがすでに使われていると起動せず、使っている相手（別の `hashigo up` か、hashigo 外のプロセスか）を表示します。トンネルが切れたら、1s → 2s → 4s … 最大 60s の間隔で張り直します（`reconnect: false` なら張り直しません）。10 秒ごとにローカルポートへの接続を確かめ、つながらなければ `unhealthy` と表示します。Ctrl-C、SIGTERM、端末を閉じることのどれでも、起動したプロセスをすべて止めます。

`up -d` は、起動前のチェック（protected の確認とポートの使用）を済ませてから hashigo 自身をバックグラウンドで起動し直し、pid とログの場所を表示して戻ります。端末を閉じても止まりません。出力は up ごとのログ（`~/.local/state/hashigo/log/<pid>.log`、Windows は `%LOCALAPPDATA%\hashigo\log\<pid>.log`）に書きます。ログはローテーションせず、`down` でも消しません。7 日間書き込みの無い、終了した up のログは、次の `up -d` のときに消します。`down` は、指定したトンネルを含む `up -d` を丸ごと止めます（同じ up で起動したほかのトンネルも止まります）。フォアグラウンドの `up` は止めません。`logs` は動いている `up -d` のログを表示し、`-f` を付けると up が終わるか Ctrl-C まで追いかけます。終了した up のログは、上のディレクトリから直接見てください。ssh は `BatchMode=yes` で動くので、鍵のパスフレーズは ssh-agent に預けておいてください。

`status` は、`up` が書く状態ファイル（`~/.local/state/hashigo/run/`、Windows は `%LOCALAPPDATA%\hashigo\run\`）と TCP 接続で、トンネルごとの状態、再接続の回数、最後のエラーを表示します。状態ファイルは OS ごとに別々なので、WSL の `hashigo status` と `hashigo.exe status` は互いの `up` を表示しません。`doctor` は、ssh の有無、ポートの衝突、実際に読む config、鍵ファイル、hosts の設定漏れ（`hostname` を書いたトンネル）を確かめます。

## ロードマップ

| フェーズ | 内容 |
|---|---|
| MVP | `validate`、`cmd`、フォアグラウンドの `up`、environments と `include`、WSL の `ssh.exe`（mirrored） |
| 安定化（現在） | 指数バックオフでの再接続、ヘルスチェック、`status`、`doctor`、ECS / EC2（SSM）のフォワード、WSL の relay モード、`ssh_config` / `aws_config` の切り替え、Windows ネイティブ |
| WSL 対応の簡素化 | relay と、WSL から Windows バイナリを操作する仕組みを廃止。WSL は Linux 版として動く |
| AWS の廃止 | ECS / EC2（SSM）のフォワードと、`aws` / `aws_config` などの設定を廃止。SSH のトンネルだけを扱う |
| バックグラウンド実行 | `up -d` / `down` / `logs` |
| リモートとダイナミックのフォワード | `-R` と `-D` のフォワード |
| 拡張 | シェル補完 |

詳しくは [設計書](docs/superpowers/specs/2026-10-23-hashigo-design.md) を参照してください。

## 開発に参加する

[CONTRIBUTING.md](CONTRIBUTING.md) を参照してください。セキュリティの問題は [SECURITY.md](SECURITY.md) へ。

## ライセンス

[MIT](LICENSE)
