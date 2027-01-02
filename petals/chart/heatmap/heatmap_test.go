// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/datetime"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func TestScales(t *testing.T) {
	t.Parallel()
	nan := math.NaN()
	tests := map[string]struct {
		scale  Scale
		values []float64
		want   []float64 // the places of values
	}{
		"continuous":      {Continuous(), []float64{10, 20, 30, nan}, []float64{0, 0.5, 1}},
		"continuous zero": {Continuous(), []float64{0, 0}, []float64{0, 0}},
		"continuous same": {Continuous(), []float64{7, 7}, []float64{1, 1}},
		"included":        {Continuous().Include(0), []float64{10, 20}, []float64{0.5, 1}},
		"ranged":          {Continuous().Range(100, 0), []float64{-5, 25, 300}, []float64{0, 0.25, 1}},
		"infinite":        {Continuous(), []float64{math.Inf(-1), 0, 4, math.Inf(1)}, []float64{0, 0, 1, 1}},
		"even":            {Even(3), []float64{0, 3, 4, 8, 12}, []float64{0, 0, 0.5, 1, 1}},
		"even one":        {Even(1), []float64{0, 3}, []float64{0, 0}},
		"even same":       {Even(3), []float64{3, 3}, []float64{0, 0}},
		"quantiles":       {Quantiles(5), []float64{0, 1, 2, 3, 400, -3}, []float64{0, 0.25, 0.5, 0.75, 1, 0}},
		"quantiles alike": {Quantiles(5), []float64{0, 1, 1, 1, 1, 1, 9}, []float64{0, 0.25, 0.25, 0.25, 0.25, 0.25, 1}},
		"quantiles none":  {Quantiles(5), []float64{0, 0}, []float64{0, 0}},
		"breaks":          {Breaks(10, 1, 5), []float64{0, 1, 4, 5, 10, 99}, []float64{0, 1. / 3, 1. / 3, 2. / 3, 1, 1}},
		"around":          {Continuous().Around(0), []float64{-3, 0, 7, 14}, []float64{0.5 - 3./28, 0.5, 0.75, 1}},
		"around one side": {Continuous().Around(10), []float64{10, 15, 20}, []float64{0.5, 0.75, 1}},
		"around same":     {Continuous().Around(3), []float64{3, 3}, []float64{0.5, 0.5}},
		"around ranged":   {Continuous().Around(0).Range(-10, 50), []float64{-20, -5, 0, 25, 99}, []float64{0, 0.25, 0.5, 0.75, 1}},
		"around outside":  {Continuous().Around(9).Range(0, 5), []float64{0, 5, 9}, []float64{0, 0.5 - 2./9, 0.5}},
		"around nothing":  {Continuous().Around(nan), []float64{0, 1}, []float64{0, 1}},
		"around even":     {Even(3).Around(0), []float64{-9, -2, 0, 2, 9}, []float64{0, 0.5, 0.5, 0.5, 1}},
		"no breaks":       {Breaks(), []float64{0, 1}, []float64{0, 0}},
	}
	for name, tt := range tests {
		s := tt.scale.fit(NewMatrix(Row{Values: tt.values}))
		for i, want := range tt.want {
			if got := s.place(tt.values[i]); math.Abs(got-want) > 1e-9 {
				t.Errorf("%s: %v is at %v, want %v", name, tt.values[i], got, want)
			}
		}
	}
}

// A scale isn't changed by the methods of those made from it.
func TestScaleCopies(t *testing.T) {
	t.Parallel()
	base := Continuous().Include(0)
	a, b := base.Include(5), base.Include(9)
	if a.keep[1] != 5 || b.keep[1] != 9 || len(base.keep) != 1 {
		t.Errorf("they share values: %v, %v, %v", base.keep, a.keep, b.keep)
	}
}

func TestDays(t *testing.T) {
	t.Parallel()
	from, to := datetime.NewDate(2023, time.December, 30), datetime.NewDate(2026, time.February, 3)
	for start := time.Sunday; start <= time.Saturday; start++ {
		d := days(from, to).WeekStart(start)
		size, n := d.size(), 0
		for x := range size.X {
			for y := range size.Y {
				c := image.Pt(x, y)
				if _, ok := d.at(c); !ok {
					continue
				}
				date := from.AddDays(n)
				if got := d.cell(c).Date; got != date || date.Weekday() != (start+time.Weekday(y))%7 {
					t.Fatalf("weeks from %s: %v is %s, want %s", start, c, got, date)
				}
				n++
			}
		}
		if want := (datetime.Range{From: from, To: to}).Days(); n != want {
			t.Errorf("weeks from %s: there are %d days, want %d", start, n, want)
		}
	}

	d := days(from, to)
	var labels []string
	for i := range d.size().X {
		if s := d.column(i, i == 0); s != "" {
			labels = append(labels, s)
		}
	}
	got := strings.Join(labels, " ")
	want := "Dec 2024 Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec 2025 Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec 2026 Feb"
	if got != want {
		t.Errorf("the months are\n%s\nwant\n%s", got, want)
	}
}

func TestMoveInDays(t *testing.T) {
	t.Parallel()
	p := dark(120, 12, year())
	p.draw()
	for _, tt := range []struct{ keys, want string }{
		{"", "Wed, Oct 14"},
		{"right", "Wed, Oct 14"}, // there's no later one
		{"up up up", "Sun, Oct 11"},
		{"down", "Mon, Oct 12"},
		{"left", "Mon, Oct 5"},
		{"pgup", "Sat, Sep 5"},
		{"pgdown", "Mon, Oct 5"},
		{"home", "Mon, Oct 20"}, // the first week starts on a Tuesday
		{"g", "Tue, Oct 14"},
		{"up left pgup", "Tue, Oct 14"},
		{"end", "Tue, Oct 13"},
		{"G", "Wed, Oct 14"},
	} {
		p.key(strings.Fields(tt.keys)...)
		if got := p.cursor(); got != tt.want {
			t.Errorf("after %q it's on %q, want %q", tt.keys, got, tt.want)
		}
	}
}

func TestMoveInMatrix(t *testing.T) {
	t.Parallel()
	p := dark(80, 12, large(100, 50))
	p.draw()
	for _, tt := range []struct{ keys, want string }{
		{"up left", "row 0 · 0"},
		{"l j", "row 1 · 1"},
		{"end", "row 1 · 99"},
		{"pgdown", "row 11 · 99"},
		{"home", "row 11 · 0"},
		{"pgup pgup", "row 0 · 0"},
		{"G", "row 49 · 99"},
	} {
		p.key(strings.Fields(tt.keys)...)
		if got := p.cursor(); got != tt.want {
			t.Errorf("after %q it's on %q, want %q", tt.keys, got, tt.want)
		}
		if c, _ := p.m.Cursor(); !p.m.drawn.shows(image.Pt(c.Column, c.Row)) {
			t.Errorf("after %q the cursor is out of sight", tt.keys)
		}
	}
	p.moved = nil
	p.key("G", "right", "left")
	if len(p.moved) != 1 || p.moved[0].ID != p.m.ID() || p.moved[0].Column != 98 {
		t.Errorf("it told %+v, want one move", p.moved)
	}
	p.key("enter", " ")
	if len(p.activated) != 2 || p.activated[0].Label != "row 49 · 98" {
		t.Errorf("it told %+v, want two of the cell", p.activated)
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := dark(80, 12, traffic())
		p.m.Look(look)
		p.draw()
		c := image.Pt(5, 2)
		at := p.m.drawn.rect(c).Min
		p.mouse(at.X, at.Y, moveTo)
		if got, ok := p.m.Pointed(); !ok || got.Label != "search · 05" {
			t.Errorf("%s: it points at %q", look, got.Label)
		}
		p.mouse(at.X, at.Y, down, up)
		if len(p.moved) != 1 || len(p.activated) != 1 || p.activated[0].Label != "search · 05" || p.cursor() != "search · 05" {
			t.Errorf("%s: a click told %+v and %+v", look, p.moved, p.activated)
		}
		// A key takes over from the pointer.
		p.key("right")
		if got, _ := p.m.Pointed(); got.Label != "search · 06" {
			t.Errorf("%s: after a key, it points at %q", look, got.Label)
		}
	}
}

func TestScroll(t *testing.T) {
	t.Parallel()
	p := dark(60, 12, large(100, 50))
	p.draw()
	off := func(want image.Point, what string) {
		t.Helper()
		if got := p.m.drawn.off; got != want {
			t.Errorf("%s: it's at %v, want %v", what, got, want)
		}
	}
	for range 2 {
		p.mouse(20, 4, wheel(tea.MouseWheelDown, 0))
	}
	off(image.Pt(0, 2), "down")
	p.mouse(20, 4, wheel(tea.MouseWheelDown, tea.ModShift), wheel(tea.MouseWheelRight, 0))
	off(image.Pt(2*wheelStep, 2), "sideways")
	if got := p.cursor(); got != "row 0 · 0" {
		t.Errorf("the wheel moved the cursor to %q", got)
	}
	p.key("down")
	off(image.Pt(0, 1), "a key goes back to the cursor")

	for _, a := range []struct {
		glyph string
		by    image.Point
	}{{"›", image.Pt(1, 0)}, {"‹", image.Pt(-1, 0)}, {"↓", image.Pt(0, 1)}, {"↑", image.Pt(0, -1)}} {
		was := p.m.drawn.off
		x, y := p.find(t, a.glyph)
		p.mouse(x, y, down, up)
		if by := p.m.drawn.off.Sub(was); by.X*a.by.X < 0 || by.Y*a.by.Y < 0 || by == (image.Point{}) {
			t.Errorf("a click on %s scrolls by %v", a.glyph, by)
		}
	}
	if len(p.activated) > 0 {
		t.Errorf("the arrows opened %+v", p.activated)
	}
}

// A click on a cell in sight leaves the others where they are.
func TestClickStays(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, year())
	p.draw()
	was := p.m.drawn.off
	at := p.m.drawn.rect(was.Add(image.Pt(2, 3))).Min
	p.mouse(at.X, at.Y, down, up)
	if p.m.drawn.off != was || len(p.activated) != 1 {
		t.Errorf("it went from %v to %v, and told %+v", was, p.m.drawn.off, p.activated)
	}
}

// With two rows in one of the terminal, the pointer is on the one with the cursor.
func TestMouseInHalves(t *testing.T) {
	t.Parallel()
	p := dark(80, 12, traffic())
	p.m.Look(Half)
	p.draw()
	at := p.m.drawn.rect(image.Pt(5, 2)).Min
	p.mouse(at.X, at.Y, down, up)
	p.key("down")
	p.mouse(at.X, at.Y, moveTo, down, up)
	var got []string
	for _, a := range p.activated {
		got = append(got, a.Label)
	}
	if s := strings.Join(got, ", "); s != "search · 05, auth · 05" {
		t.Errorf("clicks opened %s", s)
	}
	// The first Monday isn't there, but the Tuesday under it is.
	p = dark(80, 12, year())
	p.m.Look(Half)
	p.draw()
	at = p.m.drawn.rect(image.Pt(0, 1)).Min
	p.mouse(at.X, at.Y, moveTo)
	if c, _ := p.m.Pointed(); c.Label != "Tue, Oct 14" {
		t.Errorf("it points at %q", c.Label)
	}
}

// The arrows have room without labels too.
func TestArrowsWithoutLabels(t *testing.T) {
	t.Parallel()
	for _, size := range []image.Point{{X: 10, Y: 30}, {X: 30, Y: 30}} {
		rows := make([]Row, size.Y)
		for i := range rows {
			rows[i].Values = make([]float64, size.X)
		}
		p := dark(20, 8, NewMatrix(rows...))
		p.m.Look(Filled).SetCursor(15, 5)
		p.draw()
		for _, a := range p.m.drawn.arrows(size) {
			if a.at.X < 0 || a.at.X >= p.w {
				t.Errorf("%v: %s is at %v", size, a.glyph, a.at)
			}
		}
		if d := p.m.drawn; d.body.Max.X > p.w || d.sight.X*d.cell.X > d.body.Dx() {
			t.Errorf("%v: the cells are in %v", size, d.body)
		}
	}
}

// A theme that leaves the page and the text to the terminal has colors to mix.
func TestTerminalColors(t *testing.T) {
	t.Parallel()
	for bg, fg := range map[string]string{"#101010": "#eeeeee", "#fafafa": "#202020"} {
		th := style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), ANSI: [16]color.Color{style.Blue: lipgloss.Color("#7aa2f7")},
		}, style.DepthTrue))
		if st := StylesFor(th.On(style.Background), Half); st.look() != Half {
			t.Errorf("on %s, it's drawn as %s", bg, st.look())
		}
	}
}

// What can't scroll leaves the wheel to what it's in.
func TestWheelPasses(t *testing.T) {
	t.Parallel()
	p, passed := dark(60, 12, year()), 0
	around := bloom.Box(lipgloss.NewStyle(), p.m).On(on.Scroll(func(_, _ int) tea.Cmd { passed++; return nil }))
	turn := func(b tea.MouseButton) {
		p.ui.View(around).OnMouse(tea.MouseWheelMsg{X: 10, Y: 4, Button: b})
	}
	p.draw()
	turn(tea.MouseWheelRight) // it's at the last week
	turn(tea.MouseWheelDown)  // and all days of a week are in sight
	if passed != 2 {
		t.Errorf("it passed on %d of 2 steps", passed)
	}
	turn(tea.MouseWheelLeft)
	if passed != 2 {
		t.Error("it passed on a step that it used")
	}

	// A step it doesn't use doesn't let go of the cursor.
	p = dark(80, 12, traffic())
	p.draw()
	p.key("end")
	p.mouse(20, 2, wheel(tea.MouseWheelDown, 0))
	p.w = 30
	p.draw()
	if !p.m.drawn.shows(p.m.cur) {
		t.Error("the cursor is out of sight")
	}
}

func TestSetData(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, year())
	p.draw()
	p.key("left", "up")
	was, _ := p.m.Cursor()
	// It stays on its day as the first one goes and another comes.
	p.m.SetData(days(datetime.NewDate(2025, time.October, 21), datetime.NewDate(2026, time.October, 21)))
	if got, _ := p.m.Cursor(); got.Date != was.Date {
		t.Errorf("it's on %s, want %s", got.Date, was.Date)
	}
	p.m.SetData(days(datetime.NewDate(2020, time.January, 1), datetime.NewDate(2020, time.March, 1)))
	if got := p.cursor(); got != "Sun, Mar 1" {
		t.Errorf("with its day gone, it's on %q", got)
	}
	p.m.SetCursor(9, 3)
	if p.m.cur != image.Pt(3, 6) {
		t.Errorf("past the end of a week, it's at %v", p.m.cur)
	}
	p.m.SetData(large(3, 2))
	p.m.SetCursor(9, 9)
	if got := p.cursor(); got != "row 1 · 2" {
		t.Errorf("in a matrix, it's on %q", got)
	}
	for name, d := range map[string]Data{
		"nil": nil, "no rows": NewMatrix(), "no values": NewMatrix(Row{Label: "a"}), "no days": NewDays(datetime.Range{}, nil),
		"no numbers": NewMatrix(Row{Values: []float64{math.NaN()}}),
	} {
		p.m.SetData(d)
		p.key("left", "down", "home", "end", "pgup", "pgdown", "g", "G", "enter")
		p.mouse(1, 1, moveTo, down, up)
		if got := plain(p.draw()); got != "No data" {
			t.Errorf("%s: it draws %q", name, got)
		}
	}
	p.m.SetData(year())
	if got := p.cursor(); got != "Wed, Oct 14" {
		t.Errorf("once there are days, it's on %q", got)
	}
}

// The wheel doesn't lose its place when there are new data.
func TestSetDataKeepsScroll(t *testing.T) {
	t.Parallel()
	p := dark(40, 12, year())
	p.draw()
	p.mouse(10, 4, wheel(tea.MouseWheelLeft, 0))
	was := p.m.drawn.off
	p.m.SetData(year())
	p.draw()
	if p.m.drawn.off != was {
		t.Errorf("it went from %v to %v", was, p.m.drawn.off)
	}
	p.m.SetData(nil)
	p.draw()
	p.m.SetData(year())
	p.draw()
	if p.m.drawn.off != was {
		t.Errorf("after a frame without data, it went from %v to %v", was, p.m.drawn.off)
	}
}

// It draws in any room, and never past what it says it takes.
func TestSizes(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]Data{"days": year(), "matrix": traffic(), "large": large(80, 40), "one": large(1, 1)} {
		for _, look := range Looks() {
			for _, cell := range []image.Point{{X: -1}, {X: 0, Y: 0}, {X: 1, Y: 1}, {X: 5, Y: 3}} {
				for w := 1; w < 130; w += 7 {
					for h := 1; h < 16; h++ {
						m := New(data).Look(look)
						if cell.X >= 0 {
							m.CellSize(cell.X, cell.Y)
						}
						m.Focus()
						size := m.Measure(bloom.Size{W: w, H: h})
						if size.W > w || size.H > h || size.W <= 0 || size.H <= 0 {
							t.Fatalf("%s %s %v in %d×%d takes %v", name, look, cell, w, h, size)
						}
						bloom.New().Render(w, h, m)
						if again := m.Measure(size); again != size {
							t.Fatalf("%s %s %v in %d×%d takes %v, and in that, %v", name, look, cell, w, h, size, again)
						}
						if d := m.drawn; d.w != size.W || d.h != size.H {
							t.Fatalf("%s %s %v in %d×%d takes %v, and draws %d×%d", name, look, cell, w, h, size, d.w, d.h)
						}
					}
				}
			}
		}
	}
}

func TestOwnFocus(t *testing.T) {
	t.Parallel()
	m := New(traffic())
	if _, used := m.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}); used {
		t.Error("it used a key without focus")
	}
	if _, ok := m.Pointed(); ok {
		t.Error("it points at a cell without focus")
	}
	m.Focus()
	cmd, used := m.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight})
	if !used || cmd == nil {
		t.Fatal("it didn't use a key with focus")
	}
	if msg, ok := cmd().(MoveMsg); !ok || msg.Column != 1 || msg.ID != m.ID() {
		t.Errorf("it sent %+v", msg)
	}
	m.Blur()
	if m.Focused() {
		t.Error("it's still focused")
	}
}
