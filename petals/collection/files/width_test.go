// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Miller, Tree, Single} {
		for _, w := range []int{110, 64, 24} {
			for name, open := range map[string]func(m *Model) tea.Cmd{
				"browse": func(*Model) tea.Cmd { return nil },
				"jump":   (*Model).Jump,
			} {
				t.Run(look.String()+"/"+name, func(t *testing.T) {
					t.Parallel()
					synctest.Test(t, func(t *testing.T) {
						widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
							m := New(fstest.MapFS{
								"home/a " + heart + " dir/b " + heart + ".go": sized(heart + " text " + heart),
								"home/a " + heart + " dir/c.txt":              sized("plain"),
								"home/d " + heart + " " + heart + ".txt":      sized(heart),
							}).SetID("files").At("home/a "+heart+" dir").Look(look).Multiple(true).Root(heart+" root").Glob("*"+heart+"*", "*.txt")
							m.StylesFunc(func(sc style.Scope) Styles {
								s := StylesFor(sc, look)
								s.Divider = heart
								return s
							})
							finish(m, m.Init())
							finish(m, open(m))
							// What's previewed is read once it's on screen.
							r := bloom.New(bloom.WithWidthMethod(ansi.GraphemeWidth))
							for range 3 {
								r.Render(w, 14, m)
								finish(m, func() tea.Msg { return tea.FocusMsg{} })
							}
							return func() bloom.Child { return m }, nil
						})
					})
				})
			}
		}
	}
}

// sized returns a file with a line of text, and as many bytes whatever that is.
func sized(text string) *fstest.MapFile {
	return file(text + "\n" + strings.Repeat(" ", 40-len(text)))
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
