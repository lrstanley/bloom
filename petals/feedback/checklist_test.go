// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"errors"
	"fmt"
	"slices"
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
	"github.com/charmbracelet/x/ansi"
)

// clockedList returns a checklist of steps whose clock starts at onEveryPace
// and stands still. The returned func moves the clock on.
func clockedList(steps ...Step) (c *Checklist, tick func(time.Duration)) {
	at := onEveryPace
	c = NewChecklist(steps...)
	c.now = func() time.Time { return at }
	return c, func(d time.Duration) { at = at.Add(d) }
}

// ci returns the first checklist of the catalog. Its first two steps are
// done, the second with a warning. The tests are running: the first of
// three is done, and the second is running and has printed output.
// Publishing is pending.
func ci(st ChecklistStyles) *Checklist {
	c, tick := clockedList(
		Step{Key: "checkout", Label: "Checkout"},
		Step{Key: "install", Label: "Install dependencies"},
		Step{Key: "test", Label: "Run tests", Steps: []Step{
			{Key: "test/layer", Label: "bloom/layer"},
			{Key: "test/focus", Label: "bloom/focus"},
			{Key: "test/fx", Label: "bloom/fx"},
		}},
		Step{Key: "publish", Label: "Publish"},
	)
	c.Title("CI").Styles(st)
	for _, s := range []struct {
		key string
		d   time.Duration
	}{{"checkout", 600 * time.Millisecond}, {"install", 8200 * time.Millisecond}, {"test/layer", 3100 * time.Millisecond}} {
		c.Start(s.key)
		tick(s.d)
		c.Done(s.key)
	}
	c.Warn("install", "x/exp is deprecated")
	c.Start("test/focus")
	c.Print("test/focus", "=== RUN   TestFocusRing\n=== RUN   TestFocusRing/wraps\n")
	tick(11 * time.Second)
	return c
}

// release returns the second checklist of the catalog. Its first step is
// done, and its second fails, which stops it.
func release(st ChecklistStyles) *Checklist {
	c, tick := clockedList(
		Step{Label: "Lint"}, Step{Label: "Compile"}, Step{Label: "Test"}, Step{Label: "Publish"},
	)
	c.Title("Release").Styles(st)
	c.Start("Lint")
	tick(4 * time.Second)
	c.Done("Lint")
	c.Start("Compile")
	tick(2300 * time.Millisecond)
	c.Print("Compile", "go build ./...")
	c.Fail("Compile", errors.New("layer.go:88: undefined: Anchor"))
	return c
}

// plain draws n w cells wide and h tall, without styles, spaces at the ends
// of lines, or blank lines at the end.
func plain(n bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, n)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// states returns the state of each of the steps in keys, such as
// "a=done b=pending".
func states(c *Checklist, keys ...string) string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + "=" + c.State(k).String()
	}
	return strings.Join(out, " ")
}

func TestStepState(t *testing.T) {
	t.Parallel()

	for st, finished := range map[StepState]bool{
		StepPending: false, StepRunning: false, StepDone: true, StepFailed: true, StepSkipped: true, StepWarned: true,
		9: false,
	} {
		if st.Finished() != finished {
			t.Errorf("%s.Finished() = %v", st, !finished)
		}
	}
	if got := StepState(9).String(); got != "state(9)" {
		t.Errorf("String() = %q", got)
	}
}

// The state of a step with sub-steps comes from theirs.
func TestChecklistGroups(t *testing.T) {
	t.Parallel()

	c, tick := clockedList(
		Step{Key: "a", Steps: []Step{{Key: "a1"}, {Key: "a2"}}},
		Step{Key: "b"},
	)
	want := func(want string) {
		t.Helper()
		if got := states(c, "a", "a1", "a2", "b") + " all=" + c.Status().String(); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	want("a=pending a1=pending a2=pending b=pending all=pending")
	if c.Start("a") != nil || c.State("a") != StepPending {
		t.Error("a step with sub-steps started itself")
	}
	c.Start("a1")
	want("a=running a1=running a2=pending b=pending all=running")
	tick(2 * time.Second)
	c.Done("a1")
	// Between two of its sub-steps, a step is still running.
	want("a=running a1=done a2=pending b=pending all=running")
	tick(time.Second)
	c.Start("a2")
	tick(time.Second)
	c.Skip("a2")
	want("a=done a1=done a2=skipped b=pending all=running")
	if got := c.Elapsed("a"); got != 4*time.Second {
		t.Errorf("a took %s, want from a1's start to a2's end, 4s", got)
	}
	c.Skip("b")
	want("a=done a1=done a2=skipped b=skipped all=done")

	// Done and Skip on a step with sub-steps finish each sub-step that
	// hasn't finished.
	c.Reset()
	c.Start("a1")
	c.Done("a")
	want("a=done a1=done a2=done b=pending all=running")
	c.Reset().Skip("a")
	want("a=skipped a1=skipped a2=skipped b=pending all=pending")
	c.Skip("b")
	want("a=skipped a1=skipped a2=skipped b=skipped all=skipped")
}

// The first step that fails stops the checklist: the steps that haven't
// started are skipped, and finished steps stay as they are.
func TestChecklistFail(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "a"}, Step{Key: "b"}, Step{Key: "c", Steps: []Step{{Key: "c1"}}}, Step{Key: "d"})
	c.Start("a")
	c.Done("a")
	c.Start("b")
	if k, ok := c.Next(); !ok || k != "c1" {
		t.Fatalf("Next() = %q, %v; want c1, the first yet to start, without sub-steps", k, ok)
	}
	c.Fail("b", errors.New("exit status 1"))
	if got := states(c, "a", "b", "c", "c1", "d"); got != "a=done b=failed c=skipped c1=skipped d=skipped" {
		t.Errorf("got %s", got)
	}
	if !c.Stopped() || c.Status() != StepFailed || c.Err("b") != "exit status 1" {
		t.Errorf("stopped %v, status %s, err %q", c.Stopped(), c.Status(), c.Err("b"))
	}
	if _, ok := c.Next(); ok {
		t.Error("a stopped checklist has a next step")
	}

	// Failing a step with sub-steps fails the step itself and its running
	// sub-steps. A step that runs beside it keeps running.
	c.Reset()
	if c.Stopped() || c.Status() != StepPending || c.Err("b") != "" {
		t.Fatal("Reset left it as it was")
	}
	c.Start("a")
	c.Start("c1")
	c.Fail("c", nil)
	if got := states(c, "a", "b", "c", "c1", "d"); got != "a=running b=skipped c=failed c1=failed d=skipped" {
		t.Errorf("got %s", got)
	}
	if c.Status() != StepFailed {
		t.Errorf("status %s with a step running before the one that failed, want failed", c.Status())
	}
	// Calls for a step that doesn't exist change nothing.
	c.Fail("nope", nil).Done("nope").Skip("nope").Print("nope", "x").Expand("nope", true).Toggle("nope")
	if c.Start("nope") != nil || c.State("nope") != StepPending || c.Elapsed("nope") != 0 || c.Output("nope") != nil ||
		c.Err("nope") != "" || c.Expanded("nope") {
		t.Error("a step that doesn't exist changed or stands somewhere")
	}
}

// A step fails once one of its sub-steps does, wherever that one is in the
// list, and even if others beside it are still running.
func TestChecklistFailBesideRunning(t *testing.T) {
	t.Parallel()

	for _, failed := range []string{"a", "b"} {
		c, _ := clockedList(Step{Key: "g", Steps: []Step{{Key: "a"}, {Key: "b"}}})
		c.Start("a")
		c.Start("b")
		c.Fail(failed, nil)
		if !c.Stopped() || c.State("g") != StepFailed || c.Status() != StepFailed {
			t.Errorf("%s failed: stopped %v, g %s, status %s", failed, c.Stopped(), c.State("g"), c.Status())
		}
	}
}

// A step that warned is finished and doesn't stop the checklist. Once all of
// its sub-steps have finished, a step is warned if one of them warned.
func TestChecklistWarn(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "g", Steps: []Step{{Key: "a"}, {Key: "b"}}}, Step{Key: "c"}, Step{Key: "d"})
	want := func(want string) {
		t.Helper()
		if got := states(c, "g", "a", "b", "c", "d") + " all=" + c.Status().String(); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	c.Start("a")
	c.Warn("a", "slow")
	want("g=running a=warned b=pending c=pending d=pending all=running")
	if k, _ := c.Next(); k != "b" || c.Stopped() {
		t.Errorf("Next() = %q, stopped %v; a warning doesn't stop it", k, c.Stopped())
	}
	// The group shows its sub-steps, so the one that warned can be seen with
	// its warning.
	if !c.Expanded("g") || !c.Expanded("a") || c.Warning("a") != "slow" {
		t.Errorf("expanded %v %v, warning %q", c.Expanded("g"), c.Expanded("a"), c.Warning("a"))
	}
	c.Start("b")
	c.Done("b")
	want("g=warned a=warned b=done c=pending d=pending all=running")
	if !c.Expanded("g") {
		t.Error("a step that warned folded its sub-steps away")
	}

	// A step that's already done takes a warning, but one that failed or was
	// skipped doesn't.
	c.Start("c")
	c.Done("c")
	c.Warn("c", "late")
	c.Skip("d")
	c.Warn("d", "no")
	want("g=warned a=warned b=done c=warned d=skipped all=warned")
	if c.Warning("d") != "" {
		t.Error("a skipped step took a warning")
	}

	// Warning a step with sub-steps sets the warning on the step itself, and
	// finishes its sub-steps as done.
	c.Reset()
	c.Start("a")
	c.Warn("g", "flaky")
	want("g=warned a=done b=done c=pending d=pending all=running")
	if c.Warning("g") != "flaky" || c.Warning("a") != "" {
		t.Errorf("warnings %q %q", c.Warning("g"), c.Warning("a"))
	}
	c.Reset()
	if c.Warning("g") != "" || c.State("g") != StepPending {
		t.Error("Reset kept a warning")
	}
	// A step with sub-steps that was skipped after a failure doesn't take
	// a warning.
	c.Start("c")
	c.Fail("c", nil)
	c.Warn("g", "after")
	if c.Warning("g") != "" || c.State("g") != StepSkipped {
		t.Errorf("Warn changed a skipped step with sub-steps: %s, %q", c.State("g"), c.Warning("g"))
	}
	if c.Warn("nope", "x").Warning("nope") != "" {
		t.Error("a step that doesn't exist warned")
	}
}

func TestChecklistPrint(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "a"})
	c.Print("a", "one\n\x1b[31mtwo\x1b[0m\tthree\n")
	c.Print("a", "10%\r50%\r100%\r\n")
	// Write a line in parts to the step's buffer, as an [io.Writer].
	fmt.Fprint(c.Output("a"), "go: down")
	fmt.Fprint(c.Output("a"), "loading\n")
	out := c.Output("a")
	if got, want := out.String(), "one\n\x1b[31mtwo\x1b[0m\tthree\n100%\ngo: downloading"; got != want {
		t.Errorf("Output() = %q, want %q", got, want)
	}
	// The lines shown under the step have no colors, and their tabs are
	// replaced by spaces.
	if got, want := c.steps[0].tail(3), []string{"two    three", "100%", "go: downloading"}; !slices.Equal(got, want) {
		t.Errorf("tail = %q, want %q", got, want)
	}
	// The step keeps everything it printed.
	for i := range 3000 {
		c.Print("a", strconv.Itoa(i))
	}
	if out.Len() != 3004 || out.Line(out.Len()-1) != "2999" {
		t.Errorf("kept %d lines, the last %q", out.Len(), out.Line(out.Len()-1))
	}
	// Starting the step again clears its output but keeps its buffer.
	c.Start("a")
	if c.Output("a").Len() != 0 || c.Output("a") != out {
		t.Error("output kept from the run before, or a new buffer")
	}
}

// What shows under a step depends on its state, until it's explicitly shown
// or hidden.
func TestChecklistExpanded(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "g", Steps: []Step{{Key: "a"}, {Key: "b"}}}, Step{Key: "c"})
	c.Print("a", "building")
	open := func() string {
		return strconv.FormatBool(c.Expanded("g")) + " " + strconv.FormatBool(c.Expanded("a")) + " " +
			strconv.FormatBool(c.Expanded("c"))
	}
	if got := open(); got != "true false false" {
		t.Errorf("pending: %s", got)
	}
	c.Start("a")
	c.Print("a", "building")
	if got := open(); got != "true true false" {
		t.Errorf("running: %s", got)
	}
	c.Done("a")
	c.Start("b")
	c.Done("b")
	// A step that's done hides its sub-steps and its output.
	if got := open(); got != "false false false" {
		t.Errorf("done: %s", got)
	}
	c.Toggle("g").Toggle("a")
	if got := open(); got != "true true false" {
		t.Errorf("toggled: %s", got)
	}
	// A step with nothing under it doesn't toggle.
	c.Toggle("c")
	if c.Expanded("c") {
		t.Error("toggled a step without output")
	}
	c.Expand("c", true).Expand("a", false)
	if got := open(); got != "true false true" {
		t.Errorf("expanded: %s", got)
	}
	c.Start("c")
	c.Fail("c", errors.New("no"))
	c.Expand("c", false)
	if c.Expanded("c") {
		t.Error("a failed step hidden still shows")
	}
}

// SetSteps keeps the state and output of steps the checklist already had.
func TestChecklistSetSteps(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Label: "Build"}, Step{Label: "Test"})
	c.Start("Build")
	c.Print("Build", "ok")
	c.Done("Build")
	c.SetSteps(Step{Label: "Build"}, Step{Label: "Lint"}, Step{Label: "Test"})
	if got := states(c, "Build", "Lint", "Test"); got != "Build=done Lint=pending Test=pending" {
		t.Errorf("got %s", got)
	}
	if c.Output("Build").String() != "ok" {
		t.Error("its output was dropped")
	}
}

func TestStepTime(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		d       time.Duration
		running bool
		want    string
	}{
		{600 * time.Millisecond, false, "0.6s"},
		{4 * time.Second, false, "4.0s"},
		{9960 * time.Millisecond, false, "10.0s"},
		{14 * time.Second, false, "14s"},
		{3100 * time.Millisecond, true, "3s"},
		{64 * time.Second, false, "1m04s"},
	} {
		if got := stepTime(tc.d, tc.running); got != tc.want {
			t.Errorf("stepTime(%s, %v) = %q, want %q", tc.d, tc.running, got, tc.want)
		}
	}
}

// A checklist asks for beats only while a step runs. The next beat comes
// when its spinners or its times change.
func TestChecklistBeats(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "a"})
	m := c.metronome()
	if _, used := c.Update(beatMsg{m: m, gen: m.gen}); used {
		t.Error("used a beat with nothing running")
	}
	if c.Start("a") == nil {
		t.Fatal("starting a step asked for no beat")
	}
	cmd, used := c.Update(beatMsg{m: m, gen: m.gen})
	if !used || cmd == nil {
		t.Errorf("its beat: used %v, asked for another %v", used, cmd != nil)
	}
	c.Done("a")
	if _, used = c.Update(beatMsg{m: m, gen: m.gen}); used {
		t.Error("used a beat once nothing runs")
	}
	if _, used = c.Update(anim.FrameMsg{}); used {
		t.Error("used a message that isn't its own")
	}
}

// The spinners of all running steps turn together, because they follow
// the clock.
func TestChecklistSpinnersTurnTogether(t *testing.T) {
	t.Parallel()

	c, tick := clockedList(Step{Key: "g", Steps: []Step{{Key: "a"}}}, Step{Key: "b"})
	c.Start("a")
	tick(30 * time.Millisecond)
	c.Start("b")
	lines := strings.Split(plain(c, 20, 3), "\n")
	if len(lines) != 3 || lines[0][:3] != lines[2][:3] || !strings.Contains(lines[1], lines[0][:3]) {
		t.Errorf("spinners out of step:\n%s", strings.Join(lines, "\n"))
	}
}

// With motion off, a running step's spinner stands still, but its time
// still counts.
func TestChecklistStill(t *testing.T) {
	t.Parallel()

	st := DefaultChecklistStyles(noColor())
	st.Spinner.Motion = anim.Off
	c, tick := clockedList(Step{Key: "a", Label: "Build"})
	c.Styles(st).Start("a")
	tick(3 * time.Second)
	if got := plain(c, 20, 1); got != "… Build           3s" {
		t.Errorf("got %q", got)
	}
}

// Keys move the cursor through the steps that show, and show or hide what's
// under them.
func TestChecklistKeys(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(
		Step{Key: "a", Label: "Alpha"},
		Step{Key: "g", Label: "Group", Steps: []Step{{Key: "g1", Label: "One"}, {Key: "g2", Label: "Two"}}},
		Step{Key: "z", Label: "Zulu"},
	)
	c.Styles(DefaultChecklistStyles(noColor())).Focus()
	c.Start("a")
	c.Print("a", "hello")
	c.Done("a")
	at := func() string {
		if i := c.cur(); i >= 0 {
			return c.steps[i].key
		}
		return ""
	}
	press := func(msgs ...tea.KeyPressMsg) {
		for _, m := range msgs {
			c.HandleKey(m)
		}
	}
	down, up := tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyUp}
	left, right := tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyRight}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}

	if at() != "a" {
		t.Fatalf("cursor starts on %q", at())
	}
	press(enter)
	if !c.Expanded("a") {
		t.Error("enter didn't show a's output")
	}
	press(down, down, down)
	if at() != "g2" {
		t.Errorf("down thrice: on %q", at())
	}
	press(left) // moves to the group, which shows its sub-steps
	press(left) // hides the sub-steps
	if at() != "g" || c.Expanded("g") {
		t.Errorf("left twice: on %q, expanded %v", at(), c.Expanded("g"))
	}
	press(down)
	if at() != "z" {
		t.Errorf("down over a hidden group: on %q", at())
	}
	if _, used := c.HandleKey(down); used {
		t.Error("down at the last step was used, rather than left to the nodes around it")
	}
	press(up, right, right)
	if at() != "g1" || !c.Expanded("g") {
		t.Errorf("right twice: on %q, expanded %v", at(), c.Expanded("g"))
	}
	press(tea.KeyPressMsg{Code: tea.KeyHome})
	if at() != "a" {
		t.Errorf("home: on %q", at())
	}
	press(tea.KeyPressMsg{Code: tea.KeyEnd})
	if at() != "z" {
		t.Errorf("end: on %q", at())
	}
	c.Blur()
	if _, used := c.HandleKey(up); used {
		t.Error("used a key without focus")
	}
}

// Cursor returns the step the cursor is on, or where it would show, and doesn't
// move it there.
func TestChecklistCursorKey(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(
		Step{Key: "a"},
		Step{Key: "g", Steps: []Step{{Key: "g1"}, {Key: "g2"}}},
	)
	want := func(when, want string) {
		t.Helper()
		if got, ok := c.Cursor(); !ok || got.Key != want || got.Cursor != c.Focused() {
			t.Errorf("%s: Cursor() = %+v, %v; want %q", when, got, ok, want)
		}
	}
	want("before anything runs", "a")
	c.Start("g1")
	want("once a step runs", "g1") // asking before didn't put the cursor on a
	c.Focus()
	c.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	want("after down", "g2")
	c.Expand("g", false)
	want("hidden", "g")
	c.Expand("g", true)
	want("shown again", "g2")
	c.Blur()
	want("without focus", "g2")

	if s, ok := NewChecklist().Cursor(); ok || s != (StepInfo{}) {
		t.Errorf("without steps: Cursor() = %+v, %v", s, ok)
	}
}

// Keys bound in a summary, a body or a detail go to the step under the cursor, and to none
// while the focus is outside the checklist.
func TestChecklistChildKeys(t *testing.T) {
	t.Parallel()

	for _, own := range []bool{false, true} { // whether the checklist keeps its own focus
		var focus bloom.Focus
		ui := bloom.New(bloom.WithFocus(&focus))
		c := NewChecklist()
		if !own {
			c.FocusFrom(&focus)
		}
		var ran []string
		bind := func(k, what string, s StepInfo) bloom.Child {
			return bloom.Text(what).Keys(key.Do(key.New("test."+what, what, k), func() tea.Cmd {
				ran = append(ran, what+" "+s.Key)
				return nil
			}))
		}
		c.Summary(func(s StepInfo) bloom.Child { return bind("x", "sum", s) })
		c.Detail(func(s StepInfo) bloom.Child { return bind("z", "detail", s) })
		c.SetSteps(Step{Key: "a", Label: "a"}, Step{Key: "b", Label: "b"},
			Step{Key: "c", Label: "c", Body: bind("z", "body", StepInfo{Key: "c"})})
		c.Expand("a", true)
		c.Expand("c", true)

		width := 30
		press := func(want ...string) {
			t.Helper()
			page := bloom.Column(bloom.Auto(c), bloom.Auto(bloom.Text("other").ID("other").Focusable()))
			ui.Render(width, 8, page)
			ran = nil
			for _, k := range "xz" {
				ui.Key(tea.KeyPressMsg{Code: k, Text: string(k)})
			}
			if !slices.Equal(ran, want) {
				t.Errorf("own focus %v: ran %q, want %q", own, ran, want)
			}
			ran = nil // the same in a program that routes keys itself
			for _, k := range "xz" {
				c.HandleKey(tea.KeyPressMsg{Code: k, Text: string(k)})
			}
			if !slices.Equal(ran, want) {
				t.Errorf("own focus %v: HandleKey ran %q, want %q", own, ran, want)
			}
			listed := 0
			for _, s := range ui.Bindings() {
				for _, b := range s.Bindings {
					if strings.HasPrefix(b.ID, "test.") {
						listed++
					}
				}
			}
			if listed != len(want) {
				t.Errorf("own focus %v: %d of the keys are listed, want %d", own, listed, len(want))
			}
		}
		down := func() { ui.Key(tea.KeyPressMsg{Code: tea.KeyDown}) }

		press() // without focus
		c.Focus()
		press("sum a", "detail a")
		down()
		press("sum b") // which isn't expanded
		down()
		press("sum c", "body c")
		width = 4 // no room for the summary
		press("body c")
		width = 30
		c.Blur()
		press()
	}
}

// What makes a summary is given how its step is going, and whether the cursor or
// the pointer is on it.
func TestChecklistStepInfo(t *testing.T) {
	t.Parallel()

	c, tick := clockedList(
		Step{Key: "a", Label: "Alpha"},
		Step{Key: "g", Label: "Group", Steps: []Step{{Key: "g1", Label: "One"}}},
	)
	got := map[string]StepInfo{}
	c.Summary(func(s StepInfo) bloom.Child {
		got[s.Key] = s
		return nil
	})
	c.Start("a")
	tick(2 * time.Second)
	c.Warn("a", "slow")
	c.Start("g1")
	tick(time.Second)
	c.Fail("g1", errors.New("no"))
	c.cursor, c.hovered = 0, 1
	want := map[string]StepInfo{
		"a":  {Label: "Alpha", State: StepWarned, Elapsed: 2 * time.Second, Warning: "slow"},
		"g":  {Label: "Group", State: StepFailed, Elapsed: time.Second, Hovered: true},
		"g1": {Label: "One", State: StepFailed, Elapsed: time.Second, Err: "no"},
	}
	check := func() {
		t.Helper()
		plain(c, 40, 8)
		for k, w := range want {
			w.Key, w.Output = k, c.Output(k)
			if got[k] != w {
				t.Errorf("%s: got %+v, want %+v", k, got[k], w)
			}
		}
	}
	check()
	c.Focus()
	a := want["a"]
	a.Cursor = true
	want["a"] = a
	check()
}

// A click on a step puts the cursor on it, and shows or hides what's under
// it.
func TestChecklistMouse(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	c, _ := clockedList(
		Step{Key: "a", Label: "Alpha"},
		Step{Key: "g", Label: "Group", Steps: []Step{{Key: "g1", Label: "One"}}},
	)
	c.Styles(DefaultChecklistStyles(noColor())).FocusFrom(&focus)
	c.Start("a")
	c.Print("a", "hello")
	c.Done("a")
	r := bloom.New(bloom.WithFocus(&focus), bloom.WithClickDelay(false))
	draw := func() string { return plain(bloom.Column(bloom.Auto(c)), 30, 5) }
	r.Render(30, 5, c)
	click := func(y int) {
		r.Update(tea.MouseClickMsg{X: 4, Y: y, Button: tea.MouseLeft})
		r.Update(tea.MouseReleaseMsg{X: 4, Y: y, Button: tea.MouseLeft})
		r.Render(30, 5, c)
	}
	click(0)
	if !c.Focused() || !c.Expanded("a") || !strings.Contains(draw(), "│ hello") {
		t.Fatalf("a click on a step didn't focus it and show its output:\n%s", draw())
	}
	click(2) // the group, under a's line of output
	if c.Expanded("g") || strings.Contains(draw(), "One") {
		t.Fatalf("a click on the group didn't hide its sub-steps:\n%s", draw())
	}
	if c.cur() != 1 {
		t.Errorf("cursor on %d, want the group", c.cur())
	}
}

// expandedList returns a checklist with the tree look and an expanded,
// running step. The step's output is at most 4 rows tall, and it has printed
// more than that.
func expandedList(sc style.Scope) *Checklist {
	c, _ := clockedList(
		Step{Key: "g", Label: "Group", Steps: []Step{{Key: "a", Label: "Alpha"}, {Key: "b", Label: "Beta"}}},
		Step{Key: "z", Label: "Zed"},
	)
	st := ChecklistStylesFor(sc, ChecklistTree)
	st.Open = 4
	c.Styles(st)
	c.Start("a")
	for i := range 30 {
		c.Print("a", "line "+strconv.Itoa(i)+" of what it printed, long enough to wrap")
	}
	return c.Expand("a", true)
}

// An expanded step's output follows its end, and scrolls by a page with the
// keys and with the wheel.
func TestChecklistScroll(t *testing.T) {
	t.Parallel()

	c := expandedList(noColor())
	r := bloom.New()
	frame := func() string {
		t.Helper()
		return ansi.Strip(r.Render(40, 8, c))
	}
	if got := frame(); !strings.Contains(got, "line 29 of") || strings.Contains(got, "line 27 of") {
		t.Fatalf("doesn't show its end:\n%s", got)
	}
	c.Focus()
	c.cursor = 1
	frame()
	pgup, pgdown := tea.KeyPressMsg{Code: tea.KeyPgUp}, tea.KeyPressMsg{Code: tea.KeyPgDown}
	if _, used := c.HandleKey(pgup); !used {
		t.Fatal("page up wasn't used")
	}
	if got := frame(); !strings.Contains(got, "line 27 of") || strings.Contains(got, "line 29 of") {
		t.Errorf("page up:\n%s", got)
	}
	// While scrolled up, the output doesn't move when the step prints.
	c.Print("a", "line 30")
	if got := frame(); !strings.Contains(got, "line 27 of") {
		t.Errorf("moved as it printed:\n%s", got)
	}
	c.HandleKey(pgdown)
	frame()
	c.HandleKey(pgdown)
	if !c.steps[1].at.AtEnd() {
		t.Errorf("back at the end, it isn't followed: %+v", c.steps[1].at)
	}
	c.Print("a", "line 31")
	if got := frame(); !strings.Contains(got, "line 31") {
		t.Errorf("not following:\n%s", got)
	}

	// The wheel scrolls it.
	r.Update(tea.MouseWheelMsg{X: 10, Y: 4, Button: tea.MouseWheelUp})
	if got := frame(); !strings.Contains(got, "line 29 of") || strings.Contains(got, "line 31") {
		t.Errorf("wheel up:\n%s", got)
	}

	// On a step that isn't expanded, the page keys go to the nodes around
	// the checklist.
	c.cursor = 0
	if _, used := c.HandleKey(pgup); used {
		t.Error("page up used on a step that isn't expanded")
	}
}

// Detail replaces an expanded step's output with what the program makes,
// beside the guides.
func TestChecklistDetail(t *testing.T) {
	t.Parallel()

	c := expandedList(noColor())
	c.Detail(func(s StepInfo) bloom.Child {
		if s.Key != "a" {
			return nil
		}
		return bloom.Text(s.Key + ": " + strconv.Itoa(s.Output.Len()) + " lines\nsecond\nthird")
	})
	want := strings.Join([]string{
		"⠴ Group                               0s",
		"├ ⠴ Alpha                             0s",
		"│   a: 30 lines",
		"│   second",
		"│   third",
		"└ ○ Beta",
		"○ Zed",
	}, "\n")
	if got := plain(c, 40, 8); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	c.Detail(nil)
	if got := plain(c, 40, 8); !strings.Contains(got, "│   │ line 29 of") {
		t.Errorf("without Detail:\n%s", got)
	}
}

// A step that printed nothing can still be expanded if Detail makes something
// for it, and only then.
func TestChecklistDetailWithoutOutput(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "a"}, Step{Key: "b"})
	c.Styles(DefaultChecklistStyles(noColor())).Detail(func(s StepInfo) bloom.Child {
		if s.Key != "a" {
			return nil
		}
		return bloom.Text("detail")
	})
	for _, k := range []string{"a", "b"} {
		c.Start(k)
		// While it runs, it shows only what it printed, which is nothing yet. So
		// the first toggle shows the detail, rather than hiding nothing.
		if got := plain(c, 20, 6); c.Expanded(k) || strings.Contains(got, "detail") {
			t.Errorf("%s shows something before it's expanded:\n%s", k, got)
		}
		c.Toggle(k)
		if got := plain(c, 20, 6); c.Expanded(k) != (k == "a") || strings.Contains(got, "detail") != (k == "a") {
			t.Errorf("%s toggled: expanded %v:\n%s", k, c.Expanded(k), got)
		}
		c.Expand(k, false)
	}
}

// A step's body shows beside the guides while the step runs, in place of what
// it prints. It hides once the step is done, until the step is toggled.
func TestChecklistBody(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(
		Step{Key: "g", Label: "Group", Steps: []Step{
			{Key: "a", Label: "Alpha", Body: bloom.Text("one\ntwo")},
			{Key: "b", Label: "Beta"},
		}},
	)
	c.Styles(ChecklistStylesFor(noColor(), ChecklistTree)).Detail(func(StepInfo) bloom.Child {
		return bloom.Text("detail")
	})
	c.Print("a", "printed")
	body := func() bool {
		t.Helper()
		got := plain(c, 30, 8)
		if strings.Contains(got, "printed") || strings.Contains(got, "detail") {
			t.Errorf("shows more than the body:\n%s", got)
		}
		return strings.Contains(got, "one")
	}
	if body() {
		t.Error("shows before the step starts")
	}
	c.Toggle("a")
	if !body() {
		t.Error("a pending step doesn't show it when toggled")
	}
	c.Reset()

	c.Start("a")
	c.Print("a", "printed")
	want := strings.Join([]string{
		"⠴ Group                     0s",
		"├ ⠴ Alpha                   0s",
		"│   one",
		"│   two",
		"└ ○ Beta",
	}, "\n")
	if got := plain(c, 30, 8); got != want {
		t.Errorf("running:\n%s\nwant:\n%s", got, want)
	}
	c.Toggle("a")
	if body() {
		t.Error("shows after a toggle hid it")
	}
	c.Reset().Start("a")
	c.Done("a")
	if body() {
		t.Error("shows once the step is done")
	}
	c.Toggle("a")
	if !body() {
		t.Error("a toggle doesn't show it once the step is done")
	}

	// A step that fails keeps it, over the reason.
	c.Reset().Start("a")
	c.Fail("a", errors.New("no space left"))
	if got := plain(c, 30, 8); !strings.Contains(got, "│   two\n│   │ no space left") {
		t.Errorf("failed:\n%s", got)
	}
	// SetSteps can take it away, and give one to a step with sub-steps, which
	// shows it above them.
	c.SetSteps(Step{Key: "g", Label: "Group", Body: bloom.Text("all"), Steps: []Step{{Key: "a"}, {Key: "b"}}})
	if got := plain(c, 30, 8); strings.Contains(got, "one") || !strings.Contains(got, "s\n│ all\n├ ✗") {
		t.Errorf("after SetSteps:\n%s", got)
	}
}

// Summary fills the row between a step's label and its time. It shrinks before
// the label does, then goes.
func TestChecklistSummary(t *testing.T) {
	t.Parallel()

	c, tick := clockedList(
		Step{Key: "g", Label: "Group", Steps: []Step{{Key: "a", Label: "Alpha"}, {Key: "b", Label: "Beta"}}},
		Step{Key: "z", Label: "Zed"},
	)
	c.Styles(ChecklistStylesFor(noColor(), ChecklistTree))
	c.Start("a")
	tick(3 * time.Second)
	c.Done("a")
	stop := bloom.Fixed(6, bloom.Text("[stop]")).Collapsible(1)
	c.Summary(func(s StepInfo) bloom.Child {
		switch s.Key {
		case "a":
			return bloom.Text("4 packages built").Truncate()
		case "b":
			return bloom.Row(bloom.Fill(bloom.Text("next in line").Truncate()).Min(4), stop).Gap(1)
		case "z":
			return bloom.Row(bloom.Space(), bloom.Text("✕"))
		}
		return nil
	})
	for _, tc := range []struct {
		w    int
		want []string
	}{
		{40, []string{
			"⠦ Group                               3s",
			"├ ✓ Alpha 4 packages built          3.0s",
			"└ ○ Beta next in line             [stop]",
			"○ Zed                                  ✕",
		}},
		{23, []string{
			"⠦ Group              3s",
			"├ ✓ Alpha 4 packa… 3.0s",
			"└ ○ Beta next i… [stop]",
			"○ Zed                 ✕",
		}},
		// The text of a has under 8 cells, so it goes. So does the button of
		// b, which would be cut.
		{18, []string{
			"⠦ Group         3s",
			"├ ✓ Alpha     3.0s",
			"└ ○ Beta next in …",
			"○ Zed            ✕",
		}},
		// One that needs less than 8 cells shows for as long as it fits.
		{7, []string{"○ Zed ✕"}},
		{6, []string{"○ Zed"}},
	} {
		got := strings.Split(plain(c, tc.w, 5), "\n")
		if len(tc.want) == 1 {
			got = got[3:]
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%d wide:\n%s\nwant:\n%s", tc.w, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}

	c.Summary(nil)
	if got := plain(c, 40, 5); strings.Contains(got, "packages") {
		t.Errorf("without Summary:\n%s", got)
	}
}

// A click on what handles it in a summary doesn't reach the step, and any other
// click on the summary does.
func TestChecklistSummaryMouse(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "a", Label: "Alpha"})
	c.Styles(DefaultChecklistStyles(noColor())).Start("a")
	c.Print("a", "hello")
	stopped := 0
	c.Summary(func(StepInfo) bloom.Child {
		return bloom.Row(bloom.Fill(bloom.Text("building")), bloom.Text("stop").On(on.Click(func() tea.Cmd {
			stopped++
			return nil
		})))
	})
	r := bloom.New(bloom.WithClickDelay(false))
	r.Render(30, 3, c)
	click := func(x int) {
		// The row has the fill of the pointer by the time the button comes up.
		r.Update(tea.MouseClickMsg{X: x, Button: tea.MouseLeft})
		r.Render(30, 3, c)
		r.Update(tea.MouseReleaseMsg{X: x, Button: tea.MouseLeft})
		r.Render(30, 3, c)
	}
	click(25)
	if stopped != 1 || !c.Expanded("a") || c.cursor != -1 {
		t.Errorf("a click on stop: stopped %d times, expanded %v, cursor %d", stopped, c.Expanded("a"), c.cursor)
	}
	click(10)
	if stopped != 1 || c.Expanded("a") || c.cursor != 0 {
		t.Errorf("a click beside it: stopped %d times, expanded %v, cursor %d", stopped, c.Expanded("a"), c.cursor)
	}
}

// Running a step again clears the failure or warning of the step it's under,
// so the checklist can go on.
func TestChecklistRunAgain(t *testing.T) {
	t.Parallel()

	c, _ := clockedList(Step{Key: "g", Steps: []Step{{Key: "a"}, {Key: "b"}}}, Step{Key: "c"})
	c.Start("a")
	c.Fail("g", errors.New("timed out"))
	if !c.Stopped() || c.State("g") != StepFailed {
		t.Fatalf("failed: stopped %v, %s", c.Stopped(), c.State("g"))
	}
	c.Start("a")
	c.Done("a")
	c.Start("b")
	c.Done("b")
	if got := states(c, "g", "a", "b") + " " + strconv.FormatBool(c.Stopped()); got != "g=done a=done b=done false" {
		t.Errorf("run again: %s", got)
	}
	if c.Err("g") != "" {
		t.Errorf("the step it's under kept why it failed: %q", c.Err("g"))
	}

	// A failed step that SetSteps removed doesn't keep the checklist
	// stopped.
	c.Start("c")
	c.Fail("c", nil)
	c.SetSteps(Step{Key: "d"})
	if k, ok := c.Next(); c.Stopped() || !ok || k != "d" {
		t.Errorf("after SetSteps: stopped %v, Next() = %q, %v", c.Stopped(), k, ok)
	}
}

// A focused checklist without steps handles keys without panicking.
func TestChecklistEmpty(t *testing.T) {
	t.Parallel()

	c := NewChecklist()
	c.Focus()
	for _, code := range []rune{tea.KeyEnter, tea.KeyDown, tea.KeyRight, tea.KeyLeft, tea.KeyPgUp} {
		c.HandleKey(tea.KeyPressMsg{Code: code})
	}
	if got := plain(c, 20, 2); got != "" {
		t.Errorf("drew %q", got)
	}
}
