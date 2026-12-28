// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// term is a program that steep drives through a terminal. It has a toolbar of
// buttons with menus, and under it, one of toggles. The last line says what
// the user did last.
//
// The program runs separately from the tests, so they read it only from the
// screen.
type term struct {
	ui    *bloom.Root
	focus *bloom.Focus
	bars  []*Model
	last  string
}

func newTerm() *term {
	f := &bloom.Focus{}
	return &term{
		ui:    bloom.New(bloom.WithFocus(f), bloom.WithTooltips(bloom.Tooltips{Delay: -1})),
		focus: f,
		bars:  []*Model{New(merge()...).FocusFrom(f), New(format()...).Look(Icons).FocusFrom(f)},
		last:  "ready",
	}
}

func (a *term) Init() tea.Cmd { return a.ui.Init() }

func (a *term) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{a.ui.Update(msg)}
	switch msg := msg.(type) {
	case PressMsg:
		a.last = "pressed " + msg.Item.ID
		if msg.Item.On {
			a.last += " on"
		}
	case menu.PickMsg:
		a.last = "picked " + msg.Item.ID
	}
	for _, m := range a.bars {
		cmd, _ := m.Update(msg, a.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return a, tea.Batch(cmds...)
}

func (a *term) View() tea.View {
	return a.ui.View(bloom.Column(
		bloom.Auto(a.bars[0]),
		bloom.Auto(a.bars[1]),
		bloom.Fill(nil),
		bloom.Fixed(1, bloom.Text("last: "+a.last)),
	))
}

func drive(t *testing.T, w int) *steep.Harness {
	t.Helper()
	h := steep.NewHarness(t, newTerm(), steep.WithWindowSize(w, 16), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	return h.Wait("last: ready")
}

func TestMousePress(t *testing.T) {
	t.Parallel()

	h := drive(t, 60)
	h.Locate(reel.Contains(" I ")).LeftClick()
	h.Wait("last: pressed italic on")
	h.Locate(reel.Contains(" I ")).LeftClick()
	h.WaitNot("italic on")

	// A click anywhere in the height of an outlined item presses it.
	h.Locate(reel.Contains("Merge")).Offset(0, 1).LeftClick()
	h.Wait("last: pressed merge")

	// The click moved the focus there, so the keys go on from it.
	h.Key("right").Key("right").Key("enter").Wait("Draft")
	h.Key("esc").WaitNot("Draft")
}

func TestMouseMenu(t *testing.T) {
	t.Parallel()

	h := drive(t, 60)
	h.Locate(reel.Contains(" ▾ │")).Offset(1, 0).LeftClick()
	h.Wait("Rebase and merge")
	h.Locate(reel.Contains("Rebase")).LeftClick()
	h.Wait("last: picked rebase").WaitNot("Rebase")

	// A click on the ▾ closes the menu too. A click on another item closes it
	// and opens the other's.
	arrow := h.Locate(reel.Contains(" ▾ │")).Offset(1, 0)
	arrow.LeftClick()
	h.Wait("Rebase")
	arrow.LeftClick()
	h.WaitNot("Rebase")
	arrow.LeftClick()
	h.Wait("Rebase")
	h.Locate(reel.Contains("More")).LeftClick()
	h.Wait("Draft").WaitNot("Rebase")
}

func TestMouseMore(t *testing.T) {
	t.Parallel()

	h := drive(t, 17)
	h.Locate(reel.Contains("»")).LeftClick()
	h.Wait("▎ More")
	h.Resize(60, 16).WaitNot("▎").Wait("More ▾")
}

func TestMouseTooltip(t *testing.T) {
	t.Parallel()

	h := drive(t, 60)
	h.Locate(reel.Contains(" U ")).Hover()
	h.Wait("Underline  ctrl+u")
	h.Locate(reel.Contains("last:")).Hover()
	h.WaitNot("Underline")
}
