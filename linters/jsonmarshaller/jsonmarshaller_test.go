package jsonmarshaller_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-oss/linters/linters/jsonmarshaller"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.RunWithSuggestedFixes(
		t,
		testdata,
		jsonmarshaller.Analyzer,
		"basic",
		"nested",
		"go125",
		"go126",
		"generated",
		"crosspkg/...",
	)
}

type ptrUser struct {
	Name string
}

func (u *ptrUser) MarshalJSON() ([]byte, error) {
	return []byte(`"custom:` + u.Name + `"`), nil
}

type valUser struct {
	Name string
}

func (u valUser) MarshalJSON() ([]byte, error) {
	return []byte(`"val:` + u.Name + `"`), nil
}

type wrapperStruct struct {
	User ptrUser `json:"user"`
}

// TestRuntimeSemantics verifies our static analysis assumptions against the
// actual runtime behavior of encoding/json (v1).
// Note: This test intentionally passes non-pointer values to json.Marshal,
// json.MarshalIndent, and (*json.Encoder).Encode to assert v1 runtime behavior,
// so running jsonmarshaller on this test file itself (dogfooding) will flag them.
func TestRuntimeSemantics(t *testing.T) {
	t.Run("v1 Marshal skips pointer-receiver MarshalJSON on value", func(t *testing.T) {
		u := ptrUser{Name: "alice"}

		byVal, err := json.Marshal(u)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(byVal), `{"Name":"alice"}`; got != want {
			t.Fatalf("json.Marshal(u) = %s, want %s", got, want)
		}

		byPtr, err := json.Marshal(&u)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(byPtr), `"custom:alice"`; got != want {
			t.Fatalf("json.Marshal(&u) = %s, want %s", got, want)
		}
	})

	t.Run("v1 MarshalIndent and Encoder.Encode have identical pointer-receiver behavior", func(t *testing.T) {
		u := ptrUser{Name: "bob"}

		indentedVal, err := json.MarshalIndent(u, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(indentedVal), "custom:bob") {
			t.Fatalf("expected MarshalIndent(u) to skip MarshalJSON, got %s", indentedVal)
		}

		indentedPtr, err := json.MarshalIndent(&u, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(indentedPtr), `"custom:bob"`; got != want {
			t.Fatalf("json.MarshalIndent(&u) = %s, want %s", got, want)
		}

		var bufVal, bufPtr bytes.Buffer
		if err := json.NewEncoder(&bufVal).Encode(u); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(bufVal.String(), "custom:bob") {
			t.Fatalf("expected Encoder.Encode(u) to skip MarshalJSON, got %s", bufVal.String())
		}

		if err := json.NewEncoder(&bufPtr).Encode(&u); err != nil {
			t.Fatal(err)
		}
		if got, want := strings.TrimSpace(bufPtr.String()), `"custom:bob"`; got != want {
			t.Fatalf("Encoder.Encode(&u) = %s, want %s", got, want)
		}
	})

	t.Run("v1 value-receiver MarshalJSON is called on value", func(t *testing.T) {
		b, err := json.Marshal(valUser{Name: "carol"})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(b), `"val:carol"`; got != want {
			t.Fatalf("json.Marshal(valUser) = %s, want %s", got, want)
		}
	})

	t.Run("v1 nested struct and array require outer pointer, whereas slice does not and map never calls it", func(t *testing.T) {
		w := wrapperStruct{User: ptrUser{Name: "dave"}}
		bVal, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(bVal), `{"user":{"Name":"dave"}}`; got != want {
			t.Fatalf("json.Marshal(w) = %s, want %s", got, want)
		}

		bPtr, err := json.Marshal(&w)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(bPtr), `{"user":"custom:dave"}`; got != want {
			t.Fatalf("json.Marshal(&w) = %s, want %s", got, want)
		}

		// Array: non-addressable by value, addressable via pointer.
		arr := [1]ptrUser{{Name: "erin"}}
		bArrVal, err := json.Marshal(arr)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(bArrVal), `[{"Name":"erin"}]`; got != want {
			t.Fatalf("json.Marshal(arr) = %s, want %s", got, want)
		}
		bArrPtr, err := json.Marshal(&arr)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(bArrPtr), `["custom:erin"]`; got != want {
			t.Fatalf("json.Marshal(&arr) = %s, want %s", got, want)
		}

		// Slice: elements are already addressable even when slice header is passed by value.
		sl := []ptrUser{{Name: "frank"}}
		bSlice, err := json.Marshal(sl)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(bSlice), `["custom:frank"]`; got != want {
			t.Fatalf("json.Marshal(sl) = %s, want %s", got, want)
		}

		// Map: map values are never addressable even when &m is passed.
		m := map[string]ptrUser{"k": {Name: "grace"}}
		bMapPtr, err := json.Marshal(&m)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(bMapPtr), `{"k":{"Name":"grace"}}`; got != want {
			t.Fatalf("json.Marshal(&m) = %s, want %s", got, want)
		}
	})

}
