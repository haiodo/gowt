package webview

import "testing"

func TestOriginOf(t *testing.T) {
	cases := map[string]string{
		"app://host/index.html":         "app://host",
		"app://host":                    "app://host",
		"https://Example.COM:443/a?b#c": "https://example.com",
		"http://example.com:80/":        "http://example.com",
		"http://127.0.0.1:8080/page":    "http://127.0.0.1:8080",
		"http://[::1]:8080/page":        "http://[::1]:8080",
		"http://[::1]/page":             "http://[::1]",
		"about:blank":                   "",
		"data:text/html,<b>x</b>":       "",
		"null":                          "",
		"":                              "",
	}
	for raw, want := range cases {
		if got := originOf(raw); got != want {
			t.Errorf("originOf(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestCSPFor(t *testing.T) {
	cases := map[string]string{
		"":                        defaultCSP,
		"none":                    "",
		"NONE":                    "",
		"default-src 'none'":      "default-src 'none'",
		"script-src 'self' 'sha'": "script-src 'self' 'sha'",
	}
	for opt, want := range cases {
		if got := cspFor(opt); got != want {
			t.Errorf("cspFor(%q) = %q, want %q", opt, got, want)
		}
	}
}

func TestWithPolicy(t *testing.T) {
	w := &WebView{csp: defaultCSP}
	own := &Response{Body: []byte("x"), Headers: map[string]string{"content-security-policy": "default-src 'none'"}}
	if got := w.withPolicy(own); got != own {
		t.Error("a response with its own policy was copied")
	}
	plain := &Response{Body: []byte("x")}
	got := w.withPolicy(plain)
	if got.Headers["Content-Security-Policy"] != defaultCSP {
		t.Errorf("policy header = %q, want %q", got.Headers["Content-Security-Policy"], defaultCSP)
	}
	if len(plain.Headers) != 0 {
		t.Errorf("the handler's response was changed: %v", plain.Headers)
	}
	if got.Body == nil || string(got.Body) != "x" {
		t.Errorf("body = %q", got.Body)
	}
	if w.withPolicy(nil) != nil {
		t.Error("a nil response did not stay nil")
	}
	w.csp = ""
	if got := w.withPolicy(&Response{}); len(got.Headers) != 0 {
		t.Errorf("a policy of none added a header: %v", got.Headers)
	}
}

func TestAllowOrigin(t *testing.T) {
	w := &WebView{e: fakeEngine{}}
	for _, origin := range []string{"https://example.com", "https://example.com/", "http://127.0.0.1:8080"} {
		if err := w.AllowOrigin(origin); err != nil {
			t.Errorf("AllowOrigin(%q): %v", origin, err)
		}
	}
	for _, origin := range []string{"", "example.com", "https://example.com/page", "https://example.com?q=1", "https://example.com#f"} {
		if err := w.AllowOrigin(origin); err == nil {
			t.Errorf("AllowOrigin(%q) was accepted", origin)
		}
	}
	for _, origin := range []string{"https://example.com", "http://127.0.0.1:8080"} { // as originOf gives them
		if !w.originAllowed(origin) {
			t.Errorf("allowed origin %q was refused", origin)
		}
	}
	if w.originAllowed("https://other.example") {
		t.Error("an origin the app did not allow was allowed")
	}
	w.e = fakeEngine{started: true}
	if err := w.AllowOrigin("https://late.example"); err == nil {
		t.Error("AllowOrigin after the first load was accepted")
	}
}

// A scheme HandleScheme serves needs no AllowOrigin: it is the page the app loads itself.
func TestSchemeOriginAllowed(t *testing.T) {
	w := &WebView{e: fakeEngine{}}
	if w.originAllowed("app://host") {
		t.Fatal("app:// was allowed before HandleScheme")
	}
	if err := w.HandleScheme("app", func(Request) *Response { return &Response{} }); err != nil {
		t.Fatalf("HandleScheme: %v", err)
	}
	if !w.originAllowed("app://host") || !w.originAllowed("app://other") {
		t.Error("a page of the served scheme was not allowed")
	}
	if w.originAllowed("https://example.com") {
		t.Error("a foreign origin was allowed")
	}
}

func TestDenyCall(t *testing.T) {
	w := &WebView{e: fakeEngine{}, token: "t0", schemes: map[string]bool{"app": true}}
	ok := call{id: 1, name: "echo", token: "t0"}
	cases := []struct {
		name   string
		call   call
		origin string
		want   string
	}{
		{"app page", ok, "app://host", ""},
		{"no token", call{id: 1, name: "echo"}, "app://host", "the call carries no valid token: only the page loaded in this view may call Go"},
		{"wrong token", call{id: 1, name: "echo", token: "x"}, "app://host", "the call carries no valid token: only the page loaded in this view may call Go"},
		{"unknown origin", ok, "", "the origin of the caller is unknown"},
		{"foreign origin", ok, "https://example.com", "origin https://example.com is not allowed to call Go"},
	}
	for _, c := range cases {
		if got := w.denyCall(c.call, c.origin); got != c.want {
			t.Errorf("%s: denyCall = %q, want %q", c.name, got, c.want)
		}
	}
	if err := w.AllowOrigin("https://example.com"); err != nil {
		t.Fatalf("AllowOrigin: %v", err)
	}
	if got := w.denyCall(ok, "https://example.com"); got != "" {
		t.Errorf("an allowed origin was refused: %q", got)
	}
}
