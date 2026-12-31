// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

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

// Look is how the rows of a [Model] are laid out.
type Look uint8

const (
	// Columns has the labels, the bars and the values in columns beside each other.
	Columns Look = iota
	// Inside has each label on top of its bar, so that both have more room.
	Inside
	// Thin has a thin bar under each label and value, across the whole row. It takes two
	// lines for each item.
	Thin
)

var lookNames = [...]string{"columns", "inside", "thin"}

// String returns the look's name, such as "columns".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Columns, Inside, Thin} }

// Bar is what a bar is drawn with.
type Bar struct {
	// Color is the color of the bar. Nil is the terminal's text color.
	Color color.Color
	// Over is the style of the bar and of the label on it, with [Inside]. Its background
	// is the color of the bar there. OverCursor replaces it on the cursor's row.
	Over, OverCursor lipgloss.Style
	// Mark goes before the value, to tell a tone without colors.
	Mark string
}

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is how the rows are laid out.
	Look Look
	// Rows is how the rows look: their fills, the cursor's lead, the gap between them and
	// the scrollbar. The labels are drawn in its Text, the ranks in Muted, and the text of a
	// list without items in Note.
	Rows collection.Styles
	// Bars are the bars by the tone of their item. That of [style.Neutral] is for items
	// without a tone.
	Bars map[style.Tone]Bar
	// Track draws the rest of a bar with [Thin]. If it has no color, there's nothing there.
	Track lipgloss.Style
	// Value draws the values. What it doesn't set comes from the row's Text.
	Value lipgloss.Style
	// More draws the row that shows all of the items, and MoreCursor does so on the
	// cursor's row.
	More, MoreCursor lipgloss.Style
	// Glide is how the bars change their size with [Model.To]. It runs only if it may
	// move.
	Glide style.Transition
}

// DefaultStyles returns the styles of a bar list in [Columns], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Columns, style.Primary) }

// StylesFor returns the styles of a bar list in look, for drawing on sc. Bars of items
// without a tone are in tone.
func StylesFor(sc style.Scope, look Look, tone style.Tone) Styles {
	st := Styles{
		Look:       look,
		Rows:       collection.DefaultStyles(sc),
		Bars:       make(map[style.Tone]Bar, len(style.Tones())),
		Track:      sc.Line(),
		Value:      lipgloss.NewStyle().Bold(true),
		More:       sc.ToneText(style.Primary),
		MoreCursor: sc.Theme().On(style.SelectedRow).ToneText(style.Primary),
		Glide:      sc.Theme().Motion(style.MotionDialog),
	}
	for _, t := range style.Tones() {
		st.Bars[t] = barFor(sc, t)
	}
	usual := barFor(sc, tone)
	usual.Mark = "" // only what's out of the ordinary has one
	st.Bars[style.Neutral] = usual
	if look == Inside && usual.Color == nil && st.Rows.Cursor.GetReverse() {
		// The bar is in reverse video, and so would be the cursor's row.
		st.Rows = collection.StylesFor(sc, collection.Arrow, collection.Compact)
	}
	if st.Rows.CursorText.Text.GetReverse() {
		// With a color of its own, the text would change the row's fill.
		st.MoreCursor = st.Rows.CursorText.Text
	}
	return st
}

// bar returns the bar of tone, or if there's none, that of an item without a tone.
func (st *Styles) bar(tone style.Tone) Bar {
	if b, ok := st.Bars[tone]; ok {
		return b
	}
	return st.Bars[style.Neutral]
}

// overCursor is how far the color of a bar under its label is from the fill of the cursor's
// row to the bar's own color.
const overCursor = 0.3

// barFor returns the bar of tone.
func barFor(sc style.Scope, tone style.Tone) Bar {
	pen := chart.PenFor(sc, tone)
	if pen.Color == nil {
		over := lipgloss.NewStyle().Reverse(true)
		return Bar{Over: over, OverCursor: over, Mark: tones.Glyph(tone)}
	}
	page, text := blend.PageOf(sc), sc.Text().GetForeground()
	if !blend.Mixable(page, pen.Color, text) {
		over := sc.Tone(tone, style.Solid, style.Idle).UnsetBold()
		return Bar{Color: pen.Color, Over: over, OverCursor: over}
	}
	over := func(fill color.Color) lipgloss.Style {
		return lipgloss.NewStyle().Background(fill).Foreground(blend.Readable(fill, text, page))
	}
	b := Bar{Color: pen.Color, Over: over(pen.Fill), OverCursor: over(pen.Fill)}
	if row := sc.Row(style.Selected | style.Focus).GetBackground(); blend.Mixable(row) {
		b.OverCursor = over(blend.Mix(row, pen.Color, overCursor))
	}
	return b
}

// on returns the style that draws the bar's glyphs on fill.
func (b *Bar) on(fill lipgloss.Style) lipgloss.Style { return ink(b.Color, fill) }

// ink returns the style that draws glyphs in c on fill.
func ink(c color.Color, fill lipgloss.Style) lipgloss.Style {
	st := lipgloss.NewStyle()
	if fill.GetReverse() {
		// What's reversed is drawn in the color of its background.
		st = st.Reverse(true)
		if style.HasColor(c) {
			st = st.Background(c)
		}
		return st
	}
	if style.HasColor(c) {
		st = st.Foreground(c)
	}
	if bg := fill.GetBackground(); style.HasColor(bg) {
		st = st.Background(bg)
	}
	return st
}

// over returns the style of the label on the bar, on the row with fill, and the one that
// draws the bar's edge beside it.
func (b *Bar) over(cursor bool, fill lipgloss.Style) (label, edge lipgloss.Style) {
	label = b.Over
	if cursor {
		label = b.OverCursor
	}
	return label, ink(blend.FillOf(label), fill)
}
