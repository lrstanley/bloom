// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"regexp"
	"testing"

	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// mentions marks each @name in the text.
func mentions(sc style.Scope) func(int, string) []bloom.Mark {
	return bloom.MarkMatches(regexp.MustCompile(`@\w+`), sc.ToneText(style.Danger))
}

// TestMarks checks what the marks are made from in both inputs that have them, and
// that neither draws them over a chip or while it's disabled. The snapshots show how
// they look.
func TestMarks(t *testing.T) {
	var scope style.Scope
	marks := func(sc style.Scope) func(int, string) []bloom.Mark { scope = sc; return mentions(sc) }
	const value = "ask @sam"
	text, plainText := NewText().Marks(marks), NewText()
	area, plainArea := NewArea().Rows(1, 2).Marks(marks), NewArea().Rows(1, 2)
	for name, in := range map[string]struct {
		marked, plain bloom.Child
		editors       [2]*textedit.Model
		disable       func()
	}{
		"text": {
			text, plainText,
			[2]*textedit.Model{text.Editor(), plainText.Editor()},
			func() { text.Disabled(true); plainText.Disabled(true) },
		},
		"area": {
			area, plainArea,
			[2]*textedit.Model{area.Editor(), plainArea.Editor()},
			func() { area.Disabled(true); plainArea.Disabled(true) },
		},
	} {
		root := bloom.New()
		draws := func(what string, marked bool) {
			t.Helper()
			got, plain := root.Render(30, 2, in.marked), root.Render(30, 2, in.plain)
			if (got != plain) != marked {
				t.Errorf("%s, %s: marked is %v, want %v:\n%q", name, what, got != plain, marked, got)
			}
		}
		for _, ed := range in.editors {
			ed.SetValue(value)
		}
		draws("with a mention", true)
		raised := style.Default().On(style.Raised)
		root.Render(30, 2, bloom.Box(lipgloss.NewStyle(), in.marked).Theme(raised))
		if scope != raised {
			t.Errorf("%s: the marks aren't made for the layer it's on", name)
		}

		for _, ed := range in.editors {
			ed.SelectAll()
			ed.InsertChip(textedit.Chip{Label: value})
		}
		draws("with the mention in a chip", false)
		for _, ed := range in.editors {
			ed.SetValue(value)
		}
		in.disable()
		draws("disabled", false)
	}
}

// TestMarksAroundChips checks that a mark is drawn on either side of the chips in it.
func TestMarksAroundChips(t *testing.T) {
	in := NewText()
	in.Editor().SetValue("ab ")
	in.Editor().InsertChip(textedit.Chip{Label: "c"})
	in.Editor().Insert(" de")
	chip := in.Editor().Chips()[0]
	draw := func(marks ...bloom.Mark) string {
		in.Marks(func(style.Scope) func(int, string) []bloom.Mark {
			return func(int, string) []bloom.Mark { return marks }
		})
		return bloom.New().Render(20, 1, in)
	}
	italic, end := lipgloss.NewStyle().Italic(true), len(in.Editor().Line(0))
	want := draw(bloom.Mark{Start: 1, End: chip.From.Col, Style: italic}, bloom.Mark{Start: chip.To.Col, End: end, Style: italic})
	if got := draw(bloom.Mark{Start: 1, End: end, Style: italic}); got != want || got == draw() {
		t.Errorf("drew:\n%q\nwant:\n%q", got, want)
	}
}

// TestTextChips checks that a chip in a Text is one character to the caret, the
// mouse and the clipboard, as in an [Area].
func TestTextChips(t *testing.T) {
	in := NewText().SetID("msg")
	hs := newTextHarness(t, in, 30)
	hs.typed("ask ")
	cmd, ok := in.InsertChip(textedit.Chip{Label: "Sam Lee", Text: "<@u7>"}, hs.r.Frame())
	if msgs := run(cmd); !ok || len(msgs) != 1 || msgs[0] != tea.Msg(ChangeMsg{ID: "msg", Value: "ask <@u7>"}) {
		t.Fatalf("the chip sent %v", msgs)
	}
	hs.typed("!")
	chip := in.Editor().Chips()[0]
	hs.send(left, left)
	if got := in.Editor().Cursor(); got != chip.From {
		t.Errorf("two steps left, the caret is at %v, want %v", got, chip.From)
	}
	hs.r.ClickAt(12, 0)
	if got := in.Editor().Cursor(); got != chip.To {
		t.Errorf("a click in the chip put the caret at %v, want %v", got, chip.To)
	}
	in.Editor().SelectAll()
	hs.draw()
	if got, _ := hs.r.Selection(); got != "ask <@u7>!" {
		t.Errorf("selected %q", got)
	}
	in.Editor().SetCursor(chip.To, false)
	hs.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got := in.Value(); got != "ask !" {
		t.Errorf("without the chip, the value is %q", got)
	}
}
