// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// everything turns on all that a view can show.
func everything(v *View) *View {
	who := []string{"ana 2d", "marek 1y"}
	return v.Title("greet.go").Info("Go").Diagnostics(problems()...).Search(mustMatch("no")).
		Guides(AllGuides).Whitespace(AllWhitespace).HighlightLines(Lines{From: 10, To: 11, Tone: style.Success}).
		BlameAt(LineBlame).Blame(func(line int) string { return who[line/5%2] }).
		Bars(func(line int) Bar { return Bar(line % int(bars)) }).
		Minimap(MinimapBeside)
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	const text = src + "\x1b[31mred\u202e \xe9\n\ttrailing  \t\n"
	for name, tm := range terminals() {
		for _, size := range [][2]int{{90, 20}, {48, 12}} {
			for _, boxed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%dx%d/boxed=%v", name, size[0], size[1], boxed), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], text)
					everything(p.v).Boxed(boxed)
					p.v.Next(bloom.Pos{Line: 8}, nil)
					p.v.ScrollTo(bloom.ViewportPos{})
					p.draw()
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestVariantSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(v *View) *View{
		"numbers": func(v *View) *View { return v },
		"blame": func(v *View) *View {
			return v.BlameAt(LineBlame).Blame(func(int) string { return "ana 2d" })
		},
		"coverage": func(v *View) *View {
			return v.Bars(func(line int) Bar { return []Bar{Covered, Partial, Uncovered}[line%3] })
		},
		"plain":        func(v *View) *View { return v.Numbers(NoNumbers).HideScrollbar(true) },
		"wrapped":      func(v *View) *View { return v.Wrap(true).Diagnostics(problems()...) },
		"minimap over": func(v *View) *View { return v.Minimap(MinimapOver) },
		"find": func(v *View) *View {
			_ = v.OpenFind().Find(Query{Text: "no", Word: true}, nil)
			return v.Selected(bloom.Range{Anchor: bloom.Pos{Line: 6, Col: 5}, Head: bloom.Pos{Line: 8, Col: 3}}).
				Foot(bloom.Text("NORMAL"), bloom.Text("7:12"))
		},
		"replace": func(v *View) *View {
			v.OnReplace(func(bool, string) tea.Cmd { return nil }).OpenReplace()
			_ = v.Find(Query{Text: "(", Regexp: true}, nil)
			return v.Boxed(true).Foot(nil, bloom.Text(" 7:12 "))
		},
		"folds": func(v *View) *View {
			v.Folding(true).Guides(AllGuides).Diagnostics(problems()...).Fold(7)
			return v
		},
		"below": func(v *View) *View {
			return v.MessagesBelow(true).Diagnostics(append(problems(), Diagnostic{
				From: bloom.Pos{Line: 1}, To: bloom.Pos{Line: 1, Col: 3}, Tone: style.Warning, Source: "vet",
				Message: "this one has more to say, which doesn't all fit beside the code and goes on below",
			})...)
		},
		"caret": func(v *View) *View {
			at := bloom.Range{Anchor: bloom.Pos{Line: 7, Col: 11}, Head: bloom.Pos{Line: 7, Col: 11}}
			return v.Caret(&at, nil).Numbers(Relative).Messages(CaretMessages)
		},
	} {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				w := 62
				if name == "wrapped" {
					w = 30
				}
				p := newPage(terminals()[term], w, 12, src)
				p.v = set(p.v)
				p.draw()
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}
