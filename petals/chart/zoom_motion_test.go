// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"testing"
	"time"

	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

const ms = time.Millisecond

// pass draws the plot again after a while.
func (s *screen) pass(d time.Duration) *screen {
	s.clock = s.clock.Add(d)
	s.draw()
	return s
}

// shown returns what was drawn along the data.
func (s *screen) shown() section { return s.p.drawn.shown[s.p.drawn.main] }

// slowly has each message take so long, so that what they do is still going on at the next.
func (s *screen) slowly(d time.Duration) *screen { s.step = d; return s }

func (a section) like(b section) bool {
	return math.Abs(a.lo-b.lo) < 1e-6*(b.hi-b.lo) && math.Abs(a.hi-b.hi) < 1e-6*(b.hi-b.lo)
}

// TestMoveWheel zooms in step by step. What's under the pointer stays there all the way.
func TestMoveWheel(t *testing.T) {
	t.Parallel()
	for name, x := range map[string]Scale{"linear": Linear(), "log": Log()} {
		l := NewLine()
		for i := range 100 {
			l.Push(float64(i+1), float64(i))
		}
		var told []section
		s := newScreen(bare(NewSeries("", l)).X(x).Zoom(ZoomAlong).OnZoom(func(lo, hi float64) tea.Cmd {
			told = append(told, section{lo, hi})
			return nil
		}), 100, 8).slowly(20 * ms)
		held, last := s.p.valueAt(0, 30, 3), s.shown()
		for range 4 {
			s.wheel(tea.MouseWheelUp, 30, 3, 0)
			for range 3 {
				s.pass(10 * ms)
				if at := s.p.valueAt(0, 30, 3); math.Abs(at-held) > 1e-6 {
					t.Fatalf("%s: %v is under the pointer, and it was %v", name, at, held)
				}
				now := s.shown()
				if now.lo <= last.lo || now.hi >= last.hi {
					t.Fatalf("%s: it went from %v to %v", name, last, now)
				}
				last = now
			}
		}
		lo, hi, _ := s.p.Zoomed()
		if s.shown().like(section{lo, hi}) {
			t.Errorf("%s: it's there at once", name)
		}
		s.pass(time.Second)
		if !s.shown().like(section{lo, hi}) {
			t.Errorf("%s: it ended at %v, not from %v to %v", name, s.shown(), lo, hi)
		}
		if len(told) != 4 || told[3] != (section{lo, hi}) {
			t.Errorf("%s: OnZoom got %v", name, told)
		}
	}
}

// TestMoveTime turns the wheel quickly over a time axis, whose values are so large that they're
// rounded. No turn is lost to that.
func TestMoveTime(t *testing.T) {
	t.Parallel()
	began := float64(time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC).Unix())
	for _, per := range []float64{0.01, 0.1, 1} {
		for x := 3; x < 100; x += 19 {
			at := func(step time.Duration) section {
				l := NewLine()
				for i := range 400 {
					l.Push(began+float64(i)*per, float64(i))
				}
				s := newScreen(bare(NewSeries("", l)).X(Time()).Zoom(ZoomAlong), 100, 8).slowly(step)
				for range 5 {
					s.wheel(tea.MouseWheelUp, x, 3, 0)
				}
				return s.pass(time.Minute).shown()
			}
			quick, slow := at(20*ms), at(time.Minute)
			if a, b := quick.hi-quick.lo, slow.hi-slow.lo; math.Abs(a-b) > 0.01*b {
				t.Fatalf("%v apart, at %d: %v is in sight, want %v", per, x, a, b)
			}
		}
	}
}

// TestMoveKeys presses keys faster than the plot moves, which goes to the same place as slowly.
func TestMoveKeys(t *testing.T) {
	t.Parallel()
	const right, left = tea.KeyRight, tea.KeyLeft
	for name, keys := range map[string][]rune{
		"home and in":  {'+', tea.KeyHome, '+', '+'},
		"back":         {'+', '+', '+', tea.KeyEnd, tea.KeyHome, tea.KeyEnd, left, left, left, left},
		"along":        {'+', '+', '+', '+', right, left, left, left, left, left, left, left, left, left, left},
		"the sides":    {'+', '+', 'H', 'L', 'L', '-', 'H'},
		"reset and in": {'+', '+', tea.KeyHome, '0', '+', right, right},
	} {
		for zoom := ZoomAlong; zoom <= ZoomBoth; zoom++ {
			at := func(step time.Duration) (section, string) {
				s := newScreen(bare(NewSeries("", upTo(100))).Zoom(zoom), 101, 20).slowly(step)
				s.press(keys...).pass(time.Minute)
				return s.shown(), s.found()
			}
			want, wantFound := at(time.Minute)
			if got, found := at(ms); !got.like(want) || found != wantFound {
				t.Errorf("%s, zooming %v: %v at %s, want %v at %s", name, zoom, got, found, want, wantFound)
			}
		}
	}
}

// fling drags from one column to another in so many steps of 10 ms, and lets go.
func (s *screen) fling(from, to, steps int) *screen {
	s.slowly(10 * ms).send(tea.MouseClickMsg{X: from, Y: 3, Button: tea.MouseLeft})
	for i := range steps {
		s.send(tea.MouseMotionMsg{X: from + (to-from)*(i+1)/steps, Y: 3, Button: tea.MouseLeft})
	}
	return s.send(tea.MouseReleaseMsg{X: to, Y: 3, Button: tea.MouseLeft})
}

func TestMoveCoast(t *testing.T) {
	t.Parallel()
	told := 0
	var last section
	p := bare(NewSeries("", upTo(1000))).Zoom(ZoomAlong).ZoomTo(400, 500).OnZoom(func(lo, hi float64) tea.Cmd {
		told, last = told+1, section{lo, hi}
		return nil
	})
	s := newScreen(p, 100, 8).fling(20, 40, 5)
	let := s.shown()
	if let.lo > 380 || let.lo < 370 {
		t.Errorf("it let go at %v", let)
	}
	count := told
	s.pass(2 * time.Second)
	if s.shown().lo > let.lo-20 {
		t.Errorf("it coasted from %v to %v", let, s.shown())
	}
	if told != count || !last.like(s.shown()) {
		t.Errorf("OnZoom got %v, and %d more, for %v", last, told-count, s.shown())
	}

	// A press stops it, and the program is told where that is.
	s.fling(20, 40, 5).pass(50 * ms).send(tea.MouseClickMsg{X: 50, Y: 3, Button: tea.MouseLeft})
	held := s.shown()
	s.pass(2 * time.Second)
	if s.shown() != held || !last.like(held) {
		t.Errorf("held at %v, it went on to %v, and OnZoom got %v", held, s.shown(), last)
	}
	s.send(tea.MouseReleaseMsg{X: 50, Y: 3, Button: tea.MouseLeft})

	// It has to be let go of while it moves, and not canceled.
	p.ZoomTo(400, 500)
	s.pass(0).slowly(10*ms).send(
		tea.MouseClickMsg{X: 20, Y: 3, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 40, Y: 3, Button: tea.MouseLeft},
	).pass(2 * time.Second).send(tea.MouseReleaseMsg{X: 40, Y: 3, Button: tea.MouseLeft})
	s.pass(2 * time.Second)
	if !s.shown().like(section{380, 480}) {
		t.Errorf("after a rest, it went to %v", s.shown())
	}

	// At the end of the data, it follows them again.
	s.p.ZoomTo(850, 950)
	s.pass(0).fling(60, 20, 5).pass(2 * time.Second)
	if !s.p.Live() || s.shown() != (section{900, 1000}) {
		t.Errorf("at the end, it's at %v", s.shown())
	}
}

// TestMoveLive has new data come in while the plot is on its way.
func TestMoveLive(t *testing.T) {
	t.Parallel()
	l := upTo(100)
	s := newScreen(bare(NewSeries("", l)).X(Linear().Last(50)).Zoom(ZoomAlong), 100, 8).slowly(10 * ms)
	end := 100.0
	push := func(x float64) { end = x; l.Push(x, x) }
	s.wheel(tea.MouseWheelUp, 10, 3, 0).wheel(tea.MouseWheelUp, 10, 3, 0)
	for range 30 {
		push(end + 1)
		s.pass(10 * ms)
		if s.shown().hi != end {
			t.Fatalf("it's at %v, with data up to %v", s.shown(), end)
		}
	}
	s.wantSight(t, "at the end", "98–130*")
	if !s.shown().like(section{98, 130}) {
		t.Errorf("it's at %v", s.shown())
	}

	// On the way back from older data, it ends where the end is by then.
	s.press(tea.KeyHome).pass(time.Second)
	s.press('0')
	for range 100 {
		push(end + 1)
		s.pass(10 * ms)
	}
	s.wantSight(t, "back", "180–230*")
	if s.shown() != (section{180, 230}) {
		t.Errorf("back, it's at %v", s.shown())
	}
}

// TestMoveAtOnce doesn't move with reduced motion, or for the program.
func TestMoveAtOnce(t *testing.T) {
	t.Parallel()
	still := func(sc style.Scope) PlotStyles {
		st := DefaultPlotStyles(sc)
		st.Zoom.Move, st.Fly, st.Coast = false, style.Transition{}, false
		return st
	}
	s := newScreen(bare(NewSeries("", upTo(100))).Zoom(ZoomAlong).StylesFunc(still), 100, 8).slowly(ms)
	there := func(step string) {
		t.Helper()
		if lo, hi, _ := s.p.Zoomed(); s.shown() != (section{lo, hi}) {
			t.Errorf("%s: at %v, and it goes to %v, %v", step, s.shown(), lo, hi)
		}
	}
	s.wheel(tea.MouseWheelUp, 30, 3, 0)
	there("the wheel")
	s.press('+')
	there("a key")
	s.press(tea.KeyHome)
	there("home")
	s.fling(50, 40, 3)
	there("a drag")
	s.press('0')
	there("reset")

	s.p.StylesFunc(DefaultPlotStyles)
	s.pass(0).wheel(tea.MouseWheelUp, 30, 3, 0)
	s.p.ZoomTo(20, 40)
	s.pass(0)
	there("ZoomTo on the way")
	s.press('0')
	s.p.ResetZoom()
	s.pass(0)
	there("ResetZoom on the way")

	// Places on another kind of scale are somewhere else.
	s.wheel(tea.MouseWheelUp, 30, 3, 0)
	s.p.X(Log())
	s.pass(0)
	there("another scale on the way")
}

func BenchmarkMove(b *testing.B) {
	s := newScreen(NewPlot(NewSeries("", upTo(100_000))).Zoom(ZoomAlong), 120, 30)
	b.ReportAllocs()
	out := false
	for b.Loop() {
		s.pass(10 * ms)
		if !s.p.cams[0].Moving(s.clock) {
			s.p.zoomKeys(map[bool]float64{false: 0.1, true: 10}[out])
			out = !out
		}
	}
}

// TestZoomWith zooms, drags and resets a plot, and another that goes along with it.
func TestZoomWith(t *testing.T) {
	t.Parallel()
	for name, n := range map[string]int{"as much data": 1000, "less data": 450, "more data": 2000} {
		b := bare(NewSeries("", upTo(n))).Zoom(ZoomAlong)
		a := bare(NewSeries("", upTo(1000))).Zoom(ZoomAlong)
		a.OnZoom(func(_, _ float64) tea.Cmd { b.ZoomWith(a); return nil })
		b.OnZoom(func(_, _ float64) tea.Cmd { t.Errorf("%s: OnZoom ran for the program", name); return nil })
		s := newScreen(a, 100, 8).slowly(10 * ms)
		o := newScreen(b, 100, 8)
		b.now = a.now
		same := func(step string) {
			t.Helper()
			moved := false
			for range 200 {
				s.pass(10 * ms)
				o.draw()
				moved = moved || a.moving(0)
				want := s.shown()
				if size := min(want.hi-want.lo, float64(n)); want.hi > float64(n) {
					want = section{float64(n) - size, float64(n)} // as much of it as there is
				}
				if got := o.shown(); !got.like(want) {
					t.Fatalf("%s: %s: it's at %v, and the other at %v", name, step, got, want)
				}
			}
			if !moved {
				t.Errorf("%s: %s: nothing moved", name, step)
			}
		}
		for range 4 {
			s.wheel(tea.MouseWheelUp, 40, 3, 0)
		}
		same("the wheel")
		s.fling(20, 60, 5)
		same("a drag")
		s.press('+', tea.KeyEnd)
		same("end")
		s.press('0')
		same("reset")
	}

	// With another kind of scale, places aren't the same, so it's there at once.
	a := bare(NewSeries("", upTo(1000))).Zoom(ZoomAlong)
	b := bare(NewSeries("", upTo(1000))).X(Log())
	s, o := newScreen(a, 100, 8).slowly(10*ms), newScreen(b, 100, 8)
	b.now = a.now
	s.wheel(tea.MouseWheelUp, 40, 3, 0)
	b.ZoomWith(a)
	o.draw()
	if lo, hi, _ := a.Zoomed(); !o.shown().like(section{lo, hi}) {
		t.Errorf("on a log scale, it's at %v, not from %v to %v", o.shown(), lo, hi)
	}
	// Nothing to go along with.
	if NewPlot().ZoomWith(NewPlot()).ZoomWith(a).asked == nil {
		t.Error("it doesn't go along before it's drawn")
	}
	a.ZoomWith(a)
}
