package nested

import "encoding/json"

type User struct {
	Name string
}

func (u *User) MarshalJSON() ([]byte, error) {
	return []byte(`"user"`), nil
}

type Wrapper struct {
	U User
}

type Mid struct {
	U User
}

type DeepWrapper struct {
	Mid Mid
}

type WrapperPtr struct {
	U *User
}

type WrapperIgnored struct {
	U User `json:"-"`
}

type WrapperDashKey struct {
	U User `json:"-,"`
}

type WrapperUnexported struct {
	u User
}

type WrapperEmbeddedVal struct {
	User
}

type WrapperEmbeddedPtr struct {
	*User
}

type innerExported struct {
	U User
}

type WrapperEmbeddedUnexportedStruct struct {
	innerExported
}

type unexportedPtrInt int

func (u *unexportedPtrInt) MarshalJSON() ([]byte, error) {
	return []byte(`"unexported"`), nil
}

// WrapperEmbeddedUnexportedNonStruct embeds an unexported non-struct type whose
// (*unexportedPtrInt).MarshalJSON is promoted to *WrapperEmbeddedUnexportedNonStruct.
type WrapperEmbeddedUnexportedNonStruct struct {
	unexportedPtrInt
}

type unexportedUserArr [1]User

// WrapperEmbeddedUnexportedArray embeds an unexported non-struct type without
// promoted MarshalJSON; encoding/json ignores this field completely.
type WrapperEmbeddedUnexportedArray struct {
	unexportedUserArr
}

type WrapperWithValMarshaler struct {
	U User
}

func (w WrapperWithValMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`"wrapper"`), nil
}

type WrapperWithTextMarshaler struct {
	U User
}

func (w WrapperWithTextMarshaler) MarshalText() ([]byte, error) {
	return []byte("text"), nil
}

type RecursiveNode struct {
	Next *RecursiveNode
	U    User
}

type PlainRecursiveNode struct {
	Next *PlainRecursiveNode
	Name string
}

type Box[T any] struct {
	Val T
}

type CustomBox[T any] struct {
	Val T
}

func (b *CustomBox[T]) MarshalJSON() ([]byte, error) {
	return []byte(`"custombox"`), nil
}

func marshalInGeneric[T any](v T) {
	u := User{Name: "generic"}
	_, _ = json.Marshal(u) // want `passing non-pointer value of type User to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(v)
}

func run() {
	w := Wrapper{U: User{Name: "a"}}
	dw := DeepWrapper{Mid: Mid{U: User{Name: "b"}}}
	arr := [2]User{{Name: "a"}, {Name: "b"}}
	var emptyArr [0]User
	dash := WrapperDashKey{U: User{Name: "c"}}
	embVal := WrapperEmbeddedVal{User: User{Name: "d"}}
	embUnexp := WrapperEmbeddedUnexportedStruct{innerExported: innerExported{U: User{Name: "e"}}}
	recNode := RecursiveNode{U: User{Name: "f"}}

	// Flagged & auto-fixed:
	_, _ = json.Marshal(w)                                                       // want `passing non-pointer value of type Wrapper to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(dw)                                                      // want `passing non-pointer value of type DeepWrapper to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(arr)                                                     // want `passing non-pointer value of type \[2\]User to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(dash)                                                    // want `passing non-pointer value of type WrapperDashKey to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(embVal)                                                  // want `passing non-pointer value of type WrapperEmbeddedVal to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(embUnexp)                                                // want `passing non-pointer value of type WrapperEmbeddedUnexportedStruct to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(recNode)                                                 // want `passing non-pointer value of type RecursiveNode to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(Box[User]{Val: User{Name: "g"}})                         // want `passing non-pointer value of type Box\[User\] to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(CustomBox[int]{Val: 1})                                  // want `passing non-pointer value of type CustomBox\[int\] to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`
	_, _ = json.Marshal(WrapperEmbeddedUnexportedNonStruct{unexportedPtrInt: 1}) // want `passing non-pointer value of type WrapperEmbeddedUnexportedNonStruct to json\.Marshal skips pointer-receiver MarshalJSON; pass a pointer instead`

	// Valid cases (no diagnostic):
	_, _ = json.Marshal(&w)
	_, _ = json.Marshal(Box[int]{Val: 1})
	_, _ = json.Marshal(emptyArr)
	_, _ = json.Marshal(WrapperPtr{U: &User{Name: "ok"}})
	_, _ = json.Marshal(WrapperIgnored{U: User{Name: "ignored"}})
	_, _ = json.Marshal(WrapperUnexported{u: User{Name: "unexported"}})
	_, _ = json.Marshal(WrapperEmbeddedPtr{User: &User{Name: "ptr"}})
	_, _ = json.Marshal(WrapperWithValMarshaler{U: User{Name: "val"}})
	_, _ = json.Marshal(WrapperWithTextMarshaler{U: User{Name: "txt"}})
	_, _ = json.Marshal(PlainRecursiveNode{Name: "plain"})
	_, _ = json.Marshal(WrapperEmbeddedUnexportedArray{unexportedUserArr: unexportedUserArr{{Name: "ignored"}}})
}
