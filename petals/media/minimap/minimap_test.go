// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// plainPage is a page without colors.
func plainPage(w, h int, lines ...string) *page {
	return newPage(terminals()["nocolor"], w, h, lines...)
}

// dots returns the dots of lines on a map with a dot to a column, a row for every per
// lines.
func dots(per, columns int, lines ...string) string {
	var buf bloom.Buffer
	buf.SetLines(lines...)
	var s shape
	down := (len(lines) + per - 1) / per
	s.make(shapeOf{buf: &buf, rev: buf.Rev(), per: per, across: columns, down: down, columns: columns, tab: buf.TabWidth(), method: ansi.GraphemeWidth})
	rows := make([]string, down)
	for y := range rows {
		for _, on := range s.dots[y*columns : (y+1)*columns] {
			if on {
				rows[y] += "#"
			} else {
				rows[y] += "."
			}
		}
	}
	return strings.Join(rows, "\n")
}

func TestShape(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		per   int
		lines []string
		want  string
	}{
		"indentation":  {1, []string{"ab", "  cd e"}, "##......\n..##.#.."},
		"tab":          {1, []string{"\tab", "a\tb"}, "....##..\n#...#..."},
		"wide":         {1, []string{"世界 a"}, "####.#.."},
		"accent":       {1, []string{"e\u0301 a"}, "#.#....."},
		"colors":       {1, []string{"\x1b[31mab\x1b[0m c"}, "##.#...."},
		"cut":          {1, []string{"abcdefghijkl", "       世"}, "########\n.......#"},
		"spaces":       {1, []string{"   ", ""}, "........\n........"},
		"most of them": {3, []string{"ab", "abcd", "ab"}, "##......"},
		"half of them": {2, []string{"ab", "abcd"}, "####...."},
		// Blank lines don't outvote the rest.
		"between blanks": {4, []string{"", "abc", "", ""}, "###....."},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := dots(tt.per, 8, tt.lines...); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// TestShapeGrowth checks that the rows already drawn stay as they are while lines are
// added, so that the map of a log doesn't flicker.
func TestShapeGrowth(t *testing.T) {
	t.Parallel()
	lines := code(4000)
	was := dots(40, 80, lines[:2000]...)
	if got := dots(40, 80, lines...); !strings.HasPrefix(got, was) {
		t.Error("the rows changed when lines were added")
	}
}

func TestPlan(t *testing.T) {
	t.Parallel()
	for _, lines := range []int{1, 7, 40, 41, 160, 161, 1000, 100_003} {
		for _, rows := range []int{1, 2, 10, 41} {
			for _, down := range []int{0, 2, 4} {
				for _, limit := range []int{0, 1, 3} {
					t.Run(fmt.Sprint(lines, rows, down, limit), func(t *testing.T) {
						t.Parallel()
						checkPlan(t, lines, rows, down, limit)
					})
				}
			}
		}
	}
}

func checkPlan(t *testing.T, lines, rows, down, limit int) {
	t.Helper()
	const seen = 20
	end := lines - seen
	for _, first := range []int{0, end / 3, end - 1, end} {
		if first < 0 || end <= 0 {
			continue
		}
		p := newPlan(lines, rows, down, limit, sight{first, first + seen - 1, end, true})
		if p.from < 0 || p.to > rows || p.to <= p.from {
			t.Fatalf("at %d, the part in sight is from %d to %d of %d", first, p.from, p.to, rows)
		}
		// The map starts and ends with the text.
		if from, _ := p.cell(0); first == 0 && (from != 0 || p.from != 0) {
			t.Errorf("at the start, the map starts at line %d, and the part in sight at row %d", from, p.from)
		}
		if _, to := p.cell(rows - 1); first == end && to != lines {
			t.Errorf("at the end, the map ends at line %d of %d", to, lines)
		}
		// Every line is in one cell, unless the map scrolls.
		at, _ := p.cell(0)
		for y := range rows {
			from, to := p.cell(y)
			if from != at || to < from {
				t.Fatalf("cell %d is from %d to %d, after one up to %d", y, from, to, at)
			}
			at = to
			if m := p.middle(y); m < 0 || m >= lines || (to > from && (m < from || m > to)) {
				t.Errorf("the middle of %d to %d is %d", from, to, m)
			}
		}
		// The bar can be dragged to both ends.
		if p.to-p.from < rows {
			if got := p.moved(first, -rows, end); got != 0 {
				t.Errorf("dragged to the top, the first line is %d", got)
			}
			if got := p.moved(first, rows, end); got != end {
				t.Errorf("dragged to the bottom, the first line is %d, not %d", got, end)
			}
			if got := p.moved(first, 0, end); got != first {
				t.Errorf("not dragged, the first line is %d, not %d", got, first)
			}
		}
	}
}

func TestMeasure(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		look       Look
		lines      int
		avail, out bloom.Size
	}{
		"braille":      {Braille, 1000, bloom.Size{W: 50, H: 30}, bloom.Size{W: 12, H: 30}},
		"short":        {Braille, 9, bloom.Size{W: 50, H: 30}, bloom.Size{W: 12, H: 3}},
		"half block":   {HalfBlock, 9, bloom.Size{W: 50, H: 30}, bloom.Size{W: 22, H: 5}},
		"marks":        {MarksOnly, 9, bloom.Size{W: 50, H: 30}, bloom.Size{W: 2, H: 9}},
		"narrow":       {Braille, 9, bloom.Size{W: 1, H: 30}, bloom.Size{W: 1, H: 3}},
		"without room": {Braille, 1000, bloom.Size{W: 50, H: unlimited}, bloom.Size{W: 12, H: tallest}},
		"empty":        {Braille, 0, bloom.Size{W: 50, H: 30}, bloom.Size{W: 12}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := New(&bloom.Buffer{}, text, &bloom.ViewportPos{}).Look(tt.look)
			m.buf.SetLines(numbered(tt.lines)...)
			if got := m.Measure(tt.avail); got != tt.out {
				t.Errorf("got %v, want %v", got, tt.out)
			}
		})
	}
}

// TestFollows checks that the map shows where the text is in the same frame, however
// the position changed.
func TestFollows(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(200)...)
	if got := bar(p.draw()); len(got) == 0 || got[0] != 0 {
		t.Errorf("in the first frame, the bar is at %v", got)
	}
	p.pos.Line = 95
	if got := bar(p.draw()); !slices.Equal(got, []int{5}) {
		t.Errorf("halfway, the bar is at %v", got)
	}
	was := bar(p.draw())
	if got := bar(p.draw()); !slices.Equal(got, was) {
		t.Errorf("the bar was at %v, and moved to %v without a change", was, got)
	}
}

func TestFollowsEnd(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.follow, p.pos = true, bloom.ViewportEnd
	p.draw()
	was := bar(p.draw())
	if len(was) == 0 || was[len(was)-1] != 9 {
		t.Fatalf("the bar is at %v, not at the end", was)
	}
	p.buf.Append(numbered(300)...)
	if got := bar(p.draw()); len(got) == 0 || got[len(got)-1] != 9 {
		t.Errorf("with more lines, the bar is at %v", got)
	}
}

func TestWholeTextHasNoBar(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(8)...)
	p.draw()
	if got := bar(p.draw()); len(got) > 0 {
		t.Errorf("all of the text is in sight, but there's a bar at %v", got)
	}
	p.mouse(t, 1, false, down1)
	if p.pos != (bloom.ViewportPos{}) {
		t.Errorf("a click scrolled the text to %v", p.pos)
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10)
	p.m.SetMarks(Marks{Lines: []int{0, 5}})
	p.draw()
	if got := plain(p.draw()); got != "" {
		t.Errorf("a map without text has %q", got)
	}
	if cmd := p.m.Next(p.ui.Frame()); cmd != nil {
		t.Error("there's no line to go to")
	}
}

func TestClick(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...) // 10 lines to a dot, 40 to a row
	p.draw()
	p.mouse(t, 5, false, down1)
	p.mouse(t, 5, false, up)
	// The middle of the row goes to the middle of the viewport.
	if p.pos.Line != 215 {
		t.Errorf("the text is at line %d", p.pos.Line)
	}
	if len(p.got) > 0 {
		t.Errorf("a click beside the marks sent %v", p.got)
	}
	if p.m.Focused() {
		t.Error("the click took the focus")
	}
}

func TestDrag(t *testing.T) {
	t.Parallel()
	for name, wrap := range map[string]bool{"lines": false, "wrapped": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(40, 10, code(400)...)
			p.wrap = wrap
			p.pos.Line = 100
			p.draw()
			start := bar(p.draw())[0]
			p.mouse(t, start, false, down1)
			if p.pos.Line != 100 {
				t.Fatalf("a press on the part in sight scrolled to line %d", p.pos.Line)
			}
			p.mouse(t, start+3, false, moveTo)
			if p.pos.Line <= 150 {
				t.Errorf("dragged down, the text is at line %d", p.pos.Line)
			}
			if got := bar(p.draw())[0]; got != start+3 {
				t.Errorf("the bar is at row %d, not under the pointer at %d", got, start+3)
			}
			p.mouse(t, start, false, moveTo)
			if p.pos.Line != 100 {
				t.Errorf("dragged back, the text is at line %d", p.pos.Line)
			}
			p.mouse(t, 9, false, moveTo)
			p.mouse(t, 9, false, up)
			v, _ := p.ui.Frame().Viewport(text)
			if !v.AtBottom() {
				t.Errorf("dragged to the end, the text is at %v", p.pos)
			}
			p.mouse(t, 2, false, moveTo)
			if v, _ = p.ui.Frame().Viewport(text); !v.AtBottom() {
				t.Error("the drag went on after the release")
			}
		})
	}
}

// TestDragWithoutRelease checks a drag whose release never came, as when the button
// came up outside the terminal. The next event ends it, wherever that is.
func TestDragWithoutRelease(t *testing.T) {
	t.Parallel()
	for name, msg := range map[string]tea.MouseMsg{
		"click": tea.MouseClickMsg{X: 2, Y: 8, Button: tea.MouseLeft},
		"move":  tea.MouseMotionMsg{X: 2, Y: 8},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(60, 10, numbered(400)...)
			p.pos.Line = 100
			p.draw()
			p.mouse(t, bar(p.draw())[0], false, down1)
			p.ui.View(p.layout()).OnMouse(msg)
			if p.pos.Line != 100 || p.m.drag.on {
				t.Errorf("the text scrolled to %v, and the drag goes on: %v", p.pos, p.m.drag.on)
			}
		})
	}
}

// TestLongLine checks a line that's wrapped over more rows than are in sight, with no
// lines to scroll by.
func TestLongLine(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, strings.Repeat("word ", 300))
	p.wrap = true
	p.m.Focus()
	p.draw()
	if got := bar(p.draw()); len(got) == 0 {
		t.Error("there's text out of sight, but no bar")
	}
	if _, used := p.m.HandleKey(tea.KeyPressMsg{Code: tea.KeyPgDown}, p.ui.Frame()); !used || p.pos.Row != 10 {
		t.Errorf("page down wasn't used, or went to %v", p.pos)
	}
	p.draw()
	was := p.pos
	p.mouse(t, 0, false, down1)
	p.mouse(t, 3, false, moveTo)
	p.mouse(t, 0, false, up)
	if p.pos != was {
		t.Errorf("a drag went from %v to %v", was, p.pos)
	}
}

func TestWheel(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.draw()
	wheel := func(b tea.MouseButton) {
		p.mouse(t, 3, false, func(m tea.Mouse) tea.MouseMsg { m.Button = b; return tea.MouseWheelMsg(m) })
	}
	wheel(tea.MouseWheelDown)
	if p.pos.Line == 0 {
		t.Error("the wheel didn't scroll")
	}
	wheel(tea.MouseWheelUp)
	if p.pos.Line != 0 {
		t.Errorf("the wheel didn't scroll back, the text is at line %d", p.pos.Line)
	}
	if cmd := p.m.onWheel(-1, p.ui.Frame()); cmd == nil {
		t.Error("at the start, the wheel isn't passed on")
	}
}

func TestMarks(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.SetMarks(
		Marks{Name: "found", Tone: style.Primary, Lines: []int{250, 90, 95}}, // in any order
		Marks{Name: "errors", Tone: style.Danger, Lines: []int{95, 399, 1000}},
	)
	p.draw()
	rows := strings.Split(plain(p.draw()), "\n")
	st := p.m.styles.Get()
	for y, tone := range map[int]style.Tone{2: style.Danger, 6: style.Primary, 9: style.Danger} {
		if !strings.HasSuffix(rows[y], st.Glyphs[tone]) {
			t.Errorf("row %d has no %s: %q", y, st.Glyphs[tone], rows[y])
		}
	}
	p.mouse(t, 2, true, down1)
	p.mouse(t, 2, true, up)
	want := []MarkMsg{{ID: p.m.ID(), Name: "errors", Line: 95}}
	if !slices.Equal(p.got, want) {
		t.Errorf("got %v, want %v", p.got, want)
	}
	if p.pos.Line != 90 {
		t.Errorf("the mark's line isn't in the middle, the text is at line %d", p.pos.Line)
	}
}

// TestSharedCell checks that a cell with marks of two groups is all of the last one,
// whichever of the lines is lower.
func TestSharedCell(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	cell := func(groups ...Marks) string {
		p := newPage(tm, 60, 10, numbered(20)...)
		p.m.SetMarks(groups...)
		p.draw()
		return p.draw()
	}
	found, errors := Marks{Tone: style.Primary, Lines: []int{2}}, Marks{Tone: style.Danger, Lines: []int{1}}
	both := Marks{Tone: style.Danger, Lines: []int{1, 2}}
	if got, want := cell(found, errors), cell(both); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestMarkMsg(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.OnMark(nil).SetMarks(Marks{Name: "found", Lines: []int{200}})
	p.draw()
	cmd := p.m.Next(p.ui.Frame())
	if cmd == nil {
		t.Fatal("no message")
	}
	if got, want := cmd(), (MarkMsg{ID: p.m.ID(), Name: "found", Line: 200}); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNextPrev(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.SetMarks(
		Marks{Name: "found", Lines: []int{3, 5, 200}},
		Marks{Name: "errors", Lines: []int{5, 100, 398}},
	)
	p.draw()
	run := func(step func(*bloom.Frame, ...string) tea.Cmd, n int, names ...string) (lines []int) {
		p.got = nil
		for range n {
			step(p.ui.Frame(), names...)
			p.draw()
		}
		for _, g := range p.got {
			lines = append(lines, g.Line)
		}
		return lines
	}
	if got, want := run(p.m.Next, 6), []int{3, 5, 100, 200, 398, 3}; !slices.Equal(got, want) {
		t.Errorf("next went to %v, want %v", got, want)
	}
	if got, want := run(p.m.Prev, 3), []int{398, 200, 100}; !slices.Equal(got, want) {
		t.Errorf("previous went to %v, want %v", got, want)
	}
	if got, want := run(p.m.Next, 3, "found"), []int{200, 3, 5}; !slices.Equal(got, want) {
		t.Errorf("next of one group went to %v, want %v", got, want)
	}
	// Once the text is scrolled elsewhere, it goes on from there.
	p.pos.Line = 150
	p.draw()
	if got, want := run(p.m.Next, 1), []int{200}; !slices.Equal(got, want) {
		t.Errorf("after a scroll, next went to %v, want %v", got, want)
	}
	if got := run(p.m.Next, 1, "nothing"); got != nil {
		t.Errorf("next of a group that isn't there went to %v", got)
	}
}

func TestLinesPerDot(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.LinesPerDot(1).SetMarks(Marks{Name: "end", Tone: style.Danger, Lines: []int{399}})
	p.draw()
	glyph := p.m.styles.Get().Glyphs[style.Danger]
	if s := p.draw(); strings.Contains(s, glyph) {
		t.Error("the end of the text is on the map at its start")
	}
	p.pos.Line = 390
	s := p.draw()
	if !strings.Contains(s, glyph) {
		t.Error("the map didn't scroll to the end of the text")
	}
	if got := bar(s); len(got) < 2 || got[len(got)-1] != 9 {
		t.Errorf("the bar is at %v", got)
	}
}

func TestResize(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 20, numbered(400)...)
	p.pos.Line = 380
	p.draw()
	p.draw()
	p.h = 8
	first := bar(p.draw())
	if got := bar(p.draw()); !slices.Equal(first, got) {
		t.Errorf("after a resize the bar is at %v, and then at %v", first, got)
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.SetMarks(Marks{Lines: []int{200}})
	p.draw()
	press := func(k tea.Key) bool {
		_, used := p.m.HandleKey(tea.KeyPressMsg(k), p.ui.Frame())
		p.draw()
		return used
	}
	if press(tea.Key{Code: tea.KeyDown}) {
		t.Error("the map used a key without focus")
	}
	p.m.Focus()
	for _, tt := range []struct {
		key  tea.Key
		line int
	}{
		{tea.Key{Code: tea.KeyDown}, 40},
		{tea.Key{Code: tea.KeyUp}, 0},
		{tea.Key{Code: tea.KeyPgDown}, 10},
		{tea.Key{Code: tea.KeyPgUp}, 0},
		{tea.Key{Code: tea.KeyEnd}, 390},
		{tea.Key{Code: tea.KeyHome}, 0},
		{tea.Key{Code: 'n', Text: "n"}, 195},
	} {
		if !press(tt.key) {
			t.Errorf("%s wasn't used", tt.key)
		}
		if v, _ := p.ui.Frame().Viewport(text); seen(v).first != tt.line {
			t.Errorf("after %s, the text is at %v, not at line %d", tt.key, p.pos, tt.line)
		}
	}
	if press(tea.Key{Code: 'x', Text: "x"}) {
		t.Error("the map used a key it has no binding for")
	}
	p.m.Blur()
	if p.m.Focused() {
		t.Error("the map kept the focus")
	}
}

func TestFocusFrom(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.SetID("map").FocusFrom(&p.focus)
	p.draw()
	p.mouse(t, 5, false, down1)
	if !p.focus.Is("map") || !p.m.Focused() {
		t.Error("the click didn't focus the map")
	}
	p.pos = bloom.ViewportPos{}
	p.draw()
	p.ui.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if p.pos.Line == 0 {
		t.Error("the key didn't reach the map")
	}
	p.m.Blur()
	if p.focus.Is("map") {
		t.Error("the map kept the focus")
	}
}

func TestLegend(t *testing.T) {
	t.Parallel()
	p := plainPage(60, 10, numbered(400)...)
	p.m.SetMarks(
		Marks{Tone: style.Primary, Lines: every(400, 4)},
		Marks{Tone: style.Warning},
		Marks{Tone: style.Danger, Glyph: "E", Lines: []int{1, 2}},
	)
	glyph := p.m.styles.Get().Glyphs[style.Primary]
	for w, want := range map[int]string{20: " " + glyph + "100 E2", 9: " " + glyph + "100 E2", 8: " E2", 4: " E2", 2: ""} {
		if got := plain(p.ui.Render(w, 1, p.m.Legend())); got != want {
			t.Errorf("in %d columns: got %q, want %q", w, got, want)
		}
	}
}

func TestLookString(t *testing.T) {
	t.Parallel()
	var got []string
	for _, l := range append(Looks(), 9) {
		got = append(got, l.String())
	}
	if want := []string{"braille", "half-block", "marks", "look(9)"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
