package basic

import (
	"bytes"
	"encoding/json"
)

type User struct {
	Name string
}

func (u *User) MarshalJSON() ([]byte, error) {
	return []byte(`"custom"`), nil
}

type ValUser struct {
	Name string
}

func (u ValUser) MarshalJSON() ([]byte, error) {
	return []byte(`"val"`), nil
}

type Plain struct {
	Name string
}

type MyInt int

func (m *MyInt) MarshalJSON() ([]byte, error) {
	return []byte(`"int"`), nil
}

type MySlice []int

func (m *MySlice) MarshalJSON() ([]byte, error) {
	return []byte(`"slice"`), nil
}

type UserAlias = User

type NamedPtr *User

type Holder struct {
	U User
}

func marshalGeneric[T any](v T) {
	_, _ = json.Marshal(v)
}

func run() {
	u := User{Name: "alice"}
	p := &u
	var namedPtr NamedPtr = &u
	holder := Holder{U: u}
	users := []User{u}
	var m MyInt = 10
	ms := MySlice{1, 2}
	var aliasVal UserAlias = u

	// Flagged & auto-fixed:
	_, _ = json.Marshal(u)                     // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(User{Name: "alice"})   // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal((User{Name: "alice"})) // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(*p)                    // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal((*p))                  // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(*namedPtr)             // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(holder.U)              // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(users[0])              // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(m)                     // want `passing non-pointer value of type MyInt to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(ms)                    // want `passing non-pointer value of type MySlice to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(aliasVal)              // want `passing non-pointer value of type UserAlias to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.MarshalIndent(u, "", "  ")     // want `passing non-pointer value of type User to json\.MarshalIndent skips pointer-receiver MarshalJSON; pass a pointer instead`

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	_ = enc.Encode(u)                        // want `passing non-pointer value of type User to \(\*json\.Encoder\)\.Encode skips pointer-receiver MarshalJSON; pass a pointer instead`
	_ = json.NewEncoder(&buf).Encode(User{}) // want `passing non-pointer value of type User to \(\*json\.Encoder\)\.Encode skips pointer-receiver MarshalJSON; pass a pointer instead`

	// Method expression: the receiver is the first argument.
	_ = (*json.Encoder).Encode(enc, u) // want `passing non-pointer value of type User to \(\*json\.Encoder\)\.Encode skips pointer-receiver MarshalJSON; pass a pointer instead`
	_ = (*json.Encoder).Encode(enc, &u)

	// Multiple diagnostics on the same line must apply non-conflicting fixes.
	_, _ = enc.Encode(u), enc.Encode(holder.U) // want `passing non-pointer value of type User to \(\*json\.Encoder\)\.Encode skips pointer-receiver MarshalJSON; pass a pointer instead` `passing non-pointer value of type User to \(\*json\.Encoder\)\.Encode skips pointer-receiver MarshalJSON; pass a pointer instead`

	// Valid cases (no diagnostic):
	_, _ = json.Marshal(&u)
	_, _ = json.Marshal(p)
	_, _ = json.Marshal(&User{Name: "ok"})
	_, _ = json.Marshal(ValUser{Name: "ok"})
	_, _ = json.Marshal(Plain{Name: "ok"})
	_, _ = json.Marshal(users)
	_, _ = json.Marshal(map[string]User{"a": u})
	_, _ = json.MarshalIndent(&u, "", "  ")
	_ = enc.Encode(&u)

	var iface any = u
	_, _ = json.Marshal(iface)

	var marshaler json.Marshaler = &u
	_, _ = json.Marshal(marshaler)

	marshalGeneric(u)
}
