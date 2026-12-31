// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// marks draws only the bars of a plot, in Braille so that they have eighths.
func marks(series ...Series) *Plot { return bare(series...).Marker(Braille) }

func wantPlain(t *testing.T, name string, p *Plot, w, h int, lines ...string) {
	t.Helper()
	if got, want := plain(p, w, h), strings.Join(lines, "\n"); got != want {
		t.Errorf("%s: got\n%s\nwant\n%s", name, got, want)
	}
}

func TestBarsEighths(t *testing.T) {
	t.Parallel()
	b := NewBars(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16)
	p := marks(NewSeries("", b)).Y(Linear().Range(0, 16))
	wantPlain(t, "up", p, 11, 2,
		"         ▁█",
		" ▁▂▃▄▅▆▇███")
	names := make([]string, 11)
	p.X(Linear().Range(0, 16)).Y(Categories(names...))
	wantPlain(t, "across", p, 2, 11, "", "▏", "▎", "▍", "▌", "▋", "▊", "▉", "█", "█▏", "██")

	p = marks(NewSeries("", NewBars(4, 5, 16))).Y(Linear().Range(0, 16)).Marker(Block)
	wantPlain(t, "whole cells", p, 3, 2, "  █", "███")

	// A value that's too small for an eighth still shows, but not one that's zero
	// or outside of the scale.
	p = marks(NewSeries("", NewBars(0.01, 0, 16, -0.01))).Y(Linear().Range(0, 16))
	wantPlain(t, "tiny", p, 4, 2, "  █", "▁ █")
	p = marks(NewSeries("", NewBars(5, 20, math.NaN(), math.Inf(1), 12))).Y(Linear().Range(10, 14))
	wantPlain(t, "outside", p, 5, 2, " █", " █  █")
}

func TestBarsGrouped(t *testing.T) {
	t.Parallel()
	a, b := NewSeries("a", NewBars(2, 4)), NewSeries("b", NewBars(4, 2))
	p := marks(a, b).Y(Linear().Range(0, 4))
	wantPlain(t, "side by side", p, 12, 4,
		"   ██  ██",
		"   ██  ██",
		" ████  ████",
		" ████  ████")
	p.BarSize(1, 1)
	wantPlain(t, "thin, with a gap", p, 12, 4,
		"    █   █",
		"    █   █",
		"  █ █   █ █",
		"  █ █   █ █")
	p.BarSize(0, 0).Show(1, false)
	wantPlain(t, "one hidden, which leaves its room", p, 12, 4,
		"       ████",
		"       ████",
		" ████  ████",
		" ████  ████")
	// Without room for all, they stay within their place.
	p = marks(NewSeries("", NewBars(4, 0)), NewSeries("", NewBars(4, 0)), NewSeries("", NewBars(4, 0))).Y(Linear().Range(0, 4))
	wantPlain(t, "squeezed", p, 4, 1, "██")
}

func TestBarsStacked(t *testing.T) {
	t.Parallel()
	red, blue := lipgloss.Color("#ff0000"), lipgloss.Color("#0000ff")
	one := func(c color.Color) func(int, float64) color.Color { return func(int, float64) color.Color { return c } }
	p := marks(NewSeries("a", NewBars(12, -4).Color(one(red))), NewSeries("b", NewBars(12, -4).Color(one(blue)))).
		Stacked(true).Y(Linear().Range(-8, 24))
	bloom.Render(2, 4, p)
	c := p.drawn.area.Canvas
	for i, want := range []struct {
		glyph  string
		fg, bg color.Color
	}{{fullBlock, blue, nil}, {"", nil, nil}, {"▄", red, blue}, {"", nil, nil}, {fullBlock, red, nil}, {"", nil, nil}, {"", nil, nil}, {"▄", blue, red}} {
		if glyph, st := c.look(i); glyph != want.glyph || st.Fg != want.fg || st.Bg != want.bg {
			t.Errorf("cell %d is %q in %v on %v, want %+v", i, glyph, st.Fg, st.Bg, want)
		}
	}

	// The scale fits the sums, also after one is hidden.
	p = quick(NewSeries("a", NewBars(700, 100)), NewSeries("b", NewBars(800, 100))).Stacked(true).Values(true).
		X(Categories("x", "y"))
	mustContain(t, plain(p, 40, 12), "1500", "200")
	got := plain(p.Show(1, false), 40, 12)
	mustContain(t, got, "700", "100")
	mustNotContain(t, got, "1500", "2000")

	// A stack goes on past a value that's missing.
	p.Show(1, true).SetSeries(NewSeries("a", NewBars(math.NaN(), 100)), NewSeries("b", NewBars(800, 100)))
	mustContain(t, plain(p, 40, 12), "800")
}

// TestBarsDown has bars below zero, which end where no glyph can start. The bar
// is then the background of a glyph.
func TestBarsDown(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		x, y  Scale
		w, h  int
		glyph string
	}{
		{"down", Linear(), Linear().Range(-12, 4), 1, 2, "▄"},
		{"left", Linear().Range(-12, 4), Categories("a"), 2, 1, "▌"},
	} {
		p := marks(NewSeries("", NewBars(-8))).X(tt.x).Y(tt.y)
		bloom.Render(tt.w, tt.h, p)
		c := p.drawn.area.Canvas
		over, under := 0, 1
		if tt.name == "left" {
			over, under = 1, 0
		}
		if glyph, st := c.look(over); glyph != tt.glyph || (st.Attrs&uv.AttrReverse != 0) {
			t.Errorf("%s: the cell at zero is %q with %v", tt.name, glyph, st.Attrs)
		}
		if glyph, st := c.look(under); glyph != tt.glyph || (st.Attrs&uv.AttrReverse == 0) {
			t.Errorf("%s: the cell at the end is %q with %v", tt.name, glyph, st.Attrs)
		}
	}
}

func TestBarsPointer(t *testing.T) {
	t.Parallel()
	series := func() []Series {
		return []Series{NewSeries("a", NewBars(4, 8, 2)), NewSeries("b", NewBars(8, 4, 2))}
	}
	s := newScreen(bare(series()...).X(Categories("one", "two", "three")), 30, 8)
	s.hover(2, 1).want(t, "over the first", "0:0 1:0")
	mustContain(t, s.out, "one", "■ a  4", "■ b  8")
	mustNotContain(t, s.out, "●")
	s.press(tea.KeyRight).want(t, "right", "0:1 1:1")
	s.press(tea.KeyEnd).want(t, "end", "0:2 1:2")
	s.p.Reach(ReachNear)
	s.draw()
	s.hover(6, 5).want(t, "one bar", "1:0")
	mustContain(t, s.out, "one", "b  8")
	s.p.Stacked(true)
	s.draw()
	s.hover(5, 7).want(t, "the lower of a stack", "0:0")
	s.hover(5, 2).want(t, "the upper of a stack", "1:0")

	// Across, the data are one below the other, and so are the keys.
	p := bare(series()...).Legend(LegendTop).Y(Categories("one", "two", "three"))
	s = newScreen(p, 30, 10)
	s.hover(25, 2).want(t, "in the first row", "0:0 1:0")
	mustContain(t, s.out, "one", "■ b  8")
	s.press(tea.KeyDown).want(t, "down", "0:1 1:1")
	s.press(tea.KeyUp).want(t, "up", "0:0 1:0")
	s.press(tea.KeyRight)
	if p.raised() != 0 {
		t.Errorf("right brings %d to the front", p.raised())
	}
	if got := p.Pointed()[1]; got.X != 8 || got.Y != 0 || got.Name != "b" {
		t.Errorf("the datum is %+v", got)
	}

	// Keys that the program chose do what it chose them for.
	km := DefaultPlotKeyMap()
	km.SeriesUp.Keys, km.SeriesDown.Keys = nil, nil
	s = newScreen(bare(series()...).KeyMap(km).Y(Categories("one", "two", "three")), 30, 10)
	s.press(tea.KeyHome, tea.KeyRight).want(t, "right, with other keys", "0:1 1:1")

	// A line across, for data that aren't bars.
	s = newScreen(bare(NewSeries("", dots{{4, 0}, {9, 1}})).Y(Categories("one", "two")), 30, 8)
	s.hover(25, 6).want(t, "a point in the second row", "0:1")
	mustContain(t, s.out, "───", "two")

	// A bar without a height is still there.
	s = newScreen(bare(NewSeries("", NewBars(4, 0))).X(Categories("one", "two")), 30, 8)
	s.press(tea.KeyEnd).want(t, "a zero", "0:1")
}

func TestBarsPick(t *testing.T) {
	t.Parallel()
	var got []Datum
	p := bare(NewSeries("a", NewBars(4, 8))).X(Categories("one", "two")).
		OnPick(func(d []Datum) tea.Cmd { got = d; return nil })
	newScreen(p, 20, 6).click(15, 3)
	if want := []Datum{{Name: "a", Index: 1, X: 1, Y: 8}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestBarsBand marks the bars at the crosshair, without covering them.
func TestBarsBand(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	p := marks(NewSeries("", NewBars(4, 8))).X(Categories("one", "two")).Tip(func([]Datum) bloom.Child { return nil })
	p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 0}}
	tm.render(20, 4, p)
	back := tm.theme.Row(style.Hover).GetBackground()
	if c := p.drawn.cells.CellAt(5, 0); c.Style.Bg != back {
		t.Errorf("the background over the bar is %v, want %v", c.Style.Bg, back)
	}
	if c := p.drawn.cells.CellAt(5, 3); c.Content != fullBlock {
		t.Errorf("the bar is %q", c.Content)
	}
	if c := p.drawn.cells.CellAt(15, 0); c.Style.Bg != nil {
		t.Errorf("the background of the other bar is %v", c.Style.Bg)
	}
}

func TestBarsValues(t *testing.T) {
	t.Parallel()
	// The longest bar leaves room for its value.
	for _, h := range []int{6, 9, 14} {
		rows := strings.Split(plain(quick(NewSeries("", NewBars(1000, 500))).X(Categories("a", "b")).Values(true), 40, h), "\n")
		at := slices.IndexFunc(rows, func(r string) bool { return strings.Count(r, "1000") == 1 && !strings.HasPrefix(r, "1000") })
		if at < 0 && !strings.Contains(rows[0], "1000 ┤") || strings.Contains(rows[0], "█") {
			t.Errorf("in %d rows, there's no room over the longest:\n%s", h, strings.Join(rows, "\n"))
		}
	}
	got := plain(marks(NewSeries("", NewBars(1000, -500))).Y(Categories("a", "b")).Values(true), 40, 2)
	mustContain(t, got, "█ 1000", "-500 ")

	// Nor does that of a bar that's out of sight.
	p := marks(NewSeries("", NewBars(7, 8, 9))).X(Linear().Range(0.5, 2.5)).Values(true)
	got = plain(p, 20, 6)
	mustContain(t, got, "8", "9")
	mustNotContain(t, got, "7")

	// If one is too wide, none show.
	p = marks(NewSeries("", NewBars(1, 1000, 2)), NewSeries("", NewBars(3, 4, 5))).Values(true)
	mustNotContain(t, plain(p, 18, 8), "1", "3")
	mustContain(t, plain(p, 40, 8), "1000", "3")
	for w := 10; w < 40; w++ {
		for _, gap := range []int{0, 3} {
			p = marks(NewSeries("", NewBars(500, 500)), NewSeries("", NewBars(500, 500))).Values(true).BarSize(0, gap)
			if n := strings.Count(plain(p, w, 8), "500"); n != 0 && n != 4 {
				t.Errorf("%d wide with gaps of %d: %d of 4 values show", w, gap, n)
			}
		}
	}
	mustNotContain(t, plain(marks(NewSeries("", NewBars(5, 5, 5, 5))).Values(true), 4, 4), "5")
}

// Zero can be inside of a cell, where bars start and may end too.
func TestBarsInCell(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{0, 0.01, 1, 2, 3, 5, -0.01, -1, -2, -3, -5} {
		for _, stacked := range []bool{false, true} {
			p := marks(NewSeries("", NewBars(v))).Y(Linear().Range(-16, 16)).Stacked(stacked)
			// A stack has nothing for less than an eighth.
			want := v != 0 && (!stacked || math.Abs(v) >= 1)
			if shows := strings.TrimSpace(plain(p, 1, 3)) != ""; shows != want {
				t.Errorf("stacked %v: a bar of %v shows: %v", stacked, v, shows)
			}
		}
	}
	// It doesn't cover what a stack has on the other side of zero.
	for v, want := range map[float64][]uint16{12: {0, 0, 0, 2, 1, 1, 1, 1}, -12: {1, 1, 1, 1, 2, 0, 0, 0}} {
		p := marks(NewSeries("", NewBars(v)), NewSeries("", NewBars(-v/12))).Y(Linear().Range(-16, 16)).Stacked(true)
		bloom.Render(1, 3, p)
		if got := p.drawn.area.Canvas.bars.parts[eighths : 2*eighths]; !slices.Equal(got, want) {
			t.Errorf("a stack of %v and %v: got %v at zero, want %v", v, -v/12, got, want)
		}
	}
}

func TestBarsColor(t *testing.T) {
	t.Parallel()
	red := lipgloss.Color("#ff0000")
	b := NewBars(1, 2).Color(func(_ int, v float64) color.Color {
		if v > 1 {
			return red
		}
		return nil
	})
	p := marks(NewSeries("a", b), NewSeries("b", NewBars()))
	bloom.Render(2, 1, p)
	if _, st := p.drawn.area.Canvas.look(1); st.Fg != red {
		t.Errorf("the second bar is %v", st.Fg)
	}
	// Another series at the front fades it.
	p.focused, p.front = true, 1
	bloom.Render(2, 1, p)
	if _, st := p.drawn.area.Canvas.look(1); st.Fg == red {
		t.Error("the second bar isn't faded")
	}
}

// TestBarsTime has a bar for each hour, one of which is missing.
func TestBarsTime(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, time.March, 9, 10, 0, 0, 0, time.UTC)
	var at []float64
	for _, h := range []int{0, 1, 3} {
		at = append(at, Unix(start.Add(time.Duration(h)*time.Hour)))
	}
	b := NewBars(4, 4, 4, 9).At(at...) // the last has no time
	p := marks(NewSeries("", b)).X(Time().In(time.UTC)).Y(Linear().Range(0, 4))
	wantPlain(t, "hours", p, 16, 1, " ██  ██      ██")
	lo, hi := p.drawn.area.XScale.Domain()
	if want := Unix(start.Add(-30 * time.Minute)); lo != want || hi != want+4*3600 {
		t.Errorf("the scale is from %v to %v", lo, hi)
	}
	wantPlain(t, "a log scale", marks(NewSeries("", NewBars(1, 10, 100, 0))).Y(Log()), 8, 2, "     █", " ▁ █ █")
}

// TestBarsEven draws every bar and every gap of categories alike.
func TestBarsEven(t *testing.T) {
	t.Parallel()
	for w := 30; w < 90; w++ {
		p := marks(NewSeries("", NewBars(1, 1, 1, 1, 1))).X(Categories("a", "b", "c", "d", "e"))
		runs := map[string]bool{}
		for r := range strings.FieldsSeq(plain(p, w, 1)) {
			runs[r] = true
		}
		var gaps []int
		for i := range p.drawn.area.hits {
			if i > 0 {
				gaps = append(gaps, int(p.drawn.area.hits[i].box[0]-p.drawn.area.hits[i-1].box[0]))
			}
		}
		if len(runs) != 1 || slices.Min(gaps) != slices.Max(gaps) {
			t.Errorf("in %d cells, the bars are uneven:\n%s", w, plain(p, w, 1))
		}
	}
}

// TestBarsBehind draws a line over bars, which are the background of its cells.
func TestBarsBehind(t *testing.T) {
	t.Parallel()
	red, blue := lipgloss.Color("#ff0000"), lipgloss.Color("#0000ff")
	c := NewCanvas(2, 1, Braille)
	c.bar(0, 1, 0, eighths, paint{color: red})
	c.Line(0, 0, 3, 0, Pen{Color: blue})
	if glyph, st := c.look(0); glyph != "⠉" || st.Fg != blue || st.Bg != red {
		t.Errorf("over the bar: %q in %v on %v", glyph, st.Fg, st.Bg)
	}
	if glyph, st := c.look(1); glyph != "⠉" || st.Bg != nil {
		t.Errorf("beside the bar: %q on %v", glyph, st.Bg)
	}
	c.Reset(2, 1, Braille)
	if glyph, _ := c.look(0); glyph != "" {
		t.Errorf("after a reset: %q", glyph)
	}

	// Of three bars in a cell, the two largest show.
	c.bar(0, 1, 0, 3, paint{color: red})
	c.bar(0, 1, 3, 4, paint{})
	c.bar(0, 1, 4, 8, paint{color: blue})
	if glyph, st := c.look(0); glyph != "▃" && glyph != "▄" || st.Fg != red || st.Bg != blue {
		t.Errorf("three in a cell: %q in %v on %v", glyph, st.Fg, st.Bg)
	}
}

// wrapped is a mark with bars in it, which the plot doesn't know of.
type wrapped struct{ *Bars }

func TestBarsWrapped(t *testing.T) {
	t.Parallel()
	wantPlain(t, "wrapped", marks(NewSeries("", wrapped{NewBars(1, 2)})), 2, 2, " █", "██")
	names := Categories("a", "b")
	wantPlain(t, "across", marks(NewSeries("", wrapped{NewBars(1, 2)})).Y(names), 4, 2, "██", "████")
	wantPlain(t, "beside others", marks(NewSeries("", NewBars(4)), NewSeries("", wrapped{NewBars(0, 2)})).Y(names), 4, 2, "███▎", "█▋")
}

func TestCategories(t *testing.T) {
	t.Parallel()
	s := Categories("a", "b", "c", "d", "e", "f", "g")
	s = s.Fit(s.Extent())
	for n, want := range map[int]string{1: "a", 2: "ae", 3: "adg", 4: "aceg", 7: "abcdefg", 100: "abcdefg"} {
		var labels []string
		for _, tick := range s.Ticks(n) {
			labels = append(labels, tick.Label)
		}
		if got := strings.Join(labels, ""); got != want {
			t.Errorf("%d ticks: got %q, want %q", n, got, want)
		}
	}
	for v, want := range map[float64]string{0: "a", 6: "g", 7: "7", 1.5: "1.5", -1: "-1"} {
		if got := s.Text(v); got != want {
			t.Errorf("text of %v: got %q, want %q", v, got, want)
		}
	}
	if got := Categories("a").Format(func(float64) string { return "x" }).Text(0); got != "x" {
		t.Errorf("with a format: got %q", got)
	}
	s.flip = true
	if at := s.At(0); at < 0.9 || math.Abs(s.Value(at)) > 1e-9 {
		t.Errorf("flipped, the first is at %v, which is %v", at, s.Value(at))
	}
	// Long names leave room for the bars.
	p := quick(NewSeries("", NewBars(1, 2))).Y(Categories("a name that is much too long", "short"))
	mustContain(t, plain(p, 30, 8), "a name th… ┤", "short ┤", "█")
	mustContain(t, plain(NewPlot().X(Categories()), 40, 8), "No data")
}

// TestBarsSizes draws bars in every small size, which must neither panic nor go
// outside of the room.
func TestBarsSizes(t *testing.T) {
	t.Parallel()
	names := Categories("one", "two", "three", "four")
	for w := 1; w < 40; w++ {
		for h := 1; h < 14; h++ {
			for i := range 8 {
				p := NewPlot(NewSeries("a", NewBars(5, -3, 2.5, 0)), NewSeries("b", NewBars(-2, 1e6, 4)),
					NewSeries("c", NewBars(1, 2, 3, 4, 5, 6))).Values(true).Stacked(i&1 != 0).X(names)
				if i&2 != 0 {
					p.X(Linear()).Y(names)
				}
				if i&4 != 0 {
					p.BarSize(2, 1).Marker(Block)
				}
				p.aim = aim{by: aimKeys, at: hit{x: 1, y: 1}}
				out := bloom.Render(w, h, p)
				if lipgloss.Height(out) > h || lipgloss.Width(out) > w {
					t.Errorf("%d×%d is too large:\n%s", w, h, out)
				}
			}
		}
	}
}
