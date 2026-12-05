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

- **When adding a new linter**: follow this order.
  1. Write the Rule Specification Sheet (Section 0).
  2. Scaffold the module (Section 1) with a minimal stub `Analyzer` that
     reports nothing yet.
  3. Write a smoke test first (Section 4): the Spec Sheet's Bad / Good cases
     and the main out-of-scope cases only. Run it and confirm it fails (red)
     before implementing the analyzer.
  4. Implement the analyzer (Section 2) and SuggestedFixes (Section 3).
  5. Expand the test suite to the full Section 4 coverage, including
     `.golden` files for fixes.
  6. Repair loop (Section 5) until the suite is green.
  7. Run the full verification (Section 6).
- **When reviewing an existing linter**: audit the implementation and test
  suite against Sections 2–4, then run Section 6. Cross-check the Spec Sheet
  (or the `README.md` specification and out-of-scope cases) against test
  coverage: every out-of-scope case in the spec must have a negative test case.

## 0. Before You Start

Write the rule down as a Rule Specification Sheet before scaffolding.
Confirm only the fields that change the design (autofix yes/no, target versions,
the main false-positive boundaries). For the rest, draft a best-effort sheet and
note what is assumed — do not stop and ask for every missing detail.

### Rule Specification Sheet

- **Rule name**: short identifier (e.g. `jsonmarshaller`).
- **Target package / symbol(s)**: import path and symbols the rule inspects
  (needed to design the early package filter in Section 2).
- **Bad code**: a minimal example that must be diagnosed.
- **Good code**: the same example written the way it should be.
- **Diagnostic message & anchor**: the message wording and which node/position
  it is reported on (needed to write `// want` in Section 4).
- **Why it matters**: what silently breaks if this pattern slips through (the
  failure the rule exists to prevent).
- **Autofix**: yes or no. If yes, show the exact before/after form of the fix.
  List the conditions where autofix must be suppressed (shadowing, side effects,
  multi-return arguments, files for older Go versions) and any semantic change
  the fix causes.
- **Out of scope**: cases the linter must NOT diagnose (false-positive guards),
  listed before implementation. Do not shrink this list later without the
  user's explicit confirmation.
- **Versions**: minimum Go version, and target library version when the rule
  depends on stdlib behavior (e.g. `encoding/json` v1 vs v2, `GOEXPERIMENT` flags).
- **Runtime semantics check**: whether the rule needs a runtime-behavior test
  (Section 4.7) or not.

### Check existing linters first

Before writing a new linter, check the linters already in this repository:
- If an existing linter already covers the rule (or a close variant), extend it
  instead of creating a new module.
- Reuse established implementation patterns from existing linters (e.g. the
  `crosspkg` test layout, `FileVersions` gating) instead of inventing new ones.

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

0. **Out-of-scope cases first**: for each case in the Rule Specification
   Sheet's "Out of scope" list, add a negative test case before writing
   positive cases. A negative case has no `// want` comment on the line.
   When a case must produce no fix either, keep it in a separate file without
   a `.golden` file (same pattern as Section 4.6 for version-gated fixes).
1. **Basic & syntax variants**: variables, composite literals, parenthesized expressions, struct fields, slice elements, pointer dereferences (including defined pointer types), type aliases, and type definitions.
2. **Call & cross-package variants (when applicable)**: method expressions (`(*T).Method(recv, v)`) and callers that do not directly import the target package (`crosspkg/lib` + `crosspkg/caller`).
3. **Same-line multiple diagnostics**: Two diagnostics in a single expression/statement that `gofmt` keeps on one line (e.g. `_, _ = f(a), f(b)`) to verify `TextEdit` ranges do not conflict.
4. **Generics & edge cases**: generic wrapper structs, generic functions, nested structs/arrays, unexported vs embedded fields, and any linter-specific syntax edge cases (e.g. `json:"-"` vs `json:"-,"` for JSON linters).
5. **Generated code**: `// Code generated ... DO NOT EDIT.` file producing zero diagnostics.
6. **Version / `GOEXPERIMENT` splits (if applicable)**:
   - Older Go version file (`//go:build go1.25`) with **no** `.golden` file to assert zero edits are suggested when version-gated fixes are disabled.
   - Newer Go version / experiment tests isolated in separate `*_test.go` files with `//go:build` tags (e.g. `//go:build go1.27 && goexperiment.jsonv2` and `//go:build !goexperiment.jsonv2`).
7. **Runtime semantics tests (if applicable)**: If adding tests that verify stdlib runtime behavior, document any intentional anti-pattern calls that may be flagged when dogfooding the linter on itself.

## 5. Repair Loop

When tests fail, fix by reading the actual test output. This loop covers
`analysistest` failures and Section 6 verification failures alike.

- **Stop on stall, not on a fixed count**: if the same failing test with the
  same root cause makes no progress for 2 rounds, stop and report the failing
  test, the last error output, and what you tried. Do not ship the linter as
  finished. As a safety net, stop after 10 repair attempts in total even when
  progress is being made, and report the same way.
- **Never weaken detection to make a test pass.** If a case is genuinely out
  of scope, it must be confirmed by the user first; do not add it to the
  Rule Specification Sheet's "Out of scope" list on your own. Do not silently
  narrow the rule.
- **Never edit test expectations to fit broken output.** Do not delete or
  loosen `// want` comments, and do not rewrite `.golden` files to match a
  broken fix. If a `.golden` file needs updating, the change must come from a
  deliberate fix-design change, and the new output must be reviewed.
- **Shrink the fix only after designing the ranges first.** If a fix produces
  invalid syntax or conflicting `TextEdit` ranges, first design the `Pos` /
  `End` ranges to cover only the target expression. Only when two diagnostics
  genuinely cannot coexist on one line may a fix be skipped for that case —
  and then the diagnostic must still be reported.

## 6. Verification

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

- Confirm that the `Out of scope` cases and any autofix semantic changes from
  the Rule Specification Sheet are reflected in `<name>/README.md` under
  known limitations.
