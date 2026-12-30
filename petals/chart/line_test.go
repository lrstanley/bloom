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

	"charm.land/lipgloss/v2"
)

// blocky draws m by itself in w×h cells, with a dot to a cell. The values go from
// 0 to 4.
func blocky(m Mark, w, h int) string {
	return plain(bare(NewSeries("", m)).Y(Linear().Range(0, 4)), w, h)
}

func TestLineDraw(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	for name, tt := range map[string]struct {
		mark Mark
		want string
	}{
		"line": {NewLine(0, 4, 0), "" +
			"    █\n" +
			"   █ █\n" +
			"  █   █\n" +
			" █     █\n" +
			"█       █"},
		"step": {NewLine(0, 4, 2).Step(true), "" +
			"    █████\n" +
			"    █   █\n" +
			"    █   █\n" +
			"    █\n" +
			"█████"},
		"gap": {NewLine(4, 4, nan, 0, 0), "" +
			"███\n\n\n\n" +
			"      ███"},
		"alone": {NewLine(4, nan, 0, nan, 4), "" +
			"█       █\n\n\n\n" +
			"    █"},
		"many in a column": {NewLine(0, 4, 0, 4, 0, 4, 0).At(0, 1, 1.01, 1.02, 1.03, 1.04, 8), "" +
			" █\n" +
			" ███\n" +
			" █  ██\n" +
			"██    ██\n" +
			"██      █"},
		"back again": {NewLine(0, 4, 0).At(0, 8, 0), "" +
			"        █\n" +
			"      ██\n" +
			"    ██\n" +
			"  ██\n" +
			"██"},
		"points": {NewPoints(0, 4, 2, nan).At(8, 0, 4, 1).Dots(true), "" +
			"█\n\n" +
			"    █\n\n" +
			"        █"},
	} {
		if got := blocky(tt.mark, 9, 5); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

// TestLineSame draws lines as the mark that joins one value after another does, in
// any order and with any number of values to a column.
func TestLineSame(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 2, 30, 300, 3000} {
		ys := wave(n, 900, 1).ys
		want := plain(NewPlot(NewSeries("", line{ys: ys})).Y(Linear().Include(0)), 60, 12)
		at := make([]float64, n)
		for i := range at {
			at[i] = float64(i)
		}
		for name, l := range map[string]*Line{"places": NewLine(ys...), "given places": NewLine(ys...).At(at...)} {
			if got := plain(NewPlot(NewSeries("", l)).Y(Linear().Include(0)), 60, 12); n > 1 && got != want {
				t.Errorf("%d values, %s: got\n%s\nwant\n%s", n, name, got, want)
			}
		}
	}
}

func TestLineArea(t *testing.T) {
	t.Parallel()
	c := NewPlot(NewSeries("", NewLine(5, 9, 5).Area(true))).Axes(NoAxes)
	plain(c, 9, 5)
	if lo, _ := c.drawn.area.YScale.Domain(); lo != 0 {
		t.Errorf("the scale of an area starts at %v", lo)
	}
	w, h := c.drawn.area.Canvas.Size()
	for x := range w {
		if _, ok := c.drawn.area.Canvas.At(x, h-1); !ok {
			t.Errorf("nothing at the bottom of column %d", x)
		}
	}
	// Zoomed far in, an end of the line is a long way off.
	c.ZoomTo(1, 1+1e-7)
	plain(c, 9, 5)
}

func TestSamples(t *testing.T) {
	t.Parallel()
	indexes := func(m Mark) (at []float64, index []int) {
		p := bare(NewSeries("", m))
		plain(p, 40, 5)
		for _, h := range p.drawn.area.hits {
			at, index = append(at, h.x), append(index, h.index)
		}
		return at, index
	}
	check := func(name string, m Mark, at []float64, index []int) {
		t.Helper()
		if a, i := indexes(m); !slices.Equal(a, at) || !slices.Equal(i, index) {
			t.Errorf("%s: at %v with indexes %v, want %v and %v", name, a, i, at, index)
		}
	}
	check("pushed", NewLine(1, 2).Push(5, 3), []float64{0, 1, 5}, []int{0, 1, 2})
	check("kept", NewLine(1, 2, 3).Keep(2), []float64{1, 2}, []int{1, 2})
	check("kept, then pushed", NewLine(1, 2, 3).Keep(2).Push(3, 4), []float64{2, 3}, []int{2, 3})
	check("kept, then placed", NewLine(1, 2, 3).Keep(2).At(10, 20, 30), []float64{20, 30}, []int{1, 2})
	check("placed, then kept", NewLine(1, 2, 3).At(10, 20, 30).Keep(2), []float64{20, 30}, []int{1, 2})
	check("fewer places", NewLine(1, 2, 3).At(10, 20), []float64{10, 20}, []int{0, 1})
	check("points", NewPoints(1, 2, 3).Keep(2).Push(0, 1), []float64{2, 0}, []int{2, 3})
	check("no places", NewLine(1, 2, 3).At([]float64{}...), nil, nil)

	// A value that's out of order counts only while it's there, or the one before.
	for name, tt := range map[string]struct {
		s     *samples
		loose [3]bool // now, and after each of two more
	}{
		"late":         {&NewLine().Keep(3).Push(1, 0).Push(5, 0).Push(2, 0).data, [3]bool{true, true, false}},
		"not a number": {&NewLine().Keep(2).Push(1, 0).Push(math.NaN(), 0).data, [3]bool{true, true, false}},
		"placed":       {&NewLine(1, 2, 3).At(3, 1, 2).Keep(3).data, [3]bool{true, false, false}},
		"set again":    {&NewLine(1, 2, 3, 4).At(3, 1, 2, 4).Keep(3).SetValues(1, 2, 3).data, [3]bool{false, false, false}},
	} {
		for i, want := range tt.loose {
			if got := tt.s.loose(); got != want {
				t.Errorf("%s, after %d more: out of order is %v", name, i, got)
			}
			tt.s.push(float64(10+i), 0)
		}
	}

	// What the program passed stays as it is.
	mine := []float64{1, 2, 3, 4}
	NewLine(mine[:2]...).Keep(2).Push(9, 9).SetValues(7, 7)
	if !slices.Equal(mine, []float64{1, 2, 3, 4}) {
		t.Errorf("the program's own values became %v", mine)
	}
}

// TestLineExtent fits the values to what's in sight, with the ends of the line.
func TestLineExtent(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		mark   Mark
		lo, hi float64
	}{
		"between values":     {NewLine(0, 10, 20, 30), 5, 15},
		"steps":              {NewLine(0, 10, 20, 30).Step(true), 0, 10},
		"points":             {NewPoints(0, 10, 20, 30), 10, 10},
		"out of order":       {NewLine(10, 0, 99, 30).At(1, 0, 5, 3), 10, 10},
		"with an area":       {NewLine(5, 10, 20, 30).Area(true), 0, 15},
		"a gap at the start": {NewLine(math.NaN(), 10, 20, 30), 10, 15},
	} {
		x, y := Linear().Extent(), Linear().Extent()
		x.within(0.5, 1.5)
		tt.mark.Extent(&x, &y)
		if lo, hi, ok := y.Range(); !ok || lo != tt.lo || hi != tt.hi {
			t.Errorf("%s: from %v to %v, want %v to %v", name, lo, hi, tt.lo, tt.hi)
		}
	}
	x, y := Log().Extent(), Linear().Extent()
	NewLine(1, 2, 3).At(-1, 5, 10).Extent(&x, &y)
	if lo, hi, _ := x.Range(); lo != 5 || hi != 10 {
		t.Errorf("on a log scale: from %v to %v", lo, hi)
	}
}

func TestPointsColor(t *testing.T) {
	t.Parallel()
	over := lipgloss.Color("#ff0000")
	p := bare(NewSeries("", NewPoints(1, 9).Dots(true).Color(func(i int, v float64) color.Color {
		if v > 5 != (i == 1) {
			t.Errorf("value %d is %v", i, v)
		}
		if v > 5 {
			return over
		}
		return nil
	})))
	plain(p, 9, 5)
	if c, _ := p.drawn.area.Canvas.At(8, 0); c != over {
		t.Errorf("the point over the limit is %v", c)
	}
	if c, ok := p.drawn.area.Canvas.At(0, 4); !ok || c != nil {
		t.Errorf("the other is %v", c)
	}
	two := NewPlot(NewSeries("shapes", NewPoints(1, 2)), NewSeries("dots", NewPoints(1, 2).Dots(true)), NewSeries("line", NewLine(1, 2)))
	mustContain(t, plain(two, 60, 9), "● shapes", "• dots", "━━ line")
}

func TestScaleLast(t *testing.T) {
	t.Parallel()
	l := NewLine()
	p := bare(NewSeries("", l)).X(Linear().Last(10))
	mustContain(t, plain(p.EmptyText("none"), 41, 5), "none")
	domain := func() [2]float64 {
		plain(p, 41, 5)
		lo, hi := p.drawn.area.XScale.Domain()
		return [2]float64{lo, hi}
	}
	l.Push(0, 100).Push(4, 1)
	if got := domain(); got != [2]float64{-6, 4} {
		t.Errorf("before there's enough: %v", got)
	}
	for x := 5.0; x <= 40; x++ {
		l.Push(x, 2)
	}
	if got := domain(); got != [2]float64{30, 40} {
		t.Errorf("the last ten: %v", got)
	}
	if _, hi := p.drawn.area.YScale.Domain(); hi > 10 {
		t.Errorf("the other axis goes up to %v, for what's out of sight", hi)
	}
	if s := Linear().Last(math.Inf(1)).Last(-1); s.last != 0 {
		t.Errorf("a span of -1 is %v", s.last)
	}
	// A line of a mark that knows nothing of it works too.
	p.SetSeries(NewSeries("", wave(60, 10, 0)))
	if got := domain(); got != [2]float64{49, 59} {
		t.Errorf("another mark: %v", got)
	}
	if !strings.Contains(blocky(NewLine(1, 1), 9, 5), "█████████") {
		t.Error("a level line isn't drawn")
	}
}
