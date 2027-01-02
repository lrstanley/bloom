// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// screen draws a plot over and over, and gives it input.
type screen struct {
	ui    *bloom.Root
	focus bloom.Focus
	p     *Plot
	w, h  int
	out   string
	clock time.Time
	step  time.Duration // how long it takes from one message to the next frame
}

// newScreen puts p on a screen of w×h, with the focus.
func newScreen(p *Plot, w, h int) *screen {
	// What moves is there by the next frame, unless a test takes smaller steps.
	s := &screen{p: p, w: w, h: h, clock: time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC), step: time.Minute}
	p.now = func() time.Time { return s.clock }
	s.ui = bloom.New(bloom.WithFocus(&s.focus))
	p.FocusFrom(&s.focus)
	s.focus.Set(p.ID())
	s.draw()
	return s
}

func (s *screen) draw() {
	s.out = plainText(s.ui.Render(s.w, s.h, s.p))
}

func (s *screen) send(msgs ...tea.Msg) *screen {
	for _, msg := range msgs {
		s.ui.Update(msg) // which returns what draws the frames of what moves, as s does itself
		s.clock = s.clock.Add(s.step)
		s.draw()
	}
	return s
}

func (s *screen) hover(x, y int) *screen { return s.send(tea.MouseMotionMsg{X: x, Y: y}) }

func (s *screen) click(x, y int) {
	s.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (s *screen) press(codes ...rune) *screen {
	for _, c := range codes {
		s.send(tea.KeyPressMsg{Code: c})
	}
	return s
}

// found returns the data at the crosshair as series:index.
func (s *screen) found() string {
	var out []string
	for _, d := range s.p.Pointed() {
		out = append(out, strconv.Itoa(d.Series)+":"+strconv.Itoa(d.Index))
	}
	return strings.Join(out, " ")
}

func (s *screen) want(t *testing.T, step, want string) {
	t.Helper()
	if got := s.found(); got != want {
		t.Errorf("%s: at %q, want %q\n%s", step, got, want, s.out)
	}
}

func ramp(ys ...float64) line { return line{ys: ys} }

// bare returns a plot with only its marks, so that places are easy to tell.
func bare(series ...Series) *Plot { return quick(series...).Axes(NoAxes).Legend(NoLegend) }

func quick(series ...Series) *Plot { return NewPlot(series...).Marker(Block) }

func TestPlotPointer(t *testing.T) {
	t.Parallel()
	s := newScreen(bare(NewSeries("a", ramp(0, 10, 20, 30, 40)), NewSeries("b", ramp(5, 5, 5))), 41, 8)
	s.want(t, "before", "")
	s.hover(9, 3).want(t, "near the second", "0:1 1:1")
	mustContain(t, s.out, "●", "│", " 1 ", "a  10", "b   5")
	s.hover(31, 0).want(t, "where b has ended", "0:3")
	// The crosshair stays at the pointer as the data change.
	s.p.SetSeries(NewSeries("a", ramp(0, 1)))
	s.draw()
	s.want(t, "with other data", "0:1")
	s.hover(100, 100).want(t, "outside", "")
	mustNotContain(t, s.out, "●", "│")
}

func TestPlotNear(t *testing.T) {
	t.Parallel()
	pts := dots{{0, 0}, {20, 0}, {40, 10}}
	s := newScreen(bare(NewSeries("pts", pts), NewSeries("bars", bars{})).Reach(ReachNear).
		X(Linear().Range(0, 40)).Y(Linear().Range(0, 10)).Titles("size", ""), 41, 11)
	s.hover(21, 9).want(t, "beside a point", "0:1")
	mustContain(t, s.out, "pts", "size  20", "y      0")
	s.hover(10, 5).want(t, "far from all", "")
	s.hover(39, 1).want(t, "at the last", "0:2")
	s.press(tea.KeyLeft).want(t, "left", "0:1")
	s.press(tea.KeyLeft, tea.KeyLeft).want(t, "left at the first", "0:0")
}

// TestPlotSeriesMove puts the series in another order, which the crosshair
// follows.
func TestPlotSeriesMove(t *testing.T) {
	t.Parallel()
	a, b := NewSeries("a", dots{{0, 0}}), NewSeries("b", dots{{10, 10}})
	s := newScreen(bare(a, b).Reach(ReachNear), 41, 11)
	s.press(tea.KeyHome).want(t, "home", "0:0")
	s.p.SetSeries(b, a)
	s.draw()
	s.want(t, "after the change", "1:0")
}

func TestPlotBoxes(t *testing.T) {
	t.Parallel()
	for _, r := range []Reach{ReachColumn, ReachNear} {
		s := newScreen(bare(NewSeries("", bars{8, 2, 8})).Reach(r), 30, 8)
		s.hover(3, 5).want(t, r.String()+": in a bar, away from its middle", "0:0")
		mustNotContain(t, s.out, "●")
	}
	// A bar that goes on past the end of the scale is still there.
	for _, r := range []Reach{ReachColumn, ReachNear} {
		s := newScreen(bare(NewSeries("", bars{5, 20, 5})).Reach(r).Y(Linear().Range(0, 10)), 30, 8)
		s.hover(15, 5).want(t, r.String()+": in a bar that's cut off", "0:1")
		s.press(tea.KeyHome, tea.KeyRight).want(t, r.String()+": keys to it", "0:1")
	}
	s := newScreen(bare(NewSeries("", bars{8, 2, 8})).Reach(ReachNone), 30, 8)
	s.hover(3, 5).want(t, "none", "")
	s.press(tea.KeyRight).want(t, "none, with a key", "")
}

func TestPlotKeys(t *testing.T) {
	t.Parallel()
	s := newScreen(bare(NewSeries("a", ramp(0, 10, 20, 30)), NewSeries("b", ramp(5, 5))), 41, 8)
	s.press(tea.KeyRight).want(t, "right starts at the first", "0:0 1:0")
	s.press(tea.KeyRight, 'l').want(t, "right", "0:2")
	s.press(tea.KeyRight, tea.KeyRight).want(t, "right at the last", "0:3")
	s.press(tea.KeyHome).want(t, "home", "0:0 1:0")
	s.press(tea.KeyEnd, 'h').want(t, "end, h", "0:2")
	s.press(tea.KeyEscape).want(t, "esc", "")
	s.press(tea.KeyLeft).want(t, "left starts at the last", "0:3")
	// From the pointer, the keys go on.
	s.hover(14, 2).press(tea.KeyRight).want(t, "from the pointer", "0:2")

	// Keys stay on their value as the scale changes.
	s.p.SetSeries(NewSeries("a", ramp(0, 10, 20, 30, 40, 50, 60)))
	s.draw()
	s.want(t, "after more data", "0:2")

	// Data that come one after another in one column can each be reached.
	s = newScreen(bare(NewSeries("a", wave(400, 10, 0))), 40, 8)
	s.press(tea.KeyRight, tea.KeyRight, tea.KeyRight)
	s.want(t, "many in a column", "0:2")
}

func TestPlotKeysPass(t *testing.T) {
	t.Parallel()
	var passed []rune
	p := bare(NewSeries("", ramp(1, 2)))
	var f bloom.Focus
	p.FocusFrom(&f)
	f.Set(p.ID())
	ui := bloom.New(bloom.WithFocus(&f))
	outer := bloom.Box(lipgloss.NewStyle(), p).Keys()
	for _, c := range []rune{tea.KeyUp, tea.KeyDown, tea.KeySpace, tea.KeyEnter, tea.KeyEscape} {
		outer = outer.Keys(key.Do(key.New("test."+strconv.Itoa(int(c)), "", tea.KeyPressMsg{Code: c}.String()), func() tea.Cmd {
			passed = append(passed, c)
			return nil
		}))
	}
	for _, c := range []rune{tea.KeyUp, tea.KeyDown, tea.KeySpace, tea.KeyEnter, tea.KeyEscape} {
		ui.Render(30, 8, outer)
		ui.Update(tea.KeyPressMsg{Code: c})
	}
	if len(passed) != 5 {
		t.Errorf("a plot without a legend or data at the crosshair took keys: only %v were left", passed)
	}
}

func TestPlotLegend(t *testing.T) {
	t.Parallel()
	p := quick(NewSeries("one", ramp(0, 10)), NewSeries("two", ramp(0, 1000)), NewSeries("", ramp(3, 4)))
	s := newScreen(p, 40, 10)
	mustContain(t, s.out, "one", "two", "1000")
	x := strings.Index(strings.Split(s.out, "\n")[0], "two")
	x = len([]rune(s.out[:x])) // the keys before it aren't ASCII

	s.click(x, 0)
	if p.Shown(1) || !p.Shown(0) {
		t.Error("a click on two didn't hide it")
	}
	mustNotContain(t, s.out, "1000") // the scale fits what's left
	mustContain(t, s.out, "two")
	s.p.SetSeries(NewSeries("two", ramp(0, 1000)), NewSeries("one", ramp(0, 10)))
	if p.Shown(0) || !p.Shown(1) {
		t.Error("two isn't hidden by its name")
	}
	s.p.SetSeries(NewSeries("one", ramp(0, 10)), NewSeries("two", ramp(0, 1000)))
	s.draw()
	s.hover(x, 0).click(x, 0)
	if !p.Shown(1) {
		t.Error("a second click didn't show it")
	}
	if p.raised() != 1 {
		t.Error("the name under the pointer isn't at the front")
	}
	s.hover(20, 5)
	if p.raised() != -1 {
		t.Error("it's still at the front after the pointer has left")
	}

	// Keys do the same.
	s.press(tea.KeyDown, tea.KeyDown)
	if p.raised() != 1 {
		t.Errorf("down: %d is at the front", p.raised())
	}
	s.press(tea.KeySpace)
	if p.Shown(1) {
		t.Error("space didn't hide it")
	}
	s.p.SetSeries(NewSeries("zero", nil), NewSeries("one", ramp(0, 10)), NewSeries("two", ramp(0, 1000)))
	if p.front != 2 {
		t.Errorf("with a series before it, %d is at the front", p.front)
	}
	s.p.SetSeries(NewSeries("one", ramp(0, 10)), NewSeries("two", ramp(0, 1000)))
	s.draw()
	s.press(tea.KeySpace, tea.KeyDown)
	if !p.Shown(1) || p.raised() != -1 {
		t.Error("space didn't show it, or down past the last left one at the front")
	}
	s.press(tea.KeyUp, tea.KeyEscape)
	if p.raised() != -1 {
		t.Error("esc left one at the front")
	}

	// The keys go on from the name under the pointer, and what they change is
	// what's marked.
	s.hover(0, 0).press(tea.KeyDown)
	if p.raised() != 1 {
		t.Errorf("down from the name under the pointer: %d is at the front", p.raised())
	}
	s.hover(20, 5).hover(0, 0).press(tea.KeySpace)
	if p.Shown(0) || !p.Shown(1) {
		t.Error("space didn't hide the series under the pointer")
	}

	if one := plain(quick(NewSeries("only", ramp(1, 2))), 40, 8); strings.Contains(one, "only") {
		t.Errorf("a legend for a single series:\n%s", one)
	}
	for _, at := range []Legend{LegendTop, LegendBottom, LegendRight} {
		rows := strings.Split(plain(quick(NewSeries("one", ramp(1, 2)), NewSeries("two", ramp(1, 2))).Legend(at), 40, 8), "\n")
		row := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "one") })
		if want := map[bool]int{true: 7}[at == LegendBottom]; row != want {
			t.Errorf("legend at the %v is in row %d:\n%s", at, row, strings.Join(rows, "\n"))
		}
	}
}

func TestPlotPick(t *testing.T) {
	t.Parallel()
	var got []Datum
	p := bare(NewSeries("a", ramp(0, 10, 20)))
	s := newScreen(p, 21, 8)
	s.click(10, 3) // without OnPick, nothing to do
	p.OnPick(func(d []Datum) tea.Cmd { got = d; return nil })
	s.draw()
	s.click(10, 3)
	if want := []Datum{{Name: "a", Index: 1, X: 1, Y: 10}}; !slices.Equal(got, want) {
		t.Errorf("click: got %v, want %v", got, want)
	}
	s.press(tea.KeyEnd, tea.KeyEnter)
	if len(got) != 1 || got[0].Index != 2 {
		t.Errorf("enter: got %v", got)
	}
}

func TestPlotOwnFocus(t *testing.T) {
	t.Parallel()
	p := bare(NewSeries("a", ramp(0, 10, 20)))
	right := tea.KeyPressMsg{Code: tea.KeyRight}
	bloom.Render(20, 5, p)
	if _, used := p.HandleKey(right); used {
		t.Error("it took a key without focus")
	}
	p.Focus()
	if _, used := p.HandleKey(right); !used || !p.Focused() {
		t.Error("it didn't take a key with focus")
	}
	p.Blur()
	if p.Focused() {
		t.Error("it's focused after Blur")
	}
}

// What the keys did shows only while the plot has the focus, and is there again when it
// comes back.
func TestPlotLosesFocus(t *testing.T) {
	t.Parallel()
	for name, series := range map[string][]Series{
		"lines":     {NewSeries("a", NewLine(1, 5, 9)), NewSeries("b", NewLine(3, 2, 1))},
		"bars":      {NewSeries("a", NewBars(1, 5, 9)), NewSeries("b", NewBars(3, 2, 1))},
		"points":    {NewSeries("a", NewPoints(1, 5, 9)), NewSeries("b", NewPoints(3, 2, 1))},
		"histories": {NewSeries("a", NewHistory(1, 5, 9)), NewSeries("b", NewHistory(3, 2, 1).Down(true))},
	} {
		s := newScreen(quick(series...), 40, 12)
		before := s.out
		s.press(tea.KeyHome, tea.KeyRight, tea.KeyDown)
		s.want(t, name+": with keys", "0:1 1:1")
		with := s.out
		s.focus.Set("other")
		s.draw()
		s.want(t, name+": without focus", "")
		if s.out != before || s.p.raised() != -1 {
			t.Errorf("%s: without focus, series %d is at the front:\n%s", name, s.p.raised(), s.out)
		}
		// The pointer works all the same.
		s.hover(20, 6)
		if s.found() == "" {
			t.Errorf("%s: the pointer finds nothing without focus", name)
		}
		s.hover(100, 100)
		s.focus.Set(s.p.ID())
		s.press(tea.KeyHome, tea.KeyRight)
		if s.out != with || s.p.raised() != 0 {
			t.Errorf("%s: with the focus back, series %d is at the front:\n%s", name, s.p.raised(), s.out)
		}
	}

	// A plot with a focus of its own does the same.
	p := bare(NewSeries("a", ramp(0, 10, 20)))
	p.Focus()
	plain(p, 20, 5)
	p.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight})
	plain(p, 20, 5)
	if len(p.Pointed()) != 1 {
		t.Error("the key found nothing")
	}
	p.Blur()
	plain(p, 20, 5)
	if len(p.Pointed()) != 0 {
		t.Error("the crosshair is still there after Blur")
	}
	p.Focus()
	plain(p, 20, 5)
	if len(p.Pointed()) != 1 {
		t.Error("the crosshair didn't come back with the focus")
	}
}

func TestPlotHighlight(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		p     *Plot
		cells [3][2]int // on the first series, on the second, and on none
	}{
		"lines": {bare(NewSeries("a", NewLine(9, 9)), NewSeries("b", NewLine(0, 0))), [3][2]int{{5, 0}, {5, 8}, {5, 4}}},
		"bars":  {bare(NewSeries("a", NewBars(9)), NewSeries("b", NewBars(5))), [3][2]int{{6, 7}, {13, 7}, {13, 0}}},
		"points": {
			bare(NewSeries("a", NewPoints(9, 9)), NewSeries("b", NewPoints(0, 0))).Reach(ReachNear),
			[3][2]int{{2, 0}, {2, 8}, {10, 4}},
		},
		// A history has all of its side.
		"histories": {bare(NewSeries("a", NewHistory(1, 1)), NewSeries("b", NewHistory(9, 9).Down(true))), [3][2]int{{5, 0}, {5, 8}, {99, 99}}},
	} {
		s := newScreen(tt.p, 20, 9)
		s.hover(tt.cells[0][0], tt.cells[0][1])
		if tt.p.raised() != -1 {
			t.Errorf("%s: series %d is at the front without Highlight", name, tt.p.raised())
		}
		tt.p.Highlight(true)
		for i, want := range []int{0, 1, -1} {
			s.hover(tt.cells[i][0], tt.cells[i][1])
			if got := tt.p.raised(); got != want {
				t.Errorf("%s: at %v, series %d is at the front, want %d:\n%s", name, tt.cells[i], got, want, s.out)
			}
			again := s.out
			s.draw()
			if s.out != again {
				t.Errorf("%s: the next frame is another one", name)
			}
		}
	}

	// The keys go on from it, until the pointer moves.
	s := newScreen(bare(NewSeries("a", NewLine(9, 9)), NewSeries("b", NewLine(0, 0))).Legend(LegendTop).Highlight(true), 20, 9)
	s.hover(5, 1).press(tea.KeyDown)
	if s.p.raised() != 1 {
		t.Errorf("down from the first: %d is at the front", s.p.raised())
	}
	s.hover(6, 1)
	if s.p.raised() != 0 {
		t.Errorf("after moving: %d is at the front", s.p.raised())
	}
}

func TestPlotTip(t *testing.T) {
	t.Parallel()
	s := newScreen(bare(NewSeries("a", ramp(0, 10, 20))), 41, 8)
	s.p.Tip(func(d []Datum) bloom.Child { return bloom.Text("got " + strconv.Itoa(d[0].Index)) })
	s.hover(20, 3)
	mustContain(t, s.out, "got 1")
	s.p.Tip(func([]Datum) bloom.Child { return nil })
	s.draw()
	mustNotContain(t, s.out, "got")
	s.want(t, "without a box", "0:1")
}

func TestTipText(t *testing.T) {
	t.Parallel()
	rows := []tipRow{{"━━ ", "requests", "1200"}, {"━━ ", "ok", "9"}}
	var st PlotStyles
	for w, want := range map[int]string{
		1 << 20: "10:15\n━━ requests  1200\n━━ ok           9",
		17:      "10:15\n━━ requests  1200\n━━ ok           9",
		14:      "10:15\n━━ requ…  1200\n━━ ok        9",
		8:       "10:15\n━━ 1200\n━━    9",
		5:       "10:15\n1200\n   9",
		3:       "10…\n12…\n   ",
	} {
		got := tipText(&st, "10:15", rows, w, ansi.GraphemeWidth)
		if w == 3 {
			got = got[:strings.LastIndex(got, "\n")]
			want = want[:strings.LastIndex(want, "\n")]
		}
		if got != want {
			t.Errorf("in %d cells: got\n%s\nwant\n%s", w, got, want)
		}
	}
}

// TestPlotSizes draws plots in every small size, which must neither panic nor
// go outside of the room.
func TestPlotSizes(t *testing.T) {
	t.Parallel()
	for w := 1; w < 40; w++ {
		for h := 1; h < 14; h++ {
			p := NewPlot(lines()...).Titles("a long title for the x-axis", "a long title for the y-axis").
				Axes(AxisX | AxisY | GridX | GridY)
			p.aim = aim{by: aimKeys, at: hit{x: 20}}
			out := bloom.Render(w, h, p)
			if lipgloss.Height(out) > h || lipgloss.Width(out) > w {
				t.Errorf("%d×%d is too large:\n%s", w, h, out)
			}
		}
	}
	// Without a limit, it has a size of its own.
	size := bloom.Measure(1<<20, 1<<20, NewPlot(NewSeries("", ramp(1, 2))))
	if size.W != defaultWidth || size.H != defaultHeight {
		t.Errorf("without a limit it's %v", size)
	}
}

func TestPlotEmpty(t *testing.T) {
	t.Parallel()
	mustContain(t, plain(NewPlot(), 40, 8), "No data")
	mustContain(t, plain(NewPlot(NewSeries("", ramp())).EmptyText("Nothing yet"), 40, 8), "Nothing yet")
	hidden := NewPlot(NewSeries("a", ramp(1, 2)), NewSeries("b", ramp(1, 2)).Hidden(true)).Show(0, false)
	mustContain(t, plain(hidden, 40, 8), "No data", "a", "b")
	mustNotContain(t, plain(NewPlot(NewSeries("", ramp(1))), 40, 8), "No data")
	s := newScreen(NewPlot(NewSeries("", nil)), 40, 8)
	s.press(tea.KeyRight, tea.KeyEnter).hover(20, 3).want(t, "empty", "")
}

func TestPlotScales(t *testing.T) {
	t.Parallel()
	got := plain(NewPlot(NewSeries("", ramp(3, 97))).X(Linear().Range(0, 1)), 40, 10)
	mustContain(t, got, "100 ┤", "0 ┤", "└┬")
	got = plain(NewPlot(NewSeries("", ramp(3, 97))).Y(Log()), 40, 10)
	mustContain(t, got, "100 ┤", "10 ┤", "1 ┤")
	got = plain(NewPlot(NewSeries("", ramp(3, 97))).Y(Linear().Range(3, 97)), 40, 10)
	mustNotContain(t, got, "100 ┤")
	got = plain(NewPlot(NewSeries("", ramp(3, 97))).Titles("time", "load"), 40, 10)
	if !strings.HasPrefix(got, "load\n") || !strings.HasSuffix(got, "time") {
		t.Errorf("titles aren't at the top and the bottom:\n%s", got)
	}
}

func TestPlotTone(t *testing.T) {
	t.Parallel()
	sc := terminals()["16"].theme.Scope
	st := DefaultPlotStyles(sc)
	s := NewSeries("errors", nil).Tone(style.Danger)
	if got, want := st.pen(0, &s), PenFor(sc, style.Danger); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	s = NewSeries("", nil)
	if got, want := st.pen(len(st.Series)+1, &s), st.Series[1]; got != want {
		t.Errorf("past the last pen: got %v, want %v", got, want)
	}
	if got := (&PlotStyles{}).pen(3, &s); got != (Pen{}) {
		t.Errorf("without pens: got %v", got)
	}
}

// TestPlotShapes tells apart series of points without colors.
func TestPlotShapes(t *testing.T) {
	t.Parallel()
	p := quick(NewSeries("one", dots{{0, 0}, {10, 10}}).Tone(style.Danger), NewSeries("two", dots{{5, 5}}).Tone(style.Danger),
		NewSeries("line", ramp(1, 2))).X(Linear().Range(0, 10)).Y(Linear().Range(0, 10))
	s := newScreen(p, 41, 12)
	mustContain(t, s.out, "● one", "▲ two", "━━ line")
	if n := strings.Count(s.out, "▲"); n != 2 { // with the legend
		t.Errorf("%d triangles, want 2:\n%s", n, s.out)
	}
	s.p.aim = aim{by: aimKeys, at: hit{x: 5}}
	s.p.Show(2, false)
	s.draw()
	s.want(t, "at two", "1:0")
	mustNotContain(t, s.out, "┊")
	if n := strings.Count(s.out, "▲"); n != 3 { // with the box
		t.Errorf("%d triangles at the crosshair, want 3:\n%s", n, s.out)
	}

	// Names line up after keys of different widths.
	rows := []tipRow{{"● ", "a", "1"}, {"━━ ", "b", "2"}}
	if got, want := tipText(&PlotStyles{}, "", rows, 40, ansi.GraphemeWidth), "●  a  1\n━━ b  2"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	// Without colors, the tone doesn't tell lines apart either.
	st := DefaultPlotStyles(terminals()["nocolor"].theme.Scope)
	a, b := NewSeries("", nil).Tone(style.Danger), NewSeries("", nil).Tone(style.Success)
	if st.pen(0, &a) == st.pen(1, &b) {
		t.Error("two series look the same without colors")
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ got, want string }{
		{Braille.String(), "braille"},
		{Octant.String(), "octant"},
		{Block.String(), "block"},
		{(ASCII + 1).String(), "marker(8)"},
		{Star.String(), "star"},
		{(Star + 1).String(), "shape(6)"},
		{Solid.String(), "solid"},
		{DashDot.String(), "dash-dot"},
		{(DashDot + 1).String(), "dash(4)"},
		{SparkArea.String(), "area"},
		{(SparkWins + 1).String(), "look(5)"},
		{SparkLabel(0).String(), "none"},
		{(SparkLast | SparkLow).String(), "last|low"},
		{(SparkHigh | 8).String(), "high|label(8)"},
		{LegendTop.String(), "top"},
		{NoLegend.String(), "none"},
		{(NoLegend + 1).String(), "legend(4)"},
		{ReachColumn.String(), "column"},
		{ReachNone.String(), "none"},
		{(ReachNone + 1).String(), "reach(3)"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
