// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"image/color"
	"slices"
	"strconv"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// SliderLook is how the track of a [Slider] is drawn.
type SliderLook uint8

const (
	// LineTrack is a dot on a line, "━━━●───", heavy up to the value.
	LineTrack SliderLook = iota
	// BlockTrack is a bar as tall as the text, "███▌░░░", with a thumb at the
	// end of its fill. The thumb moves in eighths of a cell where the colors
	// of the bar can be told apart. Where they can't, as with 16 colors, the
	// thumb is a line, "███┃░░░", which moves in whole cells.
	BlockTrack
)

var sliderLookNames = [...]string{"line", "block"}

// String returns the look's name, such as "line".
func (l SliderLook) String() string {
	if int(l) < len(sliderLookNames) {
		return sliderLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// SliderLooks returns every look, from [LineTrack] to [BlockTrack].
func SliderLooks() []SliderLook { return []SliderLook{LineTrack, BlockTrack} }

// SliderGlyphs holds the characters a track is drawn with. Each is one cell
// wide.
type SliderGlyphs struct {
	// Fill is drawn in the part of the track that the value covers, and Track
	// in the rest.
	Fill, Track string
	// Thumb is drawn where the value is.
	Thumb string
	// Tick is drawn beside the track, at each tick.
	Tick string
}

// SliderStyles holds how a [Slider] looks. Make one for a look and tones
// with [SliderStylesFor].
type SliderStyles struct {
	// Across holds the characters of a track across the screen, and Down
	// those of a [Slider.Vertical] one.
	Across, Down SliderGlyphs
	// Smooth draws the track as fills of the colors of Fill, Track and the
	// thumb, in place of Across and Down. The thumb is then one cell long, and
	// moves in eighths of a cell. All of those styles need a color, and the
	// colors have to differ.
	Smooth bool

	// Fill styles the part of the track that the value covers, and Rest the
	// rest of it.
	Fill, Rest lipgloss.Style
	// Color colors the fill in place of Fill's color, if it's set, for example
	// a [feedback.GradientAcross] or [feedback.Thresholds]. It's given the
	// slider's value, or the end of its range, and a place on the track, each
	// from 0 to 1. Without Smooth, it colors the thumb too, unless the thumb
	// has focus or is under the pointer.
	Color feedback.ColorFunc
	// Thumb styles the thumbs. ThumbHover styles them under the pointer and
	// during a drag, and ThumbFocused styles the one that the keys move.
	Thumb, ThumbHover, ThumbFocused lipgloss.Style
	// FillDisabled and ThumbDisabled are used while the slider is disabled.
	FillDisabled, ThumbDisabled lipgloss.Style

	// Label styles the label, LabelFocused the label while the slider has the
	// keyboard's focus, and LabelDisabled the label and the value while it's
	// disabled. Value styles the value beside the track.
	Label, LabelFocused, LabelDisabled, Value lipgloss.Style
	// Tick styles the ticks, and TickLabel their labels.
	Tick, TickLabel lipgloss.Style

	// Bubble styles the value shown beside a thumb that's being dragged. With
	// Color, the bubble's fill is the color of the thumb's place on the track.
	Bubble lipgloss.Style

	// Gap is how many cells there are between the track and what's before and
	// after it.
	Gap int

	// Slide is how a thumb moves to a value that isn't dragged to. By default
	// it's the theme's [style.MotionChange] transition (see
	// [style.Theme.Motion]), if that transition may move. Zero moves the thumb
	// at once, and is used when motion is reduced or off.
	Slide style.Transition
}

// DefaultSliderStyles returns the styles of a [LineTrack] in the
// [style.Primary] tone, on sc.
func DefaultSliderStyles(sc style.Scope) SliderStyles {
	return SliderStylesFor(sc, LineTrack, style.Primary)
}

// SliderStylesFor returns the styles of a slider drawn as look, on sc, in
// tones. With one tone, the fill is that color. With more, it's a gradient
// of them across the whole track. With none, it's [style.Primary]. Where
// colors can't be mixed, for example with 16 colors, each cell of a gradient
// takes the nearest of the tones' colors.
//
// The rest of the track is in the quiet line's color. Where no colors show,
// the characters still tell the fill, the thumb and the rest apart.
//
// The keyboard's focus underlines the label and the thumb that the keys
// move, as [style.Scope.Tone] shows it. In a smooth [BlockTrack], that thumb
// is in the text color, and the others are quieter.
func SliderStylesFor(sc style.Scope, look SliderLook, tones ...style.Tone) SliderStyles {
	if len(tones) == 0 {
		tones = []style.Tone{style.Primary}
	}
	tone := sc.ToneText(tones[0])
	text := sc.Text()
	s := SliderStyles{
		Across: SliderGlyphs{Fill: "━", Track: "─", Thumb: "●", Tick: "╵"},
		Down:   SliderGlyphs{Fill: "┃", Track: "│", Thumb: "●", Tick: "╶"},

		Fill:          tone,
		Rest:          sc.Line(),
		Thumb:         tone.Bold(true),
		ThumbHover:    text.Bold(true),
		ThumbFocused:  style.Focused(text.Bold(true)),
		FillDisabled:  sc.Subtle(),
		ThumbDisabled: sc.Subtle(),

		Label:         text,
		LabelFocused:  style.Focused(text),
		LabelDisabled: sc.Subtle(),
		Value:         sc.Muted(),
		Tick:          sc.Line(),
		TickLabel:     sc.Subtle(),

		Bubble: sc.Tone(tones[0], style.Solid, style.Idle).Bold(true).Padding(0, 1),
		Gap:    1,
	}
	if tr := sc.Theme().Motion(style.MotionChange); tr.Move {
		s.Slide = tr
	}
	colors := blend.Tones(sc, tones)
	if len(tones) > 1 {
		s.Color = feedback.GradientAcross(colors...)
	}
	if look != BlockTrack {
		return s
	}

	s.Across.Fill, s.Across.Track, s.Across.Thumb = "█", "░", "┃"
	s.Down.Fill, s.Down.Track, s.Down.Thumb = "█", "░", "━"
	quiet := sc.Muted()
	if slices.ContainsFunc(colors, func(c color.Color) bool { return blend.Same(c, quiet.GetForeground()) }) {
		quiet = text // a quiet thumb wouldn't show on the fill of a quiet tone
	}
	colors = append(slices.Clip(colors), s.Rest.GetForeground(), quiet.GetForeground(), text.GetForeground())
	if sc.Theme().Depth() <= style.Depth256 && blend.Mixable(colors...) {
		s.Smooth = true
		s.Thumb, s.ThumbHover, s.ThumbFocused = quiet, text, text
	}
	return s
}
