# AWS（ECS / SSM）トンネルの廃止

## 目的と背景

hashigo は ECS（ECS Exec）と EC2（SSM）のトンネルを、`aws` CLI と `session-manager-plugin` を子プロセスで起動して張っている。当初は `aws` CLI の呼び出しを AWS SDK に置き換える予定だった（[WSL 廃止の設計書](2026-12-06-drop-wsl-crossing-design.md) の「やらないこと」）。

検討した結果、次の理由で AWS のトンネル自体を削る。

- hashigo は不特定多数向けではなく、作者が快適に作業するための道具である
- 作者は AWS 経由の接続をほぼ使っていない。たまに要るときは `aws ssm start-session` を直接打てば足りる
- SDK に置き換えても `session-manager-plugin` は残る。MFA 付きの AssumeRole では、CLI と SDK で認証のキャッシュが分かれるという問題も出る。使わない機能に払うコストに見合わない

## 決定事項（利用者と合意済み）

- **ECS / SSM のトンネルと、それに付随する設定・確認・表示をすべて削除する。** hashigo は SSH のトンネルだけを扱う
- **破壊的変更は許容する。** 互換レイヤーや移行期間は設けない
- **無効化して残すことはしない。** 必要になれば git の履歴から戻す

## 検討した案

| 案 | 内容 | 結論 |
|---|---|---|
| A. `aws` を完全に外す | sts / ec2 / ecs / `StartSession` を SDK で呼び、`session-manager-plugin` を直接起動する | 使わない機能への投資になるので不採用 |
| B. 解決と認証だけ SDK | 転送は `aws ssm start-session` のまま。作者の環境（SSO / アクセスキー）なら B1（解決だけ SDK）で足りる | 同上 |
| C. AWS のトンネルを削除する | ECS / SSM のドライバと関連コードを消す | **採用** |

## ゴール

- コードから `aws` / `session-manager-plugin` を呼ぶ処理と、ECS / SSM 固有の処理をなくす
- SSH のトンネルの挙動は変えない

## やらないこと

- AWS への接続を別の手段で残すこと（SDK、`ssh` の `ProxyCommand` 経由の案内など）
- SSH 側の機能追加や整理

## 失敗とみなすもの

- 今まで動いていた SSH のトンネルの設定が動かなくなる（`type: ssh` を明示している設定を含む）
- 削除した ECS / SSM の設定が、エラーにならず黙って無視される

## 削除するもの

### 設定

- `raw.go` / `model.go` / `effective.go` から次のキーを外す。`DisallowUnknownField` により未知のフィールドとしてエラーになる（既定のエラー文言のままでよい）
  - トンネル: `cluster`、`service`、`container`、`target`、`target_tag`
  - 継承できるキー: `aws`（スカラーとマッピングの両方。`rawAWS` ごと）、`aws_config`、`profile`、`region`
- `load.go` の `profile` / `region` と `aws.profile` / `aws.region` の重複検出、`defaults` に `profile` / `region` を書けない検証
- `validate.go` の ECS / SSM の検証（`only(...)` の ecs / ssm 分、`ssmTarget`、`instanceID`、forwards の待ち受けアドレスの制限）
- **`type` キーは残す。** 値は `ssh` だけを受け付け、それ以外は「type は ssh だけです」の旨のエラーにする（`type: ecs` / `ssm` もここでエラーになる）。`type: ssh` を明示した既存の設定を壊さないため（設計者の判断）
- `Tunnel.UsesAWS`、`Tunnel` の `Cluster` / `Service` / `Container` / `Target` / `TargetTag`

### コード

- `internal/driver/awscli`、`internal/driver/ecs`、`internal/driver/ssm`（テストを含む）
- `cli/build.go` の `aws` の組み立てと、`builtUnit` の `Profile` / `Region` / `AWSEnv`。`Bin` / `Config` が SSH で使われていなければそれも
- `cli/up.go` の `preauth`（`sts get-caller-identity`）
- `cmd` で ECS / SSM の接続先の引き方を表示する部分（`Resolvers` を使う側。SSH が使っていなければインターフェースからも外す）
- `doctor` の確認 3（aws と session-manager-plugin）と 4（AWS の認証）、確認 6 の aws の部分、`awsTunnels`。残る確認の番号は詰める（コードのコメントと設計書の両方）
- `platform` の `AWSBinary`、`AWSConfigFor`
- `testutil/fakebin` の偽 aws（`localPortNumber` の解釈）

### 文書

- `README.md` / `README.ja.md`: AWS / ECS / SSM の説明、設定表のキー、`doctor` の説明を削る。ロードマップは過去の行を書き換えず、廃止の行を1つ足す（WSL 廃止のときと同じ扱い）
- `docs/superpowers/specs/2026-10-23-hashigo-design.md`: ECS / SSM の節に廃止の注記を入れる。doctor の項目とコマンド表を直す
- `docs/acceptance.md`: 6 章（ECS）と、4 章の aws_config の項目を削る。前提条件の AWS の行も削る
- `.github/ISSUE_TEMPLATE/*.yml`: AWS SSM（planned）と `aws` への言及を削る
- 過去の設計書・計画（WSL 廃止のものを含む）は書き換えない

## 実装者に任せること

- コミットの分け方と順序（設定 → ドライバ → cli / doctor → 文書、など）
- 削除に伴って使われなくなった補助関数・テスト補助の整理（この変更で使われなくなったものに限る）
- `type` の値の誤りのエラー文言

## 検証

- `make check` が通る
- `type: ecs`、`type: ssm`、`cluster`、`aws`、`aws_config`、`profile`、`region`、`target_tag` を書いた設定がそれぞれエラーになるテストがある
- `type: ssh` を明示した設定と、`type` を省いた設定が今までどおり読めるテストがある
- Docker E2E（SSH のみ）が通る
