// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// Spinners on a metronome share its beats. Only one beat is on its way at
// a time, whichever spinner asked for it, and beats stop once no spinner
// is spinning.
func TestMetronome(t *testing.T) {
	t.Parallel()

	m := NewMetronome()
	st := DefaultSpinnerStyles(style.Default().Scope)
	a, _ := clocked("a", st)
	b, _ := clocked("b", st)
	a.Metronome(m)
	b.Metronome(m)

	if a.Start() == nil {
		t.Fatal("the first to start asked for no beat")
	}
	if b.Start() != nil {
		t.Error("the second to start asked for a beat, with one on its way")
	}
	if a.metronome() != m || b.metronome() != m {
		t.Error("a spinner given a metronome moves on another")
	}

	beat := beatMsg{m: m, gen: m.gen}
	cmd, used := a.Update(beat)
	if !used || cmd == nil {
		t.Fatalf("the first to see a beat asked for no other: used %v", used)
	}
	if again, seen := b.Update(beat); !seen || again != nil {
		t.Errorf("the second to see a beat: used %v, asked again %v", seen, again != nil)
	}

	// The spinners don't use another metronome's beats.
	other := NewMetronome()
	if _, seen := a.Update(beatMsg{m: other, gen: 1}); seen {
		t.Error("used another metronome's beat")
	}

	// When one spinner finishes, the other keeps the metronome going. It
	// stops once both have. A finished spinner reports a beat as not used,
	// so a parent that stops at the first spinner to use a message still
	// passes the beat to the other.
	a.Finish(Succeeded)
	beat = beatMsg{m: m, gen: m.gen}
	if again, seen := a.Update(beat); seen || again != nil {
		t.Errorf("a finished spinner: used %v, asked again %v", seen, again != nil)
	}
	if again, _ := b.Update(beat); again == nil {
		t.Error("the one still spinning asked for no beat")
	}
	b.Finish(Succeeded)
	beat = beatMsg{m: m, gen: m.gen}
	a.Update(beat)
	b.Update(beat)
	if m.armed() {
		t.Error("the metronome beats on with nothing spinning")
	}
	// The metronome starts again when a spinner does.
	if a.Start() == nil {
		t.Error("starting again asked for no beat")
	}

	// A beat can be lost if it goes to no spinner on the metronome, for
	// example because its spinner is no longer passed messages. After a
	// while the metronome gives up on it, so starting a spinner asks for a
	// new one.
	a.Finish(Succeeded)
	m.armedAt = time.Now().Add(-parkFor - 2*time.Second)
	if a.Start() == nil {
		t.Error("starting again, after a beat that never came back, asked for no beat")
	}
}

// Spinners that weren't given a metronome come to share one once they're
// passed each other's beats. They use the metronome of the first beat
// passed. The metronome left behind is quit, so the beat it had on its way
// brings no message.
func TestMetronomeJoin(t *testing.T) {
	t.Parallel()

	st := DefaultSpinnerStyles(style.Default().Scope)
	a, _ := clocked("a", st)
	b, _ := clocked("b", st)
	a.Start()
	left := b.Start()
	ma, mb := a.metronome(), b.metronome()
	if ma == mb {
		t.Fatal("two spinners share a metronome before either's beat")
	}

	// Pass a's beat to both spinners, as a program does.
	beat := beatMsg{m: ma, gen: ma.gen}
	if _, used := a.Update(beat); !used {
		t.Error("a didn't use its own beat")
	}
	if _, used := b.Update(beat); !used || b.metronome() != ma {
		t.Fatalf("b, passed a's beat: used %v, joined %v", used, b.metronome() == ma)
	}
	if ma.members != 2 || mb.members != 0 {
		t.Errorf("members: %d on a's, %d on b's", ma.members, mb.members)
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- left() }()
	select {
	case msg := <-done:
		if msg != nil {
			t.Errorf("the beat of the metronome left behind brought %T", msg)
		}
	case <-time.After(time.Second):
		t.Error("the beat of the metronome left behind is still on its way")
	}

	// A spinner doesn't move for a later beat of the metronome left behind,
	// or for a beat of a metronome that was given to others.
	if _, used := a.Update(beatMsg{m: mb, gen: mb.gen}); used || a.metronome() != ma {
		t.Error("a moved to the metronome left behind")
	}
	given := NewMetronome()
	a.Update(beatMsg{m: given, gen: 1})
	if a.metronome() != ma {
		t.Error("a joined a metronome given to others")
	}

	// The same happens for a spinner made later whose beat comes first.
	c, _ := clocked("c", st)
	c.Start()
	mc := c.metronome()
	a.Update(beatMsg{m: mc, gen: mc.gen})
	if a.metronome() != mc || ma.members != 1 {
		t.Errorf("a, passed c's beat: joined %v, left on a's %d", a.metronome() == mc, ma.members)
	}
}

// With motion off, a spinner is drawn again only when its time changes. If
// it shows no time, it's never drawn again.
func TestMetronomeStill(t *testing.T) {
	t.Parallel()

	// Beats are due by the real clock, which synctest holds still.
	synctest.Test(t, testMetronomeStill)
}

func testMetronomeStill(t *testing.T) {
	st := DefaultSpinnerStyles(style.Default().Scope)
	st.Motion = anim.Off
	s, _ := clocked("", st)
	s.ShowElapsed(0).Start()
	bloom.Render(4, 1, s)
	if d := s.metronome().dueIn(); d != time.Second {
		t.Errorf("counting its time, the next beat in %s, want a second", d)
	}

	s, _ = clocked("", st)
	s.Start()
	bloom.Render(4, 1, s)
	if d := s.metronome().dueIn(); d != parkFor {
		t.Errorf("with nothing changing, the next beat in %s, want %s", d, parkFor)
	}
}

// The next beat comes when a spinner's frame changes, and not before. In
// between, the spinner is drawn as at the start of its frame. Spinners of
// the same pace change together, however far apart they started.
func TestMetronomePace(t *testing.T) {
	t.Parallel()

	// Beats are due by the real clock, which synctest holds still.
	synctest.Test(t, testMetronomePace)
}

func testMetronomePace(t *testing.T) {
	st := SpinnerStylesFor(truecolor(), Dots)
	a, tick := clocked("", st)
	b := NewSpinner("").Styles(st)
	b.now = a.now
	m := NewMetronome()
	a.Metronome(m).Start()
	first := bloom.Render(2, 1, a)
	tick(30 * time.Millisecond)
	b.Metronome(m).Start()
	tick(20 * time.Millisecond) // 50ms into a's first frame, of 80

	if got := bloom.Render(2, 1, a); got != first {
		t.Errorf("drawn again within its frame: %q, then %q", first, got)
	}
	if d := m.dueIn(); d != 30*time.Millisecond {
		t.Errorf("the next beat in %s, want as the frame turns, 30ms on", d)
	}
	bloom.Render(2, 1, b)
	if d := m.dueIn(); d != 30*time.Millisecond {
		t.Errorf("the next beat in %s once the later spinner is drawn, want 30ms still", d)
	}
}

// The metronome beats less often while the terminal isn't focused.
func TestMetronomeFocus(t *testing.T) {
	t.Parallel()

	m := NewMetronome().FPS(60)
	s, _ := clocked("", DefaultSpinnerStyles(style.Default().Scope))
	s.Metronome(m)
	if _, used := s.Update(tea.BlurMsg{}); used || !m.blurred {
		t.Errorf("blur: used %v, blurred %v", used, m.blurred)
	}
	s.Update(tea.FocusMsg{})
	if m.blurred {
		t.Error("still blurred once focused")
	}
}

// A spinner that isn't laid out holds its beat back, so it costs nothing.
// Once it's laid out, the beat comes when its frame changes. When it's no
// longer laid out, the next beat is held back again.
func TestMetronomeHidden(t *testing.T) {
	t.Parallel()

	s, _ := clocked("", DefaultSpinnerStyles(style.Default().Scope))
	cmd := s.Start()
	if cmd == nil || s.metronome().dueIn() < parkFor-time.Second {
		t.Fatal("never drawn, it doesn't hold its beat back")
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	select {
	case <-got:
		t.Fatal("the beat came while the spinner wasn't drawn")
	case <-time.After(50 * time.Millisecond):
	}

	bloom.Render(4, 1, s) // lay it out
	var beat tea.Msg
	select {
	case beat = <-got:
	case <-time.After(time.Second):
		t.Fatal("the beat didn't come once the spinner was drawn")
	}
	if next, used := s.Update(beat); !used || next == nil {
		t.Fatalf("drawn: used %v, asked for the next %v", used, next != nil)
	}

	// It isn't laid out again, so the next beat is held back.
	if d := s.metronome().dueIn(); d < parkFor-time.Second {
		t.Errorf("hidden, its next beat comes in %s", d)
	}
}

// dueIn returns how long until the beat on its way comes, or 0 if there's
// none. It can still be moved earlier.
func (c *Metronome) dueIn() time.Duration {
	if !c.armed() {
		return 0
	}
	return time.Until(time.Unix(0, c.due.Load()))
}
