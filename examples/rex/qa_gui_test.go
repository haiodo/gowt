package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/qatest"
	"github.com/haiodo/gowt/swt"
)

// TestMain builds the app with the QA server (-tags gowtqa); opening windows needs GOWT_GUI_TEST=1.
func TestMain(m *testing.M) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		os.Exit(m.Run())
	}
	if bin := os.Getenv("GOWT_QA_APP"); bin != "" {
		qatest.Main(m, bin)
	}
	dir, err := os.MkdirTemp("", "qarex")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "app")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-tags", "gowtqa", "-o", bin, ".").CombinedOutput(); err != nil {
		println(string(out))
		os.Exit(1)
	}
	qatest.Main(m, bin)
}

func TestSidebarToolbarSlotWidths(t *testing.T) {
	for _, tc := range []struct {
		width, viewer, slots int
		min                  int
	}{
		{300, 36, 3, 204},
		{300, 44, 2, 228},
		{280, 36, 3, 204},
		{280, 44, 2, 228},
		{260, 36, 2, 204},
		{260, 44, 1, 228},
		{220, 36, 1, 204},
		{220, 44, 1, 228},
		{216, 36, 1, 204},
		{216, 44, 1, 228},
		{200, 36, 1, 204},
		{200, 44, 1, 228},
	} {
		if got := sidebarMinWidth(tc.viewer); got != tc.min {
			t.Errorf("viewer %d: minimum %d, want %d", tc.viewer, got, tc.min)
		}
		effective := max(tc.width, tc.min)
		if got := sidebarToolbarSlots(effective, tc.viewer); got != tc.slots {
			t.Errorf("width %d viewer %d: slots %d, want %d", tc.width, tc.viewer, got, tc.slots)
		}
	}
	if got := sidebarToolbarSlots(204, 36); got != 1 {
		t.Errorf("sash minimum keeps %d slots, want More", got)
	}
	for _, tc := range []struct{ viewer, initial int }{{36, 276}, {44, 316}} {
		if got := sidebarInitialWidth(tc.viewer); got != tc.initial {
			t.Errorf("viewer %d: initial width %d, want %d", tc.viewer, got, tc.initial)
		}
		if got := sidebarToolbarSlots(tc.initial, tc.viewer); got != 3 {
			t.Errorf("viewer %d: initial slots %d, want 3", tc.viewer, got)
		}
	}
	if got := sidebarToolbarSlots(33, 36); got != 0 {
		t.Errorf("hide animation below the minimum keeps %d slots, want 0", got)
	}
}

// TestSidebarStates checks the staged toolbar overflow, the hidden state and the narrow right pane.
func TestSidebarStates(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1 to open windows")
	}
	app := qatest.App(t)
	app.Settle()
	expanded := app.Shot("rex-expanded")
	for _, id := range []string{"toolbar-eye", "toolbar-command", "toolbar-plus"} {
		if !app.Find(qa.ID(id)).Exists() {
			t.Errorf("the expanded toolbar has no %s", id)
		}
	}
	if app.Find(qa.ID("more")).Exists() {
		t.Error("the expanded toolbar shows More without overflow")
	}

	divider := 0
	for _, width := range []int{300, 280, 260, 220, 200} {
		app.State("sidebar-width", "width", width)
		app.Settle()
		app.Shot(fmt.Sprintf("rex-width-%d", width))
		checkToolbar(t, app, width, &divider)
	}

	app.State("sidebar-width", "width", 100)
	app.Settle()
	app.Shot("rex-width-min")
	checkToolbar(t, app, 200, &divider)
	app.State("sidebar-width", "width", 220)
	app.Settle()
	checkToolbar(t, app, 220, &divider)
	app.Find(qa.ID("more")).Click()
	app.Settle()
	for _, title := range []string{"Activity", "Commands", "New Session"} {
		if !app.Find(qa.Text(title)).Exists() {
			t.Errorf("the More popup has no %s", title)
		}
	}
	app.Shot("rex-more-popup")
	app.Key("Esc")

	app.State("sidebar-width", "width", 260)
	app.Settle()
	narrowSplit(t, app)
	app.Settle()
	app.Shot("rex-right-narrow")
	checkRightPane(t, app)
	app.State("split", "left", 50, "right", 50)
	app.Settle()
	app.Shot("rex-right-normal")
	checkRightPane(t, app)

	app.State("toggle-sidebar")
	time.Sleep(40 * time.Millisecond)
	mid := app.Shot("rex-mid")
	checkMoreInside(t, app)
	app.Eventually(2*time.Second, func() (any, bool) {
		sidebar := app.Find(qa.ID("rex-sidebar")).Nodes()
		return sidebar, len(sidebar) == 0 || !sidebar[0].Visible
	})
	app.Settle()
	collapsed := app.Shot("rex-collapsed")
	if visible(app.Find(qa.Text("~Show Activity"))) {
		t.Errorf("the collapsed toolbar still has the wide items")
	}
	for _, id := range []string{"more", "toolbar-eye", "toolbar-command", "toolbar-plus"} {
		if visible(app.Find(qa.ID(id))) {
			t.Errorf("the hidden sidebar keeps %s", id)
		}
	}
	toggles := app.Find(qa.ID("toggle-sidebar")).Nodes()
	if len(toggles) != 1 {
		t.Fatalf("the hidden sidebar has %d toggles, want 1", len(toggles))
	}
	toggle := toggles[0].Bounds
	card := app.Find(qa.ID("codex-card")).Node().Bounds
	tab := app.Find(qa.ID("codex-tab")).Node().Bounds
	y := toggle[1] + toggle[3]/2
	if !toggles[0].Visible || toggle[2] <= 0 || toggle[3] <= 0 || toggle[0] < card[0] ||
		y < tab[1] || y >= tab[1]+tab[3] || toggle[0]+toggle[2] > tab[0] {
		t.Fatalf("sidebar toggle %v is outside the Codex header before tab %v in card %v", toggle, tab, card)
	}
	t.Logf("shots: %s, %s, %s", expanded, mid, collapsed)
}

func TestSidebarHideShowRestoresToolbar(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1 to open windows")
	}
	app := qatest.App(t)
	divider := 0
	for _, width := range []int{300, 260, 220} {
		app.State("sidebar-width", "width", width)
		app.Settle()
		checkToolbar(t, app, width, &divider)
	}
	settledWidth := 0
	if err := json.Unmarshal(app.State("sidebar-metrics"), &settledWidth); err != nil {
		t.Fatal(err)
	}
	before := map[string][4]int{}
	for _, id := range []string{"toggle-sidebar", "toolbar-eye", "toolbar-command", "toolbar-plus", "more"} {
		if e := app.Find(qa.ID(id)); visible(e) {
			before[id] = e.Node().Bounds
		}
	}
	app.Shot("rex-hide-show-before")
	for cycle := 1; cycle <= 3; cycle++ {
		if cycle == 1 {
			app.State("appearance", "mode", "dark")
			app.Settle()
		}
		app.State("toggle-sidebar")
		if cycle == 1 {
			time.Sleep(40 * time.Millisecond)
		} else {
			app.Eventually(3*time.Second, func() (any, bool) {
				x := app.Find(qa.ID("rex-content")).Node().Bounds[0]
				return x, x == 0
			})
			app.Settle()
		}
		app.State("toggle-sidebar")
		app.Eventually(3*time.Second, func() (any, bool) {
			width := 0
			if err := json.Unmarshal(app.State("sidebar-metrics"), &width); err != nil {
				t.Fatal(err)
			}
			return width, width == settledWidth
		})
		app.Settle()
		if cycle == 1 {
			app.State("appearance", "mode", "light")
			app.Settle()
		}
		app.Shot(fmt.Sprintf("rex-hide-show-after-%d", cycle))
		checkToolbar(t, app, 220, &divider)
		if cycle == 1 {
			app.State("sidebar-width", "width", 300)
			app.Settle()
			checkToolbar(t, app, 300, &divider)
			app.Shot("rex-hide-show-wide")
			app.State("sidebar-width", "width", 220)
			app.Settle()
			checkToolbar(t, app, 220, &divider)
		}
		for id, want := range before {
			e := app.Find(qa.ID(id))
			if !visible(e) {
				t.Errorf("Hide -> Show cycle %d lost %s at width 220", cycle, id)
				continue
			}
			got := e.Node().Bounds
			if got[0] < want[0]-1 || got[0] > want[0]+1 || got[1] < want[1]-1 || got[1] > want[1]+1 || got[2] != want[2] || got[3] != want[3] {
				t.Errorf("Hide -> Show cycle %d moved %s from %v to %v", cycle, id, want, got)
			}
		}
	}
	app.State("appearance", "mode", "system")
	app.Settle()
}

func checkToolbar(t *testing.T, app *qatest.Client, width int, divider *int) {
	t.Helper()
	edge := app.Find(qa.ID("rex-content")).Node().Bounds[0]
	raw := app.State("sidebar-metrics")
	actualWidth := 0
	if err := json.Unmarshal(raw, &actualWidth); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		if edge != actualWidth {
			t.Errorf("width %d: content starts at %d, sidebar width %d", width, edge, actualWidth)
		}
	} else {
		if *divider == 0 {
			*divider = edge - actualWidth
		}
		if want := actualWidth + *divider; edge != want {
			t.Errorf("width %d: content starts at %d, want sidebar %d plus divider %d", width, edge, actualWidth, *divider)
		}
	}
	want := []string{"toggle-sidebar", "more"}
	if runtime.GOOS == "darwin" {
		viewer := app.Find(qa.ID("toggle-sidebar")).Node().Bounds[2]
		slots := sidebarToolbarSlots(actualWidth, viewer)
		want = []string{"toggle-sidebar"}
		switch slots {
		case 3:
			want = append(want, "toolbar-eye", "toolbar-command", "toolbar-plus")
		case 2:
			want = append(want, "toolbar-eye", "more")
		case 1:
			want = append(want, "more")
		}
	}
	for _, id := range []string{"toggle-sidebar", "toolbar-eye", "toolbar-command", "toolbar-plus", "more"} {
		e := app.Find(qa.ID(id))
		has := e.Exists()
		if runtime.GOOS == "darwin" && has != contains(want, id) {
			t.Errorf("width %d: %s present %v, want %v", width, id, has, contains(want, id))
		}
		if has {
			b := e.Node().Bounds
			if right := b[0] + b[2]; right > edge+2 {
				t.Errorf("width %d: %s right %d, sidebar edge %d", width, id, right, edge)
			}
		}
	}
	if runtime.GOOS != "darwin" {
		return
	}
	hide := app.Find(qa.ID("toggle-sidebar")).Node().Bounds
	if hide[0] < 0 || hide[2] <= 0 || hide[0]+hide[2] > edge {
		t.Errorf("width %d: Hide is clipped at %v, sidebar edge %d", width, hide, edge)
	}
	lastRight := 0
	for i, id := range want {
		b := app.Find(qa.ID(id)).Node().Bounds
		if b[0] < 0 || b[2] <= 0 || b[3] <= 0 || b[0]+b[2] > edge+2 {
			t.Errorf("width %d: %s is clipped at %v, sidebar edge %d", width, id, b, edge)
		}
		if i > 0 {
			previous := app.Find(qa.ID(want[i-1])).Node().Bounds
			if b[0] < previous[0]+previous[2] {
				t.Errorf("width %d: %s at %v crosses %s at %v", width, id, b, want[i-1], previous)
			}
		}
		if id != "toggle-sidebar" {
			lastRight = b[0] + b[2]
		}
	}
	if lastRight != 0 {
		t.Logf("toolbar width %d: sidebar %d, trailing right %d, gap %d", width, actualWidth, lastRight, edge-lastRight)
		wantGap := 4
		if gap := edge - lastRight; gap < wantGap-1 || gap > wantGap+1 {
			t.Errorf("width %d: trailing item ends %d points from the sidebar edge, want native padding %d", width, gap, wantGap)
		}
	}
}

// visible tells a shown widget from one the fallback toolbar keeps, hidden, for the wide variant.
func visible(e *qatest.Element) bool {
	for _, n := range e.Nodes() {
		if n.Visible {
			return true
		}
	}
	return false
}

// narrowSplit leaves the right pane about 200 points wide, the room its header needs: a fixed
// percentage splits it too thin on a small screen.
func narrowSplit(t *testing.T, app *qatest.Client) {
	t.Helper()
	width := app.Find(qa.ID("rex-split")).Node().Bounds[2]
	right := min(50, max(20, 100*200/max(width, 1)))
	app.State("split", "left", 100-right, "right", right)
}

func checkMoreInside(t *testing.T, app *qatest.Client) {
	t.Helper()
	edge := app.Find(qa.ID("rex-content")).Node().Bounds[0]
	if e := app.Find(qa.ID("more")); e.Exists() {
		b := e.Node().Bounds
		if right := b[0] + b[2]; right > edge+2 {
			t.Errorf("mid-animation: More right %d, sidebar edge %d", right, edge)
		}
	}
}

func checkRightPane(t *testing.T, app *qatest.Client) {
	t.Helper()
	pane := app.Find(qa.ID("shell-pane")).Node().Bounds
	right := pane[0] + pane[2]
	last := 0
	for _, id := range []string{"shell-split", "open-settings-right", "shell-close"} {
		e := app.Find(qa.ID(id))
		if !e.Exists() {
			t.Errorf("right pane: %s is missing", id)
			continue
		}
		n := e.Node()
		b := n.Bounds
		if !n.Visible || b[2] <= 0 || b[3] <= 0 || b[0] < pane[0] || b[0]+b[2] > right {
			t.Errorf("right pane %v: %s at %v leaves the pane", pane, id, b)
		}
		if b[0] < last {
			t.Errorf("right pane: %s at %v crosses the previous button", id, b)
		}
		last = b[0] + b[2]
	}
	if gap := right - last; gap < 0 || gap > 14 {
		t.Errorf("right pane %v: the last button ends %d points from the edge", pane, gap)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// The document titles stay selectable through QA even while their native title is hidden.
func TestTitleVisibilityQA(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1 to open windows")
	}
	app := qatest.App(t)
	app.Settle()
	t.Logf("Rex shot: %s", app.ShotTitle("rex-title", "Rex"))
	app.Find(qa.ID("open-settings-sidebar")).Click()
	app.Settle()
	t.Logf("Preferences shot: %s", app.ShotTitle("preferences-title", "Preferences"))
}

type sashState struct {
	X     int `json:"x"`
	Inset int `json:"inset"`
}

func sendSash(t *testing.T, app *qatest.Client, event int32, x int) sashState {
	t.Helper()
	raw := app.State("sidebar-sash", "event", event, "x", x)
	var state sashState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestSidebarDragToEdgeKeepsMore(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1 to open windows")
	}
	app := qatest.App(t)
	app.Settle()
	sendSash(t, app, swt.MouseDown, 0)
	state := sendSash(t, app, swt.Selection, 0)
	sendSash(t, app, swt.MouseUp, 0)
	app.Settle()
	raw := app.State("sidebar-metrics")
	width := 0
	if err := json.Unmarshal(raw, &width); err != nil {
		t.Fatal(err)
	}
	viewer := app.Find(qa.ID("toggle-sidebar")).Node().Bounds[2]
	t.Logf("after drag: sash %d, sidebar width %d, viewer %d", state.X, width, viewer)
	if width < 200 {
		t.Fatalf("sidebar width %d is below the drag minimum 200", width)
	}
	more := app.Find(qa.ID("more"))
	if more.Exists() {
		t.Logf("More node: %+v", more.Node())
	} else {
		t.Errorf("drag to the edge lost More at sidebar width %d", width)
	}
	divider := 0
	checkToolbar(t, app, width, &divider)
	app.Shot("rex-drag-to-edge")
	sendSash(t, app, swt.MouseDown, 0)
	state = sendSash(t, app, swt.Selection, 210)
	sendSash(t, app, swt.MouseUp, 210)
	app.Settle()
	t.Logf("drag back: sash %d, More %v", state.X, app.Find(qa.ID("more")).Node().Bounds)
	checkToolbar(t, app, 205, &divider)
	app.Shot("rex-drag-back-from-edge")
}

// TestSidebarDragTitle delivers the same MouseDown, Selection and MouseUp events as a sidebar sash.
// While visible, the title stays at the card edge and therefore follows every drag step in that frame;
// releasing the button changes neither its inset nor its screen position.
func TestSidebarDragTitle(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1 to open windows")
	}
	app := qatest.App(t)
	app.Settle()
	down := sendSash(t, app, swt.MouseDown, 0)
	app.Shot("drag-before")
	tabX := func() int { return app.Find(qa.ID("codex-tab")).Node().Bounds[0] }
	previousCard := tabX()
	previousTitle := previousCard + 6 + down.Inset
	last := down
	for _, step := range []struct{ delta, move int }{{-20, -20}, {-40, -20}} {
		delta := step.delta
		last = sendSash(t, app, swt.Selection, down.X+delta)
		divider := 0
		checkToolbar(t, app, last.X, &divider)
		card := tabX()
		title := card + 6 + last.Inset
		t.Logf("drag %d: sash %d, card %d, inset %d, title %d", delta, last.X, card, last.Inset, title)
		if card-previousCard != step.move {
			t.Errorf("drag %d: card moved by %d, want %d", delta, card-previousCard, step.move)
		}
		if last.Inset != 0 {
			t.Errorf("drag %d: title inset %d, want 0 while the sidebar is visible", delta, last.Inset)
		}
		if title != card+6 {
			t.Errorf("drag %d: title %d, card edge title %d", delta, title, card+6)
		}
		app.Shot(fmt.Sprintf("drag-%d", -delta))
		previousCard, previousTitle = card, title
	}
	up := sendSash(t, app, swt.MouseUp, down.X-40)
	upTitle := tabX() + 6 + up.Inset
	app.Shot("drag-after")
	if up.Inset != last.Inset || upTitle != previousTitle {
		t.Errorf("mouse up jumped the title: before inset %d title %d, after inset %d title %d", last.Inset, previousTitle, up.Inset, upTitle)
	}
}

// cardShown reports whether the control with id is on screen.
func cardShown(app *qatest.Client, id string) bool {
	for _, n := range app.Find(qa.ID(id)).Nodes() {
		if n.Visible {
			return true
		}
	}
	return false
}

// Up and Down walk the settings categories: the group, space and caption rows are skipped, the page
// and the selection follow, and the ends do not wrap. The list takes the focus when the window opens,
// so the arrows work without a click first.
func TestSettingsUpDown(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1 to open windows")
	}
	app := qatest.App(t)
	app.Settle()
	app.Find(qa.ID("open-settings-sidebar")).Click()
	app.Settle()
	list := app.Find(qa.ID("settings-list"))
	if !list.Node().Focused {
		t.Fatalf("the settings list has no focus after the window opened")
	}
	for _, c := range []struct{ keys, want string }{
		{"Down", "Remote Hosts"},
		{"Down", "Interface"},
		{"Up", "Remote Hosts"},
		{"Up", "General"},
	} {
		app.Key(c.keys)
		app.Settle()
		if !app.Find(qa.Text(c.want)).Exists() {
			t.Errorf("%s: no %q page title", c.keys, c.want)
		}
		// The General page is the only one with the Client Info card: the page itself must turn.
		if shown := cardShown(app, "client-info-card"); shown != (c.want == "General") {
			t.Errorf("%s: Client Info card shown %v, want the %q page", c.keys, shown, c.want)
		}
	}
	for range 2 {
		app.Key("Up")
		app.Settle()
	}
	app.Key("Up")
	app.Settle()
	if !app.Find(qa.Text("Server")).Exists() || cardShown(app, "client-info-card") {
		t.Error("Up above the first category wrapped away from Server")
	}
	for range 12 {
		app.Key("Down")
		app.Settle()
	}
	app.Key("Down")
	app.Settle()
	if !app.Find(qa.Text("Developer")).Exists() {
		t.Error("Down past the last category wrapped away from Developer")
	}
	if cardShown(app, "client-info-card") {
		t.Error("Down past the last category left the General page up")
	}
}
