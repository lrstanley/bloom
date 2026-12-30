// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strconv"

	"bloomfx.dev/petals/feedback"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Cue sets how an [Editable] shows that its text can be edited while it isn't
// being edited. A disabled one shows no cue.
type Cue uint8

const (
	// PencilOnHover shows a pencil after the text under the pointer, or while the
	// text has the focus. The pencil's room is kept blank the rest of the time.
	PencilOnHover Cue = iota
	// Pencil shows the pencil all the time, for example for the few values of
	// a page that can be edited.
	Pencil
	// Underlined puts a dotted line under the text and has no pencil, for example
	// for a value in a sentence. With the focus, the line is solid and the text
	// is italic. A terminal that has no dotted lines may draw a solid one, or none.
	Underlined
)

var cueNames = [...]string{"pencil-on-hover", "pencil", "underlined"}

// String returns the cue's name, such as "underlined".
func (c Cue) String() string {
	if int(c) < len(cueNames) {
		return cueNames[c]
	}
	return "cue(" + strconv.Itoa(int(c)) + ")"
}

// EditableStyles holds how an [Editable] looks. Make one from a theme with
// [EditableStylesFor].
type EditableStyles struct {
	// Styles styles the field that the text turns into while it's edited, and
	// the label, the prefix, the suffix and the placeholder at all times. Error
	// and Mark style the error beside the field or under it. The styles of ghost
	// text, the clear button, the counter, line numbers and scrollbars aren't
	// used.
	//
	// Hint draws the keys that save and cancel, beside the field. If AcceptHint
	// is off, they aren't shown, and neither are Save and Cancel.
	Styles

	// View is the box around the text while it isn't edited, ViewHover that
	// under the pointer, and ViewDisabled that of a disabled one. Their frames
	// should be the same size as the field's, so that the text stays where it is
	// when an edit starts. The text is marked with [style.Focused] while it has
	// the keyboard's focus.
	View, ViewHover, ViewDisabled lipgloss.Style

	// Cue is when the pencil shows. Value goes over the style of View or
	// ViewHover for the value alone, without the prefix and the suffix, while it
	// can be edited. In the [Underlined] cue it has the dotted line, which is drawn
	// solid with the focus.
	Cue   Cue
	Value lipgloss.Style

	// Pencil goes after the text to show that it can be edited. A click on it
	// starts an edit. It's drawn in PencilStyle. If it's empty, no room is kept
	// for it.
	Pencil      string
	PencilStyle lipgloss.Style

	// Empty is shown in place of an empty value that has no placeholder, in the
	// style Placeholder, so that there's something to click.
	Empty string

	// Save and Cancel go after the keys that save and cancel, and a click on
	// either does the same as its key. They're drawn in SaveStyle and
	// CancelStyle.
	Save, Cancel           string
	SaveStyle, CancelStyle lipgloss.Style

	// Spinner is shown while a new value is being saved, with the text Saving
	// after it in the spinner's Label style. Saved is shown for a moment once
	// it's saved, in SavedStyle.
	Spinner       feedback.SpinnerStyles
	Saving, Saved string
	SavedStyle    lipgloss.Style
}

// EditableStylesFor returns the styles of an [Editable] for drawing on sc. The
// field is in the given look while the text is edited, and cue shows that it can
// be edited the rest of the time.
func EditableStylesFor(sc style.Scope, look Look, cue Cue) EditableStyles {
	s := EditableStyles{
		Styles: StylesFor(sc, look),
		Cue:    cue,

		Pencil:      "✎",
		PencilStyle: sc.Muted(),
		Empty:       "–",

		Save: "✓", Cancel: "✗",
		SaveStyle:   sc.ToneText(style.Success),
		CancelStyle: sc.Muted(),

		Spinner: feedback.SpinnerStylesFor(sc, feedback.QuadGap, style.Info),
		Saving:  "saving…", Saved: "✓ saved",
		SavedStyle: sc.ToneText(style.Success),
	}
	s.Hint = key.Chips(sc, style.Idle) // the keys are beside the field, not in it
	s.Spinner.Label = sc.ToneText(style.Info)
	if cue == Underlined {
		s.Pencil = ""
		s.Value = lipgloss.NewStyle().UnderlineStyle(lipgloss.UnderlineDotted)
	}

	// The text at rest has blank space where the field has its frame.
	f := s.Field
	view := func(st lipgloss.Style) lipgloss.Style {
		return st.Padding(
			f.GetBorderTopSize()+f.GetPaddingTop(), f.GetBorderRightSize()+f.GetPaddingRight(),
			f.GetBorderBottomSize()+f.GetPaddingBottom(), f.GetBorderLeftSize()+f.GetPaddingLeft(),
		)
	}
	s.View = view(sc.Text())
	s.ViewHover = view(style.Onto(sc.Text(), sc.Row(style.Hover)))
	s.ViewDisabled = view(sc.Subtle())
	return s
}
