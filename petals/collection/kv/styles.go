// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Look is how a list's labels are lined up.
type Look uint8

const (
	// LabelsLeft lines the labels up at the left.
	LabelsLeft Look = iota
	// LabelsRight lines the labels up at the right, each next to its value.
	LabelsRight
)

var lookNames = [...]string{"labels-left", "labels-right"}

// String returns the look's name, such as "labels-right".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Styles holds how a [Model] looks. Make them from a theme with
// [DefaultStyles] or [StylesFor].
type Styles struct {
	// Hover is the fill of an item under the pointer, if a click on it does
	// something. Cursor is the fill of the cursor's item while the list has
	// focus, and CursorHover its fill under the pointer.
	Hover, Cursor, CursorHover lipgloss.Style
	// Text styles what's on a row, and CursorText what's on the cursor's row
	// while the list has focus. They're drawn onto the row's fill (see
	// [style.Onto]).
	Text, CursorText Text

	// LabelsRight lines the labels up at the right of their column.
	LabelsRight bool
	// Gap is how many cells are between the labels and the values, and
	// ColumnGap how many are between two columns.
	Gap, ColumnGap int

	// Heading styles a [Heading]. Rule fills the row after it, in RuleStyle.
	// Empty draws none. GroupGap is how many blank lines go before a heading
	// that isn't on the first row.
	Heading   lipgloss.Style
	Rule      string
	RuleStyle lipgloss.Style
	GroupGap  int

	// BadgeOpen and BadgeClose go on either side of a badge's text, in its
	// style.
	BadgeOpen, BadgeClose string
	// Empty goes in place of a value that there's none of, and Mask in place
	// of a secret one.
	Empty, Mask string

	// CopyHint goes after the value of an item under the pointer or the
	// cursor, if there's room and it can be copied. Copied replaces it for a
	// moment once it was. Where there's no room, Copied covers the end of the
	// value.
	CopyHint, Copied string
	// Show and Hide are the text of the button that reveals a secret and hides
	// it again. Countdown goes before the number of seconds left until it's
	// hidden.
	Show, Hide, Countdown string
}

// Text holds the styles of what's on a row.
type Text struct {
	// Label and Value style an item's label and its value. Note styles its
	// note, and Empty and Mask what's shown in place of a value.
	Label, Value, Note, Empty, Mask lipgloss.Style
	// Tones styles a value, and the mark before it, that isn't neutral, and
	// Badges a badge. Both are indexed by tone, in the order of [style.Tones].
	Tones, Badges []lipgloss.Style

	// Hint styles [Styles.CopyHint], and Done styles [Styles.Copied].
	Hint, Done lipgloss.Style
	// Button styles [Styles.Show] and the countdown, and ButtonHide styles
	// [Styles.Hide]. Under the pointer, both buttons are drawn in ButtonHover.
	Button, ButtonHide, ButtonHover lipgloss.Style
}

// DefaultStyles returns the styles of a list with [LabelsLeft], for drawing on
// sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, LabelsLeft) }

// StylesFor returns the styles of a list in look, for drawing on sc.
//
// A badge has a soft fill. Where that can't show, as with 16 colors, it's
// between brackets instead.
func StylesFor(sc style.Scope, look Look) Styles {
	shaded := sc.SoftShaded(style.Neutral, style.Idle)
	s := Styles{
		Hover:       sc.Row(style.Hover),
		Cursor:      sc.Row(style.Selected | style.Focus),
		CursorHover: sc.Row(style.Selected | style.Focus | style.Hover),
		Text:        textFor(sc, shaded),
		CursorText:  textFor(sc.On(style.SelectedRow), shaded),

		LabelsRight: look == LabelsRight,
		Gap:         2,
		ColumnGap:   4,

		Heading:   sc.Muted().Bold(true),
		Rule:      "─",
		RuleStyle: sc.Line(),

		BadgeOpen: " ", BadgeClose: " ",
		Empty: "—",
		Mask:  "••••••••••••",

		CopyHint: "⧉", Copied: "✓ copied",
		Show: "○ show", Hide: "◉ hide", Countdown: "◔ ",
	}
	if !shaded {
		s.BadgeOpen, s.BadgeClose = "[", "]"
	}
	if s.Cursor.GetReverse() {
		// The tones would become the row's fill in reverse video, so everything
		// on the row is in its own color.
		s.CursorText = plainText()
	}
	return s
}

// textFor returns the styles of what's on a row that sc draws on. shaded is
// whether badges have a fill.
func textFor(sc style.Scope, shaded bool) Text {
	t := Text{
		Label: sc.Muted(),
		Value: sc.Text(),
		Note:  sc.Subtle(),
		Empty: sc.Subtle(),
		Mask:  sc.Muted(),

		Hint:        sc.Muted(),
		Done:        sc.ToneText(style.Success),
		Button:      sc.Muted(),
		ButtonHide:  sc.ToneText(style.Warning),
		ButtonHover: sc.Text().Bold(true),
	}
	for _, tone := range style.Tones() {
		text := sc.ToneText(tone)
		t.Tones = append(t.Tones, text)
		if shaded {
			text = sc.Tone(tone, style.Soft, style.Idle).Bold(false)
		}
		t.Badges = append(t.Badges, text)
	}
	return t
}

// plainText returns the styles of what's on a row in reverse video.
func plainText() Text {
	plain := lipgloss.NewStyle()
	bold := plain.Bold(true)
	t := Text{
		Label: plain, Value: plain, Note: plain, Empty: plain, Mask: plain,
		Hint: plain, Done: bold, Button: plain, ButtonHide: bold, ButtonHover: bold,
	}
	for range style.Tones() {
		t.Tones, t.Badges = append(t.Tones, bold), append(t.Badges, plain)
	}
	return t
}

// pen holds the styles of what's on a row, drawn onto the row's fill.
type pen struct {
	Text

	fill lipgloss.Style
}

// onto returns t with each of its styles drawn onto fill.
func (t *Text) onto(fill lipgloss.Style) *pen {
	on := func(st lipgloss.Style) lipgloss.Style { return style.Onto(st, fill) }
	all := func(sts []lipgloss.Style) []lipgloss.Style {
		out := make([]lipgloss.Style, len(sts))
		for i := range sts {
			out[i] = on(sts[i])
		}
		return out
	}
	return &pen{
		fill:  fill,
		Label: on(t.Label), Value: on(t.Value), Note: on(t.Note), Empty: on(t.Empty), Mask: on(t.Mask),
		Tones: all(t.Tones), Badges: all(t.Badges),
		Hint: on(t.Hint), Done: on(t.Done),
		Button: on(t.Button), ButtonHide: on(t.ButtonHide), ButtonHover: on(t.ButtonHover),
	}
}

// gap returns n spaces to go between texts.
func (p *pen) gap(n int) string {
	if n <= 0 {
		return ""
	}
	s := strings.Repeat(" ", n)
	if p.fill.GetReverse() {
		// A background shows through plain spaces, but reverse video doesn't.
		s = lipgloss.NewStyle().Reverse(true).Render(s)
	}
	return s
}

// toned returns the style of tone in sts, or other if there's none.
func toned(sts []lipgloss.Style, tone style.Tone, other lipgloss.Style) lipgloss.Style {
	if int(tone) < len(sts) {
		return sts[tone]
	}
	return other
}
