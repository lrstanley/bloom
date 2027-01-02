// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// tagsTerm is a program with a field for tags, which steep drives through
// a terminal. The line at the bottom shows its state.
type tagsTerm struct {
	ui    *bloom.Root
	focus *bloom.Focus
	m     *Tags
	w, h  int
}

func (a *tagsTerm) Init() tea.Cmd { return nil }

func (a *tagsTerm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	if msg, ok := msg.(tea.WindowSizeMsg); ok {
		a.w, a.h = msg.Width, msg.Height
	}
	mcmd, _ := a.m.Update(msg, a.ui.Frame())
	return a, tea.Batch(cmd, mcmd)
}

func (a *tagsTerm) View() tea.View {
	selected := ""
	if a.m.sel >= 0 {
		selected = a.m.tags[a.m.sel].text
	}
	return a.ui.ViewSize(a.w, a.h, bloom.Column(
		bloom.Fixed(1, bloom.Row(bloom.Fixed(5, bloom.Text("other").ID("other").Focusable()))),
		bloom.Auto(bloom.Row(bloom.Fixed(44, a.m))),
		bloom.Fill(nil),
		bloom.Fixed(1, bloom.Text("tags "+strings.Join(a.m.Value(), "+")+"; text "+a.m.Text()+
			"; selected "+selected+"; focus "+string(a.focus.Current())+";")),
	))
}

func driveTags(t *testing.T, m *Tags, opts ...bloom.Option) *steep.Harness {
	t.Helper()
	fc := &bloom.Focus{}
	m.SetID("topics").FocusFrom(fc).Look(Boxed)
	h := steep.NewHarness(t, &tagsTerm{ui: bloom.New(append(opts, bloom.WithFocus(fc))...), focus: fc, m: m},
		steep.WithWindowSize(64, 16), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	return h
}

// stillClock stops the clock that tells a double click from two clicks, so that two
// clicks are always quick, also on a slow machine.
func stillClock() bloom.Option {
	return bloom.WithClock(func() time.Time { return time.Unix(0, 0) })
}

func TestTagsMouse(t *testing.T) {
	t.Parallel()

	h := driveTags(t, NewTags(topics()...).SetValue([]string{"one", "two", "three"}))
	h.Wait("tags one+two+three; text ; selected ; focus ;")

	// A click on the mark removes the tag, and focuses the field.
	h.Locate(reel.Contains("[one ×]")).Offset(5, 0).LeftClick()
	h.Wait("tags two+three; text ; selected ; focus topics;")

	// A click on a tag selects it, and the keys then act on it.
	h.Locate(reel.Contains("[two")).Offset(1, 0).LeftClick()
	h.Wait("selected two;")
	h.Key("right").Wait("selected three;").Key("delete").Wait("tags two;")

	// A click on the rest of the field opens the menu, and one on an option
	// adds it.
	h.Key("esc").Wait("selected ;")
	h.Locate(reel.Contains("[two ×]")).Offset(20, 0).LeftClick()
	h.Wait("lipgloss-table")
	h.Locate(reel.Contains("lipgloss-table")).LeftClick()
	h.Wait("tags two+lipgloss-table;").WaitNot("4,102")

	// Leaving makes a tag of what's typed.
	h.Type("four").Wait("text four;")
	h.Locate(reel.Contains("other")).LeftClick()
	h.Wait("tags two+lipgloss-table+four; text ; selected ; focus other;")
}

func TestTagsMouseEdits(t *testing.T) {
	t.Parallel()

	// A double click edits a tag in its place. A click on another tag makes a tag
	// of the text first.
	h := driveTags(t, NewTags().SetValue([]string{"one", "two", "three"}), stillClock())
	two := h.Locate(reel.Contains("[two"))
	two.Offset(1, 0).LeftClick()
	two.Offset(1, 0).LeftClick()
	h.Wait("tags one+three; text two;")
	h.Type("s").Wait("text twos;")
	h.Locate(reel.Contains("[three")).Offset(1, 0).LeftClick()
	h.Wait("tags one+twos+three; text ; selected three; focus topics;")
}

func TestTagsMouseRemovesQuickly(t *testing.T) {
	t.Parallel()

	// Each click on the mark in the same place removes a tag, however quick.
	h := driveTags(t, NewTags().SetValue([]string{"one", "two", "six"}), stillClock())
	mark := h.Locate(reel.Contains("[one ×]")).Offset(5, 0)
	mark.LeftClick()
	h.Wait("tags two+six;")
	mark.LeftClick()
	h.Wait("tags six; text ;")
}

func TestTagsMouseDisabled(t *testing.T) {
	t.Parallel()

	h := driveTags(t, NewTags().SetValue([]string{"one"}).Disabled(true))
	h.Locate(reel.Contains("[one")).Offset(1, 0).LeftClick()
	h.Locate(reel.Contains("other")).LeftClick()
	h.Wait("tags one; text ; selected ; focus other;")
}
