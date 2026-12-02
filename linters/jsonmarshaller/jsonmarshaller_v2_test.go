//go:build go1.27 && goexperiment.jsonv2

package jsonmarshaller_test

import (
	jsonv2 "encoding/json/v2"
	"testing"

	"github.com/go-oss/linters/linters/jsonmarshaller"
	"golang.org/x/tools/go/analysis/analysistest"
)

// TestAnalyzerJSONv2 tests encoding/json/v2 and MarshalerTo interactions when
// encoding/json is backed by v2 (GOEXPERIMENT=jsonv2).
func TestAnalyzerJSONv2(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), jsonmarshaller.Analyzer, "jsonv2")
}

// TestRuntimeSemanticsV2 verifies that encoding/json/v2 calls pointer-receiver
// MarshalJSON even for non-addressable values, which is why v2 is not checked.
func TestRuntimeSemanticsV2(t *testing.T) {
	u := ptrUser{Name: "heidi"}
	b, err := jsonv2.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `"custom:heidi"`; got != want {
		t.Fatalf("jsonv2.Marshal(u) = %s, want %s", got, want)
	}
}
