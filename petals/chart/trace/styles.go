// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"image/color"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/bars"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/camera"
	"charm.land/lipgloss/v2"
)

// Look is how the spans of a [Model] are arranged.
type Look uint8

const (
	// Lanes has a lane for each service or thread, with the calls that a span makes below it.
	Lanes Look = iota
	// Flame has one stack, with the spans that were made the same way in one bar. It's as wide as
	// all of them took, whenever that was, and the longest are on the left.
	Flame
	// Waterfall has a row for each span, with its name beside it, such as the steps of a build.
	Waterfall
)

var lookNames = [...]string{"lanes", "flame", "waterfall"}

// String returns the look's name, such as "lanes".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Lanes, Flame, Waterfall} }

// Bar is what a span is drawn with.
type Bar struct {
	// Color is the color of a span while it works itself, and Rest while it waits for those it
	// made. If Rest has none, as with 16 colors, it waits in shades. Nil is the terminal's text
	// color.
	Color, Rest color.Color
	// Over draws a name on Color, and OverRest on Rest, where the colors can't be mixed.
	// Elsewhere, names are in whichever of Page and Glow is easier to read.
	Over, OverRest lipgloss.Style
	// Mark goes before the name, to tell a tone without colors.
	Mark string
}

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is how the spans are arranged.
	Look Look
	// Lanes are the bars of the lanes in order. If there are more lanes, they start over. Tones
	// are those of spans with a tone.
	Lanes []Bar
	Tones map[style.Tone]Bar
	// Page is the color behind the chart, and Glow the one that bars light up toward, such as
	// the one under the cursor. Band is behind every other lane. They can be nil.
	Page, Glow, Band color.Color
	// Handle draws the brackets around the bar with the cursor, where colors can't be mixed.
	Handle lipgloss.Style

	// Name draws the names beside the bars, NameOn that of the cursor's lane or row, and
	// NameHover the one under the pointer.
	Name, NameOn, NameHover lipgloss.Style
	// Tick draws the labels of the time, and Base the time that those with a + are counted from.
	// Grid draws the lines below them.
	Tick, Base, Grid lipgloss.Style
	// Thread draws the line from the span under the cursor to the one that made it.
	Thread lipgloss.Style

	// Overview draws how much was going on at each time of the trace, and OverviewOn the part of
	// it that's in sight, on Window. OverviewSame is where the call under the cursor was made,
	// and OverviewBad where a span has the danger tone.
	Overview, OverviewOn, OverviewSame, OverviewBad lipgloss.Style
	Window                                          color.Color

	// Label draws the name of the span in the readout, Detail the rest of it, and Repeat how
	// often the call was made.
	Label, Detail, Repeat lipgloss.Style
	// Scrollbar shows which rows are in sight, and ScrollbarHover while the pointer is on it.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
	// Empty draws the text of a chart without spans.
	Empty lipgloss.Style

	// Zoom is how the chart zooms with the wheel and the keys, and how it scrolls. Fly is how it
	// goes to another span. The further that is, the longer it takes. Neither runs unless it may
	// move. Coast is whether the chart goes on for a moment after a drag.
	Zoom, Fly style.Transition
	Coast     bool
}

const (
	bandMix   = 0.045
	windowMix = 0.14
)

// DefaultStyles returns the styles of a chart with [Lanes], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Lanes) }

// StylesFor returns the styles of a chart in look, for drawing on sc. The lanes are in tones, in
// order. Without any, they're in those that are the easiest to tell apart, but for
// [style.Danger].
func StylesFor(sc style.Scope, look Look, tones ...style.Tone) Styles {
	page := blend.PageOf(sc)
	st := Styles{
		Look:           look,
		Tones:          make(map[style.Tone]Bar, len(style.Tones())),
		Page:           page,
		Glow:           bars.GlowOf(sc),
		Handle:         sc.Heading().Bold(true),
		Name:           sc.Muted(),
		NameOn:         sc.Heading().Bold(true),
		NameHover:      sc.Text(),
		Tick:           sc.Muted(),
		Base:           sc.Subtle(),
		Grid:           sc.Line(),
		Thread:         sc.Text(),
		Overview:       sc.LineStrong(),
		OverviewOn:     sc.ToneText(style.Primary),
		OverviewSame:   sc.Heading().Bold(true),
		OverviewBad:    sc.ToneText(style.Danger),
		Label:          sc.Heading(),
		Detail:         sc.Muted(),
		Repeat:         sc.ToneText(style.Warning).Bold(true),
		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},
		Empty:          sc.Subtle(),
	}
	st.Zoom, st.Fly, st.Coast = camera.Motions(sc.Theme())
	if blend.Mixable(page, st.Glow) {
		st.Band = blend.Mix(page, st.Glow, bandMix)
		st.Window = blend.Mix(page, st.Glow, windowMix)
	} else {
		st.Overview = sc.Muted() // lines aren't told from text by their color
	}
	if len(tones) == 0 {
		for _, t := range chart.SeriesTones(sc) {
			if t != style.Danger {
				tones = append(tones, t)
			}
		}
	}
	if len(tones) == 0 {
		tones = []style.Tone{style.Primary}
	}
	for _, t := range tones {
		b := Bar(bars.For(sc, t))
		b.Mark = "" // only what's out of the ordinary has one
		st.Lanes = append(st.Lanes, b)
	}
	for _, t := range style.Tones() {
		if t != style.Neutral {
			st.Tones[t] = Bar(bars.For(sc, t))
		}
	}
	return st
}

// bar returns what a span of a lane is drawn with.
func (st *Styles) bar(lane int32, tone style.Tone) Bar {
	if b, ok := st.Tones[tone]; ok {
		return b
	}
	if len(st.Lanes) == 0 {
		return Bar{}
	}
	return st.Lanes[int(lane)%len(st.Lanes)]
}

// shadeSteps is how many steps there are from a span that waits to one that works.
const shadeSteps = 8

// shade is the colors of a bar, from all of it waiting to all of it working. Those of bars that
// take only a part of their cells are in thin, by how large that is, and made when they're needed.
type shade struct {
	mixes     bool
	fill, ink [shadeSteps + 1]color.Color
	thin      [shadeSteps + 1][shadeSteps + 1]struct{ fill, ink color.Color }
	page      color.Color
	glow      color.Color
	bar       Bar
}

// emphasis is how much a bar stands out.
type emphasis uint8

const (
	usual   emphasis = iota
	same             // the same call as the one under the cursor
	hovered          // the pointer is on it
	picked           // the cursor is
	tinyPicked
)

// lights is how far the color of a bar is to that of [Styles] Glow.
var lights = [...]float64{usual: 0, same: 0.28, hovered: 0.2, picked: 0.5, tinyPicked: 0.85}

type shadeKey struct {
	lane  int
	tone  style.Tone
	light emphasis
}

// shades keeps the colors that bars have, as long as the styles have the same ones.
type shades struct {
	made map[shadeKey]*shade
	from []color.Color
}

// reset drops the colors if st has others.
func (s *shades) reset(st *Styles) {
	n, alike := 0, true
	add := func(c color.Color) {
		switch {
		case n == len(s.from):
			s.from = append(s.from, c)
			alike = false
		case !blend.Same(s.from[n], c):
			s.from[n] = c
			alike = false
		}
		n++
	}
	add(st.Page)
	add(st.Glow)
	for i := range st.Lanes {
		add(st.Lanes[i].Color)
		add(st.Lanes[i].Rest)
	}
	for _, t := range style.Tones() {
		add(st.Tones[t].Color)
		add(st.Tones[t].Rest)
	}
	if n != len(s.from) {
		s.from, alike = s.from[:n], false
	}
	if !alike || s.made == nil {
		s.made = map[shadeKey]*shade{}
	}
}

func (s *shades) get(st *Styles, lane int32, tone style.Tone, light emphasis) *shade {
	k := shadeKey{tone: tone, light: light}
	if _, ok := st.Tones[tone]; !ok {
		k.lane, k.tone = int(lane)%max(len(st.Lanes), 1), style.Neutral
	}
	if sh, ok := s.made[k]; ok {
		return sh
	}
	b := Bar(bars.Bar(st.bar(lane, tone)).Lit(st.Glow, lights[light]))
	sh := &shade{bar: b, page: st.Page, glow: st.Glow, mixes: blend.Mixable(b.Color, b.Rest, st.Page, st.Glow)}
	if sh.mixes {
		for i := range sh.fill {
			sh.fill[i] = blend.Mix(b.Rest, b.Color, float64(i)/shadeSteps)
			sh.ink[i] = blend.Readable(sh.fill[i], st.Page, st.Glow)
		}
	}
	s.made[k] = sh
	return sh
}

// at returns the color of a cell of which cover is a bar, and work the part of the bar that
// worked, and that of text on it. However small, something shows.
func (s *shade) at(cover, work float64) (fill, ink color.Color) {
	w := min(max(int(work*shadeSteps+0.5), 0), shadeSteps)
	c := min(max(int(cover*shadeSteps+0.5), 0), shadeSteps)
	if c == shadeSteps {
		return s.fill[w], s.ink[w]
	}
	t := &s.thin[w][c]
	if t.fill == nil {
		const least = 0.4
		t.fill = blend.Mix(s.page, s.fill[w], least+(1-least)*float64(c)/shadeSteps)
		t.ink = blend.Readable(t.fill, s.page, s.glow)
	}
	return t.fill, t.ink
}

// readable writes a duration with three digits, such as 2.41s.
func readable(d time.Duration) string { return chart.Duration().Text(d.Seconds()) }
