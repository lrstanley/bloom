// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/internal/widthtest"
	"bloomfx.dev/petals/media/picture"
	tea "charm.land/bubbletea/v2"
)

// hearts is a conversation with one of everything, and a heart in all of it.
func hearts(heart string) []Message {
	long := heart + " a text with a " + heart + " that is long enough to wrap in most widths, " + heart + heart + "\n\nand a second paragraph " + heart
	tool := func(kind Kind, status Status) Tool {
		return Tool{
			Kind: kind, Name: heart + "Tool", Arg: heart + " an argument that is long enough to be cut " + heart, Status: status, Note: heart + " a note",
			Output: strings.Repeat(heart+" a line of output that is long enough to wrap "+heart+"\n", 12), Took: 2 * time.Second,
		}
	}
	read := tool(Read, Done)
	read.File, read.Line = heart+".go", 98
	edit := tool(Edit, Done)
	edit.Output, edit.Diff = "", []diff.File{diff.Compare(heart+".go", heart+".go", "a "+heart+"\n", heart+" b that is long enough to wrap in most of the widths "+heart+"\n")}
	return []Message{
		{Role: System, Time: noon, Parts: []Part{Text(long)}},
		{Role: User, Name: heart + " ana", Time: noon, Parts: []Part{Text(long)}},
		{Role: Assistant, Name: heart + " claude", Time: noon.Add(time.Minute), Parts: []Part{
			Reasoning{long, 4 * time.Second},
			read, tool(Search, Done), tool(List, Done),
			Text(long),
			tool(Run, Failed), tool(Other, Canceled), edit,
			Notice{heart + " a notice " + heart, style.Warning},
			Widget{Child: bloom.Text(strings.Repeat(heart+" widget ", 20) + heart), Text: "a widget"},
			Image{picture.New(image.NewRGBA(image.Rect(0, 0, 40, 20))).Alt(heart + " a cat")},
			Text(heart),
		}},
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()
	// marked puts a heart in the glyphs.
	marked := func(heart string) func(sc style.Scope) Styles {
		return func(sc style.Scope) Styles {
			st := DefaultStyles(sc)
			for i := range st.Roles {
				st.Roles[i].Rail.Text, st.Roles[i].Mark.Text = heart, heart
			}
			for i := range st.Status {
				st.Status[i].Text = heart
			}
			for _, g := range []*Glyph{&st.Copy, &st.Copied, &st.Fold, &st.Unfold, &st.Bar, &st.NoticeLine, &st.Cursor, &st.PinMark} {
				g.Text = heart
			}
			st.LatestMark, st.FindSign = heart, heart
			return st
		}
	}
	shown := func(d Detail, g Group) func(m *Model, _ string) {
		return func(m *Model, _ string) {
			o := plainOptions()
			o.Tools, o.ToolsBy, o.Diffs, o.Reasoning, o.Group = d, nil, d, d, g
			o.Scrollbar, o.Pin = true, true
			m.SetOptions(o)
		}
	}
	for name, with := range map[string]func(m *Model, heart string){
		"plain":    func(*Model, string) {},
		"brief":    shown(Brief, Together),
		"preview":  shown(Preview, Lookups),
		"full":     shown(Full, Apart),
		"marked":   func(m *Model, heart string) { shown(Preview, Apart)(m, heart); m.StylesFunc(marked(heart)) },
		"find":     func(m *Model, heart string) { m.OpenFind(); _ = m.Find(code.Query{Text: heart}) },
		"scrolled": func(m *Model, heart string) { shown(Full, Apart)(m, heart); m.ScrollTo(2); m.Scroll(3) },
		"writing": func(m *Model, heart string) {
			m.Working(heart + " thinking")
			e := m.Start(Message{Role: Assistant, Name: heart, Time: noon})
			e.Think(heart + " hm, that needs a long thought to wrap " + heart)
			e.Write(heart + " it's an answer that is long enough to wrap " + heart)
		},
		"lively": func(m *Model, heart string) {
			o := DefaultOptions()
			o.Effects = Lively
			m.SetOptions(o).Working(heart + " thinking").Start(Message{Role: Assistant, Time: noon})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, look := range Looks() {
				for _, size := range []bloom.Size{{W: 110, H: 200}, {W: 47, H: 24}, {W: 28, H: 200}, {W: 16, H: 30}} {
					if name == "scrolled" && size.H == 200 {
						continue // it would be at the end, and not stay there as the texts get longer
					}
					widthtest.Check(t, size.W, size.H, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := New().SetID("chat").Look(look).SetOptions(plainOptions())
						m.now = func() time.Time { return noon.Add(time.Hour) }
						m.SetMessages(hearts(heart)...)
						with(m, heart)
						if size.H < 200 {
							// The bar goes by how many bytes there are in the texts that weren't seen.
							o := m.Options()
							o.Scrollbar = false
							m.SetOptions(o)
						}
						return func() bloom.Child { return m }, func(msg tea.Msg) tea.Cmd {
							cmd, _ := m.Update(msg, nil)
							return cmd
						}
					})
				}
			}
		})
	}
}
