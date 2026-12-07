//go:build gowtqa

package qa

import (
	"sort"
	"sync"
)

// handlerEntry is a registered handler with what it says about itself.
type handlerEntry struct {
	fn     func(Args) (any, error)
	doc    string
	params []Param
}

var (
	regMu    sync.Mutex
	handlers = map[string]handlerEntry{}
)

// Handle registers fn under name for qatest's State; fn runs on the UI thread. The name "reset" is
// the one qatest calls before each test. opts describe the handler and its arguments for a driver
// that lists them. Without -tags gowtqa it does nothing.
func Handle(name string, fn func(args Args) error, opts ...Option) {
	HandleValue(name, func(a Args) (any, error) { return nil, fn(a) }, opts...)
}

// HandleValue is Handle for a handler that returns a value to the test, JSON encoded.
func HandleValue(name string, fn func(args Args) (any, error), opts ...Option) {
	e := handlerEntry{fn: fn}
	for _, o := range opts {
		switch o := o.(type) {
		case docOption:
			e.doc = string(o)
		case Param:
			e.params = append(e.params, o)
		}
	}
	regMu.Lock()
	defer regMu.Unlock()
	handlers[name] = e
}

func handler(name string) func(Args) (any, error) {
	regMu.Lock()
	defer regMu.Unlock()
	return handlers[name].fn
}

// registered lists the handlers with their descriptions, by name.
func registered() []Handler {
	regMu.Lock()
	defer regMu.Unlock()
	out := make([]Handler, 0, len(handlers))
	for name, e := range handlers {
		out = append(out, Handler{Name: name, Doc: e.doc, Params: e.params})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
