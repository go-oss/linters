package capturewrite_test

import (
	"go/token"
	"strings"
	"testing"

	"github.com/go-oss/linters/capturewrite"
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
		{name: "declkinds", pkg: "declkinds"},
		{name: "writesyntax", pkg: "writesyntax"},
		{name: "scopes", pkg: "scopes"},
		{name: "directives", pkg: "directives"},
		{name: "generatedfile", pkg: "generatedfile"},
		{name: "testpkg", pkg: "testpkg"},
		{name: "lineinfo", pkg: "lineinfo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysistest.Run(t, testdata, capturewrite.Analyzer, tt.pkg)
		})
	}
}

type noopT struct{}

func (noopT) Errorf(string, ...any) {}

func TestDiagnosticMetadataAndOrder(t *testing.T) {
	testdata := analysistest.TestData()
	results := analysistest.Run(noopT{}, testdata, capturewrite.Analyzer, "badexample", "writesyntax")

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

			if len(d.Related) != 1 {
				t.Fatalf("diagnostic %d expected 1 RelatedInformation, got %d", i, len(d.Related))
			}
			rel := d.Related[0]
			if !rel.Pos.IsValid() {
				t.Errorf("diagnostic %d RelatedInformation has invalid Pos", i)
			}
			if rel.Message != "captured variable declared here" {
				t.Errorf("diagnostic %d unexpected Related message: %q", i, rel.Message)
			}
		}
	}

	// Verify exact identifier span on badexample (record, err, err).
	bad := results[0]
	if len(bad.Diagnostics) != 3 {
		t.Fatalf("expected 3 diagnostics in badexample, got %d", len(bad.Diagnostics))
	}
	wantVars := []string{"record", "err", "err"}
	for i, d := range bad.Diagnostics {
		span := int(d.End - d.Pos)
		if span != len(wantVars[i]) {
			t.Errorf("badexample diag %d span length = %d, want %d (%q)", i, span, len(wantVars[i]), wantVars[i])
		}
	}
}

func TestMissingReasonDirectives(t *testing.T) {
	testdata := analysistest.TestData()
	results := analysistest.Run(noopT{}, testdata, capturewrite.Analyzer, "missingreason")
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}
	if len(res.Diagnostics) != 4 {
		t.Fatalf("expected 4 diagnostics (2 missing reason + 2 writes), got %d: %+v", len(res.Diagnostics), res.Diagnostics)
	}

	var missingCount, writeCount int
	for _, d := range res.Diagnostics {
		switch {
		case strings.Contains(d.Message, "invalid capturewrite directive: missing reason"):
			missingCount++
		case strings.Contains(d.Message, `write to captured variable "other"`):
			writeCount++
		default:
			t.Errorf("unexpected diagnostic: %q", d.Message)
		}
	}
	if missingCount != 2 || writeCount != 2 {
		t.Errorf("got missingCount=%d writeCount=%d, want 2 and 2", missingCount, writeCount)
	}
}
