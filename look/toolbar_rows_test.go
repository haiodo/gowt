package look

import "testing"

// TestBarRowsOf reads the fallback bar geometry off BarRowsOf, without a window: every row of
// SetToolbar items sits in the header of the card of its own pane, and the panes are inset from the
// window edges as on macOS.
func TestBarRowsOf(t *testing.T) {
	m := BarMetrics{
		Client:     [4]int32{0, 0, 1180, 760},
		CardTop:    paneCardInset,
		SideWidth:  240,
		InspWidth:  260,
		SideInset:  paneCardInset,
		InspInset:  paneCardInset,
		SideShown:  true,
		InspShown:  true,
		BarHeight:  44,
		StripWidth: 150,
	}
	got := BarRowsOf(m)

	checks := []struct {
		name string
		row  [4]int32
		card [4]int32
	}{
		{"side row in the sidebar card", got.Side, got.Sidebar},
		{"strip in the inspector card", got.Strip, got.Inspector},
		{"bar in the content column", got.Bar, got.Content},
	}
	for _, c := range checks {
		if c.row[1] < c.card[1] {
			t.Errorf("%s: row top %d above the card top %d", c.name, c.row[1], c.card[1])
		}
		if c.row[0] < c.card[0] || c.row[0]+c.row[2] > c.card[0]+c.card[2] {
			t.Errorf("%s: row x %d..%d outside the card x %d..%d", c.name, c.row[0], c.row[0]+c.row[2], c.card[0], c.card[0]+c.card[2])
		}
		if c.row[1]+c.row[3] > c.card[1]+c.card[3] {
			t.Errorf("%s: row bottom %d below the card bottom %d", c.name, c.row[1]+c.row[3], c.card[1]+c.card[3])
		}
	}
	if got.Sidebar == ([4]int32{}) || got.Inspector == ([4]int32{}) || got.Content == ([4]int32{}) {
		t.Fatalf("panes %+v, want all three", got)
	}
	if in := got.Sidebar[0] - m.Client[0]; in != paneCardInset {
		t.Errorf("sidebar inset %d, want %d", in, paneCardInset)
	}
	if in := m.Client[0] + m.Client[2] - (got.Inspector[0] + got.Inspector[2]); in != paneCardInset {
		t.Errorf("inspector inset %d, want %d", in, paneCardInset)
	}
	if got.Bar[1] != got.Content[1] || got.Bar[0] != got.Content[0] || got.Bar[2] != got.Content[2] {
		t.Errorf("bar %v not in the content column %v", got.Bar, got.Content)
	}
	if got.Sidebar[2] != m.SideWidth || got.Inspector[2] != m.InspWidth {
		t.Errorf("pane widths %d and %d, want %d and %d", got.Sidebar[2], got.Inspector[2], m.SideWidth, m.InspWidth)
	}
	if x := m.SideInset + m.SideWidth + sidebarDivider(); got.Content[0] != x {
		t.Errorf("content starts at %d, want %d", got.Content[0], x)
	}
	if got.Inspector[0]+got.Inspector[2] > m.Client[0]+m.Client[2] {
		t.Errorf("inspector ends at %d, past the window edge %d", got.Inspector[0]+got.Inspector[2], m.Client[0]+m.Client[2])
	}
	t.Logf("1180x760: sidebar %v side row %v, inspector %v strip %v, content %v bar %v",
		got.Sidebar, got.Side, got.Inspector, got.Strip, got.Content, got.Bar)
}

// TestBarRowsOfHiddenInspector pins the strip at the end of the bar while the inspector is hidden, the
// way barTop places it, and leaves the sidebar out of the layout while it is hidden.
func TestBarRowsOfHiddenInspector(t *testing.T) {
	m := BarMetrics{
		Client:     [4]int32{0, 0, 1000, 700},
		CardTop:    paneCardInset,
		SideWidth:  200,
		SideInset:  paneCardInset,
		InspInset:  paneCardInset,
		SideShown:  true,
		BarHeight:  40,
		StripWidth: 120,
	}
	got := BarRowsOf(m)
	if got.Inspector != ([4]int32{}) {
		t.Errorf("inspector %v, want none", got.Inspector)
	}
	if got.Strip[0]+got.Strip[2] != got.Content[0]+got.Content[2] || got.Strip[1] != got.Content[1] {
		t.Errorf("strip %v is not at the end of the content column %v", got.Strip, got.Content)
	}
	if got.Bar[2]+got.Strip[2] != got.Content[2] {
		t.Errorf("bar %v and strip %v do not fill the content column %v", got.Bar, got.Strip, got.Content)
	}
	if got.Side[1] != got.Sidebar[1] {
		t.Errorf("side row top %d, want the sidebar card top %d", got.Side[1], got.Sidebar[1])
	}

	m.SideShown = false
	got = BarRowsOf(m)
	if got.Sidebar != ([4]int32{}) || got.Side != ([4]int32{}) {
		t.Errorf("sidebar %v and side row %v, want none", got.Sidebar, got.Side)
	}
	if got.Content[0] != m.Client[0] || got.Content[2] != m.Client[2] {
		t.Errorf("content %v, want the whole width of the client %v", got.Content, m.Client)
	}
	if got.Bar[1] != m.Client[1]+m.CardTop {
		t.Errorf("bar top %d, want the card inset %d below the window", got.Bar[1], m.CardTop)
	}
}

// TestHeaderRowInsets reserves the row height only in the panes that have a fallback bar row: the
// content bar when built, the sidebar and inspector with their own rows; a hidden inspector's strip
// rides over the content column and shares its top margin.
func TestHeaderRowInsets(t *testing.T) {
	for _, c := range []struct {
		contentH, sideH, stripH         int32
		inspShown                       bool
		wantContent, wantSide, wantInsp int32
	}{
		{0, 0, 0, false, 0, 0, 0},
		{0, 44, 0, false, 0, 44, 0},
		{44, 44, 0, false, 44, 44, 0},
		{44, 0, 0, true, 44, 0, 0},
		{0, 0, 44, true, 0, 0, 44},
		{0, 0, 44, false, 44, 0, 44},
		{44, 44, 44, true, 44, 44, 44},
	} {
		content, side, insp := headerRowInsets(c.contentH, c.sideH, c.stripH, c.inspShown)
		if content != c.wantContent || side != c.wantSide || insp != c.wantInsp {
			t.Errorf("content=%d side=%d strip=%d shown=%v: insets %d %d %d, want %d %d %d",
				c.contentH, c.sideH, c.stripH, c.inspShown, content, side, insp, c.wantContent, c.wantSide, c.wantInsp)
		}
	}
}

// TestLayoutFramesMatchBarRowsOf runs the layout frame helpers and BarRowsOf on the same numbers:
// the pane cards and the bar rows must be the same rectangles.
func TestLayoutFramesMatchBarRowsOf(t *testing.T) {
	const x, y, w, h, barH, stripW = int32(0), int32(0), int32(1180), int32(760), int32(44), int32(150)
	for _, sideShown := range []bool{true, false} {
		for _, inspShown := range []bool{true, false} {
			l := &paneLayout{}
			l.side = &pane{l: l, kind: sidebarPane, width: 240, hidden: !sideShown}
			l.insp = &pane{l: l, kind: inspectorPane, width: 260, hidden: !inspShown}
			top := cardTop() + barH
			sb, ct, ib, _, _, _, _ := l.cardFrames(x, y, w, h, top)
			cardTopY := top
			if paneHeaderRows() {
				cardTopY = cardTop()
			}
			m := BarMetrics{
				Client: [4]int32{x, y, w, h}, CardTop: cardTopY, SideWidth: 240, InspWidth: 260,
				SideInset: sidebarInset(), InspInset: inspectorInset(),
				SideShown: sideShown, InspShown: inspShown, BarHeight: barH, StripWidth: stripW,
			}
			got := BarRowsOf(m)
			if sideShown && sb != got.Sidebar {
				t.Errorf("side=%v insp=%v: layout sidebar %v, BarRowsOf %v", sideShown, inspShown, sb, got.Sidebar)
			}
			if inspShown && ib != got.Inspector {
				t.Errorf("side=%v insp=%v: layout inspector %v, BarRowsOf %v", sideShown, inspShown, ib, got.Inspector)
			}
			if ct != got.Content {
				t.Errorf("side=%v insp=%v: layout content %v, BarRowsOf %v", sideShown, inspShown, ct, got.Content)
			}
			if !paneHeaderRows() {
				continue
			}
			rowY := y + cardTop()
			bar, side, strip := barRowFrames(rowY, ct, sb, ib, barH, stripW)
			if bar != got.Bar || side != got.Side || strip != got.Strip {
				t.Errorf("side=%v insp=%v: rows %v %v %v, BarRowsOf %v %v %v",
					sideShown, inspShown, bar, side, strip, got.Bar, got.Side, got.Strip)
			}
			if sideShown && got.Side[1] != got.Sidebar[1] {
				t.Errorf("side=%v insp=%v: side row y %d, want the sidebar card top %d", sideShown, inspShown, got.Side[1], got.Sidebar[1])
			}
			if inspShown && got.Strip[1] != got.Inspector[1] {
				t.Errorf("side=%v insp=%v: strip y %d, want the inspector card top %d", sideShown, inspShown, got.Strip[1], got.Inspector[1])
			}
			if got.Bar[1] != got.Content[1] || got.Bar[1] != y+cardTop() {
				t.Errorf("side=%v insp=%v: bar y %d, want the card top %d (content card %d)",
					sideShown, inspShown, got.Bar[1], y+cardTop(), got.Content[1])
			}
		}
	}
}

// TestDefaultLayoutHeaderCards pins the only layout on the header-row systems: a zero-value
// paneLayout uses header rows and starts its cards at cardTop, without the macOS flags.
func TestDefaultLayoutHeaderCards(t *testing.T) {
	var none *paneLayout
	if got := none.fullSidebar(); got != paneHeaderRows() {
		t.Errorf("nil layout fullSidebar %v, want %v", got, paneHeaderRows())
	}
	if got := none.fullContent(); got != paneHeaderRows() {
		t.Errorf("nil layout fullContent %v, want %v", got, paneHeaderRows())
	}
	if got := none.fullInspectorContent(); got != paneHeaderRows() {
		t.Errorf("nil layout fullInspectorContent %v, want %v", got, paneHeaderRows())
	}
	l := &paneLayout{}
	if l.fullSidebar() != paneHeaderRows() || l.fullContent() != paneHeaderRows() || l.fullInspectorContent() != paneHeaderRows() {
		t.Fatalf("zero layout: fullSidebar %v fullContent %v fullInspectorContent %v, want %v",
			l.fullSidebar(), l.fullContent(), l.fullInspectorContent(), paneHeaderRows())
	}
	if !paneHeaderRows() {
		return
	}
	const x, y, w, h, barH = int32(0), int32(0), int32(1180), int32(760), int32(44)
	l.side = &pane{l: l, kind: sidebarPane, width: 240}
	l.insp = &pane{l: l, kind: inspectorPane, width: 260}
	sb, ct, ib, _, _, _, _ := l.cardFrames(x, y, w, h, cardTop()+barH)
	if sb[1] != y+cardTop() || ct[1] != y+cardTop() || ib[1] != y+cardTop() {
		t.Errorf("card tops: sidebar %d, content %d, inspector %d, want cardTop %d", sb[1], ct[1], ib[1], y+cardTop())
	}
}
