// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textedit

import (
	"math/rand/v2"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// file is a chip that the tests put in. It's drawn as " a b ", with spaces that
// don't break.
var file = Chip{Label: "a b", Text: "<FILE>", Data: 7}

// chipped returns a multiline model that holds before, file and after, with the
// caret after the chip.
func chipped(before, after string) *Model {
	m := New().Multiline(true).Reset(before + after)
	m.SetCursor(m.buf.PosOf(len(before)), false)
	m.InsertChip(file)
	return m
}

// marked is show, with a chip's spaces as ·.
func marked(m *Model) string { return strings.ReplaceAll(show(m), nbsp, "·") }

func want(t *testing.T, m *Model, want string) {
	t.Helper()
	if got := marked(m); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestChipValue(t *testing.T) {
	m := chipped("see ", " now")
	want(t, m, "see ·a·b·| now")
	if got, want := m.Value(), "see <FILE> now"; got != want {
		t.Fatalf("value %q, want %q", got, want)
	}
	if got, want := m.Shown(), "see a b now"; got != want {
		t.Fatalf("shown %q, want %q", got, want)
	}
	if got, want := m.Count(), len("see <FILE> now"); got != want {
		t.Fatalf("count %d, want %d", got, want)
	}
	cs := m.Chips()
	if len(cs) != 1 || cs[0].Data != 7 || cs[0].From != (Pos{Col: 4}) || cs[0].To != m.Cursor() {
		t.Fatalf("chips %+v", cs)
	}
	m.Reset("x")
	if len(m.Chips()) != 0 || m.Value() != "x" {
		t.Fatalf("reset left %q with chips %v", m.Value(), m.Chips())
	}
}

// TestChipIsOneCharacter checks that every way of moving and deleting treats
// a chip as one character, and as a word of its own.
// TestChipLabelIsCleaned checks that a label is one plain line wherever it's
// read, not only where it's drawn.
func TestChipLabelIsCleaned(t *testing.T) {
	m := New().Multiline(true)
	m.InsertChip(Chip{Label: "a\nb\t\x1b[31mc\x1b[m"})
	want(t, m, "·a·b·c·|")
	for name, got := range map[string]string{
		"Shown": m.Shown(), "CopyText": m.CopyText(Pos{}, m.Buffer().End()), "Chips": m.Chips()[0].Label,
	} {
		if got != "a b c" {
			t.Errorf("%s has the label %q, want %q", name, got, "a b c")
		}
	}
}

func TestChipIsOneCharacter(t *testing.T) {
	for _, tt := range []struct {
		keys []string
		want string
	}{
		{[]string{"left"}, "x|·a·b·y"},
		{[]string{"left", "right"}, "x·a·b·|y"},
		{[]string{"left", "left"}, "|x·a·b·y"},
		{[]string{"shift+left"}, "x|·a·b·^y"},
		{[]string{"left", "shift+right"}, "x^·a·b·|y"},
		{[]string{"alt+left"}, "x|·a·b·y"},
		{[]string{"alt+left", "alt+left"}, "|x·a·b·y"},
		{[]string{"home", "alt+right"}, "x|·a·b·y"},
		{[]string{"home", "alt+right", "alt+right"}, "x·a·b·|y"},
		{[]string{"home", "alt+right", "alt+right", "alt+right"}, "x·a·b·y|"},
		{[]string{"backspace"}, "x|y"},
		{[]string{"left", "delete"}, "x|y"},
		{[]string{"ctrl+w"}, "x|y"},
		{[]string{"ctrl+u"}, "|y"},
		{[]string{"home", "ctrl+k"}, "|"},
	} {
		m := chipped("x", "y")
		press(t, m, tt.keys...)
		if got := marked(m); got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.keys, got, tt.want)
		}
	}
}

// TestChipWithoutWords checks that moving by words stops at a chip whose label
// has no word in it.
func TestChipWithoutWords(t *testing.T) {
	m := New().Reset("one  two")
	m.SetCursor(Pos{Col: 4}, false)
	m.InsertChip(Chip{Label: "→"})
	press(t, m, "home", "alt+right", "alt+right")
	want(t, m, "one ·→·| two")
	press(t, m, "end", "alt+left", "alt+left")
	want(t, m, "one |·→· two")
}

func TestChipUndo(t *testing.T) {
	m := chipped("see ", "")
	typed(m, "!")
	press(t, m, "left", "backspace")
	want(t, m, "see |!")
	press(t, m, "ctrl+z")
	want(t, m, "see ·a·b·|!")
	if cs := m.Chips(); len(cs) != 1 || cs[0].Data != 7 {
		t.Fatalf("undo brought back chips %+v", cs)
	}
	press(t, m, "ctrl+z", "ctrl+z")
	want(t, m, "see |")
	press(t, m, "ctrl+y")
	want(t, m, "see ·a·b·|")
	if got := m.Value(); got != "see <FILE>" {
		t.Fatalf("redo gave %q", got)
	}
}

// TestChipSetRange checks that a range set from the mouse never has an end
// inside a chip.
func TestChipSetRange(t *testing.T) {
	at := func(c int) Pos { return Pos{Col: c} }
	n := len(nbsp)
	for _, tt := range []struct {
		name string
		r    Range
		want string
	}{
		{"click on the left half", Range{Anchor: at(1 + n), Head: at(1 + n)}, "x|·a·b·y"},
		{"click on the right half", Range{Anchor: at(2 + 2*n), Head: at(2 + 2*n)}, "x·a·b·|y"},
		{"a word of the label", Range{Anchor: at(1 + n), Head: at(2 + n)}, "x^·a·b·|y"},
		{"back into it", Range{Anchor: at(4 + 3*n), Head: at(2 + n)}, "x|·a·b·y^"},
	} {
		m := chipped("x", "y")
		m.SetRange(tt.r)
		if got := marked(m); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
		// The mouse writes the range through Caret, and a petal may not call
		// SetRange.
		m = chipped("x", "y")
		*m.Caret() = tt.r
		m.Insert("-")
		if v := m.Value(); !strings.Contains(v, "<FILE>") && v != "x-y" && v != "x-" {
			t.Errorf("%s, then typing: value %q", tt.name, v)
		}
	}
}

func TestFoldPastes(t *testing.T) {
	m := New().Multiline(true).FoldPastes(2, 0)
	m.Update(tea.PasteMsg{Content: "1\n2\n"})
	if len(m.Chips()) != 0 || m.Value() != "1\n2\n" {
		t.Fatalf("a paste of 2 lines was folded, value %q", m.Value())
	}
	m.Reset("log: ")
	m.Update(tea.PasteMsg{Content: "1\r\n2\r\n\x1b[31m3\x1b[m"})
	want(t, m, "log: ·Pasted·text···3·lines·|")
	if got, want := m.Value(), "log: 1\n2\n3"; got != want {
		t.Fatalf("value %q, want %q", got, want)
	}

	// The key opens it from either side or selected, and undo folds it again.
	for _, keys := range [][]string{{}, {"left"}, {"shift+right"}} {
		press(t, m, keys...)
		m.HandleKey(ctrlO)
		want(t, m, "log: 1\n2\n3|")
		press(t, m, "ctrl+z")
		if len(m.Chips()) != 1 {
			t.Fatalf("after %v, undo didn't fold the text again: %q", keys, show(m))
		}
	}
	press(t, m, "home")
	if _, used := m.HandleKey(ctrlO); used {
		t.Fatal("the open key was used away from the chip")
	}
}

func TestFoldPastesByCharacters(t *testing.T) {
	long := strings.Repeat("é", 11) // 11 characters in 22 bytes
	for _, tt := range []struct {
		name         string
		lines, chars int
		paste, label string
	}{
		{"at the limit", 2, 11, long, ""},
		{"over it", 2, 10, long, "Pasted text · 11 characters"},
		{"over both", 2, 5, "one\ntwo\nthree", "Pasted text · 3 lines"},
		{"over it in few lines", 2, 5, "one\ntwo", "Pasted text · 7 characters"},
		{"characters alone", 0, 5, "a\nb\nc\nd", "Pasted text · 7 characters"},
		{"lines alone", 2, 0, long, ""},
		{"neither", 0, 0, strings.Repeat("a\n", 100), ""},
	} {
		m := New().Multiline(true).FoldPastes(tt.lines, tt.chars)
		m.Update(tea.PasteMsg{Content: tt.paste})
		label := ""
		if c := m.Chips(); len(c) == 1 {
			label = c[0].Label
		}
		if label != tt.label || m.Value() != tt.paste {
			t.Errorf("%s: chip %q with value %q, want %q with %q", tt.name, label, m.Value(), tt.label, tt.paste)
		}
	}

	m := New().FoldPastes(2, 5)
	m.Update(tea.PasteMsg{Content: long})
	if len(m.Chips()) != 0 {
		t.Error("a single-line model folded a paste")
	}
}

var ctrlO = tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}

func TestOpenOnlyChipsThatOpen(t *testing.T) {
	m := chipped("", "")
	if _, used := m.HandleKey(ctrlO); used || m.OpenChip() {
		t.Fatal("a chip without Opens was opened")
	}
}

func TestChipLimit(t *testing.T) {
	m := New().Multiline(true).Limit(8)
	typed(m, "abc")
	if m.InsertChip(file) || m.Value() != "abc" {
		t.Fatalf("a chip went over the limit: %q", m.Value())
	}
	m.SelectAll()
	if !m.InsertChip(file) || m.Value() != "<FILE>" {
		t.Fatalf("a chip that fits in place of the selection wasn't put in: %q", m.Value())
	}
	typed(m, "xyz")
	if got := m.Value(); got != "<FILE>xy" {
		t.Fatalf("typed up to the limit: %q", got)
	}

	// A paste is cut to fit before its lines are counted.
	m = New().Multiline(true).Limit(5).FoldPastes(1, 0)
	m.Update(tea.PasteMsg{Content: "1\n2\n3\n4\n5"})
	if got, want := m.Shown(), "Pasted text · 3 lines"; got != want || m.Value() != "1\n2\n3" {
		t.Fatalf("shown %q, want %q; value %q", got, want, m.Value())
	}
}

// TestChipAccept checks that Accept sees the text of chips, not their labels.
func TestChipAccept(t *testing.T) {
	var saw []string
	m := chipped("x", "y")
	m.Accept(func(v string) bool { saw = append(saw, v); return !strings.Contains(v, "no") })
	typed(m, "1")
	if m.InsertChip(Chip{Label: "fine", Text: "no"}) {
		t.Fatal("a chip that isn't accepted was put in")
	}
	if got, want := strings.Join(saw, " "), "x<FILE>1y x<FILE>1noy"; got != want {
		t.Fatalf("saw %q, want %q", got, want)
	}
}

func TestChipCut(t *testing.T) {
	var cut string
	m := chipped("see ", "").OnCut(func(s string) tea.Cmd { cut = s; return nil })
	m.SelectAll()
	press(t, m, "ctrl+x")
	if cut != "see <FILE>" || !m.Empty() {
		t.Fatalf("cut %q and left %q", cut, show(m))
	}
	m.InsertChip(Chip{Label: "a b"}) // it stands for no text
	press(t, m, "shift+left", "ctrl+x")
	if cut != "a b" || !m.Empty() {
		t.Fatalf("cut %q and left %q", cut, show(m))
	}
}

func TestChipReplace(t *testing.T) {
	m := chipped("one ", " two")
	m.Replace(Pos{}, Pos{Col: 3}, "1\n2") // before it
	want(t, m, "1\n2 ·a·b·| two")
	if got := m.Value(); got != "1\n2 <FILE> two" {
		t.Fatalf("value %q", got)
	}
	c := m.Chips()[0]
	m.Replace(Pos{Line: c.From.Line, Col: c.From.Col + 3}, c.To, "x") // a part of it
	if got := m.Value(); got != "1\n2 x two" || len(m.Chips()) != 0 {
		t.Fatalf("value %q with chips %v", got, m.Chips())
	}
}

func TestChipSingleLine(t *testing.T) {
	m := New().Multiline(true)
	m.InsertChip(Chip{Label: "two\nlines", Text: "1\n2"})
	want(t, m, "·two·lines·|")
	m.Multiline(false)
	if got := m.Value(); got != "1 2" || len(m.Chips()) != 0 {
		t.Fatalf("on one line, value %q with chips %v", got, m.Chips())
	}
}

// TestChipThenMark checks that a combining mark typed after a chip doesn't
// combine with its last space.
func TestChipThenMark(t *testing.T) {
	m := chipped("", "")
	m.Insert("\u0301e")
	want(t, m, "·a·b·e|")
	if got := m.Value(); got != "<FILE>e" {
		t.Fatalf("value %q", got)
	}
	m = New().Reset("\u0301e") // a mark with nothing before it
	m.SetCursor(Pos{}, false)
	m.InsertChip(file)
	want(t, m, "·a·b·|e")
}

func TestSnapshotRestore(t *testing.T) {
	m := chipped("x", "y")
	s := m.Snapshot()
	m.Reset("other")
	m.Restore(s)
	want(t, m, "x·a·b·|y")
	if m.Value() != "x<FILE>y" || m.CanUndo() {
		t.Fatalf("restored %q, can undo: %v", m.Value(), m.CanUndo())
	}
}

func TestChipMarks(t *testing.T) {
	st := lipgloss.NewStyle().Bold(true)
	if New().ChipMarks(st) != nil {
		t.Fatal("a text without chips has a function for marks")
	}
	m := chipped("one\nx", "y")
	fn := m.ChipMarks(st)
	if got := fn(0, m.Line(0)); len(got) != 0 {
		t.Fatalf("line 0 has marks %v", got)
	}
	got := fn(1, m.Line(1))
	if len(got) != 1 || m.Line(1)[got[0].Start:got[0].End] != file.drawn() {
		t.Fatalf("line 1 has marks %v", got)
	}
}

// rowsOf5 is a Rows for text drawn 5 bytes to a row, as if each byte was a cell.
type rowsOf5 struct{ m *Model }

func (r rowsOf5) MoveRows(sel Range, n, column int) Range {
	at := (sel.Head.Col/5+n)*5 + column
	return sel.WithHead(Pos{Col: min(max(at, 0), len(r.m.Line(0)))})
}
func (r rowsOf5) Column(sel Range) int { return sel.Head.Col % 5 }

// TestChipOverRows checks that up and down get past a chip that's drawn on
// several rows, instead of getting stuck in it.
func TestChipOverRows(t *testing.T) {
	m := New().Multiline(true)
	m.InsertChip(Chip{Label: strings.Repeat("x", 30)})
	typed(m, "end")
	m.SetRows(rowsOf5{m})
	m.SetCursor(Pos{}, false)
	press(t, m, "down", "down")
	if c := m.Chips()[0]; m.Cursor().Before(c.To) {
		t.Fatalf("down left the caret at %v, before the chip's end", m.Cursor())
	}
	press(t, m, "end")
	for range 3 {
		press(t, m, "up")
	}
	if m.Cursor() != (Pos{}) {
		t.Fatalf("up left the caret at %v", m.Cursor())
	}
}

// TestChipsStayWhole makes random edits, and checks after each that every chip
// is still where its label is, and that the caret isn't inside one.
func TestChipsStayWhole(t *testing.T) {
	for seed := range uint64(60) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		m := New().Multiline(true).FoldPastes(2, 0)
		pos := func() Pos {
			line := rnd.IntN(m.Len())
			return Pos{Line: line, Col: rnd.IntN(len(m.Line(line)) + 1)}
		}
		texts := []string{"a", " ", "日", "👍🏽", "b c", "\n", "x\ny", "\u0301", "e\u0301", ""}
		for step := range 150 {
			var op string
			switch rnd.IntN(11) {
			case 0, 1:
				op = "insert"
				m.Insert(texts[rnd.IntN(len(texts))])
			case 2, 3:
				op = "chip"
				m.InsertChip(Chip{Label: texts[rnd.IntN(len(texts))], Text: texts[rnd.IntN(len(texts))], Opens: rnd.IntN(2) == 0})
			case 4:
				op = "paste"
				m.Update(tea.PasteMsg{Content: "1\n2\n3"})
			case 5, 6:
				mo := Motion(rnd.IntN(int(DocEnd) + 1))
				op = "move " + mo.String()
				m.Move(mo, rnd.IntN(2) == 0)
			case 7:
				mo := Motion(rnd.IntN(int(WordRight) + 1))
				op = "delete " + mo.String()
				m.DeleteMotion(mo)
			case 8:
				op = "range"
				m.SetRange(Range{Anchor: pos(), Head: pos()})
			case 9:
				op = "replace"
				m.Replace(pos(), pos(), texts[rnd.IntN(len(texts))])
			case 10:
				op = "undo, redo or open"
				[]func() bool{m.Undo, m.Redo, m.OpenChip}[rnd.IntN(3)]()
			}
			var last Pos
			for _, c := range m.Chips() {
				if c.From.Before(last) || m.buf.TextIn(c.From, c.To) != c.drawn() {
					t.Fatalf("seed %d, step %d, %s: chip %q is at %v-%v in %q", seed, step, op, c.Label, c.From, c.To, marked(m))
				}
				last = c.To
			}
			if r := m.Range(); m.around(r.Head) != nil || m.around(r.Anchor) != nil {
				t.Fatalf("seed %d, step %d, %s: an end of %v is inside a chip in %q", seed, step, op, r, marked(m))
			}
			if got := m.textIn(Pos{}, m.buf.End(), func(c *Chip) string { return c.drawn() }); got != m.buf.String() {
				t.Fatalf("seed %d, step %d, %s: the text around the chips is %q, want %q", seed, step, op, got, m.buf.String())
			}
		}
	}
}
