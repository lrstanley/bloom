// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"charm.land/lipgloss/v2"

	"bloomfx.dev/bloom/canvas"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func TestCursorHiddenByEffects(t *testing.T) {
	t.Parallel()

	tree := Transition(0, Text("abc").Cursor(tea.NewCursor(0, 0)), fx.Wipe{From: fx.Left})
	r := New()
	for range 2 { // the second frame is not composited again
		if v := r.ViewSize(5, 1, tree); v.Cursor != nil {
			t.Fatalf("cursor on a cell an effect hid: %+v", v.Cursor)
		}
	}
}

func TestPointerEffectsAreDrawnAgain(t *testing.T) {
	t.Parallel()

	dim := &fx.Dim{Amount: 0}
	for _, e := range []fx.Effect{dim, fx.Delay{Effect: dim}, fx.Reverse{Effect: fx.Reverse{Effect: dim}}} {
		dim.Amount = 0
		tree := Overlay(Text("base").Style(lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff"))), Layer(Text("x")).Anchor(End, End).Backdrop(e))
		r := New()
		first := r.Render(8, 1, tree)
		dim.Amount = 1
		if second := r.Render(8, 1, tree); second == first {
			t.Fatalf("a changed pointer effect in %T was not drawn", e)
		}
	}
}

// uncomparable is an effect that cannot be compared with ==. No named field
// shows that at a glance.
type uncomparable struct{ _ [0]func() }

// uncomparableApplied counts the calls of Apply. A counter in the effect
// would be a pointer, and an effect with one is drawn again for that alone.
var uncomparableApplied atomic.Int32

func (uncomparable) Apply(*canvas.Surface, float64) { uncomparableApplied.Add(1) }

func TestUncomparableEffectsAreDrawnAgain(t *testing.T) {
	t.Parallel()

	for _, e := range []fx.Effect{uncomparable{}, fx.Delay{Effect: uncomparable{}}} {
		r := New()
		for i := range 2 {
			before := uncomparableApplied.Load()
			r.Render(8, 1, Transition(0.5, Text("x"), e))
			if uncomparableApplied.Load() == before {
				t.Errorf("frame %d didn't apply %T", i, e)
			}
		}
	}
}

func TestEffectsAreSnapshotted(t *testing.T) {
	t.Parallel()

	// A caller reusing a slice of effects must not make the next frame look
	// the same as the last.
	effects := []fx.Effect{fx.Recolor{Fg: lipgloss.Color("#111111")}}
	tree := Overlay(Text("base").Style(lipgloss.NewStyle()), Layer(Text("x")).Anchor(End, End).Backdrop(effects...))
	r := New()
	first := r.Render(10, 2, tree)
	effects[0] = fx.Recolor{Fg: lipgloss.Color("#eeeeee")}
	if second := r.Render(10, 2, tree); second == first {
		t.Fatal("a changed effect in a reused slice was not drawn")
	}
}

func TestBorderFx(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xff, A: 0xff}
	var given image.Rectangle
	spy := fx.Func(func(s *canvas.Surface, _ float64) { given = s.Rect() })
	box := Box(rounded.Margin(1), Text("in")).
		Edge(Top, Start, Text("t")).
		BorderFx(1, spy, fx.Recolor{Fg: red})
	out := Render(8, 6, box)

	// The effects are given the box without its margins, so the border is
	// the edge of their area.
	if want := image.Rect(1, 1, 7, 5); given != want {
		t.Fatalf("effects were given %v, want %v", given, want)
	}
	c := canvas.Parse(out, ansi.GraphemeWidth)
	if got := c.CellAt(1, 1); got.Content != "╭" || got.Style.Fg != red {
		t.Fatalf("the border was not recolored: %+v", got)
	}
	for _, p := range []image.Point{{2, 2}, {3, 1}} {
		if got := c.CellAt(p.X, p.Y); got.Style.Fg != nil {
			t.Fatalf("what is inside or on an edge was recolored at %v: %+v", p, got)
		}
	}
}

func TestBorderFxUnchangedFrame(t *testing.T) {
	t.Parallel()

	tree := func(t float64) Child {
		return Box(rounded, Text("x")).BorderFx(t, fx.Chase{To: color.RGBA{R: 0xff, A: 0xff}})
	}
	r := New()
	first := r.Render(10, 4, tree(0.25))
	if again := r.Render(10, 4, tree(0.25)); unsafe.StringData(first) != unsafe.StringData(again) {
		t.Fatal("an unchanged frame with border effects was drawn again")
	}
	if changed := r.Render(10, 4, tree(0.5)); changed == first {
		t.Fatal("a frame whose border effects moved on was not drawn")
	}
}

func TestBorderFxNoBorder(t *testing.T) {
	t.Parallel()

	// A box that is all margin has no border or padding for its effects to
	// change.
	box := Box(lipgloss.NewStyle().Margin(1), nil).BorderFx(1, fx.Recolor{Bg: color.RGBA{R: 0xff, A: 0xff}})
	if got := Render(2, 2, box); strings.Contains(got, "\x1b[") {
		t.Fatalf("effects changed the margins: %q", got)
	}
}

func TestFrameFollowsStyleChanges(t *testing.T) {
	t.Parallel()

	// The frame computed for a box's style is reused from the last frame
	// only while the style stays the same.
	r := New()
	tree := func(pad int) Child {
		return Row(Box(rounded.Padding(0, pad), Text("x").ID("x")), Space())
	}
	r.Render(20, 3, tree(0))
	r.Render(20, 3, tree(3))
	expectRect(t, r.Frame(), "x", image.Rect(4, 1, 5, 2))
}

// TestStretchedFrame checks that a box draws its frame as Lip Gloss draws
// it at the box's size, whether the frame is stretched or drawn whole.
func TestStretchedFrame(t *testing.T) {
	t.Parallel()

	red, blue, gray := lipgloss.Color("#ff0000"), lipgloss.Color("#0000ff"), lipgloss.Color("#303030")
	styles := map[string]struct {
		style   lipgloss.Style
		stretch bool
	}{
		"rounded":      {lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(red), true},
		"background":   {lipgloss.NewStyle().Border(lipgloss.ThickBorder()).Background(gray).Padding(1, 2), true},
		"margins":      {lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Margin(1, 2).MarginBackground(blue).Padding(0, 1), true},
		"sides":        {lipgloss.NewStyle().Border(lipgloss.DoubleBorder(), true, false, true, true).BorderTopForeground(red).BorderLeftForeground(blue), true},
		"reverse":      {lipgloss.NewStyle().Border(lipgloss.BlockBorder()).Reverse(true).Foreground(red), true},
		"padding only": {lipgloss.NewStyle().Padding(1).Background(blue), true},
		"pattern":      {lipgloss.NewStyle().Border(lipgloss.Border{Top: "-=", Bottom: "-=", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"}), false},
		"wide":         {lipgloss.NewStyle().Border(lipgloss.Border{Top: "世", Bottom: "世", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"}), false},
		"blend":        {lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForegroundBlend(red, blue), false},
		"repeating":    {lipgloss.NewStyle().Border(lipgloss.Border{Top: "aab", Bottom: "-", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"}), false},
		"combining":    {lipgloss.NewStyle().Border(lipgloss.Border{Top: "\u0301", Bottom: "-", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"}), false},
		"transform":    {lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Transform(func(string) string { return "xx\nxx" }), false},
		"own width":    {lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Width(12), false},
	}
	for name, tt := range styles {
		for _, size := range []image.Point{{40, 12}, {17, 9}, {9, 7}, {7, 5}, {3, 3}} {
			t.Run(fmt.Sprintf("%s %dx%d", name, size.X, size.Y), func(t *testing.T) {
				t.Parallel()
				r := newRenderer(ansi.GraphemeWidth)
				got := r.render(size.X, size.Y, Box(tt.style, nil))
				if r.boxes[0].cramped {
					t.Skip("a box smaller than its frame is not drawn")
				}
				want, _ := textOf(TextNode{style: tt.style, styled: true}, size.X, size.Y, ansi.GraphemeWidth)
				if a, b := cellsOf(got, size), cellsOf(want, size); a != b {
					t.Fatalf("got:\n%s\nwant:\n%s", a, b)
				}
				stretched := false
				for _, o := range r.prevOps {
					stretched = stretched || o.kind == opStretch
				}
				f := frameOf(tt.style)
				if fits := size.X >= f.l+f.r+2 && size.Y >= f.t+f.b+2; stretched != (tt.stretch && fits) {
					t.Fatalf("stretched = %v", stretched)
				}
			})
		}
	}
}

// What is inside a box in reverse video is drawn on its fill, like on a
// background, and what is on its edges isn't.
func TestReversedBox(t *testing.T) {
	t.Parallel()

	rev := lipgloss.NewStyle().Reverse(true)
	green, onBlue := lipgloss.NewStyle().Foreground(lipgloss.Color("2")), lipgloss.NewStyle().Background(lipgloss.Color("4"))
	for name, tt := range map[string]struct {
		node Child
		w, h int
		want string
	}{
		"text": {Box(rev, Text("ab")), 4, 1, "\x1b[7mab  \x1b[m"},
		"row":  {Box(rev, Row(Text("a"), Fixed(1, nil), Text("b"))), 4, 1, "\x1b[7ma b \x1b[m"},
		// A color of the text's own is kept, and so is its background. Other
		// cells take the color of the fill.
		"colors": {
			Box(rev.Foreground(lipgloss.Color("1")), Row(Text("a").Style(green), Text("b").Style(onBlue), Text("c"))), 4, 1,
			"\x1b[32;7ma\x1b[39;44;27mb\x1b[31;49;7mc \x1b[m",
		},
		"nested": {Box(rev, Box(lipgloss.NewStyle().PaddingLeft(1), Text("a"))), 3, 1, "\x1b[7m a \x1b[m"},
		"bordered": {
			Box(rev.Border(lipgloss.NormalBorder()), Text("a")).Edge(Top, Start, Text("t")), 5, 3,
			"┌─t─┐\n│\x1b[7ma  \x1b[m│\n└───┘",
		},
		"opaque": {
			Box(rev, Row(Box(lipgloss.NewStyle(), Text("a")).Opaque(), Text("b"))), 3, 1,
			"a\x1b[7mb \x1b[m",
		},
		"opaque in a nested one": {
			Box(rev, Box(rev, Row(Box(lipgloss.NewStyle(), Text("a")).Opaque(), Text("b")))), 3, 1,
			"a\x1b[7mb \x1b[m",
		},
		"opaque in a transparent layer": {
			Box(rev, Overlay(Text("xyz"), Layer(Row(Box(lipgloss.NewStyle(), Text("a")).Opaque(), Text(" b"))).Transparent())), 3, 1,
			"a\x1b[7myb\x1b[m",
		},
		"beside": {Row(Text("a"), Fill(Box(rev, Text("b")))), 3, 1, "a\x1b[7mb \x1b[m"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := Render(tt.w, tt.h, tt.node); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// A slot in a box in reverse video keeps the fill while it moves with effects,
// though it's drawn after what's beside it.
func TestReversedBoxMoves(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	r := New(WithClock(func() time.Time { return now }))
	slot := func(name string) Child {
		return Fixed(4, Text(name)).ID(ID(name)).Animate(linear...).MoveWith(fx.Fly{Seed: 1})
	}
	tree := func(a, b string) Child { return Box(lipgloss.NewStyle().Reverse(true), Row(slot(a), slot(b))) }
	r.Render(8, 1, tree("aaaa", "bbbb"))
	r.Render(8, 1, tree("bbbb", "aaaa"))
	c := canvas.New(8, 1, ansi.GraphemeWidth)
	c.Blit(canvas.Parse(r.Render(8, 1, tree("bbbb", "aaaa")), ansi.GraphemeWidth), c.Bounds(), c.Bounds())
	for x := range 8 {
		if cell := c.CellAt(x, 0); cell.Style.Attrs&uv.AttrReverse == 0 {
			t.Errorf("cell %d, %q, isn't on the fill", x, cell.Content)
		}
	}
}

// The marks of opaque boxes never reach the terminal, even from a layer that
// floats out of the box in reverse video that it is in.
func TestOpaqueMarksRemoved(t *testing.T) {
	t.Parallel()

	opaque := Box(lipgloss.NewStyle(), Text("a\nb")).Opaque()
	for name, node := range map[string]Child{
		"floating": Column(Fixed(1, Box(lipgloss.NewStyle().Reverse(true),
			Overlay(Overlay(Text("x"), Layer(opaque).Anchor(Start, Start).Offset(0, 1).Float()))))),
		"transparent": Overlay(Text("x"), Layer(opaque).Transparent()),
	} {
		if got := Render(4, 4, node); strings.Contains(got, "\x00") || !strings.Contains(got, "b") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The marks don't reach the terminal while a layer leaves either, when it's drawn
// from the cells it had.
func TestOpaqueMarksRemovedLeaving(t *testing.T) {
	setMotion(t, anim.Full)

	opaque := Box(lipgloss.NewStyle(), Text("a b")).Opaque()
	for name, layer := range map[string]LayerNode{
		"transparent": Layer(opaque).Transparent(),
		"reversed":    Layer(Box(lipgloss.NewStyle().Reverse(true), opaque)),
	} {
		r, wait := presenceRoot()
		view := func(layers ...LayerNode) string {
			r.Update("msg")
			return r.Render(5, 1, Overlay(Text(""), layers...))
		}
		view(layer.ID("layer").Exit(linear, fx.Fade{}))
		view()
		wait(time.Second / 10)
		if got := view(); strings.Contains(got, "\x00") || !strings.Contains(got, "b") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// cellsOf draws s on a canvas of the given size, and returns the text and
// style of each cell. Frames that look the same compare equal, even when
// they are written with different escape sequences.
func cellsOf(s string, size image.Point) string {
	c := canvas.New(size.X, size.Y, ansi.GraphemeWidth)
	c.Blit(canvas.Parse(s, ansi.GraphemeWidth), c.Bounds(), c.Bounds())
	var out strings.Builder
	for y := range size.Y {
		for x := range size.X {
			cell := c.CellAt(x, y)
			fmt.Fprintf(&out, "%q%v%v%d|", cell.Content, cell.Style.Fg, cell.Style.Bg, cell.Style.Attrs)
		}
		out.WriteByte('\n')
	}
	return out.String()
}

// BenchmarkBorderFrame draws a 200×60 box. Its border has a title, a
// counter, and a scrollbar that can be dragged, and a color that chases
// around it a little further each frame.
func BenchmarkBorderFrame(b *testing.B) {
	lines := strings.TrimSuffix(strings.Repeat("a line of the list\n", 400), "\n")
	r := New()
	tree := func(t float64) Child {
		return Box(rounded, Scroll(Text(lines).ID("body"), 100)).
			Edge(Top, Start, Text(" title ")).
			Edge(Top, End, Text("101-158 of 400")).
			Edge(Right, Stretch, ScrollbarOf("body").OnScroll(func(int) tea.Cmd { return nil })).
			BorderFx(t, fx.Chase{To: color.RGBA{R: 0xff, A: 0xff}})
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.Render(benchW, benchH, tree(float64(i%100)/100))
	}
}

// A node drawn with effects sits on the background of the box around it, as
// it does without effects. Where nothing has a background, fading never adds
// one, so a translucent terminal background stays translucent.
func TestTransitionKeepsBackground(t *testing.T) {
	bg := color.RGBA{0x20, 0x20, 0x30, 0xff}
	painted := lipgloss.NewStyle().Background(bg)
	effects := map[string][]fx.Effect{
		"fade":    {fx.Fade{}},
		"stagger": {fx.Stagger{Effect: fx.Fade{}, From: fx.Top}},
		"shade":   {fx.Shade{}},
		"none":    nil,
	}
	for name, eff := range effects {
		for _, p := range []float64{0, 0.3, 0.7, 1} {
			for _, paint := range []bool{true, false} {
				style, want := lipgloss.NewStyle(), 0
				if paint {
					style, want = painted, 3
				}
				out := Render(6, 3, Box(style, Column(Text("top"), Transition(p, Column(Text("ab"), Text("cd")), eff...))))
				if got := strings.Count(out, "48;2;32;32;48"); got != want {
					t.Errorf("%s at %v, painted %v: %d rows on the box's background, want %d:\n%q", name, p, paint, got, want, out)
				}
				if !paint && strings.Contains(out, "48;") {
					t.Errorf("%s at %v: a background where none was:\n%q", name, p, out)
				}
			}
		}
	}
}
