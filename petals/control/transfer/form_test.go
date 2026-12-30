// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer_test

import (
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control/transfer"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

// A form binds its field to the keys of the chosen items, and tab goes through
// both sides on its way to the next field.
func TestForm(t *testing.T) {
	t.Parallel()

	chosen, name := []string{"ruff"}, ""
	m := transfer.New(list.Strings("golines", "ruff", "shfmt"))
	f := form.New(
		form.Field("Formatters", m).Bind(&chosen),
		form.Field("Name", input.NewText()).Bind(&name),
	)
	var focus bloom.Focus
	ui := bloom.New(bloom.WithFocus(&focus))
	f.FocusFrom(&focus)
	draw := func() { ui.Render(80, 24, f) }
	var run func(cmd tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}
		case transfer.ChangeMsg:
			f.Update(msg, ui.Frame())
		}
	}
	press := func(k tea.KeyPressMsg) {
		cmd, _ := ui.Key(k)
		run(cmd)
		draw()
	}
	draw()
	f.Focus()
	draw()
	press(tea.KeyPressMsg{Code: tea.KeyRight})
	if want := []string{"ruff", "golines"}; !slices.Equal(chosen, want) {
		t.Errorf("the form has %q, want %q", chosen, want)
	}
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	press(tab)
	if !m.Focused() || !m.Chosen().Focused() {
		t.Error("tab left the field before its chosen side")
	}
	press(tab)
	if m.Focused() {
		t.Error("tab didn't go to the next field")
	}
}

func TestFormRequired(t *testing.T) {
	t.Parallel()

	var chosen []string
	m := transfer.New(list.Strings("golines", "ruff"))
	f := form.New(form.Field("Formatters", m).Bind(&chosen).Required())
	f.Submit()
	if !strings.Contains(bloom.New().Render(80, 24, f), "required") {
		t.Error("the form took no choice for a required field")
	}
}

// TestFormHeight checks that a field is no taller side by side than its lists.
func TestFormHeight(t *testing.T) {
	t.Parallel()

	m := transfer.New(list.Strings("a", "b", "c", "d", "e", "f"))
	ui := bloom.New()
	ui.Render(80, 0, form.New(form.Field("Letters", m)))
	r, ok := ui.Frame().Rect(m.ID())
	if want := 8; !ok || r.Dy() != want {
		t.Errorf("the field is %d lines tall, want %d", r.Dy(), want)
	}
}
