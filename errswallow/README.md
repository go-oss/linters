# errswallow

`errswallow` は、クロージャにキャプチャされた `error` 変数への代入が、誰にも読まれないまま全パスで上書きされる（dead store）箇所を検知する Go 静的解析ツール（`golang.org/x/tools/go/analysis` + `buildssa`）です。

`ineffassign` や `staticcheck SA4006` などの既存ツールはクロージャにキャプチャされた変数を解析対象外としています。`errswallow` はその空白を埋めつつ、`if err != nil` によるチェック後の再代入や、クロージャから抜けた後に外側で読まれる正常なエラー伝播コードに対するノイズを抑えます。

## インストールと使い方

### CLI (`go vet`)

```sh
go install github.com/go-oss/linters/errswallow/cmd/errswallow@latest
```

`go vet -vettool` 経由で実行します：

```sh
go vet -vettool=$(which errswallow) ./...
```

### ライブラリ (`analysis.Analyzer`)

```go
package main

import (
	"github.com/go-oss/linters/errswallow"
	"golang.org/x/tools/go/analysis/multichecker"
)

func main() {
	multichecker.Main(errswallow.Analyzer)
}
```

## 検出例

### 報告されるコード

```go
func Process() error {
	var err error
	run(func() error {
		err = load() // value assigned to captured error variable "err" is overwritten before being read
		err = save()
		return err
	})
	return err
}
```

即時実行クロージャ（`func() { ... }()`）は外側関数の制御フローグラフにインライン展開して解析されます：

```go
func Process() error {
	var err error
	func() {
		err = load() // value assigned to captured error variable "err" is overwritten before being read
	}()
	err = save()
	return err
}
```

### 報告されないコード（正常系）

```go
func Process() error {
	var err error
	run(func() error {
		err = load()
		if err != nil {
			return err
		}
		err = save()
		return err
	})
	return err
}
```

## 抑制方法（Suppression）

意図的な上書きを抑制したい場合は、対象文の直前の行に単独の行コメントを記述します：

```go
func Process() error {
	var err error
	run(func() error {
		//errswallow:ignore load 失敗時は save の結果を優先する
		err = load()
		err = save()
		return err
	})
	return err
}
```

ディレクティブのルール：
- `//errswallow:ignore <reason>` 形式で、空でない理由を必ず記載してください。
- 対象文の直前行に単独で配置してください。
- ブロックコメント（`/*...*/`）、行末コメント、理由の欠落、不明なディレクティブ、次行に複数文がある曖昧なケース、および未使用のディレクティブは診断として報告されます。

## 対象外・既知の制限事項

- **クロージャにキャプチャされないローカル変数**: 関数内に閉じた通常のローカル変数は `ineffassign` / `staticcheck SA4006` の領域であるため対象外です。
- **コールバック渡しと外側関数の合成**: 関数の引数として渡されるクロージャ（例: `run(func() { err = load() }); err = save()`）はクロージャ本体内部のみを解析し、呼び出し元との合成は行いません。
- **`defer` / `go` 起動クロージャと外側関数の合成**: `defer func() { ... }()` および `go func() { ... }()` は、クロージャ本体内部の上書きのみを検知し、外側関数との合成は行いません。
- **`error` 型以外のキャプチャ変数**: `error` インターフェースを実装する型のみを対象とします。
- **アドレスが漏洩した変数**: `&err` が関数引数に渡されたり（例: `errors.As(e, &err)`）別変数に格納されたりした場合、誤検知を防ぐためその変数の解析を打ち切ります。
- **自動生成ファイル**: `ast.IsGenerated` に該当するファイルはスキップします。
- **並行呼び出し**: 単一クロージャ内の解析は 1 回の実行パスを前提としており、同一クロージャへの並行再入は考慮しません。
- **自動修正（SuggestedFix）**: 右辺の副作用やエラーチェック挿入の文脈依存性から、自動修正は提供しません。

## 対応 Go バージョン

- Go `1.26` でテスト済みです。
