// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var ctrlO = tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}

// logPaste is a paste of 12 lines.
var logPaste = tea.PasteMsg{Content: strings.Repeat("GET /health 200\n", 12)}

// TestAreaFoldPastes checks that a long paste takes one row while the value has
// all of it, and that a key opens it and undo folds it again.
func TestAreaFoldPastes(t *testing.T) {
	hs := newAreaHarness(t, NewArea().SetID("msg").FoldPastes(5, 0).Rows(1, 4), 40, 6)
	hs.typed("why? ")
	msgs := hs.send(logPaste)
	value := "why? " + logPaste.Content
	if !slices.Contains(msgs, tea.Msg(ChangeMsg{ID: "msg", Value: value})) {
		t.Fatalf("the paste sent %v", msgs)
	}
	hs.want(" why?  Pasted text · 12 lines _")
	hs.typed("x")
	hs.send(left, left)
	hs.want(" why? _Pasted text · 12 lines x")
	hs.send(ctrlO)
	if got := hs.a.Value(); got != value+"x" || hs.rows() != 4 {
		t.Fatalf("opened, the area has %d rows and value %q", hs.rows(), got)
	}
	hs.send(ctrlZ)
	hs.want(" why? _Pasted text · 12 lines x")
	hs.send(right, tea.KeyPressMsg{Code: tea.KeyBackspace})
	hs.want(" why? _")
}

// TestAreaChipWraps checks that a chip that doesn't fit at the end of a row goes
// to the next one whole.
func TestAreaChipWraps(t *testing.T) {
	a := NewArea().Rows(1, 5)
	hs := newAreaHarness(t, a, 20, 6)
	hs.typed("look at ")
	cmd, ok := a.InsertChip(textedit.Chip{Label: "the big file"}, hs.r.Frame())
	if len(run(cmd)) != 1 || !ok {
		t.Fatal("putting in a chip must send a change")
	}
	hs.typed("now")
	hs.want(" look at\n  the big file now_")

	// Up and down step over it, and keep to their column.
	hs.send(up, down)
	if got := a.Editor().AtEnd(); !got {
		t.Fatalf("up and down left the caret at %v", a.Editor().Cursor())
	}

	// One that's wider than the field is broken over rows. The caret gets past
	// it both ways.
	a.SetValue("")
	a.InsertChip(textedit.Chip{Label: strings.Repeat("wide ", 10)}, nil)
	hs.typed("end")
	hs.draw()
	hs.send(up, up, up, up)
	if got := a.Editor().Cursor(); got != (bloom.Pos{}) {
		t.Fatalf("up left the caret at %v", got)
	}
	hs.send(down, down, down, down)
	if c := a.Editor().Chips()[0]; a.Editor().Cursor().Before(c.To) {
		t.Fatalf("down left the caret at %v", a.Editor().Cursor())
	}
}

// TestAreaChipMouse checks that a click on a chip puts the caret at its nearer
// end, and that a double click selects all of it.
func TestAreaChipMouse(t *testing.T) {
	a := NewArea().Rows(1, 5)
	hs := newAreaHarness(t, a, 30, 6)
	hs.typed("see ")
	a.InsertChip(textedit.Chip{Label: "report final"}, hs.r.Frame())
	hs.typed(" now")
	hs.draw()
	hs.r.ClickAt(7, 0)
	hs.draw()
	hs.want(" see _report final  now")
	hs.r.ClickAt(16, 0)
	hs.draw()
	hs.want(" see  report final _now")

	at := tea.Mouse{X: 9, Y: 0, Button: tea.MouseLeft}
	hs.send(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at), tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
	c := a.Editor().Chips()[0]
	if r := a.Editor().Range(); r.From() != c.From || r.To() != c.To {
		t.Fatalf("a double click selected %v, want the chip at %v-%v", r, c.From, c.To)
	}
}

// TestAreaChipHistory checks that going through the history and back keeps the
// chips of the text that wasn't submitted.
func TestAreaChipHistory(t *testing.T) {
	a := NewArea().FoldPastes(5, 0).Rows(1, 5).History(NewHistory("before"))
	hs := newAreaHarness(t, a, 40, 6)
	a.InsertChip(textedit.Chip{Label: "report.pdf", Data: 7}, hs.r.Frame())
	hs.send(logPaste)
	hs.send(up)
	hs.want(" before_")
	hs.send(down)
	hs.want("  report.pdf  Pasted text · 12 lines _")
	if cs := a.Editor().Chips(); len(cs) != 2 || cs[0].Data != 7 {
		t.Fatalf("the draft came back with chips %+v", cs)
	}

	hs.send(altEnter)
	a.SetValue("")
	hs.send(up)
	if got := a.Value(); got != logPaste.Content || len(a.Editor().Chips()) != 0 {
		t.Fatalf("the value submitted came back as %q with chips %v", got, a.Editor().Chips())
	}
}

// TestAreaChipRequired checks that a chip that stands for no text is enough for
// a required area.
func TestAreaChipRequired(t *testing.T) {
	a := NewArea().Required(true)
	if a.Check() == nil {
		t.Fatal("an empty area is valid")
	}
	a.InsertChip(textedit.Chip{Label: "report.pdf"}, nil)
	if err := a.Check(); err != nil {
		t.Fatalf("an area with only a chip has the error %v", err)
	}
}

// TestChipShowsOnWell checks that a chip's fill isn't that of the well it's on,
// focused or not, for a theme whose focused well is a soft primary fill.
func TestChipShowsOnWell(t *testing.T) {
	for name, c := range map[string]style.Colors{
		"dark":  {Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5")},
		"light": {Bg: lipgloss.Color("#ffffff"), Fg: lipgloss.Color("#222222")},
	} {
		s := StylesFor(style.New(style.Derive(c, style.DepthTrue)).Scope, Inset)
		for state, well := range map[string]lipgloss.Style{"idle": s.Field, "focused": s.Focused} {
			if d := apart(s.Chip.GetBackground(), well.GetBackground()); d < 40 {
				t.Errorf("%s, %s: the chip's fill is %d from the well's, want at least 40", name, state, d)
			}
		}
	}
}

// apart returns how far apart two colors are, as the sum of the differences of
// their channels, each from 0 to 255.
func apart(a, b color.Color) int {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	sum := 0
	for _, d := range []int{int(ar>>8) - int(br>>8), int(ag>>8) - int(bg>>8), int(ab>>8) - int(bb>>8)} {
		sum += max(d, -d)
	}
	return sum
}

// TestAreaChipCopies checks that Root.CopySelection copies the text that a chip
// stands for, as cutting does, or its label if it stands for none.
func TestAreaChipCopies(t *testing.T) {
	a := NewArea().FoldPastes(5, 0).Rows(1, 4)
	hs := newAreaHarness(t, a, 40, 6)
	want := func(want string) {
		t.Helper()
		a.Editor().SelectAll()
		// It's the text that CopySelection copies.
		if got, _ := hs.r.Selection(); got != want {
			t.Errorf("selected %q, want %q", got, want)
		}
	}
	hs.typed("why? ")
	hs.send(logPaste)
	want("why? " + logPaste.Content)
	hs.send(right, ctrlO)
	want("why? " + logPaste.Content)

	a.SetValue("")
	a.InsertChip(textedit.Chip{Label: "the report.pdf"}, nil)
	hs.draw()
	want("the report.pdf")
}
