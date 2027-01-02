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
					text, _ := set.Glyphs[next].face(&m.drawn, method.StringWidth(set.Glyphs[next].Text))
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
			if next < len(set.Glyphs) {
				t.Errorf("%s: %q, which is %d of %d, isn't where it should be", set.Name, set.Glyphs[next].Text, next, len(set.Glyphs))
			}
		}
	}
}

// An emoji that the terminal doesn't draw as one is shown by its first character. It's
// still the one that's named and picked.
func TestStandIn(t *testing.T) {
	t.Parallel()
	const (
		family = "👨\u200d👩\u200d👧\u200d👦"
		fire   = "❤\ufe0f\u200d🔥"
		shrug  = `¯\_(ツ)_/¯` // as wide everywhere
	)
	for _, tt := range []struct {
		text   string
		face   [2]string // by ansi.Method
		widest [2]int
		cells  [2]string
	}{
		{family, [2]string{"👨", family}, [2]int{1, 2}, [2]string{"8 cells", "2 cells"}},
		{fire, [2]string{"❤\ufe0f", fire}, [2]int{1, 2}, [2]string{"3 cells", "2 cells"}},
		{"👍🏽", [2]string{"👍", "👍🏽"}, [2]int{1, 2}, [2]string{"4 cells", "2 cells"}},
		{"😀", [2]string{"😀", "😀"}, [2]int{2, 2}, [2]string{"2 cells", "2 cells"}},
		{shrug, [2]string{shrug, shrug}, [2]int{10, 10}, [2]string{"10 cells", "10 cells"}},
	} {
		for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
			var picked string
			m := New(Set{Name: "s", Glyphs: []Glyph{{Text: tt.text, Name: "the glyph"}, {Text: "b", Name: "b"}}}).SetID("glyphs").
				OnPick(func(e Event) tea.Cmd { picked = e.Glyph.Text; return nil })
			m.Focus()
			r := bloom.New(bloom.WithWidthMethod(method))
			out := ansi.Strip(r.Render(60, 20, m))
			if got, want := strings.Contains(out, tt.text), tt.face[method] == tt.text; got != want {
				t.Errorf("%q with method %d is drawn whole: %t, want %t:\n%s", tt.text, method, got, want, out)
			}
			for _, want := range []string{" " + tt.face[method] + " ", "the glyph", tt.cells[method]} {
				if !strings.Contains(out, want) {
					t.Errorf("%q with method %d has no %q:\n%s", tt.text, method, want, out)
				}
			}
			if m.widest != tt.widest[method] {
				t.Errorf("%q with method %d: the widest is %d, want %d", tt.text, method, m.widest, tt.widest[method])
			}
			r.Update(press("enter"))
			if picked != tt.text {
				t.Errorf("%q was picked, want %q", picked, tt.text)
			}
		}
	}
}

// The columns are as wide in every skin tone, whatever the terminal makes of it.
func TestToneWidth(t *testing.T) {
	t.Parallel()
	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		m := New(Emoji()...).SetID("glyphs")
		r := bloom.New(bloom.WithWidthMethod(method))
		for _, tone := range Tones() {
			m.SetTone(tone)
			out := r.Render(80, 20, m)
			if m.widest != 2 {
				t.Errorf("the widest emoji takes %d cells in %s with method %d, want 2", m.widest, tone, method)
			}
			for line := range strings.Lines(out) {
				if got := method.StringWidth(strings.TrimSuffix(line, "\n")); got != 80 {
					t.Errorf("a line is %d cells wide in %s with method %d, want 80:\n%s", got, tone, method, line)
				}
			}
		}
	}
}
