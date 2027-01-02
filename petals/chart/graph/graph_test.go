// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// build is the pipeline with its tests folded.
func build(w, h int) *page {
	n, e := pipeline()
	p := plainPage(w, h, n, e)
	p.m.SetFolded("tests", true)
	return p
}

// at returns where a node is on screen.
func (p *page) at(t *testing.T, key string) image.Rectangle {
	t.Helper()
	r, ok := p.m.arranged().find(key)
	if !ok {
		t.Fatalf("there's no %q", key)
	}
	return r.Sub(p.m.sight(p.now).Min)
}

func (p *page) cursor() string {
	n, ok := p.m.Cursor()
	if !ok {
		return "none"
	}
	return n.key()
}

func (p *page) click(t *testing.T, key string) {
	t.Helper()
	r := p.at(t, key)
	p.mouse(r.Min.X+4, r.Min.Y, down, up)
}

func TestKeys(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		keys []string
		want string
	}{
		"first key":               {[]string{"right"}, "checkout"},
		"along an edge":           {[]string{"home", "right"}, "tests"},
		"down a layer":            {[]string{"home", "right", "down"}, "build"},
		"up a layer":              {[]string{"home", "right", "up"}, "lint"},
		"back":                    {[]string{"home", "right", "right", "left"}, "tests"},
		"nothing that way":        {[]string{"home", "left"}, "checkout"},
		"all the way":             {[]string{"home", "right", "right", "right", "right"}, "production"},
		"last":                    {[]string{"end"}, "production"},
		"in order":                {[]string{"home", ".", ".", "."}, "build"},
		"past the end":            {[]string{"end", "."}, "production"},
		"back in order":           {[]string{"end", ",", ","}, "staging"},
		"cleared":                 {[]string{"home", "esc"}, "none"},
		"open a group":            {[]string{"home", "right", "enter"}, "unit"},
		"unfold":                  {[]string{"home", "right", "space"}, "unit"},
		"fold what a node is in":  {[]string{"home", "right", "space", "down", "space"}, "tests"},
		"fold what's in no group": {[]string{"home", "space"}, "checkout"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := build(140, 30)
			p.draw()
			p.key(tt.keys...)
			if got := p.cursor(); got != tt.want {
				t.Errorf("after %v, it's at %q, want %q", tt.keys, got, tt.want)
			}
		})
	}
}

func TestMessages(t *testing.T) {
	t.Parallel()
	p := build(140, 30)
	p.draw()
	p.key("home", "left", "enter")
	if len(p.moved) != 1 || p.moved[0].Text != "checkout" || p.moved[0].ID != p.m.ID() {
		t.Errorf("moves are %+v", p.moved)
	}
	if len(p.activated) != 1 || p.activated[0].Detail != "3s" {
		t.Errorf("it activated %+v", p.activated)
	}
	p.click(t, "package")
	if len(p.moved) != 2 || len(p.activated) != 2 || p.activated[1].Key != "package" {
		t.Errorf("a click sent %+v and %+v", p.moved[1:], p.activated[1:])
	}
	p.click(t, "tests")
	if len(p.activated) != 2 || len(p.folded) != 1 || p.folded[0].Folded || p.folded[0].Group != "tests" {
		t.Errorf("a click on a folded group sent %+v and %+v", p.activated[2:], p.folded)
	}
	p.click(t, "tests") // its name, in the line around it
	if len(p.folded) != 2 || !p.folded[1].Folded || !p.m.Folded("tests") {
		t.Errorf("a click on the name of a group sent %+v", p.folded)
	}
	p.mouse(1, 1, down, up)
	if p.cursor() != "none" {
		t.Errorf("after a click on nothing, it's at %q", p.cursor())
	}

	// Without a function, they're messages.
	m := New([]Node{{Text: "a"}}, nil)
	m.Focus()
	cmd, ok := m.HandleKey(tea.KeyPressMsg{Code: tea.KeyHome})
	if !ok || cmd == nil {
		t.Fatalf("home isn't handled")
	}
	m.Blur()
	if _, used := m.HandleKey(tea.KeyPressMsg{Code: tea.KeyHome}); used {
		t.Error("it handles keys without focus")
	}
}

func TestFoldedGroup(t *testing.T) {
	t.Parallel()
	p := build(140, 30)
	p.m.SetGroups(Group{Key: "tests", Text: "All tests", Detail: "4 jobs"})
	p.m.SetCursor("fuzz")
	got, ok := p.m.Cursor()
	want := Node{Key: "tests", Text: "All tests", Detail: "4 jobs", Status: Warning}
	if !ok || got != want {
		t.Errorf("a node in a folded group selects %+v, want %+v", got, want)
	}
	p.m.SetFolded("tests", false)
	if !p.m.SetCursor("fuzz") || p.cursor() != "fuzz" {
		t.Errorf("unfolded, it selects %q", p.cursor())
	}
	if p.m.SetCursor("nothing") {
		t.Error("it selects a node that isn't there")
	}
	p.m.SetFolded("tests", true)
	if p.cursor() != "tests" {
		t.Errorf("with its group folded, it's at %q", p.cursor())
	}
}

func TestSum(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		has  []Status
		want Status
	}{
		"nothing":          {nil, None},
		"fine":             {[]Status{OK, OK, Skipped}, OK},
		"one failed":       {[]Status{OK, Failed, Running}, Failed},
		"one runs":         {[]Status{OK, Running, Queued}, Running},
		"in between":       {[]Status{OK, Queued}, Running},
		"not yet":          {[]Status{Queued, Queued}, Queued},
		"with a warning":   {[]Status{OK, Warning}, Warning},
		"all skipped":      {[]Status{Skipped, None}, Skipped},
		"without a status": {[]Status{None, None}, None},
	} {
		nodes, all := []Node{}, []int{}
		for i, s := range tt.has {
			nodes, all = append(nodes, Node{Status: s}), append(all, i)
		}
		if got := sum(nodes, all); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

// bright returns the items that are lit, and the edges.
func (p *page) bright() (items, edges string) {
	p.m.arranged()
	l := p.m.lit()
	var i, e []string
	for k, on := range l.items {
		if on {
			i = append(i, p.m.scene.items[k].key)
		}
	}
	for k, on := range l.links {
		if on {
			e = append(e, p.m.edges[k].From+">"+p.m.edges[k].To)
		}
	}
	slices.Sort(i)
	slices.Sort(e)
	return strings.Join(i, " "), strings.Join(e, " ")
}

func TestReach(t *testing.T) {
	t.Parallel()
	letters := func(s string) (out []Node) {
		for f := range strings.FieldsSeq(s) {
			k, g, _ := strings.Cut(f, ":")
			out = append(out, Node{Text: k, Group: g})
		}
		return out
	}
	// a goes to all of the group g, and all of it to e.
	nodes := letters("a b:g c:g d:g e f")
	edges := []Edge{{"a", "g"}, {"b", "c"}, {"g", "e"}, {"e", "f"}, {"f", "a"}}
	tests := map[string]struct {
		sel    string
		reach  Reach
		folded bool
		items  string
		edges  string
	}{
		"near":                {"b", Near, false, "b", "b>c"},
		"near a folded group": {"g", Near, true, "g", "a>g b>c g>e"},
		"after":               {"b", After, false, "a b c d e f", "a>g b>c e>f f>a g>e"},
		"none":                {"", Around, false, "", ""},
	}
	for name, tt := range tests {
		p := plainPage(100, 30, nodes, edges)
		p.m.Reach(tt.reach).SetFolded("g", tt.folded).SetCursor(tt.sel)
		if items, lit := p.bright(); items != tt.items || lit != tt.edges {
			t.Errorf("%s: %q with %q, want %q with %q", name, items, lit, tt.items, tt.edges)
		}
	}
	// Without the edge that closes the circle.
	for name, tt := range map[string]struct {
		sel   string
		reach Reach
		items string
		edges string
	}{
		"after one in a group":  {"c", After, "c e f", "e>f g>e"},
		"before one in a group": {"c", Before, "a b c", "a>g b>c"},
		"before a group":        {"e", Before, "a b c d e", "a>g b>c g>e"},
		"after a group":         {"a", After, "a b c d e f", "a>g b>c e>f g>e"},
		"around":                {"c", Around, "a b c e f", "a>g b>c e>f g>e"},
	} {
		p := plainPage(100, 30, nodes, edges[:4])
		p.m.Reach(tt.reach).SetCursor(tt.sel)
		if items, lit := p.bright(); items != tt.items || lit != tt.edges {
			t.Errorf("%s: %q with %q, want %q with %q", name, items, lit, tt.items, tt.edges)
		}
	}
	p := plainPage(100, 30, nodes, edges)
	p.draw()
	p.key("home", "t")
	if p.m.reach != After {
		t.Errorf("the key goes to %v", p.m.reach)
	}
}

func TestPan(t *testing.T) {
	t.Parallel()
	p := build(50, 14)
	p.draw()
	start := p.at(t, "package")
	drag := func(x0, y0, x1, y1 int) {
		p.mouse(x0, y0, down)
		p.mouse(x1, y1, func(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) }, up)
	}
	drag(40, 2, 25, 2)
	if got := p.at(t, "package"); got != start.Sub(image.Pt(15, 0)) {
		t.Errorf("a drag to the left moves it from %v to %v", start, got)
	}
	if len(p.activated)+len(p.moved) > 0 {
		t.Error("a drag is a click too")
	}
	p.key("0")
	if p.at(t, "package") != start {
		t.Errorf("reset goes to %v, want %v", p.at(t, "package"), start)
	}
	drag(5, 2, 45, 2)
	if p.at(t, "package") != start {
		t.Error("it can be dragged past its start")
	}
	p.key("shift+right")
	if got := p.at(t, "package"); got != start.Sub(image.Pt(12, 0)) {
		t.Errorf("the key moves it from %v to %v", start, got)
	}
	for range 20 {
		p.key("shift+right")
	}
	if r := p.at(t, "production"); r.Max.X != 50 {
		t.Errorf("the last node ends at %d, want it at the right", r.Max.X)
	}
	// The wheel pans too, and is for what's around the graph once that's at the end.
	before := p.at(t, "production")
	p.mouse(5, 5, func(m tea.Mouse) tea.MouseMsg { m.Button = tea.MouseWheelLeft; return tea.MouseWheelMsg(m) })
	if got := p.at(t, "production"); got.Min.X != before.Min.X+wheelX {
		t.Errorf("the wheel moves it from %v to %v", before, got)
	}
}

func TestReveal(t *testing.T) {
	t.Parallel()
	p := build(50, 14)
	in := image.Rect(0, 0, 50, 14)
	p.m.SetCursor("production") // before it's drawn
	p.draw()
	if r := p.at(t, "production"); !r.In(in) {
		t.Errorf("the selected node is at %v, out of sight", r)
	}
	p.key("home")
	if r := p.at(t, "checkout"); !r.In(in) {
		t.Errorf("the first node is at %v, out of sight", r)
	}
	p.key("end")
	was := p.at(t, "production")
	nodes := p.m.Nodes()
	nodes[1].Detail = "a detail that's a lot longer"
	p.m.SetNodes(nodes...)
	p.draw()
	if got := p.at(t, "production"); got != was {
		t.Errorf("with other nodes, the selected one goes from %v to %v", was, got)
	}
}

func TestFoldStays(t *testing.T) {
	t.Parallel()
	p := build(50, 24)
	p.draw()
	p.key("home", "right", "right", "left")
	was := p.at(t, "tests")
	p.click(t, "tests")
	// It can't stay in its row, as there's nothing above the graph.
	if got := p.at(t, "tests"); got.Min.X != was.Min.X || p.m.placed == atStart {
		t.Errorf("a group that's unfolded goes from %v to %v", was.Min, got.Min)
	}
}

func TestNatural(t *testing.T) {
	t.Parallel()
	p := build(200, 60)
	got := p.m.Measure(bloom.Size{W: 200, H: 60})
	if size := p.m.scene.size; got.W != size.X || got.H != size.Y {
		t.Errorf("it's %+v large, want %v", got, size)
	}
	got = p.m.Measure(bloom.Size{W: 40, H: 10})
	if got.W != 40 || got.H != 10 {
		t.Errorf("in little room, it's %+v large", got)
	}
	got = p.m.Flow(Free).Measure(bloom.Size{W: 90, H: unlimited})
	if got.W != 90 || got.H != usualHeight {
		t.Errorf("free, it's %+v large", got)
	}
}

func TestOddGraphs(t *testing.T) {
	t.Parallel()
	for name, p := range map[string]*page{
		"nothing":         plainPage(40, 10, nil, nil),
		"one":             plainPage(40, 10, []Node{{Text: "one"}}, nil),
		"to itself":       plainPage(40, 10, []Node{{Text: "one"}}, []Edge{{"one", "one"}}),
		"to nowhere":      plainPage(40, 10, []Node{{Text: "one"}}, []Edge{{"one", "two"}, {"", "one"}}),
		"twice":           plainPage(40, 10, []Node{{Text: "one"}, {Text: "one"}}, []Edge{{"one", "one"}}),
		"a circle":        plainPage(40, 10, []Node{{Text: "a"}, {Text: "b"}}, []Edge{{"a", "b"}, {"b", "a"}}),
		"within a group":  plainPage(40, 10, []Node{{Text: "a", Group: "g"}}, []Edge{{"a", "g"}, {"g", "a"}}),
		"an empty group":  plainPage(40, 10, []Node{{Text: "a"}}, []Edge{{"a", "g"}}),
		"a cell":          plainPage(1, 1, []Node{{Text: "a"}}, nil),
		"without a name":  plainPage(40, 10, []Node{{}, {}}, nil),
		"control symbols": plainPage(40, 10, []Node{{Text: "a\x1b[31m\nb\t", Detail: "\x07"}}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p.m.SetGroups(Group{Key: "g"}).Legend(true)
			for _, f := range Flows() {
				for _, l := range Looks() {
					for _, folded := range []bool{false, true} {
						p.m.Flow(f).Look(l).SetFolded("g", folded)
						p.draw()
						p.key("right", "down", "space", "enter", "t", "end", "0", "esc")
						p.mouse(3, 3, down, up)
					}
				}
			}
		})
	}
	p := plainPage(40, 10, nil, nil)
	if !strings.Contains(plain(p.draw()), "No nodes") {
		t.Error("a graph without nodes doesn't say so")
	}
}

func TestTip(t *testing.T) {
	t.Parallel()
	nodes := []Node{{Text: "a name that's too long for it", Detail: "3s"}, {Text: "short", Detail: "4s"}}
	p := plainPage(80, 16, nodes, []Edge{{nodes[0].Text, "short"}})
	p.m.NodeWidth(10)
	if s := plain(p.draw()); !strings.Contains(s, "a name th…") || strings.Contains(s, "too long") {
		t.Fatalf("the name isn't cut:\n%s", s)
	}
	over := func(key string) string {
		r := p.at(t, key)
		p.mouse(r.Min.X+2, r.Min.Y+1, moveTo)
		return plain(p.draw())
	}
	if s := over(nodes[0].Text); !strings.Contains(s, nodes[0].Text) {
		t.Errorf("the whole name isn't beside it:\n%s", s)
	}
	if s := over("short"); strings.Contains(s, "too long") || strings.Count(s, "4s") != 1 {
		t.Errorf("there's a box for what's on screen already:\n%s", s)
	}
	p.m.Look(Compact).NodeWidth(10)
	p.draw()
	p.key("end")
	if !strings.Contains(plain(p.draw()), "4s") {
		t.Errorf("the detail isn't beside the selected node:\n%s", plain(p.draw()))
	}
	p.m.Tip(func(n Node) bloom.Child { return bloom.Text("about " + n.Text) })
	if !strings.Contains(plain(p.draw()), "about short") {
		t.Errorf("the box isn't the program's:\n%s", plain(p.draw()))
	}
}

// mesh are the services on a graph that's free.
func mesh(tm terminal, w, h int) *page {
	n, e := services()
	p := newPage(tm, w, h, n, e)
	p.m.Flow(Free).Look(Compact)
	return p
}

func TestFreeIsTheSame(t *testing.T) {
	t.Parallel()
	a, b := mesh(terminals()["truecolor"], 100, 30), mesh(terminals()["truecolor"], 100, 30)
	first := a.draw()
	if b.draw() != first {
		t.Error("the same graph looks different")
	}
	if b.m.Settle() == nil {
		t.Fatal("it doesn't ask for frames")
	}
	if b.after(50*time.Millisecond) == first {
		t.Error("it's settled at once")
	}
	var got string
	for range 400 {
		got = b.after(16 * time.Millisecond)
	}
	if got != first || b.m.sim.left() > 0 {
		t.Error("it settles in other places than it would have at once")
	}
	s := a.m.scene
	for i := range s.items {
		for k := range i {
			if s.items[i].rect.Overlaps(s.items[k].rect) {
				t.Errorf("%s is over %s", s.items[i].key, s.items[k].key)
			}
		}
	}
}

func TestFreeKeepsPlaces(t *testing.T) {
	t.Parallel()
	p := mesh(terminals()["truecolor"], 100, 30)
	p.draw()
	was := p.at(t, "gateway")
	nodes := p.m.Nodes()
	nodes[0].Status = Failed
	p.m.SetNodes(nodes...)
	p.draw()
	if p.at(t, "gateway") != was {
		t.Errorf("another status moves it from %v to %v", was, p.at(t, "gateway"))
	}
	p.m.SetNodes(append(nodes, Node{Text: "new"})...).SetEdges(append(slices.Clone(p.m.edges), Edge{"gateway", "new"})...)
	p.draw()
	if far := p.at(t, "gateway").Min.Sub(was.Min); max(far.X, -far.X) > 20 || max(far.Y, -far.Y) > 8 {
		t.Errorf("another node moves it by %v", far)
	}
	if a, b := p.m.start[0], p.m.start[len(nodes)]; math.Hypot(a.x-b.x, a.y-b.y) > 15 {
		t.Errorf("a new node starts at %v,%v, far from its neighbor at %v,%v", b.x, b.y, a.x, a.y)
	}
}

func TestFreeDrag(t *testing.T) {
	t.Parallel()
	held := func(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) }
	for name, tm := range map[string]terminal{"moving": terminals()["truecolor"], "reduced": reduced()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := mesh(tm, 100, 30)
			p.draw()
			was, beside := p.at(t, "kafka"), p.at(t, "mailer")
			x, y := was.Min.X+3, was.Min.Y
			p.mouse(x, y, down)
			p.mouse(x+30, y-4, held)
			if got := p.at(t, "kafka"); got != was.Add(image.Pt(30, -4)) {
				t.Errorf("it's at %v, want it under the pointer at %v", got, was.Add(image.Pt(30, -4)))
			}
			p.mouse(x+30, y-4, up)
			if got := p.at(t, "kafka"); got != was.Add(image.Pt(30, -4)) {
				t.Errorf("it's dropped at %v, and goes to %v", was.Add(image.Pt(30, -4)), got)
			}
			if got := p.at(t, "mailer"); got == beside {
				t.Error("its neighbor doesn't follow")
			}
			if len(p.activated) > 0 {
				t.Error("a drag opens the node")
			}
			if p.m.sim.left() > 0 {
				t.Error("it doesn't come to rest")
			}

			// One that's canceled goes back.
			was = p.at(t, "kafka")
			p.mouse(was.Min.X+3, was.Min.Y, down)
			p.mouse(was.Min.X-10, was.Min.Y-3, held)
			p.key("esc")
			if got := p.at(t, "kafka"); got != was {
				t.Errorf("a drag that's canceled leaves it at %v, want %v", got, was)
			}
		})
	}
	p := mesh(reduced(), 100, 30)
	p.draw()
	if p.m.Settle() != nil {
		t.Error("with reduced motion, it asks for frames")
	}
}

func TestTones(t *testing.T) {
	t.Parallel()
	if n := (Node{Status: OK}); n.tone() != style.Success {
		t.Errorf("a node that's OK is in %v", n.tone())
	}
	if n := (Node{Status: OK, Tone: style.Secondary}); n.tone() != style.Secondary {
		t.Errorf("a node with a tone is in %v", n.tone())
	}
}

// What's dragged can go away, or move to other places, while the button is down.
func TestFreeDragOutlived(t *testing.T) {
	t.Parallel()
	held := func(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) }
	for name, change := range map[string]func(m *Model){
		"added":   func(m *Model) { m.SetNodes(append(m.Nodes(), Node{Text: "new"})...) },
		"removed": func(m *Model) { m.SetNodes(m.Nodes()[:2]...) },
		"edges":   func(m *Model) { m.SetEdges() },
		"flow":    func(m *Model) { m.Flow(Right) },
		"settled": func(m *Model) { m.Settle() },
	} {
		for _, canceled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", name, canceled), func(t *testing.T) {
				t.Parallel()
				p := mesh(terminals()["truecolor"], 100, 30)
				p.draw()
				r := p.at(t, "kafka")
				p.mouse(r.Min.X+3, r.Min.Y, down)
				p.mouse(r.Min.X+10, r.Min.Y+2, held)
				change(p.m)
				p.settle()
				was := p.at(t, "gateway")
				p.mouse(r.Min.X+14, r.Min.Y+3, held)
				if canceled {
					p.key("esc")
				} else {
					p.mouse(r.Min.X+14, r.Min.Y+3, up)
				}
				if got := p.at(t, "gateway"); got != was {
					t.Errorf("the rest of the drag moves the graph from %v to %v", was, got)
				}
				if p.m.held.on {
					t.Error("the drag goes on")
				}
			})
		}
	}
}

// Nodes that change don't bring back what the user moved out of sight, and don't stop the graph
// on its way.
func TestPanWithChanges(t *testing.T) {
	t.Parallel()
	change := func(m *Model) {
		nodes := m.Nodes()
		nodes[0].Detail += "s"
		m.SetNodes(nodes...)
	}
	p := newPage(terminals()["truecolor"], 50, 14, nil, nil)
	n, e := pipeline()
	p.m.SetNodes(n...).SetEdges(e...).SetFolded("tests", true).SetCursor("checkout")
	p.draw()
	for range 4 {
		p.key("shift+right")
	}
	was := p.at(t, "package")
	change(p.m)
	p.draw()
	if got := p.at(t, "package"); got != was {
		t.Errorf("another detail moves it from %v to %v", was, got)
	}

	p.key("0")
	goal := p.at(t, "package").Sub(image.Pt(12, 0))
	p.ui.Update(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})
	p.after(20 * time.Millisecond)
	change(p.m)
	p.settle()
	if p.at(t, "package") != goal {
		t.Errorf("it stops at %v, want %v", p.at(t, "package"), goal)
	}
}

// A program asks for the nodes to settle before it knows the theme.
func TestSettleReduced(t *testing.T) {
	t.Parallel()
	p := mesh(reduced(), 100, 30)
	p.m.Settle()
	first := p.draw()
	if p.after(200*time.Millisecond) != first {
		t.Error("with reduced motion, the nodes move")
	}
}

func TestKeysAfterNodesGo(t *testing.T) {
	t.Parallel()
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, {Code: tea.KeySpace, Text: " "}} {
		p := build(140, 30)
		p.m.SetCursor("tests")
		p.draw()
		p.m.SetNodes().SetGroups()
		p.m.HandleKey(k)
		if len(p.activated)+len(p.folded) > 0 {
			t.Errorf("%s opens %+v, and folds %+v", k, p.activated, p.folded)
		}
	}
}

func TestFoldSelectsNothing(t *testing.T) {
	t.Parallel()
	p := build(140, 30)
	p.m.SetFolded("tests", false)
	p.draw()
	p.click(t, "tests")
	if p.cursor() != "none" || !p.m.Folded("tests") {
		t.Errorf("with nothing selected, folding a group selects %q", p.cursor())
	}
}

// Folding the group of what's selected brings it into sight, from wherever that is.
func TestFoldOutOfSight(t *testing.T) {
	t.Parallel()
	in := image.Rect(0, 0, 50, 14)
	n, e := pipeline()
	p := plainPage(in.Dx(), in.Dy(), n, e)
	p.m.SetCursor("unit")
	p.draw()
	for _, want := range []string{"tests", "unit"} {
		for range 8 {
			p.key("shift+right")
		}
		if r := p.at(t, p.cursor()); r.Overlaps(in) {
			t.Fatalf("%s is in sight, at %v", p.cursor(), r)
		}
		p.key("space")
		p.settle()
		if r := p.at(t, want); p.cursor() != want || !r.In(in) {
			t.Errorf("it selects %q, and %q is at %v", p.cursor(), want, r)
		}
	}
}
