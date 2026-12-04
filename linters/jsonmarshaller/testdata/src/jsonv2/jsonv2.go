package jsonv2

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
)

type User struct {
	Name string
}

func (u *User) MarshalJSON() ([]byte, error) {
	return []byte(`"user"`), nil
}

type Wrapper struct {
	U User
}

func run() {
	u := User{Name: "alice"}
	w := Wrapper{U: u}

	// encoding/json/v2 calls pointer-receiver MarshalJSON regardless of addressability.
	// None of these should be reported.
	_, _ = jsonv2.Marshal(u)
	_, _ = jsonv2.Marshal(User{Name: "bob"})
	_, _ = jsonv2.Marshal(w)

	var buf bytes.Buffer
	_ = jsonv2.MarshalWrite(&buf, u)

	enc := jsontext.NewEncoder(&buf)
	_ = jsonv2.MarshalEncode(enc, u)
}

// MarshalerToVal implements jsonv2.MarshalerTo by value; v1 json.Marshal on the
// value is therefore not reported even though User has a pointer-receiver MarshalJSON.
type MarshalerToVal struct {
	U User
}

func (m MarshalerToVal) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("v2to"))
}

// ValMarshalerToAndPtrMarshaler implements MarshalerTo on value and Marshaler on pointer.
// Under GOEXPERIMENT=jsonv2, MarshalJSONTo takes precedence over MarshalJSON.
type ValMarshalerToAndPtrMarshaler struct {
	Name string
}

func (m ValMarshalerToAndPtrMarshaler) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("v2to"))
}

func (m *ValMarshalerToAndPtrMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`"v1"`), nil
}

// PtrMarshalerToAndPtrMarshaler implements both MarshalerTo and Marshaler on pointer.
// Passing a value skips both methods and must be reported.
type PtrMarshalerToAndPtrMarshaler struct {
	Name string
}

func (m *PtrMarshalerToAndPtrMarshaler) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("v2to"))
}

func (m *PtrMarshalerToAndPtrMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`"v1"`), nil
}

// TextAppenderWrapper implements encoding.TextAppender by value.
// Under GOEXPERIMENT=jsonv2, AppendText is called instead of traversing U.
type TextAppenderWrapper struct {
	U User
}

func (t TextAppenderWrapper) AppendText(b []byte) ([]byte, error) {
	return append(b, "text"...), nil
}

type InlineWrapper struct {
	User `json:",inline"`
}

func runV1() {
	_, _ = json.Marshal(MarshalerToVal{U: User{Name: "to"}})
	_, _ = json.Marshal(ValMarshalerToAndPtrMarshaler{Name: "ok"})
	_, _ = json.Marshal(TextAppenderWrapper{U: User{Name: "ta"}})

	p := PtrMarshalerToAndPtrMarshaler{Name: "bad"}
	_, _ = json.Marshal(p)                                     // want `passing non-pointer value of type PtrMarshalerToAndPtrMarshaler to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(InlineWrapper{User: User{Name: "in"}}) // want `passing non-pointer value of type InlineWrapper to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(&p)
}
