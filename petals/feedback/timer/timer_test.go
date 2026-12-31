// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestStopwatch(t *testing.T) {
	inTime(t, func(t *testing.T) {
		s := NewStopwatch()
		eq(t, "state", s.State(), Ready)
		eq(t, "toggle while ready", s.Toggle() != nil, true)
		time.Sleep(1550 * time.Millisecond)
		eq(t, "state", s.State(), Running)
		eq(t, "text", s.Text(), "00:01.5")

		s.Toggle()
		time.Sleep(time.Hour)
		eq(t, "state", s.State(), Paused)
		eq(t, "elapsed", s.Elapsed(), 1550*time.Millisecond)
		s.Lap()
		eq(t, "laps while paused", len(s.Laps()), 0)

		s.Resume()
		time.Sleep(time.Second)
		eq(t, "resumed", s.Elapsed(), 2550*time.Millisecond)
		eq(t, "left", s.Left(), 0)
		eq(t, "resume while running", s.Resume() == nil, true)
		eq(t, "add", s.Add(time.Second) == nil, true)
		s.Reset()
		eq(t, "state", s.State(), Ready)
		eq(t, "elapsed", s.Elapsed(), 0)
	})
}

func TestLaps(t *testing.T) {
	inTime(t, func(t *testing.T) {
		s := NewStopwatch()
		s.Start()
		for _, d := range []int{65390, 48290, 71000, 48200} {
			time.Sleep(time.Duration(d) * time.Millisecond)
			s.Lap()
		}
		ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
		got := s.Laps()
		// They add up as they're shown, so what's rounded off goes to the next lap.
		for i, w := range []Lap{
			{Time: ms(65300), Total: ms(65300)},
			{Time: ms(48300), Total: ms(113600), Delta: ms(-17000)},
			{Time: ms(71000), Total: ms(184600), Delta: ms(22700)},
			{Time: ms(48200), Total: ms(232800), Delta: ms(-22800), Best: true},
		} {
			eq(t, "lap", got[i], w)
		}
		got[3].Best = false
		eq(t, "a copy", s.Laps()[3].Best, true)
		s.Start()
		eq(t, "laps after a start", len(s.Laps()), 0)
	})
}

func TestCountdown(t *testing.T) {
	inTime(t, func(t *testing.T) {
		c := New(10 * time.Second)
		c.Start()
		time.Sleep(4500 * time.Millisecond)
		eq(t, "text", c.Text(), "00:06")
		eq(t, "left", c.Left(), 5500*time.Millisecond)
		c.Add(time.Minute)
		eq(t, "text", c.Text(), "01:06")
		c.Pause()
		c.Add(-2 * time.Minute)
		eq(t, "state", c.State(), Done)
		eq(t, "text", c.Text(), "00:00")
		eq(t, "resume when done", c.Resume() == nil, true)
		c.Start()
		time.Sleep(3 * time.Second)
		c.Add(-8 * time.Second)
		eq(t, "state after more than all was taken", c.State(), Done)
		c.Toggle() // from the beginning
		eq(t, "left", c.Left(), 10*time.Second)
		time.Sleep(time.Hour)
		eq(t, "state", c.State(), Done)
		eq(t, "elapsed", c.Elapsed(), 10*time.Second)
		eq(t, "taken from when done", c.Add(-time.Second) == nil, true)

		c.Add(5 * time.Second)
		eq(t, "state", c.State(), Running)
		eq(t, "left", c.Left(), 5*time.Second)
		eq(t, "set", c.Set(3*time.Second).State(), Ready)
		eq(t, "set", c.Left(), 3*time.Second)
		c.Add(time.Second)
		c.Toggle()
		eq(t, "added before the start", c.Left(), 4*time.Second)
	})
}

// TestDone checks that a timer says once that it's done, and when.
func TestDone(t *testing.T) {
	inTime(t, func(t *testing.T) {
		c := New(3 * time.Second)
		time.Sleep(123 * time.Millisecond) // so that it's not in step with the clock
		start := time.Now()
		var at time.Duration
		c.OnDone(func() tea.Cmd { at = time.Since(start); return nil })
		play(c, c.Start(), 10*time.Second)
		eq(t, "done after", at, 3*time.Second)

		c.OnDone(nil)
		_, msgs := play(c, c.Start(), 10*time.Second)
		if len(msgs) != 1 || msgs[0] != (DoneMsg{ID: c.ID()}) {
			t.Errorf("got messages %v", msgs)
		}

		// One that's paused is done if nothing's left of it.
		c.Start()
		c.Pause()
		_, msgs = play(c, c.Add(-time.Minute), time.Second)
		eq(t, "messages", len(msgs), 1)

		e := NewExpiry(time.Now().Add(2 * time.Second))
		_, msgs = play(e, e.Start(), 10*time.Second)
		eq(t, "messages", len(msgs), 1)
		eq(t, "state", e.State(), Done)
		eq(t, "taken from when expired", e.Add(-time.Second) == nil, true)
		_, msgs = play(e, e.Until(time.Now().Add(20*time.Second)), 10*time.Second)
		eq(t, "messages", len(msgs), 0)
		eq(t, "state", e.State(), Running)
	})
}

func TestExpiry(t *testing.T) {
	inTime(t, func(t *testing.T) {
		e := NewExpiry(time.Now().Add(time.Minute))
		time.Sleep(15 * time.Second)
		eq(t, "text", e.Text(), "45s")
		eq(t, "elapsed", e.Elapsed(), 15*time.Second)
		e.Pause().Reset()
		eq(t, "left", e.Left(), 45*time.Second)
		eq(t, "lifetime", e.Lifetime(time.Hour).Elapsed(), time.Hour-45*time.Second)
		e.Add(time.Minute)
		eq(t, "added", e.Left(), 105*time.Second)
		eq(t, "added", e.Elapsed(), time.Hour-45*time.Second)
		eq(t, "keys", len(e.handlers()), 0)
	})
}

// TestTicks checks how often each timer has the program drawn again.
func TestTicks(t *testing.T) {
	inTime(t, func(t *testing.T) {
		count := func(name string, tm *Timer, d time.Duration, least, most int) {
			t.Helper()
			if n, _ := play(tm, tm.Start(), d); n < least || n > most {
				t.Errorf("%s: %d ticks, want %d to %d", name, n, least, most)
			}
		}
		count("clock", New(time.Hour), time.Minute, 59, 61)
		count("tenths", NewStopwatch(), 10*time.Second, 99, 101)
		count("units", NewExpiry(time.Now().Add(50*time.Hour)), time.Hour, 59, 61)
		c := New(time.Minute)
		bloom.Render(20, 1, c) // so that it knows how wide the bar is
		count("with a bar", c, 30*time.Second, 50, 90)

		c.Update(tea.BlurMsg{})
		count("blurred", NewStopwatch(), 10*time.Second, 99, 101)
		s := NewStopwatch()
		s.Update(tea.BlurMsg{})
		count("blurred", s, 10*time.Second, 49, 51)
		s.Update(tea.FocusMsg{})
		count("focused", s, 10*time.Second, 99, 101)

		s.Start()
		n, _ := play(s, s.Pause().Resume(), 0)
		eq(t, "ticks in no time", n, 0)
		s.Pause()
		n, _ = play(s, func() tea.Msg { return tickMsg{t: s, run: s.run - 1} }, time.Second)
		eq(t, "ticks of an earlier run", n, 0)
	})
}

// TestTogether checks that timers that start at different times are drawn together.
func TestTogether(t *testing.T) {
	inTime(t, func(t *testing.T) {
		at := map[time.Time]bool{}
		for range 20 {
			time.Sleep(time.Millisecond)
			tm := New(time.Hour)
			tm.Start()
			at[time.Now().Add(tm.next())] = true
		}
		eq(t, "times to draw at", len(at), 1)
	})
}

// TestMotion checks that the bar moves in between only with full motion.
func TestMotion(t *testing.T) {
	inTime(t, func(t *testing.T) {
		sc := style.New(style.Derive(style.Colors{}, style.DepthTrue), style.WithMotion(anim.Reduced)).Scope
		tm := New(time.Minute).StylesFunc(func(style.Scope) Styles { return StylesFor(sc, feedback.BlockBar, style.Success) })
		bloom.Render(60, 1, tm)
		eq(t, "steps", tm.steps, 0)
		bloom.Render(60, 1, tm.Styles(StylesFor(style.Default().Scope, feedback.BlockBar, style.Success)))
		eq(t, "steps", tm.steps > 60, true)
		bloom.Render(9, 1, tm)
		eq(t, "steps without room for the bar", tm.steps, 0)
		bloom.Render(80, 9, bloom.Column(bloom.Auto(bloom.Row(bloom.Fixed(9, bloom.Text("name")), bloom.Fill(tm)))))
		eq(t, "steps in a layout", tm.steps > 60, true)
	})
}

func TestThresholds(t *testing.T) {
	inTime(t, func(t *testing.T) {
		at := func(tm *Timer, left time.Duration) string {
			tm.Start()
			time.Sleep(tm.total - left)
			d := drawing{reading: tm.read(), st: &Styles{}}
			d.st.Calm.Mark, d.st.Warn.Mark, d.st.Danger.Mark = "calm", "warn", "danger"
			return tm.level(&d).Mark
		}
		for _, tt := range []struct {
			tm   *Timer
			left time.Duration
			want string
		}{
			{New(time.Hour), 61 * time.Second, "calm"},
			{New(time.Hour), 60 * time.Second, "warn"},
			{New(time.Hour), 10 * time.Second, "danger"},
			{New(20 * time.Second), 6 * time.Second, "calm"},
			{New(20 * time.Second), 5 * time.Second, "warn"},
			{New(20 * time.Second), 2 * time.Second, "danger"},
			{New(time.Hour).Thresholds(0, time.Minute), 2 * time.Minute, "calm"},
			{New(time.Hour).Thresholds(0, time.Minute), time.Minute, "danger"},
			{New(time.Hour).Thresholds(0, 0), time.Second, "calm"},
			{NewStopwatch(), 0, "calm"},
		} {
			eq(t, tt.left.String(), at(tt.tm, tt.left), tt.want)
		}
	})
}

// TestKeys checks the keys, what they're called, and that they reach the timer only
// while it has focus.
func TestKeys(t *testing.T) {
	inTime(t, func(t *testing.T) {
		var focus bloom.Focus
		changes := 0
		s := NewStopwatch().FocusFrom(&focus).OnChange(func() tea.Cmd { changes++; return nil })
		ui := bloom.New(bloom.WithFocus(&focus))
		press := func(code rune) {
			ui.Render(40, 5, s)
			ui.Update(tea.KeyPressMsg{Code: code, Text: string(code)})
		}
		labels := func() string {
			var out []string
			for _, a := range s.actions() {
				out = append(out, a.Label)
			}
			return strings.Join(out, " ")
		}
		press(tea.KeySpace)
		eq(t, "state without focus", s.State(), Ready)
		s.Focus()
		eq(t, "labels", labels(), "start")
		press('l')
		press('r')
		press(tea.KeySpace)
		eq(t, "state", s.State(), Running)
		eq(t, "labels", labels(), "pause lap reset")
		press('l')
		eq(t, "laps", len(s.Laps()), 1)
		press(tea.KeySpace)
		eq(t, "state", s.State(), Paused)
		eq(t, "labels", labels(), "resume reset")
		press('r')
		eq(t, "state", s.State(), Ready)
		eq(t, "changes", changes, 4)
		s.Blur()
		eq(t, "focused", s.Focused(), false)

		km := DefaultKeyMap()
		km.Toggle = key.New("timer.toggle", "start or pause", "p")
		c := New(time.Second).KeyMap(km)
		_, ok := c.HandleKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
		eq(t, "handled without focus", ok, false)
		c.Focus()
		_, ok = c.HandleKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
		eq(t, "handled", ok, true)
		time.Sleep(time.Minute)
		eq(t, "label", c.actions()[0].Label, "restart")
	})
}

// TestClickFocuses checks that a click on a control counts when the timer is drawn again
// before the button is up, now with focus, so with the keys beside the controls.
func TestClickFocuses(t *testing.T) {
	inTime(t, func(t *testing.T) {
		var focus bloom.Focus
		ui := bloom.New(bloom.WithFocus(&focus))
		tm := New(time.Minute).Boxed(true).Controls(true).FocusFrom(&focus)
		for y, line := range strings.Split(ansi.Strip(ui.Render(50, 12, tm)), "\n") {
			before, _, ok := strings.Cut(line, "start")
			if !ok {
				continue
			}
			x := ansi.StringWidth(before)
			ui.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			if drawn := ansi.Strip(ui.Render(50, 12, tm)); !strings.Contains(drawn, "space start") {
				t.Fatalf("the press didn't focus it:\n%s", drawn)
			}
			ui.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
		eq(t, "state", tm.State(), Running)
	})
}

// TestClicks checks that the controls do what the keys do.
func TestClicks(t *testing.T) {
	inTime(t, func(t *testing.T) {
		for _, boxed := range []bool{true, false} {
			for _, look := range []Look{Inline, Digits, Ring} {
				s := NewStopwatch().Look(look).Boxed(boxed).Controls(true)
				ui := bloom.New()
				click := func(label string) {
					t.Helper()
					for y, line := range strings.Split(ansi.Strip(ui.Render(50, 12, s)), "\n") {
						if before, _, ok := strings.Cut(line, label); ok {
							x := ansi.StringWidth(before)
							ui.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
							ui.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
							return
						}
					}
					t.Errorf("%v: no %q", look, label)
				}
				click("start")
				click("lap")
				eq(t, "laps", len(s.Laps()), 1)
				click("pause")
				eq(t, "state", s.State(), Paused)
				click("resume")
				click("reset")
				eq(t, "state", s.State(), Ready)
			}
		}
	})
}

// TestBarStays checks that the bar is in the same place whatever the time is.
func TestBarStays(t *testing.T) {
	inTime(t, func(t *testing.T) {
		for name, tm := range terminals() {
			e := NewExpiry(time.Now().Add(20 * time.Minute))
			for range 25 {
				line := ansi.Strip(tm.render(30, 1, e))
				at := strings.IndexFunc(line, func(r rune) bool { return r >= '─' })
				w := 8
				if name == "nocolor" {
					w = 10 // for "!!"
				}
				if at >= 0 { // otherwise its track is a background
					eq(t, name+" "+line, at, w)
				}
				time.Sleep(50 * time.Second)
			}
		}
	})
}

func TestNarrow(t *testing.T) {
	inTime(t, func(t *testing.T) {
		s := NewStopwatch().Look(Digits).Title("Stopwatch").Boxed(true).Controls(true)
		s.Focus()
		s.Start()
		for _, d := range []int{65300, 48200, 71000} {
			time.Sleep(time.Duration(d) * time.Millisecond)
			s.Lap()
		}
		time.Sleep(30500 * time.Millisecond)
		want(t, plain(s, 26, 7), `
╭─ Stopwatch ──────── ● ─╮
│ 03:35.0                │
│ lap 4  00:30.5         │
│ lap 3  01:11.0         │
│ lap 2  00:48.2  best   │
│ lap 1  01:05.3         │
╰── pause · lap · reset ─╯`)
		want(t, plain(s, 20, 5), `
╭─ Stopwatch ── ● ─╮
│ 03:35.0          │
│ lap 4  00:30.5   │
│ … 3 earlier      │
╰──── pause · lap ─╯`)
		want(t, plain(s.MaxLaps(2), 44, 7), `
╭─ Stopwatch ────────────────── ● running ─╮
│ ┌─┐ ╶─┐   ╶─┐ ┌─╴   ┌─┐                  │
│ │ │ ╶─┤ · ╶─┤ └─┐   │ │                  │
│ └─┘ ╶─┘ · ╶─┘ ╶─┘ . └─┘                  │
│ lap 4  00:30.5                           │
│ … 3 earlier                              │
╰────────── space pause · l lap · r reset ─╯`)
		// It draws in any room without going past it.
		for _, tm := range []*Timer{s, New(time.Minute).Title("Session").Controls(true), NewExpiry(time.Now())} {
			for _, look := range []Look{Inline, Digits, Ring} {
				for _, boxed := range []bool{true, false} {
					for w := 1; w < 12; w++ {
						for h := 1; h < 8; h++ {
							got := bloom.Render(w, h, tm.Look(look).Boxed(boxed))
							if ansi.StringWidth(strings.Split(got, "\n")[0]) > w {
								t.Fatalf("%v in %dx%d: %q", look, w, h, got)
							}
						}
					}
				}
			}
		}
	})
}

func BenchmarkLayout(b *testing.B) {
	s := NewStopwatch().Look(Digits).Title("Stopwatch").Boxed(true).Controls(true)
	s.Start()
	for range 1000 {
		s.Lap()
	}
	list := make([]bloom.Child, 0, 30)
	for i := range 30 {
		list = append(list, NewExpiry(time.Now().Add(time.Duration(i)*time.Minute)))
	}
	for name, c := range map[string]bloom.Child{"digits": s, "expiries": bloom.Column(list...)} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			ui := bloom.New()
			for b.Loop() {
				ui.Render(60, 30, c)
			}
		})
	}
}
