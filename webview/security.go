package webview

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// The page of a scheme HandleScheme serves is the app's own page, so it may call Go; any other page
// needs AllowOrigin. A call must also carry the view's token, which only the page in the top frame
// gets, so a frame of another origin cannot pose as the app page by talking to the engine directly.

// defaultCSP is what the answers of SchemeHandler carry when Options.ContentSecurityPolicy is empty.
const defaultCSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'"

// cspNone is Options.ContentSecurityPolicy's value for answers that carry no policy at all.
const cspNone = "none"

// cspFor is the policy every scheme answer gets: the option as given, the default when the option is
// empty, and "" for none.
func cspFor(opt string) string {
	switch {
	case opt == "":
		return defaultCSP
	case strings.EqualFold(opt, cspNone):
		return ""
	}
	return opt
}

// tokenScript defines the token the bridge sends with every call; the engine injects it in the top
// frame only, so a frame of another origin cannot read it (see engine.addScriptTopFrame).
func tokenScript(token string) string {
	return `window.gowtToken="` + token + `";`
}

// originOf is the origin of a URL or of an origin string, "scheme://host[:port]", with a lowercase
// scheme and host and no default port; "" when there is none (about:blank, data:, a page from file:).
func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	scheme, host, port := strings.ToLower(u.Scheme), strings.ToLower(u.Hostname()), u.Port()
	if port == defaultPort(scheme) {
		port = ""
	}
	if strings.Contains(host, ":") { // an IPv6 literal, which url.Hostname strips of its brackets
		host = "[" + host + "]"
	}
	if port == "" {
		return scheme + "://" + host
	}
	return scheme + "://" + host + ":" + port
}

func defaultPort(scheme string) string {
	switch scheme {
	case "http", "ws":
		return "80"
	case "https", "wss":
		return "443"
	}
	return ""
}

// AllowOrigin lets the page at origin — a URL, whose path and query are refused — call the Handle
// handlers. The origins of the schemes HandleScheme serves are allowed already. It must run before
// the first load, like Handle, because the token and the policy are fixed then.
func (w *WebView) AllowOrigin(origin string) error {
	u, err := url.Parse(origin)
	switch {
	case err != nil || u.Scheme == "" || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "":
		return fmt.Errorf("webview: %q is not an origin", origin)
	case w.e.pageStarted():
		return errors.New("webview: AllowOrigin after the first load")
	}
	if w.origins == nil {
		w.origins = map[string]bool{}
	}
	w.origins[originOf(origin)] = true
	return nil
}

// originAllowed reports whether a page of origin may call Go: an origin the app allowed, or any origin
// of a scheme the app serves itself.
func (w *WebView) originAllowed(origin string) bool {
	if w.origins[origin] {
		return true
	}
	scheme, _, _ := strings.Cut(origin, "://")
	return w.schemes[strings.ToLower(scheme)]
}

// denyCall is the reason not to run c, "" when it may run. The token comes first: a frame of another
// origin has no token, while a page of a foreign origin has one and fails the origin check.
func (w *WebView) denyCall(c call, origin string) string {
	switch {
	case c.token != w.token:
		return "the call carries no valid token: only the page loaded in this view may call Go"
	case origin == "":
		return "the origin of the caller is unknown"
	case !w.originAllowed(origin):
		return "origin " + origin + " is not allowed to call Go"
	}
	return ""
}

// withPolicy returns r with the view's policy as its Content-Security-Policy header unless the handler
// set one; a nil response (a 404) and a policy of none stay as they are.
func (w *WebView) withPolicy(r *Response) *Response {
	if r == nil || w.csp == "" {
		return r
	}
	for k := range r.Headers {
		if strings.EqualFold(k, "Content-Security-Policy") {
			return r
		}
	}
	h := make(map[string]string, len(r.Headers)+1)
	for k, v := range r.Headers {
		h[k] = v
	}
	h["Content-Security-Policy"] = w.csp
	cp := *r
	cp.Headers = h
	return &cp
}
