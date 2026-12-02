package lib

import (
	"encoding/json"
	"io"
)

type Item struct {
	ID string
}

func (i *Item) MarshalJSON() ([]byte, error) {
	return []byte(`"` + i.ID + `"`), nil
}

func NewEncoder(w io.Writer) *json.Encoder {
	return json.NewEncoder(w)
}
