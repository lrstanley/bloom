// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// rowsOf returns the names in each row of a scene.
func rowsOf(s *scene) string {
	var out []string
	for i := range s.rows {
		var names []string
		for _, b := range s.rows[i].boxes {
			names = append(names, s.g.spans[s.boxes[b].span].label)
		}
		out = append(out, strings.Join(names, ","))
	}
	return strings.Join(out, " | ")
}

func none(int32) bool { return false }

func TestArrange(t *testing.T) {
	t.Parallel()
	sp := func(key, parent, lane string, from, to int) Span {
		return Span{Key: key, Parent: parent, Lane: lane, Name: key, Start: time.Duration(from) * ms, Duration: time.Duration(to-from) * ms}
	}
	tests := map[string]struct {
		look  Look
		spans []Span
		want  string
	}{
		"none": {Lanes, nil, ""},
		"nested": {
			Lanes, []Span{sp("a", "", "x", 0, 10), sp("b", "a", "x", 1, 4), sp("c", "b", "x", 2, 3), sp("d", "a", "x", 5, 9)}, "a | b,d | c",
		},
		"at the same time": {
			Lanes, []Span{sp("a", "", "x", 0, 10), sp("b", "a", "x", 1, 6), sp("c", "a", "x", 3, 8), sp("d", "a", "x", 7, 9)}, "a | b,d | c",
		},
		"out of order": {
			Lanes, []Span{sp("c", "b", "x", 0, 2), sp("b", "a", "x", 0, 4), sp("a", "", "x", 0, 4)}, "a | b | c",
		},
		"through another lane": {
			Lanes, []Span{sp("a", "", "x", 0, 10), sp("b", "a", "y", 1, 9), sp("c", "b", "x", 2, 8)}, "a | c | b",
		},
		"without a lane": {
			Lanes, []Span{sp("b", "a", "", 1, 2), sp("a", "", "x", 0, 10), sp("c", "b", "", 1, 2), sp("d", "", "y", 0, 1)}, "a | b | c | d",
		},
		"after its parent": {
			Lanes, []Span{sp("a", "", "x", 0, 2), sp("b", "a", "x", 3, 5)}, "a,b",
		},
		"no duration": {
			Lanes, []Span{sp("a", "", "x", 5, 5), sp("b", "", "x", 5, 5), sp("c", "", "x", 6, 6)}, "a,c | b",
		},
		"made itself": {
			Lanes, []Span{sp("a", "b", "x", 0, 4), sp("b", "a", "x", 1, 3), sp("c", "c", "x", 5, 6)}, "a,c | b",
		},
		"rows": {
			Waterfall, []Span{sp("a", "", "x", 0, 9), sp("b", "a", "", 1, 5), sp("c", "b", "", 2, 3), sp("d", "a", "", 1, 9)}, "a | b | c | d",
		},
		"flame": {
			Flame, []Span{
				sp("a", "", "x", 0, 10), sp("b", "a", "x", 0, 2), sp("c", "a", "x", 2, 7),
				{Key: "b2", Parent: "a", Lane: "x", Name: "b", Start: 7 * ms, Duration: 2 * ms},
			}, "a | c,b",
		},
	}
	for name, tt := range tests {
		s := arrange(newGraph(tt.spans, ansi.GraphemeWidth), tt.look, none)
		if got := rowsOf(s); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// TestRowsDoNotOverlap checks what drawing counts on, for spans of every kind.
func TestRowsDoNotOverlap(t *testing.T) {
	t.Parallel()
	for name, spans := range map[string][]Span{"many": many(5000), "request": request(), "steps": steps()} {
		for _, look := range Looks() {
			s := arrange(newGraph(spans, ansi.GraphemeWidth), look, none)
			n := 0
			for i := range s.rows {
				r := &s.rows[i]
				n += len(r.boxes)
				for j, b := range r.boxes {
					o := &s.boxes[b]
					if int(o.row) != i {
						t.Fatalf("%s/%s: box %d says that it's in row %d, not %d", name, look, b, o.row, i)
					}
					if j > 0 && s.boxes[r.boxes[j-1]].to > o.from+1e-3 {
						t.Fatalf("%s/%s: two in row %d are at the same time", name, look, i)
					}
				}
			}
			if n != len(s.boxes) {
				t.Errorf("%s/%s: %d of %d are in a row", name, look, n, len(s.boxes))
			}
		}
	}
}

func TestSelf(t *testing.T) {
	t.Parallel()
	g := newGraph([]Span{
		{Key: "a", Name: "a", Duration: 100 * ms},
		{Parent: "a", Name: "b", Start: 10 * ms, Duration: 20 * ms},
		{Parent: "a", Name: "b", Start: 20 * ms, Duration: 20 * ms}, // at the same time
		{Parent: "a", Name: "c", Start: 90 * ms, Duration: 50 * ms}, // ends after it
		{Parent: "a", Name: "d", Start: 200 * ms, Duration: 5 * ms}, // starts after it
	}, ansi.GraphemeWidth)
	if got := g.spans[g.index["a"]].self; got != 60*ms {
		t.Errorf("it worked %v itself", got)
	}
	if got := g.spans[g.calls[g.slow[0]].spans[0]].Name; got != "a" {
		t.Errorf("the slowest is %s", got)
	}
	s := arrange(g, Lanes, none)
	b := &s.boxes[s.boxOf[g.index["a"]]]
	for _, tt := range []struct{ from, to, want float64 }{
		{0, 10, 1}, {10, 40, 0}, {0, 20, 0.5}, {40, 90, 1}, {80, 100, 0.5}, {0, 100, 0.6}, {5, 5, 1},
	} {
		if got := s.work(b, tt.from*float64(ms), tt.to*float64(ms)); got < tt.want-1e-9 || got > tt.want+1e-9 {
			t.Errorf("from %v to %v it's %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestBlocks(t *testing.T) {
	t.Parallel()
	at := func(spans ...[2]float64) *scene {
		s := &scene{}
		r := row{}
		for i, sp := range spans {
			s.boxes = append(s.boxes, box{from: sp[0], to: sp[1]})
			r.boxes = append(r.boxes, int32(i))
		}
		s.rows = []row{r}
		return s
	}
	tests := map[string]struct {
		s    *scene
		view camera.View
		want string // with 10 cells
	}{
		"cells":          {at([2]float64{0, 2}, [2]float64{5, 10}), camera.View{Size: 10}, "0-16 40-80"},
		"too short":      {at([2]float64{5, 5}), camera.View{Size: 10}, "40-41"},
		"at the start":   {at([2]float64{0, 0}), camera.View{Size: 10}, "0-1"},
		"side by side":   {at([2]float64{0, 5}, [2]float64{5, 10}), camera.View{Size: 10}, "0-39 40-80"},
		"in one cell":    {at([2]float64{0, 5.4}, [2]float64{5.5, 10}), camera.View{Size: 10}, "0-39 40-80"},
		"close together": {at([2]float64{1, 1.5}, [2]float64{2, 2.5}, [2]float64{3, 3.1}), camera.View{Size: 10}, "8-25"},
		"apart":          {at([2]float64{1, 1.5}, [2]float64{4, 4.5}), camera.View{Size: 10}, "8-12 32-36"},
		"out of sight":   {at([2]float64{0, 3}, [2]float64{5, 15}, [2]float64{40, 50}), camera.View{Lo: 10, Size: 10}, "-24-40"},
	}
	for name, tt := range tests {
		var got []string
		for _, b := range tt.s.blocks(nil, &tt.s.rows[0], tt.view, 10) {
			got = append(got, fmt.Sprintf("%d-%d", b.x, b.to))
		}
		if g := strings.Join(got, " "); g != tt.want {
			t.Errorf("%s: got %q, want %q", name, g, tt.want)
		}
	}
}

// TestBlocksStayTheSame checks that a block has the same spans wherever the chart is.
func TestBlocksStayTheSame(t *testing.T) {
	t.Parallel()
	s := arrange(newGraph(many(3000), ansi.GraphemeWidth), Lanes, none)
	for _, size := range []float64{1, 0.2, 0.03} {
		v := camera.View{Size: s.whole.Size * size}
		first := map[string]bool{}
		for i := range s.rows {
			for step := range 40 {
				v.Lo = s.whole.Lo + (s.whole.Size-v.Size)*float64(step)/40
				prev := -1 << 20
				for _, b := range s.blocks(nil, &s.rows[i], v, 100) {
					first[fmt.Sprint(i, ":", b.first, "-", b.last)] = true
					if b.to <= b.x || b.x <= prev {
						t.Fatalf("the block from %d to %d is after %d", b.x, b.to, prev)
					}
					prev = b.to
				}
			}
		}
		scale := 800 / v.Size
		for k := range first {
			var i, from, to int
			if _, err := fmt.Sscanf(strings.ReplaceAll(strings.ReplaceAll(k, ":", " "), "-", " "), "%d %d %d", &i, &from, &to); err != nil {
				t.Fatal(err)
			}
			if a, b := s.run(&s.rows[i], from, scale); a != from || b != to {
				t.Fatalf("a block from %d to %d is from %d to %d elsewhere", from, to, a, b)
			}
		}
	}
}

func TestTicks(t *testing.T) {
	t.Parallel()
	const sec = float64(time.Second)
	tests := map[string]struct {
		view camera.View
		w    int
		all  float64
		want string
		base string
	}{
		"seconds": {camera.View{Size: 2 * sec}, 60, 2 * sec, "0s 1s 2s 500ms 1.5s", ""},
		"minutes": {camera.View{Size: 300 * sec}, 60, 300 * sec, "0s 5m 1m 2m 3m 4m", ""},
		"close":   {camera.View{Lo: 1.2 * sec, Size: 40e3}, 60, 2 * sec, "1.2s +10µs +20µs +30µs +40µs +5µs +15µs +25µs +35µs", "1.2s"},
		"between": {camera.View{Lo: 1.0012 * sec, Size: 4e6}, 120, 60 * sec, "+2ms +3ms +4ms +5ms +1.5ms +2.5ms +3.5ms +4.5ms", "1s"},
		"no room": {camera.View{Size: sec}, 0, sec, "", ""},
	}
	for name, tt := range tests {
		ts, base := ticks(nil, tt.view, tt.w, tt.all)
		var got []string
		for _, k := range ts {
			if k.name > 0 {
				got = append(got, k.label)
			}
		}
		if g := strings.Join(got, " "); g != tt.want || base != tt.base {
			t.Errorf("%s: got %q from %q, want %q from %q", name, g, base, tt.want, tt.base)
		}
	}
}

// TestLabelsApart checks that the labels never touch, however close the ruler is.
func TestLabelsApart(t *testing.T) {
	t.Parallel()
	for size := 90 * float64(time.Hour); size > 100; size /= 1.13 {
		at := map[int]string{}
		ts, _ := ticks(nil, camera.View{Lo: 7.77 * float64(time.Hour), Size: size}, 120, 1e6*float64(time.Hour))
		n := 0
		for _, k := range ts {
			if k.name == 0 {
				continue
			}
			n++
			for x := range 1 + ansi.StringWidth(k.label) {
				if was, ok := at[k.x/eighths+x]; ok {
					t.Fatalf("with %v in sight, %q is on %q", time.Duration(size), k.label, was)
				}
				at[k.x/eighths+x] = k.label
			}
		}
		if n < 2 {
			t.Fatalf("with %v in sight, there are %d labels", time.Duration(size), n)
		}
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		look  Look
		keys  string
		want  string
		sight string
	}{
		{"down", Lanes, "down", "verify session", "0s 1s"},
		{"down and up", Lanes, "down down up", "verify session", "0s 1s"},
		{"caller", Lanes, "down c", "GET /checkout", "0s 1s"},
		{"caller of the first", Lanes, "c", "GET /checkout", "0s 1s"},
		{"slowest", Lanes, "n", "SELECT price", ""},
		{"second slowest", Lanes, "n n", "POST /intents", ""},
		{"and back", Lanes, "n n N", "SELECT price", ""},
		{"zoom", Lanes, "down enter", "verify session", "5ms 75ms"},
		{"zoom and back", Lanes, "down enter backspace", "verify session", "0s 1s"},
		{"all of it", Lanes, "down enter 0", "verify session", "0s 1s"},
		{"start", Lanes, "w w end home", "GET /checkout", "0s 391ms"},
		{"end", Lanes, "w w end", "GET /checkout", "609ms 1s"},
		{"waterfall", Waterfall, "down down down", "SELECT cart", "0s 1s"},
		{"flame", Flame, "down right", "verify session", "0s 1s"},
	}
	for _, tt := range tests {
		p := dark(100, 30, request()...)
		p.m.Look(tt.look)
		p.draw()
		p.key(strings.Fields(tt.keys)...)
		if got := p.cursor(); got != tt.want {
			t.Errorf("%s: it's on %q, want %q", tt.name, got, tt.want)
		}
		if got := p.sight(); tt.sight != "" && got != tt.sight {
			t.Errorf("%s: %q is in sight, want %q", tt.name, got, tt.sight)
		}
	}
}

func TestSameCall(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.m.SetCursor("try1")
	p.settle()
	for _, tt := range []struct {
		key  string
		want time.Duration
	}{{".", 875 * ms}, {".", 875 * ms}, {",", 765 * ms}, {",", 765 * ms}} {
		p.key(tt.key)
		if c, _ := p.m.Cursor(); c.Start != tt.want {
			t.Errorf("after %s it's at %v, want %v", tt.key, c.Start, tt.want)
		}
	}
	c, _ := p.m.Cursor()
	if c.Count != 2 || c.Total != 180*ms || c.Self != 90*ms {
		t.Errorf("the call is %+v", c)
	}
}

// TestBlockIsOneStep checks that the keys go over a block, not through each span in it.
func TestBlockIsOneStep(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.m.SetCursor("cart")
	p.key("right", "right")
	if got := p.cursor(); got != "INSERT payment" {
		t.Errorf("it's on %q", got)
	}
	p.key("left")
	if got := p.cursor(); got != "SELECT price" {
		t.Errorf("back, it's on %q", got)
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.key("enter")
	if len(p.activated) != 1 {
		t.Errorf("all of it is in sight, so it's opened: %v", p.activated)
	}
	p.key("down", "enter")
	if len(p.activated) != 1 {
		t.Errorf("it opened %v instead of zooming", p.activated)
	}
	p.key("enter")
	if len(p.activated) != 2 || p.activated[1] != "verify session" {
		t.Errorf("it opened %v", p.activated)
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.click(p.find(t, "create payment"))
	if got := p.cursor(); got != "create payment" || len(p.moved) != 1 {
		t.Errorf("it's on %q, and told %v", got, p.moved)
	}
	x, y := p.find(t, "create payment")
	p.mouse(x, y, press, release)
	p.mouse(x, y, press, release)
	p.settle()
	if from, to := p.m.Sight(); from < 700*ms || to > 1000*ms {
		t.Errorf("after a double click, %s is in sight", p.sight())
	}
	// A short one has the cell beside it too.
	p = dark(100, 30, request()...)
	p.m.SetSpans(Span{Key: "all", Lane: "a", Name: "all", Duration: time.Second}, Span{Key: "b", Lane: "b", Name: "b", Start: 500 * ms})
	p.draw()
	at := p.m.paint.side + p.m.paint.w/2
	p.click(at+1, 2)
	if got := p.cursor(); got != "b" {
		t.Errorf("beside a short one, it's on %q", got)
	}
	p.key("up")
	p.click(at+4, 2)
	if got := p.cursor(); got != "all" {
		t.Errorf("far from it, it's on %q", got)
	}
}

func TestWheel(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	x := p.m.paint.side + 50
	under := p.m.at(50)
	p.mouse(x, 2, wheel(tea.MouseWheelUp, 0))
	p.mouse(x, 2, wheel(tea.MouseWheelUp, 0))
	if v := p.m.paint.view; v.Size >= p.m.cam.Whole().Size || v.Near(p.m.cam.Goal()) {
		t.Errorf("it isn't on its way, but at %v", v)
	}
	p.settle()
	if got := p.m.at(50); got < under-1e5 || got > under+1e5 {
		t.Errorf("under the pointer is %v instead of %v", got, under)
	}
	from, _ := p.m.Sight()
	p.mouse(x, 2, wheel(tea.MouseWheelDown, tea.ModShift))
	p.settle()
	if to, _ := p.m.Sight(); to <= from {
		t.Errorf("with shift, it went from %v to %v", from, to)
	}
	p.mouse(x, 2, wheel(tea.MouseWheelLeft, 0))
	p.settle()
	if to, _ := p.m.Sight(); to < from-ms || to > from+ms {
		t.Errorf("and back to %v instead of %v", to, from)
	}
}

func TestDrag(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.m.Show(400*ms, 600*ms)
	p.settle()
	x := p.m.paint.side + 60
	p.drag(x, 2, x-20)
	moved, _ := p.m.Sight()
	now := time.Duration(p.m.paint.view.Lo)
	if now <= 400*ms {
		t.Errorf("it's at %v", now)
	}
	p.settle()
	if end := time.Duration(p.m.paint.view.Lo); end <= now {
		t.Errorf("it doesn't coast: it's at %v, and ends at %v (%v)", now, end, moved)
	}
	if got := p.cursor(); got != "GET /checkout" || len(p.moved) > 0 {
		t.Errorf("the drag moved the cursor to %q", got)
	}
	// It rests before it's let go, so it stays.
	p.mouse(x, 2, press, haul)
	p.mouse(x-5, 2, haul)
	at := p.sight()
	p.past += time.Second
	p.mouse(x-5, 2, release)
	p.settle()
	if got := p.sight(); got != at {
		t.Errorf("it went from %q to %q", at, got)
	}
}

// TestCancelDrag checks that esc puts the chart back, without the coast.
func TestCancelDrag(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.m.Show(400*ms, 600*ms)
	p.settle()
	x := p.m.paint.side + 60
	p.mouse(x, 2, press)
	for i := range 20 {
		p.mouse(x-i, 2, haul)
	}
	p.ui.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	p.draw()
	at := p.m.paint.view
	if !at.Near(camera.View{Lo: 400e6, Size: 200e6}) || p.m.held.on {
		t.Errorf("it's at %v", at)
	}
	p.settle()
	if got := p.m.paint.view; got != at {
		t.Errorf("it coasts to %v", got)
	}
}

func TestOverview(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.m.Show(400*ms, 600*ms)
	p.settle()
	y := strings.Count(plain(p.draw()), "\n") - 1
	cell := func(at time.Duration) int { return p.m.paint.side + int(float64(at)/1e9*float64(p.m.paint.w)) }
	p.drag(cell(500*ms), y, cell(500*ms)+10)
	if from, to := p.m.Sight(); from < 490*ms || to-from < 199*ms || to-from > 201*ms {
		t.Errorf("it moved to %q", p.sight())
	}
	// The end of it makes it longer.
	_, to := p.m.paint.window()
	from, was := p.m.Sight()
	p.drag(p.m.paint.side+to-1, y, p.m.paint.side+to+9)
	if a, b := p.m.Sight(); a != from || b <= was+50*ms {
		t.Errorf("it went from %v %v to %v %v", from, was, a, b)
	}
	// A press elsewhere goes there.
	p.click(cell(100*ms), y)
	if a, b := p.m.Sight(); a > 100*ms || b < 100*ms {
		t.Errorf("%q is in sight", p.sight())
	}
}

func TestFold(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	rows := len(p.m.scene.rows)
	x, y := p.find(t, "  checkout")
	p.click(x, y)
	if n := len(p.m.scene.rows); n != rows-2 {
		t.Errorf("a click on its name leaves %d of %d rows", n, rows)
	}
	// Going to a span in it unfolds it.
	p.m.SetCursor("quote")
	p.settle()
	if n := len(p.m.scene.rows); n != rows {
		t.Errorf("there are %d of %d rows", n, rows)
	}
	p.key("space")
	if n := len(p.m.scene.rows); n != rows-2 || p.cursor() != "quote shipping" {
		t.Errorf("space leaves %d of %d rows, with %q", n, rows, p.cursor())
	}
	p.key("space")
	if n := len(p.m.scene.rows); n != rows {
		t.Errorf("and then %d of %d", n, rows)
	}
	p.m.Fold("checkout", true)
	p.m.Reset()
	if len(p.m.scene.rows) != rows {
		t.Error("it's still folded after a reset")
	}

	p = dark(100, 30, steps()...)
	p.m.Look(Waterfall)
	p.draw()
	p.key("down", "down", "space")
	if got := p.cursor(); got != "lint" || len(p.m.scene.rows) != 8 {
		t.Errorf("it's on %q with %d rows", got, len(p.m.scene.rows))
	}
	p.key("down")
	if got := p.cursor(); got != "test" {
		t.Errorf("the next is %q", got)
	}
}

func TestReducedMotion(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.ui = bloom.New(bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthTrue), style.WithMotion(anim.Reduced))), bloom.WithFocus(&p.focus))
	p.draw()
	p.m.SetCursor("pay")
	p.ui.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	p.draw()
	if v := p.m.paint.view; !v.Near(p.m.cam.Goal()) || v.Near(p.m.cam.Whole()) {
		t.Errorf("it's still at %v", v)
	}
	x := p.m.paint.side + 60
	p.drag(x, 2, x-20)
	at := p.m.paint.view
	p.settle()
	if got := p.m.paint.view; got != at {
		t.Errorf("it coasts from %v to %v", at, got)
	}
}

func TestSetSpans(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, request()...)
	p.draw()
	p.m.SetCursor("pay")
	p.key("enter")
	was := p.sight()
	p.m.SetSpans(append([]Span{{Key: "new", Lane: "new", Name: "new", Duration: 20 * ms}}, request()...)...)
	p.settle()
	if got := p.cursor(); got != "create payment" || p.sight() != was {
		t.Errorf("it's on %q with %q in sight", got, p.sight())
	}
	// A trace that goes on stays in sight, if all of it was.
	p.key("0")
	p.m.SetSpans(append(request(), Span{Key: "more", Name: "more", Start: 1900 * ms, Duration: 100 * ms})...)
	if got := p.sight(); got != "0s 2s" {
		t.Errorf("%q is in sight", got)
	}
	p.m.SetSpans()
	if got := p.cursor(); got != "none" || !strings.Contains(p.draw(), "No spans") {
		t.Errorf("without spans, it's on %q", got)
	}
	p.key("down", "up", "left", "right", "n", "N", ".", ",", "c", "enter", "backspace", "w", "s", "0", "a", "d", "g", "G", "space")
	p.m.SetSpans(request()...)
	if got := p.cursor(); got != "GET /checkout" {
		t.Errorf("with spans again, it's on %q", got)
	}
}

// TestOdd draws and goes through spans that no program should have, in every size.
func TestOdd(t *testing.T) {
	t.Parallel()
	keys := strings.Fields("down down right left n . , c enter enter w w d a s backspace 0 space down G g")
	tests := map[string][]Span{
		"no time":     {{Key: "a", Name: "a"}},
		"no time two": {{Key: "a", Name: "a", Start: time.Hour}, {Key: "b", Name: "b", Start: time.Hour}},
		"no names":    {{Duration: ms}, {Duration: ms}, {Start: ms, Duration: ms}},
		"cycle":       {{Key: "a", Parent: "b", Name: "a", Duration: ms}, {Key: "b", Parent: "a", Name: "b", Duration: ms}},
		"itself":      {{Key: "a", Parent: "a", Name: "a", Duration: ms}},
		"same key":    {{Key: "a", Name: "a", Duration: ms}, {Key: "a", Parent: "a", Name: "b", Duration: ms}},
		"negative":    {{Key: "a", Name: "a", Start: -time.Second, Duration: 2 * time.Second}, {Key: "b", Parent: "a", Start: -2 * time.Second, Duration: -time.Second}},
		"long":        {{Key: "a", Name: "a", Duration: 200 * 365 * 24 * time.Hour}, {Key: "b", Parent: "a", Name: "b", Duration: 1}},
		"wide names":  {{Key: "a", Lane: "サービス", Name: "取得する 日本語", Duration: ms}, {Parent: "a", Lane: "x\ny", Name: "tab\tand\x1b[31mred", Duration: ms}},
		"many":        many(500),
	}
	for name, spans := range tests {
		for _, look := range Looks() {
			for _, size := range [][2]int{{80, 20}, {30, 6}, {7, 3}, {1, 1}} {
				p := dark(size[0], size[1], spans...)
				p.m.Look(look)
				p.draw()
				p.key(keys...)
				for x := range min(size[0], 20) {
					p.mouse(x, x%size[1], moveTo, press, haul, release, wheel(tea.MouseWheelUp, 0))
				}
				for i, l := range strings.Split(p.settle(), "\n") {
					if w := ansi.StringWidth(l); w > size[0] {
						t.Errorf("%s/%s: line %d is %d of %d cells wide", name, look, i, w, size[0])
					}
				}
			}
		}
	}
}

func TestFits(t *testing.T) {
	t.Parallel()
	for h := 1; h < 24; h++ {
		p := bare(80, h, request()...)
		lines := strings.Split(plain(p.draw()), "\n")
		if len(lines) > h {
			t.Errorf("with %d lines, it has %d", h, len(lines))
		}
		if !strings.Contains(strings.Join(lines, "\n"), "GET /checkout") {
			t.Errorf("with %d lines, there are no spans", h)
		}
	}
	p := bare(80, 200, request()...)
	if n := strings.Count(plain(p.draw()), "\n") + 1; n != len(p.m.scene.rows)+4 {
		t.Errorf("it's %d lines high with %d rows", n, len(p.m.scene.rows))
	}
	s := dark(60, 12, request()...)
	s.ui.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	if got := plain(s.ui.View(bloom.Scroll(s.m, 0)).Content); !strings.Contains(got, "prepare order") {
		t.Errorf("in a scroll, it's\n%s", got)
	}
}

// TestDangerShows checks that one that failed is in its color among many others.
func TestDangerShows(t *testing.T) {
	t.Parallel()
	spans := repeated(5000)
	spans[2500].Tone = style.Danger
	p := dark(80, 10, spans...)
	p.draw()
	red := 0
	for i := range p.m.paint.sums {
		if p.m.paint.sums[i].tone == style.Danger {
			red++
		}
	}
	if red != 1 {
		t.Errorf("%d cells are in its color", red)
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for _, l := range Looks() {
		if s := l.String(); strings.Contains(s, "look(") {
			t.Errorf("%d has no name", l)
		}
	}
	if s := Look(9).String(); s != "look(9)" {
		t.Errorf("got %s", s)
	}
	if e := (Span{Start: ms, Duration: ms}).End(); e != 2*ms {
		t.Errorf("it ends at %v", e)
	}
}

// TestZoomKeyOnTheWay zooms into the span that the chart is on its way to.
func TestZoomKeyOnTheWay(t *testing.T) {
	t.Parallel()
	at := func(wait time.Duration) string {
		p := dark(100, 20, request()...)
		p.draw()
		p.m.Show(0, 50*ms)
		p.settle()
		p.m.SetCursor("try2")
		p.past += wait
		p.draw()
		p.key("+")
		return p.sight()
	}
	if got, want := at(20*ms), at(time.Minute); got != want {
		t.Errorf("zooming in on the way shows %s, and after it %s", got, want)
	}
}

// TestAgainFlame goes through the bars of a call, of which each has several spans.
func TestAgainFlame(t *testing.T) {
	t.Parallel()
	spans := []Span{{Key: "root", Name: "root", Duration: 100 * ms}}
	for i, up := range []string{"x", "y", "z"} {
		spans = append(spans, Span{Key: up, Parent: "root", Name: up, Duration: 100 * ms})
		for j := range 2 {
			spans = append(spans, Span{
				Key: up + strconv.Itoa(j), Parent: up, Name: "same",
				Start: time.Duration(10*i+40*j) * ms, Duration: time.Duration(5+i-2*j*i) * ms,
			})
		}
	}
	p := dark(100, 20, spans...)
	p.m.Look(Flame)
	p.draw()
	p.m.SetCursor("x0")
	seen := map[int32]bool{p.m.scene.boxOf[p.m.sel]: true}
	for range 4 {
		p.key(".")
		seen[p.m.scene.boxOf[p.m.sel]] = true
	}
	last := p.m.sel
	for range 4 {
		p.key(",")
	}
	if len(seen) != 3 || p.m.sel == last {
		t.Errorf("it went to %d of 3 bars, and back from %d to %d", len(seen), last, p.m.sel)
	}
}

// TestDragLive drags while spans come in.
func TestDragLive(t *testing.T) {
	t.Parallel()
	p := dark(100, 20, request()...)
	p.draw()
	p.m.Show(400*ms, 600*ms)
	p.settle()
	x := p.m.paint.side + 40
	p.mouse(x, 2, press, haul)
	p.m.SetSpans(request()...)
	p.draw()
	p.mouse(x-20, 2, haul)
	if from, _ := p.m.Sight(); from <= 400*ms {
		t.Errorf("the drag ended with the new spans, at %v", from)
	}
}

// TestOverviewWheel zooms around the time under the pointer in the overview.
func TestOverviewWheel(t *testing.T) {
	t.Parallel()
	p := dark(100, 20, request()...)
	p.draw()
	p.m.Show(400*ms, 800*ms)
	p.settle()
	y := strings.Count(plain(p.draw()), "\n") - 1
	p.mouse(p.m.paint.side+int(0.5*float64(p.m.paint.w)), y, wheel(tea.MouseWheelUp, 0))
	p.settle()
	// A half is a quarter of the way through what's in sight.
	from, to := p.m.Sight()
	if part := float64(500*ms-from) / float64(to-from); math.Abs(part-0.25) > 0.02 {
		t.Errorf("500ms is %v of the way from %v to %v", part, from, to)
	}
}

// TestFoldScrolled folds a lane that starts above what's in sight, which then shows what's left.
func TestFoldScrolled(t *testing.T) {
	t.Parallel()
	spans := make([]Span, 30)
	for i := range spans {
		lane := "tall"
		if i >= 10 {
			lane = fmt.Sprint("lane ", i)
		}
		spans[i] = Span{Key: strconv.Itoa(i), Lane: lane, Name: "work", Duration: 100 * ms}
	}
	p := dark(80, 9, spans...)
	p.draw()
	p.mouse(p.m.paint.side+5, 2, moveTo)
	p.mouse(2, 2, wheel(tea.MouseWheelDown, 0)) // over the names, which scrolls
	top := p.m.top
	_, y := p.find(t, "tall")
	p.click(4, y)
	if top == 0 || p.m.top != 0 || !p.m.scene.rows[0].folded {
		t.Errorf("from row %d, it's at %d, folded: %v", top, p.m.top, p.m.scene.rows[0].folded)
	}
}
