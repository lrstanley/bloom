// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// drawing is a drawable that shows lines, and knows which ones changed. It
// counts the rows it's asked for.
type drawing struct {
	lines []string
	bg    color.Color
	rows  *int
}

func (d drawing) Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle {
	p, ok := prev.(drawing)
	if !ok || d.bg != p.bg || len(d.lines) != len(p.lines) {
		return area
	}
	var out uv.Rectangle
	for y := range d.lines {
		if d.lines[y] != p.lines[y] {
			out = out.Union(image.Rect(0, y, area.Dx(), y+1))
		}
	}
	return out
}

func (d drawing) Draw(scr uv.Screen, area uv.Rectangle) {
	vis, _ := scr.(interface{ Visible() image.Rectangle })
	*d.rows += vis.Visible().Dy()
	for y, l := range d.lines {
		x := 0
		for _, g := range l {
			c := uv.Cell{Content: string(g), Width: ansi.StringWidth(string(g)), Style: uv.Style{Bg: d.bg}}
			scr.SetCell(area.Min.X+x, area.Min.Y+y, &c)
			x += c.Width
		}
	}
}

// plain is a drawing that can't tell what changed.
type plain struct{ d drawing }

func (p plain) Draw(scr uv.Screen, area uv.Rectangle) { p.d.Draw(scr, area) }

func TestIncremental(t *testing.T) {
	t.Parallel()

	rows, n := 0, 0
	lines := []string{"one", "two", "three", "four"}
	r := New()
	draw := func() string {
		rows = 0
		tree := Column(Text(fmt.Sprintf("frame %d", n)), Fixed(4, Drawable(drawing{lines: slices.Clone(lines), rows: &rows})), Text("end"))
		return ansi.Strip(r.Render(10, 6, tree))
	}
	step := func(name string, want int) {
		t.Helper()
		out := draw()
		if rows != want {
			t.Errorf("%s: %d rows drawn, want %d", name, rows, want)
		}
		for _, l := range append([]string{fmt.Sprintf("frame %d", n), "end"}, lines...) {
			if !strings.Contains(out, l) {
				t.Errorf("%s: no %q in:\n%s", name, l, out)
			}
		}
	}
	step("the first frame", 4)
	step("nothing changed", 0)
	n++
	step("something else changed", 0)
	lines[2] = "THREE"
	step("a line changed", 1)
	lines[1], lines[3] = "TWO", "FOUR"
	step("several changed", 3)
	r.Render(20, 6, Text(""))
	step("something else was there", 4)
}

// A layout with only some changes is drawn as if all of it was new.
func TestChangedRowsMatch(t *testing.T) {
	t.Parallel()

	const w, h, parts = 40, 18, 16
	var (
		box     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
		filled  = lipgloss.NewStyle().Background(lipgloss.Color("#204060"))
		inverse = box.Reverse(true)
		words   = []string{"", "a", "世界", "one two", "a 世 b", "three\nfour", "x\n\n  世"}
		colors  = []color.Color{nil, lipgloss.Color("#803020"), lipgloss.Color("3")}
		red     = lipgloss.Color("#c03030")

		backdrops = [][]fx.Effect{
			{fx.Dim{Amount: 0.3}},
			{fx.Recolor{Fg: red, Bg: colors[2], Amount: 0.4}},
			{fx.Desaturate{Amount: 0.7}, fx.Dim{Amount: 0.5}},
			{fx.Recolor{Fg: red}},
			{shifted{fx.Dim{Amount: 0.5}}},
			{fx.Delay{Effect: fx.Recolor{Bg: red}, To: 2}},
			{striped{red}},
		}
		passes = [][]fx.Effect{
			{fx.Fade{}},
			{fx.Shimmer{From: Left}, fx.Fade{}},
			{striped{red}},
			{fx.Wipe{From: Right}},
			{fx.Fade{}, shifted{fx.Fade{}}},
		}
		rows, partly int
	)
	tree := func(s *[parts]int) Child {
		word := func(i int) string { return words[s[i]%len(words)] }
		draw := func(i int) drawing {
			return drawing{lines: []string{word(i), "still 世", word(i + 1)}, bg: colors[s[i+2]%len(colors)], rows: &rows}
		}
		at := func(i int) *tea.Cursor { return tea.NewCursor(s[i]%7, s[i]%3) }
		base := Column(
			Row(Fill(Text("title "+word(0)).Style(filled)), Auto(Text(word(1)))),
			Fixed(5, Box(inverse, Column(Text(word(2)), Box(filled, Text("in "+word(3))).Opaque()))),
			Fixed(3, Row(Fixed(12, Drawable(draw(4)).Cursor(at(7))), Fill(Drawable(plain{draw(5)})))),
			Fill(Scroll(Column(Text("s1 "+word(8)), Text("s2"), Drawable(draw(8)), Text("s3 世界")), s[9]%3)),
			Transition(float64(s[10]%5)/4, Text("status "+word(10)+"\n世 shines"), passes[s[10]%len(passes)]...),
		)
		see := Text("see  through " + word(12))
		if s[6]%2 == 0 {
			see = see.Cursor(tea.NewCursor(s[6]%6, 0)) // it's hidden on a blank cell
		}
		layers := []LayerNode{
			Layer(Box(box, Drawable(draw(9)).Cursor(at(11)))).ID("window").Anchor(Start, Start).Offset(s[11]%9, 3+s[12]%4).Size(14, 5).
				Exit(linear, fx.Fade{}),
			Layer(Column(see, Text("  世  "), Box(filled, Text(" ")).Opaque())).
				Transparent().Anchor(Center, Start).Offset(0, 2+s[13]%5),
		}
		if s[12]%3 == 0 { // partly off the screen
			at := image.Pt([...]int{-5, -1, w - 7}[s[11]%3], s[14]%h)
			layers = append(layers, Layer(Text("off the\nscreen 世")).Place(image.Rectangle{Min: at, Max: at.Add(image.Pt(11, 2))}).
				Transition(float64(s[11]%5)/4, passes[s[12]/3%len(passes)]...))
		}
		if s[13]%3 == 0 {
			layers = append(layers, Layer(Text("shadowed")).Anchor(End, End).Offset(-4, -s[14]%9).Shadow(1, 1, fx.Dim{Amount: 0.5}))
		}
		if s[14]%7 == 0 {
			layers = append(layers, Layer(Transition(0.5, Text("fading "+word(14)).Cursor(at(13)), fx.Wipe{From: fx.Left})).Anchor(Center, End))
		}
		if s[14]%3 == 0 {
			layers = append(layers, Layer(Transition(0.3, Text("tinted "+word(14)), backdrops[s[14]/3%3]...)).Anchor(End, Start).Offset(-2, 1))
		}
		if s[15]%3 == 0 {
			layers = append(layers, Layer(Text("dialog")).Anchor(Center, Center).Backdrop(backdrops[s[15]/3%len(backdrops)]...))
		}
		return Overlay(base, layers...)
	}
	now := time.Unix(100, 0)
	for seed := range uint64(30) {
		rng := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // repeatable
		var s [parts]int
		for i := range s {
			s[i] = rng.IntN(1000)
		}
		r := New(WithClock(func() time.Time { return now }))
		for step := range 60 {
			for range rng.IntN(3) {
				s[rng.IntN(parts)] = rng.IntN(1000)
			}
			got := r.ViewSize(w, h, tree(&s))
			if slices.Contains(r.r.changed, true) && slices.Contains(r.r.changed, false) {
				partly++
			}
			want := New(WithClock(func() time.Time { return now })).ViewSize(w, h, tree(&s))
			if got.Content != want.Content {
				t.Fatalf("seed %d, step %d, rows %v:\n%s\nwant:\n%s", seed, step, r.r.changed, got.Content, want.Content)
			}
			if a, b := got.Cursor, want.Cursor; (a == nil) != (b == nil) || a != nil && a.Position != b.Position {
				t.Fatalf("seed %d, step %d: cursor %+v, want %+v", seed, step, a, b)
			}
		}
	}
	if partly < 500 {
		t.Fatalf("only %d frames were drawn in part, so this tests little", partly)
	}
}

// shifted applies an effect, and then moves each row down by one, so what's in a
// row depends on the one above.
type shifted struct{ fx.Effect }

func (e shifted) Apply(s *canvas.Surface, t float64) {
	e.Effect.Apply(s, t)
	for y := s.Height() - 1; y > 0; y-- {
		for x := range s.Width() {
			s.Set(x, y, s.Cell(x, y-1))
		}
	}
}

// striped colors every other column. It's a custom effect that is rowwise.
type striped struct{ color color.Color }

func (e striped) Apply(s *canvas.Surface, t float64) {
	for at, c := range s.Cells() {
		if at.X%2 == 0 {
			c.Style.Bg = s.Mix(s.Bg(c), e.color, t)
		}
	}
}

func (striped) Rowwise() bool { return true }

// Only the rows that changed are drawn again under a backdrop that changes
// colors, and all of them under one that bloom doesn't know.
func TestChangedRowsBackdrop(t *testing.T) {
	t.Parallel()

	gray := lipgloss.Color("#808080")
	tests := []struct {
		name    string
		effects []fx.Effect
		want    []bool
	}{
		{"none", nil, []bool{false, true, false, false}},
		{"dim", []fx.Effect{fx.Dim{Amount: 0.5}}, []bool{false, true, false, false}},
		{"recolor", []fx.Effect{fx.Recolor{Fg: gray, Bg: gray, Amount: 0.5}}, []bool{false, true, false, false}},
		{"desaturate and dim", []fx.Effect{fx.Desaturate{Amount: 1}, fx.Dim{Amount: 0.5}}, []bool{false, true, false, false}},
		{"delayed", []fx.Effect{fx.Delay{Effect: fx.Dim{Amount: 0.5}}}, []bool{false, true, false, false}},
		{"custom", []fx.Effect{striped{gray}}, []bool{false, true, false, false}},
		{"wrapped", []fx.Effect{shifted{fx.Dim{Amount: 0.5}}}, nil},
		{"with another", []fx.Effect{fx.Dim{Amount: 0.5}, shifted{fx.Dim{}}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			view := func(r *Root, spinner string) string {
				return r.Render(12, 4, Overlay(Column(Text("title"), Text(spinner), Text("more"), Text("end")),
					Layer(Text("dialog")).Anchor(End, End).Backdrop(tt.effects...)))
			}
			r := New()
			view(r, "-")
			view(r, "-") // one before had nothing to compare with
			if got, want := view(r, "+"), view(New(), "+"); got != want {
				t.Errorf("drawn in part as\n%s\nwant\n%s", got, want)
			}
			if !slices.Equal(r.r.changed, tt.want) && (tt.want != nil || slices.Contains(r.r.changed, false)) {
				t.Errorf("rows %v drawn again, want %v", r.r.changed, tt.want)
			}
		})
	}
}

// Only its own rows are drawn again for a node with rowwise effects, and the
// whole frame for one with others.
func TestChangedRowsTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		effect fx.Effect
		whole  bool
	}{
		{"fade", fx.Fade{}, false},
		{"custom", striped{lipgloss.Color("#c03030")}, false},
		{"shimmer", fx.Shimmer{From: Left}, false},
		{"wipe", fx.Wipe{From: Left}, false},
		{"diagonal shimmer", fx.Shimmer{}, true},
		{"wrapped", shifted{fx.Fade{}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := 0 // drawn of what stays the same, under the node, which is wider than the frame
			view := func(r *Root, at float64) string {
				rows = 0
				return r.Render(12, 5, Column(Text("title"), Row(Fixed(20, Transition(at, Text("two\nrows that go on and on"), tt.effect))),
					Fixed(2, Drawable(drawing{lines: []string{"the", "end"}, rows: &rows}))))
			}
			r := New()
			view(r, 0.3)
			view(r, 0.3)
			want := view(New(), 0.6)
			if got := view(r, 0.6); got != want {
				t.Errorf("drawn in part as\n%s\nwant\n%s", got, want)
			}
			if whole := rows > 0; whole != tt.whole {
				t.Errorf("the whole frame is drawn again: %t, want %t", whole, tt.whole)
			}
		})
	}
}

// A layer that exits shows all that it had, also if only some of its rows were
// drawn again in the last frame.
func TestChangedRowsExit(t *testing.T) {
	setMotion(t, anim.Full)

	r, _ := presenceRoot()
	view := func(open bool, lines ...string) string {
		var layers []LayerNode
		if open {
			rows := make([]Child, len(lines))
			for i, l := range lines {
				rows[i] = Text(l)
			}
			layers = append(layers, Layer(Column(rows...)).ID("d").Place(image.Rect(1, 1, 8, 1+len(lines))).Exit(linear, fx.Fade{}))
		}
		r.Update("msg")
		return ansi.Strip(r.Render(10, 5, Overlay(Text("base"), layers...)))
	}
	view(true, "first", "old", "last")
	view(true, "first", "new", "last")
	if want := []bool{false, false, true, false, false}; !slices.Equal(r.r.changed, want) {
		t.Fatalf("rows %v drawn again, want %v", r.r.changed, want)
	}
	if s := view(false); !strings.Contains(s, "first") || !strings.Contains(s, "new") || !strings.Contains(s, "last") {
		t.Fatalf("exits as:\n%s", s)
	}

	// Nor was anything kept before for one that comes later, or at that size.
	r, _ = presenceRoot()
	view(false)
	view(true, "one")
	if s := view(false); !strings.Contains(s, "one") {
		t.Fatalf("a layer that came later exits as:\n%s", s)
	}
	r, _ = presenceRoot()
	view(true, "one")
	view(true, "one", "two")
	if s := view(false); !strings.Contains(s, "one") || !strings.Contains(s, "two") {
		t.Fatalf("a layer that grew exits as:\n%s", s)
	}
}

// A cursor can be above the frame, in an effect pass that is partly off it.
func TestChangedRowsCursorAbove(t *testing.T) {
	t.Parallel()

	r := New()
	for _, line := range []string{"old", "new"} {
		r.Render(8, 4, Overlay(Column(Text("a"), Text("b"), Text(line)),
			Layer(Column(Text("x").Cursor(tea.NewCursor(0, 0)), Text("y"))).
				Transparent().Anchor(Start, Start).Offset(3, -1)))
	}
}

func TestDrawableCursor(t *testing.T) {
	t.Parallel()

	cur := tea.NewCursor(2, 1)
	cur.Shape = tea.CursorBar
	d := func(id ID) Child {
		return Drawable(drawing{lines: []string{"abcd", "efgh"}, rows: new(int)}).Cursor(cur).ID(id).Focusable()
	}
	for name, tt := range map[string]struct {
		tree  Child
		focus ID
		want  *image.Point
	}{
		"focused":       {Row(Fixed(4, d("a")), Fixed(4, d("b"))), "a", &image.Point{X: 2, Y: 1}},
		"other focused": {Row(Fixed(4, d("a")), Fixed(4, d("b"))), "b", &image.Point{X: 6, Y: 1}},
		"none focused":  {Row(Fixed(4, d("a")), Fixed(4, d("b"))), "", nil},
		"clipped":       {Column(Fixed(1, d("a")), Text("x")), "a", nil},
		"covered":       {Overlay(d("a"), Layer(Text("over")).Anchor(Start, Start).Offset(0, 1)), "a", nil},
		"beside layer":  {Overlay(d("a"), Layer(Text("ov")).Anchor(Start, Start).Offset(0, 1)), "a", &image.Point{X: 2, Y: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var f Focus
			if tt.focus != "" {
				f.Set(tt.focus)
			}
			r := New(WithFocus(&f))
			for range 2 { // the second frame is kept
				got := r.ViewSize(8, 2, tt.tree).Cursor
				if tt.want == nil && got != nil || tt.want != nil && (got == nil || got.X != tt.want.X || got.Y != tt.want.Y || got.Shape != tea.CursorBar) {
					t.Fatalf("cursor = %+v, want %v", got, tt.want)
				}
			}
		})
	}
}
