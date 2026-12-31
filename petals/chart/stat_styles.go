// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/media/fig"
	"charm.land/lipgloss/v2"
)

// StatStyles is how a [Stat] looks. Get one from [DefaultStatStyles] or [StatStylesFor].
type StatStyles struct {
	// Box is the frame. If it has a border at the top, the label is on that, and
	// otherwise on a row of its own. Layer is what the frame is filled with, which the
	// trend is then drawn for.
	Box   lipgloss.Style
	Layer style.Layer

	// Value draws the value. The first of its fonts that fits is used for a [StatLarge],
	// and the last, which should be one row high, for the others.
	Value fig.Styles

	// Label draws the label, Period the time that the trend is of, and Against what the
	// value is compared with.
	Label, Period, Against lipgloss.Style

	// Better, Worse and Same draw a change that's good, one that's bad, and one that's
	// neither. Up, Down and Level are the glyphs before it. WorseMark goes after one
	// that's bad, for where there are no colors.
	Better, Worse, Same lipgloss.Style
	Up, Down, Level     string
	WorseMark           string

	// Gap is how many cells are between the parts on a row.
	Gap int
}

// DefaultStatStyles returns the styles of a [StatOutlined] stat, for drawing on sc.
func DefaultStatStyles(sc style.Scope) StatStyles {
	return StatStylesFor(sc, StatOutlined, style.Neutral)
}

// StatStylesFor returns the styles of a stat in a frame, with its value and its outline in
// tone, for drawing on sc.
func StatStylesFor(sc style.Scope, frame StatFrame, tone style.Tone) StatStyles {
	var box lipgloss.Style
	switch frame {
	case StatFilled:
		// One on a panel stands out from that too.
		if sc.Layer() == style.Background {
			sc = sc.On(style.Surface)
		} else {
			sc = sc.On(style.Raised)
		}
		if box = sc.Box(style.Idle); !sc.Shaded() {
			box = sc.Frame(tone, style.Idle)
		}
		box = box.Padding(0, 1)
	case StatOutlined:
		box = sc.Frame(tone, style.Idle).Padding(0, 1)
	case StatBare:
	}

	value := fig.StylesFor(sc, fig.Segment, tone)
	value.Fonts = value.Fonts[1:] // without the digits of five rows
	if tone == style.Neutral {
		value.Plain = sc.Text().Bold(true)
		value.Paint = fig.Gradient()
		if c := sc.Text().GetForeground(); style.HasColor(c) {
			value.Paint = fig.Solid(c)
		}
	}
	st := StatStyles{
		Box:     box,
		Layer:   sc.Layer(),
		Value:   value,
		Label:   sc.Muted(),
		Period:  sc.Subtle(),
		Against: sc.Subtle(),
		Better:  sc.ToneText(style.Success),
		Worse:   sc.ToneText(style.Danger),
		Same:    sc.Muted(),
		Up:      "▲",
		Down:    "▼",
		Level:   "→",
		Gap:     1,
	}
	if sc.Theme().Depth() == style.DepthNone {
		st.WorseMark = "!"
	}
	return st
}
