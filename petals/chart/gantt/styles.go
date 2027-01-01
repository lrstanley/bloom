// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"image/color"
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Look is how the tasks of a [Model] are drawn.
type Look uint8

const (
	// Solid fills the bars, each in a row of its own.
	Solid Look = iota
	// Outlined draws a line around the bars, and fills only what's done. Each takes three
	// lines.
	Outlined
	// Compact has one row for each group, with its tasks beside each other and their names on
	// the bars. Tasks at the same time are below each other in it.
	Compact
)

var lookNames = [...]string{"solid", "outlined", "compact"}

// String returns the look's name, such as "solid".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Solid, Outlined, Compact} }

// half returns how many lines a bar has above its middle, and below it.
func (l Look) half() int {
	if l == Outlined {
		return 1
	}
	return 0
}

// Bar is what a bar is drawn with.
type Bar struct {
	// Color is the color of what's done, and Rest that of what isn't. If Rest has none, as
	// with 16 colors, what isn't done is in shades. Nil is the terminal's text color.
	Color, Rest color.Color
	// Over draws a name on what's done, and OverRest on what isn't. Their backgrounds are the
	// colors of the bar.
	Over, OverRest lipgloss.Style
	// Mark goes beside the percentage, to tell a tone without colors.
	Mark string
}

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is how the tasks are drawn.
	Look Look
	// Rows is how the rows look: their fills, the cursor's lead and the scrollbar. The names
	// are drawn in its Text, the percentages in Muted, the names of groups in Heading, and the
	// text of a chart without tasks in Note.
	Rows collection.Styles
	// Bars are the bars by the tone of their task. That of [style.Neutral] is for tasks
	// without a tone.
	Bars map[style.Tone]Bar
	// Glow is the color that the bar under the pointer is on its way to, and with [Compact],
	// that of the cursor. Handle draws the end of a bar that a drag would move, and the
	// brackets around the cursor's bar where colors can't be mixed.
	Glow   color.Color
	Handle lipgloss.Style

	// Title draws the title. Period draws the upper line of the axis, Tick the lower one, and
	// TickToday the label of today or of the week or month it's in.
	Title, Period, Tick, TickToday lipgloss.Style
	// Scale draws the names of the scales, ScaleHover the one under the pointer, and ScaleOn
	// the one that's in use.
	Scale, ScaleHover, ScaleOn lipgloss.Style
	// Rule draws the lines under the axis and beside the names.
	Rule lipgloss.Style

	// Today draws the line of today.
	Today lipgloss.Style
	// Baseline draws the days that a task was first planned for. On a bar, they're between
	// its color and that of its name.
	Baseline lipgloss.Style
	// Link draws the lines between tasks. LinkOn draws those of the task under the cursor, and
	// LinkLate those to a task that starts too early, whether or not it's under the cursor.
	Link, LinkOn, LinkLate lipgloss.Style
	// Span draws how long a group takes, and More the arrows to tasks out of sight.
	Span, More lipgloss.Style

	// Name draws the name in the readout, and Detail the rest of it.
	Name, Detail lipgloss.Style
}

// DefaultStyles returns the styles of a chart that's [Solid], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Solid, style.Primary) }

// StylesFor returns the styles of a chart in look, for drawing on sc. Bars of tasks without a
// tone are in tone.
func StylesFor(sc style.Scope, look Look, tone style.Tone) Styles {
	glow := sc.Text().GetForeground()
	if page := blend.PageOf(sc); !style.HasColor(glow) && blend.Mixable(page) {
		// The terminal draws the text in a color of its own.
		glow = blend.Readable(page, color.Black, color.White)
	}
	st := Styles{
		Look:       look,
		Rows:       collection.DefaultStyles(sc),
		Bars:       make(map[style.Tone]Bar, len(style.Tones())),
		Glow:       glow,
		Handle:     sc.Heading().Bold(true),
		Title:      sc.Heading(),
		Period:     sc.Muted(),
		Tick:       sc.Subtle(),
		TickToday:  sc.ToneText(style.Primary).Bold(true),
		Scale:      sc.Subtle(),
		ScaleHover: sc.Text().Underline(true),
		ScaleOn:    sc.Heading().Bold(true),
		Rule:       sc.Line(),
		Today:      sc.ToneText(style.Primary),
		Baseline:   sc.Muted(),
		Link:       sc.LineStrong(),
		LinkOn:     sc.Text(),
		LinkLate:   sc.ToneText(style.Danger),
		Span:       sc.Muted(),
		More:       sc.Muted(),
		Name:       sc.Heading(),
		Detail:     sc.Muted(),
	}
	for _, t := range style.Tones() {
		st.Bars[t] = barFor(sc, t)
	}
	usual := barFor(sc, tone)
	usual.Mark = "" // only what's out of the ordinary has one
	st.Bars[style.Neutral] = usual
	if st.Rows.Cursor.GetReverse() {
		// A chart in reverse video is hard to read.
		st.Rows = collection.StylesFor(sc, collection.Arrow, collection.Compact)
		if look == Outlined {
			st.Rows.Lead, st.Rows.LeadTail = "▎", "▎" // an arrow would be over the name
		}
	}
	return st
}

// bar returns the bar of tone, or if there's none, that of a task without a tone.
func (st *Styles) bar(tone style.Tone) Bar {
	if b, ok := st.Bars[tone]; ok {
		return b
	}
	return st.Bars[style.Neutral]
}

// barFor returns the bar of tone.
func barFor(sc style.Scope, tone style.Tone) Bar {
	pen := chart.PenFor(sc, tone)
	if pen.Color == nil {
		return Bar{Over: lipgloss.NewStyle().Reverse(true), Mark: tones.Glyph(tone)}
	}
	page, text := blend.PageOf(sc), sc.Text().GetForeground()
	if !blend.Mixable(page, pen.Color, text) {
		return Bar{Color: pen.Color, Over: sc.Tone(tone, style.Solid, style.Idle).UnsetBold(), OverRest: sc.ToneText(tone)}
	}
	over := func(fill color.Color) lipgloss.Style {
		return lipgloss.NewStyle().Background(fill).Foreground(blend.Readable(fill, text, page))
	}
	return Bar{Color: pen.Color, Rest: pen.Fill, Over: over(pen.Color), OverRest: over(pen.Fill)}
}

// mixes reports whether the parts of b are told apart by their colors.
func (b Bar) mixes() bool { return blend.Mixable(b.Color, b.Rest) }

// lit returns b with its colors k of the way to glow.
func (b Bar) lit(glow color.Color, k float64) Bar {
	if !blend.Mixable(b.Color, b.Rest, glow) {
		return b
	}
	b.Color, b.Rest = blend.Mix(b.Color, glow, k), blend.Mix(b.Rest, glow, k)
	over := func(st lipgloss.Style, fill color.Color) lipgloss.Style {
		return st.Background(fill).Foreground(blend.Readable(fill, color.Black, color.White))
	}
	b.Over, b.OverRest = over(b.Over, b.Color), over(b.OverRest, b.Rest)
	return b
}
