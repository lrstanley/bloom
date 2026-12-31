// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"errors"
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// stillTasks returns the styles of look without color, and with bars that jump
// to each value.
func stillTasks(look TasksLook) TasksStyles {
	st := TasksStylesFor(noColor(), look)
	st.Bar.Frequency, st.OverallBar.Frequency = 0, 0
	return st
}

// rowOf returns the row of out that has name in it.
func rowOf(t *testing.T, out, name string) string {
	t.Helper()
	for l := range strings.Lines(out) {
		if strings.Contains(l, name) {
			return strings.TrimRight(l, "\n")
		}
	}
	t.Fatalf("no row with %q in:\n%s", name, out)
	return ""
}

// A task waits, runs, and ends. Once it has ended, late reports do nothing until
// it's started again.
func TestTasksStates(t *testing.T) {
	t.Parallel()

	ts, tick := clockedTasks(Task{Name: "a", Total: 10}, Task{Key: "k", Name: "b", Total: 10})
	want := func(k string, st TaskState, value float64, all TaskState) {
		t.Helper()
		in, ok := ts.Task(k)
		if !ok || in.State != st || in.Value != value {
			t.Errorf("%s: %v %v (%v), want %v %v", k, in.State, in.Value, ok, st, value)
		}
		if got := ts.Status(); got != all {
			t.Errorf("status %v, want %v", got, all)
		}
	}
	want("a", TaskWaiting, 0, TaskWaiting)
	ts.Add("a", 4) // starts it
	want("a", TaskRunning, 4, TaskRunning)
	tick(2 * time.Second)
	ts.To("a", 10)
	want("a", TaskRunning, 10, TaskRunning) // full, but not done until it says so
	ts.Done("a")
	want("a", TaskDone, 10, TaskRunning) // k waits
	ts.To("a", 1)
	ts.SetTotal("a", 5)
	want("a", TaskDone, 10, TaskRunning)

	ts.Start("k")
	ts.To("k", 3)
	tick(time.Second)
	ts.Fail("k", errors.New("boom"))
	want("k", TaskFailed, 3, TaskFailed)
	ts.Add("k", 3)
	ts.Done("k")
	want("k", TaskFailed, 3, TaskFailed)
	if in, _ := ts.Task("k"); in.Err != "boom" || in.Elapsed != time.Second {
		t.Errorf("failed with %q in %v", in.Err, in.Elapsed)
	}

	ts.Start("k")
	want("k", TaskRunning, 0, TaskRunning)
	if in, _ := ts.Task("k"); in.Err != "" {
		t.Errorf("runs again with %q", in.Err)
	}
	ts.Done("k")
	want("k", TaskDone, 10, TaskDone)
	if got := ts.Overall(); got.Elapsed != 3*time.Second || got.Value != 20 || got.Total != 20 {
		t.Errorf("overall %+v", got)
	}

	ts.Reset()
	want("a", TaskWaiting, 0, TaskWaiting)
	if _, ok := ts.Task("none"); ok || ts.Start("none") != nil || ts.Add("none", 1) != nil || ts.Done("none") != nil ||
		ts.Fail("none", nil) != nil || ts.SetTotal("none", 1) != nil || ts.Count(9) != 0 {
		t.Error("there is a task that isn't there")
	}
}

// All tasks together are the sum of their amounts. Until every task that isn't
// done has a total, there's none. If none has one, the tasks are counted.
func TestTasksOverall(t *testing.T) {
	t.Parallel()

	ts, tick := clockedTasks(Task{Name: "a", Total: 30}, Task{Name: "b"})
	overall := func(value, total float64) {
		t.Helper()
		if got := ts.Overall(); got.Value != value || got.Total != total {
			t.Errorf("%v of %v, want %v of %v", got.Value, got.Total, value, total)
		}
	}
	ts.Start("a")
	ts.Start("b")
	for range 5 {
		tick(time.Second)
		ts.Add("a", 2)
		ts.Add("b", 1)
	}
	overall(15, 0)
	if got := ts.Overall(); math.Abs(got.Rate-3) > 0.3 || got.ETA != 0 {
		t.Errorf("rate %v, eta %v", got.Rate, got.ETA)
	}
	ts.SetTotal("b", 15)
	overall(15, 45)
	if got := ts.Overall(); got.ETA < 9*time.Second || got.ETA > 12*time.Second {
		t.Errorf("eta %v", got.ETA)
	}
	ts.SetTotal("b", 0)
	ts.Done("b")
	overall(15, 35) // b did 5, and that was all
	ts.Fail("b", nil)
	overall(15, 0) // there's more of b to do, but not known how much

	ts.SetTasks(Task{Name: "x"}, Task{Name: "y"}, Task{Name: "z"})
	ts.Unit(Bytes).Columns(ColumnSize)
	ts.Add("x", 900)
	ts.Done("x")
	ts.Start("y")
	overall(1, 3)
	if got := rowOf(t, plain(ts.Styles(stillTasks(TasksBlock)), 40, 6), "total"); !strings.HasSuffix(got, "1/3") {
		t.Errorf("counted as %q", got)
	}
}

// Tasks given again keep how they're going, by their keys.
func TestTasksSet(t *testing.T) {
	t.Parallel()

	ts, _ := clockedTasks(Task{Name: "a", Total: 10}, Task{Name: "b", Total: 10})
	ts.To("b", 5)
	ts.SetTasks(Task{Name: "b", Note: "more", Total: 20}, Task{Name: "c", Total: 10}, Task{Name: "c"})
	ts.Append(Task{Name: "b"}, Task{Name: "d", Total: 10})
	in, _ := ts.Task("b")
	if in.Value != 5 || in.State != TaskRunning || in.Note != "more" || in.Total != 20 {
		t.Errorf("b is %+v", in)
	}
	if _, ok := ts.Task("a"); ok || len(ts.tasks) != 3 {
		t.Errorf("%d tasks, a among them: %v", len(ts.tasks), ok)
	}
	if got := ts.Overall(); got.Value != 5 || got.Total != 40 {
		t.Errorf("%v of %v", got.Value, got.Total)
	}
}

// Where there's too little room, the columns at the end are dropped first, then
// names are cut, and then the bar goes. The percent stays.
func TestTasksNarrow(t *testing.T) {
	t.Parallel()

	ts := pull(stillTasks(TasksBlock))
	ts.SetTotal("index", 2e6)
	for _, tc := range []struct {
		w    int
		want []string
		not  []string
	}{
		{90, []string{"build  linux/amd64", "█", "71%", "MB/s", "eta 2s", "32 MB/45 MB"}, nil},
		{70, []string{"build  linux/amd64", "█", "71%", "MB/s", "eta 2s"}, []string{"45 MB"}},
		{56, []string{"build  linux/amd64", "█", "71%", "MB/s"}, []string{"eta"}},
		{46, []string{"build  linux/amd64", "█", "71%"}, []string{"MB/s"}},
		{30, []string{"build  l", "…", "█", "71%"}, []string{"amd64"}},
		{18, []string{"build", "71%"}, []string{"█"}},
	} {
		got := rowOf(t, plain(ts, tc.w, 12), "build")
		if w := ansi.StringWidth(got); w > tc.w {
			t.Errorf("at %d it's %d wide", tc.w, w)
		}
		for _, s := range tc.want {
			if !strings.Contains(got, s) {
				t.Errorf("at %d, no %q in %q", tc.w, s, got)
			}
		}
		for _, s := range tc.not {
			if strings.Contains(got, s) {
				t.Errorf("at %d, %q is in %q", tc.w, s, got)
			}
		}
	}
	for w := 1; w < 18; w++ { // at 0 it'd be as wide as it can be, a million cells
		plain(ts, w, 12) // nothing panics, however narrow
		plain(ts.Boxed(w%2 == 0), 40, w)
	}
}

// With too few rows, tasks that failed come first, then those that run, wait, and
// were done last. They keep their order, and a line counts the others.
func TestTasksFold(t *testing.T) {
	t.Parallel()

	ts, tick := clockedTasks()
	for i := range 9 {
		ts.Append(Task{Name: "t" + strconv.Itoa(i), Total: 1})
	}
	ts.Styles(stillTasks(TasksCompact)).OverallLabel("")
	for i := range 4 {
		ts.Start("t" + strconv.Itoa(i))
		tick(time.Second)
		ts.Done("t" + strconv.Itoa(i))
	}
	ts.Start("t4")
	ts.Start("t6")
	ts.Fail("t6", nil)
	names := func(h int) string {
		var out []string
		for l := range strings.Lines(plain(ts, 30, h)) {
			if f := strings.Fields(l); f[0] == "…" && f[1] != "t4" {
				out = append(out, strings.Join(f, " "))
			} else {
				out = append(out, f[1])
			}
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct {
		h, rows int
		want    string
	}{
		{9, 0, "t0,t1,t2,t3,t4,t5,t6,t7,t8"},
		{8, 0, "t2,t3,t4,t5,t6,t7,t8,… 2 done"},
		{20, 4, "t4,t5,t6,… 4 done · 2 waiting"},
		{3, 0, "t4,t6,… 4 done · 3 waiting"},
		{2, 0, "t6,… 4 done · 1 running · 3"},
	} {
		ts.MaxRows(tc.rows)
		if got := names(tc.h); !strings.HasPrefix(got, tc.want) {
			t.Errorf("in %d of %d rows: %s, want %s", tc.rows, tc.h, got, tc.want)
		}
	}
}

// A click on "retry" retries its task. While the tasks have focus, a key does,
// and the arrows choose which.
func TestTasksRetry(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	var got []string
	ts, _ := clockedTasks(Task{Name: "a"}, Task{Name: "b"}, Task{Name: "c"})
	ts.Styles(stillTasks(TasksBlock)).FocusFrom(&focus)
	root := bloom.New(bloom.WithFocus(&focus))
	draw := func() string { return ansi.Strip(root.Render(50, 5, ts)) }
	press := func(k tea.Key) bool { _, used := root.Key(tea.KeyPressMsg(k)); return used }
	r := tea.Key{Code: 'r', Text: "r"}

	ts.Fail("a", errors.New("bad"))
	ts.Fail("c", errors.New("worse"))
	focus.Set(ts.ID())
	if strings.Contains(draw(), "retry") || press(r) {
		t.Fatal("it retries without OnRetry")
	}
	ts.OnRetry(func(k string) tea.Cmd { got = append(got, k); return ts.Start(k) })
	focus.Clear()
	if out := draw(); strings.Contains(out, "r retry") || strings.Count(out, "retry") != 2 {
		t.Fatalf("without focus:\n%s", out)
	}
	if !focus.Next(root.Frame()) || !ts.Focused() {
		t.Fatal("tab doesn't reach it")
	}
	if out := draw(); !strings.Contains(rowOf(t, out, "bad"), "r retry") || strings.Contains(rowOf(t, out, "worse"), "r retry") {
		t.Fatalf("with focus:\n%s", out)
	}
	if press(tea.Key{Code: tea.KeyUp}) {
		t.Error("up is used at the first")
	}
	press(tea.Key{Code: tea.KeyDown})
	if out := draw(); !strings.Contains(rowOf(t, out, "worse"), "r retry") {
		t.Fatalf("after down:\n%s", out)
	}
	press(r)
	draw()
	press(r) // goes back to the one that's left
	draw()
	if strings.Join(got, "") != "ca" || press(r) {
		t.Fatalf("retried %q", got)
	}

	ts.Fail("b", errors.New("bad"))
	out := strings.Split(draw(), "\n")
	before, _, _ := strings.Cut(out[1], "retry")
	x := ansi.StringWidth(before)
	root.Update(tea.MouseClickMsg{X: x, Y: 1, Button: tea.MouseLeft})
	root.Update(tea.MouseReleaseMsg{X: x, Y: 1, Button: tea.MouseLeft})
	if strings.Join(got, "") != "cab" {
		t.Errorf("after a click, retried %q", got)
	}
}

// All bars move on one stream of frames, which ends once none has further to go.
func TestTasksFrames(t *testing.T) {
	t.Parallel()

	ts, tick := clockedTasks(Task{Name: "a", Total: 1}, Task{Name: "b", Total: 1})
	ts.Metronome(NewMetronome()).Styles(TasksStylesFor(noColor(), TasksBlock))
	ts.Start("a")
	ts.Start("b")
	cmd := ts.To("a", 1)
	if cmd == nil {
		t.Fatal("no frame for a bar that moves")
	}
	if ts.To("b", 0.5) != nil {
		t.Error("a second stream of frames")
	}
	n := 0
	for ; cmd != nil && n < 500; n++ {
		tick(time.Second / 60)
		msg := cmd()
		var used bool
		if cmd, used = ts.Update(msg); !used {
			t.Fatal("it doesn't use its own frame")
		}
	}
	if a, b, all := ts.tasks[0].bar.shown(), ts.tasks[1].bar.shown(), ts.sum.shown(); a != 1 || b != 0.5 || all != 0.75 {
		t.Errorf("bars at %v, %v and %v after %d frames", a, b, all, n)
	}
	if n < 5 || n == 500 {
		t.Errorf("%d frames", n)
	}
	other := anim.NewValue(0)
	if _, used := ts.Update(other.To(1)()); used {
		t.Error("it uses the frame of something else")
	}
}

// It asks for beats while a task runs, and not once none does.
func TestTasksBeats(t *testing.T) {
	t.Parallel()

	ts, _ := clockedTasks(Task{Name: "a"})
	m := NewMetronome()
	ts.Metronome(m)
	if ts.Start("a") == nil {
		t.Fatal("no beat for a task that runs")
	}
	beat := func() (tea.Cmd, bool) { return ts.Update(beatMsg{m: m, gen: m.gen}) }
	if cmd, used := beat(); !used || cmd == nil {
		t.Error("the beat stops while a task runs")
	}
	ts.Done("a")
	if cmd, _ := beat(); cmd != nil {
		t.Error("the beat goes on once all are done")
	}
}

func BenchmarkTasks(b *testing.B) {
	st := TasksStylesFor(style.New(style.Derive(style.Colors{
		Bg: color.Black, Fg: color.White, Paint: true,
	}, style.DepthTrue)).Scope, TasksBlock)
	for _, n := range []int{10, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			ts, tick := clockedTasks()
			ts.Styles(st).Unit(Bytes)
			for i := range n {
				k := strconv.Itoa(i)
				ts.Append(Task{Name: k, Total: 1e6})
				if i%2 == 0 {
					ts.To(k, 5e5)
				}
			}
			root := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				tick(time.Second / 20)
				root.Render(100, 20, ts)
			}
		})
	}
}
