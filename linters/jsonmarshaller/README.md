# jsonmarshaller

`jsonmarshaller` は、Go 標準ライブラリ `encoding/json` (v1) のエンコード関数に対して、pointer receiver (`*T`) で `json.Marshaler` を実装している型を実体（非ポインタ値）のまま渡してしまい、`MarshalJSON` メソッドが呼び出されない問題を検知・自動修正する linter です。

## 背景

`encoding/json` (v1) では、`MarshalJSON` が pointer receiver (`func (t *T) MarshalJSON() ([]byte, error)`) で定義されている場合、対象の値が addressable でなければ呼び出されません。
`json.Marshal(v)` / `json.MarshalIndent(v, ...)` / `(*json.Encoder).Encode(v)` は引数を `any` インターフェースとして受け取るため、非ポインタの実体 `v` を渡すとインターフェース内にコピーされ addressable ではなくなり、`MarshalJSON` が黙ってスキップされてデフォルトの struct 等としてシリアライズされてしまいます。

一方、`encoding/json/v2` では addressable かどうかにかかわらず pointer receiver の `MarshalJSON` が呼び出されるため、`encoding/json/v2` の呼び出しは検知対象外としています。

## 検査対象

### 対象関数 (`encoding/json` v1 のみ)

- `json.Marshal`
- `json.MarshalIndent`
- `(*json.Encoder).Encode`

※ `encoding/json/v2` (`jsonv2.Marshal`, `jsonv2.MarshalWrite`, `jsonv2.MarshalEncode` 等) は対象外です。

### 対象となる型

- 引数の型 `T` 自身は `json.Marshaler` を実装していないが、`*T` が `json.Marshaler` を実装している場合
- 引数が値渡しの構造体または配列であり、そのエクスポートされたフィールド（`json:"-"` を除く）や配列要素に上記の型が含まれ、外側をポインタ渡しにすることで addressable になり `MarshalJSON` が呼ばれるようになる場合
  - ※ スライス (`[]T`) の要素は値渡しでも既に addressable であり、マップ (`map[K]T`) の値は `&m` を渡しても addressable にならないため誤検知しません。
  - ※ `encoding/json` が `GOEXPERIMENT=jsonv2`（Go 1.27 以降のデフォルト）上で動作しているビルド構成では、`jsonv2.MarshalerTo`（`MarshalJSONTo`）および `encoding.TextAppender`（`AppendText`）の優先順位も考慮して除外判定を行います（`MarshalJSONTo` が実行時に `errors.ErrUnsupported` を返して `MarshalJSON` へフォールバックするケースは静的解析では判定しません）。`GOEXPERIMENT=nojsonv2` や Go 1.26 以前の環境では、これらは無視されるため通常どおり検査対象になります。

## 自動修正 (`-fix`)

| 元のコード | 自動修正後 | 条件 |
| --- | --- | --- |
| `json.Marshal(v)` | `json.Marshal(&v)` | 変数・フィールド参照・インデックス参照などの addressable な式 |
| `json.Marshal(User{Name: "a"})` | `json.Marshal(&User{Name: "a"})` | 複合リテラル (`CompositeLit`) |
| `json.Marshal(*p)` | `json.Marshal(p)` | ポインタ（またはポインタ基底の定義型）のデリファレンス式 |
| `json.Marshal(newUser())` | `json.Marshal(new(newUser()))` | 非 addressable 式かつ Go 1.26 以降 |

※ Go 1.25 以前で関数戻り値などの非 addressable 式が渡されている場合は、診断のみ報告し不正な構文への書き換えは行いません。

> [!NOTE]
> - 自動修正の適用後は、これまでスキップされていた `(*T).MarshalJSON` が呼び出されるようになるため、JSON 出力が変わります。
> - `*p` を `p` へ簡約する修正では、`p == nil` の場合に修正前は `*p` のデリファレンスで panic していましたが、修正後は `null` としてシリアライズされます。

## 制限事項

以下のケースでは `encoding/json` (v1) で `(*T).MarshalJSON` が呼び出されませんが、静的解析の対象外（未検知）となります。

- **インターフェース経由の格納**: `[]any{v}` や `map[string]any{"k": v}`、あるいは `var x any = v; json.Marshal(x)` のように、`any` 等のインターフェース型に包まれた値は静的型情報上インターフェース型となるため検知できません。
- **マップの値型 (`map[K]T`)**: `map[K]T` の要素はマップ自体を `&m` でポインタ渡ししても addressable にならないため `(*T).MarshalJSON` が呼ばれません。`&m` への自動修正では解決できない（`map[K]*T` へ型設計を変更する必要がある）ため、本 linter では報告対象外としています。
- **実行時フォールバック (`GOEXPERIMENT=jsonv2`)**: `MarshalJSONTo` が実行時に `errors.ErrUnsupported` を返して `MarshalJSON` へフォールバックするケースは静的解析では判定しません。

## インストールと使い方

### CLI (`singlechecker`)

```sh
go install github.com/go-oss/linters/linters/jsonmarshaller/cmd/jsonmarshaller@latest
```

```sh
# 検査のみ
jsonmarshaller ./...

# go vet 経由での実行
go vet -vettool=$(which jsonmarshaller) ./...

# 自動修正を適用
jsonmarshaller -fix ./...
```

### `analysis.Analyzer` としての利用

```go
import "github.com/go-oss/linters/linters/jsonmarshaller"

// multichecker 等に組み込む場合:
// jsonmarshaller.Analyzer
```
