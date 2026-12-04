---
name: go-linter-development
description: >-
  Workflow and implementation playbook for building, testing, and reviewing
  analysis.Analyzer-based Go linters in this monorepo. Use when adding a new
  linter at the repository root, implementing SuggestedFixes, writing analysistest
  suites, or reviewing linter implementations.
---

# Go Linter Development Playbook

This skill captures the concrete implementation, testing, and verification patterns established in this repository (building on `AGENTS.md` without duplicating its baseline conventions).

- **When adding a new linter**: follow Sections 1–5 in order.
- **When reviewing an existing linter**: audit the implementation and test suite against Sections 2–4, then run Section 5.

## 1. Module Scaffolding

1. Create the module layout and initialize `go.mod`:
   ```sh
   mkdir -p <name>/cmd/<name> <name>/testdata/src
   cd <name> && go mod init github.com/go-oss/linters/<name>
   ```
   - Pin the `go` directive in `go.mod` to the minimum Go version supported by `.github/workflows/ci.yml` (currently `go 1.26.0`; run `go mod edit -go=1.26.0` if `go mod init` writes a newer toolchain version). Isolate tests that rely on newer stdlib APIs or `GOEXPERIMENT` flags behind `//go:build` tags.
2. Register the module in the root workspace and verify sync:
   ```sh
   go work use ./<name>
   make check-work
   ```
   - `.github/dependabot.yml` already watches `/*`, so no Dependabot edit is needed for new linters.
3. Implement the baseline files required by `AGENTS.md` (`doc.go`, `<name>.go`, `cmd/<name>/main.go`, `<name>_test.go`, `<name>/README.md`) and add the linter to the root `README.md` table.

## 2. Analyzer Implementation Checklist

- **Public surface**: Export only `var Analyzer = &analysis.Analyzer{...}`. Keep `doc` strings and helper types unexported.
- **AST traversal**: Use `inspect.Analyzer` (`Requires: []*analysis.Analyzer{inspect.Analyzer}`) with `Preorder` when targeting specific AST node types.
- **Early package filtering (when targeting specific imports)**: Check `pass.Pkg.Imports()` transitively (e.g. `importsPackage`) and return early if the target package is not imported even indirectly. Do not check only direct imports, because callers can receive target types from helper packages (`crosspkg` pattern).
- **Call-site inspection (when analyzing function/method calls)**:
  - Pre-filter by extracting the callee identifier name from `ast.Unparen(call.Fun)` so `typeutil.StaticCallee` is only invoked for candidate function/method names.
  - Check `pass.TypesInfo.Selections[sel]` for `s.Kind() == types.MethodExpr`; in method expressions such as `(*pkg.Type).Method(recv, arg)`, the receiver shifts argument indices by `+1`.
  - Check whether `tv.Type` is `*types.Tuple` for multi-return arguments (e.g. `f(g())`); report diagnostics on `tuple.At(0)` if applicable, and skip single-expression `SuggestedFixes` to avoid producing invalid syntax.
- **Build-tag / `GOEXPERIMENT`-dependent stdlib behavior (if applicable)**: Inspect the resolved `*types.Package.Scope()` from the target symbol (e.g. `fn.Pkg().Scope().Lookup(...)`) rather than guessing from runtime `build.Default`, so analysis matches the target build configuration.
- **Type traversal**: Strip aliases with `types.Unalias(...)`; check underlying types with `.Underlying()` when handling defined types (e.g. pointer-based defined types).
- **Generated files**: Skip files where `ast.IsGenerated(file)` is true.

## 3. SuggestedFixes Safety Checklist

- **Parentheses**: Unwrap with `ast.Unparen(arg)` before inspecting AST node kinds (`*ast.CompositeLit`, `*ast.StarExpr`, etc.).
- **Version-gated language features** (e.g. Go 1.26 `new(expr)`):
  1. Check `pass.TypesInfo.FileVersions[file]` with `go/version.Compare(version.Lang(fv), "go1.26") >= 0` (when `fv` is empty, `Compare` returns `< 0` and safely skips the version-gated fix).
  2. Verify the builtin is not shadowed at the call site:
     `pass.Pkg.Scope().Innermost(pos).LookupParent(name, pos) == types.Universe.Lookup(name)`.
- **Behavioral differences**: Document any semantic changes caused by fixes (e.g. nil-dereference panic becoming zero-value behavior, or custom method output changing) in `<name>/README.md` along with known limitations.

## 4. Test Suite Design (`analysistest`)

Always use `analysistest.RunWithSuggestedFixes` (or `analysistest.Run` if the analyzer provides no fixes) and include test packages covering:

1. **Basic & syntax variants**: variables, composite literals, parenthesized expressions, struct fields, slice elements, pointer dereferences (including defined pointer types), type aliases, and type definitions.
2. **Call & cross-package variants (when applicable)**: method expressions (`(*T).Method(recv, v)`) and callers that do not directly import the target package (`crosspkg/lib` + `crosspkg/caller`).
3. **Same-line multiple diagnostics**: Two diagnostics in a single expression/statement that `gofmt` keeps on one line (e.g. `_, _ = f(a), f(b)`) to verify `TextEdit` ranges do not conflict.
4. **Generics & edge cases**: generic wrapper structs, generic functions, nested structs/arrays, unexported vs embedded fields, and any linter-specific syntax edge cases (e.g. `json:"-"` vs `json:"-,"` for JSON linters).
5. **Generated code**: `// Code generated ... DO NOT EDIT.` file producing zero diagnostics.
6. **Version / `GOEXPERIMENT` splits (if applicable)**:
   - Older Go version file (`//go:build go1.25`) with **no** `.golden` file to assert zero edits are suggested when version-gated fixes are disabled.
   - Newer Go version / experiment tests isolated in separate `*_test.go` files with `//go:build` tags (e.g. `//go:build go1.27 && goexperiment.jsonv2` and `//go:build !goexperiment.jsonv2`).
7. **Runtime semantics tests (if applicable)**: If adding tests that verify stdlib runtime behavior, document any intentional anti-pattern calls that may be flagged when dogfooding the linter on itself.

## 5. Verification

Run the full workspace checks before finishing:

```sh
make tidy
make check-work fmt-check fix-check vet test build
make clean
```

Run `golangci-lint` for the module to match the CI `lint` job:

```sh
(cd <name> && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run ./...)
```

If the linter has `GOEXPERIMENT`-specific behavior or build-tagged test files, also run tests under the alternate configuration (e.g. `GOEXPERIMENT=nojsonv2 make vet test`).
