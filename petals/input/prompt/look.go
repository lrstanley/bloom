// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"strconv"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Look is how the composer is framed, and where what's around the text goes.
type Look uint8

// The first four are the looks of a text input. The others are those of its own.
const (
	// Inset draws the composer as a filled well, set into what it's on.
	Inset Look = iota
	// Boxed draws a line around the composer, with the modes, the badge, the hints
	// and the buttons on it.
	Boxed
	// Underline draws a line under the composer.
	Underline
	// Inline draws no frame.
	Inline
	// Ruled draws a line above and below the text, in the tone of the mode, with a
	// "❯" before it. Everything else is in one quiet line under that.
	Ruled
	// Barred draws a panel with a thick bar down its side, in the tone of the mode.
	// The mode and the badge are under the text, and the keys under the panel.
	Barred
	// Filled draws a band of color with a "›" before the text, and under it only a
	// line with the mode, the badge and the buttons. It names no keys but theirs.
	Filled
)

var lookNames = [...]string{"inset", "boxed", "underline", "inline", "ruled", "barred", "filled"}

// Looks returns every look, for example to let the user pick one.
func Looks() []Look {
	out := make([]Look, len(lookNames))
	for i := range out {
		out[i] = Look(i) //nolint:gosec // bounded by lookNames
	}
	return out
}

// String returns the look's name, such as "boxed".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Place is where something around the text goes.
type Place uint8

const (
	// Top is above the text: on the top border of the frame, or if it has none, in a
	// line inside it.
	Top Place = iota
	// Bottom is under the text, on the bottom border of a frame with a top border
	// too, or otherwise in a line inside it.
	Bottom
	// Under is in a line under the frame.
	Under
	// Nowhere leaves it out.
	Nowhere
)

// Places is where the parts around the text go. In a line, the modes come first, and then the
// note or the hints. At the other end are the counter, the badge and the buttons.
type Places struct {
	Modes, Badge, Note, Hints, Counter, Buttons Place
}

// restyle turns the styles of an Inline composer into those of look, for drawing on sc.
func (s *Styles) restyle(sc style.Scope, look Look) {
	var on style.Scope // what the text is on
	switch look {
	case Ruled:
		on = sc
		s.Input = input.StylesFor(on, input.Inline)
		s.box(func(st lipgloss.Style, state style.State) lipgloss.Style {
			return st.Border(lipgloss.NormalBorder(), true, false).
				BorderForeground(sc.Frame(style.Neutral, state).GetBorderTopForeground()).
				BorderBackground(sc.Fill().GetBackground())
		})
		s.Marker, s.MarkerRest = "❯ ", "  "
		s.Places = Places{Modes: Under, Badge: Under, Note: Under, Hints: Under, Counter: Under, Buttons: Under}
		s.Under = lipgloss.NewStyle().Padding(0, 2)
		s.ModeMark = "▸▸ "
		s.Queue = lipgloss.NewStyle().Padding(0, 2)
	case Barred, Filled:
		on = panelOf(sc)
		s.Input = input.StylesFor(on, input.Inline)
		bar := lipgloss.Border{Left: "┃"}
		s.box(func(st lipgloss.Style, state style.State) lipgloss.Style {
			st = st.Padding(1, 2)
			if look == Filled {
				return st.PaddingLeft(1)
			}
			return st.Border(bar, false, false, false, true).
				BorderForeground(sc.Frame(style.Neutral, state).GetBorderTopForeground()).
				BorderBackground(on.Fill().GetBackground())
		})
		s.Queue = on.Fill().Padding(0, 2)
		if look == Filled {
			s.Marker, s.MarkerRest = "› ", "  "
			s.Places = Places{Modes: Under, Badge: Under, Note: Under, Hints: Nowhere, Counter: Under, Buttons: Under}
			s.Under = lipgloss.NewStyle().Padding(0, 1)
			s.ModeMark = ""
			break
		}
		s.Places = Places{Modes: Bottom, Badge: Bottom, Note: Under, Hints: Under, Counter: Under, Buttons: Under}
		s.Gap, s.ModeMark = 1, ""
		s.Under = lipgloss.NewStyle().Padding(0, 2, 0, 3)
		s.Queue = s.Queue.Border(bar, false, false, false, true).
			BorderForeground(sc.Line().GetForeground()).BorderBackground(on.Fill().GetBackground())
	case Inset, Boxed, Underline, Inline:
		return
	}

	// Without a fill around them, the mode and the buttons are only text.
	s.OneMode, s.Space = true, 2
	s.Mode = func(t style.Tone) lipgloss.Style { return on.ToneText(t).Bold(true) }
	s.MarkerStyle = s.Mode
	if look != Filled {
		s.Tint = func(box lipgloss.Style, t style.Tone) lipgloss.Style {
			return box.BorderForeground(sc.ToneText(t).GetForeground())
		}
	}
	s.ModeOff, s.ModeHover = on.Muted(), on.Text().Bold(true)
	s.Badge, s.BadgeHover = on.Muted(), on.Text().Bold(true)
	s.Known = on.ToneText(style.Primary).Bold(true)
	s.Send, s.SendHover, s.SendOff = sc.ToneText(style.Success), sc.ToneText(style.Success).Bold(true), sc.Subtle()
	s.Stop, s.StopHover = sc.ToneText(style.Danger), sc.ToneText(style.Danger).Bold(true)
}

// panelOf returns the scope of a panel that stands out from sc.
func panelOf(sc style.Scope) style.Scope {
	if sc.Layer() == style.Surface {
		return sc.Theme().On(style.Raised)
	}
	return sc.Theme().On(style.Surface)
}

// box changes the frame in each of its states with fn.
func (s *Styles) box(fn func(st lipgloss.Style, state style.State) lipgloss.Style) {
	f := &s.Input.FieldStyles
	f.Field, f.Focused = fn(f.Field, style.Idle), fn(f.Focused, style.Focus)
	f.Invalid, f.InvalidFocused = fn(f.Invalid, style.Invalid), fn(f.InvalidFocused, style.Invalid|style.Focus)
	f.Disabled = fn(f.Disabled, style.Idle)
}
