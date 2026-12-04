// Package jsonmarshaller defines an Analyzer that detects values passed to
// encoding/json (v1) marshaling functions where a pointer-receiver
// json.Marshaler implementation would be skipped.
//
// # Analyzer jsonmarshaller
//
// jsonmarshaller: report non-pointer values passed to encoding/json (v1) when MarshalJSON requires a pointer receiver
//
// In encoding/json (v1), MarshalJSON methods declared on a pointer receiver (*T)
// are only invoked if the value is addressable. Passing a value of type T (or a
// struct/array value containing T) to json.Marshal, json.MarshalIndent, or
// (*json.Encoder).Encode copies the value into an interface (any), making it
// non-addressable and silently falling back to default struct/type serialization
// instead of calling (*T).MarshalJSON.
//
// Because encoding/json/v2 always invokes pointer-receiver MarshalJSON methods
// regardless of addressability, calls to encoding/json/v2 are intentionally
// ignored.
//
// When the argument is addressable or a composite literal, jsonmarshaller
// suggests passing a pointer (&v, or p when the argument is *p). On Go 1.26 or
// later, non-addressable expressions such as function call results are wrapped
// with new(expr).
package jsonmarshaller
