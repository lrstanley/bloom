// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"math/bits"
	"strings"
	"sync"
)

// signs are the glyphs that a chart is drawn with, besides its dots. There's one set for
// every [Marker] but [ASCII], which has its own.
type signs struct {
	axisAcross, axisDown string
	tickAcross, tickDown string
	corner, crosshair    string
	// The grid has a glyph in one of every gridEvery cells.
	gridAcross, gridDown, gridCross string
	gridEvery                       int
	crossed                         string // where two other lines cross
	// A note's line across and down, and the sign of one that's out of sight.
	noteAcross, noteDown string

	ellipsis, full, shade string
	point                 string

	// rising and across are cells with their first eighths filled, from the bottom and from
	// the left.
	rising, across *[eighths + 1]string
	// textures fill the cells of a bar for each [Dash].
	textures *[numDashes]string
	shapes   *[numShapes]string
	// stems are the two halves of a cell, each with no line, a thin one or a thick one.
	stemsUp, stemsAcross *[3][3]string
	// wideUpper and wideLower are halves as wide as the cell.
	wideUpper, wideLower string
	// box are the lines of [Box], by their arms, and boxAcross and boxDown those that go
	// straight on, by dash.
	box                *[16]string
	boxAcross, boxDown *[numDashes]string
	// The median of a box plot, if it's high in its cell, in the middle or low.
	levels    *[3]string
	high, low string
}

var (
	usual = signs{
		axisAcross: "─", axisDown: "│", tickAcross: "┬", tickDown: "┤",
		corner: "└", crosshair: "│",
		gridAcross: "┈", gridDown: "┊", gridCross: "┼", gridEvery: 1, crossed: "┼",
		noteAcross: "╌", noteDown: "╎",
		ellipsis: "…", full: fullBlock, shade: "░", point: "●",
		rising:      &[eighths + 1]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", fullBlock},
		across:      &[eighths + 1]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉", fullBlock},
		textures:    &[numDashes]string{fullBlock, "▒", "░", "▓"},
		shapes:      &shapeGlyphs,
		stemsUp:     &[3][3]string{{"", "╷", "╻"}, {"╵", "│", "╽"}, {"╹", "╿", "┃"}},
		stemsAcross: &[3][3]string{{"", "╶", "╺"}, {"╴", "─", "╼"}, {"╸", "╾", "━"}},
		wideUpper:   "▀", wideLower: "▄",
		box:       &[16]string{"•", "╵", "─", "╰", "╷", "│", "╭", "├", "─", "╯", "─", "┴", "╮", "┤", "┬", "┼"},
		boxAcross: &[numDashes]string{"─", "╌", "┈", "─"},
		boxDown:   &[numDashes]string{"│", "╎", "┊", "│"},
		levels:    &[3]string{"▔", "━", "▁"},
		high:      "▲", low: "▼",
	}
	typed = signs{
		axisAcross: "-", axisDown: "|", tickAcross: "+", tickDown: "+",
		corner: "+", crosshair: "|",
		gridAcross: ".", gridDown: ".", gridCross: ".", gridEvery: 2, crossed: "+",
		noteAcross: "=", noteDown: ":",
		ellipsis: "...", full: "#", shade: ":", point: "@",
		rising:      &[eighths + 1]string{" ", ".", ":", "-", "=", "+", "*", "%", "#"},
		across:      &[eighths + 1]string{" ", ".", ":", "-", "=", "+", "*", "%", "#"},
		textures:    &[numDashes]string{"#", "%", "=", "+"},
		shapes:      &[numShapes]string{"o", "^", "%", "#", "x", "*"},
		stemsUp:     &[3][3]string{{"", ".", "o"}, {"'", "|", "O"}, {"o", "O", "O"}},
		stemsAcross: &[3][3]string{{"", "-", "="}, {"-", "-", "="}, {"=", "=", "="}},
		wideUpper:   "#", wideLower: "#",
		box:       &[16]string{},
		boxAcross: &[numDashes]string{},
		boxDown:   &[numDashes]string{},
		levels:    &[3]string{"-", "-", "-"},
		high:      "^", low: "v",
	}
)

// signs returns the glyphs for what isn't made of dots.
func (m Marker) signs() *signs {
	if m == ASCII {
		return &typed
	}
	return &usual
}

// keyOf returns the key that a mark has in the legend as m draws it.
func (m Marker) keyOf(key string) string {
	switch m {
	case ASCII:
		return typing().Replace(key)
	case Box:
		return boxing().Replace(key)
	case Braille, Octant, Sextant, Quadrant, HalfBlock, Block:
	}
	return key
}

var (
	typing = sync.OnceValue(func() *strings.Replacer {
		pairs := []string{"▄", "_", "▀", "\"", "┃", typed.stemsUp[thickStem][thickStem], "│", "|", "━", "-", "╍╍", "- ", "··", "..", "·", ".", "•", "."}
		for i, s := range usual.shapes {
			pairs = append(pairs, s, typed.shapes[i])
		}
		for i, s := range usual.textures {
			pairs = append(pairs, s, typed.textures[i])
		}
		return strings.NewReplacer(pairs...)
	})
	boxing = sync.OnceValue(func() *strings.Replacer {
		return strings.NewReplacer("━·", "─┈", "━", "─", "╍", "╌", "··", "┈┈")
	})
)

// strokes are the characters of ASCII that [ASCII] draws lines with, and the dots that each
// looks like, two across and four down. Of those that are as close, the first is taken.
var strokes = [...]struct {
	glyph string
	dots  uint8
}{
	{"-", 0b00_00_11_00},
	{"-", 0b00_11_00_00},
	{"_", 0b11_00_00_00},
	{"\"", 0b00_00_00_11},
	{"|", 0b01_01_01_01},
	{"|", 0b10_10_10_10},
	{"/", 0b01_01_10_10},
	{"/", 0b01_10_10_10},
	{"/", 0b01_01_01_10},
	{"/", 0b00_01_10_00},
	{"/", 0b00_00_01_10},
	{"/", 0b01_10_00_00},
	{"\\", 0b10_10_01_01},
	{"\\", 0b10_01_01_01},
	{"\\", 0b10_10_10_01},
	{"\\", 0b00_10_01_00},
	{"\\", 0b00_00_10_01},
	{"\\", 0b10_01_00_00},
	{".", 0b01_00_00_00},
	{".", 0b10_00_00_00},
	{".", 0b00_01_00_00},
	{".", 0b00_10_00_00},
	{"'", 0b00_00_00_01},
	{"'", 0b00_00_00_10},
	{"'", 0b00_00_01_00},
	{"'", 0b00_00_10_00},
	{"'", 0b00_00_01_01},
	{"'", 0b00_00_10_10},
	{",", 0b01_01_00_00},
	{",", 0b10_10_00_00},
	{"^", 0b00_00_11_11},
	{":", 0b00_11_11_00},
	{"=", 0b11_00_11_00},
	{"=", 0b00_11_00_11},
	{"+", 0b01_11_01_01},
	{"+", 0b10_11_10_10},
	{"L", 0b11_01_01_01},
	{"J", 0b11_10_10_10},
	{"m", 0b11_11_00_00},
	{"#", 0b11_11_11_11},
	{"#", 0b11_11_11_00},
	{"#", 0b00_11_11_11},
}

// typedDots are the glyphs of each set of dots in [ASCII].
var typedDots = sync.OnceValue(func() []string {
	out := make([]string, 1<<8)
	out[0] = " "
	for set := 1; set < len(out); set++ {
		least := math.Inf(1)
		for _, s := range strokes {
			if far := unlike(uint8(set), s.dots); far < least {
				out[set], least = s.glyph, far
			}
		}
	}
	return out
})

// unlike returns how far the dots of a are from those of b, and the other way around.
func unlike(a, b uint8) float64 {
	sum := 0.0
	for _, by := range [...][2]uint8{{a, b}, {b, a}} {
		for from := by[0]; from != 0; from &= from - 1 {
			i := bits.TrailingZeros8(from)
			nearest := math.Inf(1)
			for to := by[1]; to != 0; to &= to - 1 {
				j := bits.TrailingZeros8(to)
				nearest = min(nearest, math.Hypot(float64(i%2-j%2), float64(i/2-j/2)))
			}
			sum += nearest * nearest
		}
	}
	return sum
}
