# renodash から引き継ぐ設計

vee は、renodash の開発で得た知見を、開発者が選んだ依存関係の変更をコミット前にレビューする用途へ発展させた CLI です。GitHub API と認証には renodash の実装を参考にし、staged Git の入力、Evidence の評価、レビューのポリシーは vee で扱います。

GitHub クライアント基盤では renodash の PATH 探索と、テスト実行ファイルを `gh` として使う方式を採用しました。vee ではレビュー対象の worktree を実行ファイル探索から除外し、認証と取得許可を分けます。 [renodash のクライアント](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/github/client.go) · [fake gh](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/testutil/fakegh.go) · [vee の取得仕様](specs/network-policy.md#github-repository-lookup)

調査日 2026-12-07。renodash の既存ローカルコピーの `origin/main` と公開 PR API の base はともに `3b4da486d23fdb7946662e2bd11ee66c0b593c83`。PR #149 は open、merged=false、head は `8915d4c66ebaa5cfd849c81ded2d657396cd0c36`。base のツリーには OSV アダプタが存在せず、ローカルのコミット差分でも追加が PR 側にあることを確認した。 [main のツリー](https://github.com/gkzz/renodash/tree/3b4da486d23fdb7946662e2bd11ee66c0b593c83) · [PR #149](https://github.com/gkzz/renodash/pull/149) · [差分](https://github.com/gkzz/renodash/pull/149.diff)

## 移行する責務

| 分類 | renodash で確認した資産 | vee での判断 |
| --- | --- | --- |
| Reuse | ADR 0002 の具体的なパッケージ責務、利用側のインターフェース、オフライン処理と認証付き I/O の切り分け | 設計方針として採用。個別具象アダプタのグループ化は renodash 側でも提案として記載されている。 |
| Refactor | `internal/updatetarget/resolve.go` と base/head の固定 go.mod fixture | GitHub PR の識別を外し、ローカル Git の blob を入力にする。x/mod のパースと exact version の保持を引き継ぐ。 |
| Refactor | `internal/command`、`internal/summary`、offline CLI transport、golden 出力 | CLI と表示の分離、依存先の fake、部分成功を含む fixture の方式を利用。Dashboard 固有 JSON は移植しない。 |
| Replace | #149 の直接 OSV HTTP アダプタ | OSV-Scanner と固定 DB を優先評価。比較不能な観測と途中までの結果を保持する契約を採用。 |
| Remove | `dashboard`、`github`、`githubrepo` と `githubsummary` による Issue/PR/Actions summary 連携 | staged review の入力と出力から外す。 |
| Defer | reusable `dashboard-review.yml`、Actions によるレポート共有、ラベル付け | 後続統合。固定 fixture のテストや権限の分離は参考にする。 |
| Defer | Actions の `release.yml` | ローカルタグまたは手動 dispatch から検査・複数 OS/arch 配布・GitHub Release を行う手順を参照。公開基盤は設計レビュー後。 |

renodash の module path は `github.com/gkzz/renodash`。調査した main は Go 1.27.0、x/mod v0.43.0、go-cmp v0.7.0。ローカルタグ一覧で v0.0.8 を確認した。vee の作業場所は独立した既存の `gkzz/vee` checkout で、開始時の origin は `https://github.com/gkzz/vee`、Go module は未作成。既存 Git 履歴を維持し、renodash の履歴は取り込まない案を推奨する。履歴の取り込みは blame やコード由来を探しやすくする一方、Dashboard 固有の変更が新プロジェクトの履歴に入る。必要な由来は SHA とリンクで追跡する。renodash は MIT、Copyright (c) 2026 gkzz。コピーや実質的な移植に進む場合は、原文の著作権・許諾表示を引き継ぐ。vee 自体のライセンスは公開前に確定する。 [ADR 0002](https://github.com/gkzz/renodash/blob/3b4da486d23fdb7946662e2bd11ee66c0b593c83/docs/adr/0002-internal-package-boundaries.md) · [リリース](https://github.com/gkzz/renodash/releases) · [LICENSE](https://github.com/gkzz/renodash/blob/main/LICENSE)

## PR #149 の実装とレビュー

- `5d83689` で OSV の `POST /v1/query` を追加。バージョンを正規化して潰さず、比較対象の declared path/version を両側で個別に照会する。同じ入力は収集内で共有する。ページ上限は 16、各ページ 4 MiB、HTTP と全ページに別々の期限を設ける。文書は package/version と commit ベースの照会対象の違いも記録している。 [初回コミットと修正](https://github.com/gkzz/renodash/pull/149/commits) · [収集仕様](https://github.com/gkzz/renodash/blob/8915d4c66ebaa5cfd849c81ded2d657396cd0c36/docs/specs/internal/adapters/osv/collection.md)
- `8915d4c` は配置を `internal/adapters/osv` に移し、キャンセル前の完了観測を保持しながら新規照会を止める経路とテストを追加した。client/collect のテストにはページング、失敗・不正応答、重複照会、キャンセルと部分結果がある。確認済みの match は後続ページの失敗後も Affected として残り、最後まで照会できた空結果は NoMatchInCheckedSources になる。ID・alias・更新日時を保持し、withdrawn を除外する。PR の実装は版ごとの観測収集までで、alias を使った差分判定や既存 CLI への接続は後続の責務。 [変更ファイル](https://github.com/gkzz/renodash/pull/149/files)
- GitHub API から取得したインラインレビューは、`head_missing_manifest` などを `unresolved_target` で上書きする箇所を指摘している。PR の収集仕様にある理由保持と実装が食い違う。vee では元の理由を保持し、入力に理由がない場合にだけ汎用コードを補う。 [レビュー指摘](https://github.com/gkzz/renodash/pull/149#discussion_r4817484962)

## dotfiles の pre-commit

`origin/main` の hook を読み取った。参照したコミットは、最終変更の `6e16c9f70669a91cb7f7e279df88ac2c6f3e3b34` と導入時の `178b9086d3eeffe2f6106a88387dd023263f3d90`。既存のリポジトリ hook を先に実行して終了値を伝播する。cached diff は A/C/M/R/T を対象とし、変更なし・変更あり・Git エラーを分ける。NUL 区切りの index 一覧から stage 0 の内容を `mktemp` 配下に取り出し、submodule を除外して EXIT trap で掃除する。Docker に読み取り専用 mount、`--network none`、digest 固定の Secretlint イメージを渡し、スキャンの終了値を返す。コンテナ実行の通信制限と、イメージが未取得の場合の取得経路は別で、hook には `--pull=never` の指定がない。hook 自体は実行していない。 [hook](https://github.com/gkzz/dotfiles/blob/6e16c9f70669a91cb7f7e279df88ac2c6f3e3b34/git/hooks/pre-commit) · [履歴](https://github.com/gkzz/dotfiles/commits/main/git/hooks/pre-commit)

vee では依存関係レビューを一行で呼び出せるようにする。前後の比較では削除も必要になる。対象の manifest blob だけを読み、作業ツリー全体の展開や Docker を標準経路から外す。Secretlint の検査目的と終了値は独立させ、利用者自身の hook から vee の終了値を伝播できるようにする。必須の脆弱性検査や比較が未完了の場合と、新規脆弱性を確認した場合に停止する。両方に該当する場合は未完了の終了値を返す。 [CLI 仕様](specs/cli.md#default-policy-and-exit-status)
