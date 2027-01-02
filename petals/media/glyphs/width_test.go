// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, size := range [][2]int{{70, 20}, {30, 10}} {
			widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				// The details are left out, as they have the code points of the glyph.
				st := StylesFor(style.Default().Scope, look)
				st.Space, st.Hidden = heart, heart
				m := New(
					Set{Name: heart + " hearts", Label: heart, Glyphs: []Glyph{
						{Text: heart, Name: heart + " heart"}, {Text: "a", Name: "a letter"}, {Text: " ", Name: "space"}, {Text: "b", Name: "b"},
					}},
					Set{Name: "more " + heart, Glyphs: []Glyph{{Text: "\u200b", Name: "no width " + heart}, {Text: "c", Name: "c " + heart + heart}}},
				).SetID("glyphs").Styles(st).Boxed(true).Title(heart + " title").Info("info " + heart).HideDetails(true)
				return func() bloom.Child { return m }, nil
			})
		}
	}
}

// Every emoji has the same number of cells, whatever the terminal makes of it.
func TestEmojiLineUp(t *testing.T) {
	t.Parallel()
	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		for _, set := range Emoji() {
			const w, h = 80, 200
			m := New(set).SetID("glyphs").HideDetails(true)
			r := bloom.New(bloom.WithWidthMethod(method))
			out := ansi.Strip(r.Render(w, h, m))
			cell, next := m.cellWidth(), 0
			for line := range strings.Lines(out) {
				line = strings.TrimSuffix(line, "\n")
				if got := method.StringWidth(line); got != w {
					t.Errorf("%s: a line is %d cells wide, want %d: %q", set.Name, got, w, line)
				}
				for col := 0; next < len(set.Glyphs); next++ {
					text := set.Glyphs[next].Text
					at := strings.Index(line, text)
					if at < 0 {
						break
					}
					if col += method.StringWidth(line[:at]); col%cell != 1 {
						t.Errorf("%s: %q is at %d, which isn't the start of a column of %d cells", set.Name, text, col, cell)
					}
					col, line = col+method.StringWidth(text), line[at+len(text):]
				}
			}
			if next == 0 {
				t.Errorf("%s: no emoji was found", set.Name)
			}
		}
	}
}

// The skin tone changes how many cells an emoji takes in some terminals.
func TestToneWidth(t *testing.T) {
	t.Parallel()
	m := New(Emoji()...).SetID("glyphs")
	r := bloom.New()
	r.Render(80, 20, m)
	plain := m.widest
	m.SetTone(Tones()[1])
	if m.widest <= plain {
		t.Errorf("the widest emoji takes %d cells in a skin tone, want more than %d", m.widest, plain)
	}
	m.SetTone(ToneNone)
	if m.widest != plain {
		t.Errorf("the widest emoji takes %d cells without the skin tone, want %d", m.widest, plain)
	}
}
