// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
)

// term is a program around a board, for steep to drive through a terminal. The
// line under it says where the cursor is and what the board last sent.
type term struct {
	ui    *bloom.Root
	focus bloom.Focus
	board *Model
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
	case DropMsg:
		a.last = "dropped " + msg.Key + " in " + msg.Column
	case FoldMsg:
		a.last = "folded " + msg.Column + msg.Lane
	}
	return a, cmd
}

func (a *term) View() tea.View {
	status := bloom.Text("on " + a.board.Cursor().Key + " | " + a.last)
	return a.ui.ViewSize(a.w, a.h, bloom.Column(bloom.Fill(a.board), bloom.Fixed(1, status)))
}

// drive runs m, with the model's focus on it, in a terminal. The program quits
// when the test ends.
func drive(t *testing.T, m *Model) *steep.Harness {
	t.Helper()
	a := &term{board: m}
	a.ui = bloom.New(bloom.WithFocus(&a.focus))
	m.SetID("board").FocusFrom(&a.focus).Focus()
	h := steep.NewHarness(t, a, steep.WithWindowSize(110, 30), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	h.Wait("on rate |")
	return h
}

func TestMouse(t *testing.T) {
	t.Parallel()
	h := drive(t, sample().SetLanes(lanes()...))
	h.Locate(reel.Contains("Retry failed")).LeftClick()
	h.Wait("on retry | activated retry")
	h.Locate(reel.Contains("Retry failed")).LeftDrag(h.Locate(reel.Contains("Typos")))
	h.Wait("on retry | dropped retry in done")
	h.Locate(reel.Contains("Done")).LeftClick()
	h.Wait("| folded done").WaitNot("Typos")
	h.Locate(reel.Contains("▸ 3")).LeftClick()
	h.Wait("Typos")
	h.Locate(reel.Contains("▾ Platform")).LeftClick()
	h.Wait("| folded platform").WaitNot("Fix the login")
}

func TestMouseWheel(t *testing.T) {
	t.Parallel()
	h := drive(t, New(columns()...).SetItems(append([]Item{{Key: "rate", Title: "first", Column: "todo"}}, big("todo", 30)...)...))
	h.Locate(reel.Contains("first")).Wheel(vt.MouseWheelDown)
	h.WaitNot("first").Wait("on rate |")
	h.Locate(reel.Contains("todo2")).Wheel(vt.MouseWheelUp)
	h.Wait("first")
}
