// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	type press func(keys ...string)
	for name, do := range map[string]func(e *Editor, heart string, press press){
		"caret": func(*Editor, string, press) {},
		"note":  func(e *Editor, heart string, _ press) { e.Note(heart+" saved "+heart, style.Success) },
		"ask":   func(e *Editor, heart string, _ press) { e.Ask(heart+" name:", heart, nil) },
		"problem": func(e *Editor, heart string, press press) {
			at := e.Caret()
			e.View().Diagnostics(code.Diagnostic{
				From: bloom.Pos{Line: at.Line, Col: at.Col - 1}, To: at, Tone: style.Danger, Message: heart + " undefined", Source: heart,
			})
			e.Assist(Assist{Hover: func(context.Context, Doc) (string, error) { return heart + " text " + heart, nil }})
			e.Go(bloom.Pos{Line: at.Line, Col: at.Col - 1})
			press("f1")
		},
		"menu": func(e *Editor, heart string, press press) {
			e.Assist(items(
				Completion{Label: heart + "Print", Detail: "func() " + heart, Doc: heart + " prints"},
				Completion{Label: "Print", Detail: heart},
			))
			press(".")
		},
		"call": func(e *Editor, heart string, press press) {
			e.Assist(Assist{SignatureTriggers: "(", Signatures: func(context.Context, Doc, string) (Signatures, error) {
				return Signatures{All: []Signature{{Label: "f(" + heart + " int, b int)", Doc: heart + " doc"}, {}}}, nil
			}})
			press("(")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{76, 40, 24} {
				widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					line := "\t" + heart + heart + " := a"
					e := New(strings.Repeat("\n", 6) + line + "\nend " + heart).SetID("e")
					e.Focus()
					e.Go(bloom.Pos{Line: 6, Col: len(line)})
					var take func(msg tea.Msg)
					take = func(msg tea.Msg) {
						var cmd tea.Cmd
						switch msg := msg.(type) {
						case tea.BatchMsg:
							for _, cmd := range msg {
								if cmd != nil {
									take(cmd())
								}
							}
							return
						case tea.KeyPressMsg:
							cmd, _ = e.HandleKey(msg, e.frame())
						default:
							cmd, _ = e.Update(msg, e.frame())
						}
						if cmd != nil {
							take(cmd())
						}
					}
					pressed := false
					return func() bloom.Child { return e }, func(msg tea.Msg) tea.Cmd {
						take(msg)
						if !pressed {
							pressed = true
							do(e, heart, func(keys ...string) {
								for _, k := range keys {
									strokes, err := key.Parse(k)
									if err != nil {
										t.Fatal(err)
									}
									take(strokes[0].Msg())
								}
							})
						}
						return nil
					}
				})
			}
		})
	}
}

// TestTabWidth checks that a tab key goes to where the next level is drawn.
func TestTabWidth(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 6, "a\n    b\n"+widthtest.Emoji+"‸")
	p.press("tab")
	p.want("a\n    b\n" + widthtest.Emoji + "   ‸")
	p.press("ctrl+z")
	p.take(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
	p.draw()
	p.press("tab")
	p.want("a\n    b\n" + widthtest.Emoji + "  ‸")
}
