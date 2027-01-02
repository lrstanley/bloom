// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"charm.land/lipgloss/v2"
)

// The tones of what's rebound, of a key that more than one binding has, and of one that waits
// for a sequence.
const (
	modifiedTone = style.Warning
	clashTone    = style.Danger
	slowTone     = style.Info
)

// Styles holds how a [Model] looks. Make them from a theme with [DefaultStyles].
type Styles struct {
	// Hover is the fill of a row under the pointer. Cursor is the fill of the cursor's row,
	// and CursorHover its fill under the pointer. CursorBlurred is its fill while the keys
	// are elsewhere.
	Hover, Cursor, CursorHover, CursorBlurred lipgloss.Style
	// Text styles what's on a row, and CursorText what's on the cursor's row while it has
	// the keys. They're drawn onto the row's fill (see [style.Onto]).
	Text, CursorText Text

	// Lead goes at the left edge of the cursor's row, on each of its lines, in LeadStyle,
	// or in LeadBlurred while the keys are elsewhere.
	Lead                   string
	LeadStyle, LeadBlurred lipgloss.Style

	// Modified goes before the label of a binding that's rebound, and Same before one that
	// the keymap has with its default keys.
	Modified, Same string
	// Reset goes before the default keys of a binding that's rebound, and resets it when
	// clicked. Add adds a key.
	Reset, Add string
	// Clash goes before the other bindings that have a key, Slow before a sequence that a key
	// waits for, and Invalid before an error.
	Clash, Slow, Invalid string
	// Off is what shows for a binding without keys.
	Off string

	// GroupGap is how many blank lines go before a widget.
	GroupGap int
	// Header styles the row of a widget, which has Unfolded or Folded before its title.
	// Count styles how many of its bindings are rebound.
	Header           lipgloss.Style
	HeaderText       lipgloss.Style
	Unfolded, Folded string
	FoldStyle, Count lipgloss.Style

	// Answer styles what can be done about a key that's taken, and AnswerOn the one that's
	// picked. AnswerHover goes onto either under the pointer.
	Answer, AnswerOn, AnswerHover lipgloss.Style

	// Search is the styles of the search, and Typed of the field that a key is typed in. Info
	// styles what goes after the search: how many bindings are rebound. InfoOn styles that
	// while only those show, and InfoHover under the pointer. Clashes styles how many keys
	// more than one binding has.
	Search, Typed                    input.Styles
	Info, InfoOn, InfoHover, Clashes lipgloss.Style
	// Notes styles what shows for a moment once something was done, by tone in the order of
	// [style.Tones].
	Notes []lipgloss.Style

	// The footer has the label, the ID and the default keys of the binding under the cursor.
	// FooterRule goes over it.
	FooterTitle, FooterText, FooterID, FooterRule lipgloss.Style

	// Frame is the box around the editor, and FrameFocused the box while it has focus. Title
	// is the style of its title.
	Frame, FrameFocused, Title lipgloss.Style
	// Empty styles the text that shows when there are no bindings.
	Empty lipgloss.Style

	// Scrollbar is how the scrollbar looks, and ScrollbarHover how it looks under the
	// pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// Text holds the styles of what's on a row.
type Text struct {
	// Keys draws the keys, Picked the one that left and right picked, and Taken one that
	// another binding has too. Pressed draws those of a recording.
	Keys, Picked, Taken, Pressed key.Kbd
	// Label and ID style those, and Match the letters of them that a search found.
	Label, ID, Match lipgloss.Style
	// Help styles the text under a row, and Waiting what shows in place of a key until one
	// is pressed.
	Help, Waiting lipgloss.Style
	// Modified styles the mark of a binding that's rebound, and Failed what's wrong: the
	// bindings that share a key, and a key that isn't one. Slow styles what a key waits for.
	Modified, Failed, Slow lipgloss.Style
	// Button styles what resets a binding and what adds a key, and ButtonOn the latter once
	// it's picked. ButtonHover styles all of them under the pointer.
	Button, ButtonOn, ButtonHover lipgloss.Style
}

// DefaultStyles returns the styles for drawing on sc.
func DefaultStyles(sc style.Scope) Styles {
	s := Styles{
		Hover:         sc.Row(style.Hover),
		Cursor:        sc.Row(style.Selected | style.Focus),
		CursorHover:   sc.Row(style.Selected | style.Focus | style.Hover),
		CursorBlurred: sc.Row(style.Selected),
		Text:          textFor(sc),
		CursorText:    textFor(sc.On(style.SelectedRow)),
		Lead:          "▎",
		LeadStyle:     sc.ToneText(style.Primary),
		LeadBlurred:   sc.Subtle(),

		Modified: "●", Same: "○",
		Reset: "↺", Add: "+",
		Clash: "!", Slow: "~", Invalid: "✗",
		Off: "off",

		GroupGap:   1,
		Header:     lipgloss.NewStyle(),
		HeaderText: sc.Text().Bold(true),
		Unfolded:   "▾", Folded: "▸",
		FoldStyle: sc.Muted(),
		Count:     sc.ToneText(modifiedTone),

		Answer:      sc.Tone(style.Neutral, style.Soft, style.Idle).Padding(0, 1),
		AnswerOn:    sc.Tone(style.Primary, style.Solid, style.Focus).Padding(0, 1),
		AnswerHover: lipgloss.NewStyle().Underline(true),

		Search:    input.StylesFor(sc, input.Inset),
		Typed:     input.StylesFor(sc, input.Inset),
		Info:      sc.Muted(),
		InfoOn:    sc.ToneText(modifiedTone).Bold(true),
		InfoHover: sc.Text().Underline(true),
		Clashes:   sc.ToneText(clashTone),

		FooterTitle: sc.Text().Bold(true),
		FooterText:  sc.Muted(),
		FooterID:    sc.Subtle(),
		FooterRule:  sc.Line(),

		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
		Title:        sc.Heading(),
		Empty:        sc.Muted(),

		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
	}
	for _, t := range style.Tones() {
		s.Notes = append(s.Notes, sc.ToneText(t))
	}
	if s.Cursor.GetReverse() {
		// The tones would become the fill in reverse video.
		s.CursorText = plainText(sc)
	}
	return s
}

// textFor returns the styles of what's on a row that sc draws on.
func textFor(sc style.Scope) Text {
	return Text{
		Keys:        key.Chips(sc, style.Idle),
		Picked:      toned(sc, style.Primary, style.Solid, style.Focus),
		Taken:       toned(sc, clashTone, style.Soft, style.Idle),
		Pressed:     toned(sc, style.Primary, style.Soft, style.Idle),
		Label:       sc.Text(),
		ID:          sc.Subtle(),
		Match:       sc.ToneText(style.Primary).Bold(true).Underline(true),
		Help:        sc.Muted(),
		Waiting:     sc.ToneText(style.Primary).Bold(true),
		Modified:    sc.ToneText(modifiedTone),
		Failed:      sc.ToneText(clashTone),
		Slow:        sc.ToneText(slowTone),
		Button:      sc.Muted(),
		ButtonOn:    sc.Tone(style.Primary, style.Solid, style.Focus),
		ButtonHover: sc.Text().Bold(true),
	}
}

// toned returns what draws keys as [key.Chips] does, as wide, in a tone.
func toned(sc style.Scope, t style.Tone, v style.Variant, st style.State) key.Kbd {
	k := key.Chips(sc, style.Idle)
	k.Key = sc.Tone(t, v, st).Padding(0, k.Key.GetPaddingLeft())
	return k
}

// plainText returns the styles of what's on a row in reverse video.
func plainText(sc style.Scope) Text {
	p := lipgloss.NewStyle()
	b := p.Bold(true)
	k := key.Brackets(sc, style.Idle)
	k.Key, k.Bracket, k.Sep = p, p, p
	on := k
	on.Key = b.Reverse(false).Underline(true)
	return Text{
		Keys: k, Picked: on, Taken: k, Pressed: on,
		Label: b, ID: p, Match: b.Underline(true), Help: p, Waiting: b,
		Modified: p, Failed: b, Slow: p, Button: p, ButtonOn: on.Key, ButtonHover: b,
	}
}

// onto returns t with each of its styles drawn onto fill.
func (t Text) onto(fill lipgloss.Style) Text {
	for _, st := range []*lipgloss.Style{
		&t.Label, &t.ID, &t.Match, &t.Help, &t.Waiting, &t.Modified, &t.Failed, &t.Slow,
		&t.Button, &t.ButtonOn, &t.ButtonHover,
	} {
		*st = style.Onto(*st, fill)
	}
	for _, k := range []*key.Kbd{&t.Keys, &t.Picked, &t.Taken, &t.Pressed} {
		k.Key, k.Bracket, k.Sep = style.Onto(k.Key, fill), style.Onto(k.Bracket, fill), style.Onto(k.Sep, fill)
	}
	return t
}
