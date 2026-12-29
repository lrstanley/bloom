// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/petals/internal/redraw"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var f2 = tea.KeyPressMsg{Code: tea.KeyF2}

// editableHarness draws an Editable above a Text with a root, and passes both
// messages the way a program does. They share the root's focus.
type editableHarness struct {
	t     *testing.T
	r     *bloom.Root
	focus bloom.Focus
	in    *Editable
	other *Text
	w     int
	out   string
	sent  []string // the values submitted
}

func newEditableHarness(t *testing.T, in *Editable, w int) *editableHarness {
	t.Helper()
	hs := &editableHarness{t: t, in: in, w: w, other: NewText().Look(Inline).SetID("other")}
	hs.r = bloom.New(bloom.WithFocus(&hs.focus))
	hs.in.FocusFrom(&hs.focus).Look(Inline).OnSubmit(func(msg SubmitMsg) tea.Cmd {
		hs.sent = append(hs.sent, msg.Value)
		return nil
	})
	hs.other.FocusFrom(&hs.focus)
	hs.in.Focus()
	hs.draw()
	return hs
}

func (hs *editableHarness) draw() {
	hs.out = screen(hs.r.ViewSize(hs.w, 3, bloom.Column(hs.in, bloom.Fixed(1, hs.other))))
}

// send handles each message as a program does, and draws after it. It returns
// the commands that the editable gave.
func (hs *editableHarness) send(msgs ...tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, msg := range msgs {
		cmds = append(cmds, hs.r.Update(msg))
		cmd, _ := hs.in.Update(msg, hs.r.Frame())
		cmds = append(cmds, cmd)
		hs.other.Update(msg, hs.r.Frame())
		hs.draw()
	}
	return tea.Batch(cmds...)
}

func (hs *editableHarness) typed(s string) {
	for _, r := range s {
		hs.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (hs *editableHarness) click(x, y int) {
	m := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}
	hs.send(tea.MouseClickMsg(m), tea.MouseReleaseMsg(m))
}

func (hs *editableHarness) want(want string) {
	hs.t.Helper()
	if hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

// wantState checks the value, whether it's being edited, and what was
// submitted so far.
func (hs *editableHarness) wantState(value string, editing bool, sent ...string) {
	hs.t.Helper()
	if hs.in.Value() != value || hs.in.Editing() != editing || !slices.Equal(hs.sent, sent) {
		hs.t.Fatalf("value %q, editing %v, sent %q; want %q, %v, %q",
			hs.in.Value(), hs.in.Editing(), hs.sent, value, editing, sent)
	}
}

func notBad(s string) error {
	if s == "bad" {
		return errors.New("not that")
	}
	return nil
}

func TestEditableKeys(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Width(8).SetValue("api"), 40)
	hs.want("api ✎")
	hs.typed("x") // typing doesn't start an edit
	hs.wantState("api", false)

	hs.send(enter)
	hs.want("api_      [enter] ✓  [esc] ✗")
	hs.typed("-v2")
	hs.want("api-v2_   [enter] ✓  [esc] ✗")
	hs.wantState("api", true)
	hs.send(enter)
	hs.want("api-v2 ✎")
	hs.wantState("api-v2", false, "api-v2")

	hs.send(f2)
	hs.typed("3")
	hs.send(esc)
	hs.want("api-v2 ✎")
	hs.wantState("api-v2", false, "api-v2")

	// An edit that changes nothing sends nothing, and undo doesn't go back to
	// an earlier edit.
	hs.send(f2, ctrlZ, enter)
	hs.wantState("api-v2", false, "api-v2")

	// The field grows with the text.
	hs.send(f2)
	hs.typed("-more")
	hs.want("api-v2-more_  [enter] ✓  [esc] ✗")
}

func TestEditableMouse(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Width(8).SetValue("api"), 40)
	hs.other.Focus()
	hs.draw()
	hs.want("api\n_")
	hs.send(tea.MouseMotionMsg{X: 1})
	hs.want("api ✎\n_")

	hs.click(1, 0)
	hs.wantState("api", false) // one click only focuses it
	if !hs.in.Focused() {
		t.Fatal("a click didn't focus it")
	}
	hs.click(1, 0)
	hs.wantState("api", true)
	if s, ok := hs.r.Selection(); ok && s != "" {
		t.Fatalf("the double click also selected %q", s)
	}
	hs.typed("s")
	hs.click(strings.Index(hs.out, "["), 0) // the keys can be clicked
	hs.wantState("apis", false, "apis")

	hs.click(5, 0) // the pencil
	hs.wantState("apis", true, "apis")
	hs.typed("x")
	hs.click(strings.Index(hs.out, "[esc]"), 0)
	hs.wantState("apis", false, "apis")
}

// In a node that can take the focus, a click on the keys beside the field keeps
// the focus on the editable, and one past them leaves it.
func TestEditableInPane(t *testing.T) {
	for _, tt := range []struct {
		name    string
		x       func(row string) int
		value   string
		focused bool
	}{
		{"cancel", func(row string) int { return strings.Index(row, "[esc]") }, "api", true},
		{"blank", func(string) int { return 58 }, "apix", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var focus bloom.Focus
			r := bloom.New(bloom.WithFocus(&focus))
			in := NewEditable().FocusFrom(&focus).Look(Inline).SetValue("api")
			draw := func() string {
				return screen(r.ViewSize(60, 1, bloom.Box(lipgloss.NewStyle(), in).ID("pane").Focusable()))
			}
			in.Edit()
			in.HandleKey(tea.KeyPressMsg{Code: 'x', Text: "x"}, nil)
			m := tea.Mouse{X: tt.x(draw()), Button: tea.MouseLeft}
			for _, msg := range []tea.Msg{tea.MouseClickMsg(m), tea.MouseReleaseMsg(m)} {
				r.Update(msg)
				in.Update(msg, r.Frame())
				draw()
			}
			if in.Value() != tt.value || in.Editing() || in.Focused() != tt.focused {
				t.Fatalf("value %q, editing %v, focused %v; want %q, false, %v",
					in.Value(), in.Editing(), in.Focused(), tt.value, tt.focused)
			}
		})
	}
}

// A value over the limit isn't cut by an edit that changes nothing.
func TestEditableOverLimit(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Limit(4).SetValue("abcdefg"), 40)
	hs.in.Edit()
	hs.in.Submit()
	hs.wantState("abcdefg", false)
	hs.in.Edit()
	hs.draw()
	hs.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	hs.in.Submit()
	hs.wantState("abc", false, "abc")
}

func TestEditableInvalid(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Width(8).Required(true).Validate(notBad).SetValue("a"), 44)
	hs.send(enter, tea.KeyPressMsg{Code: tea.KeyBackspace})
	hs.typed("bad")
	hs.want("bad_      [enter] ✓  [esc] ✗") // not before it's submitted
	hs.send(enter)
	hs.want("bad_      ✗ not that  [enter] ✓  [esc] ✗")
	hs.wantState("a", true)
	hs.typed("!")
	hs.want("bad!_     [enter] ✓  [esc] ✗") // kept up to date
	hs.send(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	hs.want("_         ✗ required  [enter] ✓  [esc] ✗")
	hs.send(esc)
	hs.want("a ✎")

	// An error that doesn't fit beside the field goes under it.
	hs.w = 16
	hs.send(enter, tea.KeyPressMsg{Code: tea.KeyBackspace}, enter)
	hs.want("_\n✗ required")
}

func TestEditableLeave(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Width(8).Validate(notBad).SetValue("a"), 40)
	hs.send(enter)
	hs.typed("b")
	hs.send(tab)
	hs.wantState("ab", false, "ab")
	hs.want("ab\n_")

	// What isn't valid stays open, and the edit goes on once the focus is back.
	hs.in.SetValue("ba")
	hs.in.Focus()
	hs.send(enter)
	hs.typed("d")
	hs.send(tab)
	hs.want("bad       ✗ not that\n_")
	hs.typed("x") // goes to the other input
	hs.wantState("ba", true, "ab")
	hs.send(tab)
	hs.typed("ge")
	hs.send(tab)
	hs.wantState("badge", false, "ab", "badge")

	// The focus can leave and be back before Update sees it.
	hs.in.Focus()
	hs.send(enter)
	hs.typed("s")
	hs.other.Focus()
	hs.in.Focus()
	hs.send(tea.FocusMsg{})
	hs.wantState("badges", false, "ab", "badge", "badges")

	hs.in.CancelOnLeave(true)
	hs.send(enter)
	hs.typed("!")
	hs.send(tab)
	hs.wantState("badges", false, "ab", "badge", "badges")
}

// TestEditableEdit checks that an edit the program starts gives the focus back,
// unless the user has moved it.
func TestEditableEdit(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().SetValue("a"), 50)
	for name, tt := range map[string]struct {
		end  tea.Msg
		want bloom.ID
	}{
		"submit": {enter, "other"},
		"cancel": {esc, "other"},
	} {
		hs.other.Focus()
		hs.in.Edit()
		hs.draw()
		if !hs.in.Focused() || !hs.in.Editing() {
			t.Fatalf("%s: Edit left it focused %v, editing %v", name, hs.in.Focused(), hs.in.Editing())
		}
		hs.typed("b")
		hs.send(tt.end)
		if got := hs.focus.Current(); got != tt.want || hs.in.Editing() {
			t.Fatalf("%s: the focus is on %q, want %q", name, got, tt.want)
		}
	}

	hs.other.Focus()
	hs.in.Edit()
	hs.focus.Set("elsewhere")
	hs.send(tea.FocusMsg{})
	if got := hs.focus.Current(); got != "elsewhere" || hs.in.Editing() {
		t.Fatalf("the focus is on %q, editing %v", got, hs.in.Editing())
	}
}

func TestEditableSaveWith(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var fail error
		var saved []string
		in := NewEditable().Width(8).SetValue("a").SaveWith(func(v string) error {
			saved = append(saved, v)
			return fail
		})
		hs := newEditableHarness(t, in, 50)

		// finish runs the save that cmd started, and gives its result.
		finish := func(cmd tea.Cmd) {
			t.Helper()
			for _, msg := range run(cmd) {
				if msg, ok := msg.(saveMsg); ok {
					hs.send(msg)
					return
				}
			}
			t.Fatal("nothing was saved")
		}

		hs.send(enter)
		hs.typed("b")
		cmd := hs.send(enter)
		hs.want("ab") // no spinner yet, as it may be quick
		hs.wantState("ab", false)
		time.Sleep(savingAfter)
		hs.draw()
		if !in.IsSaving() || !strings.HasSuffix(hs.out, " saving…") {
			t.Fatalf("saving %v, drew %q", in.IsSaving(), hs.out)
		}
		hs.send(enter)   // can't be edited
		in.SetValue("a") // the program doesn't know the new value yet
		hs.wantState("ab", false)
		finish(cmd)
		hs.want("ab  ✓ saved")
		hs.wantState("ab", false, "ab")
		time.Sleep(redraw.TipFor)
		hs.draw()
		hs.want("ab ✎")

		// A save that fails opens the field again, and enter tries again.
		fail = errors.New("offline")
		hs.send(enter)
		hs.typed("c")
		finish(hs.send(enter))
		hs.want("abc_      ✗ offline  [enter] ✓  [esc] ✗")
		hs.wantState("ab", true, "ab")
		fail = nil
		finish(hs.send(enter))
		hs.wantState("abc", false, "ab", "abc")

		// If the focus has moved on by the time it fails, the focus stays there.
		// Leaving the field again doesn't save again, but enter does.
		fail = errors.New("offline")
		hs.send(enter)
		hs.typed("d")
		finish(hs.send(tab))
		hs.want("abcd      ✗ offline\n_")
		hs.send(tab, tab)
		hs.wantState("abc", true, "ab", "abc")
		fail = nil
		hs.send(tab)
		finish(hs.send(enter))
		hs.wantState("abcd", false, "ab", "abc", "abcd")

		// Setting the value ends a save.
		hs.send(enter)
		hs.typed("e")
		cmd = hs.send(enter)
		in.SetValue("z")
		finish(cmd)
		hs.wantState("z", false, "ab", "abc", "abcd")
		if want := []string{"ab", "abc", "abc", "abcd", "abcd", "abcde"}; !slices.Equal(saved, want) {
			t.Fatalf("saved %q, want %q", saved, want)
		}
	})
}

// TestEditableSaving saves with the program's own messages.
func TestEditableSaving(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Width(8).SetValue("a"), 50)
	hs.in.OnSubmit(func(SubmitMsg) tea.Cmd { return hs.in.Saving() })
	hs.send(enter)
	hs.typed("b")
	hs.send(enter)
	if !hs.in.IsSaving() || hs.in.Value() != "ab" {
		t.Fatalf("saving %v, value %q", hs.in.IsSaving(), hs.in.Value())
	}
	hs.in.SaveDone(errors.New("offline"))
	hs.draw()
	hs.want("ab_       ✗ offline  [enter] ✓  [esc] ✗")
	hs.send(esc)
	hs.want("a ✎")
	if hs.in.SaveDone(nil) != nil {
		t.Fatal("SaveDone did something with nothing being saved")
	}

	hs.send(enter)
	hs.typed("c")
	hs.send(enter)
	hs.in.Disabled(true)
	hs.in.SaveDone(errors.New("offline"))
	hs.draw()
	hs.want("a  ✗ offline") // it can't be edited, so it stays closed
}

func TestEditableSetValue(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().SetValue("one\ntwo"), 50)
	hs.wantState("one two", false)
	hs.send(enter)
	hs.typed("!")
	hs.in.SetValue("one\ntwo") // the same, so the edit goes on
	hs.wantState("one two", true)
	hs.in.SetValue("three")
	hs.wantState("three", false)
	hs.send(enter, esc)
	hs.wantState("three", false)
}

func TestEditableDisabled(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().SetValue("a"), 40)
	hs.send(enter)
	hs.typed("b")
	hs.in.Disabled(true)
	hs.draw()
	hs.want("a")
	hs.click(0, 0)
	hs.click(0, 0)
	hs.in.Edit()
	hs.wantState("a", false)
}

func TestEditablePaste(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Restrict(IsDigit).Limit(4).SetValue("80"), 40)
	hs.send(tea.PasteMsg{Content: "1"}) // not being edited
	hs.send(enter, tea.PasteMsg{Content: "x443"}, enter)
	hs.wantState("8044", false, "8044")
}

// TestEditableOwnFocus uses an editable without a Root's focus, and passes it
// its keys.
func TestEditableOwnFocus(t *testing.T) {
	in := NewEditable().SetValue("a")
	if _, used := in.HandleKey(tea.KeyPressMsg{Code: 'x', Text: "x"}, nil); used {
		t.Fatal("used a letter while it isn't edited")
	}
	in.HandleKey(enter, nil)
	in.HandleKey(tea.KeyPressMsg{Code: 'b', Text: "b"}, nil)
	in.Blur()
	cmd, _ := in.Update(tea.FocusMsg{}, nil)
	if msgs := run(cmd); len(msgs) != 1 || msgs[0] != (SubmitMsg{ID: in.ID(), Value: "ab"}) {
		t.Fatalf("sent %v", msgs)
	}
	if _, used := in.HandleKey(enter, nil); used {
		t.Fatal("used a key without the focus")
	}
}

func TestEditableRebind(t *testing.T) {
	keys, err := key.NewMap(map[string][]string{"editable.start": {"e"}, "editable.cancel": {}})
	if err != nil {
		t.Fatal(err)
	}
	hs := newEditableHarness(t, NewEditable().Width(4).Rebind(keys).SetValue("a"), 40)
	hs.send(enter)
	hs.wantState("a", false)
	hs.typed("e")
	hs.want("a_    [enter] ✓  ✗") // it can still be canceled with a click
}

func TestEditableNarrow(t *testing.T) {
	hs := newEditableHarness(t, NewEditable().Label("Name").Prefix("@").SetValue("a-long-value"), 16)
	hs.want("Name @ a-long… ✎")
	hs.send(enter)
	hs.want("Name @ ng-value_")
	for w := range 16 {
		hs.w = w
		hs.draw() // doesn't panic
	}
}

// TestEditableStays checks that the text doesn't move when an edit starts, in
// any look.
func TestEditableStays(t *testing.T) {
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	at := func(out string) (x, y int) {
		for y, l := range strings.Split(out, "\n") {
			if before, _, ok := strings.Cut(l, "api"); ok {
				return len([]rune(before)), y
			}
		}
		return -1, -1
	}
	for _, look := range looks {
		in := NewEditable().Styles(EditableStylesFor(sc, look.look, PencilOnHover)).Label("Name").SetValue("api")
		draw := func() string { return screen(bloom.New().ViewSize(60, 5, in)) }
		x, y := at(draw())
		in.Edit()
		if ex, ey := at(draw()); ex != x || ey != y {
			t.Errorf("%v: the text moved from %d,%d to %d,%d", look.look, x, y, ex, ey)
		}
	}
}

func TestEditableCue(t *testing.T) {
	for _, tt := range []struct {
		cue              Cue
		blurred, focused string
	}{
		{PencilOnHover, "api", "api ✎"},
		{Pencil, "api ✎", "api ✎"},
		{Underlined, "api", "api"},
	} {
		t.Run(tt.cue.String(), func(t *testing.T) {
			hs := newEditableHarness(t, NewEditable().Cue(tt.cue).SetValue("api"), 40)
			hs.want(tt.focused)
			hs.focus.Set("other")
			hs.draw()
			hs.want(tt.blurred + "\n_")
			hs.click(1, 0)
			hs.click(1, 0)
			hs.wantState("api", true)
		})
	}

	// The pencil can be clicked before the pointer has been over the text.
	hs := newEditableHarness(t, NewEditable().Cue(Pencil).SetValue("api"), 40)
	hs.focus.Set("other")
	hs.draw()
	hs.click(4, 0)
	hs.wantState("api", true)

	hs = newEditableHarness(t, NewEditable().Cue(Pencil).SetValue("api").Disabled(true), 40)
	hs.want("api")
	if got := Cue(9).String(); got != "cue(9)" {
		t.Errorf("an unknown cue is %q", got)
	}
}
