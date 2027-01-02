// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(m *Model) tea.Cmd{
		"plain":    func(*Model) tea.Cmd { return nil },
		"matches":  func(m *Model) tea.Cmd { return m.SetQuery("stack") },
		"none":     func(m *Model) tea.Cmd { return m.SetQuery("zzz") },
		"multiple": func(m *Model) tea.Cmd { m.Multiple(true).SetMarked("a", "b"); return nil },
		"boxed":    func(m *Model) tea.Cmd { m.Boxed(true).Multiple(true).SetMarked("a"); return nil },
		"preview": func(m *Model) tea.Cmd {
			m.Preview(func(_ context.Context, it Item) (Preview, error) {
				return Preview{Title: it.Text, Detail: it.Detail, Text: it.Text + "\n" + it.Detail, Numbers: true}, nil
			})
			return m.RefreshPreview()
		},
		"failed": func(m *Model) tea.Cmd {
			return m.Load(func(context.Context, func(...Item)) error { return errors.New("the disk is gone") })
		},
	} {
		for _, w := range []int{90, 40, 22} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := quiet(New(
							Item{Key: "a", Text: heart + " layer/stack.go " + heart, Detail: heart + " 8 kB"},
							Item{Key: "b", Text: heart + heart + " a much longer path to the/stack_test.go " + heart, Detail: heart},
							Item{Key: "c", Text: heart},
						)).SetID("finder").Title(heart + " title").Empty(heart + " empty")
						m.StylesFunc(func(sc style.Scope) Styles {
							s := StylesFor(sc, collection.Bar)
							s.Mark, s.Markable, s.Prompt, s.Rows.Lead = heart, heart, heart, heart
							return s
						})
						finish(m, setup(m))
						// What's previewed is read once it's on screen.
						r := bloom.New(bloom.WithWidthMethod(ansi.GraphemeWidth))
						for range 3 {
							r.Render(w, 12, m)
							finish(m, func() tea.Msg { return tea.FocusMsg{} })
						}
						return func() bloom.Child { return m }, nil
					})
				})
			})
		}
	}
}

// finish runs cmd, and what comes of it.
func finish(m *Model, cmd tea.Cmd) {
	if m.frame == nil {
		m.frame = func() *bloom.Frame { return nil }
	}
	for cmds := []tea.Cmd{cmd}; len(cmds) > 0; cmds = cmds[1:] {
		if cmds[0] == nil {
			continue
		}
		switch msg := cmds[0]().(type) {
		case nil:
		case tea.BatchMsg:
			cmds = append(cmds, msg...)
		default:
			more, _ := m.Update(msg, m.frame())
			cmds = append(cmds, more)
		}
	}
}

func TestClipWidth(t *testing.T) {
	t.Parallel()
	const text = widthtest.Emoji + widthtest.Emoji + " path/stack.go"
	at := len(text) - 1
	wc, _ := clip(text, []int{at}, 10, ansi.WcWidth)
	if want := "…/stack.go"; wc != want {
		t.Errorf("clip = %q, want %q", wc, want)
	}
	if got, _ := clip(text, nil, 16, ansi.WcWidth); got != text {
		t.Errorf("clip cuts a text that fits to %q", got)
	}
	if got, _ := clip(text, nil, 16, ansi.GraphemeWidth); got == text {
		t.Error("clip doesn't cut a text that doesn't fit")
	}
}
