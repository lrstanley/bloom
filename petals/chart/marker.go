// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import "strconv"

// Marker is how a [Canvas] draws its dots. It decides how many dots fit in a
// cell, and how many colors a cell can show.
type Marker uint8

// Markers.
const (
	// Braille has 2×4 dots to a cell, in one color: ⡠⠔⠊. It's the finest, and
	// suits lines. The last color drawn in a cell is the one it shows. It needs
	// a font with braille, which nearly every terminal has or falls back to.
	Braille Marker = iota
	// Octant has 2×4 dots to a cell too, in up to two colors. Its dots have no
	// gaps, so lines and areas are solid. Its characters came with Unicode 16,
	// in 2024, and few fonts have them, so the terminal has to draw them itself.
	// Kitty 0.40, foot 1.20 and Ghostty do. Others show boxes in their place.
	//
	// Six of the shapes are drawn with a dot too many, because not all of these
	// terminals have a character for them. Four are single dots in a corner, so
	// bars look best with their sides at those of cells.
	Octant
	// Sextant has 2×3 dots to a cell, in up to two colors. It's from Unicode 13,
	// and more terminals draw it: also Alacritty, WezTerm and Windows Terminal.
	Sextant
	// Quadrant has 2×2 dots to a cell, in up to two colors: ▞▀▖.
	Quadrant
	// HalfBlock has 1×2 dots to a cell, each in its own color: ▄▀. Its dots
	// are about square.
	HalfBlock
	// Block has one dot to a cell: █. It works with any font.
	Block
	// Box has one dot to a cell, and draws lines with the characters that borders are made
	// of: ╭─╯. They go through the middle of their cells without gaps, and are as thin and
	// as sharp as the axes. It suits a few lines, each with a cell of its own. Areas and bars
	// are solid, as with [Block], and a dot is a •.
	Box
	// ASCII draws everything with the characters of a keyboard, for a serial console, a log
	// or an email: _.-'/. It has 2×4 dots to a cell, and picks the character that looks the
	// most like those in it, so a line keeps its slope. The axes, the grid, the bars, the
	// shapes and the legend are in ASCII too. Text and styles of yours stay as they are.
	ASCII
)

var markerNames = [...]string{"braille", "octant", "sextant", "quadrant", "half-block", "block", "box", "ascii"}

// Markers returns every marker, finest first, and then [Box] and [ASCII].
func Markers() []Marker {
	return []Marker{Braille, Octant, Sextant, Quadrant, HalfBlock, Block, Box, ASCII}
}

// String returns the marker's name, such as "half-block".
func (m Marker) String() string {
	if int(m) < len(markerNames) {
		return markerNames[m]
	}
	return "marker(" + strconv.Itoa(int(m)) + ")"
}

// Dots returns how many dots a cell has across and down.
func (m Marker) Dots() (across, down int) {
	switch m {
	case Sextant:
		return 2, 3
	case Quadrant:
		return 2, 2
	case HalfBlock:
		return 1, 2
	case Block, Box:
		return 1, 1
	case Braille, Octant, ASCII:
	}
	return 2, 4
}

// Glyph returns the character that shows a set of dots, such as "▞", for something that
// draws its cells itself. Each dot is a bit of set: bit 0 is the one at the top left, and
// they go on row by row. For no dots, it's a space.
func (m Marker) Glyph(set uint8) string {
	across, down := m.Dots()
	return m.glyphs()[int(set)&(1<<(across*down)-1)]
}

// glyphs returns the glyph of each set of dots. Bit 0 is the dot at the top
// left, and the bits go on row by row.
func (m Marker) glyphs() []string {
	switch m {
	case Octant:
		return octants
	case Sextant:
		return sextants
	case Quadrant:
		return quadrants
	case HalfBlock:
		return halves
	case Block, Box:
		return blocks
	case ASCII:
		return typedDots()
	case Braille:
	}
	return brailles
}

// solid reports whether the dots have no gaps between them, so that a cell full of them can
// have a second color behind some.
func (m Marker) solid() bool { return m != Braille && m != ASCII }

var (
	blocks    = []string{" ", "█"}
	halves    = []string{" ", "▀", "▄", "█"}
	quadrants = []string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}
	brailles  = func() []string {
		// Unicode numbers the dots down the left column, down the right one,
		// and then along the last row, which was added later.
		bits := [8]rune{0x01, 0x08, 0x02, 0x10, 0x04, 0x20, 0x40, 0x80}
		out := make([]string, 256)
		out[0] = " "
		for set := 1; set < len(out); set++ {
			r := rune(0x2800)
			for i, b := range bits {
				if set&(1<<i) != 0 {
					r |= b
				}
			}
			out[set] = string(r)
		}
		return out
	}()

	// Unicode has the sextants and the octants in the order of their sets, and
	// leaves out those that it had already.
	sextants = inOrder(64, 0x1fb00, map[int]string{0b010101: "▌", 0b101010: "▐"})
	octants  = func() []string {
		had := map[int]string{
			0b00000011: "\U0001fb82", 0b00111111: "\U0001fb85", 0b11000000: "▂", 0b11111100: "▆",
			// These are in newer ranges, which not every terminal with octants
			// draws. The nearest shape that they all do is in their place.
			0b00000001: "▘", 0b00000010: "▝", 0b01000000: "▖", 0b10000000: "▗",
			0b00010100: "\U0001cd0d", 0b00101000: "\U0001cd21",
		}
		for set, glyph := range quadrants {
			// Each dot of a quadrant is two octants, one above the other.
			top, bottom := set&0b11, set>>2
			had[top|top<<2|bottom<<4|bottom<<6] = glyph
		}
		return inOrder(256, 0x1cd00, had)
	}()
)

// inOrder returns the glyphs of n sets of dots. They're those from first on, in
// order, except for the ones in had, and those of no dots and of all.
func inOrder(n int, first rune, had map[int]string) []string {
	out := make([]string, n)
	for set := range out {
		glyph, ok := had[set]
		switch {
		case set == 0:
			glyph = " "
		case set == n-1:
			glyph = fullBlock
		case !ok:
			glyph = string(first)
			first++
		}
		out[set] = glyph
	}
	return out
}
