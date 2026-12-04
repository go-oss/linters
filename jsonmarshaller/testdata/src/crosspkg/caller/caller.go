package caller

import (
	"bytes"

	"crosspkg/lib"
)

func run() {
	var buf bytes.Buffer
	item := lib.Item{ID: "42"}

	// Caller does not directly import encoding/json, yet (*json.Encoder).Encode is still detected.
	_ = lib.NewEncoder(&buf).Encode(item) // want `passing non-pointer value of type crosspkg/lib\.Item to \(\*json\.Encoder\)\.Encode skips pointer-receiver MarshalJSON; pass a pointer instead`
	_ = lib.NewEncoder(&buf).Encode(&item)
}
