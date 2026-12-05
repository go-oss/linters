# capturewrite

`capturewrite` is a Go static analyzer (`golang.org/x/tools/go/analysis`) that detects direct writes from closures to local variables declared in enclosing functions.

It helps prevent accidental state mutation and shared outer `err` variables caused by using `=` instead of `:=` inside callbacks, goroutines, `defer` blocks, and nested closures.

## Installation & Usage

### CLI (`go vet`)

```sh
go install github.com/go-oss/linters/capturewrite/cmd/capturewrite@latest
```

Run via `go vet -vettool`:

```sh
go vet -vettool=$(which capturewrite) ./...
```

### Library (`analysis.Analyzer`)

```go
package main

import (
	"github.com/go-oss/linters/capturewrite"
	"golang.org/x/tools/go/analysis/multichecker"
)

func main() {
	multichecker.Main(capturewrite.Analyzer)
}
```

## Example

### Reported

```go
func ProcessBad(
	record *Record,
	load func() (*Record, error),
	remove func(*Record) error,
	run func(func() error) error,
) (err error) {
	err = run(func() error {
		record, err = load() // writes to outer record and err
		if err = remove(record); err != nil { // writes to outer err
			return err
		}
		return nil
	})
	return err
}
```

### Fixed

```go
func ProcessGood(
	load func() (*Record, error),
	remove func(*Record) error,
	run func(func() error) error,
) error {
	return run(func() error {
		record, err := load()
		if err != nil {
			return err
		}
		if err := remove(record); err != nil {
			return err
		}
		return nil
	})
}
```

## Suppression

When a write to an outer variable is intentional (for example, returning a result from a callback or adjusting a named return value in `defer`), suppress the diagnostic with a standalone line comment immediately above the statement:

```go
func Collect(build func() int, run func(func() error) error) (int, error) {
	var result int
	err := run(func() error {
		//capturewrite:ignore return computed result to caller
		result = build()
		return nil
	})
	return result, err
}
```

Directive rules:
- Must use the exact `//capturewrite:ignore <reason>` line comment format with a non-empty reason.
- Must sit on its own line immediately before the target statement (`AssignStmt`, `IncDecStmt`, or `RangeStmt`) with no blank lines or intervening comments.
- Suppresses all LHS targets of that single statement without propagating into a `range` body or RHS closures.
- The directive is associated with the next source line (ignoring `//line` remapping). A closure written on that same line (e.g. a one-line `defer func() { err = ... }()`) is therefore also suppressed, and a labeled statement (`L: x = 1`, which gofmt splits across lines) cannot be targeted.
- Trailing inline comments, block comments (`/*...*/`), missing reasons, ambiguous multi-statement lines, and unused directives are reported as diagnostics.
- `//nolint:capturewrite` is not recognized in standalone `go vet` execution.

## Out of Scope & Known Limitations

- Read-only references to captured variables.
- Assignments to `_`, package-level variables, or variables declared in the same function (including different blocks without crossing a closure boundary).
- New declarations with `:=` (including shadowing an outer variable).
- Indirect or partial mutations: struct field writes (`user.Name = ...`), slice/map element writes (`items[i] = ...`), pointer dereferences (`*ptr = ...`), and mutations via function arguments (`update(&user)`).
- Generated files (`ast.IsGenerated`).
- Automatic fixes (`SuggestedFix`) are intentionally not provided.

## Adopting in an Existing Codebase

1. Run `capturewrite` across all packages to list existing findings.
2. Classify each finding as either an unintended capture write (switch to a closure-local variable) or an intentional mutation (document with `//capturewrite:ignore <reason>`).
3. Review named return values and callback result propagation individually—do not mechanically replace `=` with `:=`.

## Supported Go Versions

- Tested with Go `1.26` and `1.27`.
