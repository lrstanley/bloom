// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"slices"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func TestHistoryAdd(t *testing.T) {
	h := NewHistory("a", "a", "b", " \n", "", "a")
	if got, want := h.Values(), []string{"a", "b", "a"}; !slices.Equal(got, want) {
		t.Fatalf("values %q, want %q, without blanks and repeats of the last", got, want)
	}
	h.Values()[0] = "changed"
	if got := h.Values()[0]; got != "a" {
		t.Fatalf("changing the copy changed the history: %q", got)
	}
	h.Limit(2)
	h.Add("c")
	if got, want := h.Values(), []string{"a", "c"}; !slices.Equal(got, want) {
		t.Fatalf("with a limit of 2, values %q, want %q", got, want)
	}
	h.Limit(0)
	h.Add("d")
	if got := len(h.Values()); got != 3 {
		t.Fatalf("without a limit, %d values, want 3", got)
	}
}

// press presses keys in hs, and checks the value after each.
func press(t *testing.T, hs *textHarness, k tea.KeyPressMsg, want ...string) {
	t.Helper()
	for i, w := range want {
		hs.send(k)
		if got := hs.in.Value(); got != w {
			t.Fatalf("after %s ×%d, value %q, want %q", k, i+1, got, w)
		}
	}
}

func TestTextHistory(t *testing.T) {
	hs := newTextHarness(t, NewText().History(NewHistory("one", "two", "three")), 20)
	hs.typed("dra")
	press(t, hs, up, "three", "two", "one", "one")
	hs.want(" one_") // the caret is at the end
	press(t, hs, down, "two", "three", "dra", "dra")
	hs.want(" dra_")
}

// TestTextHistoryUnused checks which keys an input leaves to the nodes around
// it: all of them without a history, and down when no older value is shown. Up
// at the oldest value is kept.
func TestTextHistoryUnused(t *testing.T) {
	used := func(in *Text, k tea.KeyPressMsg) bool {
		_, ok := in.HandleKey(k, nil)
		return ok
	}
	in := NewText()
	if used(in, up) || used(in, down) {
		t.Fatal("an input without a history used up or down")
	}
	in.History(NewHistory())
	if used(in, up) || used(in, down) {
		t.Fatal("an input with an empty history used up or down")
	}
	in.History(NewHistory("one"))
	if used(in, down) {
		t.Fatal("down was used with no older value shown")
	}
	for range 2 {
		if !used(in, up) || in.Value() != "one" {
			t.Fatalf("up to or at the oldest value wasn't used, value %q", in.Value())
		}
	}
	if !used(in, down) || used(in, down) {
		t.Fatal("down must be used only until the draft is back")
	}
	in.History(nil)
	if used(in, up) {
		t.Fatal("up was used once the history was removed")
	}
}

// TestTextHistorySubmit checks that only valid values are added, before the
// program gets them, and that a submit goes back to the end of the history.
func TestTextHistorySubmit(t *testing.T) {
	h := NewHistory("one", "two")
	var saved []string
	in := NewText().History(h).Validate(func(v string) error {
		if v == "bad" {
			return errors.New("bad")
		}
		return nil
	}).OnSubmit(func(SubmitMsg) tea.Cmd { saved = h.Values(); return nil })
	hs := newTextHarness(t, in, 20)
	hs.typed("bad")
	hs.send(enter)
	if saved != nil || len(h.Values()) != 2 {
		t.Fatalf("an invalid value was submitted or added: %q", h.Values())
	}

	press(t, hs, up, "two", "one")
	hs.send(enter)
	if want := []string{"one", "two", "one"}; !slices.Equal(saved, want) {
		t.Fatalf("when submitted, the history was %q, want %q", saved, want)
	}
	// The text is still in the input, and is now also the newest value. Up goes
	// past it, so the key does something.
	press(t, hs, up, "two", "one")
	press(t, hs, down, "two", "one", "one")

	in.SetValue("")
	press(t, hs, up, "one", "two")
}

// TestTextHistoryEdits checks that an edited value keeps its edits until the
// next submit, that the history doesn't, and that undo stays within a value.
func TestTextHistoryEdits(t *testing.T) {
	h := NewHistory("one", "two")
	in := NewText().History(h)
	hs := newTextHarness(t, in, 20)
	hs.typed("dra")
	press(t, hs, up, "two")
	hs.send(ctrlZ)
	if got := in.Value(); got != "two" {
		t.Fatalf("undo left the value shown for %q", got)
	}
	hs.typed("!")
	press(t, hs, up, "one")
	press(t, hs, down, "two!", "dra")
	press(t, hs, up, "two!")
	hs.send(enter)
	if got, want := h.Values(), []string{"one", "two", "two!"}; !slices.Equal(got, want) {
		t.Fatalf("values %q, want %q", got, want)
	}
	in.SetValue("")
	press(t, hs, up, "two!", "two", "one")
	press(t, hs, down, "two", "two!", "")
}

func TestTextHistoryChange(t *testing.T) {
	var got []string
	in := NewText().History(NewHistory("one")).Suggest(Complete("one two")).
		OnChange(func(m ChangeMsg) tea.Cmd { got = append(got, m.Value); return nil })
	hs := newTextHarness(t, in, 20)
	hs.send(up)
	hs.want(" one_~~~") // the suggestion is for the value brought back
	hs.send(up, down)
	if want := []string{"one", ""}; !slices.Equal(got, want) {
		t.Fatalf("changes %q, want %q", got, want)
	}
}

// TestHistoryShared checks that an input keeps its place in a history while
// another adds values to it, and values are dropped to keep to its limit.
func TestHistoryShared(t *testing.T) {
	h := NewHistory("one", "two", "three").Limit(3)
	a := newTextHarness(t, NewText().History(h), 20)
	b := newTextHarness(t, NewText().History(h), 20)
	press(t, a, up, "three", "two")
	b.typed("four")
	b.send(enter) // drops "one"
	press(t, a, up, "two")
	press(t, a, down, "three", "four", "")

	press(t, a, up, "four", "three", "two")
	for _, v := range []string{"five", "six"} { // drops "two", which a shows, and "three"
		h.Add(v)
	}
	press(t, a, up, "two")
	press(t, a, down, "four", "five", "six", "")
}

// TestAreaHistory checks that up and down move the caret in the text, and go
// through the history only from its first and its last row.
func TestAreaHistory(t *testing.T) {
	a := NewArea().Rows(1, 5).History(NewHistory("one", "alpha beta gamma delta"))
	hs := newAreaHarness(t, a, 14, 6)
	hs.typed("x\ny")
	hs.send(up)
	hs.want(" x_\n y")
	hs.send(up)
	hs.want(" alpha beta\n gamma delta_")
	// It's one line, but takes two rows.
	hs.send(up)
	hs.want(" alpha beta _\n gamma delta")
	hs.send(up)
	hs.want(" one_")
	// At the oldest value, up moves the caret as it does without a history.
	hs.send(up)
	hs.want(" _ne")
	hs.send(down)
	hs.want(" alpha beta\n gamma delta_")
	hs.send(up, down)
	hs.want(" alpha beta\n gamma delta_")
	hs.send(down)
	hs.want(" x\n y_")
}

// TestAreaHistoryScrolls checks that the end of a value taller than the field
// is in sight when it's brought back.
func TestAreaHistoryScrolls(t *testing.T) {
	hs := newAreaHarness(t, NewArea().Rows(1, 2).History(NewHistory("a\nb\nc\nd")), 14, 6)
	hs.send(up)
	hs.want(" c\n d_          ┃")
	hs.send(down)
	hs.want(" _")
}

// TestAreaHistorySubmit checks that an area adds what it submits, and that it
// can share a history with a text input, which joins its lines.
func TestAreaHistorySubmit(t *testing.T) {
	h := NewHistory()
	hs := newAreaHarness(t, NewArea().History(h), 20, 6)
	hs.typed("a\nb")
	hs.send(altEnter)
	if got, want := h.Values(), []string{"a\nb"}; !slices.Equal(got, want) {
		t.Fatalf("values %q, want %q", got, want)
	}
	text := newTextHarness(t, NewText().History(h), 20)
	press(t, text, up, "a b")
	press(t, text, down, "")
}

// TestAreaHistoryWithoutFrame checks that an area that wasn't drawn goes by
// its lines.
func TestAreaHistoryWithoutFrame(t *testing.T) {
	a := NewArea().History(NewHistory("one")).SetValue("x\ny")
	for _, want := range []bloom.Pos{{Col: 1}, {Col: 3}} {
		a.HandleKey(up, nil)
		if got := a.Editor().Cursor(); got != want {
			t.Fatalf("caret at %+v, want %+v", got, want)
		}
	}
	if got := a.Value(); got != "one" {
		t.Fatalf("value %q", got)
	}
	a.HandleKey(down, nil)
	if got := a.Value(); got != "x\ny" {
		t.Fatalf("value %q", got)
	}
}
