// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"strconv"
	"strings"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/limit"
	"bloomfx.dev/petals/internal/styled"
	"charm.land/lipgloss/v2"
)

// SparklineLook is what a [Sparkline] is drawn as.
type SparklineLook uint8

// Looks.
const (
	// SparkBlocks draws a bar for each value, in eighths of a cell: ▂▅█▃. It's the
	// default, and works in every font.
	SparkBlocks SparklineLook = iota
	// SparkLine joins the values with a line of dots: ⡠⠊⠑⠤. It has room for two
	// values in a cell.
	SparkLine
	// SparkArea fills what's under that line: ⣠⣾⣷⣤.
	SparkArea
	// SparkHorizon folds high values over, so that a single row shows as much as three
	// would. A value that's a third of the highest one fills its cell. Higher ones start
	// over at the bottom in a stronger shade, and the next third in the strongest. Those
	// below zero hang from the top, in another tone. Without colors to mix, nothing is
	// folded. It suits many of them below each other.
	SparkHorizon
	// SparkWins says only which side of zero each value is on: ▀▀▄▀─▄. Those above it are
	// in the upper half, and those below in the lower one, in another tone. It suits what's
	// won or lost, up or down, or passed or failed.
	SparkWins
)

var sparkLooks = [...]string{"blocks", "line", "area", "horizon", "wins"}

// SparklineLooks returns every look of a [Sparkline].
func SparklineLooks() []SparklineLook {
	return []SparklineLook{SparkBlocks, SparkLine, SparkArea, SparkHorizon, SparkWins}
}

// cells reports whether the look has one value in each cell, rather than dots.
func (l SparklineLook) cells() bool { return l != SparkLine && l != SparkArea }

// signed reports whether the look starts at zero, and goes both ways from it.
func (l SparklineLook) signed() bool { return l == SparkHorizon || l == SparkWins }

// String returns the look's name, such as "blocks".
func (l SparklineLook) String() string {
	if int(l) < len(sparkLooks) {
		return sparkLooks[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// SparkLabel is a set of the values that a [Sparkline] writes after it. Combine them
// with |. They're always in this order.
type SparkLabel uint8

// Labels.
const (
	// SparkLast is the last value, such as "63%".
	SparkLast SparkLabel = 1 << iota
	// SparkHigh is the highest value, such as "▲ 94ms".
	SparkHigh
	// SparkLow is the lowest value, such as "▼ 12ms".
	SparkLow
)

var sparkLabels = [...]string{"last", "high", "low"}

// String returns the labels' names joined by "|", such as "last|high", or "none".
func (l SparkLabel) String() string {
	if l == 0 {
		return "none"
	}
	var names []string
	for i, n := range sparkLabels {
		if bit := SparkLabel(1) << i; l&bit != 0 {
			names = append(names, n)
			l &^= bit
		}
	}
	if l != 0 { // bits that aren't a label
		names = append(names, "label("+strconv.Itoa(int(l))+")")
	}
	return strings.Join(names, "|")
}

// Sparkline is a tiny chart without axes that shows how something went, in a cell of
// a table, a status bar, or beside a number. Make one with [NewSparkline]:
//
//	▅▆▇█▇▅▃▂▁▂▃▅▆  63%
//
//	chart.NewSparkline(load...).Y(chart.Linear().Range(0, 100)).Labels(chart.SparkLast)
//
// It's one row high, unless [Sparkline.Height] says otherwise. At its natural width,
// each value has a place of its own. With less room, several share one, which shows the
// highest of them, so no peak is lost. With more, it's stretched. [Sparkline.Width] sets
// how wide it is.
//
// For values on both sides of zero, there are [SparkHorizon] and [SparkWins]. Where several
// share a place, they show the one that's the farthest from zero.
//
// The scale goes from zero, or the lowest value if that's less, to the highest value.
// [Sparkline.FromLowest] starts it at the lowest value, and [Sparkline.Y] sets another
// scale. A value that isn't a number leaves a gap.
//
// For live values, keep it in the model and use [Sparkline.Push] and [Sparkline.Keep].
// Otherwise, a program can make one each time it's drawn. It takes no keys, focus or
// messages. For text, such as a sentence or a title, there's [Spark].
type Sparkline struct {
	styles styled.Styles[SparklineStyles]
	look   SparklineLook
	marker Marker
	tone   style.Tone

	data          samples
	y             Scale
	lowest        bool // the scale starts at the lowest value
	extremes      bool
	limits        limit.Limits
	labels        SparkLabel
	width, height int

	drawn sparkDrawn
}

// NewSparkline returns a sparkline of values, oldest first, in the [style.Primary] tone.
func NewSparkline(values ...float64) *Sparkline {
	s := &Sparkline{tone: style.Primary, height: 1}
	s.styles = styled.New(func(sc style.Scope) SparklineStyles {
		st := SparklineStylesFor(sc, s.look, s.tone)
		if st.Marker = s.marker; s.marker == ASCII {
			st.HighGlyph, st.LowGlyph = typed.high, typed.low
		}
		return st
	})
	return s.SetValues(values...)
}

// SetValues replaces the values.
func (s *Sparkline) SetValues(values ...float64) *Sparkline { s.data.set(values); return s }

// Push adds v to the end. With [Sparkline.Keep], the oldest value makes way for it.
func (s *Sparkline) Push(v float64) *Sparkline {
	s.data.add(v)
	return s
}

// Keep sets how many values there are at most, which the oldest make way for. The
// sparkline has room for that many from the start, so that live values come in at the
// right and move on at the same pace. The default is 0, for no limit.
func (s *Sparkline) Keep(n int) *Sparkline { s.data.limit(n); return s }

// Last returns the last value. It reports false if there is none, or if it isn't
// a number.
func (s *Sparkline) Last() (v float64, ok bool) { return s.data.last() }

// Look sets what it's drawn as. The default is [SparkBlocks].
func (s *Sparkline) Look(l SparklineLook) *Sparkline { s.look = l; return s.restyle() }

// Marker sets the dots of a [SparkLine] and a [SparkArea], for example to [Quadrant] for
// a font without braille. The default is [Braille]. With [ASCII], the other looks are in
// ASCII too.
func (s *Sparkline) Marker(m Marker) *Sparkline { s.marker = m; return s.restyle() }

// Tone sets the color. The default is [style.Primary].
func (s *Sparkline) Tone(t style.Tone) *Sparkline { s.tone = t; return s.restyle() }

func (s *Sparkline) restyle() *Sparkline { s.styles.Reset(); return s }

// Y sets the scale of the values, which also writes them in the labels:
//
//	chart.Linear().Range(0, 100) // the same for every sparkline, so they compare
//	chart.Duration()             // seconds, written like 42ms
//	chart.Log()                  // for values of very different sizes
//
// What's outside a [Scale.Range] is drawn at its nearest end. The default is [Linear].
func (s *Sparkline) Y(y Scale) *Sparkline { s.y = y; return s }

// FromLowest starts the scale at the lowest value rather than at zero, so that small
// changes of large values show. How high it is then no longer says how large a value is.
func (s *Sparkline) FromLowest(enabled bool) *Sparkline { s.lowest = enabled; return s }

// Extremes gives the highest and the lowest value a color of their own, which
// [SparkHigh] and [SparkLow] are written in too. Where several values share a place, it
// shows the lowest one rather than the highest of them, unless that's the highest of all.
// With [Sparkline.Thresholds], the values keep the colors of those, and this does nothing.
// In a [SparkHorizon] and [SparkWins], where the colors say how far a value is from zero,
// only the labels have it, and so it is with the thresholds.
func (s *Sparkline) Extremes(enabled bool) *Sparkline { s.extremes = enabled; return s }

// Thresholds colors each cell by its value: in the success tone at first, in the warning
// tone from warn, and in the danger tone from danger. The labels have those colors too.
// Both are values, such as 70 and 90 for percents, and zero leaves one out.
//
// If danger is less than warn, less is worse, such as for a battery: with 30 and 10,
// values are in the warning tone at 30 or less.
//
// Without colors, a "!" after a label says that its value is past warn, and "!!" that
// it's past danger.
func (s *Sparkline) Thresholds(warn, danger float64) *Sparkline {
	s.limits = limit.Limits{Warn: warn, Danger: danger}
	return s
}

// Labels writes values after the sparkline, such as [SparkLast] | [SparkHigh]. With too
// little room, the last of them are left out first, and are in a tooltip instead. The
// default is none.
func (s *Sparkline) Labels(l SparkLabel) *Sparkline { s.labels = l; return s }

// Width sets how wide it is in cells, without its labels. Zero, the default, fills the
// room it's given, and is as wide as its values need where it can choose.
func (s *Sparkline) Width(cells int) *Sparkline { s.width = max(cells, 0); return s }

// Height sets how many rows it has. The default is 1.
func (s *Sparkline) Height(rows int) *Sparkline { s.height = max(rows, 1); return s }

// Styles sets how it looks, whatever the theme. It replaces the styles of
// [Sparkline.Look], [Sparkline.Marker] and [Sparkline.Tone].
func (s *Sparkline) Styles(st SparklineStyles) *Sparkline { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles, in place of those of [Sparkline.Look],
// [Sparkline.Marker] and [Sparkline.Tone]. fn runs each time it's drawn, with the scope
// of the theme and layer it's drawn on (see [bloom.Context.Theme]).
//
// [bloom.Context.Theme]: https://pkg.go.dev/bloomfx.dev/bloom#Context.Theme
func (s *Sparkline) StylesFunc(fn func(sc style.Scope) SparklineStyles) *Sparkline {
	s.styles.Func(fn)
	return s
}

// Spark returns values as text with a block for each, such as "▂▄█▃", for a sentence,
// a title or a tooltip. Its scale is that of a [Sparkline], from zero to the highest
// value. A value that isn't a number is a space.
func Spark(values ...float64) string {
	y := fitSpark(Linear(), values, false).y
	var b strings.Builder
	for _, v := range values {
		n := 0
		if at := y.at(v); finite(at) {
			n = sparkLevel(at, eighths)
		}
		b.WriteString(usual.rising[n])
	}
	return b.String()
}

// SparklineStyles is how a [Sparkline] looks. Make them with [SparklineStylesFor].
type SparklineStyles struct {
	Look SparklineLook
	// Marker is the dots of a [SparkLine] and a [SparkArea].
	Marker Marker
	// Pen has the color, and the Fill of what's under the top of an area with more than
	// one row.
	Pen Pen
	// Below has the color of the values below zero in [SparkHorizon] and [SparkWins].
	Below Pen
	// Bands are the colors of a [SparkHorizon], for the lowest values first, and BelowBands
	// those for values below zero, for the nearest to it first. With a single one, nothing
	// is folded.
	Bands, BelowBands []color.Color
	// Calm, Warn and Danger are the pens of a sparkline with thresholds, in place of
	// Pen: before the first of them, from warn, and from danger. WarnMark and DangerMark
	// go after a label at that level, for where there are no colors.
	Calm, Warn, Danger   Pen
	WarnMark, DangerMark string
	// High and Low draw the labels of the highest and the lowest value, after HighGlyph
	// and LowGlyph. With [Sparkline.Extremes], their cells have the same colors.
	High, Low           lipgloss.Style
	HighGlyph, LowGlyph string
	// Value draws the label of the last value.
	Value lipgloss.Style
	// Gap is the number of cells before each label.
	Gap int
}

// DefaultSparklineStyles returns the styles of [SparkBlocks] in the [style.Primary]
// tone, for drawing on sc.
func DefaultSparklineStyles(sc style.Scope) SparklineStyles {
	return SparklineStylesFor(sc, SparkBlocks, style.Primary)
}

// SparklineStylesFor returns the styles of a sparkline with look in tone, for drawing
// on sc. Its dots are [Braille].
func SparklineStylesFor(sc style.Scope, look SparklineLook, tone style.Tone) SparklineStyles {
	// These are easy to tell from the default tone and from each other, also with the
	// terminal's 16 colors.
	high, low := style.Warning, style.Secondary
	if tone == high {
		high = style.Danger
	}
	if tone == low {
		low = style.Info
	}
	below := style.Danger
	if tone == below {
		below = style.Warning
	}
	st := SparklineStyles{
		Look:      look,
		Below:     PenFor(sc, below),
		Marker:    Braille,
		Pen:       PenFor(sc, tone),
		Calm:      PenFor(sc, style.Success),
		Warn:      PenFor(sc, style.Warning),
		Danger:    PenFor(sc, style.Danger),
		High:      sc.ToneText(high),
		Low:       sc.ToneText(low),
		HighGlyph: usual.high,
		LowGlyph:  usual.low,
		Value:     sc.Text().Bold(true),
		Gap:       1,
	}
	st.Bands, st.BelowBands = bandsOf(st.Pen), bandsOf(st.Below)
	if sc.Theme().Depth() == style.DepthNone {
		st.WarnMark, st.DangerMark = "!", "!!"
	}
	return st
}

// bandsOf returns the shades of a pen for a [SparkHorizon], or only its color if it can't
// be mixed.
func bandsOf(pen Pen) []color.Color {
	if !blend.Mixable(pen.Fill, pen.Color) {
		return []color.Color{pen.Color}
	}
	return []color.Color{blend.Mix(pen.Fill, pen.Color, 0.15), blend.Mix(pen.Fill, pen.Color, 0.5), pen.Color}
}

// level returns the pen of value v, and the mark that goes after it.
func (st *SparklineStyles) level(l limit.Limits, v float64) (pen *Pen, mark string) {
	if l == (limit.Limits{}) {
		return &st.Pen, ""
	}
	switch l.Of(v) {
	case limit.Endangered:
		return &st.Danger, st.DangerMark
	case limit.Warned:
		return &st.Warn, st.WarnMark
	case limit.Calm:
	}
	return &st.Calm, ""
}
