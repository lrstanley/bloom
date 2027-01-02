// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// hearts is a document with one of everything, and a heart in all of it.
func hearts(heart string) string {
	return strings.ReplaceAll(`# H A title that is long enough to wrap in most of the widths H

H A paragraph with **H bold**, *H*, `+"`H code`"+`, ~~H~~ and [a H link](https://example.com), which is long enough to wrap H H.

## Second H

- H one
- two H that is long enough to wrap in most of the widths H
  - [ ] H open
  - [x] H done

12. H twelve

> H a quote that is long enough to wrap in most of the widths H

> [!NOTE]
> H a note

`+"```go\nfunc H() { return \"H\" } // a line that is too long for most of the widths H\n\tH\n```"+`

| H name | value |
|:-------|------:|
| H      | 1 H   |
| a long cell with a H in it, and more text | H |

![H a picture](h.png)

---

[^1]: H a footnote
`, "H", heart)
}

func TestWidth(t *testing.T) {
	t.Parallel()
	// marked puts a heart in the glyphs.
	marked := func(heart string) func(sc style.Scope) Styles {
		return func(sc style.Scope) Styles {
			st := DefaultStyles(sc)
			for _, s := range [][]string{st.HeadingMarks, st.HeadingRules, st.Bullets, st.NoteMarks} {
				for i := range s {
					s[i] = heart + " "
				}
			}
			st.CodeMark, st.ImageMark, st.FindSign = heart, heart+" ", heart
			st.TaskOpen, st.TaskDone, st.QuoteBar, st.Divider = heart, heart, heart, heart
			st.CopyText, st.CopiedText = heart+" copy", heart+" copied"
			return st
		}
	}
	for name, with := range map[string]func(v *View, heart string) *View{
		"rich":    func(v *View, _ string) *View { return v },
		"plain":   func(v *View, _ string) *View { return v.Look(Plain).Boxed(true) },
		"marked":  func(v *View, heart string) *View { return v.StylesFunc(marked(heart)) },
		"sidebar": func(v *View, _ string) *View { return v.Sidebar(Left).OpenSidebar(true) },
		"foot": func(v *View, heart string) *View {
			return v.Foot(bloom.Text(heart+" left"), bloom.Text(heart)).MaxWidth(40)
		},
		"find": func(v *View, heart string) *View {
			v.OpenFind()
			_ = v.Find(code.Query{Text: heart})
			return v
		},
		"own": func(v *View, heart string) *View {
			return v.Render(func(b Block) bloom.Child {
				if b.Kind != Code {
					return nil
				}
				return bloom.Text(strings.Repeat(heart+" diagram ", 20) + heart)
			})
		},
		"end": func(v *View, _ string) *View { return v.Follow(true).ScrollToEnd() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, size := range []bloom.Size{{W: 120, H: 70}, {W: 60, H: 100}, {W: 33, H: 120}, {W: 33, H: 12}, {W: 18, H: 200}} {
				widthtest.Check(t, size.W, size.H, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					v := with(New(hearts(heart)).SetID("md").Title(heart+" guide.md").Info(heart+" info"), heart)
					return func() bloom.Child { return v }, func(msg tea.Msg) tea.Cmd {
						cmd, _ := v.Update(msg, nil)
						return cmd
					}
				})
			}
		})
	}
}

func TestContentsWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{60, 20, 10} {
		widthtest.Check(t, w, 8, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			v := New(hearts(heart)).SetID("md")
			return func() bloom.Child {
				return bloom.Row(bloom.Fixed(w/2, v.Contents()), bloom.Fill(v))
			}, nil
		})
	}
}

func TestProseWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{80, 40, 22} {
		widthtest.Check(t, w, 120, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			md := New("")
			m := chat.New().SetID("chat").Format(func(chat.Role) chat.Prose { return md.Prose() }).SetMessages(
				chat.Message{Role: chat.Assistant, Parts: []chat.Part{chat.Text(hearts(heart)), chat.Text(heart + " and more")}},
			)
			return func() bloom.Child { return m }, func(msg tea.Msg) tea.Cmd {
				cmd, _ := m.Update(msg, nil)
				return cmd
			}
		})
	}
}

// TestTextHeight checks that a text is counted to be as tall as it's drawn.
func TestTextHeight(t *testing.T) {
	t.Parallel()
	bold := lipgloss.NewStyle().Bold(true)
	for _, s := range []string{
		"❤️", "❤️❤️❤️ ❤️", "a ❤️ b ❤️ cd", "one two-three four", "averylongword and", "日本語 日本", "👨‍👩‍👧‍👦 family 👨‍👩‍👧‍👦",
		"1️⃣ 2️⃣ 3️⃣", "one\n\ntwo ❤️", "ends with a line\n", "a  b   c    d", bold.Render("❤️ bold") + " and " + bold.Render("❤️❤️❤️"),
	} {
		for w := 1; w < 14; w++ {
			for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
				p := painter{w: w, method: method}
				if got, want := p.textHeight(s), lipgloss.Height(p.render(w, bloom.Text(s))); got != want {
					t.Errorf("%q is %d rows in %d columns, but %d are drawn (method %d)", s, got, w, want, method)
				}
			}
		}
	}
}
