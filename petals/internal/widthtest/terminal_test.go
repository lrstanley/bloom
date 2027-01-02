// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package widthtest_test

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/internal/widthtest"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep"
)

// petal is what a program draws and sends messages to.
type petal interface {
	bloom.Child
	Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
}

// program draws a petal in a box, over a row with the keys pressed so far. Its
// changes give Bubble Tea a reason to turn grapheme clustering on.
type program struct {
	ui     *bloom.Root
	petal  petal
	dialog *overlay.Dialog
	keys   string
	w, h   int
}

func (*program) Init() tea.Cmd { return nil }

func (m *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.KeyPressMsg:
		m.keys += msg.String() + "."
		if msg.String() == "f1" {
			cmds = append(cmds, m.dialog.Open())
		}
	}
	cmd, done := m.dialog.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	if !done {
		cmd, _ = m.petal.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *program) View() tea.View {
	box := bloom.Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), bloom.Column(
		bloom.Fill(m.petal),
		bloom.Fixed(1, bloom.Text("keys: "+m.keys)),
	))
	v := m.ui.ViewSize(m.w, m.h, m.dialog.Attach(box))
	v.AltScreen = true
	return v
}

// TestTerminal runs petals in a terminal without grapheme clustering, where an
// emoji is one cell wide, and in one with it, where it's two. They have to look
// as they do with a character that's that wide in every terminal.
func TestTerminal(t *testing.T) {
	t.Parallel()

	type row struct{ name, note string }
	tests := []struct {
		name string
		keys []string
		new  func(heart string) petal
	}{
		{"list", []string{"down", "down"}, func(heart string) petal {
			m := list.New(list.Items{
				{Key: "a", Title: heart + " one " + heart, Detail: heart + " detail", Badge: heart + " new"},
				{Key: "b", Title: heart + " two", Detail: "some words " + heart + " that don't fit on a line " + heart},
				{Key: "c", Title: "three", Hint: heart + " 2h"},
			}).Title(heart + " title")
			m.Focus()
			return m
		}},
		{"table", []string{"down"}, func(heart string) petal {
			m := table.New(
				table.NewColumn(heart+" Name", func(r row) string { return r.name }),
				table.NewColumn("Note", func(r row) string { return r.note }),
			).Key(func(r row) string { return r.name }).SetRows([]row{{heart + " a", heart}, {"b", "note " + heart}, {heart + heart, "c"}})
			m.Focus()
			return m
		}},
		// What's typed is measured in Update, to scroll the text.
		{"input", []string{"home", "x", "end", "y", "left", "z"}, func(heart string) petal {
			m := input.NewText().Label(heart + " Name").Prefix(heart).Counter(true).
				SetValue(strings.Repeat(heart+" a long value ", 4))
			m.Focus()
			return m
		}},
		{"editor", []string{"end", "x", "down", "y", "up", "z"}, func(heart string) petal {
			m := editor.New(heart + " one\n" + "two " + heart + heart + " three\n\t" + heart + "\n")
			m.Focus()
			return m
		}},
		{"dialog", []string{"f1", "right"}, func(heart string) petal {
			return list.New(list.Items{{Key: "a", Title: heart + " under the dialog " + heart}})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			draw := func(t *testing.T, heart string, clusters bool) string {
				t.Helper()
				ui := bloom.New()
				st := overlay.DefaultDialogStyles(style.Default().Scope)
				st.Open, st.Close = style.Transition{}, style.Transition{}
				m := &program{ui: ui, petal: tt.new(heart), dialog: overlay.NewDialog(ui, heart+" Delete?").
					SetID("dialog").Styles(st).Text("It's gone " + heart + " for good.").Cancel(heart + " No")}
				h := steep.NewHarness(t, m, steep.WithWindowSize(44, 14), steep.WithTimeout(10*time.Second), steep.WithGraphemeClusters(clusters))
				h.Wait("keys:")
				pressed := "keys: "
				for _, k := range tt.keys {
					pressed += k + "."
					h.Key(k).Wait(pressed)
				}
				return h.WaitSettle().View()
			}
			for _, kind := range []struct {
				name, same string
				clusters   bool
			}{
				{"one cell", widthtest.Plain, false},
				{"two cells", "日", true},
			} {
				t.Run(kind.name, func(t *testing.T) {
					t.Parallel()

					got := draw(t, widthtest.Emoji, kind.clusters)
					if !strings.Contains(got, widthtest.Emoji) {
						t.Fatalf("there's no emoji:\n%s", got)
					}
					if want := draw(t, kind.same, kind.clusters); strings.ReplaceAll(got, widthtest.Emoji, kind.same) != want {
						t.Errorf("the terminal shows\n%s\nwant it as with %q:\n%s", got, kind.same, want)
					}
				})
			}
		})
	}
}
