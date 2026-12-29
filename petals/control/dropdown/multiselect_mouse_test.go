// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// multiTerm is a program with a multi-select under a field "other", which steep
// drives through a terminal. The line at the bottom says what's picked, how many
// changes were sent, and what has the focus.
type multiTerm struct {
	ui    *bloom.Root
	focus *bloom.Focus
	m     *MultiSelect[string]
	w, h  int
	sent  int
}

func (a *multiTerm) Init() tea.Cmd { return nil }

func (a *multiTerm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case MultiChangeMsg[string]:
		a.sent++
	}
	mcmd, _ := a.m.Update(msg, a.ui.Frame())
	return a, tea.Batch(cmd, mcmd)
}

func (a *multiTerm) View() tea.View {
	return a.ui.ViewSize(a.w, a.h, bloom.Column(
		bloom.Fixed(1, bloom.Row(bloom.Fixed(5, bloom.Text("other").ID("other").Focusable().
			On(on.Click(func() tea.Cmd { return nil }))))),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(38, a.m))),
		bloom.Fill(nil),
		bloom.Fixed(1, bloom.Text("value "+strings.Join(a.m.Value(), ",")+" | sent "+strings.Repeat("i", a.sent)+
			" | focus "+string(a.focus.Current()))),
	))
}

func driveMulti(t *testing.T, m *MultiSelect[string]) *steep.Harness {
	t.Helper()
	fc := &bloom.Focus{}
	m.SetID("multi").FocusFrom(fc)
	h := steep.NewHarness(t, &multiTerm{ui: bloom.New(bloom.WithFocus(fc)), focus: fc, m: m},
		steep.WithWindowSize(60, 18), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	return h
}

func TestMultiMousePicks(t *testing.T) {
	t.Parallel()

	// A click on an option picks it or takes it away, and the menu stays open.
	h := driveMulti(t, NewMultiSelect(parts()...))
	h.Locate(reel.Contains("Choose…")).LeftClick()
	h.Wait("[ ] api").Wait("focus multi")
	h.Locate(reel.Contains("[ ] worker")).LeftClick()
	h.Wait("[x] worker").Wait("value worker | sent i |")
	h.Locate(reel.Contains("[ ] api")).LeftClick()
	h.Wait("value api,worker | sent ii |")

	// The second of two quick clicks counts too.
	h.Locate(reel.Contains("[ ] cron")).LeftClick(reel.Repeat(2))
	h.Wait("value api,worker | sent iiii |")

	// So do the buttons.
	h.Locate(reel.Contains("ctrl+a all")).Offset(8, 0).LeftClick()
	h.Wait("value api,web,worker,cron,db,cache,billing | sent iiiii |")
	h.Locate(reel.Contains("ctrl+a none")).Offset(8, 0).LeftClick()
	h.Wait("value  | sent iiiiii |").Wait("Choose…")

	// A click on the search leaves the menu open, and one on the field closes it.
	h.Locate(reel.Contains("filter…")).LeftClick()
	h.Type("we").WaitNot("[ ] api").Wait("focus multi")
	h.Locate(reel.Contains("Choose…")).LeftClick()
	h.WaitNot("[ ] web")
}

func TestMultiMouseDrag(t *testing.T) {
	t.Parallel()

	h := driveMulti(t, NewMultiSelect(parts()...).Max(3))
	h.Locate(reel.Contains("Choose…")).LeftClick()
	h.Wait("[ ] web")
	h.Locate(reel.Contains("[ ] web")).LeftDrag(h.Locate(reel.Contains("[ ] cache")))
	h.Wait("value web,worker,cron |").Wait("3/3")
}

func TestMultiMouseRemoves(t *testing.T) {
	t.Parallel()

	// The mark of a chip removes it, without opening the menu. The badge for those
	// that don't fit opens it, as the rest of the field does.
	m := NewMultiSelect(parts()...).SetValue([]string{"api", "web", "worker", "cron", "db", "cache"})
	h := driveMulti(t, m)
	h.Wait("[+3]")
	h.Locate(reel.Contains("web ×")).Offset(4, 0).LeftClick()
	h.Wait("value api,worker,cron,db,cache | sent i | focus multi").WaitNot("[x]")
	h.Locate(reel.Contains("[+2]")).LeftClick()
	h.Wait("[x] api")
	h.Locate(reel.Contains("api ×")).Offset(4, 0).LeftClick()
	h.Wait("[ ] api").Wait("value worker,cron,db,cache |")
	h.Locate(reel.Contains("other")).LeftClick()
	h.WaitNot("[ ] api").Wait("focus other")
}
