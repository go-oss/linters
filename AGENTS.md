# AGENTS.md

このドキュメントは `github.com/go-oss/linters` リポジトリで開発を行う AI エージェントおよびコントリビュータ向けのガイドラインです。

## リポジトリ概要

`golang.org/x/tools/go/analysis` (`analysis.Analyzer`) ベースの Go カスタム linter を管理するマルチモジュール monorepo です。

- 各 linter は `linters/<name>/` 配下に独立した `go.mod` を持ち、他の linter と依存関係を分離して単体で `go install` / ライブラリ import / バージョンタグ付け (`linters/<name>/vX.Y.Z`) が可能です。
- リポジトリルートの `go.work` と `Makefile` によって、全 linter を横断した開発・テスト・ビルドを一括で行えます。

## ディレクトリ構成

```text
.
├── AGENTS.md
├── Makefile
├── README.md
├── go.work
├── .github/workflows/ci.yml
└── linters/
    └── <name>/                     # module github.com/go-oss/linters/linters/<name>
        ├── README.md               # Linter の目的・使い方・検出/修正例
        ├── doc.go                  # パッケージドキュメント
        ├── go.mod
        ├── go.sum
        ├── <name>.go               # var Analyzer = &analysis.Analyzer{...}
        ├── <name>_test.go          # analysistest によるテスト
        ├── cmd/
        │   └── <name>/
        │       └── main.go         # singlechecker.Main(<name>.Analyzer)
        └── testdata/
            └── src/                # テストケースおよび .golden ファイル
```

## 設計・実装規約

1. **モジュール独立性と最小依存**
   - 各 `linters/<name>` モジュールは他の `linters/*` モジュールに依存してはなりません。
   - 外部依存は原則として `golang.org/x/tools` と Go 標準ライブラリのみに留めてください。
2. **命名規則の統一**
   - Go のパッケージ命名規約に合わせ、ディレクトリ名・パッケージ名・`Analyzer.Name`・CLI バイナリ名はすべて同一の小文字英数字（ハイフンやアンダースコアを含めない）に統一します（例: `jsonmarshaller`）。
3. **公開 API**
   - 各 linter パッケージはトップレベル変数 `var Analyzer = &analysis.Analyzer{...}` を公開します。これにより、`singlechecker` だけでなく外部の `multichecker` や `golangci-lint` の module plugin からも直接組み込めます。
4. **並行安全性**
   - `Analyzer.Run` はパッケージ単位で並行実行されます。ミュータブルなグローバル変数を持たず、キャッシュ等の状態は 1 回の `run(pass *analysis.Pass)` 呼び出しスコープ内に閉じ込めてください。
5. **自動生成ファイルのスキップ**
   - `ast.IsGenerated(file)` が `true` のファイルは検査および自動修正の対象外としてください。
6. **SuggestedFixes（自動修正）の品質要件**
   - 自動修正を提供する場合は、修正後のコードが常に構文・型検査を通過することを保証してください。
   - 特定の Go バージョン以降の言語機能（例: Go 1.26 の `new(expr)`）を修正に利用する場合は、`pass.TypesInfo.FileVersions` で対象ファイルの Go バージョンを確認し、組み込み識別子のシャドウイング有無も検証してください。
   - すべての自動修正は `analysistest.RunWithSuggestedFixes` と `.golden` ファイルでテストしてください。

## 新しい Linter の追加手順

1. ディレクトリとモジュールを初期化する:
   ```sh
   mkdir -p linters/<name>/cmd/<name> linters/<name>/testdata/src
   cd linters/<name> && go mod init github.com/go-oss/linters/linters/<name>
   ```
2. ルートの `go.work` にモジュールを登録する:
   ```sh
   go work use ./linters/<name>
   ```
3. `doc.go`, `<name>.go`, `cmd/<name>/main.go` を実装する。
4. `<name>_test.go` と `testdata/src/` 配下のテストデータ（陽性ケース・陰性ケース・エッジケース・`.golden`）を作成する。
5. `linters/<name>/README.md` を作成し、ルートの `README.md` の一覧テーブルに追記する。
6. ルートで `make tidy` および `make all` を実行し、フォーマット・`go vet`・テストがすべて通ることを確認する。

## 開発コマンド

リポジトリルートで以下の `make` ターゲットを使用できます。

- `make all`: フォーマット整形、`go vet`、全モジュールのテストを実行
- `make test`: 全モジュールで `go test -race -v ./...` を実行
- `make vet`: 全モジュールで `go vet ./...` を実行
- `make fmt`: `gofmt -s -w linters` でコードを整形
- `make fmt-check`: 未整形ファイルの有無を検査（CI 用）
- `make fix`: 全モジュールで `go fix ./...` を適用
- `make fix-check`: 全モジュールで `go fix -diff ./...` を検査（CI 用）
- `make check-work`: `go.work` と `linters/*/go.mod` の整合性を検査（CI 用）
- `make tidy`: 全モジュールで `GOWORK=off go mod tidy` を実行し `go work sync` で同期
- `make build`: 全 linter の CLI バイナリを `./bin/` にビルド

## リリース手順

各 linter は独立した Go module であるため、モジュール単位でサブモジュールタグを付与してリリースします。

1. `main` ブランチで全チェックが通っていることを確認する:
   ```sh
   make check-work fmt-check fix-check vet test
   ```
2. 対象モジュールの `go.mod` に他の `linters/*` モジュールへの依存やローカル用の `replace` ディレクティブが含まれていないことを確認する。
3. `linters/<name>/vX.Y.Z` 形式で SemVer タグを作成・push する（例: `linters/jsonmarshaller/v0.1.0`）:
   ```sh
   git tag linters/<name>/vX.Y.Z
   git push origin linters/<name>/vX.Y.Z
   ```
4. 必要に応じて GitHub Releases を作成し、変更内容（CHANGELOG / リリースノート）を記載する。
5. `go install github.com/go-oss/linters/linters/<name>/cmd/<name>@vX.Y.Z`（および `@latest`）でインストールできることを確認する。
