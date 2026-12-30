// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"image/color"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// OutcomeMark is what a finished [Spinner] shows in place of its spin.
type OutcomeMark struct {
	// Glyph is the mark, such as "✓".
	Glyph string
	// Style draws it.
	Style lipgloss.Style
}

// SpinnerStyles is how a [Spinner] looks and moves. Get one from
// [DefaultSpinnerStyles] or [SpinnerStylesFor].
type SpinnerStyles struct {
	// Spin holds the frames of the glyph.
	Spin Spin
	// Still shows in place of the spin, such as "…", while motion is off. It
	// also does while motion is reduced, for a spin more than one cell wide,
	// and then fades in and out if colors can be mixed.
	Still string

	// Glyph draws the cells of the spin that are fully lit, and Dim those
	// that are unlit, such as a track or the end of a trail. A cell in
	// between gets a color mixed from the two, by how lit it is. Where
	// colors can't be mixed, each cell is drawn in Dim, in Glyph, or in
	// Glyph with bold.
	Glyph, Dim lipgloss.Style
	// Gradient colors the spin's cells in place of Glyph's color, if it has
	// at least two colors. It runs across the cells from the first color to
	// the last. As it flows, it runs back to the first color again, so that
	// it loops. A spin one cell wide shows each color in turn.
	//
	// Flow is how long the gradient takes to flow there and back once. Zero
	// holds it still.
	Gradient []color.Color
	Flow     time.Duration
	// Blend is whether colors can be mixed. They can in true color and 256
	// colors, unless one of them is among the terminal's 16 colors, whose
	// exact values the terminal decides.
	//
	// Without Blend, a gradient's cell takes the nearest of its colors, a
	// cell's light changes in steps, and the label's shimmer is a bold band.
	Blend bool

	// Label draws the label. While the label shimmers, Dull draws it
	// instead, and Shine is the brightest part of the band of light.
	Label, Dull, Shine lipgloss.Style
	// Shimmer is how long a band of light takes to sweep across the label,
	// such as 1.6 seconds. Zero turns the shimmer off. ShimmerWidth is the
	// width of the band in cells.
	Shimmer      time.Duration
	ShimmerWidth int
	// Reverse runs the spinner's motion backwards. The spin's frames go from
	// last to first, so [QuadGap] turns the other way and a [Wave] travels
	// left. The gradient flows the other way, and the shimmer sweeps from
	// the right.
	Reverse bool

	// Entrance is how long the spinner takes to fill in once it shows. Each
	// cell of its spin and each character of its label is a dim "·" until
	// its turn comes, in random order. The label's shimmer starts once all
	// of them are in. The spinner shows all at once if Entrance is zero or
	// motion isn't full.
	Entrance time.Duration

	// Ellipsis adds dots after the label that count up: ".", "..",
	// "...". They're drawn in Dull. While motion is reduced or off, it
	// adds "…" instead.
	Ellipsis bool

	// Elapsed draws the time spent, and Slow draws it once it's past
	// [Spinner.SlowAfter].
	Elapsed, Slow lipgloss.Style
	// Gap is the number of cells between the glyph, the label and the time.
	Gap int

	// Succeeded, Failed, Warned and Canceled replace the spin once the
	// spinner finishes with that [Outcome].
	Succeeded, Failed, Warned, Canceled OutcomeMark

	// Motion is how much the spinner moves. With [anim.Full], it spins. With
	// [anim.Reduced], only a spin one cell wide does, because it turns in
	// place, and Still shows in place of a wider one. With [anim.Off], Still
	// shows in place of any spin. If the program's level, set with
	// [anim.SetMotion], allows less motion, that level applies instead.
	Motion anim.MotionLevel
}

// DefaultSpinnerStyles returns the styles of [QuadGap] in the [style.Primary]
// tone, for drawing on sc.
func DefaultSpinnerStyles(sc style.Scope) SpinnerStyles {
	return SpinnerStylesFor(sc, QuadGap, style.Primary)
}

// SpinnerStylesFor returns the styles of spin in tones, for drawing on sc.
// With one tone, the spin is that color. With more, such as [style.Primary]
// and [style.Secondary], it's colored with a gradient of them that flows
// across it. With none, it's [style.Primary].
//
// Where colors can't be mixed, for example with 16 colors, each cell takes
// the nearest of the tones' colors. Its light then changes in steps of bold,
// plain and dim, so a trail can still be seen without color.
//
// The label is body text, without a shimmer: see [Spinner.Shimmer]. The time
// is muted, and in the [style.Warning] tone once it's past
// [Spinner.SlowAfter]. A finished spinner shows ✓, ✗, ! or – in the success,
// danger, warning or subtle tone. The spinner moves as much as the theme's
// [style.Theme.MotionLevel] allows.
func SpinnerStylesFor(sc style.Scope, spin Spin, tones ...style.Tone) SpinnerStyles {
	if len(tones) == 0 {
		tones = []style.Tone{style.Primary}
	}
	t := sc.Theme()
	glyph := sc.ToneText(tones[0])
	s := SpinnerStyles{
		Spin:         spin,
		Still:        "…",
		Glyph:        glyph,
		Dim:          sc.Subtle(),
		Label:        sc.Text(),
		Dull:         sc.Muted(),
		Shine:        sc.Text().Bold(true),
		ShimmerWidth: 6,
		Elapsed:      sc.Muted(),
		Slow:         sc.ToneText(style.Warning),
		Gap:          1,
		Succeeded:    OutcomeMark{Glyph: "✓", Style: sc.ToneText(style.Success).Bold(true)},
		Failed:       OutcomeMark{Glyph: "✗", Style: sc.ToneText(style.Danger).Bold(true)},
		Warned:       OutcomeMark{Glyph: "!", Style: sc.ToneText(style.Warning).Bold(true)},
		Canceled:     OutcomeMark{Glyph: "–", Style: sc.Subtle()},
		Motion:       t.MotionLevel(),
	}
	if len(tones) > 1 {
		s.Gradient = blend.Tones(sc, tones)
		s.Flow = 1600 * time.Millisecond
	}
	s.Blend = t.Depth() <= style.Depth256 && blend.Mixable(s.Glyph.GetForeground(), s.Dim.GetForeground(),
		s.Dull.GetForeground(), s.Shine.GetForeground()) && blend.Mixable(s.Gradient...)
	return s
}

// mark returns the mark for outcome o, or an empty one for Running.
func (s *SpinnerStyles) mark(o Outcome) OutcomeMark {
	switch o {
	case Succeeded:
		return s.Succeeded
	case Failed:
		return s.Failed
	case Warned:
		return s.Warned
	case Canceled:
		return s.Canceled
	case Running:
	}
	return OutcomeMark{}
}
