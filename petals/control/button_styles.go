// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"time"

	"bloomfx.dev/petals/feedback"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// ButtonLook holds how a [Button] looks in one state.
type ButtonLook struct {
	// Face is the button itself: its fill, its text, and its padding, which
	// is drawn in the fill. Give the face the same size in every state, so
	// that nothing moves when the state changes.
	Face lipgloss.Style
	// Bracket is the style of [ButtonStyles.Open] and [ButtonStyles.Close],
	// on either side of the face.
	Bracket lipgloss.Style
	// Box is the frame around the face and the key, for example the line of
	// a [BoxedButtonStylesFor] button. Use a plain style for no frame.
	Box lipgloss.Style
	// Key is the style of the button's key. With
	// [ButtonStyles.KeyFilled], the key is on a fill of its own, joined
	// to the end of the face. Otherwise it's drawn in the face after the
	// label, onto the face's fill.
	Key lipgloss.Style
}

// ButtonStyles holds how a [Button] looks in each state. Make one in a tone
// and a variant with [ButtonStylesFor], or with a line around it, three rows
// tall, with [BoxedButtonStylesFor].
type ButtonStyles struct {
	// These are the looks of each state:
	//
	//   - Idle: at rest.
	//   - Hover: under the pointer.
	//   - Focused: while it has focus.
	//   - FocusedHover: while it has focus and is under the pointer.
	//   - Pressed: while it's pressed.
	//   - Disabled: while it's disabled, or its status keeps it
	//     from running.
	//   - DisabledFocused: while its status keeps it from running and it has
	//     focus. Such a button still takes focus, so that keyboard users can
	//     reach the reason.
	Idle, Hover, Focused, FocusedHover, Pressed, Disabled, DisabledFocused ButtonLook

	// Open and Close go on either side of the face, in the look's Bracket
	// style, for example an outline's "[" and "]". Empty draws none.
	Open, Close string

	// KeyFilled draws the key on a fill of its own, joined to the end of the
	// face. Otherwise the key is drawn in the face, after the label.
	KeyFilled bool

	// Mnemonic is drawn over the letter of the label that is the button's
	// key, for a [Button.Mnemonic] button.
	Mnemonic lipgloss.Style

	// HoldFill is the part of a [Button.Hold] button's face that has been
	// held so far, which grows across it. HoldTrack is the rest of the face.
	HoldFill, HoldTrack lipgloss.Style

	// Spinner is the animation of a loading button's spinner, for example
	// [feedback.QuadGap]. It's drawn in the button's own style. With motion
	// off, only its first frame is shown.
	Spinner feedback.Spin

	// Flash is how long the button is drawn pressed after a key or a click
	// presses it. Zero turns the flash off.
	Flash time.Duration

	// Marks holds how a [Button.Status] marks the button: the mark before
	// its label, the suffix after its key, and whether the button is dimmed.
	Marks feedback.Styles
}

// DefaultButtonStyles returns the styles of a [style.Neutral] [style.Solid]
// button on sc.
func DefaultButtonStyles(sc style.Scope) ButtonStyles {
	return ButtonStylesFor(sc, style.Neutral, style.Solid)
}

// ButtonStylesFor returns the styles of a button on sc, one row tall, in
// tone t and variant v, as [style.Scope.Tone] draws them. An outline is
// drawn in brackets, as "[ Save ]". A press inverts the button.
//
// The key is drawn as part of the button. On a solid or soft button, the key
// is joined to the end of the face, on a fill one step from the face's. For
// a solid button that is the tone's soft fill, and for a soft one it's the
// soft fill's pressed shade.
//
// If that fill doesn't show apart from the face's, or the button is another
// variant, the key is in the face after the label. There it isn't bold, and
// it's muted if the face has no fill.
func ButtonStylesFor(sc style.Scope, t style.Tone, v style.Variant) ButtonStyles {
	// keyFill returns what a filled button's key is drawn on, in state st.
	keyFill := func(st style.State) lipgloss.Style {
		if v == style.Solid {
			return sc.Tone(t, style.Soft, st)
		}
		return sc.Tone(t, style.Soft, st|style.Active)
	}
	filled := (v == style.Solid || v == style.Soft) &&
		blend.Apart(keyFill(style.Idle).GetBackground(), sc.Tone(t, v, style.Idle).GetBackground())
	look := func(st style.State) ButtonLook {
		face := sc.Tone(t, v, st)
		switch {
		case st.Has(style.Active):
			face = inverted(face)
		case st.Has(style.Disabled) && st.Has(style.Focus):
			// In the style contract, Disabled wins over Focus. A button
			// that says why it can't run still takes focus, so show the
			// focus as well.
			face = style.Focused(face)
		}
		// A link is underlined, and its padding would be underlined too.
		pad := 1
		if v == style.Link {
			pad = 0
		}
		// The key doesn't show the focus, because the face does.
		kst := st &^ style.Focus
		l := ButtonLook{
			Face:    face.Padding(0, pad),
			Bracket: lipgloss.NewStyle().Foreground(sc.Tone(t, style.Outline, st).GetBorderTopForeground()),
			Box:     lipgloss.NewStyle(),
			// In the face, the key takes the face's colors, or is muted if
			// the face has no fill. It's never bold or underlined.
			Key: lipgloss.NewStyle().Bold(false).Underline(false),
		}
		switch {
		case filled:
			l.Key = keyFill(kst).Bold(false).Padding(0, 1)
		case st.Has(style.Disabled):
		case v == style.Outline, v == style.Ghost, v == style.Link:
			l.Key = l.Key.Foreground(sc.Muted().GetForeground())
		}
		return l
	}

	s := ButtonStyles{
		Idle:            look(style.Idle),
		Hover:           look(style.Hover),
		Focused:         look(style.Focus),
		FocusedHover:    look(style.Focus | style.Hover),
		Pressed:         look(style.Active),
		Disabled:        look(style.Disabled),
		DisabledFocused: look(style.Disabled | style.Focus),
		KeyFilled:       filled,
		Mnemonic:        lipgloss.NewStyle().Underline(true),
		HoldFill:        sc.Tone(t, style.Solid, style.Idle),
		HoldTrack:       sc.Tone(t, style.Soft, style.Idle),
		Spinner:         feedback.QuadGap,
		Marks:           feedback.DefaultStyles(sc),
	}
	if v == style.Outline {
		s.Open, s.Close = "[", "]"
	}
	// The flash follows the theme's feedback motion, because it's a reply
	// to an action. It's cut to the flash constant, which is long enough
	// to see.
	if tr := sc.Theme().Motion(style.MotionFeedback); tr.Enabled() {
		s.Flash = min(tr.Duration, flash)
	}
	return s
}

// flash is the longest time a press is drawn.
const flash = 120 * time.Millisecond

// BoxedButtonStylesFor returns the styles of a button on sc with a line
// around it, three rows tall, in tone t and variant v. The face and the key
// beside it are inside the line.
//
// The line is in the tone. For [style.Neutral] it's the quiet line, which
// takes the primary tone while the button has focus. A disabled button's
// line is quiet, unless it has focus.
func BoxedButtonStylesFor(sc style.Scope, t style.Tone, v style.Variant) ButtonStyles {
	s := ButtonStylesFor(sc, t, v)
	s.Open, s.Close = "", ""
	box := func(l *ButtonLook, st style.State) {
		b := sc.Frame(t, st)
		if st.Has(style.Disabled) && !st.Has(style.Focus) {
			b = b.BorderForeground(sc.Line().GetForeground())
		}
		l.Box = b
	}
	box(&s.Idle, style.Idle)
	box(&s.Hover, style.Hover)
	box(&s.Focused, style.Focus)
	box(&s.FocusedHover, style.Focus|style.Hover)
	box(&s.Pressed, style.Active)
	box(&s.Disabled, style.Disabled)
	box(&s.DisabledFocused, style.Disabled|style.Focus)
	return s
}

// inverted returns st in reverse video, or out of it if st is already
// reversed. Below 256 colors, a fill is drawn with reverse video. Swapping
// it makes a press show at any depth. An underlined style is made italic
// instead when it's reversed (see [style.Scope.Tone]).
func inverted(st lipgloss.Style) lipgloss.Style {
	rev := !st.GetReverse()
	st = st.Reverse(rev)
	if rev && st.GetUnderline() {
		st = st.Underline(false).Italic(true)
	}
	return st
}

// look returns the look for the button's state. Disabled comes first, then
// pressed, then focused, then under the pointer, then at rest.
func (s *ButtonStyles) look(disabled, pressed, focused, hovered bool) *ButtonLook {
	switch {
	case disabled && focused:
		return &s.DisabledFocused
	case disabled:
		return &s.Disabled
	case pressed:
		return &s.Pressed
	case focused && hovered:
		return &s.FocusedHover
	case focused:
		return &s.Focused
	case hovered:
		return &s.Hover
	}
	return &s.Idle
}
