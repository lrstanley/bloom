// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"errors"
	"strings"
	"testing"

	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	queued := func(m *Model, heart string) {
		m.SetBusy(true)
		m.SetQueue(Message{Text: heart + " also run go vet"}, Message{Text: "then", Attachments: []Attachment{{Name: heart}}})
	}
	for _, look := range Looks() {
		for name, set := range map[string]func(m *Model, heart string){
			"empty": func(*Model, string) {},
			"text": func(m *Model, heart string) {
				m.SetText(heart + " text that wraps, with " + heart + " in some of its words").SetErr(errors.New(heart + " failed"))
			},
			"note": func(m *Model, heart string) {
				m.SetNote(heart + " a note that says more than there's room for " + heart)
			},
			"queue":    queued,
			"disabled": func(m *Model, heart string) { queued(m, heart); m.Disabled(true) },
			"menu": func(m *Model, heart string) {
				m.SetText(heart + heart + " ")
				m.HandleKey(press('/'), nil)
			},
		} {
			t.Run(look.String()+"/"+name, func(t *testing.T) {
				t.Parallel()
				for _, w := range []int{80, 44, 26} {
					widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						s := StylesFor(style.Default().Scope, look)
						s.Float.Open = style.Transition{}
						s.Marker, s.MarkerRest, s.ModeMark, s.Remove, s.AttachmentMark = heart+" ", "  ", heart, heart, heart
						s.List.Rows.Lead = heart + " "
						commands := Commands(
							Item{Name: heart + "compact", Detail: heart + " free context", Args: []Arg{{Name: heart}}},
							Item{Name: "clear", Detail: "start over"},
						)
						commands.Title = heart + " commands"
						m := New().SetID("p").Styles(s).Sources(commands).Placeholder(heart+" a placeholder that's too long for it "+heart).
							Badge(heart+" badge").Modes(Mode{heart + "plan", style.Info}, Mode{heart + "edit", style.Primary}).
							Counter(func(string) string { return heart + "12" }).
							Attach(Attachment{Name: heart + ".go"}, Attachment{Name: "trace.png", Mark: heart})
						set(m, heart)
						view := func() bloom.Child { return bloom.Column(bloom.Fill(nil), bloom.Auto(m)) }
						return view, func(msg tea.Msg) tea.Cmd { cmd, _ := m.Update(msg, nil); return cmd }
					})
				}
			})
		}
	}
}

// TestMenuMoves checks that the menu stays above what it completes once the terminal reports how it
// measures text.
func TestMenuMoves(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press(strings.Repeat(widthtest.Emoji, 3) + " /")
	before := a.draw()
	a.send(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
	at := func(screen string) int {
		for line := range strings.Lines(screen) {
			if left, _, ok := strings.Cut(line, "/compact"); ok {
				return ansi.StringWidth(left)
			}
		}
		t.Fatalf("there's no menu:\n%s", screen)
		return 0
	}
	if was, is := at(before), at(a.draw()); is != was+3 {
		t.Errorf("the menu was at column %d, and is at %d now that the text before it is 3 cells wider", was, is)
	}
}
