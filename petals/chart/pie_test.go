// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// spend is a pie with a quarter for each of a and b, and a half for c.
func spend() []Slice {
	return []Slice{{Label: "alpha", Value: 100}, {Label: "beta", Value: 100}, {Label: "gamma", Value: 200}}
}

// pieScreen draws a pie over and over, and gives it input. Its clock stands still.
type pieScreen struct {
	ui    *bloom.Root
	focus bloom.Focus
	p     *Pie
	w, h  int
	at    time.Time
	out   string
}

func newPieScreen(p *Pie, w, h int) *pieScreen {
	s := &pieScreen{p: p, w: w, h: h, at: time.Unix(1000, 0)}
	s.ui = bloom.New(bloom.WithFocus(&s.focus))
	p.now = func() time.Time { return s.at }
	p.FocusFrom(&s.focus)
	s.focus.Set(p.ID())
	s.draw()
	return s
}

func (s *pieScreen) draw() { s.out = plainText(s.ui.Render(s.w, s.h, s.p)) }

func (s *pieScreen) send(msgs ...tea.Msg) *pieScreen {
	for _, msg := range msgs {
		s.ui.Update(msg)
		s.draw()
	}
	return s
}

func (s *pieScreen) hover(x, y int) *pieScreen { return s.send(tea.MouseMotionMsg{X: x, Y: y}) }

func (s *pieScreen) click(x, y int) *pieScreen {
	return s.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (s *pieScreen) press(codes ...rune) *pieScreen {
	for _, c := range codes {
		s.send(tea.KeyPressMsg{Code: c})
	}
	return s
}

// name returns the cell where a name in the legend starts.
func (s *pieScreen) name(t *testing.T, label string) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(s.out, "\n") {
		if before, _, ok := strings.CutLast(line, label); ok {
			return lipgloss.Width(before), y
		}
	}
	t.Fatalf("no %q in:\n%s", label, s.out)
	return 0, 0
}

// want checks which slices are pointed at and selected.
func (s *pieScreen) want(t *testing.T, step string, pointed, selected int) {
	t.Helper()
	if p, sel := s.p.Pointed().Index, s.p.Selected().Index; p != pointed || sel != selected {
		t.Errorf("%s: slice %d is pointed at and %d selected, want %d and %d\n%s", step, p, sel, pointed, selected, s.out)
	}
}

func TestPiePointer(t *testing.T) {
	t.Parallel()
	for _, look := range []PieLook{Donut, Disc} {
		s := newPieScreen(NewPie(spend()...).Look(look), 50, 12) // a circle of 24×12
		s.want(t, "before", -1, -1)
		s.hover(19, 3).want(t, "the first quarter", 0, -1)
		s.hover(19, 8).want(t, "the second quarter", 1, -1)
		s.hover(4, 6).want(t, "the other half", 2, -1)
		s.hover(0, 0).want(t, "the corner", -1, -1)
		s.hover(4, 6).hover(100, 100).want(t, "outside", -1, -1)
		s.hover(s.name(t, "beta")).want(t, "a name", 1, -1)
		s.hover(s.name(t, "gamma")).want(t, "another name", 2, -1)
		s.hover(49, 0).want(t, "away from the names", -1, -1)
	}
}

// The pointer stays on its place as the data change, and lets go of it when it leaves.
func TestPiePointerStays(t *testing.T) {
	t.Parallel()
	s := newPieScreen(NewPie(spend()...), 50, 12)
	x, y := s.name(t, "beta")
	s.hover(x, y)
	of := spend()
	of[0], of[1] = of[1], of[0]
	s.p.Set(of...)
	s.draw()
	s.want(t, "in another order", 1, -1)
	s.press(tea.KeyHome).want(t, "home", 0, -1)
	s.hover(x+1, y).want(t, "along the name", 1, -1)
	s.press(tea.KeyEscape).hover(49, 0).want(t, "away", -1, -1)

	// Over the circle, it's on whichever slice is there now, in the first frame too.
	s.hover(19, 3).want(t, "the first slice", 0, -1)
	of[0].Value, of[1].Value = 1, 100
	s.p.Set(of...)
	s.draw()
	s.want(t, "the first slice is small", 1, -1)
	if strings.Count(s.out, "alpha") != 2 {
		t.Errorf("the middle doesn't show the slice under the pointer:\n%s", s.out)
	}
}

// A pie that's drawn again shows what changed.
func TestPieDrawnAgain(t *testing.T) {
	t.Parallel()
	p := NewPie(spend()...)
	other := []Slice{{Label: "alpha", Value: 5, Tone: style.Danger}, {Label: "beta", Value: 1}}
	for step, change := range []func(p *Pie){
		func(p *Pie) { p.Marker(Quadrant) },
		func(p *Pie) { p.Look(Disc) },
		func(p *Pie) { p.Select(1) },
		func(p *Pie) { p.Set(other...) },
		func(p *Pie) { p.Look(Strip) },
		func(p *Pie) { p.Look(Donut).Width(12) },
	} {
		bloom.Render(50, 12, p)
		change(p)
		fresh := NewPie(p.slices...).Look(p.look).Marker(p.marker).Width(p.width).Select(p.selected)
		if got, want := bloom.Render(50, 12, p), bloom.Render(50, 12, fresh); got != want {
			t.Errorf("change %d: got\n%s\nwant\n%s", step, got, want)
		}
	}
}

func TestPieCenter(t *testing.T) {
	t.Parallel()
	s := newPieScreen(NewPie(spend()...).TotalLabel("sum"), 50, 12)
	mustContain(t, s.out, "sum", "400")
	s.hover(19, 3)
	mustNotContain(t, s.out, "sum", "400")
	if strings.Count(s.out, "alpha") != 2 {
		t.Errorf("the middle doesn't show the slice under the pointer:\n%s", s.out)
	}
	// Without a legend, there's the percent too.
	s = newPieScreen(NewPie(spend()...).Legend(NoLegend), 24, 12)
	s.hover(4, 6)
	mustContain(t, s.out, "gamma", "200", "50%")

	var got []int
	s = newPieScreen(NewPie(spend()...).Center(func(s Share) bloom.Child {
		got = append(got, s.Index)
		return bloom.Text("mine " + s.Percent())
	}), 50, 12)
	mustContain(t, s.out, "mine", "100%")
	s.hover(19, 3)
	if last := got[len(got)-1]; got[0] != -1 || last != 0 {
		t.Errorf("Center got slices %v, want -1 first and 0 last", got)
	}
}

func TestPieGrows(t *testing.T) {
	t.Parallel()
	s := newPieScreen(NewPie(spend()...), 50, 16)
	before := s.out
	s.hover(4, 8)
	mid := s.out
	s.at = s.at.Add(time.Second)
	s.draw()
	circle := func(out string) string {
		var b strings.Builder
		for line := range strings.SplitSeq(out, "\n") {
			for _, r := range line {
				if r > 0x2800 && r < 0x2900 {
					b.WriteRune(r)
				}
			}
		}
		return b.String()
	}
	if len(circle(s.out)) <= len(circle(before)) {
		t.Errorf("the slice under the pointer isn't larger:\n%s", s.out)
	}
	if circle(mid) != circle(before) {
		t.Errorf("it's larger at once:\n%s", mid)
	}
}

func TestPieClick(t *testing.T) {
	t.Parallel()
	var got []Share
	s := newPieScreen(NewPie(spend()...).OnSelect(func(s Share) tea.Cmd { got = append(got, s); return nil }), 50, 12)
	s.click(12, 6).want(t, "the middle with nothing selected", -1, -1)
	s.click(4, 6).want(t, "a slice", 2, 2)
	s.hover(100, 100).want(t, "away", -1, 2)
	s.click(4, 6).want(t, "again", 2, -1)
	s.click(s.name(t, "beta")).want(t, "a name", 1, 1)
	s.click(19, 3).want(t, "another slice", 0, 0)
	s.click(12, 6).want(t, "the middle", -1, -1)
	s.click(0, 0).want(t, "the corner", -1, -1)
	var at []string
	for _, g := range got {
		at = append(at, strconv.Itoa(g.Index)+" "+g.Percent())
	}
	if want := "2 50%, -1 100%, 1 25%, 0 25%, -1 100%"; strings.Join(at, ", ") != want {
		t.Errorf("OnSelect got %q, want %q", strings.Join(at, ", "), want)
	}
}

// Clicks that do nothing are for the nodes around the pie.
func TestPieClickPasses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		p    *Pie
		x, y int
		want int
	}{
		"without OnSelect": {NewPie(spend()...), 4, 6, 1},
		"beside it":        {NewPie(spend()...).OnSelect(func(Share) tea.Cmd { return nil }), 0, 0, 1},
		"on a slice":       {NewPie(spend()...).OnSelect(func(Share) tea.Cmd { return nil }), 4, 6, 0},
	} {
		clicks := 0
		ui := bloom.New()
		around := bloom.Box(lipgloss.NewStyle(), c.p).On(on.Click(func() tea.Cmd { clicks++; return nil }))
		ui.Render(50, 12, around)
		ui.Update(tea.MouseClickMsg{X: c.x, Y: c.y, Button: tea.MouseLeft})
		ui.Update(tea.MouseReleaseMsg{X: c.x, Y: c.y, Button: tea.MouseLeft})
		if clicks != c.want {
			t.Errorf("%s: the node around it got %d clicks, want %d", name, clicks, c.want)
		}
	}
}

func TestPieKeys(t *testing.T) {
	t.Parallel()
	s := newPieScreen(NewPie(spend()...).OnSelect(func(Share) tea.Cmd { return nil }), 50, 12)
	s.press(tea.KeyRight).want(t, "right starts at the first", 0, -1)
	s.press(tea.KeyDown, 'l').want(t, "down, l", 2, -1)
	s.press('j').want(t, "around", 0, -1)
	s.press(tea.KeyLeft).want(t, "around, back", 2, -1)
	s.press(tea.KeyHome).want(t, "home", 0, -1)
	s.press(tea.KeyEnd).want(t, "end", 2, -1)
	s.press(tea.KeyEnter).want(t, "enter", 2, 2)
	s.press('k').want(t, "to another", 1, 2)
	s.press(tea.KeySpace).want(t, "space", 1, 1)
	s.press(tea.KeySpace).want(t, "space again", 1, -1)
	s.press(tea.KeySpace, tea.KeyEscape).want(t, "esc", -1, -1)
	s.press(tea.KeyUp).want(t, "up starts at the last", 2, -1)
	s.press(tea.KeyEscape).want(t, "esc with nothing selected", -1, -1)

	// The keys go on from the pointer, which has no say until it moves again.
	s.hover(19, 3).press(tea.KeyRight).want(t, "from the pointer", 1, -1)
	s.hover(18, 3).want(t, "the pointer moves", 0, -1)
	s.click(18, 3).hover(100, 100).press(tea.KeyRight).want(t, "from the one selected", 1, 0)

	s.focus.Set("other")
	s.draw()
	s.want(t, "without focus", -1, 0)
	s.press(tea.KeyRight).want(t, "a key without focus", -1, 0)
}

func TestPieKeysPass(t *testing.T) {
	t.Parallel()
	passes := func(p *Pie, codes ...rune) (n int) {
		p.Focus()
		bloom.Render(50, 12, p)
		for _, c := range codes {
			if _, used := p.HandleKey(tea.KeyPressMsg{Code: c}); !used {
				n++
			}
		}
		return n
	}
	if n := passes(NewPie(spend()...), tea.KeyEnter, tea.KeySpace, tea.KeyEscape, 'x'); n != 4 {
		t.Errorf("a pie with nothing to select or clear left %d of 4 keys", n)
	}
	if n := passes(NewPie(), tea.KeyRight, tea.KeyHome, tea.KeyEnd, tea.KeyEnter, tea.KeyEscape); n != 5 {
		t.Errorf("an empty pie left %d of 5 keys", n)
	}
	p := NewPie(spend()...)
	keys, err := key.NewMap(map[string][]string{"pie.next": {"n"}})
	if err != nil {
		t.Fatal(err)
	}
	p.Rebind(keys)
	if passes(p, tea.KeyRight) != 1 || passes(p, 'n') != 0 {
		t.Error("Rebind didn't change the key")
	}
	p.Blur()
	if _, used := p.HandleKey(tea.KeyPressMsg{Code: 'n'}); used || p.Focused() {
		t.Error("it took a key after Blur")
	}
}

func TestPieSet(t *testing.T) {
	t.Parallel()
	p := NewPie(spend()...).Select(1)
	p.Set(Slice{Label: "beta", Value: 3}, Slice{Label: "alpha", Value: 1})
	if s := p.Selected(); s.Index != 0 || s.Label != "beta" || s.Percent() != "75%" {
		t.Errorf("beta moved to the front, but %d %q with %s is selected", s.Index, s.Label, s.Percent())
	}
	if s := p.Set(Slice{Label: "alpha", Value: 1}).Selected(); s.Index != -1 || s.Value != 1 || s.Label != "total" {
		t.Errorf("beta is gone, but %+v is selected", s)
	}
	for _, i := range []int{-5, 7} {
		if s := p.Select(i).Selected(); s.Index != -1 {
			t.Errorf("Select(%d) selected %d", i, s.Index)
		}
	}
	// Those without a label, or with the same one, keep their place.
	p.Set(Slice{Value: 1}, Slice{Value: 2}, Slice{Label: "x"}, Slice{Label: "x"})
	for i := range 4 {
		p.Select(i).Set(Slice{Value: 3}, Slice{Value: 1}, Slice{Label: "x", Value: 1}, Slice{Label: "x", Value: 1})
		if got := p.Selected().Index; got != i {
			t.Errorf("slice %d was selected, now %d is", i, got)
		}
	}
	// The pie keeps its own copy.
	mine := spend()
	p.Set(mine...)
	mine[0].Label = "changed"
	if got := p.Select(0).Selected().Label; got != "alpha" {
		t.Errorf("the label is %q", got)
	}
}

func TestPieValues(t *testing.T) {
	t.Parallel()
	p := NewPie(Slice{Label: "a", Value: math.NaN()}, Slice{Label: "b", Value: -4}, Slice{Label: "c", Value: math.Inf(1)}, Slice{Label: "d", Value: 5})
	for _, look := range PieLooks() {
		if s := p.Look(look).Select(-1).Selected(); s.Value != 5 {
			t.Errorf("the total is %v, want 5", s.Value)
		}
		mustContain(t, plain(p, 50, 12), "0%", "100%")
	}
	for _, p := range []*Pie{NewPie(), NewPie(Slice{Label: "a"}), NewPie(Slice{Label: "a", Value: -1})} {
		if got := plain(p, 50, 12); got != "No data" {
			t.Errorf("an empty pie shows:\n%s", got)
		}
	}
	if got := plain(NewPie().EmptyText("Nothing spent"), 50, 12); got != "Nothing spent" {
		t.Errorf("EmptyText shows:\n%s", got)
	}
}

func TestPieTo(t *testing.T) {
	t.Parallel()
	s := newPieScreen(NewPie(spend()...).Look(Strip).Legend(NoLegend), 40, 1)
	ends := func() (out []int) {
		for x := range s.w {
			if i := s.p.drawn.art.sliceAt(x, 0); i >= len(out) {
				out = append(out, x)
			}
		}
		return out[1:]
	}
	check := func(step string, want ...int) {
		t.Helper()
		s.draw()
		got := ends()
		if len(got) != len(want) {
			t.Fatalf("%s: slices start at %v, want %v", step, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: slices start at %v, want %v", step, got, want)
				break
			}
		}
	}
	check("before", 10, 20)
	next := []Slice{{Label: "alpha", Value: 200}, {Label: "beta", Value: 100}, {Label: "gamma", Value: 100}}
	if s.p.To(next...) == nil {
		t.Error("To returns no command")
	}
	check("at first", 10, 20)
	s.at = s.at.Add(time.Minute)
	check("after it", 20, 30)
	if s.p.To(next...) != nil {
		t.Error("To returns a command, but nothing changed")
	}

	// With reduced motion, it's there at once.
	still := style.New(style.Derive(style.Colors{}, style.DepthTrue), style.WithMotion(anim.Reduced))
	p := NewPie(spend()...)
	p.Styles(DefaultPieStyles(still.On(style.Background)))
	if p.To(next...) != nil || p.glide.at(0, p.styles.Get().Glide, time.Now()) != 0.5 {
		t.Error("it glides with reduced motion")
	}
}

func TestPieLegend(t *testing.T) {
	t.Parallel()
	first := func(p *Pie, w, h int) string { return strings.Split(plain(p, w, h), "\n")[0] }
	p := NewPie(spend()...)
	if got := first(p.Legend(LegendTop), 60, 12); !strings.HasPrefix(got, "● alpha 100 25%  ● beta") {
		t.Errorf("LegendTop starts with %q", got)
	}
	p.Legend(LegendBottom)
	if got := plain(p, 60, 12); !strings.HasSuffix(got, "● gamma 200 50%") {
		t.Errorf("LegendBottom:\n%s", got)
	}
	mustNotContain(t, plain(p.Legend(NoLegend), 60, 12), "alpha")
	// In a narrow place it goes below, and in a low one it's shorter.
	p.Legend(LegendRight)
	if got := strings.Split(plain(p, 20, 16), "\n"); !strings.Contains(got[len(got)-1], "gamma") || strings.Contains(got[0], "alpha") {
		t.Errorf("a narrow pie:\n%s", strings.Join(got, "\n"))
	}
	many := make([]Slice, 12)
	for i := range many {
		many[i] = Slice{Label: "slice " + strconv.Itoa(i), Value: 1}
	}
	got := plain(NewPie(many...), 50, 8)
	mustContain(t, got, "slice 6", "+5 more")
	mustNotContain(t, got, "slice 7")
	// A slice without a label isn't in it.
	got = plain(NewPie(Slice{Value: 1}, Slice{Label: "named", Value: 1}), 50, 8)
	if strings.Count(got, "●") != 1 {
		t.Errorf("it has names for more than one slice:\n%s", got)
	}
}

// A slice that isn't in the legend or the middle shows in a box beside it.
func TestPieTip(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		p    *Pie
		x, y int
		want string
	}{
		"disc":     {NewPie(spend()...).Look(Disc).Legend(NoLegend).Width(24), 19, 3, "alpha  100 · 25%"},
		"strip":    {NewPie(spend()...).Look(Strip).Legend(NoLegend).Width(24), 20, 0, "gamma  200 · 50%"},
		"no label": {NewPie(Slice{Value: 3}, Slice{Label: "b", Value: 1}).Look(Disc).Width(24), 19, 6, "3 · 75%"},
	} {
		s := newPieScreen(c.p, 60, 12)
		mustNotContain(t, s.out, c.want)
		s.hover(c.x, c.y)
		if !strings.Contains(s.out, c.want) {
			t.Errorf("%s: no %q in:\n%s", name, c.want, s.out)
		}
	}
}

// If the legend has no room for a name, the box shows it too.
func TestPieTipCut(t *testing.T) {
	t.Parallel()
	p := NewPie(spend()...).Look(Strip)
	for i, want := range []bool{false, true, true} {
		p.pointer = piePointer{name: i}
		got := plain(bloom.Column(bloom.Fixed(2, bloom.Row(bloom.Fixed(20, p)))), 60, 12)
		if strings.Contains(got, " · ") != want {
			t.Errorf("slice %d: is there a box? want %v\n%s", i, want, got)
		}
	}
}

// Every slice with a value is somewhere in the pie, however small.
func TestPieSmallSlices(t *testing.T) {
	t.Parallel()
	var of []Slice
	for i := range 12 { // more than there are colors, so that some have patterns
		of = append(of, Slice{Label: strconv.Itoa(i), Value: 1 + 1e6*float64(i%2)})
	}
	for depth, tm := range terminals() {
		for _, look := range PieLooks() {
			for _, marker := range Markers() {
				p := NewPie(of...).Look(look).Marker(marker)
				tm.render(60, 14, p)
				found := map[int]bool{}
				for y := range p.drawn.canvas.rows {
					for x := range p.drawn.canvas.cols {
						found[p.drawn.art.sliceAt(x, y)] = true
					}
				}
				for i := range of {
					if !found[i] {
						t.Errorf("%s: %s in %s: slice %d isn't there", depth, look, marker, i)
					}
				}
			}
		}
	}
}

// A pie stays within its room, whatever that is.
func TestPieSizes(t *testing.T) {
	t.Parallel()
	for _, look := range PieLooks() {
		for _, legend := range []Legend{LegendTop, LegendBottom, LegendRight, NoLegend} {
			p := NewPie(spend()...).Look(look).Legend(legend).Select(1)
			for w := 1; w < 40; w++ {
				for h := 1; h < 14; h++ {
					size := bloom.Measure(w, h, p)
					if size.W > w || size.H > h {
						t.Fatalf("%s, legend %s: %v in %d×%d", look, legend, size, w, h)
					}
					bloom.Render(w, h, p)
				}
			}
		}
	}
}

func TestPieLooks(t *testing.T) {
	t.Parallel()
	for _, l := range PieLooks() {
		if strings.HasPrefix(l.String(), "look(") {
			t.Errorf("look %d has no name", l)
		}
	}
	if got := PieLook(9).String(); got != "look(9)" {
		t.Errorf("look 9 is called %q", got)
	}
}
