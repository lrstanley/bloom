// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// DialogStyles is how a [Dialog] is drawn, and how it appears and goes. Make
// them from a scope with [DefaultDialogStyles] or [DialogStylesFor].
//
// The buttons and the input draw themselves, from the theme.
type DialogStyles struct {
	// Box is the box around the dialog. The title is on its top border, and
	// the scrollbar in the last column of its right padding.
	Box lipgloss.Style
	// Title is the style of the title. It's drawn onto the border's fill.
	Title lipgloss.Style
	// Text is the style of [Dialog.Text], and Detail that of
	// [Dialog.Detail].
	Text, Detail lipgloss.Style

	// Ask is the line that says what to type, for [Dialog.Require], with %s
	// where the text to type goes. That text is drawn in Name.
	Ask  string
	Name lipgloss.Style
	// Partial is shown under the input while what's typed is only the start
	// of what it has to be, in Detail. Mismatch is shown once it's something
	// else, in MismatchStyle.
	Partial, Mismatch string
	MismatchStyle     lipgloss.Style

	// Scrollbar is the style of the scrollbar, which shows while the text
	// doesn't all fit. ScrollbarHover is its style under the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle

	// Backdrop is the effects drawn over what's under the dialog, such as
	// [fx.Dim]. Empty leaves it as it is.
	Backdrop []fx.Effect
	// Open is how the dialog appears, and Close is how it goes. One that can
	// move flies out of the dialog's middle, or back into it, and any other
	// fades. The zero value of either is instant.
	Open, Close style.Transition
}

// DefaultDialogStyles returns the styles for a dialog over sc in the
// [style.Primary] tone.
func DefaultDialogStyles(sc style.Scope) DialogStyles { return DialogStylesFor(sc, style.Primary) }

// DialogStylesFor returns the styles for a dialog over sc, with its title in
// tone t. The dialog is on the [style.Raised] layer of the theme.
func DialogStylesFor(sc style.Scope, t style.Tone) DialogStyles {
	th := sc.Theme()
	sc = th.On(style.Raised)
	title := sc.Heading()
	if t != style.Neutral {
		title = sc.ToneText(t).Bold(true)
	}
	return DialogStyles{
		Box:            sc.Frame(style.Neutral, style.Idle).Padding(1, 2),
		Title:          title,
		Text:           sc.Text(),
		Detail:         sc.Muted(),
		Ask:            "Type %s to confirm.",
		Name:           title,
		Partial:        "doesn't match yet",
		Mismatch:       "✗ doesn't match",
		MismatchStyle:  sc.ToneText(style.Danger),
		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},
		Backdrop:       []fx.Effect{fx.Dim{Amount: 0.5}},
		Open:           th.Motion(style.MotionDialog),
		Close:          th.Motion(style.MotionClose),
	}
}
