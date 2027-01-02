// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// term is a program with a transfer list, which says what is chosen.
type term struct {
	ui *bloom.Root
	m  *Model
}

func newTerm() *term {
	// The clock stands still, so two clicks are a double click on a slow machine
	// too.
	still := bloom.WithClock(func() time.Time { return time.Unix(0, 0) })
	f := &bloom.Focus{}
	return &term{
		ui: bloom.New(still, bloom.WithFocus(f), bloom.WithTooltips(bloom.Tooltips{Delay: -1})),
		m:  New(tools()).SetValue([]string{"ruff", "shfmt"}).FocusFrom(f),
	}
}

func (a *term) Init() tea.Cmd { return a.ui.Init() }

func (a *term) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	next, _ := a.m.Update(msg, a.ui.Frame())
	return a, tea.Batch(cmd, next)
}

func (a *term) View() tea.View {
	return a.ui.View(bloom.Column(
		bloom.Fill(a.m),
		bloom.Fixed(1, bloom.Text("chosen: "+strings.Join(a.m.Value(), " ")+".")),
	))
}

func TestMouse(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newTerm(), steep.WithWindowSize(80, 14), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	h.Wait("chosen: ruff shfmt.")

	// Clicks mark items, and the > moves them.
	h.Locate(reel.Contains("gofumpt")).LeftClick()
	h.Wait("1/4")
	h.Locate(reel.Contains("prettier")).LeftClick()
	h.Wait("2/4")
	h.Locate(reel.Contains(" >  ")).LeftClick()
	h.Wait("chosen: ruff shfmt gofumpt prettier.").Wait("0/2")

	// A click on the other side moves the focus there, so that the keys work on
	// it.
	h.Locate(reel.Contains("shfmt")).LeftClick()
	h.Wait("1/4")
	h.Key("space")
	h.Wait("0/4")
	h.Key("left")
	h.Wait("chosen: ruff gofumpt prettier.")

	// A drag puts a chosen item in another place.
	ruff := h.Locate(reel.Contains("ruff"))
	ruff.LeftDrag(ruff.Offset(0, 2))
	h.Wait("chosen: gofumpt ruff prettier.")

	// The << takes everything back.
	h.Locate(reel.Contains(" << ")).LeftClick()
	h.Wait("chosen: .").Wait("Nothing chosen")

	// Two clicks move one item.
	golines := h.Locate(reel.Contains("golines"))
	golines.LeftClick()
	golines.LeftClick()
	h.Wait("chosen: golines.")
}

func TestPaste(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newTerm(), steep.WithWindowSize(80, 14), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	h.Wait("chosen: ruff shfmt.")
	h.Locate(reel.Contains("Available")).LeftClick()
	h.Key("/")
	h.Paste("pret")
	h.Wait("1 of 4")
}
