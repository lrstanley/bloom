// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control/datetime"
	tea "charm.land/bubbletea/v2"
)

func TestDays(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		task Task
		want datetime.Range
	}{
		"both ends":      {Task{Start: day(3, 1), End: day(3, 4)}, datetime.Range{From: day(3, 1), To: day(3, 4)}},
		"no end":         {Task{Start: day(3, 1)}, datetime.Range{From: day(3, 1), To: day(3, 1)}},
		"ends too early": {Task{Start: day(3, 5), End: day(3, 1)}, datetime.Range{From: day(3, 5), To: day(3, 5)}},
		"milestone":      {Task{Start: day(3, 1), End: day(3, 9), Milestone: true}, datetime.Range{From: day(3, 1), To: day(3, 1)}},
		"not planned":    {Task{End: day(3, 9)}, datetime.Range{}},
	}
	for name, tt := range tests {
		if got := tt.task.Days(); got != tt.want {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestScale(t *testing.T) {
	t.Parallel()
	for _, s := range Scales() {
		last := math.MinInt
		for d := -1000; d < 1000; d++ {
			c := s.column(d)
			if c < last {
				t.Fatalf("%v: day %d is before the one before it", s, d)
			}
			last = c
			if got := s.column(s.day(c)); got != c {
				t.Fatalf("%v: column %d is day %d, which is at column %d", s, c, s.day(c), got)
			}
		}
	}
	for _, d := range []datetime.Date{day(3, 1), {Year: 1, Month: 1, Day: 1}, {Year: 1969, Month: 12, Day: 31}, {Year: 9999, Month: 12, Day: 31}} {
		if got := dateOf(dayOf(d)); got != d {
			t.Errorf("%v became %v", d, got)
		}
	}
}

func TestTicks(t *testing.T) {
	t.Parallel()
	text := func(ts []tick) string {
		var out []string
		for _, x := range ts {
			out = append(out, x.label)
		}
		return strings.Join(out, " ")
	}
	from := dayOf(day(3, 26))
	tests := []struct {
		scale          Scale
		start          time.Weekday
		periods, ticks string
	}{
		{Day, time.Monday, "March 2026 April", "26 27 28 29 30 31 1 2 3 4"},
		{Week, time.Monday, "April 2026", "23 30 6 13 20"},
		{Week, time.Sunday, "April 2026", "22 29 5 12 19"},
		{Month, time.Monday, "2026", "Mar Apr May Jun"},
	}
	for _, tt := range tests {
		off := tt.scale.column(from)
		if got := text(tt.scale.periods(off, 30)); got != tt.periods {
			t.Errorf("%v: periods %q, want %q", tt.scale, got, tt.periods)
		}
		if got := text(tt.scale.ticks(off, 30, tt.start)); got != tt.ticks {
			t.Errorf("%v from %v: ticks %q, want %q", tt.scale, tt.start, got, tt.ticks)
		}
	}
}

func TestBadTasks(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := bare(80, 20,
			Task{Text: "nan", Start: day(3, 1), End: day(3, 9), Progress: math.NaN()},
			Task{Text: "over\x1b[31m\n", Start: day(3, 1), End: day(3, 9), Progress: 7, After: []string{"nope", "nan", "twice"}},
			Task{Text: "twice", Start: day(3, 1), After: []string{"twice"}},
			Task{Text: "twice", Group: "\x1b[2J", Start: datetime.Date{Year: 1, Month: 1, Day: 1}},
			Task{}, Task{Text: "late", Start: datetime.Date{Year: 9999, Month: 1, Day: 1}},
		)
		p.m.Look(look)
		p.draw()
		p.key("down", "down", "down", "down", "down", "right", "-", "+", "+", "shift+left", "alt+right", "t", "<", ">")
		if got := plain(p.draw()); strings.Contains(got, "NaN") || strings.Contains(got, "\x1b") {
			t.Errorf("%v:\n%s", look, got)
		}
	}
}

func TestCursor(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, grouped()...)
	p.draw()
	p.key("down", "down", "down", "enter", "up")
	if want := []string{"Billing API", "Rate limiter", "Schema migration", "Rate limiter"}; !slices.Equal(p.moved, want) {
		t.Errorf("moved to %v, want %v", p.moved, want)
	}
	if want := []string{"Schema migration"}; !slices.Equal(p.activated, want) {
		t.Errorf("opened %v, want %v", p.activated, want)
	}
	if !p.m.SetCursor("load") || p.cursor() != "Load test" || p.m.SetCursor("nope") {
		t.Errorf("SetCursor: the cursor is on %s", p.cursor())
	}
	if len(p.moved) != 4 {
		t.Error("SetCursor told the program")
	}

	// It stays with its task, whatever the look and the order.
	p.m.Look(Compact)
	tasks := grouped()
	slices.Reverse(tasks)
	p.m.SetTasks(tasks...)
	p.draw()
	if p.cursor() != "Load test" {
		t.Errorf("the cursor went to %s", p.cursor())
	}
	p.m.SetTasks(tasks[2:]...)
	if p.cursor() != "Schema migration" { // the task is gone, so it's on another in the same row
		t.Errorf("the cursor went to %s", p.cursor())
	}
	p.m.SetTasks()
	p.draw()
	if p.cursor() != "none" {
		t.Errorf("without tasks, it's on %s", p.cursor())
	}
	p.key("left", "right", "enter", "shift+left", "down")
	p.m.SetTasks(roadmap()...)
	p.draw()
	if p.cursor() != "Auth rewrite" {
		t.Errorf("with tasks again, it's on %s", p.cursor())
	}
}

func TestCompact(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, grouped()...)
	p.m.Look(Compact)
	p.draw()
	p.key("right", "right")
	if p.cursor() != "Rate limiter" {
		t.Fatalf("right went to %s", p.cursor())
	}
	off := p.m.paint.off
	p.key("right")
	if p.cursor() != "Rate limiter" || p.m.paint.off <= off {
		t.Error("right didn't scroll after the last task of the row")
	}
	// Down goes to the nearest in time.
	p.key("down")
	if p.cursor() != "Schema migration" {
		t.Errorf("down went to %s", p.cursor())
	}
	p.key("down")
	x, y := p.at("beta", 0)
	p.mouse(x, y, press, release)
	if p.cursor() != "Beta launch" {
		t.Errorf("a click went to %s", p.cursor())
	}
	// Tasks at the same time are below each other, and others beside each other.
	line := func(k string) int { return p.m.tasks[p.m.index[k]].line }
	if line("auth") != line("billing") || line("limiter") != line("billing")+1 {
		t.Errorf("the lines are %d, %d and %d", line("auth"), line("billing"), line("limiter"))
	}
}

func TestClicks(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.draw()
	x, y := p.find(t, "Docs & examples")
	p.mouse(x, y, press, release)
	if p.cursor() != "Docs & examples" || len(p.activated) != 0 {
		t.Fatalf("a click on the name: on %s, opened %v", p.cursor(), p.activated)
	}
	x, y = p.at("limiter", 5)
	p.mouse(x, y, press, release)
	if p.cursor() != "Rate limiter" || len(p.activated) != 0 {
		t.Fatalf("a click on the bar: on %s, opened %v", p.cursor(), p.activated)
	}
	p.mouse(x, y, press, release)
	if !slices.Equal(p.activated, []string{"Rate limiter"}) {
		t.Errorf("a double click opened %v", p.activated)
	}
	if len(p.rescheduled) != 0 {
		t.Error("the clicks moved a task")
	}
	if want := []string{"Docs & examples", "Rate limiter"}; !slices.Equal(p.moved, want) {
		t.Errorf("moved to %v, want %v", p.moved, want)
	}
}

func TestArrowsBringTasksIntoSight(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.m.SetScale(Day)
	p.draw()
	_, y := p.find(t, "General availability")
	p.mouse(p.w-2, y, press, release)
	if from, _ := p.m.paint.bar(&p.m.tasks[p.m.sel]); p.cursor() != "General availability" || from < 0 || from >= p.m.paint.w {
		t.Errorf("on %s, at %d of %d", p.cursor(), from, p.m.paint.w)
	}
	p.key("home")
	if from, to := p.m.paint.bar(&p.m.tasks[p.m.sel]); to <= 0 || from >= p.m.paint.w {
		t.Errorf("home left the task out of sight, from %d to %d", from, to)
	}
}

func TestKeysMove(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.draw()
	p.key("down", "shift+right", "L", "H")
	if got := p.dates(t, "billing"); got != "03-28 04-17" {
		t.Errorf("moved to %s", got)
	}
	p.key("alt+right", "alt+right", "alt+left")
	if got := p.dates(t, "billing"); got != "03-28 04-18" {
		t.Errorf("resized to %s", got)
	}
	if len(p.rescheduled) != 6 {
		t.Fatalf("told %d times, want 6", len(p.rescheduled))
	}
	last := p.rescheduled[5]
	if last.Key != "billing" || last.End != day(4, 18) || last.Was != (datetime.Range{From: day(3, 28), To: day(4, 19)}) {
		t.Errorf("the last is %+v", last)
	}

	// Some have no length, or stay where they are.
	p = bare(108, 20, Task{Text: "point", Start: day(4, 1), Milestone: true}, Task{Text: "short", Start: day(4, 1)},
		Task{Text: "locked", Start: day(4, 1), Locked: true}, Task{Text: "not planned"})
	p.draw()
	p.key("alt+right", "down", "alt+left", "down", "shift+right", "down", "shift+right")
	if len(p.rescheduled) != 0 {
		t.Errorf("got %+v", p.rescheduled)
	}
	p.m.Movable(false).SetCursor("short")
	p.key("shift+right")
	if len(p.rescheduled) != 0 {
		t.Error("it moved without Movable")
	}
}

func TestDrag(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, scale := range []Scale{Day, Week} {
			cells, _ := scale.ratio()
			tests := []struct {
				name  string
				n, by int
				want  string
			}{
				{name: "body", n: 5 * cells, by: 3, want: "03-30 04-19"},
				{name: "back", n: 5 * cells, by: -2, want: "03-25 04-14"},
				{name: "start", n: 0, by: 4, want: "03-31 04-16"},
				{name: "end", n: -1, by: -4, want: "03-27 04-12"},
				{name: "start past the end", n: 0, by: 30, want: "04-16 04-16"},
			}
			for _, tt := range tests {
				p := bare(170, 40, roadmap()...)
				p.m.Look(look).SetScale(scale)
				x, y := p.at("billing", tt.n)
				if p.left()+p.m.paint.w-2 <= x+tt.by*cells {
					continue // time would go on at the edge
				}
				p.drag(x, y, x+tt.by*cells)
				if got := p.dates(t, "billing"); got != tt.want {
					t.Errorf("%v, %v, %s: got %s, want %s", look, scale, tt.name, got, tt.want)
				}
				if len(p.rescheduled) != 1 || p.cursor() != "Billing API" {
					t.Errorf("%v, %v, %s: told %d times, and the cursor is on %s", look, scale, tt.name, len(p.rescheduled), p.cursor())
				}
			}
		}
	}
}

func TestDragShortBar(t *testing.T) {
	t.Parallel()
	task := Task{Text: "a", Start: day(3, 20)}
	for name, tt := range map[string]struct {
		n, by int
		want  string
	}{
		"it":        {0, 3, "03-23 03-23"},
		"its end":   {1, 3, "03-20 03-23"},
		"its start": {-1, -3, "03-17 03-20"},
	} {
		p := bare(80, 10, task, Task{Text: "b", Start: day(3, 1), End: day(4, 1)})
		p.draw()
		from, _ := p.m.paint.bar(&p.m.tasks[0])
		x := p.left() + from + tt.n
		p.drag(x, p.top(), x+tt.by)
		if got := p.dates(t, "a"); got != tt.want {
			t.Errorf("%s: got %s, want %s", name, got, tt.want)
		}
	}
}

func TestDragEnds(t *testing.T) {
	t.Parallel()
	start := func() (*page, int, int) {
		p := bare(108, 20, roadmap()...)
		x, y := p.at("billing", 5)
		p.mouse(x, y, press)
		p.mouse(x+4, y, haul)
		if !p.m.Dragging() || p.dates(t, "billing") != "03-31 04-20" {
			t.Fatalf("dragging is %v, at %s", p.m.Dragging(), p.dates(t, "billing"))
		}
		return p, x, y
	}

	p, x, y := start()
	p.key("esc")
	p.mouse(x+9, y, haul, release)
	if got := p.dates(t, "billing"); got != "03-27 04-16" || len(p.rescheduled) != 0 || p.m.Dragging() {
		t.Errorf("after esc, it's at %s", got)
	}

	for name, cut := range map[string]func(p *page, x, y int){
		"blur":         func(p *page, _, _ int) { p.ui.Update(tea.BlurMsg{}) },
		"lost release": func(p *page, x, y int) { p.mouse(x+9, y, moveTo) },
		"other press":  func(p *page, x, y int) { p.mouse(x+9, y, press) },
	} {
		p, x, y = start()
		cut(p, x, y)
		p.mouse(x+9, y, release)
		if got := p.dates(t, "billing"); got != "03-27 04-16" || len(p.rescheduled) != 0 || p.m.Dragging() {
			t.Errorf("%s: it's at %s", name, got)
		}
	}

	p, x, y = start()
	last := p.m.last
	p.mouse(x+40, y, haul)
	p.mouse(x, y, haul, release)
	if p.m.last != last {
		t.Error("the chart kept the room for where a drag had been")
	}
	if len(p.rescheduled) != 0 {
		t.Error("a drag back to where it was told the program")
	}

	// New tasks don't end a drag, unless the one that's dragged is gone.
	p, _, _ = start()
	tasks := roadmap()
	slices.Reverse(tasks)
	p.m.SetTasks(tasks...)
	p.draw()
	if got := p.dates(t, "billing"); !p.m.Dragging() || got != "03-31 04-20" {
		t.Errorf("with new tasks, it's at %s", got)
	}
	p, x, y = start()
	p.m.SetTasks(roadmap()[3:]...)
	p.mouse(x, y, haul, release)
	if p.m.Dragging() || len(p.rescheduled) != 0 {
		t.Error("the drag went on without its task")
	}
}

func TestDragAtTheEdge(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.m.SetScale(Day)
	x, y := p.at("billing", 6)
	off := p.m.paint.off
	p.mouse(x, y, press)
	for range 20 {
		p.mouse(p.w-1, y, haul)
	}
	p.mouse(p.w-1, y, release)
	if p.m.paint.off < off+20*edgeStep {
		t.Errorf("time went from %d to %d", off, p.m.paint.off)
	}
	if got := p.m.Tasks()[1].Start; !got.After(day(4, 20)) {
		t.Errorf("it starts on %v", got)
	}
}

func TestPan(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.draw()
	pans := map[string]func(){
		"drag on the chart": func() { x, y := p.at("auth", 40); p.drag(x, y, x-8) },
		"drag on the axis":  func() { p.drag(70, 0, 62) },
		"wheel":             func() { p.mouse(70, 5, wheel(tea.MouseWheelRight, 0), wheel(tea.MouseWheelDown, tea.ModShift)) },
		"wheel on the axis": func() { p.mouse(70, 1, wheel(tea.MouseWheelDown, 0), wheel(tea.MouseWheelRight, 0)) },
		"keys":              func() { p.key("right", "l") },
	}
	for name, pan := range pans {
		p.m.ShowDate(day(4, 1))
		p.draw()
		off := p.m.paint.off
		pan()
		if p.m.paint.off != off+8 {
			t.Errorf("%s: went by %d, want 8", name, p.m.paint.off-off)
		}
	}
	if len(p.rescheduled) != 0 {
		t.Errorf("a task moved: %+v", p.rescheduled)
	}

	// There's an end to it.
	for range 100 {
		p.key(">")
	}
	if last := p.m.scale.column(p.m.last) - p.m.paint.off; last < 0 || last > p.m.paint.w {
		t.Errorf("the last task is at %d", last)
	}
	p.key("t")
	if x := p.m.paint.todayAt(); x != p.m.paint.w/2 {
		t.Errorf("today is at %d of %d", x, p.m.paint.w)
	}
}

func TestWheelScrollsRows(t *testing.T) {
	t.Parallel()
	p := bare(108, 8, roadmap()...)
	p.draw()
	off := p.m.paint.off
	p.mouse(70, 4, wheel(tea.MouseWheelDown, 0))
	v, _ := p.ui.Frame().List(p.m.ListID())
	if v.First == 0 || p.m.paint.off != off || p.cursor() != "Auth rewrite" {
		t.Errorf("the first row is %d, and the cursor on %s", v.First, p.cursor())
	}
}

func TestZoom(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.draw()
	p.key("down")
	before, _ := p.m.paint.bar(&p.m.tasks[1])
	p.key("+", "+")
	if after, _ := p.m.paint.bar(&p.m.tasks[1]); p.m.Scale() != Day || after != before {
		t.Errorf("zoomed to %v, and the task is at %d rather than %d", p.m.Scale(), after, before)
	}
	p.key("-", "_", "-")
	if p.m.Scale() != Month {
		t.Errorf("zoomed to %v", p.m.Scale())
	}
	x, y := p.find(t, "week")
	p.mouse(x, y, press, release)
	p.mouse(70, 5, wheel(tea.MouseWheelUp, tea.ModCtrl))
	if want := []Scale{Day, Week, Month, Week, Day}; !slices.Equal(p.scaled, want) {
		t.Errorf("told %v, want %v", p.scaled, want)
	}

	// Setting it tells no one, and the middle stays.
	p.m.ShowDate(day(4, 10))
	p.draw()
	p.m.SetScale(Month)
	p.draw()
	if got := p.m.scale.column(dayOf(day(4, 10))) - p.m.paint.off; got != p.m.paint.w/2 || len(p.scaled) != 5 {
		t.Errorf("the middle went to %d of %d", got, p.m.paint.w)
	}
}

func TestLate(t *testing.T) {
	t.Parallel()
	m := New(late()...)
	var got []string
	for _, l := range m.links {
		if m.late(l) {
			got = append(got, m.tasks[l.to].Key)
		}
	}
	if want := []string{"before", "during"}; !slices.Equal(got, want) {
		t.Errorf("late are %v, want %v", got, want)
	}
}

func TestOwnFocus(t *testing.T) {
	t.Parallel()
	m := New(roadmap()...)
	ui := bloom.New()
	ui.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	ui.View(m)
	if _, used := m.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}, ui.Frame()); used || m.Focused() {
		t.Error("it used a key without focus")
	}
	for _, ev := range []tea.MouseMsg{
		tea.MouseClickMsg{X: 50, Y: 6, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 50, Y: 6, Button: tea.MouseLeft},
	} {
		ui.View(m).OnMouse(ev)
	}
	if _, used := m.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}, ui.Frame()); !used || !m.Focused() {
		t.Error("a click didn't focus it")
	}
}

func TestMessages(t *testing.T) {
	t.Parallel()
	m := New(roadmap()...).Movable(true).SetID("plan")
	m.Focus()
	ui := bloom.New()
	ui.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	ui.View(m)
	send := func(k tea.KeyPressMsg) tea.Msg {
		cmd, _ := m.HandleKey(k, ui.Frame())
		if cmd == nil {
			return nil
		}
		return cmd()
	}
	if e, ok := send(tea.KeyPressMsg{Code: tea.KeyDown}).(MoveMsg); !ok || e.ID != "plan" || e.Key != "billing" {
		t.Errorf("down sent %+v", e)
	}
	if e, ok := send(tea.KeyPressMsg{Code: tea.KeyEnter}).(ActivateMsg); !ok || e.Key != "billing" {
		t.Errorf("enter sent %+v", e)
	}
	if e, ok := send(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}).(RescheduleMsg); !ok || e.Start != day(3, 28) {
		t.Errorf("shift+right sent %+v", e)
	}
	if e, ok := send(tea.KeyPressMsg{Code: '-', Text: "-"}).(ScaleMsg); !ok || e.Scale != Month {
		t.Errorf("- sent %+v", e)
	}
}

// TestNatural checks that a chart without a limit to its room takes what it needs.
func TestNatural(t *testing.T) {
	t.Parallel()
	m := New(roadmap()...)
	rects := bloom.Solve(unlimited, unlimited, bloom.Column(bloom.Auto(m).ID("plan")))
	if r, ok := rects.Rect("plan"); !ok || r.Dy() != 12 {
		t.Errorf("it's %v", r)
	}
	if d, w, over := m.fit(bloom.Size{W: unlimited, H: unlimited}); over || w != d.side()+m.last-m.first+5 {
		t.Errorf("it needs %d cells", w)
	}
}

func TestSizes(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := bare(1, 1, grouped()...)
		p.m.Look(look)
		for p.w = 1; p.w < 60; p.w++ {
			for p.h = 1; p.h < 16; p.h++ {
				if got := strings.Count(p.draw(), "\n") + 1; got > p.h {
					t.Fatalf("%v: %d lines in %dx%d", look, got, p.w, p.h)
				}
			}
		}
	}
}

// TestLateUnderCursor checks that the line to a task that starts too early says so under the cursor too,
// and that its arrow is in sight on the line of a group.
func TestLateUnderCursor(t *testing.T) {
	t.Parallel()
	p := bare(108, 20,
		Task{Text: "first", Group: "a", Start: day(time.March, 20), End: day(time.March, 28)},
		Task{Text: "second", Group: "b", Start: day(time.March, 10), End: day(time.April, 9), After: []string{"first"}},
	)
	p.m.SetCursor("second")
	if got := plain(p.draw()); !strings.Contains(got, "━▾━") {
		t.Errorf("there's no arrow:\n%s", got)
	}
	lines := p.m.through[0]
	if len(lines) != 1 || !p.m.late(p.m.links[lines[0]]) {
		t.Fatal("the line isn't late")
	}
	clear(p.m.paint.joints)
	p.m.paint.trace(p.m.tasks[0].line)
	_, x := p.m.paint.bar(&p.m.tasks[0])
	if got := p.m.paint.joints[x].rank; got != linkLate {
		t.Errorf("the line is drawn as %d, want %d", got, linkLate)
	}
}

// TestBaseline checks how far tasks are from their baselines, and that there's room for both.
func TestBaseline(t *testing.T) {
	t.Parallel()
	on := func(from, to int) datetime.Range { return datetime.Range{From: day(4, from), To: day(4, to)} }
	tests := map[string]struct {
		task       Task
		slip       int
		from, last int // the days in April that it reaches
	}{
		"none":         {Task{Start: day(4, 5), End: day(4, 9)}, 0, 5, 9},
		"same":         {Task{Start: day(4, 5), End: day(4, 9), Baseline: on(5, 9)}, 0, 5, 9},
		"later":        {Task{Start: day(4, 5), End: day(4, 9), Baseline: on(2, 6)}, 3, 2, 9},
		"earlier":      {Task{Start: day(4, 5), End: day(4, 9), Baseline: on(10, 14)}, -5, 5, 14},
		"longer":       {Task{Start: day(4, 5), End: day(4, 9), Baseline: on(5, 6)}, 3, 5, 9},
		"without end":  {Task{Start: day(4, 5), Baseline: datetime.Range{From: day(4, 3)}}, 2, 3, 5},
		"turned round": {Task{Start: day(4, 5), Baseline: on(3, 1)}, 2, 3, 5},
		"milestone":    {Task{Start: day(4, 5), Milestone: true, Baseline: on(3, 9)}, 2, 3, 5},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := New(tt.task)
			e := &m.tasks[0]
			if got := e.slip(); got != tt.slip {
				t.Errorf("it's %d days late, want %d", got, tt.slip)
			}
			if from, to := e.reach(); from != dayOf(day(4, tt.from)) || to != dayOf(day(4, tt.last))+1 {
				t.Errorf("it reaches %v to %v", dateOf(from), dateOf(to-1))
			}
			if m.first != dayOf(day(4, tt.from)) || m.last != dayOf(day(4, tt.last))+1 {
				t.Error("the chart has no room for it")
			}
		})
	}

	// A task that isn't planned has none, and a move keeps it.
	m := New(Task{Baseline: on(1, 2)})
	if e := &m.tasks[0]; e.was != e.due || m.first != m.last {
		t.Error("a task without a start has a baseline")
	}
	p := bare(100, 12, Task{Text: "a", Start: day(4, 5), End: day(4, 9), Baseline: on(5, 9)})
	p.m.Movable(true)
	p.draw()
	p.key("shift+right", "shift+right")
	if got := p.draw(); !strings.Contains(plain(got), "2d late") || p.m.Tasks()[0].Baseline != on(5, 9) {
		t.Errorf("after a move:\n%s", plain(got))
	}

	// In one row, a task isn't on the baseline of another.
	m = New(
		Task{Text: "a", Group: "g", Start: day(4, 1), End: day(4, 4), Baseline: on(1, 8)},
		Task{Text: "b", Group: "g", Start: day(4, 6), End: day(4, 9)},
	).Look(Compact)
	m.arrange()
	if m.tasks[0].line == m.tasks[1].line {
		t.Error("b is on the baseline of a")
	}
}

// TestDragFirst checks that the first task follows the pointer, though the chart starts with it.
func TestDragFirst(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.m.Movable(true)
	x, y := p.at("auth", 5)
	p.drag(x, y, x-5)
	if got := p.dates(t, "auth"); got != "02-26 03-18" {
		t.Errorf("five cells to the left, it's %s", got)
	}
}

// TestZoomDrag checks that a task goes on from where it is if the scale changes during a drag.
func TestZoomDrag(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.m.Movable(true)
	x, y := p.at("billing", 5)
	p.mouse(x, y, press)
	p.mouse(x+1, y, haul)
	p.key("-")
	p.mouse(x+1, y, haul)
	before := p.m.tasks[p.m.index["billing"]].from
	p.mouse(x+2, y, haul)
	if got := p.m.tasks[p.m.index["billing"]].from - before; got != 3 {
		t.Errorf("a cell took it %d days on, want 3", got)
	}
	if got := p.m.Tasks()[1].Start; got != day(3, 27) {
		t.Errorf("during the drag, it starts on %v", got)
	}
	p.mouse(x+2, y, release)
	if len(p.rescheduled) != 1 || p.rescheduled[0].Start.Year != 2026 {
		t.Errorf("got %+v", p.rescheduled)
	}
}

// TestDragFewer checks that a drag goes on with its task when the row it was in is gone.
func TestDragFewer(t *testing.T) {
	t.Parallel()
	p := bare(108, 20, roadmap()...)
	p.m.Movable(true)
	x, y := p.at("schema", 2)
	p.mouse(x, y, press)
	p.mouse(x+3, y, haul)
	all := roadmap()
	p.m.SetTasks(all[2], all[7]) // the chart is as wide, and so are the names
	p.mouse(x+4, y, haul)
	if !p.m.Dragging() || len(p.rescheduled) != 0 {
		t.Fatalf("the drag ended: %+v", p.rescheduled)
	}
	p.mouse(x+4, y, release)
	if got := p.dates(t, "schema"); got != "03-13 04-04" || len(p.rescheduled) != 1 {
		t.Errorf("it's at %s, and the program got %+v", got, p.rescheduled)
	}
}
