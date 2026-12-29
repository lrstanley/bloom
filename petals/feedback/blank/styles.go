// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"charm.land/lipgloss/v2"
)

// Look is how a [Slate] is laid out.
type Look uint8

const (
	// Centered is in the middle of the space the slate is given: the art, and
	// then the title, the text and the buttons under each other. What doesn't
	// fit is left out, starting with the art, down to one row.
	Centered Look = iota
	// Compact is one row at the top left, for a small pane: a glyph, the title,
	// the text and the actions as links. If it doesn't fit, the text is cut
	// first. Then the actions go on a row of their own, or the title is cut if
	// there's no room for one.
	Compact
)

var lookNames = [...]string{"centered", "compact"}

// String returns the look's name, such as "centered".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, [Centered] and [Compact].
func Looks() []Look { return []Look{Centered, Compact} }

// Styles is how a [Slate] looks. Make them with [StylesFor], from a [Kind], a
// [Look] and a tone.
type Styles struct {
	// Look is how the slate is laid out.
	Look Look
	// Art is the picture above the title, in ArtStyle. ArtStyle also draws the
	// slate's own [Slate.Art].
	Art      string
	ArtStyle lipgloss.Style
	// Glyph goes before the title where the text is on the same row, in Mark.
	// Mark also draws the slate's own [Slate.Glyph].
	Glyph string
	Mark  lipgloss.Style
	// Title draws the title, and Text what's under or after it.
	Title, Text lipgloss.Style
	// Sep goes between the title and the text where they're on one row, and
	// between the actions of a [Compact] slate. It's drawn in SepStyle.
	Sep      string
	SepStyle lipgloss.Style
	// Width is the most cells a line of the text takes, so that it's easy to
	// read in a wide pane. DetailsWidth is the most the details take, with
	// their box. Zero is for no limit.
	Width, DetailsWidth int
	// Gap is the number of blank rows under the art, and above the buttons and
	// the details.
	Gap int

	// Action draws the button of the first action, and Other the rest.
	Action, Other control.ButtonStyles
	// Closed goes before the label of the button that shows the details, such
	// as "▸", and Opened does while they show.
	Closed, Opened string

	// Details is the box the details are in, and DetailsText draws them.
	Details, DetailsText lipgloss.Style
	// Scrollbar is on the details' right while they don't all fit.
	// ScrollbarHover is its style under the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// DefaultStyles returns the styles of a [Centered] slate of the [Empty] kind,
// for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Empty, Centered, Empty.Tone()) }

// StylesFor returns the styles of a slate of the given kind and look, in tone t,
// for drawing on sc. Pass the [Kind.Tone] of the kind for the tone it has on its
// own. Each kind has its own art and glyph, so it can be told apart without
// color:
//
//	empty  ∅    no results  ≠    failed  ✗    denied  ⊘    offline  ○
//
// The main action is solid where it's what the user should do next, which is to
// make the first one or to try again. It's soft in the other kinds.
func StylesFor(sc style.Scope, kind Kind, look Look, t style.Tone) Styles {
	button := func(t style.Tone, v style.Variant) control.ButtonStyles {
		return style.Restyle(sc, control.ButtonStylesFor(sc, t, v))
	}
	action, variant := t, style.Soft
	if t == style.Neutral {
		// A neutral button looks like one that's disabled next to muted text.
		action = style.Primary
	}
	if kind == Empty || kind == Failed {
		variant = style.Solid
	}
	s := Styles{
		Look:           look,
		Art:            art(kind),
		ArtStyle:       sc.ToneText(t),
		Glyph:          glyph(kind),
		Mark:           sc.ToneText(t).Bold(true),
		Title:          sc.Heading(),
		Text:           sc.Muted(),
		Sep:            " · ",
		SepStyle:       sc.Subtle(),
		Width:          48,
		DetailsWidth:   76,
		Gap:            1,
		Action:         button(action, variant),
		Other:          button(style.Neutral, style.Ghost),
		Closed:         "▸",
		Opened:         "▾",
		Details:        sc.Frame(style.Neutral, style.Idle).Padding(0, 1),
		DetailsText:    sc.Text(),
		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},
	}
	if look == Compact {
		s.Title = sc.Text()
		s.Action = button(action, style.Link)
		s.Other = s.Action
	}
	return s
}

func glyph(k Kind) string {
	switch k {
	case NoResults:
		return "≠"
	case Failed:
		return "✗"
	case Denied:
		return "⊘"
	case Offline:
		return "○"
	case Empty:
	}
	return "∅"
}

// art returns the picture of a kind: a slot to fill, a magnifying glass, a sign, a
// lock, or two ends with a broken line between them. It has no diagonals, which
// many fonts don't join to other lines.
func art(k Kind) string {
	var lines []string
	switch k {
	case Empty:
		lines = []string{
			"┌╌╌╌╌╌┐",
			"╎  +  ╎",
			"└╌╌╌╌╌┘",
		}
	case NoResults:
		lines = []string{
			"╭───╮   ",
			"│   ├───",
			"╰───╯   ",
		}
	case Failed:
		lines = []string{
			"┏━━━┓",
			"┃ ! ┃",
			"┗━━━┛",
		}
	case Denied:
		lines = []string{
			" ╭─╮ ",
			"┌┴─┴┐",
			"└───┘",
		}
	case Offline:
		lines = []string{
			"┌──┐   ┌──┐",
			"│  ├╴×╶┤  │",
			"└──┘   └──┘",
		}
	}
	return strings.Join(lines, "\n")
}
