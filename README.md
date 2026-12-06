# linters

`golang.org/x/tools/go/analysis` (`analysis.Analyzer`) による Go カスタム linter 群を管理する monorepo です。
各 linter は独立した Go module として構成されており、個別に CLI インストールまたはライブラリとして組み込むことができます。

## Linter 一覧

| Linter | パッケージ / モジュール | 概要 | 自動修正 (`-fix`) |
| --- | --- | --- | --- |
| [jsonmarshaller](./jsonmarshaller) | `github.com/go-oss/linters/jsonmarshaller` | `encoding/json` (v1) で pointer receiver の `MarshalJSON` が実体渡しにより呼び出されない箇所を検知 | 対応 |
| [capturewrite](./capturewrite) | `github.com/go-oss/linters/capturewrite` | クロージャから外側の関数で宣言されたローカル変数への直接書き込みを検知 | 非対応 |
| [errswallow](./errswallow) | `github.com/go-oss/linters/errswallow` | キャプチャされた `error` 変数への書き込みが読まれる前に上書きされる dead store を検知 | 非対応 |

## 開発環境のセットアップ・コマンド

リポジトリルートの `go.work` と `Makefile` で全モジュールを一括管理しています。

```sh
# フォーマット・go vet・テストを一括実行
make all

# 全 linter のテスト実行
make test

# 全 linter の CLI バイナリを ./bin にビルド
make build

# 各モジュールの go mod tidy と go work sync
make tidy
```

新しい linter の追加方法や設計規約については [AGENTS.md](./AGENTS.md) を参照してください。
