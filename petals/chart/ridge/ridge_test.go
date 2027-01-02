// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	tea "charm.land/bubbletea/v2"
)

func TestCurve(t *testing.T) {
	t.Parallel()
	values := []float64{0, 0, 4, 9, 9, 1, 0, 6}
	c := newCurve(values)
	for i, v := range values {
		if got := c.at(float64(i)); math.Abs(got-v) > 1e-9 {
			t.Errorf("at %d, it's %v, want %v", i, got, v)
		}
	}
	// It stays between the values that it's between, so it has no hills of its own.
	for x := 0.0; x < float64(len(values)-1); x += 0.05 {
		a, b := values[int(x)], values[int(x)+1]
		if got := c.at(x); got < min(a, b)-1e-9 || got > max(a, b)+1e-9 {
			t.Errorf("at %.2f, it's %v, which isn't from %v to %v", x, got, a, b)
		}
	}
	// A peak between others isn't lost where there's no room for all.
	many := make([]float64, 1000)
	many[437] = 5
	c = newCurve(many)
	most := 0.0
	for x := range 50 {
		most = max(most, c.over(float64(x)/50, float64(x+1)/50))
	}
	if most != 5 {
		t.Errorf("the highest is %v, want 5", most)
	}
}

// rows returns the rows of dots that a ridge has a line in, for a column of dots.
func (p *page) rows(s *shown, x int) []int {
	var out []int
	sc := &p.m.buf
	for y := range len(sc.owner) / len(sc.hidden) {
		if id := sc.owner[y*len(sc.hidden)+x]; id > 0 && s.e.seq == p.m.buf.ridges[id-1].e.seq {
			out = append(out, y)
		}
	}
	return out
}

func TestHides(t *testing.T) {
	t.Parallel()
	p := dark(40, 10, bump("back", 0.5, 2), bump("front", 0.5, 10))
	p.m.ShowLabels(false)
	p.draw()
	ridges := p.m.buf.ridges
	front, back := &ridges[0], &ridges[1]
	if front.e.Label != "front" {
		t.Fatalf("%q is at the front", front.e.Label)
	}
	if got := p.rows(back, 40); len(got) > 0 {
		t.Errorf("the one behind shows through the hill, in rows %v", got)
	}
	if got := p.rows(back, 2); len(got) != 1 {
		t.Errorf("beside the hill, the one behind is in rows %v", got)
	}
	// Pointed at, it's in front.
	p.key("up", "up")
	ridges = p.m.buf.ridges
	if got := p.rows(&ridges[1], 40); len(got) == 0 || p.pointed() != "back 20" {
		t.Errorf("%s is pointed at, and the hill behind is in rows %v", p.pointed(), got)
	}
}

func labels(ridges []Ridge) string {
	var out []string
	for _, r := range ridges {
		out = append(out, r.Label)
	}
	return strings.Join(out, " ")
}

func TestPush(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, bump("a", 0.2, 3), bump("b", 0.4, 3), bump("c", 0.6, 3))
	p.m.Keep(3)
	still := p.draw()
	if cmd := p.m.Push(bump("d", 0.8, 3)); cmd == nil {
		t.Error("no frames are drawn")
	}
	if got := labels(p.m.Ridges()); got != "b c d" {
		t.Errorf("there are %s", got)
	}
	// The frame that it starts from is the one before, and the last is as if it was always
	// there.
	p.draw()
	if got := len(p.m.buf.ridges); got != 3 {
		t.Errorf("%d ridges are drawn at first, want the 3 from before", got)
	}
	if plain(p.draw()) != plain(still) {
		t.Errorf("it starts from\n%s\nwant\n%s", plain(p.draw()), plain(still))
	}
	p.after(100 * time.Millisecond)
	if got := len(p.m.buf.ridges); got != 4 {
		t.Errorf("%d ridges are drawn on the way, want 4", got)
	}
	got := p.settle()
	want := dark(40, 12, bump("b", 0.4, 3), bump("c", 0.6, 3), bump("d", 0.8, 3))
	want.m.Keep(3)
	if got != want.draw() {
		t.Errorf("in the end it's\n%s\nwant\n%s", plain(got), plain(want.draw()))
	}

	// Many at once don't pile up.
	for range 100 {
		p.m.Push(bump("x", 0.5, 3))
	}
	if got := len(p.m.entries); got > 3+mostBehind {
		t.Errorf("%d are kept", got)
	}
}

// As the ridges flow back, a label shows once and goes once, and none are close enough together
// for the gaps between them to stand out.
func TestLabelsStay(t *testing.T) {
	t.Parallel()
	for _, tilted := range []bool{false, true} {
		for _, c := range []struct{ w, h, keep int }{
			{80, 12, 24},
			{80, 20, 24},
			{100, 15, 24},
			{116, 28, 24},
			{116, 40, 24},
			{80, 13, 3},
			{80, 20, 5},
			{80, 24, 8},
			{80, 20, 0},
		} {
			t.Run(fmt.Sprintf("%t/%dx%d/%d", tilted, c.w, c.h, c.keep), func(t *testing.T) {
				t.Parallel()
				p := live(terminals()["nocolor"], c.w, c.h, max(c.keep, 5))
				p.m.Keep(c.keep).Perspective(tilted).Pace(time.Second)
				type seen struct {
					shows  bool
					turns  int
					x, y   int
					jumped int
				}
				labels := map[string]*seen{}
				tight := 0
				for i := range 40 {
					p.m.Push(bump(fmt.Sprintf("n%03d", i), 0.5, 30))
					for range 30 {
						at := map[string][2]int{}
						last := -9
						for y, l := range strings.Split(plain(p.after(time.Second/30)), "\n") {
							x := strings.Index(l, "n")
							if x < 0 || strings.TrimSpace(l[:x]) != "" {
								continue
							}
							at[l[x:x+4]] = [2]int{x, y}
							if y-last < 2 {
								tight++
							}
							last = y
						}
						for name := range at {
							if labels[name] == nil {
								labels[name] = &seen{}
							}
						}
						for name, l := range labels {
							now, shows := at[name]
							if shows != l.shows {
								l.shows = shows
								l.turns++
							}
							if shows {
								if l.x != now[0] && l.y == now[1] {
									l.jumped++
								}
								l.x, l.y = now[0], now[1]
							}
						}
					}
				}
				most, sideways := 0, 0
				for _, l := range labels {
					most, sideways = max(most, l.turns), sideways+l.jumped
				}
				if c.keep == 0 { // as more come in, all get closer together
					tight, sideways = 0, 0
				}
				if most > 2 || tight > 0 || sideways > 0 || len(labels) < 4 {
					t.Errorf("of %d labels, one shows and goes %d times, %d are too close, and %d move only sideways",
						len(labels), most, tight, sideways)
				}
			})
		}
	}
}

func TestPace(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, bump("a", 0.2, 3), bump("b", 0.4, 3))
	p.m.Keep(2).Pace(time.Second)
	p.m.Push(bump("c", 0.5, 3))
	st := p.m.styles.Get()
	for _, past := range []float64{0, 0.25, 0.5, 1} {
		now := p.now.Add(time.Duration(past * float64(time.Second)))
		if got := p.m.lag(&st, now); math.Abs(got-(1-past)) > 1e-9 {
			t.Errorf("after %vs, %v steps are left", past, got)
		}
	}
}

// With less motion, everything is where it goes at once.
func TestStill(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	tm.theme = style.New(tm.theme.Palette(), style.WithMotion(anim.Reduced))
	p := newPage(tm, 40, 12, bump("a", 0.2, 3), bump("b", 0.4, 3))
	p.m.Keep(2)
	p.draw()
	for name, do := range map[string]func() tea.Cmd{
		"push": func() tea.Cmd { return p.m.Push(bump("c", 0.5, 3)) },
		"to":   func() tea.Cmd { return p.m.To(bump("d", 0.5, 3), bump("e", 0.5, 3)) },
		"tilt": func() tea.Cmd { return p.m.TiltTo(!p.m.InPerspective()) },
		"rise": p.m.Rise,
	} {
		if cmd := do(); cmd != nil {
			t.Errorf("%s: frames are drawn", name)
		}
		if got := p.draw(); got != p.settle() {
			t.Errorf("%s: something moves", name)
		}
	}
}

func TestTo(t *testing.T) {
	t.Parallel()
	a, b, c := bump("a", 0.2, 3), bump("b", 0.5, 3), bump("c", 0.8, 3)
	p := dark(40, 12, a, b, c)
	p.m.Color(ByRidge)
	before := p.draw()
	if p.m.To(c, b, a) == nil {
		t.Fatal("no frames are drawn")
	}
	if got := p.draw(); got != before {
		t.Errorf("it starts from\n%s\nwant\n%s", plain(got), plain(before))
	}
	p.after(270 * time.Millisecond)
	if got := p.m.buf.ridges; math.Abs(got[0].place-1) > 0.1 || math.Abs(got[2].place-1) > 0.1 {
		t.Errorf("half of the way, they're at %v and %v, want about the middle", got[0].place, got[2].place)
	}
	// Each keeps its color.
	got, turns := p.settle(), []int{}
	for i := range p.m.entries {
		turns = append(turns, p.m.entries[i].turn)
	}
	if !slices.Equal(turns, []int{2, 1, 0}) {
		t.Errorf("the colors are %v", turns)
	}
	want := dark(40, 12, c, b, a)
	if plain(got) != plain(want.draw()) {
		t.Errorf("in the end it's\n%s\nwant\n%s", plain(got), plain(want.draw()))
	}

	// New ones rise, others change their shape, and what's in between starts from there.
	p.m.To(bump("a", 0.8, 6), bump("new", 0.5, 3))
	half := p.after(200 * time.Millisecond)
	p.m.To(bump("a", 0.8, 6), bump("new", 0.5, 3))
	if again := p.draw(); again != half {
		t.Errorf("it goes on from\n%s\nwant\n%s", plain(again), plain(half))
	}
	p.m.Push(bump("more", 0.5, 3))
	p.settle()
	if all := labels(p.m.Ridges()); all != "a new more" {
		t.Errorf("there are %s", all)
	}
}

func TestTiltAndRise(t *testing.T) {
	t.Parallel()
	p, tilted := live(terminals()["truecolor"], 60, 16, 6), live(terminals()["truecolor"], 60, 16, 6)
	tilted.m.Perspective(true)
	flat := p.draw()
	p.m.TiltTo(true)
	if got := p.draw(); got != flat {
		t.Error("the view jumps")
	}
	if p.m.TiltTo(true) != nil {
		t.Error("it tilts again")
	}
	if got := p.settle(); got != tilted.draw() {
		t.Errorf("tilted, it's\n%s\nwant\n%s", plain(got), plain(tilted.draw()))
	}
	p.m.TiltTo(false)
	p.settle()
	p.m.Rise()
	if got := p.draw(); plain(got) == plain(flat) {
		t.Error("nothing rises")
	}
	if got := p.settle(); got != flat {
		t.Error("they don't rise to where they were")
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, bump("a", 0.2, 3), bump("b", 0.5, 3), bump("c", 0.8, 3))
	p.draw()
	for _, step := range []struct{ key, want string }{
		{"left", "c 32"}, // the first only points at the peak
		{"left", "c 31"},
		{"up", "b 31"},
		{"k", "a 31"},
		{"up", "a 31"},
		{".", "a 7"},
		{"shift+right", "a 11"},
		{"L", "a 15"},
		{"H", "a 11"},
		{"end", "c 11"},
		{"j", "c 11"},
		{"home", "a 11"},
		{"l", "a 12"},
		{"esc", "none"},
	} {
		p.key(step.key)
		if got := p.pointed(); got != step.want {
			t.Errorf("after %s, it's at %s, want %s", step.key, got, step.want)
		}
	}
	p.key("enter")
	if len(p.activated) != 0 {
		t.Error("nothing is pointed at, but it opened")
	}
	p.key("up", "enter")
	if len(p.activated) != 1 || p.activated[0].Label != "c" || p.activated[0].ID != p.m.ID() {
		t.Errorf("it opened %+v", p.activated)
	}
	if last := p.moved[len(p.moved)-1]; last.Label != "c" || last.Value != last.Values[last.Index] {
		t.Errorf("it moved to %+v", last)
	}
	// What the keys pointed at is gone while the focus is elsewhere.
	p.m.Blur()
	if got := p.pointed(); got != "none" {
		t.Errorf("without focus, it's at %s", got)
	}
	if _, ok := p.m.HandleKey(tea.KeyPressMsg{Code: tea.KeyUp}); ok {
		t.Error("without focus, it takes keys")
	}
	p.m.Focus()
	if _, ok := p.m.HandleKey(tea.KeyPressMsg{Code: tea.KeyUp}); !ok || p.pointed() != "b 32" {
		t.Errorf("with focus again, it's at %s", p.pointed())
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	p := dark(42, 13, bump("a", 0.2, 3), bump("b", 0.5, 3), bump("c", 0.8, 3))
	p.draw()
	p.mouse(2+20, 8, moveTo)
	if got := p.pointed(); !strings.HasPrefix(got, "b ") {
		t.Errorf("on the hill of b, it's at %s", got)
	}
	if len(p.moved) != 0 {
		t.Error("it sent a message for the pointer alone")
	}
	p.mouse(2+20, 8, wheelUp)
	if got := p.pointed(); !strings.HasPrefix(got, "a ") {
		t.Errorf("after the wheel, it's at %s", got)
	}
	p.mouse(38, 0, moveTo)
	if got := p.pointed(); got != "none" {
		t.Errorf("above all of them, it's at %s", got)
	}
	p.mouse(0, 11, moveTo) // the label
	if got := p.pointed(); got != "c 32" {
		t.Errorf("on the label of c, it's at %s", got)
	}
	p.mouse(2+20, 8, down, up)
	if len(p.activated) != 1 || p.activated[0].Label != "b" {
		t.Errorf("a click opened %+v", p.activated)
	}
	p.mouse(38, 0, down, up)
	if len(p.activated) != 1 || p.pointed() != "none" {
		t.Errorf("a click beside them leaves it at %s", p.pointed())
	}

	// The one pointed at stays so as it moves back, until it leaves.
	p.m.Keep(3)
	p.mouse(0, 11, moveTo)
	p.m.Push(bump("d", 0.5, 3))
	p.settle()
	if p.pointed() != "c 32" {
		t.Errorf("once another came in, it's at %s", p.pointed())
	}
	p.m.Push(bump("e", 0.5, 3))
	p.settle()
	p.m.Push(bump("f", 0.5, 3))
	p.settle()
	p.m.Push(bump("g", 0.5, 3))
	p.settle()
	if p.pointed() != "none" {
		t.Errorf("it's still at %s", p.pointed())
	}
}

func TestPoint(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, Ridge{Label: "a", Values: []float64{1, 2, 5, 2}})
	p.m.Axis(chart.Linear().Range(0, 400)).Highlight(200, math.Inf(1), style.Warning)
	p.draw()
	p.key("up")
	pt, ok := p.m.Pointed()
	if !ok || pt.Index != 2 || pt.X != 250 || pt.Value != 5 || pt.Highlighted != 0.7 {
		t.Errorf("it's %+v", pt)
	}
	for _, s := range []string{"≥ 200", "70%", "250", "5"} {
		if !strings.Contains(plain(p.draw()), s) {
			t.Errorf("%q isn't in\n%s", s, plain(p.draw()))
		}
	}
	p.m.Highlight(300, 100, style.Warning) // either way around
	if pt, _ = p.m.Pointed(); pt.Highlighted != 0.7 {
		t.Errorf("%v is from 100 to 300", pt.Highlighted)
	}
	p.m.NoHighlight()
	if pt, _ = p.m.Pointed(); pt.Highlighted != 0 || strings.Contains(plain(p.draw()), "%") {
		t.Error("it's still highlighted")
	}
}

func TestFits(t *testing.T) {
	t.Parallel()
	ridges, axis := moments(200)
	p := plainPage(60, 12, ridges...)
	p.m.Axis(axis)
	got := plain(p.draw())
	if n := len(p.m.buf.ridges); n >= 30 || n < 5 {
		t.Errorf("%d ridges show", n)
	}
	if !strings.Contains(got, "-0s") || strings.Contains(got, "-199s") {
		t.Errorf("those at the front don't show:\n%s", got)
	}

	// Long labels are cut, and can't do anything to the terminal.
	p = plainPage(30, 8, bump("a very long\x1b[31m label", 0.5, 1))
	if got = plain(p.draw()); !strings.Contains(got, "a very l…") || strings.Contains(got, "31m") {
		t.Errorf("it's\n%s", got)
	}
	// In a little room, there are only ridges.
	p = plainPage(8, 3, bump("name", 0.5, 1))
	if got = plain(p.draw()); strings.ContainsAny(got, "name0123456789") {
		t.Errorf("it's\n%s", got)
	}
	m := New(bump("name", 0.5, 1))
	if got := m.Measure(bloom.Size{W: unlimited, H: unlimited}); got != (bloom.Size{W: 65, H: 16}) {
		t.Errorf("without a limit, it's %v", got)
	}
	if got = plain(plainPage(20, 3).draw()); got != "\n      No data" {
		t.Errorf("without ridges, it's %q", got)
	}
}

func TestMax(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, bump("a", 0.5, 3), bump("b", 0.5, 3))
	top := func() int { p.settle(); return slices.Min(p.m.buf.crest) }
	all := top()
	p.m.Max(6)
	if got := top(); got <= all {
		t.Errorf("with room above, the highest dot is %d, and %d without", got, all)
	}
	p.m.Max(1)
	if got := top(); got < 0 {
		t.Errorf("it's off the chart, at %d", got)
	}
	p.m.Max(0)
	if got := top(); got != all {
		t.Errorf("the highest dot is %d, want %d again", got, all)
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	if got := Looks(); got[2].String() != "solid" || Look(9).String() != "look(9)" {
		t.Error(got)
	}
	if got := Colorings(); got[3].String() != "ridge" || Coloring(9).String() != "coloring(9)" {
		t.Error(got)
	}
}

// A label opens the ridge that it's of, also if another is in front of it.
func TestLabelClick(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ h, keep int }{{20, 24}, {28, 60}, {40, 8}} {
		p := live(terminals()["nocolor"], 80, c.h, c.keep)
		clicked := 0
		for y := range c.h - 1 {
			lines := strings.Split(plain(p.settle()), "\n")
			if y >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[y]), "-") {
				continue
			}
			label := strings.Fields(lines[y])[0]
			p.activated = nil
			p.mouse(strings.Index(lines[y], "-"), y, down, up)
			if len(p.activated) != 1 || p.activated[0].Label != label {
				t.Errorf("%d rows: %s opened %v", c.h, label, p.activated)
			}
			p.m.ClearPoint()
			clicked++
		}
		if clicked < 4 {
			t.Errorf("%d rows: only %d labels", c.h, clicked)
		}
	}
}

// What's pointed at is always a ridge that shows.
func TestPointedShows(t *testing.T) {
	t.Parallel()
	for _, tilted := range []bool{false, true} {
		p := plainPage(80, 16)
		p.m.Perspective(tilted)
		for i := range 30 {
			p.m.Push(bump(strconv.Itoa(i), 0.5, 10))
		}
		p.settle()
		p.key("up", "home")
		if got := plain(p.draw()); p.pointed() == "none" || !strings.Contains(got, pointGlyph) {
			t.Errorf("tilted %t: %s doesn't show:\n%s", tilted, p.pointed(), got)
		}
	}

	p := plainPage(80, 16, bump("a", 0.5, 1), bump("b", 0.5, 1), bump("c", 0.5, 1))
	p.m.Keep(3)
	p.settle()
	p.key("up", "home")
	if got := p.pointed(); !strings.HasPrefix(got, "a ") {
		t.Fatalf("pointed at %s", got)
	}
	p.m.Push(bump("d", 0.5, 1))
	p.settle()
	if got := p.pointed(); got != "none" {
		t.Errorf("still pointed at %s, which is gone", got)
	}
	st := p.m.styles.Get()
	if got := p.m.dimmed(&st, p.now); got != 0 {
		t.Errorf("the others still make way: %v", got)
	}
}

// A glide to ridges with other peaks starts from what shows, also if each is normalized.
func TestNormalizedGlide(t *testing.T) {
	t.Parallel()
	p := plainPage(80, 16, bump("a", 0.3, 10), bump("b", 0.7, 10))
	p.m.Normalize(true)
	shows := p.settle()
	for i, to := range [][]Ridge{
		{bump("a", 0.6, 10), bump("b", 0.7, 2)},
		{bump("a", 0.3, 5), bump("b", 0.7, 100)},
		{bump("a", 0.3, 0), bump("b", 0.7, 0)},
	} {
		p.m.To(to...)
		if got := p.draw(); got != shows {
			t.Errorf("glide %d jumps from\n%s\nto\n%s", i, plain(shows), plain(got))
		}
		shows = p.after(60 * time.Millisecond)
	}
	// The last one sinks, rather than being gone all at once.
	if sunk := p.after(60 * time.Millisecond); sunk == shows || sunk == p.settle() {
		t.Errorf("it doesn't sink:\n%s", plain(sunk))
	}
}

// A glide that begins while the ridges still move back goes on from there.
func TestGlideWhilePushed(t *testing.T) {
	t.Parallel()
	p := plainPage(80, 20, bump("a", 0.5, 10), bump("b", 0.5, 10), bump("c", 0.5, 10), bump("d", 0.5, 10))
	p.m.Pace(time.Second)
	p.settle()
	p.m.Push(bump("e", 0.5, 10))
	before := p.after(400 * time.Millisecond)
	p.m.To(p.m.Ridges()...)
	if got := p.draw(); got != before {
		t.Errorf("it jumps from\n%s\nto\n%s", plain(before), plain(got))
	}
}

// While there's room for all, the label of the one at the back is there all the time.
func TestOldestLabel(t *testing.T) {
	t.Parallel()
	for n := 2; n < 10; n++ {
		p := plainPage(80, 40)
		p.m.Pace(time.Second)
		for i := range n {
			p.m.Push(bump("n"+strconv.Itoa(i), 0.5, 10))
		}
		p.m.newest = 0 // the oldest has its label for longest
		p.settle()
		p.m.Push(bump("new", 0.5, 10))
		for i := range 30 {
			if got := plain(p.after(time.Second / 30)); !strings.Contains(got, "n0") {
				t.Fatalf("with %d, it has no label in frame %d:\n%s", n, i, got)
			}
		}
	}
}

// What doesn't count as a value isn't said to be one.
func TestPointValue(t *testing.T) {
	t.Parallel()
	p := plainPage(80, 16, Ridge{Label: "a", Values: []float64{math.NaN(), -3, 5}})
	p.settle()
	p.key("up")
	for _, want := range []float64{5, 0, 0} {
		if pt, _ := p.m.Pointed(); pt.Value != want {
			t.Errorf("value %d is %v, not %v", pt.Index, pt.Value, want)
		}
		p.key("left")
	}
}
