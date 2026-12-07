# リモートフォワード（-R）とダイナミックフォワード（-D）の設計

- Issue: [#27](https://github.com/kukv/hashigo/issues/27)
- 元の設計書: [hashigo 設計書](2026-10-23-hashigo-design.md)（4.3「拡張フェーズへの備え」、11 章「拡張」）

## 目的

ロードマップの「拡張」フェーズの項目として、SSH トンネルで `-L` に加えて `-R`（リモートフォワード）と `-D`（ダイナミックフォワード、SOCKS プロキシ）を張れるようにする。

## ゴールと対象外

- ゴール: forwards の詳細記法に `type` を足し、1つの ssh プロセスに `-L` / `-R` / `-D` を混在させられる
- 対象外: `-R` のポート番号 0（サーバー側での自動割り当て）、`-R` の SOCKS 形式（OpenSSH 7.6 以降の `-R [bind:]port` だけを書く形）、短縮記法での `-R` / `-D`
- やってはいけないこと: `-R` のためにサーバーへ別の接続を張って確認すること（経路が増え、割に合わない）

## 設定

詳細記法に `type: local | remote | dynamic` を足す。省略時は `local`（今の `-L`）。短縮記法 `ローカルポート:宛先ホスト:宛先ポート` は `-L` 専用のまま。

キー名は `local` = 手元側、`remote` = サーバー側で、`type` によらず向きを固定する。

```yaml
forwards:
  - 15432:db.internal:5432                                  # -L（短縮記法）
  - { local: 15432, remote: "db.internal:5432" }            # -L（詳細記法、type 省略）
  - { type: remote, remote: 8080, local: "localhost:3000" } # -R: サーバーの 8080 → 手元の localhost:3000
  - { type: remote, remote: "0.0.0.0:8080", local: "localhost:3000" }
  - { type: dynamic, local: 1080 }                          # -D: 手元の 127.0.0.1:1080 で SOCKS
  - { type: dynamic, local: "0.0.0.0:1080" }
```

| type | `local` | `remote` | ssh の引数 |
|---|---|---|---|
| `local`（既定） | 待ち受け: `port` か `addr:port`（既定 `127.0.0.1`） | 宛先: `host:port`（必須） | `-L bind:port:host:port` |
| `remote` | 宛先: `host:port`（必須） | 待ち受け: `port` か `addr:port` | `-R [bind:]port:host:port` |
| `dynamic` | 待ち受け: `port` か `addr:port`（既定 `127.0.0.1`） | 書けない（エラー） | `-D bind:port` |

- `remote` の待ち受けアドレスを省略したときは、`-R` にアドレスを付けない。ssh の既定どおりサーバー側のループバックで待ち受ける。ループバック以外で待ち受けるにはサーバーの `GatewayPorts` が必要（README に書く）
- `type` に未知の値を書いたら validate エラー

## 検証

- ローカルポートの重複チェック（環境をまたぐ）: `local` と `dynamic` の待ち受けポートが対象。`remote` は対象外
- `remote` の待ち受けポートが同じトンネル内で重なったら validate エラー。トンネルをまたいだ衝突はサーバー側で決まるので確かめない

## 起動・監視

- `dynamic` は `local` と同じ扱い。起動前の使用中チェック（5.3）、doctor のポート確認、ヘルスチェック（5.2）の対象にする。SOCKS の待ち受けにも TCP 接続の確認はそのまま使える
- `remote` は上の対象から外す。リモート側でポートを取れなければ、`ExitOnForwardFailure=yes` により ssh が終了して再接続に回る。プロセスが動いていれば up とみなす
- 手元で待ち受けるポートが1つも無いスロット（`remote` だけのトンネル）は、ヘルスチェックで常に healthy になる。`status` もポートへの接続ではなく状態ファイルの状態で判定する（今は `unhealthy` と出てしまうので直す）
- `status` の Ports 列は `remote` を `R:8080`（アドレスを書いたなら `R:0.0.0.0:8080`）と表示し、接続の確認はしない

## 検討した案

- **キー名 A（採用）**: `local` = 手元側、`remote` = サーバー側で固定。`-L` と左右がそろい、既存のキー名を使い回せる。`type: remote` では役割（待ち受け／宛先）が `-L` と逆になる点はドキュメントで補う
- **キー名 B**: 向きによらない `listen` / `to` を新設。役割は明確だが、`-L` だけ別のキー名になる
- `-R` の待ち受け確認をサーバー側で行う案: 経路をもう1本張ることになるので採らない

## 直すドキュメント

- 元の設計書の 3.4・4.1・4.3・11 章に、この設計書へのリンクを添えて反映する
- README（英語・日本語）と `docs/acceptance.md` に書き方の例を足す

## 実装に任せること

- `config.Forward` の表し方（`Type` を足すか、型を分けるか）
- `driver.ProcessSpec` で `remote` の待ち受けを status に渡す方法
