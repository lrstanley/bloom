// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// SecretStyles holds how a [Secret] looks. Make one from a theme with
// [SecretStylesFor].
type SecretStyles struct {
	// Styles styles the field and what it shares with a [Text]. The styles of
	// ghost text, the suffix, the counter, line numbers and scrollbars aren't
	// used. Hint draws the key that pastes, in an empty paste-only input. If
	// AcceptHint is off, it isn't shown.
	Styles

	// Mask styles what's shown in place of the value. MaskEdited styles it for
	// as long as Edited takes after an edit that leaves the mask as it was. If
	// Edited is the zero value, edits don't show.
	Mask, MaskEdited lipgloss.Style
	Edited           style.Transition

	// Show and Hide are the text of the button that reveals the value and hides
	// it again, and Copy that of the button that copies it. They're drawn in
	// Button, or in ButtonHover under the pointer. Hide is drawn in ButtonHide
	// instead of Button, because a revealed value needs attention.
	Show, Hide, Copy                string
	Button, ButtonHide, ButtonHover lipgloss.Style

	// Countdown goes before the number of seconds left until a revealed value
	// is hidden, in CountdownStyle.
	Countdown      string
	CountdownStyle lipgloss.Style

	// Copied, Pasted and Refused are what the field says for a moment after the
	// value was copied, after a paste into a paste-only input, and after typing
	// was refused by one. The first two are drawn in Done, and the last in
	// RefusedStyle.
	Copied, Pasted, Refused string
	Done, RefusedStyle      lipgloss.Style

	// MeterFull and MeterEmpty are the steps of the strength meter. The full
	// ones and the name of the strength are drawn in the style in Strengths for
	// that [Strength], and the empty ones in MeterEmptyStyle.
	MeterFull, MeterEmpty string
	Strengths             [5]lipgloss.Style
	MeterEmptyStyle       lipgloss.Style
}

// SecretStylesFor returns the styles of a [Secret] for drawing on sc, in the
// given look.
func SecretStylesFor(sc style.Scope, look Look) SecretStyles {
	tone := sc.ToneText
	return SecretStyles{
		Styles:     StylesFor(sc, look),
		MaskEdited: tone(style.Primary).Bold(true),
		Edited:     sc.Theme().Motion(style.MotionFeedback),

		Show: "○ show", Hide: "◉ hide", Copy: "copy",
		Button:      sc.Muted(),
		ButtonHide:  tone(style.Warning),
		ButtonHover: sc.Text().Bold(true),

		Countdown:      "◔ ",
		CountdownStyle: sc.Muted(),

		Copied: "✓ copied", Pasted: "✓ pasted", Refused: "paste only",
		Done:         tone(style.Success),
		RefusedStyle: tone(style.Warning),

		MeterFull: "▰", MeterEmpty: "▱",
		Strengths: [5]lipgloss.Style{
			tone(style.Danger), tone(style.Danger), tone(style.Warning), tone(style.Success), tone(style.Success),
		},
		MeterEmptyStyle: sc.Subtle(),
	}
}
