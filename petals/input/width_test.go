// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// checkWidths checks the inputs that build returns in each look and a few sizes. The emoji is
// in each of them.
func checkWidths(t *testing.T, h int, build func(heart string, look Look) []bloom.Child) {
	t.Helper()
	for _, l := range looks {
		for _, w := range []int{70, 34, 20} {
			for i := range build("", l.look) {
				widthtest.Check(t, w, h, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					c := build(heart, l.look)[i]
					return func() bloom.Child { return c }, nil
				})
			}
		}
	}
}

// heartStyles returns the styles of look with heart in its glyphs.
func heartStyles(heart string, look Look) Styles {
	s := StylesFor(style.Default().Scope, look)
	s.Mark, s.Clear, s.StepUp, s.StepDown = heart, heart, heart, heart
	return s
}

func TestTextWidth(t *testing.T) {
	t.Parallel()
	checkWidths(t, 4, func(heart string, look Look) []bloom.Child {
		text := func() *Text { return NewText().Styles(heartStyles(heart, look)).Prefix(heart).Suffix(heart) }
		return []bloom.Child{
			text().Label(heart + "Name").SetValue(heart + "ab").Clearable(true).Counter(true),
			text().Label(heart + "Name").Placeholder(heart + " a placeholder that's long enough to be cut " + heart),
			text().SetValue(heart + " a value that's long enough to be scrolled to its end " + heart),
			text().SetValue(heart + "ab").SetErr(errors.New(heart + " isn't a name")),
			text().SetValue(heart + "ab").Suggest(func(s string) string { return s + heart + " and the rest of it" }),
			text().Label(heart).SetValue(heart + "ab").Disabled(true),
		}
	})
}

func TestAreaWidth(t *testing.T) {
	t.Parallel()
	checkWidths(t, 9, func(heart string, look Look) []bloom.Child {
		area := func() *Area { return NewArea().Styles(heartStyles(heart, look)).Label(heart + "Note") }
		chip := area()
		chip.InsertChip(textedit.Chip{Label: heart + " a chip"}, nil)
		return []bloom.Child{
			area().SetValue(heart + " text that wraps, with " + heart + " in some of its words").Prompt(heart + " ").Counter(true),
			area().Placeholder(heart + " a placeholder that wraps " + heart).Prompt(heart + "> ").LineNumbers(true),
			area().SetValue(heart + "\nab" + heart).Wrap(bloom.WrapNone).SetErr(errors.New(heart + " isn't allowed")),
			chip,
		}
	})
}

func TestPINWidth(t *testing.T) {
	t.Parallel()
	checkWidths(t, 5, func(heart string, look Look) []bloom.Child {
		pin := func() *PIN {
			s := PINStylesFor(style.Default().Scope, look)
			s.Mark, s.Mask, s.Separator = heart, heart, heart
			return NewPIN(6).Styles(s).Label(heart + "Code").Placeholder(heart)
		}
		wrong := pin().Mask(true)
		wrong.Reject(errors.New(heart + " is wrong"))
		wrong.endShake()
		return []bloom.Child{
			pin().SetValue("123").Group(3),
			wrong,
		}
	})
}

// TestPINFits checks that only characters that fit in a cell of any terminal go in one.
func TestPINFits(t *testing.T) {
	t.Parallel()
	m := NewPIN(4).Restrict(nil).SetValue(widthtest.Emoji + "世🇺a")
	if got, want := m.Value(), widthtest.Plain+"a"; got != want {
		t.Errorf("the value is %q, want %q", got, want)
	}
}

func TestSecretWidth(t *testing.T) {
	t.Parallel()
	checkWidths(t, 5, func(heart string, look Look) []bloom.Child {
		secret := func() *Secret {
			s := SecretStylesFor(style.Default().Scope, look)
			s.Styles = heartStyles(heart, look)
			s.Show, s.Hide, s.Copy = heart+" show", heart+" hide", heart+" copy"
			s.MeterFull, s.MeterEmpty = heart, heart
			return NewSecret().Styles(s).Label(heart + "Token").Prefix(heart).Copyable(true)
		}
		shown := secret().SetValue(heart + "ab" + heart)
		shown.Reveal()
		typed := secret().Mask(heart)
		typed.Editor().Insert("typed")
		return []bloom.Child{
			secret().Placeholder(heart + " a placeholder that's long enough to be cut " + heart),
			secret().SetValue("secret").Mask(heart + heart + " hidden").Clearable(true),
			secret().SetValue("secret").Strength(func(string) Strength { return Fair }),
			shown, typed,
		}
	})
}

func TestNumberWidth(t *testing.T) {
	t.Parallel()
	for _, stepper := range []Stepper{Sides, Stacked, Arrows} {
		checkWidths(t, 4, func(heart string, look Look) []bloom.Child {
			number := func() *Number {
				s := NumberStylesFor(style.Default().Scope, look, stepper)
				s.Mark, s.Less, s.More, s.Hint = heart, heart, heart, heart
				return NewNumber().Styles(s).Label(heart + "Size").Suffix(heart).Thousands(heart)
			}
			return []bloom.Child{
				number().SetValue(1234567),
				number().Min(0).Max(20000).SetValue(1234).Track(8),
				number().SetValue(1234).SetErr(errors.New(heart + " is too large")),
			}
		})
	}
}

// TestNumberEdit checks that a click on a number puts the caret before the digit that's there.
func TestNumberEdit(t *testing.T) {
	t.Parallel()
	for method, want := range map[ansi.Method]int{ansi.WcWidth: 2, ansi.GraphemeWidth: 1} {
		m := NewNumber().Thousands(widthtest.Emoji).SetValue(1234)
		m.edit(3, method)
		if got := m.Editor().Cursor().Col; got != want {
			t.Errorf("with method %d, the caret is at %d, want %d", method, got, want)
		}
	}
}

func TestMaskedWidth(t *testing.T) {
	t.Parallel()
	checkWidths(t, 4, func(heart string, look Look) []bloom.Child {
		mask := Mask{Prefix: heart + " ", Segments: []Segment{
			{Name: "first", Width: 3, After: heart + "-", Placeholder: heart + "__"},
			{Name: "second", Width: 3},
		}}
		masked := func() *Masked {
			return NewMasked(mask).Styles(heartStyles(heart, look)).Label(heart + "Code").Prefix(heart).Suffix(heart).Stepper(true)
		}
		return []bloom.Child{masked(), masked().SetErr(errors.New(heart + " is wrong"))}
	})
}

// heartEditable returns an editable in look with heart in all of its texts.
func heartEditable(heart string, look Look) *Editable {
	s := EditableStylesFor(style.Default().Scope, look, Pencil)
	s.Styles = heartStyles(heart, look)
	s.Pencil, s.Save, s.Cancel, s.Saving, s.Saved = heart, heart+" save", heart+" cancel", heart+" saving", heart+" saved"
	s.Spinner.Spin = feedback.NewSpin(time.Hour, heart)
	return NewEditable().Styles(s).Label(heart + "Name").Prefix(heart).Suffix(heart).SetValue(heart + "ab")
}

func TestEditableWidth(t *testing.T) {
	t.Parallel()
	checkWidths(t, 4, func(heart string, look Look) []bloom.Child {
		open, wrong, saved := heartEditable(heart, look), heartEditable(heart, look), heartEditable(heart, look)
		open.Edit()
		wrong.Validate(func(string) error { return errors.New(heart + " isn't a name") })
		wrong.Edit()
		wrong.Submit()
		saved.savedUntil = time.Now().Add(time.Hour)
		return []bloom.Child{
			heartEditable(heart, look), heartEditable(heart, look).SetValue("").Placeholder(heart + " none"), open, wrong, saved,
		}
	})
}

func TestEditableSavingWidth(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		checkWidths(t, 4, func(heart string, look Look) []bloom.Child {
			m := heartEditable(heart, look)
			m.Saving()
			time.Sleep(2 * savingAfter)
			return []bloom.Child{m}
		})
	})
}
