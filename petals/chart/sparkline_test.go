// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// percents is a scale of percents, which are the same for every sparkline.
func percents() Scale {
	return Linear().Range(0, 100).Format(func(v float64) string { return numberText(v, 0, false) + "%" })
}

func TestSpark(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	for want, values := range map[string][]float64{
		"":          nil,
		"▁▂▃▄▅▆▇█":  {0, 1, 2, 3, 4, 5, 6, 7},
		"▁▁▁":       {0, 0, 0},
		"██":        {5, 5},
		"▁▂█":       {0, 0.001, 100}, // anything above zero shows
		"▁▅█":       {-4, 0, 4},
		"▁█":        {-4, 0},
		"█ ▅":       {8, nan, 4},
		"  ":        {nan, math.Inf(1)},
		"▁▂▃▄▅▆▇█ ": {0, 1e300, 2e300, 3e300, 4e300, 5e300, 6e300, 7e300, nan},
	} {
		if got := Spark(values...); got != want {
			t.Errorf("Spark(%v): got %q, want %q", values, got, want)
		}
	}
}

func TestSparklineShapes(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	up := func() *Sparkline { return NewSparkline(0, 1, 2, 3, 4, 5, 6, 7) }
	for name, tt := range map[string]struct {
		s    *Sparkline
		w, h int
		want string
	}{
		"a cell for each":         {up(), 8, 1, "▁▂▃▄▅▆▇█"},
		"the highest of several":  {NewSparkline(0, 7, 0, 0, 3, 0, 0, 0), 4, 1, "█▁▄▁"},
		"stretched":               {NewSparkline(1, 2, 0), 9, 1, "▅▅▅███▁▁▁"},
		"two rows":                {up().Height(2), 8, 2, "    ▂▄▆█\n▁▃▅▇████"},
		"no more rows than asked": {up(), 8, 4, "▁▂▃▄▅▆▇█"},
		"fewer rows than asked":   {up().Height(3), 8, 1, "▁▂▃▄▅▆▇█"},
		"width":                   {up().Width(4), 20, 1, "▂▄▆█"},
		"fixed range":             {NewSparkline(-50, 50, 200).Y(percents()), 3, 1, "▁▅█"},
		"from zero":               {NewSparkline(90, 95, 100), 3, 1, "▇██"},
		"from the lowest":         {NewSparkline(90, 95, 100).FromLowest(true), 3, 1, "▁▅█"},
		"all the same":            {NewSparkline(90, 90).FromLowest(true), 2, 1, "▅▅"},
		"log":                     {NewSparkline(1, 10, 0, 100).Y(Log()), 4, 1, "▁▅ █"},
		"gap":                     {NewSparkline(7, nan, 7), 3, 1, "█ █"},
		"none":                    {NewSparkline().Labels(SparkLast | SparkHigh), 9, 1, ""},
		"no numbers":              {NewSparkline(nan, nan).Labels(SparkLast | SparkHigh), 9, 1, "        –"},
		"line":                    {up().Look(SparkLine), 4, 1, "⣀⠤⠒⠉"},
		"line across more":        {NewSparkline(0, 3).Look(SparkLine), 4, 1, "⣀⠤⠒⠉"},
		"steep line":              {NewSparkline(0, 0, 9, 9).Look(SparkLine).Height(2), 2, 2, " ⡏\n⣸"},
		"line with a gap":         {NewSparkline(3, nan, 3, 3).Look(SparkLine), 4, 1, "⠁ ⠉⠉"},
		"one value as a line":     {NewSparkline(3).Look(SparkLine), 4, 1, "⠉⠉⠉⠉"},
		"area":                    {up().Look(SparkArea), 4, 1, "⣀⣤⣶⣿"},
		"area in quadrants":       {up().Look(SparkArea).Marker(Quadrant), 4, 1, "▄▄██"},
		"blocks have no marker":   {up().Marker(Quadrant), 8, 1, "▁▂▃▄▅▆▇█"},
	} {
		if got := plain(tt.s, tt.w, tt.h); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

// A line has no holes, however steep it is.
func TestSparklineHorizon(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	tm := terminals()["truecolor"]
	s := NewSparkline(0, 2, 4, 6, 8, 12, -1, -8, nan, 1e-9).Look(SparkHorizon)
	s.Styles(SparklineStyles{
		Look: SparkHorizon, Bands: []color.Color{lipgloss.Color("#111111"), lipgloss.Color("#222222"), lipgloss.Color("#333333")},
		BelowBands: []color.Color{lipgloss.Color("#aaaaaa"), lipgloss.Color("#bbbbbb")},
	})
	tm.render(10, 1, s)
	for x, want := range []string{
		" ", "▄ #111111", "█ #111111", "▄ #222222 on #111111", "█ #222222", "█ #333333",
		"▇ reversed #aaaaaa", "▆ reversed #bbbbbb on #aaaaaa", " ", "▁ #111111",
	} {
		c := s.drawn.cells.CellAt(x, 0)
		got := c.Content
		if c.Style.Attrs&uv.AttrReverse != 0 {
			got += " reversed"
		}
		if style.HasColor(c.Style.Fg) {
			got += " " + hex(c.Style.Fg)
		}
		if style.HasColor(c.Style.Bg) {
			got += " on " + hex(c.Style.Bg)
		}
		if x == 7 { // no glyph hangs from the top, so the colors are the other way around
			want = "▅ #aaaaaa on #bbbbbb"
		}
		if got != want {
			t.Errorf("value %d is %q, want %q", x, got, want)
		}
	}

	// Without colors to mix, a value is as high as it is.
	none := NewSparkline(3, 6, 12, -6).Look(SparkHorizon)
	if got := plainText(terminals()["nocolor"].render(4, 1, none)); got != "▂▄█▄" {
		t.Errorf("without colors: %q", got)
	}
	// The same scale for all of them makes them compare.
	if got := plain(NewSparkline(50).Look(SparkHorizon).Y(Linear().Range(-100, 100)).Height(2), 1, 2); got != "\n█" {
		t.Errorf("half of the scale is %q", got)
	}
	// The one the farthest from zero shows.
	if got := plainText(terminals()["nocolor"].render(1, 1, NewSparkline(1, -8, 2).Look(SparkHorizon).Width(1))); got != "█" {
		t.Errorf("three in a cell are %q", got)
	}
}

func hex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func TestSparklineWins(t *testing.T) {
	t.Parallel()
	wins := func() *Sparkline { return NewSparkline(3, -1, 0, math.NaN(), 9, -20).Look(SparkWins) }
	for h, want := range map[int]string{
		1: "▀▄─ ▀▄",
		2: "█ ─ █\n █   █",
		3: "█   █\n▀▄─ ▀▄\n █   █",
		4: "█   █\n█ ─ █\n █   █\n █   █",
	} {
		if got := plain(wins().Height(h), 6, h); got != want {
			t.Errorf("%d high: got\n%s\nwant\n%s", h, got, want)
		}
	}
	tm := terminals()["truecolor"]
	s := wins().Tone(style.Success)
	tm.render(6, 1, s)
	for x, tone := range map[int]style.Tone{0: style.Success, 1: style.Danger, 5: style.Danger} {
		if got := s.drawn.cells.CellAt(x, 0).Style.Fg; !blend.Same(got, PenFor(tm.theme.Scope, tone).Color) {
			t.Errorf("value %d is %v, want that of %v", x, got, tone)
		}
	}
	// If that's the tone of what's above zero, what's below has another.
	if st := SparklineStylesFor(tm.theme.Scope, SparkWins, style.Danger); blend.Same(st.Pen.Color, st.Below.Color) {
		t.Error("both sides are the same")
	}
}

func TestSparklineLineIsJoined(t *testing.T) {
	t.Parallel()
	s := NewSparkline(0, 9, 1, 8, 8, 0, 5).Look(SparkLine).Height(4)
	for _, w := range []int{2, 4, 7, 20} {
		bloom.Render(w, 4, s)
		c := &s.drawn.dots
		cols, rows := c.Size()
		reach := func(x int) (top, bottom int) {
			top, bottom = rows, -1
			for y := range rows {
				if _, ok := c.At(x, y); ok {
					top, bottom = min(top, y), max(bottom, y)
				}
			}
			return top, bottom
		}
		for x := 1; x < cols; x++ {
			t0, b0 := reach(x - 1)
			t1, b1 := reach(x)
			if t1 > b0+1 || t0 > b1+1 {
				t.Errorf("%d cells: column %d is at %d–%d, and the one before at %d–%d", w, x, t1, b1, t0, b0)
			}
		}
	}
}

// Values that come in move the others on by whole columns, without changing them.
func TestSparklineMovesOn(t *testing.T) {
	t.Parallel()
	const keep = 40
	for _, look := range SparklineLooks() {
		for _, w := range []int{7, 13, 20, 33, 50} {
			s := NewSparkline().Look(look).Keep(keep).Y(percents())
			var was []sparkColumn
			for i := range 4 * keep {
				s.Push(50 + 50*math.Sin(float64(i*i)))
				bloom.Render(w, 1, s)
				now := s.drawn.columns
				// The first column can lose a value, and the last can get one.
				if i > keep && !slices.ContainsFunc([]int{0, 1, 2, 3}, func(by int) bool {
					return slices.EqualFunc(now[1:len(now)-1-by], was[1+by:len(was)-1], func(a, b sparkColumn) bool { return a.at == b.at })
				}) {
					t.Fatalf("%v, %d cells: value %d changed the others", look, w, i)
				}
				was = slices.Clone(now)
			}
		}
	}
}

func TestSparklineKeep(t *testing.T) {
	t.Parallel()
	s := NewSparkline().Keep(4)
	for i, want := range []string{"   █", "  ▅█", " ▃▆█", "▃▅▆█", "▄▅▇█"} {
		s.Push(float64(i + 1))
		if got := plain(s, 4, 1); got != want {
			t.Errorf("after %d: got %q, want %q", i+1, got, want)
		}
	}
	if v, ok := s.Last(); v != 5 || !ok {
		t.Errorf("last is %v, %v", v, ok)
	}
	if _, ok := NewSparkline(1, math.NaN()).Last(); ok {
		t.Error("a last value that isn't a number")
	}
	if _, ok := NewSparkline().Last(); ok {
		t.Error("a last value of none")
	}
}

// The oldest values stay in sight until they're dropped, wherever the columns are.
func TestSparklineKeepsPeaks(t *testing.T) {
	t.Parallel()
	for _, look := range SparklineLooks() {
		for keep := 1; keep < 30; keep++ {
			s := NewSparkline(100).Look(look).Keep(keep)
			for i := range keep {
				bloom.Render(3, 1, s)
				if !slices.ContainsFunc(s.drawn.columns, func(c sparkColumn) bool { return c.v == 100 }) {
					t.Fatalf("%v: the peak isn't drawn after %d of %d values", look, i, keep)
				}
				s.Push(1)
			}
			// Each time, the peak starts at another place in its column.
			for range keep {
				s.Push(100)
				for i := range keep {
					bloom.Render(3, 1, s)
					if !slices.ContainsFunc(s.drawn.columns, func(c sparkColumn) bool { return c.v == 100 }) {
						t.Fatalf("%v: a peak isn't drawn after %d of %d values", look, i, keep)
					}
					s.Push(1)
				}
			}
		}
	}
}

func TestSparklineLabels(t *testing.T) {
	t.Parallel()
	all := SparkLast | SparkHigh | SparkLow
	latency := func() *Sparkline {
		return NewSparkline(0.012, 0.094, 0.042).Y(Duration()).Labels(all).Width(3)
	}
	for name, tt := range map[string]struct {
		s    *Sparkline
		w, h int
		want string
	}{
		"all":            {latency(), 40, 1, "▂█▄ 42ms ▲ 94ms ▼ 12ms"},
		"last":           {latency().Labels(SparkLast), 40, 1, "▂█▄ 42ms"},
		"high":           {latency().Labels(SparkHigh), 40, 1, "▂█▄ ▲ 94ms"},
		"no low":         {latency(), 21, 1, "▂█▄ 42ms ▲ 94ms"},
		"no high":        {latency(), 14, 1, "▂█▄ 42ms"},
		"none":           {latency(), 7, 1, "▂█▄"},
		"fills the rest": {latency().Labels(SparkLast).Width(0), 11, 1, "▂▂██▄▄ 42ms"},
		"at the bottom":  {latency().Labels(SparkLast).Height(2), 11, 2, " █\n▃██ 42ms"},
		// The bar doesn't get longer because the last value is short.
		"same width": {NewSparkline(100, 9).Y(percents()).Labels(SparkLast), 9, 1, "██▂▂   9%"},
	} {
		if got := plain(tt.s, tt.w, tt.h); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

func TestSparklineNaturalSize(t *testing.T) {
	t.Parallel()
	vs := make([]float64, 21)
	for name, tt := range map[string]struct {
		s    *Sparkline
		want bloom.Size
	}{
		"blocks":  {NewSparkline(vs...), bloom.Size{W: 21, H: 1}},
		"braille": {NewSparkline(vs...).Look(SparkLine).Height(2), bloom.Size{W: 11, H: 2}},
		"block":   {NewSparkline(vs...).Look(SparkLine).Marker(Block), bloom.Size{W: 21, H: 1}},
		"keep":    {NewSparkline(vs...).Keep(30), bloom.Size{W: 30, H: 1}},
		"width":   {NewSparkline(vs...).Width(5), bloom.Size{W: 5, H: 1}},
		"labels":  {NewSparkline(vs...).Width(5).Labels(SparkLast), bloom.Size{W: 7, H: 1}},
		"none":    {NewSparkline(), bloom.Size{W: 0, H: 1}},
	} {
		if got := bloom.Measure(60, 9, tt.s); got != tt.want {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
	got := plain(bloom.Row(bloom.Text("cpu"), NewSparkline(1, 2, 3).Labels(SparkLast), bloom.Text("ok")).Gap(1), 40, 1)
	if want := "cpu ▃▆█ 3 ok"; got != want {
		t.Errorf("in a row: got %q, want %q", got, want)
	}
}

// inks returns the color of each cell of the first row of s.
func inks(s *Sparkline, tm terminal, w int) []color.Color {
	c := canvas.Parse(tm.render(w, 1, s), ansi.GraphemeWidth)
	out := make([]color.Color, w)
	for x := range out {
		out[x] = c.CellAt(x, 0).Style.Fg
	}
	return out
}

func TestSparklineColors(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	st := DefaultSparklineStyles(tm.theme.Scope)
	own, calm, warn, danger := st.Pen.Color, st.Calm.Color, st.Warn.Color, st.Danger.Color
	high, low := st.High.GetForeground(), st.Low.GetForeground()
	for name, tt := range map[string]struct {
		s    *Sparkline
		want []color.Color
	}{
		"plain":      {NewSparkline(1, 5, 3), []color.Color{own, own, own}},
		"tone":       {NewSparkline(1, 5).Tone(style.Danger), []color.Color{danger, danger}},
		"thresholds": {NewSparkline(54, 55, 69, 70, 10).Thresholds(55, 70), []color.Color{calm, warn, warn, danger, calm}},
		"less is worse": {
			NewSparkline(80, 30, 10).Thresholds(30, 10), []color.Color{calm, warn, danger},
		},
		"less is worse below zero": {
			NewSparkline(-60, -70, -90).Thresholds(-70, -85), []color.Color{calm, warn, danger},
		},
		"only danger below zero": {NewSparkline(-9, -5).Thresholds(0, -5), []color.Color{calm, danger}},
		"the highest of several past the range": {
			NewSparkline(200, 150).Y(percents()).Thresholds(120, 180).Width(1), []color.Color{danger},
		},
		"extremes": {NewSparkline(1, 5, 3).Extremes(true), []color.Color{low, high, own}},
		"extremes that share a cell with others": {
			NewSparkline(4, 1, 5, 4, 3, 3).Extremes(true).Width(3), []color.Color{low, high, own},
		},
		"extremes that share a cell": {
			NewSparkline(5, 1, 3, 3).Extremes(true).Width(2), []color.Color{high, own},
		},
		"extremes past the range": {
			NewSparkline(200, 150, 10).Y(percents()).Extremes(true).Width(2), []color.Color{high, low},
		},
		"extremes that are the same": {NewSparkline(3, 3).Extremes(true), []color.Color{own, own}},
		"extremes with thresholds": {
			NewSparkline(1, 5, 3).Extremes(true).Thresholds(3, 5), []color.Color{calm, danger, warn},
		},
		"extremes of a line": {
			NewSparkline(3, 3, 3, 9, 1, 2).Look(SparkLine).Extremes(true), []color.Color{own, high, low},
		},
	} {
		got := inks(tt.s, tm, len(tt.want))
		for x := range got {
			if !blend.Same(got[x], tt.want[x]) {
				t.Errorf("%s: cell %d is %v, want %v", name, x, got[x], tt.want[x])
			}
		}
	}
}

// The high and the low can be told from the sparkline itself, whatever its tone.
func TestSparklineExtremesDiffer(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		if depth == "nocolor" {
			continue
		}
		for _, tone := range style.Tones() {
			st := SparklineStylesFor(tm.theme.Scope, SparkBlocks, tone)
			own, high, low := st.Pen.Color, st.High.GetForeground(), st.Low.GetForeground()
			if blend.Same(own, high) || blend.Same(own, low) || blend.Same(high, low) {
				t.Errorf("%s, %v: %v, high %v and low %v", depth, tone, own, high, low)
			}
		}
	}
}

// Without colors, marks after the labels say which threshold a value is past.
func TestSparklineMarks(t *testing.T) {
	t.Parallel()
	draw := func(s *Sparkline) string {
		return plainText(terminals()["nocolor"].render(40, 1, s.Y(percents()).Thresholds(55, 70).Width(3).Labels(SparkLast|SparkHigh)))
	}
	if got, want := draw(NewSparkline(20, 80, 60)), "▂▇▅  60%! ▲ 80%!!"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := draw(NewSparkline(20, 30, 40)), "▂▃▄   40% ▲ 40%"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// What there's no room for is in a tooltip.
func TestSparklineTooltip(t *testing.T) {
	t.Parallel()
	for w, want := range map[int]string{30: "", 12: "▼ 1", 7: "▲ 5  ▼ 1", 3: "3  ▲ 5  ▼ 1"} {
		ui := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1, Explicit: bloom.TipSink}))
		s := NewSparkline(1, 5, 3).Labels(SparkLast | SparkHigh | SparkLow)
		page := bloom.Column(bloom.Fixed(1, bloom.TooltipSink()), bloom.Row(bloom.Fixed(w, s)))
		ui.Render(40, 2, page)
		ui.Update(tea.MouseMotionMsg{X: 1, Y: 1})
		got, _, _ := strings.Cut(ansi.Strip(ui.Render(40, 2, page)), "\n")
		if got = strings.TrimSpace(got); got != want {
			t.Errorf("%d cells: the tooltip says %q, want %q", w, got, want)
		}
	}
}
