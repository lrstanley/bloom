// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
)

// term is a program around cards, for steep to drive through a terminal. The
// line under them says where the cursor is and what they last sent.
type term struct {
	ui    *bloom.Root
	focus bloom.Focus
	cards *Model
	w, h  int
	last  string
}

func (a *term) Init() tea.Cmd { return nil }

func (a *term) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case ActivateMsg:
		a.last = "activated " + msg.Key
	case SelectMsg:
		a.last = "selected " + strings.Join(msg.Keys, ",")
	case actionMsg:
		a.last = msg.action + " " + msg.key
	}
	return a, cmd
}

func (a *term) View() tea.View {
	status := bloom.Text("on " + cursorKey(a.cards) + " | " + a.last)
	return a.ui.ViewSize(a.w, a.h, bloom.Column(bloom.Fill(a.cards), bloom.Fixed(1, status)))
}

// drive runs m, with the model's focus on it, in a terminal. The program quits
// when the test ends.
func drive(t *testing.T, m *Model) *steep.Harness {
	t.Helper()
	a := &term{cards: m}
	a.ui = bloom.New(bloom.WithFocus(&a.focus))
	m.SetID("cards").FocusFrom(&a.focus).Focus()
	h := steep.NewHarness(t, a, steep.WithWindowSize(80, 24), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	h.Wait("on gw |")
	return h
}

func TestMouse(t *testing.T) {
	t.Parallel()
	h := drive(t, New(services()))
	h.Locate(reel.Contains("billing-worker")).LeftClick()
	h.Wait("on billing | activated billing")
	// A disabled card takes the cursor, but isn't activated.
	h.Locate(reel.Contains("api-mock")).LeftClick()
	h.Wait("on mock | activated billing")
	// The wheel goes a line at a time.
	h.Locate(reel.Contains("api-gateway")).Wheel(vt.MouseWheelUp)
	h.Wait("on gw |")
}

func TestMouseActions(t *testing.T) {
	t.Parallel()
	h := drive(t, New(services()).Actions(action("edit", "e")))
	// The pointer shows the actions of the card it's over. A click on one moves
	// the cursor to that card, and runs only the action.
	h.Locate(reel.Contains("auth-service")).Hover()
	h.Wait("open  edit")
	h.Locate(reel.Contains("open  edit")).Offset(6, 0).LeftClick()
	h.Wait("on auth | edit auth")
	h.Locate(reel.Contains("enter open")).LeftClick()
	h.Wait("on auth | activated auth")
}

func TestMouseMarks(t *testing.T) {
	t.Parallel()
	h := drive(t, New(services()).Selection(SelectMultiple).Title("Services").Actions(action("edit", "e")))
	h.Locate(reel.Contains("api-gateway")).LeftDrag(h.Locate(reel.Contains("billing-worker")))
	h.Wait("3 selected").Wait("on billing |")
	// An action doesn't mark the card it's on.
	h.Locate(reel.Contains("web-next")).Hover()
	h.Wait("open  edit")
	h.Locate(reel.Contains("open  edit")).Offset(6, 0).LeftClick()
	h.Wait("on web | edit web").Wait("3 selected")
}

// With one card to a line, the wheel goes a card at a time too.
func TestMouseWheelOneToALine(t *testing.T) {
	t.Parallel()
	h := drive(t, New(services()).CardWidth(0, 0))
	h.Locate(reel.Contains("api-gateway")).Wheel(vt.MouseWheelDown)
	h.Wait("on auth |")
}
