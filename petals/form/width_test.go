// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"errors"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(m *Form, heart string){
		"beside": func(m *Form, _ string) { m.Labels(Beside) },
		"above":  func(m *Form, _ string) { m.Labels(Above) },
		"framed": func(m *Form, _ string) { m.Framed(true) },
		"failed": func(m *Form, heart string) { m.SetErr(errors.New(heart + " no")) },
		"asking": func(m *Form, _ string) { m.Framed(true).asking = true },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{80, 44, 30} {
				widthtest.Check(t, w, 24, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := New(
						Field(heart+" The name "+heart, input.NewText()).Required().Help(strings.Repeat(heart+" help ", 12)+heart),
						Section("More "+heart,
							Field("City", dropdown.New(dropdown.Option[string]{Value: "a", Label: heart + " Ams"})),
							Field("Fast", control.NewCheckbox(heart+" faster")),
						),
						Note(strings.Repeat(heart+" note ", 20)+heart),
					).SetID("form").Title(heart + " Deploy").SubmitLabel(heart + " Save").CancelLabel("No " + heart).
						Words(Words{Unsaved: heart + " Discard them?", Discard: heart + " Discard", Keep: "Keep " + heart}).StylesFunc(func(sc style.Scope) Styles {
						st := DefaultStyles(sc)
						st.Required, st.Dirty, st.Rail, st.RailInvalid, st.ErrorMark = heart, heart, heart, heart, heart+" "
						return st
					})
					set(m, heart)
					return func() bloom.Child { return m }, func(msg tea.Msg) tea.Cmd { cmd, _ := m.Update(msg, nil); return cmd }
				})
			}
		})
	}
}

func TestWizardWidth(t *testing.T) {
	t.Parallel()
	for _, framed := range []bool{false, true} {
		for _, w := range []int{80, 40} {
			widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := New(
					Section(heart+" One", Field(heart+" Name", input.NewText())),
					Section("Two "+heart, Field("City", input.NewText())),
				).Wizard(true).Words(Words{Next: heart + " Next", Back: heart + " Back"}).SetID("form").Title(heart + " Deploy").Framed(framed)
				return func() bloom.Child { return m }, nil
			})
		}
	}
}

// The program of Run learns how the terminal measures text.
func TestRunWidth(t *testing.T) {
	t.Parallel()
	r := newRunner(New(Field(widthtest.Emoji+" Name", input.NewText())))
	r.Update(tea.WindowSizeMsg{Width: 60, Height: 10})
	at := func() int {
		r.View()
		f, ok := r.ui.Frame().Rect(r.form.rows[0].c.ID())
		if !ok {
			t.Fatal("the field isn't drawn")
		}
		return f.Min.X
	}
	was := at()
	r.Update(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
	if got := at(); got != was+1 {
		t.Errorf("after the terminal's report, the field is at %d and not at %d:\n%s", got, was+1, strings.TrimSpace(r.View().Content))
	}
}
