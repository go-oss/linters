package errswallow_test

import (
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-oss/linters/errswallow"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	testdata := analysistest.TestData()

	tests := []struct {
		name string
		pkg  string
	}{
		{name: "badexample", pkg: "badexample"},
		{name: "goodexample", pkg: "goodexample"},
		{name: "outofscope", pkg: "outofscope"},
		{name: "edgecases", pkg: "edgecases"},
		{name: "generatedfile", pkg: "generatedfile"},
		{name: "directives", pkg: "directives"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysistest.Run(t, testdata, errswallow.Analyzer, tt.pkg)
		})
	}
}

type noopT struct{}

func (noopT) Errorf(string, ...any) {}

func TestDiagnosticMetadataAndOrder(t *testing.T) {
	testdata := analysistest.TestData()
	results := analysistest.Run(noopT{}, testdata, errswallow.Analyzer, "badexample", "edgecases")

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	for _, res := range results {
		if res.Err != nil {
			t.Fatalf("unexpected error for %s: %v", res.Pass.Pkg.Path(), res.Err)
		}
		if len(res.Diagnostics) == 0 {
			t.Fatalf("expected diagnostics for %s, got 0", res.Pass.Pkg.Path())
		}

		var prevPos token.Pos
		for i, d := range res.Diagnostics {
			if len(d.SuggestedFixes) != 0 {
				t.Errorf("diagnostic %d has unexpected SuggestedFixes: %v", i, d.SuggestedFixes)
			}
			if !d.Pos.IsValid() || !d.End.IsValid() || d.End <= d.Pos {
				t.Errorf("diagnostic %d has invalid range [%v, %v)", i, d.Pos, d.End)
			}
			if d.Pos < prevPos {
				t.Errorf("diagnostics are not sorted by Pos: %v < %v", d.Pos, prevPos)
			}
			prevPos = d.Pos

			if len(d.Related) == 0 {
				t.Errorf("diagnostic %d expected at least 1 RelatedInformation, got 0", i)
				continue
			}
			for _, rel := range d.Related {
				if !rel.Pos.IsValid() {
					t.Errorf("diagnostic %d RelatedInformation has invalid Pos", i)
				}
				if rel.Message != "overwritten here" {
					t.Errorf("diagnostic %d unexpected Related message: %q", i, rel.Message)
				}
			}
		}
	}
}

func TestMissingReasonDirectives(t *testing.T) {
	testdata := analysistest.TestData()
	results := analysistest.Run(noopT{}, testdata, errswallow.Analyzer, "missingreason")
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}
	if len(res.Diagnostics) != 4 {
		t.Fatalf("expected 4 diagnostics (2 missing reason + 2 dead stores), got %d: %+v", len(res.Diagnostics), res.Diagnostics)
	}

	var missingCount, deadStoreCount int
	for _, d := range res.Diagnostics {
		switch {
		case strings.Contains(d.Message, "invalid errswallow directive: missing reason"):
			missingCount++
		case strings.Contains(d.Message, `value assigned to captured error variable "err" is overwritten before being read`):
			deadStoreCount++
		default:
			t.Errorf("unexpected diagnostic: %q", d.Message)
		}
	}
	if missingCount != 2 || deadStoreCount != 2 {
		t.Errorf("got missingCount=%d deadStoreCount=%d, want 2 and 2", missingCount, deadStoreCount)
	}
}

func TestUnformattedDirectives(t *testing.T) {
	dir := t.TempDir()
	pkgDir := filepath.Join(dir, "src", "unformatted")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package unformatted

import "errors"

func load() error   { return errors.New("load") }
func save() error   { return errors.New("save") }
func run(fn func()) { fn() }

func AmbiguousAndWhitespaceOnly() error {
	var err error
	run(func() {
		//errswallow:ignore ambiguous
		err = load(); err = save()
	})
	run(func() {
		//errswallow:ignore   
		err = load()
		err = save()
	})
	return err
}
`
	if err := os.WriteFile(filepath.Join(pkgDir, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	results := analysistest.Run(noopT{}, dir, errswallow.Analyzer, "unformatted")
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}

	var ambiguousCount, missingCount, deadStoreCount int
	for _, d := range res.Diagnostics {
		switch {
		case strings.Contains(d.Message, "invalid errswallow directive: ambiguous directive"):
			ambiguousCount++
		case strings.Contains(d.Message, "invalid errswallow directive: missing reason"):
			missingCount++
		case strings.Contains(d.Message, `value assigned to captured error variable "err" is overwritten before being read`):
			deadStoreCount++
		default:
			t.Errorf("unexpected diagnostic: %q", d.Message)
		}
	}
	if ambiguousCount != 1 || missingCount != 1 || deadStoreCount != 2 {
		t.Errorf("got ambiguous=%d missing=%d deadStore=%d, want 1, 1, 2", ambiguousCount, missingCount, deadStoreCount)
	}
}
