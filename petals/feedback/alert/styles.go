// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Look is how an [Alert] is laid out and drawn.
type Look uint8

const (
	// Soft is a block on the soft fill of its tone, with a bar down its left
	// edge. Where colors can't show the fill, only the bar does.
	Soft Look = iota
	// Filled is a block on the soft fill of its tone, without the bar. Where
	// colors can't show the fill, it's drawn as [Soft].
	Filled
	// Bar is a block with only the bar, and its title in the tone, for a note
	// between paragraphs of text.
	Bar
	// Bordered is a block with a line around it in its tone.
	Bordered
	// Titled is a block with a line around it, and its title and × on the top
	// line. A title that doesn't fit is cut, and is whole in its tooltip. With
	// only a title or only a text, it's drawn as [Bordered].
	Titled
	// Banner is filled with its tone from side to side, for the top of a page.
	// It's one row, with the title, the text and then the buttons, or more if
	// they don't fit in one.
	Banner
	// Line is always one row, without a fill or a box, and only as wide as it
	// needs to be. Its actions are links. If it doesn't fit, the text is cut
	// first, and then the title.
	Line
)

var lookNames = [...]string{"soft", "filled", "bar", "bordered", "titled", "banner", "line"}

// String returns the look's name, such as "soft".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Soft] to [Line].
func Looks() []Look { return []Look{Soft, Filled, Bar, Bordered, Titled, Banner, Line} }

// Density is how much space an alert has around what it says.
type Density uint8

const (
	// Compact has no blank rows.
	Compact Density = iota
	// Comfortable has a blank row inside each edge and above the buttons, and
	// more space at the sides. A [Banner] and a [Line] stay as they are.
	Comfortable
)

var densityNames = [...]string{"compact", "comfortable"}

// String returns the density's name, such as "compact".
func (d Density) String() string {
	if int(d) < len(densityNames) {
		return densityNames[d]
	}
	return "density(" + strconv.Itoa(int(d)) + ")"
}

// Styles is how an [Alert] looks. Make them with [StylesFor], from a [Look], a
// [Density] and a tone.
type Styles struct {
	// Look is how the alert is laid out.
	Look Look
	// Box is what the alert is drawn in: its fill, border and padding.
	Box lipgloss.Style
	// Glyph goes before the title, such as "✓", in Mark. Mark also draws the
	// alert's own [Alert.Glyph].
	Glyph string
	Mark  lipgloss.Style
	// Title draws the title, and Text what's under or after it.
	Title, Text lipgloss.Style
	// Sep goes between the title and the text of a [Banner] or a [Line], and
	// before each action of a Line. It's drawn in SepStyle.
	Sep      string
	SepStyle lipgloss.Style
	// Gap is the number of blank rows above the buttons of a block. A [Banner]
	// and a [Line] have none.
	Gap int

	// Action draws the button of the first action, and Other the rest.
	Action, Other control.ButtonStyles
	// CloseGlyph is the button that dismisses the alert, such as "×", and Close
	// draws it. The padding after it takes the place of the box's.
	CloseGlyph string
	Close      control.ButtonStyles

	// Motion is how the alert unfolds when it's shown, and folds when it's
	// hidden. If it doesn't allow moving, the alert only fades. The zero value
	// shows and hides it at once.
	Motion style.Transition
}

// DefaultStyles returns the styles of a [Soft] and [Compact] alert in the
// [style.Info] tone, for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Soft, Compact, style.Info) }

// StylesFor returns the styles of an alert with the given look and density, in
// tone t, for drawing on sc. Each tone has its own glyph, so an alert can be read without
// color:
//
//	neutral  •    primary   ◆    secondary  ◇
//	info     i    success   ✓    warning    !    danger  ✗
//
// It moves as the theme's [style.MotionChange] does.
func StylesFor(sc style.Scope, look Look, d Density, t style.Tone) Styles {
	button := func(t style.Tone, v style.Variant) control.ButtonStyles {
		return style.Restyle(sc, control.ButtonStylesFor(sc, t, v))
	}
	s := Styles{
		Look:       look,
		Glyph:      tones.Glyph(t),
		Mark:       sc.ToneText(t).Bold(true),
		Title:      sc.Heading(),
		Text:       sc.Muted(),
		Sep:        " · ",
		SepStyle:   sc.Subtle(),
		Action:     button(t, style.Soft),
		Other:      button(style.Neutral, style.Ghost),
		CloseGlyph: "×",
		Close:      control.ButtonStylesFor(sc, style.Neutral, style.Ghost),
		Motion:     sc.Theme().Motion(style.MotionChange),
	}
	padY, padX := 0, 1
	if d == Comfortable && look != Banner && look != Line {
		padY, padX, s.Gap = 1, 2, 1
	}
	bar := lipgloss.NewStyle().Padding(padY, padX).
		Border(lipgloss.Border{Left: "▌"}, false, false, false, true).
		BorderForeground(sc.ToneText(t).GetForeground())
	switch look {
	case Soft, Filled:
		s.Box = bar
		if sc.SoftShaded(t, style.Idle) {
			fill := sc.Tone(t, style.Soft, style.Idle).GetBackground()
			s.Box = bar.Background(fill).BorderBackground(fill)
			if look == Filled {
				s.Box = lipgloss.NewStyle().Padding(padY, padX).Background(fill)
			}
			s.Text = sc.Text() // muted text is only readable on the layer itself
			// A button or a key on the same fill wouldn't show.
			s.Action = button(t, style.Solid)
			if s.Action.KeyFilled {
				key := sc.Tone(t, style.Soft, style.Active).GetBackground()
				for _, l := range []*control.ButtonLook{
					&s.Action.Idle, &s.Action.Hover, &s.Action.Focused, &s.Action.FocusedHover,
					&s.Action.Pressed, &s.Action.Disabled, &s.Action.DisabledFocused,
				} {
					l.Key = l.Key.Background(key)
				}
			}
		}
	case Bar:
		s.Box, s.Title = bar, s.Mark
	case Bordered, Titled:
		s.Box = sc.Frame(t, style.Idle).Padding(padY, padX)
	case Banner:
		fill := sc.Tone(t, style.Solid, style.Idle)
		s.Box = fill.Padding(0, 1)
		// What's on the fill takes its colors, and its reverse video if it has
		// it. Only the weight differs between the parts.
		ink := style.Onto(lipgloss.NewStyle(), fill.UnsetBold().UnsetUnderline())
		s.Mark, s.Title = ink.Bold(true), ink.Bold(true)
		s.Text, s.SepStyle = ink, ink
		s.Other = s.Action
		s.Close = on(s.Close, ink.Bold(true), sc.Tone(t, style.Soft, style.Idle))
	case Line:
		s.Action = button(t, style.Link)
		s.Other = s.Action
	}
	return s
}

// on returns the styles of a button drawn in ink on a fill, and in lit where
// it's under the pointer, pressed or focused.
func on(s control.ButtonStyles, ink, lit lipgloss.Style) control.ButtonStyles {
	s.Idle.Face = ink.Padding(0, 1)
	s.Hover.Face, s.Pressed.Face = lit.Padding(0, 1), lit.Padding(0, 1)
	s.Focused.Face = style.Focused(lit).Padding(0, 1)
	s.FocusedHover.Face = s.Focused.Face
	return s
}
