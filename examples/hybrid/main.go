// Command hybrid is a hybrid app: the native SWT tree on the left picks a document and sends it to
// the page with Emit, and the page saves the document back through a named call, which retitles the
// window and fills the tree's Recent branch; a second call returns the recent list to the page.
// The page itself comes from embed.FS over app://, so there is no local server.
package main

import (
	"embed"
	"fmt"
	"log"
	"net/url"
	"path"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/webview"
)

//go:embed page/index.html page/app.js
var pageFiles embed.FS

// document is one item of the tree and one article of the page. Group is the tree branch; it is not
// sent to the page.
type document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Group string `json:"-"`
}

// saveRequest is the page's save call: the id of the document to save.
type saveRequest struct {
	ID string `json:"id"`
}

// saveReply is what the page gets back: the title of the saved document, so the page needs no second
// call to learn it.
type saveReply struct {
	Title string `json:"title"`
}

var documents = []document{
	{ID: "welcome", Group: "Docs", Title: "Welcome",
		Body: "This window is half native, half web.\n\n" +
			"The list on the left is an SWT Tree built by gowt. Picking a leaf sends the document to\n" +
			"the page with Emit, and the page renders it on the right.\n\n" +
			"Save retitles the window and adds the document to the Recent branch of the tree. Both\n" +
			"sides see the same change, and neither one reloads the other."},
	{ID: "tree", Group: "Docs", Title: "The native tree",
		Body: "The tree owns the list of documents: two branches, Docs and Web, and a Recent branch\n" +
			"that the page fills by saving.\n\n" +
			"Each leaf carries the document id in Node.SetData, so a text change never breaks the\n" +
			"link between a node and its document. A branch has no data, and selecting it does\n" +
			"nothing."},
	{ID: "page", Group: "Docs", Title: "The page",
		Body: "The page is a small article view with a Save button and the list of recent saves.\n\n" +
			"gowt.on(\"doc\") receives the document Go emitted. gowt.invoke(\"save\", {id}) asks Go\n" +
			"to save it, and gowt.invoke(\"recent\") reads the list back. No Eval is needed: the page\n" +
			"and Go talk through named calls and events only."},
	{ID: "notes", Group: "Docs", Title: "Notes",
		Body: "A hybrid screen is worth it when one part is already a web page: a report, a chart,\n" +
			"a form built with a web toolkit. The chrome around it - the document list, the save\n" +
			"state, the window title - stays native, so it looks and behaves like the rest of the\n" +
			"desktop."},
	{ID: "scheme", Group: "Web", Title: "The app:// scheme",
		Body: "HandleScheme serves page/index.html and page/app.js from the binary over app://localhost/.\n" +
			"The files live in embed.FS, so the program ships as one executable.\n\n" +
			"The default Content-Security-Policy lets the page run a script of its own scheme and no\n" +
			"inline one, which is why the handlers are in app.js and not in the markup."},
	{ID: "security", Group: "Web", Title: "Page security",
		Body: "Only a page the app serves may call Go. Every call carries a random token that the\n" +
			"top frame was given, and a page from another origin would need WebView.AllowOrigin\n" +
			"before its calls reached a handler.\n\n" +
			"Here both directions stay inside app://: the tree emits into the page, and the page\n" +
			"invokes the two handlers registered before the first load."},
}

func main() {
	err := gowt.Run(run)
	if err != nil {
		log.Fatal(err)
	}
}

func run(app *gowt.App) {
	byID := make(map[string]document, len(documents))
	for _, d := range documents {
		byID[d.ID] = d
	}

	var wv *webview.WebView
	var host *gowt.Panel
	var tree *gowt.TreeView
	var recentNode, first *gowt.Node
	var w *gowt.Window
	current := documents[0].ID
	var recentIDs []string

	// show makes id the current document: the window title follows it and the page gets it as a
	// named event. Before the view exists (and before the page subscribed) Emit has nobody to
	// reach; OnNavigationFinished calls show again once the page is there.
	show := func(id string) {
		d, ok := byID[id]
		if !ok {
			return
		}
		current = id
		w.SetTitle("Hybrid: " + d.Title)
		if wv != nil {
			wv.Emit("doc", d)
		}
	}

	// remember moves id to the front of the recent list and rebuilds the tree branch from it, so
	// the native Recent branch and the page's list come from the same slice.
	remember := func(id string) {
		kept := []string{id}
		for _, x := range recentIDs {
			if x != id && len(kept) < 5 {
				kept = append(kept, x)
			}
		}
		recentIDs = kept
		for _, n := range recentNode.Children() {
			n.Remove()
		}
		for _, x := range recentIDs {
			recentNode.Node(byID[x].Title).SetData(x)
		}
		recentNode.SetExpanded(true)
	}

	w = app.Window("Hybrid: native tree and web page",
		gowt.Split(gowt.Grow(), gowt.Divider(),
			gowt.Init(func(s *gowt.SplitView) { s.SetWeights(1, 4) }),
			gowt.Tree(gowt.NoBorder(), gowt.Ref(&tree),
				gowt.Init(func(t *gowt.TreeView) {
					branch := t.Node("Docs")
					for _, d := range documents {
						if d.Group != "Docs" {
							continue
						}
						n := branch.Node(d.Title)
						n.SetData(d.ID)
						if first == nil {
							first = n
						}
					}
					branch.SetExpanded(true)
					web := t.Node("Web")
					for _, d := range documents {
						if d.Group != "Web" {
							continue
						}
						web.Node(d.Title).SetData(d.ID)
					}
					web.SetExpanded(true)
					recentNode = t.Node("Recent")
				}),
				gowt.OnSelect(func(n *gowt.Node) {
					if n == nil {
						return
					}
					if id, ok := n.Data().(string); ok {
						show(id)
					}
				})),
			gowt.Fill(gowt.Ref(&host))))
	w.SetSize(920, 580)

	var err error
	wv, err = webview.New(host, webview.Options{Inspectable: true})
	if err != nil {
		// For example no WebKitGTK on Linux or no WebView2 Runtime on Windows.
		log.Printf("hybrid: no web view: %v", err)
		w.Show()
		return
	}

	save := func(req saveRequest) (saveReply, error) {
		d, ok := byID[req.ID]
		if !ok {
			return saveReply{}, fmt.Errorf("no document %q", req.ID)
		}
		current = d.ID
		w.SetTitle("Hybrid: " + d.Title + " (saved)")
		remember(d.ID)
		return saveReply{Title: d.Title}, nil
	}
	recentList := func(struct{}) ([]string, error) {
		titles := make([]string, len(recentIDs))
		for i, id := range recentIDs {
			titles[i] = byID[id].Title
		}
		return titles, nil
	}

	wv.OnNavigationFinished = func(string) { show(current) }
	wv.OnNavigationFailed = func(u string, err error) { log.Printf("hybrid: %s: %v", u, err) }
	check := func(err error) {
		if err != nil {
			log.Printf("hybrid: %v", err)
		}
	}
	check(wv.HandleScheme("app", servePage))
	check(webview.Handle(wv, "save", save))
	check(webview.Handle(wv, "recent", recentList))

	w.Show()
	wv.Navigate("app://localhost/")
	tree.Select(first)
}

// servePage answers app://localhost/ with the embedded interface. The page keeps its script in
// app.js because the default policy runs no inline script.
func servePage(r webview.Request) *webview.Response {
	u, err := url.Parse(r.URL)
	if err != nil {
		return nil
	}
	name := path.Base(u.Path)
	if name == "/" || name == "." {
		name = "index.html"
	}
	mimeType := map[string]string{"index.html": "text/html", "app.js": "text/javascript"}[name]
	if mimeType == "" {
		return nil
	}
	body, err := pageFiles.ReadFile("page/" + name)
	if err != nil {
		return nil
	}
	return &webview.Response{MimeType: mimeType, Body: body}
}
