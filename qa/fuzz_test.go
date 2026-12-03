package qa

import (
	"encoding/json"
	"testing"
)

// The keys a test may pass: nothing in Args prevents a key with no value or a value of another type.
var fuzzArgsKeys = []string{"id", "class", "text", "within", "timeout_ms", "", "\xff"}

func FuzzNewArgs(f *testing.F) {
	for _, s := range []string{
		``, `null`, `{}`, `{"id":1}`, `{"id":"x","class":true}`, `{"a":[1,2],"b":{"c":null}}`,
		`[1,2]`, `"str"`, `123`, `{"id":1,"id":2}`, `{"id":1e999}`, "{\"id\":\xff}",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		a, err := NewArgs(json.RawMessage(b))
		if err != nil {
			return
		}
		for _, k := range fuzzArgsKeys {
			a.Has(k)
			a.String(k)
			a.Int(k)
			a.Bool(k)
			var v []string
			_ = a.Decode(k, &v)
		}
	})
}
