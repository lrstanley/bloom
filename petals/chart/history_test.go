// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"testing"

	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func TestHistoryDraw(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	for name, tt := range map[string]struct {
		mark Mark
		want string
	}{
		"filled": {NewHistory(0, 4, 0), "" +
			"    █\n" +
			"   ███\n" +
			"  █████\n" +
			" ███████\n" +
			"█████████"},
		"gap": {NewHistory(4, 4, nan, 0, 0), "" +
			"███\n███\n███\n███\n" +
			"███   ███"},
		"alone": {NewHistory(nan, 2, nan), "" +
			"\n\n    █\n    █\n    █"},
		"highest in a column": {NewHistory(0, 1, 4, 2, 0, 0).At(0, 3.9, 4, 4.1, 4.2, 8), "" +
			"    █\n" +
			"    █\n" +
			"    █\n" +
			"  ███\n" +
			"█████████"},
		"down": {NewHistory(0, 4, 0).Down(true), "" +
			"█████████\n" +
			" ███████\n" +
			"  █████\n" +
			"   ███\n" +
			"    █"},
	} {
		if got := blocky(tt.mark, 9, 5); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

// TestHistoryMoves checks that a history that moves on keeps its shape: each new
// frame is the one before, some columns further to the left.
func TestHistoryMoves(t *testing.T) {
	t.Parallel()
	for name, every := range map[string]func(i int) float64{
		"a column each":     func(i int) float64 { return float64(i) * 0.5 },
		"few":               func(i int) float64 { return float64(i) * 1.7 },
		"many":              func(i int) float64 { return float64(i) * 0.13 },
		"at uneven moments": func(i int) float64 { return float64(i) + 0.4*math.Sin(float64(i)*5) },
	} {
		for _, w := range []int{41, 60} {
			h := NewHistory()
			p := bare(NewSeries("", h)).Marker(Braille).X(Time().Last(60)).Y(Linear().Range(0, 100))
			var before []column
			for i := range 1000 {
				h.Push(1_790_000_000.123+every(i), 50+45*math.Sin(float64(i)*0.9))
				if i < 600 {
					continue
				}
				plain(p, w, 8)
				now := append([]column(nil), h.columns...)
				if before != nil && !moved(before, now) {
					t.Fatalf("%s, %d wide: value %d changed the shape", name, w, i)
				}
				before = now
			}
		}
	}
}

// moved reports whether now is before moved to the left, apart from what's new at the
// end and what the first column no longer has.
func moved(before, now []column) bool {
	n := len(now)
next:
	for by := range n / 2 {
		for i := 1; i < n-by-3; i++ {
			a, b := before[i+by], now[i]
			if a.any != b.any || math.Abs(a.top-b.top) > 1e-6 || math.Abs(a.bottom-b.bottom) > 1e-6 {
				continue next
			}
		}
		return true
	}
	return false
}

// mirrored returns a plot of a history that goes up and one that goes down.
func mirrored(up, down *History) *Plot {
	return NewPlot(NewSeries("rx", up), NewSeries("tx", down.Down(true)))
}

func TestHistoryMirrored(t *testing.T) {
	t.Parallel()
	p := mirrored(NewHistory(0, 80, 100), NewHistory(0, 20, 50))
	for h := 1; h < 7; h++ { // which has to draw something, if not much
		for _, marker := range Markers() {
			if got := plain(p.Marker(marker), 40, h); got == "" {
				t.Errorf("%s, %d high: nothing", marker, h)
			}
		}
	}
	for h := 7; h < 20; h++ {
		for _, marker := range Markers() {
			got := plain(p.Marker(marker), 40, h)
			if marker == ASCII {
				mustNotContain(t, got, "-100")
				mustContain(t, got, "100 +", "  0 +", "__ rx", "\"\" tx")
			} else {
				mustNotContain(t, got, "-")
				mustContain(t, got, "100 ┤", "  0 ┤", "▄▄ rx", "▀▀ tx")
			}
			// No cell has both, so each keeps its color.
			c := p.drawn.area.Canvas
			up, down := p.drawn.area.Y(0)-0.5, p.drawn.area.Y(0)+0.5
			if a, b := int(math.Round(up))/c.down, int(math.Round(down))/c.down; a+1 != b {
				t.Errorf("%s, %d high: up starts in row %d and down in %d", marker, h, a, b)
			}
		}
	}
	// What one of them has none of still has its place.
	for name, p := range map[string]*Plot{
		"nothing sent":     mirrored(NewHistory(5, 9), NewHistory(0, 0)),
		"nothing received": mirrored(NewHistory(0, 0), NewHistory(5, 9)),
		"nothing at all":   mirrored(NewHistory(0, 0), NewHistory(0, 0)),
	} {
		plain(p, 40, 12)
		if lo, hi := p.drawn.area.YScale.Domain(); lo >= 0 || hi <= 0 {
			t.Errorf("%s: from %v to %v", name, lo, hi)
		}
	}
}

func TestHistoryScale(t *testing.T) {
	t.Parallel()
	up, down := func() *History { return NewHistory(1, 5) }, func() *History { return NewHistory(1, 5).Down(true) }
	for name, tt := range map[string]struct {
		p      *Plot
		lo, hi float64
	}{
		"a range for one":       {bare(NewSeries("", up())).Y(Linear().Range(0, 100)), 0, 100},
		"a range for down":      {bare(NewSeries("", down())).Y(Linear().Range(0, 100)), -100, 0},
		"a range for both":      {bare(NewSeries("", up()), NewSeries("", down())).Y(Linear().Range(0, 100)), -100, 100},
		"a range of its own":    {bare(NewSeries("", up()), NewSeries("", down())).Y(Linear().Range(-20, 100)), -20, 100},
		"included, for down":    {bare(NewSeries("", down())).Y(Linear().Include(100)), -100, 0},
		"none of it, for down":  {bare(NewSeries("", NewHistory(0, 0).Down(true))), -1, 0},
		"a log scale, going up": {bare(NewSeries("", NewHistory(1, 1000))).Y(Log()), 1, 1000},
	} {
		plain(tt.p, 20, 10)
		if lo, hi := tt.p.drawn.area.YScale.Domain(); lo != tt.lo || hi != tt.hi {
			t.Errorf("%s: from %v to %v, want %v to %v", name, lo, hi, tt.lo, tt.hi)
		}
	}
	// It's not for good.
	p := bare(NewSeries("", down())).Y(Linear().Range(0, 100))
	plain(p, 20, 10)
	plain(p.SetSeries(NewSeries("", up())), 20, 10)
	if lo, hi := p.drawn.area.YScale.Domain(); lo != 0 || hi != 100 {
		t.Errorf("going up again: from %v to %v", lo, hi)
	}
}

// TestHistoryZeroLine checks that the line has a row of its own, with as many on both
// sides where the scale allows it.
func TestHistoryZeroLine(t *testing.T) {
	t.Parallel()
	for _, marker := range Markers() {
		for h := 3; h < 16; h++ {
			for _, split := range []bool{false, true} {
				p := mirrored(NewHistory(9, 9), NewHistory(9, 9)).Y(Linear().Split(split)).
					Marker(marker).Legend(NoLegend).Axes(ZeroLine)
				lines := strings.Split(plain(p, 20, h), "\n")
				var at []int
				across := marker.signs().axisAcross
				for i, line := range lines {
					if line == strings.Repeat(across, 20) {
						at = append(at, i)
					} else if strings.Contains(line, across) {
						t.Errorf("%s, %d high: a history is in the row of the line:\n%s", marker, h, strings.Join(lines, "\n"))
					}
				}
				if len(at) != 1 || at[0] < (h-1)/2 || at[0] > h/2 {
					t.Errorf("%s, %d high, split %v: lines in %v:\n%s", marker, h, split, at, strings.Join(lines, "\n"))
				}
			}
		}
	}
	// There's none without room, or without something on both sides.
	for name, got := range map[string]string{
		"two rows": plain(mirrored(NewHistory(9, 9), NewHistory(9, 9)).Axes(ZeroLine).Legend(NoLegend), 20, 2),
		"one way":  plain(bare(NewSeries("", NewHistory(9, 9))).Axes(ZeroLine), 20, 8),
		"a log":    plain(bare(NewSeries("", NewLine(1, 100))).Y(Log()).Axes(ZeroLine), 20, 8),
	} {
		if strings.Contains(got, "─") {
			t.Errorf("%s has a line:\n%s", name, got)
		}
	}
	// Other marks have it behind them, and it crosses the axis.
	mustContain(t, plain(quick(NewSeries("", NewLine(-5, 5))).Axes(AxisY|ZeroLine), 24, 9), " 0 ┼────", "────█")
	mustContain(t, plain(quick(NewSeries("", NewBars(-5, 5))).Y(Categories("a", "b")).Axes(AxisX|AxisY|ZeroLine), 24, 9), "┼", "│█")
}

func TestHistorySplit(t *testing.T) {
	t.Parallel()
	p := mirrored(NewHistory(0, 800, 1000), NewHistory(0, 4, 10)).Y(Linear().Split(true)).Zoom(ZoomBoth)
	for h := 7; h < 24; h++ {
		got := plain(p, 40, h)
		mustContain(t, got, "1000 ┤", "   0 ┤", "  10 ┤")
		mustNotContain(t, got, "-")
		s := p.drawn.area.YScale
		if lo, hi := s.Domain(); lo != -10 || hi != 1000 {
			t.Errorf("%d high: from %v to %v", h, lo, hi)
		}
		// A scale goes both ways, also over zero.
		for _, v := range []float64{-10, -1, 0, 1, 700, 1000} {
			if back := s.Value(s.At(v)); math.Abs(back-v) > 1e-9 {
				t.Errorf("%v comes back as %v", v, back)
			}
		}
		if at := s.At(0); at < 0.35 || at > 0.65 {
			t.Errorf("%d high: zero is at %v", h, at)
		}
		ticks := s.Ticks(7)
		for i := range ticks[1:] {
			if ticks[i].Value >= ticks[i+1].Value {
				t.Errorf("%d high: ticks out of order: %v", h, ticks)
			}
		}
	}

	// Zooming in keeps what's in sight within the data.
	s := newScreen(p, 40, 16)
	s.hover(20, 8)
	for range 3 {
		s.press('+')
	}
	lo, hi := p.drawn.area.YScale.Domain()
	if lo < -10 || hi > 1000 || lo >= hi || p.drawn.area.YScale.At(lo) != 0 {
		t.Errorf("zoomed in: from %v to %v", lo, hi)
	}
	s.press('0')
	if lo, hi = p.drawn.area.YScale.Domain(); lo != -10 || hi != 1000 {
		t.Errorf("zoomed out: from %v to %v", lo, hi)
	}

	for name, tt := range map[string]struct {
		p      *Plot
		lo, hi float64
	}{
		"nothing sent":       {mirrored(NewHistory(5, 10), NewHistory(0, 0)), -1, 10},
		"nothing received":   {mirrored(NewHistory(0, 0), NewHistory(5, 10)), -10, 1},
		"one of them hidden": {mirrored(NewHistory(5, 10), NewHistory(1, 2)).Show(1, false), 0, 10},
		"a fixed range":      {mirrored(NewHistory(5, 10), NewHistory(1, 2)).Y(Linear().Split(true).Range(0, 20)), -20, 20},
	} {
		if name != "a fixed range" {
			tt.p.Y(Linear().Split(true))
		}
		plain(tt.p, 40, 12)
		if lo, hi = tt.p.drawn.area.YScale.Domain(); lo != tt.lo || hi != tt.hi {
			t.Errorf("%s: from %v to %v, want %v to %v", name, lo, hi, tt.lo, tt.hi)
		}
	}
}

func TestHistoryPointing(t *testing.T) {
	t.Parallel()
	var part Part
	p := mirrored(NewHistory(10, 40, 100), NewHistory(5, 30, 60)).Legend(NoLegend).Axes(NoAxes).
		OnHover(func(q Part) tea.Cmd { part = q; return nil })
	s := newScreen(p, 41, 10)
	// Deep in the area, the value is that of its column.
	s.hover(20, 4)
	mustContain(t, s.out, "rx  40", "tx  30")
	if part.Kind != PartSeries || part.Name != "rx" || part.Index != 1 || part.Y != 40 {
		t.Errorf("over the first: %+v", part)
	}
	s.hover(20, 5)
	if part.Name != "tx" || part.Y != 30 {
		t.Errorf("over the second: %+v", part)
	}
	s.press(tea.KeyEnd)
	mustContain(t, s.out, "rx  100", "tx   60")
	if got := p.Pointed(); len(got) != 2 || got[1].Y != 60 {
		t.Errorf("pointed at %+v", got)
	}
	s.press(tea.KeyLeft)
	mustContain(t, s.out, "rx  40")
}

// TestHistoryTogether checks that two histories with several values to a column are
// pointed at in the same one, so that both are on the crosshair.
func TestHistoryTogether(t *testing.T) {
	t.Parallel()
	up, down := NewHistory(), NewHistory()
	for i := range 300 {
		up.Push(float64(i), 5+4*math.Sin(float64(i)*0.9))
		down.Push(float64(i), 5+4*math.Sin(float64(i)*2.3+1))
	}
	p := mirrored(up, down).Marker(Braille).Axes(NoAxes).Legend(NoLegend)
	s := newScreen(p, 90, 12)
	check := func(step string) {
		t.Helper()
		found := p.drawn.found
		if len(found) != 2 || found[0].at[0] != found[1].at[0] {
			t.Errorf("%s: at %+v", step, found)
		}
	}
	for x := range 90 {
		s.hover(x, 3)
		check(fmt.Sprintf("in column %d", x))
	}
	s.press(tea.KeyEnd)
	for i := range 40 {
		before := p.drawn.found[0].at[0]
		s.press(tea.KeyLeft)
		check(fmt.Sprintf("%d to the left", i))
		if now := p.drawn.found[0].at[0]; now >= before {
			t.Errorf("%d to the left: from column %v to %v", i, before, now)
		}
	}
}

// TestHistoryStep checks that each key press shows other data, and that none are left out.
func TestHistoryStep(t *testing.T) {
	t.Parallel()
	up, down, limit := NewHistory(), NewHistory(), NewLine()
	for i := range 300 {
		up.Push(float64(i), 5+4*math.Sin(float64(i)*0.9))
		down.Push(float64(i), 5+4*math.Sin(float64(i)*2.3+1))
		if i%7 == 0 {
			limit.Push(float64(i), 8)
		}
	}
	series := []Series{NewSeries("limit", limit), NewSeries("rx", up), NewSeries("tx", down.Down(true))}
	s := newScreen(NewPlot(series...).Marker(Braille).Axes(NoAxes).Legend(NoLegend), 90, 12)
	s.press(tea.KeyEnd)
	for i := range 60 {
		before := s.found()
		s.press(tea.KeyLeft)
		if s.found() == before {
			t.Errorf("%d to the left: still at %s", i, before)
		}
	}

	// One at a time, they get to those of both.
	s = newScreen(mirrored(NewHistory(1, 2, 3), NewHistory(3, 2, 1)).Reach(ReachNear), 40, 12)
	s.press(tea.KeyHome)
	got := []string{s.found()}
	for range 5 {
		got = append(got, s.press(tea.KeyRight).found())
	}
	if want := "0:0 1:0 0:1 1:1 0:2 1:2"; strings.Join(got, " ") != want {
		t.Errorf("one at a time: %v, want %s", got, want)
	}
}

// TestHistoryKeys goes to every value that's in reach, also where it isn't in sight.
func TestHistoryKeys(t *testing.T) {
	t.Parallel()
	h := NewHistory()
	for i := range 101 {
		h.Push(float64(i), float64(i))
	}
	s := newScreen(bare(NewSeries("", h)).X(Linear().Last(20)).Zoom(ZoomAlong), 41, 8)
	s.press(tea.KeyEnd)
	for i := 100; i >= 60; i-- {
		if got := s.p.Pointed(); len(got) != 1 || got[0].Index != i {
			t.Fatalf("at %+v, want value %d", got, i)
		}
		s.press(tea.KeyLeft)
	}
	s.press(tea.KeyHome)
	if got := s.p.Pointed(); len(got) != 1 || got[0].Index != 0 {
		t.Errorf("home is at %+v", got)
	}
}

// colorsOf returns the colors of the cells of the first series, by row from the top.
func colorsOf(p *Plot, x int) []color.Color {
	c := p.drawn.area.Canvas
	_, rows := c.Cells()
	out := make([]color.Color, rows)
	for y := range out {
		if _, st := c.look(y*c.cols + x); st.Fg != nil {
			out[y] = st.Fg
		}
	}
	return out
}

func TestHistoryColors(t *testing.T) {
	t.Parallel()
	low, high := lipgloss.Color("#000000"), lipgloss.Color("#ffffff")
	bw := func(style.Scope) Ramp { return NewRamp(low, high) }
	h := NewHistory(9, 9, 1).Ramp(bw)
	p := bare(NewSeries("", h)).Y(Linear().Range(0, 9))
	plain(p, 21, 3)
	if got := colorsOf(p, 0); !same(got[0], high) || !same(got[2], low) || same(got[1], low) || same(got[1], high) {
		t.Errorf("from the top: %v", got)
	}
	// With one row, there are no heights, so the value has the color.
	plain(p, 21, 1)
	if got := colorsOf(p, 0); !same(got[0], high) {
		t.Errorf("a high value in one row: %v", got)
	}
	if got := colorsOf(p, 20); same(got[0], high) {
		t.Errorf("a low value in one row: %v", got)
	}
	// Both ways have the same color at the same value.
	p = bare(NewSeries("", NewHistory(9, 9).Ramp(bw)), NewSeries("", NewHistory(3, 3).Down(true).Ramp(bw))).Y(Linear().Range(0, 9))
	plain(p, 21, 8)
	got := colorsOf(p, 5)
	if !same(got[0], high) || !same(got[3], low) || !same(got[4], low) || !same(got[5], got[2]) {
		t.Errorf("mirrored: %v", got)
	}
	plain(p.SetSeries(NewSeries("", h.Solid(true))), 21, 3)
	got = colorsOf(p, 0)
	if !same(got[0], got[2]) {
		t.Errorf("solid: %v", got)
	}
}

func same(a, b color.Color) bool { return rgb(a) == rgb(b) }

func rgb(c color.Color) [3]uint32 {
	if c == nil {
		return [3]uint32{1, 2, 3}
	}
	r, g, b, _ := c.RGBA()
	return [3]uint32{r, g, b}
}

func TestHistoryLabels(t *testing.T) {
	t.Parallel()
	p := bare(NewSeries("", NewHistory(3, 90, 42).Labels(true)), NewSeries("", NewHistory(3, 70, 8).Down(true).Labels(true)))
	lines := strings.Split(plain(p, 30, 8), "\n")
	mustContain(t, lines[0], "peak 90 ", " 42")
	mustContain(t, lines[len(lines)-1], "peak 70 ", " 8")
	// The last value is the one that there's room for.
	if got := plain(p, 7, 8); strings.Contains(got, "peak") || !strings.Contains(got, " 42") {
		t.Errorf("with little room:\n%s", got)
	}
	// Only what's in sight counts.
	p = bare(NewSeries("", NewHistory(99, 3, 5, 4, 2).Labels(true))).X(Linear().Range(1.5, 3))
	mustContain(t, plain(p, 30, 8), "peak 5 ", " 4")
}

func TestHistoryValues(t *testing.T) {
	t.Parallel()
	h := NewHistory()
	if _, ok := h.Last(); ok {
		t.Error("an empty history has a last value")
	}
	if _, ok := h.Peak(); ok {
		t.Error("an empty history has a peak")
	}
	mustContain(t, plain(NewPlot(NewSeries("", h)), 30, 6), "No data")
	h.Keep(3).Push(0, 9).Push(1, 2).Push(2, 5).Push(3, 4)
	if v, ok := h.Last(); v != 4 || !ok {
		t.Errorf("the last is %v", v)
	}
	if v, ok := h.Peak(); v != 5 || !ok {
		t.Errorf("the peak is %v, want that of the values it keeps", v)
	}
	h.Push(4, math.NaN())
	if _, ok := h.Last(); ok {
		t.Error("a gap is the last value")
	}
}

// TestHistoryOver draws a line over a history, which has to stay sharp and be found by
// the pointer.
func TestHistoryOver(t *testing.T) {
	t.Parallel()
	for name, series := range map[string][]Series{
		"line after":  {NewSeries("load", NewHistory(9, 9, 9)), NewSeries("limit", NewLine(5, 5, 5))},
		"line before": {NewSeries("limit", NewLine(5, 5, 5)), NewSeries("load", NewHistory(9, 9, 9))},
	} {
		var part Part
		p := NewPlot(series...).Marker(Braille).Axes(NoAxes).Legend(NoLegend).Y(Linear().Range(0, 9)).
			OnHover(func(q Part) tea.Cmd { part = q; return nil })
		s := newScreen(p, 20, 9)
		mustContain(t, s.out, strings.Repeat("⣿", 20), strings.Repeat("⠉", 20))
		row := 0
		for i, line := range strings.Split(s.out, "\n") {
			if strings.Contains(line, "⠉") {
				row = i
			}
		}
		s.hover(12, row)
		if part.Name != "limit" {
			t.Errorf("%s: over the line is %+v", name, part)
		}
		s.hover(12, 8)
		if part.Name != "load" {
			t.Errorf("%s: below the line is %+v", name, part)
		}
	}
}
