//go:build gowtqa

package qa

import (
	"encoding/json"
	"reflect"
	"testing"
)

// A handler can describe what it sets and which arguments it reads; the description does not change
// what State does, and the "handlers" command reports it.
func TestHandlerDescription(t *testing.T) {
	var got string
	Handle("greet", func(a Args) error {
		got = "Hello, " + a.String("name")
		return nil
	},
		Doc("Greet a person."),
		Param{Name: "name", Doc: "who to greet", Type: "string", Example: "Ada"},
		Param{Name: "loud", Doc: "shout it", Type: "bool"},
	)
	HandleValue("quiet", func(Args) (any, error) { return "shh", nil })

	want := []Handler{
		{Name: "greet", Doc: "Greet a person.", Params: []Param{
			{Name: "name", Doc: "who to greet", Type: "string", Example: "Ada"},
			{Name: "loud", Doc: "shout it", Type: "bool"},
		}},
		{Name: "quiet"},
	}
	if hs := registered(); !reflect.DeepEqual(hs, want) {
		t.Fatalf("registered() = %#v, want %#v", hs, want)
	}

	args, err := NewArgs(json.RawMessage(`{"name":"Ada"}`))
	if err != nil {
		t.Fatal(err)
	}
	v, err := handler("greet")(args)
	if err != nil || v != nil || got != "Hello, Ada" {
		t.Fatalf("handler(greet) = %v, %v, got %q; want no value, no error, \"Hello, Ada\"", v, err, got)
	}
	if handler("missing") != nil {
		t.Fatal("handler(missing) is not nil")
	}

	// The answer of the "handlers" command: name, doc and params, the empty fields left out.
	b, err := json.Marshal(registered())
	if err != nil {
		t.Fatal(err)
	}
	const wantJSON = `[{"name":"greet","doc":"Greet a person.","params":[` +
		`{"name":"name","doc":"who to greet","type":"string","example":"Ada"},` +
		`{"name":"loud","doc":"shout it","type":"bool"}]},{"name":"quiet"}]`
	if string(b) != wantJSON {
		t.Fatalf("handlers JSON = %s, want %s", b, wantJSON)
	}
}
