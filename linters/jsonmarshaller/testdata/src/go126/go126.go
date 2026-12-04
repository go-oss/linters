//go:build go1.26

package go126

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

func threeValues() (User, string, string) {
	return User{Name: "alice"}, "", "  "
}

func run() {
	m := map[string]User{"a": {Name: "alice"}}

	// Go 1.26+ wraps non-addressable expressions with built-in new(expr).
	_, _ = json.Marshal(newUser()) // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(m["a"])    // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(MyInt(42)) // want `passing non-pointer value of type MyInt to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`

	// Multi-return argument: reported without invalid fix.
	_, _ = json.MarshalIndent(threeValues()) // want `passing non-pointer value of type User to json\.MarshalIndent skips pointer-receiver MarshalJSON; pass a pointer instead`
}

func shadowedNew() {
	new := 123
	_ = new
	// Built-in new is shadowed: reported without invalid fix.
	_, _ = json.Marshal(newUser()) // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
}
