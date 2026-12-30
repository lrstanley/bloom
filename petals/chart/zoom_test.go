// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// sight returns what's in sight along the data, rounded, with a star while it's
// live.
func (s *screen) sight() string {
	lo, hi, _ := s.p.Zoomed()
	out := fmt.Sprintf("%.4g–%.4g", lo, hi)
	if s.p.Live() {
		out += "*"
	}
	return out
}

func (s *screen) wantSight(t *testing.T, step, want string) {
	t.Helper()
	if got := s.sight(); got != want {
		t.Errorf("%s: %s in sight, want %s\n%s", step, got, want, s.out)
	}
}

func (s *screen) wheel(b tea.MouseButton, x, y int, mod tea.KeyMod) *screen {
	return s.send(tea.MouseWheelMsg{X: x, Y: y, Button: b, Mod: mod})
}

func (s *screen) dragTo(x0, y0, x1, y1 int) *screen {
	return s.send(
		tea.MouseClickMsg{X: x0, Y: y0, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: x1, Y: y1, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: x1, Y: y1, Button: tea.MouseLeft},
	)
}

// upTo returns a line from 0 to n.
func upTo(n int) *Line {
	l := NewLine()
	for i := range n + 1 {
		l.Push(float64(i), float64(i))
	}
	return l
}

func TestZoomWheel(t *testing.T) {
	t.Parallel()
	s := newScreen(bare(NewSeries("", upTo(100))).Zoom(ZoomAlong), 101, 8)
	s.wantSight(t, "at first", "0–100*")
	s.wheel(tea.MouseWheelUp, 50, 3, 0).wantSight(t, "in, at the middle", "10–90")
	s.wheel(tea.MouseWheelDown, 50, 3, 0).wantSight(t, "and out", "0–100*")
	if _, _, ok := s.p.Zoomed(); ok {
		t.Error("it's zoomed when all of it is in sight")
	}
	s.wheel(tea.MouseWheelUp, 0, 3, 0).wheel(tea.MouseWheelRight, 0, 3, 0)
	s.wantSight(t, "in at the left, and right", "8.099–88.1")
	s.wheel(tea.MouseWheelUp, 0, 3, tea.ModShift).wantSight(t, "shift, up", "0.09901–80.1")
	s.wheel(tea.MouseWheelLeft, 0, 3, 0).wantSight(t, "left, up to the start", "0–80")
	for range 100 {
		s.wheel(tea.MouseWheelUp, 50, 3, 0)
	}
	if lo, hi, _ := s.p.Zoomed(); hi-lo > 2 || hi-lo < 0.5 {
		t.Errorf("zooming in stopped at %v to %v", lo, hi)
	}
	s.p.ZoomTo(40, 60)
	s.draw()
	if lo, hi := s.p.drawn.area.YScale.Domain(); lo != 40 || hi != 60 {
		t.Errorf("the y-axis goes from %v to %v", lo, hi)
	}
	s.p.ResetZoom()
	s.draw()
	s.wantSight(t, "reset", "0–100*")
}

// TestZoomPass leaves the wheel, drags and clicks to what's around the plot when
// they do nothing in it.
func TestZoomPass(t *testing.T) {
	t.Parallel()
	for _, zoom := range []Zoom{NoZoom, ZoomAlong} {
		p := bare(NewSeries("", upTo(10))).Zoom(zoom)
		wheels, clicks := 0, 0
		ui := bloom.New()
		send := func(msgs ...tea.Msg) {
			for _, msg := range msgs {
				ui.Render(20, 5, bloom.Column(bloom.Fill(p)).On(
					on.Scroll(func(_, _ int) tea.Cmd { wheels++; return nil }),
					on.Click(func() tea.Cmd { clicks++; return nil }),
				))
				ui.Update(msg)
			}
		}
		up, down := tea.MouseWheelMsg{X: 5, Y: 2, Button: tea.MouseWheelUp}, tea.MouseWheelMsg{X: 5, Y: 2, Button: tea.MouseWheelDown}
		send(down)
		if wheels != 1 {
			t.Errorf("%v: the wheel wasn't left with nothing to zoom out of", zoom)
		}
		send(up, down)
		if want := map[bool]int{false: 3, true: 1}[zoom != NoZoom]; wheels != want {
			t.Errorf("%v: the wheel was left %d times, want %d", zoom, wheels, want)
		}
		press := tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft}
		send(press, tea.MouseReleaseMsg{X: 5, Y: 2, Button: tea.MouseLeft})
		if clicks != 1 {
			t.Errorf("%v: the click wasn't left", zoom)
		}
	}
}

func TestZoomDrag(t *testing.T) {
	t.Parallel()
	picks := 0
	s := newScreen(bare(NewSeries("", upTo(100))).Zoom(ZoomAlong).OnPick(func([]Datum) tea.Cmd { picks++; return nil }), 100, 8)
	s.dragTo(50, 3, 40, 3).wantSight(t, "with all in sight", "0–100*")
	s.p.ZoomTo(40, 60)
	s.draw()
	s.dragTo(50, 3, 60, 3).wantSight(t, "right by a tenth", "38–58")
	s.dragTo(50, 3, 25, 3).wantSight(t, "left by a quarter", "43–63")
	s.dragTo(90, 3, -200, 3).wantSight(t, "left past the end", "80–100*")
	if picks != 0 {
		t.Error("a drag picked data")
	}
	s.p.ZoomTo(40, 60)
	s.draw()
	s.send(tea.MouseClickMsg{X: 50, Y: 3, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 55, Y: 3, Button: tea.MouseLeft})
	s.p.Zoom(ZoomAlong) // as a layout may do for every frame
	s.send(tea.MouseMotionMsg{X: 60, Y: 3, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 60, Y: 3, Button: tea.MouseLeft})
	s.wantSight(t, "set again within a drag", "38–58")
	s.p.ZoomTo(80, 100)
	s.draw()
	s.click(50, 3)
	if picks != 1 {
		t.Errorf("%d picks after a click", picks)
	}
	s.wantSight(t, "after a click", "80–100*")
	s.click(50, 3) // which makes it a double click
	s.wantSight(t, "after a double click", "0–100*")
}

// TestZoomLive streams values into a plot, that stays at the end unless the user
// has gone back.
func TestZoomLive(t *testing.T) {
	t.Parallel()
	l := upTo(100)
	s := newScreen(bare(NewSeries("", l)).X(Linear().Last(20)).Zoom(ZoomAlong), 100, 8)
	push := func(x float64) { l.Push(x, x); s.draw() }
	s.wantSight(t, "at first", "80–100*")
	push(101)
	s.wantSight(t, "one more", "81–101*")
	s.wheel(tea.MouseWheelUp, 10, 3, 0).wantSight(t, "in, which keeps to the end", "85–101*")
	push(102)
	s.wantSight(t, "one more, zoomed in", "86–102*")
	s.dragTo(10, 3, 60, 3).wantSight(t, "back", "78–94")
	push(103)
	s.wantSight(t, "one more, while back", "78–94")
	s.dragTo(60, 3, 0, 3)
	push(104)
	s.wantSight(t, "at the end again", "88–104*")
	s.p.ResetZoom()
	s.draw()
	s.wantSight(t, "reset", "84–104*")
	for range 20 {
		s.wheel(tea.MouseWheelDown, 50, 3, 0)
	}
	s.wantSight(t, "out to all there is", "0–104*")

	// What's dropped goes out of sight, wherever the user is.
	s.p.ZoomTo(0, 10)
	l.Keep(50)
	s.draw()
	s.wantSight(t, "without the first", "55–65")
}

func TestZoomKeys(t *testing.T) {
	t.Parallel()
	var told [][2]float64
	s := newScreen(bare(NewSeries("", upTo(100))).OnZoom(func(lo, hi float64) tea.Cmd {
		told = append(told, [2]float64{math.Round(lo), math.Round(hi)})
		return nil
	}), 101, 8)
	s.press('+').wantSight(t, "+ without zoom", "0–100*")
	s.p.Zoom(ZoomAlong)
	s.draw()
	s.press('+').wantSight(t, "+", "10–90")
	s.send(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}).wantSight(t, "shift+right", "20–100*")
	s.press(tea.KeyHome).wantSight(t, "home", "0–80")
	s.want(t, "home", "0:0")
	s.press('+').wantSight(t, "+ at the crosshair", "0–64")
	s.press(tea.KeyEnd).wantSight(t, "end", "36–100*")
	s.want(t, "end", "0:100")
	s.p.ZoomTo(20, 40)
	s.draw()
	s.press(tea.KeyHome, tea.KeyEnd)
	s.p.ZoomTo(80, 90)
	s.draw()
	s.press(tea.KeyLeft) // from the last one in sight
	for range 12 {
		s.press(tea.KeyLeft)
	}
	if lo, hi, _ := s.p.Zoomed(); len(s.p.Pointed()) != 1 || s.p.Pointed()[0].X < lo || s.p.Pointed()[0].X > hi || lo >= 80 {
		t.Errorf("the crosshair is at %v, with %s in sight", s.p.Pointed(), s.sight())
	}
	s.press('0').wantSight(t, "0", "0–100*")
	if len(told) < 5 || told[0] != [2]float64{10, 90} || told[len(told)-1] != [2]float64{0, 100} {
		t.Errorf("OnZoom got %v", told)
	}
}

func TestZoomBoth(t *testing.T) {
	t.Parallel()
	pts := NewPoints(0, 100, 50, 20, 80).At(0, 100, 50, 80, 20)
	s := newScreen(NewPlot(NewSeries("", pts)).Marker(Block).Reach(ReachNear).Zoom(ZoomBoth), 60, 20)
	d := &s.p.drawn
	mid := d.plot.Min.Add(d.plot.Size().Div(2))
	s.wheel(tea.MouseWheelUp, mid.X, mid.Y, 0)
	size := func(axis int) float64 { return math.Round(d.sight[axis].hi - d.sight[axis].lo) }
	if size(0) != 80 || size(1) != 80 {
		t.Errorf("the wheel: %v in sight", d.sight)
	}
	s.wheel(tea.MouseWheelUp, 1, mid.Y, 0) // over the y-axis
	if size(0) != 80 || size(1) != 64 {
		t.Errorf("the wheel over the y-axis: %v in sight", d.sight)
	}
	s.wheel(tea.MouseWheelUp, mid.X, 19, 0)
	if size(0) != 64 || size(1) != 64 {
		t.Errorf("the wheel over the x-axis: %v in sight", d.sight)
	}
	before := d.sight
	s.dragTo(mid.X, mid.Y, mid.X+5, mid.Y+3)
	if d.sight[0].lo >= before[0].lo || d.sight[1].lo <= before[1].lo {
		t.Errorf("a drag right and down went from %v to %v", before, d.sight)
	}
	s.press(tea.KeyHome).want(t, "home", "0:0")
	s.press(tea.KeyEnd).want(t, "end", "0:1")
	s.press('0')
	if size(0) != 100 || size(1) != 100 {
		t.Errorf("reset: %v in sight", d.sight)
	}
}

// TestZoomBothBack goes back to older points that are far above the last ones.
func TestZoomBothBack(t *testing.T) {
	t.Parallel()
	pts := NewPoints()
	for i := range 101 {
		y := 1.0
		if i < 50 {
			y = 1000 + float64(i)
		}
		pts.Push(float64(i), y)
	}
	s := newScreen(bare(NewSeries("", pts)).X(Linear().Last(20)).Zoom(ZoomBoth), 60, 20)
	if _, hi := s.p.drawn.area.YScale.Domain(); hi > 10 {
		t.Errorf("at first, the y-axis goes up to %v", hi)
	}
	s.p.ZoomTo(10, 30)
	s.draw()
	if _, hi := s.p.drawn.area.YScale.Domain(); hi < 1049 {
		t.Errorf("back at the older points, the y-axis goes up to %v", hi)
	}
}

// TestZoomScales zooms into scales that aren't linear, or go the other way.
func TestZoomScales(t *testing.T) {
	t.Parallel()
	s := newScreen(bare(NewSeries("", NewLine(1, 2, 3, 4, 5).At(1, 10, 100, 1000, 10000))).X(Log()).Zoom(ZoomAlong), 81, 8)
	s.wheel(tea.MouseWheelUp, 40, 3, 0).wantSight(t, "log", "2.512–3981")

	s.p.ZoomTo(-5, 100)
	s.draw()
	s.wantSight(t, "log, from below zero", "1–100")

	// Between two values, the line is still where it's drawn without zooming.
	for name, p := range map[string]*Plot{
		"y": NewPlot(NewSeries("", NewLine(1, 1000))).Y(Log()).ZoomTo(0.4, 0.6),
		"x": NewPlot(NewSeries("", NewLine(0, 100).At(1, 1000))).X(Log()).ZoomTo(10, 20),
	} {
		if got := plain(p.Axes(NoAxes).Marker(Block), 20, 8); strings.Count(got, "█") < 20 {
			t.Errorf("a log %s-axis: the line isn't in sight\n%s", name, got)
		}
	}

	s = newScreen(bare(NewSeries("", NewBars(1, 2, 300, 4, 5, 6, 7, 8, 9, 10))).
		Y(Categories("a", "b", "c", "d", "e", "f", "g", "h", "i", "j")).Zoom(ZoomAlong), 40, 20)
	s.wheel(tea.MouseWheelUp, 10, 0, 0).wantSight(t, "categories, at the top", "-0.45–7.55")
	s.wheel(tea.MouseWheelUp, 10, 19, 0).wheel(tea.MouseWheelUp, 10, 19, 0).wantSight(t, "at the bottom", "2.358–7.478")
	s.dragTo(10, 10, 10, 5)
	if lo, _, _ := s.p.Zoomed(); lo <= 2.36 {
		t.Errorf("a drag up went to %v", lo)
	}
	if _, hi := s.p.drawn.area.XScale.Domain(); hi > 20 {
		t.Errorf("the values go up to %v, for a bar that's out of sight", hi)
	}

	s = newScreen(bare(NewSeries("", upTo(100))).X(Linear().Range(20, 60)).Zoom(ZoomAlong), 81, 8)
	s.wheel(tea.MouseWheelUp, 40, 3, 0).wantSight(t, "a fixed range", "24–56")
	s.press(tea.KeyEnd)
	if d := s.p.Pointed(); len(d) != 1 || d[0].X != 60 {
		t.Errorf("end went to %v", d)
	}
}

func TestZoomTo(t *testing.T) {
	t.Parallel()
	p := bare(NewSeries("", upTo(100))).ZoomTo(30, 20) // before it's drawn, too
	s := newScreen(p, 50, 8)
	s.wantSight(t, "before it's drawn", "20–30")
	p.ZoomTo(math.NaN(), 3).ZoomTo(4, 4).ZoomTo(math.Inf(-1), 3)
	s.draw()
	s.wantSight(t, "to nothing", "20–30")
	p.ZoomTo(-50, 50)
	s.draw()
	s.wantSight(t, "from before the start", "0–100*")
	s.p.SetSeries()
	s.draw()
	mustContain(t, s.out, "No data")
	s.p.Zoom(ZoomAlong)
	s.draw()
	s.press('+', '-', '0', 'H').wheel(tea.MouseWheelUp, 5, 5, 0).dragTo(5, 5, 9, 5)

	// A plot of every size can be zoomed, with any marker.
	for _, m := range Markers() {
		for w := 1; w < 30; w += 3 {
			newScreen(NewPlot(NewSeries("a", upTo(50)), NewSeries("b", NewBars(3, 4, 5))).Marker(m).Zoom(ZoomBoth), w, 7).
				wheel(tea.MouseWheelUp, w/2, 3, 0).wheel(tea.MouseWheelUp, 0, 3, 0).dragTo(w/2, 3, 0, 0)
		}
	}
}

// TestZoomToFresh zooms to data that the plot hasn't drawn yet.
func TestZoomToFresh(t *testing.T) {
	t.Parallel()
	l := upTo(100)
	push := func(from, to int) {
		for x := from; x <= to; x++ {
			l.Push(float64(x), float64(x))
		}
	}
	s := newScreen(bare(NewSeries("", l)).Zoom(ZoomAlong).ZoomTo(80, 100), 50, 8)
	s.wantSight(t, "to the end, before it's drawn", "80–100*")
	push(101, 200)
	s.draw()
	s.wantSight(t, "more data", "180–200*")
	push(201, 300)
	s.p.ZoomTo(250, 270)
	s.draw()
	s.wantSight(t, "into new data", "250–270")
	s.p.SetSeries(NewSeries("", upTo(1000))).ZoomTo(500, 600)
	s.draw()
	s.wantSight(t, "into another series", "500–600")
	s.p.ZoomTo(0, 10).ResetZoom()
	s.draw()
	s.wantSight(t, "reset before it's drawn", "0–1000*")

	s = newScreen(bare(NewSeries("", NewLine())).ZoomTo(20, 30), 50, 8)
	s.p.SetSeries(NewSeries("", upTo(50)))
	s.draw()
	s.wantSight(t, "before there are data", "20–30")
}

// TestZoomDragLive drags a plot that new data move on in the meantime.
func TestZoomDragLive(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		last float64
		x, y int
		want string
	}{
		"nothing out of sight": {0, 20, 0, "0–200*"},
		"across it":            {0, 0, 1, "0–200*"},
		"across the last":      {20, 0, 1, "180–200*"},
		"back from the last":   {20, 50, 0, "70–90"},
	} {
		l := upTo(100)
		s := newScreen(bare(NewSeries("", l)).X(Linear().Last(tt.last)).Zoom(ZoomAlong), 100, 8)
		s.send(tea.MouseClickMsg{X: 40, Y: 3, Button: tea.MouseLeft})
		for x := 101.0; x <= 200; x++ {
			l.Push(x, x)
		}
		s.draw()
		s.send(tea.MouseMotionMsg{X: 40 + tt.x, Y: 3 + tt.y, Button: tea.MouseLeft},
			tea.MouseReleaseMsg{X: 40 + tt.x, Y: 3 + tt.y, Button: tea.MouseLeft})
		s.wantSight(t, name, tt.want)
	}
}

// TestZoomKeysGap goes back past a gap that's just out of sight.
func TestZoomKeysGap(t *testing.T) {
	t.Parallel()
	ys := make([]float64, 101)
	for i := range ys {
		ys[i] = 1
	}
	for _, tt := range []struct {
		key  rune
		x    int
		want float64
	}{{tea.KeyLeft, 0, 47}, {tea.KeyRight, 100, 62}, {tea.KeyHome, 50, 1}, {tea.KeyEnd, 50, 99}} {
		for _, gap := range []float64{math.NaN(), 0} { // which a log scale has no place for
			for _, i := range []int{0, 48, 49, 61, 100} {
				ys[i] = gap
			}
			s := newScreen(bare(NewSeries("", NewLine(ys...))).Y(Log()).Zoom(ZoomAlong).ZoomTo(50, 60), 101, 8)
			s.hover(tt.x, 3).press(tt.key)
			if d := s.p.Pointed(); len(d) != 1 || d[0].X != tt.want {
				t.Errorf("past %v: went to %v, want %v", gap, d, tt.want)
			}
		}
	}
}

func TestParts(t *testing.T) {
	t.Parallel()
	var hovered, clicked []Part
	p := quick(NewSeries("low", NewLine(0, 0, 0, 0, 0)), NewSeries("high", NewLine(10, 10, 10, 10, 10)))
	s := newScreen(p, 50, 14)
	p.OnHover(func(p Part) tea.Cmd { hovered = append(hovered, p); return nil })
	p.OnClick(func(p Part) tea.Cmd { clicked = append(clicked, p); return nil })
	s.draw()
	in := p.drawn.plot.Add(image.Pt(0, 1)) // under the legend
	at := func(name string, x, y int, want Part) {
		t.Helper()
		hovered, clicked = nil, nil
		s.hover(x, y)
		// It can go through none on its way there.
		if n := len(hovered); n == 0 || hovered[n-1] != want {
			t.Errorf("%s: OnHover got %+v, want %+v", name, hovered, want)
		}
		s.click(x, y)
		if want.Kind == NoPart {
			if len(clicked) != 0 {
				t.Errorf("%s: OnClick got %+v", name, clicked)
			}
		} else if len(clicked) != 1 || clicked[0] != want {
			t.Errorf("%s: OnClick got %+v, want %+v", name, clicked, want)
		}
	}
	at("a line", in.Max.X-1, in.Min.Y, Part{Kind: PartSeries, Series: 1, Name: "high", Index: 4, X: 4, Y: 10})
	at("between the lines", in.Min.X+20, in.Min.Y+4, Part{})
	at("beside a line", in.Min.X, in.Max.Y-2, Part{Kind: PartSeries, Name: "low"})
	at("a name", 1, 0, Part{Kind: PartLegend, Name: "low"})
	if p.Shown(0) {
		t.Error("a click on the name didn't hide it")
	}
	hovered = nil
	s.hover(0, in.Min.Y+4)
	if len(hovered) == 0 || hovered[len(hovered)-1].Kind != PartAxisY || hovered[len(hovered)-1].Y < 1 {
		t.Errorf("the y-axis: got %+v", hovered)
	}
	clicked = nil
	s.click(in.Min.X+in.Dx()/2, in.Max.Y+1)
	if len(clicked) != 1 || clicked[0].Kind != PartAxisX || math.Abs(clicked[0].X-2) > 0.1 {
		t.Errorf("the x-axis: got %+v", clicked)
	}

	// The key that does what a click on a name does.
	clicked = nil
	s.hover(in.Min.X+20, in.Min.Y+4).press(tea.KeyDown, tea.KeySpace)
	if len(clicked) != 1 || clicked[0].Kind != PartLegend || !p.Shown(0) {
		t.Errorf("space: got %+v", clicked)
	}

	// Both handlers run for a click on data.
	picks := 0
	p.OnPick(func([]Datum) tea.Cmd { picks++; return nil })
	clicked = nil
	s.click(in.Min.X, in.Min.Y)
	if picks != 1 || len(clicked) != 1 {
		t.Errorf("with OnPick: %d picks and %d clicks", picks, len(clicked))
	}

	// It's told that the pointer left, also after the series are replaced.
	hovered = nil
	s.hover(in.Min.X, in.Min.Y)
	p.SetSeries(NewSeries("low", NewLine(0, 0, 0, 0, 0)), NewSeries("high", NewLine(10, 10, 10, 10, 10)))
	s.draw()
	s.hover(in.Min.X+20, in.Min.Y+4)
	if n := len(hovered); n < 2 || hovered[n-1] != (Part{}) {
		t.Errorf("after SetSeries: OnHover got %+v", hovered)
	}

	// The point that was clicked, rather than another above it.
	pts := bare(NewSeries("points", NewPoints(1, 9, 5).At(1, 1, 2))).OnClick(func(p Part) tea.Cmd { clicked = append(clicked, p); return nil })
	s, clicked = newScreen(pts, 21, 9), nil
	s.click(0, 0)
	s.click(0, 8)
	if len(clicked) != 2 || clicked[0].Y != 9 || clicked[1].Y != 1 {
		t.Errorf("points: got %+v", clicked)
	}

	// Between two values, there's a line but no value in sight.
	flat := bare(NewSeries("flat", NewLine(1, 1, 1))).Y(Linear().Range(0, 2)).ZoomTo(0.2, 0.8).OnClick(func(p Part) tea.Cmd { clicked = append(clicked, p); return nil })
	s, clicked = newScreen(flat, 21, 9), nil
	s.click(10, 4)
	if len(clicked) != 1 || clicked[0].Kind != PartSeries || clicked[0].Index != -1 {
		t.Errorf("between values: got %+v", clicked)
	}

	// Without a reach, the parts are still there. Bars are too.
	b := bare(NewSeries("bars", NewBars(1, 9))).Reach(ReachNone).OnClick(func(p Part) tea.Cmd { clicked = append(clicked, p); return nil })
	s, clicked = newScreen(b, 20, 6), nil
	s.click(15, 4)
	if len(clicked) != 1 || clicked[0].Index != 1 || clicked[0].Y != 9 {
		t.Errorf("a bar: got %+v", clicked)
	}
}

func TestZoomStrings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ got, want string }{
		{ZoomAlong.String(), "along"},
		{(ZoomBoth + 1).String(), "zoom(3)"},
		{PartLegend.String(), "legend"},
		{(PartLegend + 1).String(), "part(5)"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
