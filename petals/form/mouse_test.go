// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"fmt"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
)

// term is a program with a form, which steep drives through a terminal. The line
// at the bottom says what the form has sent.
type term struct {
	ui    *bloom.Root
	focus *bloom.Focus
	form  *Form
	w, h  int
	last  string
}

func (a *term) Init() tea.Cmd { return a.form.Focus() }

func (a *term) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	next, _ := a.form.Update(msg, a.ui.Frame())
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case SubmitMsg, CancelMsg:
		a.last = fmt.Sprintf("%T", msg)
	}
	return a, tea.Batch(cmd, next)
}

func (a *term) View() tea.View {
	on := "none"
	if r := a.form.current(); r != nil {
		on = r.label
	}
	return a.ui.ViewSize(a.w, a.h, bloom.Column(
		bloom.Fill(a.form),
		bloom.Fixed(1, bloom.Text("on "+on+" | sent "+a.last)),
	))
}

func drive(t *testing.T, m *Form, w, h int) *steep.Harness {
	t.Helper()
	f := &bloom.Focus{}
	m.FocusFrom(f)
	s := steep.NewHarness(t, &term{ui: bloom.New(bloom.WithFocus(f)), focus: f, form: m},
		steep.WithWindowSize(w, h), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { s.QuitProgram() })
	return s
}

func TestMouse(t *testing.T) {
	t.Parallel()

	a := account{terms: true}
	h := drive(t, accountForm(&a), 60, 24)
	h.Wait("on Name")
	h.Locate(reel.Contains("Choose…")).LeftClick()
	h.Wait("Frankfurt").Wait("on Region")
	h.Locate(reel.Contains("Frankfurt")).LeftClick()
	h.WaitNot("Virginia")
	h.Locate(reel.Contains("Create")).LeftClick()
	h.Wait("required").Wait("on Name")
	h.Type("api").Wait("api").WaitNot("required")
	h.Locate(reel.Contains("Cancel")).LeftClick()
	h.Wait("Discard the changes?")
	h.Locate(reel.Contains("Keep editing")).LeftClick()
	h.WaitNot("Discard").Wait("on Name")
	h.Locate(reel.Contains("Create")).LeftClick()
	h.Wait("sent form.SubmitMsg")
}

// A click on a step goes to its page, if the ones before it are valid.
func TestMouseSteps(t *testing.T) {
	t.Parallel()

	var a account
	h := drive(t, accountForm(&a).Wizard(true), 70, 20)
	h.Wait("◉ Basics")
	h.Locate(reel.Contains("Finish")).LeftClick()
	h.Wait("required").Wait("◉ Basics")
	h.Type("api").Wait("api").Sleep(20 * time.Millisecond)
	h.Locate(reel.Contains("Finish")).LeftClick()
	h.Wait("◉ Finish").Wait("I agree")
	h.Locate(reel.Contains("Basics")).LeftClick()
	h.Wait("◉ Basics").Wait("on Name")
}

// The wheel scrolls the fields away from the one with focus, and the next key
// brings it back.
func TestMouseWheel(t *testing.T) {
	t.Parallel()

	a := account{public: true}
	h := drive(t, accountForm(&a), 60, 11)
	h.Wait("on Name").Wait("Basics")
	for range 4 {
		h.Wheel(vt.MouseWheelDown, 10, 4)
	}
	h.Wait("I agree").WaitNot("Basics").Wait("on Name")
	h.Type("x").Wait("Basics")
}
