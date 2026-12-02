//go:build go1.25

package go125

import "encoding/json"

type User struct {
	Name string
}

func (u *User) MarshalJSON() ([]byte, error) {
	return []byte(`"user"`), nil
}

type MyInt int

func (m *MyInt) MarshalJSON() ([]byte, error) {
	return []byte(`"int"`), nil
}

func newUser() User {
	return User{Name: "alice"}
}

func run() {
	m := map[string]User{"a": {Name: "alice"}}

	// Non-addressable expressions prior to Go 1.26: report diagnostic without SuggestedFixes.
	// Note: There is intentionally no go125.go.golden file; RunWithSuggestedFixes
	// verifies that zero edits are produced for this file.
	_, _ = json.Marshal(newUser()) // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(m["a"])    // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(MyInt(42)) // want `passing non-pointer value of type MyInt to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
}
