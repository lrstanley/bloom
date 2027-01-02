// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"iter"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Spin holds the frames of a [Spinner]'s animation, which show in turn.
// Every frame is a row of cells of the same width, so what follows the
// spinner doesn't move. Make one with [NewSpin], or use one of the
// package's, such as [QuadGap] or [Scanner].
type Spin struct {
	// Every is how long each frame shows.
	Every time.Duration
	// Frames are the frames, in the order they show.
	Frames [][]Cell
}

// Cell is one cell of a [Spin]'s frame.
type Cell struct {
	// Glyph is the character the cell shows.
	Glyph string
	// Lit is how bright the cell is, from 0 to 1. At 1 it's the spinner's
	// color, and at 0 it's faded to [SpinnerStyles.Dim], as at the end of a
	// trail. Where colors can't be mixed, for example with 16 colors, it's
	// drawn in one of three steps: bold, plain or dim.
	Lit float64
}

// NewSpin returns a spin of frames, each shown for every. Each frame is
// split into its graphemes, and each grapheme becomes a fully lit [Cell].
// Frames narrower than the widest, as measured with [ansi.GraphemeWidth], are
// padded with spaces at the end:
//
//	feedback.NewSpin(100*time.Millisecond, "◐", "◓", "◑", "◒")
func NewSpin(every time.Duration, frames ...string) Spin {
	sp := Spin{Every: every, Frames: make([][]Cell, len(frames))}
	widest := 0
	for _, f := range frames {
		widest = max(widest, ansi.StringWidth(f))
	}
	for i, f := range frames {
		var cells []Cell
		for g := range graphemes(f, ansi.GraphemeWidth) {
			cells = append(cells, Cell{Glyph: g, Lit: 1})
		}
		for range widest - ansi.StringWidth(frames[i]) {
			cells = append(cells, Cell{Glyph: " ", Lit: 1})
		}
		sp.Frames[i] = cells
	}
	return sp
}

// graphemes yields each grapheme of s with its width in cells to method.
func graphemes(s string, method ansi.Method) iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		for s != "" {
			g, w := ansi.FirstGraphemeCluster(s, method)
			if g == "" || !yield(g, w) {
				return
			}
			s = s[len(g):]
		}
	}
}

// Len returns the number of frames.
func (sp Spin) Len() int { return len(sp.Frames) }

// Width returns the width in cells of the widest frame, as measured with
// [ansi.GraphemeWidth].
func (sp Spin) Width() int { return sp.WidthBy(ansi.GraphemeWidth) }

// WidthBy is [Spin.Width], as measured with method. In a component, that's the
// [bloom.Context.WidthMethod].
func (sp Spin) WidthBy(method ansi.Method) int {
	w := 0
	for _, f := range sp.Frames {
		w = max(w, frameWidth(f, method))
	}
	return w
}

func frameWidth(frame []Cell, method ansi.Method) int {
	w := 0
	for _, c := range frame {
		w += method.StringWidth(c.Glyph)
	}
	return w
}

// Period returns how long it takes to show every frame once.
func (sp Spin) Period() time.Duration { return sp.Every * time.Duration(len(sp.Frames)) }

// Index returns the index of the frame that shows after spinning for d.
// After the last frame it loops back to the first.
func (sp Spin) Index(d time.Duration) int {
	if len(sp.Frames) == 0 || sp.Every <= 0 || d <= 0 {
		return 0
	}
	return int((d / sp.Every) % time.Duration(len(sp.Frames)))
}

// Frame returns frame i, or nil for a spin without frames. An index past
// either end loops around.
func (sp Spin) Frame(i int) []Cell {
	if len(sp.Frames) == 0 {
		return nil
	}
	i %= len(sp.Frames)
	if i < 0 {
		i += len(sp.Frames)
	}
	return sp.Frames[i]
}

// Text returns the glyphs of frame i without styles. Use it to draw the spin
// in a style of your own, for example on a button's fill.
func (sp Spin) Text(i int) string {
	var sb strings.Builder
	for _, c := range sp.Frame(i) {
		sb.WriteString(c.Glyph)
	}
	return sb.String()
}

// lit sets how lit the cells of each frame of sp are, and returns sp. Frame
// i takes levels[i], and the levels repeat if there are more frames.
func lit(sp Spin, levels ...float64) Spin {
	for i, f := range sp.Frames {
		for j := range f {
			f[j].Lit = levels[i%len(levels)]
		}
	}
	return sp
}

// Spins one cell wide, made of glyphs that most terminal fonts have. With a
// [SpinnerStyles.Gradient], they change color over time.
var (
	// QuadGap is a gap that runs around a square of four dots: ⠴ ⠦ ⠖ ⠲. It's
	// the default. The square is in the middle of the braille cell, so it's
	// centered beside text, as are the other quads.
	QuadGap = NewSpin(120*time.Millisecond, "⠴", "⠦", "⠖", "⠲")
	// QuadPair is two dots that run around the same square as [QuadGap]:
	// ⠒ ⠰ ⠤ ⠆.
	QuadPair = NewSpin(120*time.Millisecond, "⠒", "⠰", "⠤", "⠆")
	// QuadDot is one dot that runs around the same square as [QuadGap]:
	// ⠂ ⠐ ⠠ ⠄.
	QuadDot = NewSpin(120*time.Millisecond, "⠂", "⠐", "⠠", "⠄")
	// QuadFill fills the same square as [QuadGap] a dot at a time, then
	// empties it: ⠂ ⠒ ⠲ ⠶ ⠴ ⠤ ⠄, then blank.
	QuadFill = NewSpin(110*time.Millisecond, "⠂", "⠒", "⠲", "⠶", "⠴", "⠤", "⠄", "⠀")
	// Dots is a few dots that run around the top three rows of a braille
	// cell: ⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏. It sits a little high beside text.
	Dots = NewSpin(80*time.Millisecond, "⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏")
	// Snake is a line of four dots that runs around a full braille cell:
	// ⡇ ⠏ ⠛ ⠹ ⢸ ⣰ ⣤ ⣆.
	Snake = NewSpin(80*time.Millisecond, "⡇", "⠏", "⠛", "⠹", "⢸", "⣰", "⣤", "⣆")
	// FullGap is a gap that runs around a full braille cell, the heaviest of
	// the braille spins: ⣾ ⣽ ⣻ ⢿ ⡿ ⣟ ⣯ ⣷.
	FullGap = NewSpin(80*time.Millisecond, "⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷")
	// Line is a line that turns, in plain ASCII: | / - \.
	Line = NewSpin(110*time.Millisecond, "|", "/", "-", `\`)
	// Arc is an arc that runs around a circle: ◜ ◠ ◝ ◞ ◡ ◟.
	Arc = NewSpin(100*time.Millisecond, "◜", "◠", "◝", "◞", "◡", "◟")
	// Bounce is a dot that falls down a braille cell and comes back up:
	// ⠁ ⠂ ⠄ ⡀ ⠄ ⠂.
	Bounce = NewSpin(120*time.Millisecond, "⠁", "⠂", "⠄", "⡀", "⠄", "⠂")
	// Pulse is a dot that grows and brightens, then shrinks and fades:
	// · • ● •.
	Pulse = lit(NewSpin(150*time.Millisecond, "·", "•", "●", "•"), 0.3, 0.65, 1, 0.65)
	// Clock is a quarter of a circle that goes around like the hand of a
	// clock: ◴ ◷ ◶ ◵.
	Clock = NewSpin(130*time.Millisecond, "◴", "◷", "◶", "◵")
	// Grow is a bar that rises and falls, brighter the taller it is:
	// ▁ ▂ ▃ ▄ ▅ ▆ ▇ █ ▇ ▆ ▅ ▄ ▃ ▂.
	Grow = lit(NewSpin(70*time.Millisecond, "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█", "▇", "▆", "▅", "▄", "▃", "▂"),
		0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1, 0.9, 0.8, 0.7, 0.6, 0.5, 0.4)
)

// Spins several cells wide, which move across their cells.
var (
	// Meter is a meter of three cells that fills and empties: ▱▱▱ ▰▱▱
	// ▰▰▱ ▰▰▰ ▰▰▱ ▰▱▱.
	Meter = NewSpin(140*time.Millisecond, "▱▱▱", "▰▱▱", "▰▰▱", "▰▰▰", "▰▰▱", "▰▱▱")
	// Points is a lit dot that steps along a row of three, with the other
	// two dim: ●∙∙ ∙●∙ ∙∙●.
	Points = points()
	// Ring is an arc that runs around a circle of braille two cells wide:
	// ⢎⠀ ⠎⠁ ⠊⠑ ⠈⠱ ⠀⡱ ⢀⡰ ⢄⡠ ⢆⡀.
	Ring = NewSpin(90*time.Millisecond, "⢎⠀", "⠎⠁", "⠊⠑", "⠈⠱", "⠀⡱", "⢀⡰", "⢄⡠", "⢆⡀")
	// Orbit is a dot that circles a ring of braille two cells wide, with a
	// tail fading behind it.
	Orbit = orbit()
)

// points makes [Points]: a lit dot that steps along a row of dim ones.
func points() Spin {
	sp := Spin{Every: 160 * time.Millisecond, Frames: make([][]Cell, 3)}
	for i := range sp.Frames {
		f := make([]Cell, 3)
		for j := range f {
			f[j] = Cell{Glyph: "∙", Lit: 0.25}
		}
		f[i] = Cell{Glyph: "●", Lit: 1}
		sp.Frames[i] = f
	}
	return sp
}

// orbitPath is the ring of braille dots that [Orbit] circles, clockwise from
// the top left. Each entry is a dot's x, from 0 to 3 across the two cells,
// then its y, from 0 to 3 down them.
var orbitPath = [...][2]int{
	{0, 0},
	{1, 0},
	{2, 0},
	{3, 0},
	{3, 1},
	{3, 2},
	{3, 3},
	{2, 3},
	{1, 3},
	{0, 3},
	{0, 2},
	{0, 1},
}

// brailleBit[x][y] is the bit for the dot at x, y in a braille cell. x is 0
// or 1, and y is 0 to 3.
var brailleBit = [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}

// orbit makes [Orbit]: a head and a tail of three dots on [orbitPath]. Each
// cell is as lit as the brightest dot in it.
func orbit() Spin {
	const tail = 3
	n := len(orbitPath)
	sp := Spin{Every: 80 * time.Millisecond, Frames: make([][]Cell, n)}
	for i := range n {
		var bits [2]rune
		var lits [2]float64
		for k := range tail + 1 {
			p := orbitPath[(i-k+n)%n]
			c := p[0] / 2
			bits[c] |= brailleBit[p[0]%2][p[1]]
			lits[c] = max(lits[c], 1-float64(k)/float64(tail+1))
		}
		f := make([]Cell, 2)
		for c := range f {
			f[c] = Cell{Glyph: string(0x2800 + bits[c]), Lit: lits[c]}
		}
		sp.Frames[i] = f
	}
	return sp
}

// Scanner returns a spin of a light that sweeps back and forth along a track
// of dots, with a fading trail behind it: ··•●····. It's width cells wide,
// and at least two.
func Scanner(width int) Spin {
	const trail = 3
	w := max(width, 2)
	n := 2 * (w - 1)
	sp := Spin{Every: 70 * time.Millisecond, Frames: make([][]Cell, n)}
	for i := range n {
		at, dir := i, 1
		if i >= w {
			at, dir = n-i, -1
		}
		f := make([]Cell, w)
		for x := range f {
			f[x] = Cell{Glyph: "·", Lit: 0}
		}
		for k := trail; k >= 1; k-- {
			if x := at - dir*k; x >= 0 && x < w {
				f[x] = Cell{Glyph: "•", Lit: 1 - float64(k)/float64(trail+1)}
			}
		}
		f[at] = Cell{Glyph: "●", Lit: 1}
		sp.Frames[i] = f
	}
	return sp
}

// waveBars are the bars of [Wave], from lowest to highest.
var waveBars = [...]string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// Wave returns a spin of bars that rise and fall like a level meter, in a
// wave that travels along them: ▂▄▆█▆▄▂▁. Taller bars are brighter. It's
// width cells wide, and at least one.
func Wave(width int) Spin {
	const n, length = 16, 8.0 // the number of frames, and the wavelength in cells
	w := max(width, 1)
	sp := Spin{Every: 70 * time.Millisecond, Frames: make([][]Cell, n)}
	for i := range n {
		f := make([]Cell, w)
		for x := range f {
			h := (math.Sin(2*math.Pi*(float64(i)/n-float64(x)/length)) + 1) / 2
			bar := int(math.Round(h * float64(len(waveBars)-1)))
			f[x] = Cell{Glyph: waveBars[bar], Lit: 0.3 + 0.7*h}
		}
		sp.Frames[i] = f
	}
	return sp
}

// Scramble returns a spin of braille that changes at random. Each cell
// changes on its own, and its brightness changes with it, so it twinkles.
// With a [SpinnerStyles.Gradient] that flows, it looks like colored static
// on a screen.
//
// It's width cells wide, and at least one. The frames are the same each
// time, so a test can compare them.
func Scramble(width int) Spin {
	var braille []string
	// Every braille character except the blank one.
	for r := rune(0x2801); r <= 0x28ff; r++ {
		braille = append(braille, string(r))
	}
	return scramble(width, braille)
}

// ScrambleOf returns a spin like [Scramble] that uses glyphs in place of
// braille. For example, use hex digits for something being computed, "01"
// for bits, or "▖▗▘▝▚▞" for noise. Glyphs that aren't one cell wide, as
// measured with [ansi.GraphemeWidth], and spaces are left out. If none are
// left, it returns [Scramble].
func ScrambleOf(width int, glyphs string) Spin {
	var gs []string
	for g, gw := range graphemes(glyphs, ansi.GraphemeWidth) {
		if gw == 1 && g != " " {
			gs = append(gs, g)
		}
	}
	if len(gs) == 0 {
		return Scramble(width)
	}
	return scramble(width, gs)
}

// scramble returns a spin width cells wide. In each frame, each cell's glyph
// is picked at random from glyphs, and its brightness is random too.
func scramble(width int, glyphs []string) Spin {
	const n = 32
	w := max(width, 1)
	sp := Spin{Every: 60 * time.Millisecond, Frames: make([][]Cell, n)}
	seed := uint32(0x9e3779b9)
	next := func() uint32 {
		// xorshift32 looks random enough, and gives the same frames
		// each time.
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return seed
	}
	for i := range n {
		f := make([]Cell, w)
		for x := range f {
			f[x] = Cell{
				Glyph: glyphs[next()%uint32(len(glyphs))], //nolint:gosec // a few glyphs.
				Lit:   0.4 + 0.6*float64(next()%1000)/999,
			}
		}
		sp.Frames[i] = f
	}
	return sp
}
