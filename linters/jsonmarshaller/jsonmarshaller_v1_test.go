//go:build !goexperiment.jsonv2

package jsonmarshaller_test

import (
	"testing"

	"github.com/go-oss/linters/linters/jsonmarshaller"
	"golang.org/x/tools/go/analysis/analysistest"
)

// TestAnalyzerLegacyJSONv1 tests behavior when encoding/json is not backed by
// v2 (e.g. Go 1.26 or GOEXPERIMENT=nojsonv2), where encoding.TextAppender is
// ignored by encoding/json.
func TestAnalyzerLegacyJSONv1(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), jsonmarshaller.Analyzer, "textappender")
}
