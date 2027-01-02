// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	// marked puts a heart in the glyphs that are drawn between texts.
	marked := func(heart string) func(sc style.Scope) Styles {
		return func(sc style.Scope) Styles {
			st := DefaultStyles(sc)
			for i := range st.Signs {
				st.Signs[i] = heart
			}
			for i := range st.Bars {
				st.Bars[i] = heart
			}
			st.Tab, st.LineEnd, st.Rule = heart, heart, heart
			st.FoldOpen, st.FoldClosed, st.FoldMore = heart, heart, heart
			st.MessageSign, st.MessageBelow, st.FindSign = heart+" ", heart, heart
			return st
		}
	}
	code := func(heart string) *View {
		s := heart + " {\n\tif " + heart + " == \"" + heart + heart + "\" { // " + heart + " so that it's long enough to wrap " + heart + "\n" +
			"\t\treturn " + heart + "\n\t}\n}\n\nfunc " + heart + "() {\n\tfolded()\n}\n"
		return New(s).SetID("code").Title(heart+" main.go").Info(heart+" info").
			Diagnostics(
				Diagnostic{From: bloom.Pos{Line: 1, Col: strings.Index(strings.Split(s, "\n")[1], "==")}, To: bloom.Pos{Line: 1, Col: 1000}, Tone: style.Danger, Message: heart + " doesn't compare to what's after it " + heart, Source: heart, Code: "E1"},
				Diagnostic{From: bloom.Pos{Line: 2, Col: 2}, To: bloom.Pos{Line: 2, Col: 8}, Tone: style.Warning, Message: heart + " returns too early"},
			)
	}
	for name, with := range map[string]func(v *View, heart string) *View{
		"plain":    func(v *View, _ string) *View { return v },
		"wrapped":  func(v *View, _ string) *View { return v.Wrap(true) },
		"messages": func(v *View, _ string) *View { return v.Messages(AllMessages) },
		"below":    func(v *View, _ string) *View { return v.Messages(AllMessages).MessagesBelow(true).Wrap(true) },
		"blame": func(v *View, heart string) *View {
			return v.Blame(func(int) string { return heart + " ana, 3 days ago" }).BlameAt(LineBlame)
		},
		"marked": func(v *View, heart string) *View {
			v.StylesFunc(marked(heart)).Messages(AllMessages).MessagesBelow(true).Whitespace(AllWhitespace).Guides(AllGuides).
				Bars(func(int) Bar { return Modified }).Folding(true)
			v.Fold(6)
			return v
		},
		"sticky": func(v *View, _ string) *View {
			return v.Sticky(2).ScrollTo(bloom.ViewportPos{Line: 2})
		},
		"minimap": func(v *View, _ string) *View { return v.Minimap(MinimapBeside) },
		"find": func(v *View, heart string) *View {
			v.Wrap(true).OpenFind()
			_ = v.Find(Query{Text: heart}, nil)
			return v
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{80, 40, 21, 14} {
				widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					v := with(code(heart), heart)
					return func() bloom.Child { return v }, func(msg tea.Msg) tea.Cmd {
						cmd, _ := v.Update(msg, nil)
						return cmd
					}
				})
			}
		})
	}
}
