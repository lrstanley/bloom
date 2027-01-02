// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// market is how a price went, a candle at a time.
func market(n int) []Candle {
	out, v := make([]Candle, n), 100.0
	for i := range out {
		open := v
		v += 6 * math.Sin(float64(i)*1.3) * math.Cos(float64(i)/7)
		out[i] = Candle{Open: open, Close: v, High: max(open, v) + 1 + float64(i%4), Low: min(open, v) - 1 - float64(i%3)}
	}
	return out
}

func TestCandles(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	fixed := func(k *Candles) *Plot {
		return marks(NewSeries("", k)).X(Linear().Range(0, 4)).Y(Linear().Range(0, 7))
	}
	// Each of 4 rows has two halves, so a value has one of its own.
	shapes := fixed(NewCandles(Candle{2, 7, 0, 5}, Candle{5, 5, 2, 2}, Candle{3, 3, 3, 3}, Candle{1, nan, 0, 1}, Candle{0, 5, 0, 1}))
	wantPlain(t, "shapes", shapes, 5, 4, "│", "┃┃  │", "┃┃╹ │", "│   ┃")
	if got, want := plainText(terminals()["nocolor"].render(5, 4, shapes)), "│\n┃█  │\n┃█╹ │\n│   ┃"; got != want {
		t.Errorf("without colors: got\n%s\nwant\n%s", got, want)
	}
	wantPlain(t, "one column", marks(NewSeries("", NewCandles(Candle{4, 5, 3, 3}, Candle{3, 7, 3, 6}, Candle{6, 6, 0, 2}))).
		X(Linear().Range(-90, 90)).Y(Linear().Range(0, 7)), 5, 4,
		"  │", "  ╽", "  ┃", "  │")

	k := NewCandles().Keep(2)
	k.Push(1, Candle{1, 1, 1, 1}).Push(2, Candle{2, 2, 2, 2}).Push(3, Candle{3, 3, 3, 3}).Push(3, Candle{3, 9, 3, 4})
	if len(k.candles) != 2 || k.candles[1].High != 9 || k.closes.ys[1] != 4 {
		t.Errorf("it has %v, closing at %v", k.candles, k.closes.ys)
	}
	if got := k.Details(2); len(got) != 4 || got[1] != (Detail{"high", 9}) || k.Details(0) != nil || k.Details(3) != nil {
		t.Errorf("the details are %v", got)
	}
}

func TestCandleColors(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	sc := tm.theme.Scope
	for name, tt := range map[string]struct {
		k          *Candles
		rise, fall style.Tone
	}{
		"usual":   {NewCandles(Candle{1, 2, 1, 2}, Candle{2, 2, 1, 1}), style.Success, style.Danger},
		"swapped": {NewCandles(Candle{1, 2, 1, 2}, Candle{2, 2, 1, 1}).Tones(style.Danger, style.Info), style.Danger, style.Info},
	} {
		p := marks(NewSeries("", tt.k))
		tm.render(2, 2, p)
		for x, tone := range []style.Tone{tt.rise, tt.fall} {
			if got := p.drawn.cells.CellAt(x, 0).Style.Fg; !blend.Same(got, PenFor(sc, tone).Color) {
				t.Errorf("%s: candle %d is %v, want that of %v", name, x, got, tone)
			}
		}
	}
}

func TestCandlesZoomed(t *testing.T) {
	t.Parallel()
	p := NewPlot(NewSeries("", NewCandles(market(4000)...))).Zoom(ZoomAlong).ZoomTo(1000, 1040)
	s := newScreen(p, 60, 12)
	if n := len(p.drawn.area.hits); n > 50 {
		t.Errorf("there are %d to point at", n)
	}
	s.press(tea.KeyEnd).want(t, "the last", "0:3999")
	mustContain(t, s.out, "open", "high", "low", "close")
	s.press(tea.KeyHome).want(t, "the first", "0:0")
}

func TestRanges(t *testing.T) {
	t.Parallel()
	rs := []Range{{0, 7}, {3, 4}, {math.NaN(), 2}, {5, 2}}
	wantPlain(t, "thin", marks(NewSeries("", NewRanges(rs...))).X(Linear().Range(0, 3)).Y(Linear().Range(0, 7)), 4, 4,
		"│", "│╷ │", "│╵ │", "│")
	wantPlain(t, "thick", marks(NewSeries("", NewRanges(rs...).Thick(true))).X(Linear().Range(0, 3)).Y(Linear().Range(0, 7)), 4, 4,
		"┃", "┃╻ ┃", "┃╹ ┃", "┃")
	wantPlain(t, "across", marks(NewSeries("", NewRanges(Range{0, 7}, Range{3, 4}))).Y(Categories("a", "b")).X(Linear().Range(0, 7)), 4, 2,
		"────", " ╶╴")

	// The box has both ends, instead of the middle.
	p := NewPlot(NewSeries("", NewRanges(Range{1, 4}, Range{2, 9}).At(10, 20)), NewSeries("mean", NewPoints(3, 5).At(10, 20)))
	s := newScreen(p, 40, 12).press(tea.KeyEnd)
	mustContain(t, s.out, "high  9", "low   2", "mean  5")
	mustNotContain(t, s.out, "5.5")
}

func TestQuartilesOf(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	for name, tt := range map[string]struct {
		in   []float64
		want Quartiles
	}{
		"five":    {[]float64{5, 1, 4, 2, 3}, Quartiles{1, 2, 3, 4, 5}},
		"between": {[]float64{0, 10}, Quartiles{0, 2.5, 5, 7.5, 10}},
		"one":     {[]float64{7, nan, math.Inf(1)}, Quartiles{7, 7, 7, 7, 7}},
	} {
		if got := QuartilesOf(tt.in...); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
	if q := QuartilesOf(); q.whole() {
		t.Errorf("nothing has %v", q)
	}
	in := []float64{2, 1}
	QuartilesOf(in...)
	if in[0] != 2 {
		t.Error("it sorts the values of the caller")
	}
}

func TestBoxes(t *testing.T) {
	t.Parallel()
	q := Quartiles{0, 2, 4, 6, 8}
	up := func(b ...*Boxes) *Plot {
		var ss []Series
		for _, b := range b {
			ss = append(ss, NewSeries("", b))
		}
		return marks(ss...).Y(Linear().Range(0, 8)).X(Categories("a"))
	}
	// Without colors, the box is solid and its middle is a gap.
	wantPlain(t, "up", up(NewBoxes(q)), 5, 8,
		"  │", "  │", " ███", " ▁▁▁", " ███", " ███", "  │", "  │")
	wantPlain(t, "side by side", up(NewBoxes(q), NewBoxes(q)).BarSize(1, 1), 7, 4,
		"  │ │", "  ▁ ▁", "  █ █", "  │ │")
	wantPlain(t, "across", marks(NewSeries("", NewBoxes(q))).X(Linear().Range(0, 8)).Y(Categories("a")).BarSize(1, 0), 16, 1,
		"────████┃███────")
	wantPlain(t, "nothing", up(NewBoxes(QuartilesOf())), 5, 4, "")
	wantPlain(t, "all the same", up(NewBoxes(QuartilesOf(4))), 5, 4, "", " ▁▁▁")

	p := NewPlot(NewSeries("ms", NewBoxes(q, Quartiles{1, 2, 3, 5, 9}))).X(Categories("orders", "search"))
	s := newScreen(p, 50, 14).press(tea.KeyEnd)
	s.want(t, "the last", "0:1")
	mustContain(t, s.out, "search", "max     9", "q3      5", "median  3", "q1      2", "min     1")
}

func TestBetween(t *testing.T) {
	t.Parallel()
	a, b := NewLine(8, 8, 8, 0, 0, 0), NewLine(0, 0, 0, 8, 8, 8)
	p := func(m *Between, marker Marker) *Plot { return marks(NewSeries("", m)).Marker(marker) }
	tinted := func(tm terminal, p *Plot) (out []string) {
		tm.render(6, 4, p)
		c := p.drawn.area.Canvas
		c.tints = room(c, c.tints) // which there are none of if nothing is behind
		for y := range 4 {
			line := ""
			for x := range 6 {
				switch got, _ := c.tinted(y*6+x, "", uv.Style{}, nil); got {
				case "":
					line += "."
				default:
					line += got
				}
			}
			out = append(out, line)
		}
		return out
	}
	tm := terminals()["nocolor"]
	if got, want := tinted(tm, p(NewBetween(a, b).Tones(style.Success, style.Danger), Block)), []string{"░░░▒▒▒", "░░░▒▒▒", "░░░▒▒▒", "....▒▒"}; len(got) != len(want) {
		t.Errorf("got %q", got)
	} else if got[1] != want[1] {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := tinted(tm, p(NewBetween(a, a), Braille)); slices.ContainsFunc(got, func(s string) bool { return s != "......" }) {
		t.Errorf("there's something between a line and itself: %q", got)
	}
	// Only as far as both go.
	short := tinted(tm, p(NewBetween(a, NewLine(0, 0, 0)), Braille))
	if short[1] != "░░░..." {
		t.Errorf("it goes on past the end of a line: %q", short)
	}
	// Every cell of it is filled, also those with nothing else in them.
	full := NewPlot(NewSeries("", NewBetween(NewLine(8, 8), NewLine(0, 0)).Tones(style.Success, style.Danger)))
	scr := uv.NewScreenBuffer(12, 6)
	uv.NewStyledString(terminals()["truecolor"].render(12, 6, full)).Draw(scr, scr.Bounds())
	for y := 1; y < 4; y++ {
		for x := 4; x < 10; x++ {
			if scr.CellAt(x, y).Style.Bg == nil {
				t.Errorf("cell %d,%d isn't filled", x, y)
			}
		}
	}
	// Lines out of order have nothing between them.
	if got := tinted(tm, p(NewBetween(NewLine(1, 2).At(5, 0), b), Braille)); got[1] != "......" {
		t.Errorf("got %q", got)
	}

	// In color, it's behind what's there.
	colored := terminals()["truecolor"]
	q := NewPlot(NewSeries("", NewBetween(a, b).Tones(style.Success, style.Danger)), NewSeries("a", a), NewSeries("b", b)).
		Axes(GridY).Legend(NoLegend)
	out := colored.render(24, 9, q)
	for x, tone := range map[int]style.Tone{2: style.Success, 21: style.Danger} {
		if got := q.drawn.cells.CellAt(x, 4).Style.Bg; !blend.Same(got, PenFor(colored.theme.Scope, tone).Fill) {
			t.Errorf("at %d, it's %v, want that of %v", x, got, tone)
		}
	}
	mustContain(t, ansi.Strip(out), "┈")
}

func TestBoxLines(t *testing.T) {
	t.Parallel()
	box := func(m Mark) *Plot { return bare(NewSeries("", m)).Marker(Box) }
	for name, tt := range map[string]struct {
		m    Mark
		want []string
	}{
		"up and down": {NewLine(0, 2, 2, 0, 1), []string{" ╭─╮", " │ │╷", "─╯ ╰╯"}},
		"steps":       {NewLine(0, 2, 2, 1, 1).Step(true), []string{" ╭─╮", " │ ╰─", "─╯"}},
		"alone":       {NewLine(0, math.NaN(), 1, math.NaN(), 2), []string{"    •", "  •", "•"}},
		"points":      {NewPoints(0, 2, 1, 2, 0).Dots(true), []string{" • •", "  •", "•   •"}},
		"no change":   {NewLine(1, 1, 1, 1, 1), []string{"", "─────"}},
	} {
		wantPlain(t, name, box(tt.m).Y(Linear().Range(0, 2)), 5, 3, tt.want...)
	}
	// Several values in a column are one line, and one in front isn't cut by others.
	wantPlain(t, "dense", box(NewLine(0, 2, 0, 2, 0, 2)).Y(Linear().Range(0, 2)), 1, 3, "╷", "│", "╵")
	two := bare(NewSeries("", NewLine(0, 2, 2)), NewSeries("", NewLine(1, 1, 1))).Marker(Box)
	wantPlain(t, "crossing", two, 3, 3, " ╭─", "───", "─╯")
	wantPlain(t, "area", box(NewLine(0, 2, 2).Area(true)), 3, 3, " ╭─", " │░", "─╯░")
}

func TestASCII(t *testing.T) {
	t.Parallel()
	p := NewPlot(append(lines(), NewSeries("points", NewPoints(900, 200).At(10, 40)), NewSeries("ranges", NewRanges(Range{100, 800}).At(25)))...).
		Titles("minutes", "requests/s").Marker(ASCII).Axes(AxisX|AxisY|GridX|GridY|ZeroLine).
		Notes(RuleY(500).Label("limit"), SpanX(5, 9).Label("outage of all that there is in the world")).Zoom(ZoomAlong)
	others := []*Plot{
		NewPlot(NewSeries("a", NewBars(3, -2, 5)), NewSeries("b", NewBars(1, 2, -3))).Values(true),
		NewPlot(NewSeries("a", NewBars(3, -2, 5)), NewSeries("b", NewBoxes(QuartilesOf(1, 2, 3, 9)))).Y(Categories("x", "y", "z")),
		NewPlot(NewSeries("a", NewHistory(3, 2, 5)), NewSeries("b", NewHistory(1, 2, 3).Down(true))).Axes(AxisY | ZeroLine),
		NewPlot(NewSeries("a", NewCandles(market(9)...)), NewSeries("b", NewBetween(NewLine(99, 109), NewLine(101, 99)))),
		p,
	}
	for i, p := range others {
		p.Marker(ASCII)
		s := newScreen(p, 60, 16).press(tea.KeyHome, tea.KeyRight)
		for _, tm := range terminals() {
			got := ansi.Strip(tm.render(60, 16, p))
			// The box is that of the theme, and only its border has to be in ASCII.
			if at := strings.IndexFunc(got, func(r rune) bool { return r > '~' }); at >= 0 {
				t.Errorf("plot %d has %q:\n%s", i, got[at:at+3], got)
				break
			}
		}
		_ = s
	}
	for _, look := range SparklineLooks() {
		got := plain(NewSparkline(3, -2, 0, 5, 1).Look(look).Marker(ASCII).Labels(SparkHigh|SparkLow), 20, 1)
		if strings.IndexFunc(got, func(r rune) bool { return r > '~' }) >= 0 {
			t.Errorf("%v has others: %q", look, got)
		}
	}
	// Every shape is one of a keyboard.
	for set, glyph := range ASCII.glyphs() {
		if len(glyph) != 1 || glyph[0] < ' ' || glyph[0] > '~' {
			t.Errorf("%b is %q", set, glyph)
		}
	}
	for set, want := range map[uint8]string{
		0: " ", 0xff: "#", 0b11_00_00_00: "_", 0b00_00_11_00: "-", 0b01_01_01_01: "|",
		0b01_01_10_10: "/", 0b10_10_01_01: "\\", 0b01_00_00_00: ".", 0b00_00_00_10: "'",
	} {
		if got := ASCII.Glyph(set); got != want {
			t.Errorf("%08b is %q, want %q", set, got, want)
		}
	}
}
