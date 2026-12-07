# 既存ツール調査

調査日 2026-12-07。バージョン付きリンクのある項目は当該リリースを基準にし、公開ドキュメントの追従ブランチからの情報を併記した。調査範囲は資料と公開ソース。実機確認は下記の Git に限る。renodash と既存 hook のソース調査は [移行ノート](migration.md) に記載した。

## Bomly CLI

**対象** v0.30.2 の Architecture・diff、関連ページは v0.30 系。 [リポジトリ](https://github.com/bomly-dev/bomly-cli/tree/v0.30.2) · [公式インデックス](https://bomly.dev/docs) · [リリース](https://github.com/bomly-dev/bomly-cli/releases) · [Issue](https://github.com/bomly-dev/bomly-cli/issues) · [PR](https://github.com/bomly-dev/bomly-cli/pulls)

- Detector ごとにグラフを組み立て、プロジェクト別の結果を統合する。Matchers は `--enrich` で脆弱性、ライセンス、ライフサイクルなどの情報を追加する。Auditors はグラフと付加情報を使って判定し、独自に通信しない。グラフ生成時の resolution failure や fallback は警告として残る。外部プラグインは検出や付加情報などを拡張でき、実行境界の管理が増える。 [Architecture](https://bomly.dev/docs/architecture) · [detectors](https://bomly.dev/docs/detectors) · [matchers](https://bomly.dev/docs/matchers) · [auditors](https://bomly.dev/docs/auditors) · [plugins](https://bomly.dev/docs/plugins)
- diff は Git ref や SBOM の前後比較を扱う。ref を別の入力として検出に渡す境界が参考になる。Git index の直接指定と stage 0 の保証は調査範囲で確認できなかった。diff audit は変更パッケージ内で head のみを introduced、base のみを resolved、両側を persisted とし、導入・残存の所見を policy に使う。検出の警告は確認できるが、片側で未検査の個別パッケージが比較上の Unknown として十分に表現されるかは未検証。 [diff](https://bomly.dev/docs/commands/diff) · [schema](https://bomly.dev/docs/schemas) · [終了コード](https://bomly.dev/docs/exit-codes)
- Enrichment の opt-in と、URL・依存解決・プラグインなど他の通信経路を別々に管理している。Go detector は Go tooling による依存解決と manifest ベースの fallback を扱う。前者はグラフの直接・推移的範囲を広げ、後者は go.mod の宣言を出発点にする。`--install-first` はモジュール取得を伴うため、エンリッチを無効にすることと通信の禁止は別の条件になる。 [Go detector](https://bomly.dev/docs/detectors/go/gomod) · [通信経路](https://bomly.dev/docs/network) · [信頼境界](https://bomly.dev/docs/security)
- 実装資料の入口はタグ付きツリー、Architecture から辿れる `dev-docs/ARCHITECTURE.md`、diff schema。CLI JSON はグラフ差分・所見・警告の取得候補。Go の安定した公開ライブラリ契約と、JSON から DB 同一性や個別の否定証拠を復元できるかは確認できていない。固定 fixture とソースを突き合わせる実装時の確認事項として残す。

| 選択肢 | 判断 |
| --- | --- |
| 設計を参照 | 採用。検出、付加情報、判定を分け、警告で範囲を示す。 |
| 外部 CLI | 保留。JSON 契約の検証、index の受け渡し、通信管理とインストールが増える。 |
| 公開ライブラリ | 保留。安定 API とバージョン互換性の根拠が必要。 |
| vee の小規模実装 | 採用。Git plumbing と x/mod に絞った宣言差分で staged workflow を成立させる。 |

## OSV-Scanner と OSV

**対象** OSV-Scanner v2.5.1（`c84fa45`）、OSV API 1.0 と公開 Schema。バージョン選定は再現可能な検証の起点。 [Scanner リポジトリ](https://github.com/google/osv-scanner/tree/v2.5.1) · [リリース](https://github.com/google/osv-scanner/releases/tag/v2.5.1) · [公式ドキュメント](https://google.github.io/osv-scanner/) · [OSV service](https://github.com/google/osv.dev) · [Schema repository](https://github.com/ossf/osv-schema)

- Go を含む複数 ecosystem の source/artifact scan と JSON を提供する。抽出と依存解決は入力形式やプラグインに依存する。Guided Remediation と一部 ecosystem の call analysis は目的・対応範囲が異なる。固定版の入口は `cmd/osv-scanner`、`cmd/osv-reporter`、`pkg`。公開 Go 型やパッケージの存在だけでは安定した組み込み契約を判断できない。 [source scan](https://google.github.io/osv-scanner/usage/scan-source/) · [JSON と終了コード](https://google.github.io/osv-scanner/output/) · [インストール・検証](https://google.github.io/osv-scanner/installation/)
- `--offline` はネットワークを使う処理全体を制限する設定で、`--offline-vulnerabilities` は照合のデータ源をローカルに切り替える。後者では他の処理の通信が残り得る。DB は `OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY` 配下に置く。未設定なら既定のキャッシュを使う。offline フラグと `--download-offline-databases` を組み合わせて準備できる。手動取得にも対応する。実行時は更新せず、vee が欠損を事前検出して NotChecked とする。古い DB は取得日・digest を表示する。固定版が欠損・古い DB を個別にどう扱うかは実行未確認。v2.5.1 には offline-vulnerabilities と DB 変数に関する修正がある。 [offline mode](https://google.github.io/osv-scanner/usage/offline-mode/)
- 公開出力仕様は 0 を findings なし、1 を findings あり、127 を一般エラー、128 をパッケージ検出なしとする。両側の JSON と期待する入力一覧を検証する。実行失敗や抽出漏れから no-match を導かない。Actions の PR ワークフローは前後の scan 結果を比較して新規所見を出す。2つの scan をローカルで作って reporter を評価する余地はあるが、Resolved・Persisting・Unknown と片側失敗を含む vee の結果契約を満たすかは未実行。比較処理は vee に持つ。設計レビューでは固定した公式イメージを Docker で実行する方針を採った。対応する scanner JSON と版ごとの検査範囲は実装前に検証する。 [Action ドキュメント](https://google.github.io/osv-scanner/github-action/) · [Action リポジトリ](https://github.com/google/osv-scanner-action)
- OSV Schema の `id` と `aliases`、`affected.package`、ranges/events、`modified`、`withdrawn` は、照合の範囲と情報源を正規化する根拠になる。fixed は対象 ecosystem の版区間に紐付く。参照 URL とデータ提供元を保持する。同じ OSV レコードを使う別ツールを独立した裏付けに数えない。カテゴリ比較は vee が担当し、range matching は既存 scanner を再利用する。 [OSV API](https://google.github.io/osv.dev/api/) · [Schema](https://ossf.github.io/osv-schema/) · [データ品質](https://google.github.io/osv.dev/data_quality.html)

## whatsdiff

**対象** 2026-12-07 に公開 CLI ドキュメントとリポジトリ README を調査。固定版・ソース内の cache TTL は未確認。 [リポジトリと README](https://github.com/whatsdiff/whatsdiff) · [CLI](https://whatsdiff.app/docs/cli-overview) · [changelog](https://whatsdiff.app/docs/cli-changelog)

依存差分から更新区間内の複数 release をまとめて表示し、版の範囲指定、プレリリースの扱い、キャッシュの無効化、テキスト/JSON を提供する。README が挙げる入口は Composer、npm、pnpm の lockfile。パッケージ・上流の紐付けや取得不能時のフォールバック順、JSON の欠損表現はソースで未確認。vee は区間表示と集約の UX を参照し、Go module の上流対応は利用者が信頼できる明示マッピングで開始する。

## 関連ツールと仕様

以下の対象は 2026-12-07 時点の公開仕様、source tree またはパッケージ資料。個別リリースを固定した実行調査は未実施。

| 対象と参照箇所 | 機能と制約 | 利用判断 |
| --- | --- | --- |
| Renovate、`lib/modules/manager/gomod`、`lib/modules/datasource/go` と [Go modules](https://docs.renovatebot.com/golang/) | 更新候補の取得、タグ・module metadata、Go 要件、post-update の Go tooling。Merge Confidence は vee のローカル文脈と異なる情報を含む。版範囲や上流解決のコード経路は追加確認の余地がある。 [source](https://github.com/renovatebot/renovate/tree/main/lib) · [Merge Confidence](https://docs.renovatebot.com/merge-confidence/) | リリース区間と Go module の upstream mapping の参考。 |
| Dependabot、`go_modules`、`common/lib/dependabot/metadata_finders` | 更新提案に関連する source、changelog、release の参照先を探す設計。 Go のタグとディレクトリの対応や互換性の完全性は未検証。 [source](https://github.com/dependabot/dependabot-core/tree/main/go_modules) · [docs](https://docs.github.com/en/code-security/dependabot) | 上流探索と更新説明の参考。 |
| GitHub Dependency Review、Action README と dependency graph API | 変更差分で増えたリスクをレビューする仕組み。リポジトリ全体の既存所見の棚卸しとは異なる。GitHub の graph と API に依存する。 [Action](https://github.com/actions/dependency-review-action) · [API](https://docs.github.com/en/rest/dependency-graph) | 絞ったスコープと所見に基づく gating の参考。 |
| govulncheck、`scan` 公開パッケージ | Go vulnerability DB とプロジェクトの利用シンボルを関連付けられる。解析条件が結果を左右する。版としての該当とコードの利用を別 Evidence にする。 [source](https://github.com/golang/vuln) · [public scan](https://pkg.go.dev/golang.org/x/vuln/scan) · [DB](https://go.dev/security/vuln/database) | 段階 3 の候補。 |
| apidiff、`apidiff` 公開パッケージ | Go API 比較の非互換性は upstream の自己申告、実際の利用、ビルド失敗と異なる観測。 [source](https://github.com/golang/exp/tree/master/apidiff) · [package](https://pkg.go.dev/golang.org/x/exp/apidiff) · [互換性](https://go.dev/doc/go1compat) | 段階 3 の候補。 |
| Go Modules と x/mod、`modfile`、`semver`、`module` | MVS の選択済みグラフと go.mod の宣言は異なる。`go list -m -json all` は選択済みモジュール、`go mod graph` は要求辺、`go mod download -json` は cache metadata の候補。replace、retract、go.work、pseudo-version、major suffix、toolchain 要件に注意。 [公式仕様](https://go.dev/ref/mod) · [cmd/go](https://pkg.go.dev/cmd/go) · [source](https://github.com/golang/mod) | 構文と比較は x/mod を採用。Go コマンドによる解決は後続。 |
| GitHub Releases と Go module metadata | Release API のページを辿って対象区間を収集。tag、release、module version の対応は利用者マッピングと coverage で表す。 [Releases](https://docs.github.com/en/rest/releases/releases) · [Git refs](https://docs.github.com/en/rest/git/refs) · [Go directives](https://go.dev/doc/modules/gomod-ref) | 任意の上流入力として採用。 |
