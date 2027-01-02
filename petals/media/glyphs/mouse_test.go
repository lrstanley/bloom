// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
)

// term is a program around a picker, for steep to drive through a terminal. The line
// under it says where the cursor is and what was last picked.
type term struct {
	ui     *bloom.Root
	focus  bloom.Focus
	m      *Model
	w, h   int
	picked string
}

func (a *term) Init() tea.Cmd { return nil }

func (a *term) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case PickMsg:
		a.picked = msg.Glyph.Name
	}
	return a, cmd
}

func (a *term) View() tea.View {
	g, _ := a.m.Cursor()
	status := bloom.Text("at " + g.Name + " | picked " + a.picked + ".")
	return a.ui.ViewSize(a.w, a.h, bloom.Column(bloom.Fill(a.m), bloom.Fixed(1, status)))
}

// drive runs m, with the model's focus on it, in a terminal. The program quits when
// the test ends.
func drive(t *testing.T, m *Model, opts ...bloom.Option) *steep.Harness {
	t.Helper()
	a := &term{m: m}
	a.ui = bloom.New(append(opts, bloom.WithFocus(&a.focus))...)
	m.FocusFrom(&a.focus).Focus()
	h := steep.NewHarness(t, a, steep.WithWindowSize(80, 24), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	h.Wait("| picked .")
	return h
}

func TestMouse(t *testing.T) {
	t.Parallel()
	h := drive(t, New(few()...))
	h.Locate(reel.Contains("→")).LeftClick()
	h.Wait("at RIGHT ARROW | picked RIGHT ARROW.")
	// The tabs go to their sets.
	h.Locate(reel.Contains("Marks")).LeftClick()
	h.Wait("at CHECK | picked RIGHT ARROW.")
	// What the keys do can be clicked.
	h.Locate(reel.Contains("enter pick")).LeftClick()
	h.Wait("at CHECK | picked CHECK.")
	h.Locate(reel.Contains("y copy")).LeftClick()
	h.Wait("✓ copied")
}

func TestMouseDoubleClick(t *testing.T) {
	t.Parallel()
	// The clock stands still, so the clicks are a double click on a slow machine too.
	still := bloom.WithClock(func() time.Time { return time.Unix(0, 0) })
	h := drive(t, New(few()...).PickOnDoubleClick(true), still)
	arrow := h.Locate(reel.Contains("→"))
	arrow.LeftClick()
	h.Wait("at RIGHT ARROW | picked .")
	arrow.LeftClick()
	h.Wait("at RIGHT ARROW | picked RIGHT ARROW.")
}

// A click on a glyph that the search doesn't match picks nothing.
func TestMouseDimmed(t *testing.T) {
	t.Parallel()
	h := drive(t, New(few()...).Filter("heavy"))
	h.Wait("at HEAVY LINE")
	h.Locate(reel.Contains("→")).LeftClick()
	h.Key("y").Wait("✓ copied").Wait("| picked .")
}

// The wheel looks around, and leaves the cursor.
func TestMouseWheel(t *testing.T) {
	t.Parallel()
	h := drive(t, New(Symbols()...))
	for range 5 {
		h.Locate(reel.Contains("BOX DRAWINGS")).Offset(0, -6).Wheel(vt.MouseWheelDown)
	}
	h.Wait("⣿").Wait("at BOX DRAWINGS LIGHT HORIZONTAL |")
	h.Key("right")
	h.Wait("at BOX DRAWINGS HEAVY HORIZONTAL |").Wait("┏")
}

// The frame that scrolls, or that shows what's found, has the hover and the details of
// the emoji that comes under the pointer. The next one has nothing to correct, which
// would show as a stutter.
func TestPointerScrolls(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(Emoji()...).OnlyMatches(true).OpenFilter())
	step := func(name string, msg tea.Msg) string {
		t.Helper()
		u.m.Update(msg, u.root.Frame())
		u.root.Update(msg)
		got := u.root.Render(u.w, u.h, u.m)
		if again := u.root.Render(u.w, u.h, u.m); again != got {
			t.Fatalf("after %s the next frame differs:\n%s\n\n%s", name, got, again)
		}
		return got
	}
	was := step("a move", tea.MouseMotionMsg{X: 9, Y: 6})
	for range 12 {
		got := step("a step of the wheel", tea.MouseWheelMsg{X: 9, Y: 6, Button: tea.MouseWheelDown})
		if got == was {
			t.Fatal("it didn't scroll")
		}
		was = got
	}
	for _, r := range "wave" {
		step("a letter", tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	for range 4 {
		step("a backspace", tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
}
