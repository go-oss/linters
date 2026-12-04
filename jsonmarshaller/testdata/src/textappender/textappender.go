package textappender

import "encoding/json"

type User struct {
	Name string
}

func (u *User) MarshalJSON() ([]byte, error) {
	return []byte(`"user"`), nil
}

// TextAppenderWrapper implements encoding.TextAppender by value, which is ignored
// by legacy encoding/json (!goexperiment.jsonv2). Therefore, struct field U is
// still traversed and (*User).MarshalJSON is skipped unless a pointer is passed.
type TextAppenderWrapper struct {
	U User
}

func (t TextAppenderWrapper) AppendText(b []byte) ([]byte, error) {
	return append(b, "text"...), nil
}

func run() {
	w := TextAppenderWrapper{U: User{Name: "ta"}}
	_, _ = json.Marshal(w) // want `passing non-pointer value of type TextAppenderWrapper to json\.Marshal skips pointer-receiver MarshalJSON on User; pass a pointer instead`
	_, _ = json.Marshal(&w)
}
