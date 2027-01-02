// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package fx has cell effects: functions that transform the cells of a
// rendered node, or of the frame beneath a layer, by a progress value t.
//
// An [Effect] can be used in three places, and t means something different
// in each:
//
//   - In a transition, the effect is applied to the node's own cells. t runs
//     from 0, as the node starts to enter, to 1, when it is fully shown. At
//     1, a transition effect leaves the cells as they are.
//   - In a backdrop, the effect is applied to everything drawn beneath a
//     layer. t is the strength, which follows the layer's transition.
//   - In a box's border effects, the effect is applied to the box's frame,
//     which is its border, padding, and background. Effects made for borders,
//     such as [Chase], loop, and t is their phase.
//
// See the [documentation] for guides and examples. It is also available for
// LLMs and agents as [llms.txt].
//
// [documentation]: https://bloomfx.dev/
// [llms.txt]: https://bloomfx.dev/llms.txt
package fx

import (
	"image/color"
	"math"
	"strconv"

	"bloomfx.dev/bloom/canvas"
)

// Effect transforms the cells of a surface for progress t, from 0 to 1.
//
// Effects should be comparable values, as those in this package are, other
// than [Ease] and [Func]. The layout engine skips compositing a frame that is
// identical to the previous one, and it compares effects with == to decide
// that. An effect that is not comparable is assumed to change on every frame.
// So is an effect behind a pointer, because it can change in place.
type Effect interface {
	Apply(s *canvas.Surface, t float64)
}

// Mover is implemented by an effect that can move cells, such as [Fly] or
// [Slide]. An effect that changes cells where they are, such as [Fade], does
// not need it. Under reduced motion, set with anim.SetMotion, bloom fades a
// node instead of applying the effects that move it.
type Mover interface {
	Effect
	// Moves reports whether the effect moves cells.
	Moves() bool
}

// Moves reports whether e moves cells. It is true only if e is a [Mover]
// whose Moves method reports true.
func Moves(e Effect) bool {
	m, ok := e.(Mover)
	return ok && m.Moves()
}

// Moves implements [Mover].
func (Fly) Moves() bool { return true }

// Moves implements [Mover].
func (Slide) Moves() bool { return true }

// Moves implements [Mover].
func (Shake) Moves() bool { return true }

// Moves implements [Mover]. It reports true because rows jitter sideways.
func (Glitch) Moves() bool { return true }

// Moves implements [Mover]. It reports true because rows move apart.
func (Unfold) Moves() bool { return true }

// Moves implements [Mover]. It reports true because particles fly.
func (Burst) Moves() bool { return true }

// Moves implements [Mover]. It reports whether the wrapped effect
// moves cells.
func (e Stagger) Moves() bool { return e.Effect != nil && Moves(e.Effect) }

// Moves implements [Mover]. It reports whether the wrapped effect
// moves cells.
func (e Delay) Moves() bool { return e.Effect != nil && Moves(e.Effect) }

// Moves implements [Mover]. It reports whether the wrapped effect
// moves cells.
func (e Reverse) Moves() bool { return e.Effect != nil && Moves(e.Effect) }

// Moves implements [Mover]. It reports whether the wrapped effect
// moves cells.
func (e Ease) Moves() bool { return e.Effect != nil && Moves(e.Effect) }

// RowwiseEffect is implemented by an effect that changes each row by what is
// in that row alone. bloom can then apply it to only some of the rows, so that
// a frame in which little changed is drawn faster. Every other effect is
// applied to all of its rows again when anything beneath it or in its node
// changes, and for one on a node, the whole frame is drawn again.
//
// Such an effect draws a row from the cells of the row, those that
// [canvas.Surface.Under] returns for it, t, and the surface's Env. It can use
// the surface's Width and where in the row a cell is. It must not move cells to
// another row, set the surface's Offset, or look at which row it is on and how
// many there are. The surface can hold some of the rows alone, so its Height,
// and the Y of its Rect and Viewport, can be those of a part.
//
// An effect that embeds another has its methods too. If it embeds one that
// implements RowwiseEffect and isn't rowwise itself, it needs a Rowwise method
// that reports false.
type RowwiseEffect interface {
	Effect
	// Rowwise reports whether the effect changes each row by itself.
	Rowwise() bool
}

// Rowwise reports whether e changes each row by what is in that row alone. It
// is true for [Fade], [Dim], [Recolor], [Desaturate], a [Wipe] or [Shimmer]
// from the left or right, a [Delay], [Reverse] or [Ease] of an effect for which
// it is true, and a [RowwiseEffect] whose Rowwise method reports true. It is
// never true for an effect that moves cells (see [Moves]).
func Rowwise(e Effect) bool {
	// Package fx's own don't have the method, so that an effect that embeds one
	// doesn't get it by accident.
	switch e := e.(type) {
	case Fade, Dim, Recolor, Desaturate:
		return true
	case Wipe:
		return e.From == Left || e.From == Right
	case Shimmer:
		return e.From == Left || e.From == Right
	case Delay:
		return e.Effect == nil || Rowwise(e.Effect)
	case Reverse:
		return e.Effect == nil || Rowwise(e.Effect)
	case Ease:
		return e.Effect == nil || Rowwise(e.Effect)
	case RowwiseEffect:
		return e.Rowwise() && !Moves(e)
	}
	return false
}

// Func adapts a function to an [Effect].
type Func func(s *canvas.Surface, t float64)

// Apply implements [Effect].
func (f Func) Apply(s *canvas.Surface, t float64) { f(s, t) }

// Direction is a side or a corner of a node or of the screen, for example the
// side an effect starts from.
//
// Everything that takes a Direction documents what a corner means to it, and
// which default the zero value selects. For example, a front that sweeps
// across a node from a corner runs diagonally. It runs at 45 degrees as the
// terminal draws it, where a cell is twice as tall as it is wide.
type Direction uint8

const (
	_ Direction = iota // the default.

	// Bottom is the bottom side.
	Bottom
	// Top is the top side.
	Top
	// Left is the left side.
	Left
	// Right is the right side.
	Right
	// TopLeft is the top left corner.
	TopLeft
	// TopRight is the top right corner.
	TopRight
	// BottomLeft is the bottom left corner.
	BottomLeft
	// BottomRight is the bottom right corner.
	BottomRight
)

var directionNames = [...]string{
	"default", "bottom", "top", "left", "right", "top-left", "top-right", "bottom-left",
	"bottom-right",
}

// String returns the side or corner's name, such as "top-left".
func (d Direction) String() string {
	if int(d) < len(directionNames) {
		return directionNames[d]
	}
	return "direction(" + strconv.Itoa(int(d)) + ")"
}

// Vector returns the direction from d's side or corner toward the opposite
// one. Each axis is -1, 0, or 1, and y grows downward. For example, Left
// returns (1, 0) and BottomRight returns (-1, -1). The zero value has no
// direction and returns (0, 0).
func (d Direction) Vector() (dx, dy int) {
	switch d {
	case Bottom:
		return 0, -1
	case Top:
		return 0, 1
	case Left:
		return 1, 0
	case Right:
		return -1, 0
	case TopLeft:
		return 1, 1
	case TopRight:
		return -1, 1
	case BottomLeft:
		return 1, -1
	case BottomRight:
		return -1, -1
	}
	return 0, 0
}

// sweep measures how far a front has to travel to reach each cell of a w×h
// surface. The front starts at a side or corner and travels to the
// opposite one.
//
// The distance along the direction of travel is counted in steps. From a
// side, each cell is one step. From a corner, a column is one step and a row
// is two, so the front runs at 45 degrees as the terminal draws it. A lane is
// a line of cells that the front reaches one after another.
//
// lx and ly are a cell's column and row, counted from the side or corner the
// sweep starts at. Effects that measure in columns, with a row counting as
// two, convert steps with cols and lanes with laneCols.
type sweep struct {
	dx, dy, w, h int
	ax, ay       int // along = ax*lx + ay*ly
	px, py       int // lane = px*lx + py*ly

	// cols is how many columns wide a step is, and laneCols how many columns
	// wide a lane is. From a corner, both are already counted in columns.
	cols, laneCols float64
}

func newSweep(d Direction, w, h int) sweep {
	s := sweep{w: w, h: h}
	s.dx, s.dy = d.Vector()
	switch {
	case s.dx != 0 && s.dy != 0:
		s.ax, s.ay, s.px, s.py = 1, 2, 1, -2
		s.cols, s.laneCols = 1, 1
	case s.dx != 0:
		s.ax, s.py = 1, 1
		s.cols, s.laneCols = 1, 2
	default:
		s.ay, s.px = 1, 1
		s.cols, s.laneCols = 2, 1
	}
	return s
}

// diagonal reports whether the sweep starts at a corner.
func (s sweep) diagonal() bool { return s.dx != 0 && s.dy != 0 }

// local returns x and y counted from the side or corner the sweep starts at.
func (s sweep) local(x, y int) (lx, ly int) {
	if s.dx < 0 {
		x = s.w - 1 - x
	}
	if s.dy < 0 {
		y = s.h - 1 - y
	}
	return x, y
}

// row returns the step and lane of the first cell of row y, and how much each
// changes from one cell of the row to the next. A loop over the row can then
// update both by adding.
//
// along is how many steps the cell is from the start, ax*lx + ay*ly. lane is
// the cell's lane, px*lx + py*ly. That is its column for a sweep from the top
// or bottom, its row for one from the left or right, and its diagonal for one
// from a corner.
func (s sweep) row(y int) (along, dAlong, lane, dLane int) {
	lx, ly := s.local(0, y)
	along, lane = s.ax*lx+s.ay*ly, s.px*lx+s.py*ly
	dAlong, dLane = s.ax, s.px
	if s.dx < 0 {
		dAlong, dLane = -dAlong, -dLane
	}
	return along, dAlong, lane, dLane
}

// steps returns how many steps the sweep takes to cover the surface, which is
// one more than the farthest cell's step.
func (s sweep) steps() int { return s.ax*(s.w-1) + s.ay*(s.h-1) + 1 }

// extent returns how far, in columns, the front travels from the start to
// the far side of the last cell.
func (s sweep) extent() float64 { return s.cols * float64(s.ax*s.w+s.ay*s.h) }

// mid returns the distance, in columns, from the start to the middle of a
// cell that is along steps away.
func (s sweep) mid(along int) float64 { return s.cols * (float64(along) + float64(s.ax+s.ay)/2) }

// laneMid returns the position across the front, in columns, of the middle of
// the cells in a lane.
func (s sweep) laneMid(lane int) float64 {
	return s.laneCols * (float64(lane) + float64(s.px+s.py)/2)
}

// lanes returns the lowest lane, and how many lanes there are.
func (s sweep) lanes() (lo, n int) {
	lo = min(s.px*(s.w-1), 0) + min(s.py*(s.h-1), 0)
	hi := max(s.px*(s.w-1), 0) + max(s.py*(s.h-1), 0)
	return lo, hi - lo + 1
}

// stride returns how many steps apart neighboring cells of a lane are.
func (s sweep) stride() int {
	if s.diagonal() {
		return 4
	}
	return 1
}

// recolor replaces the colors of every shown cell of s with the results of fg
// and bg. Each function is given the cell's current color, or the terminal's
// default if that is unset. A nil function leaves its color alone. If
// keepUnsetBg is set, unset backgrounds stay unset.
func recolor(s *canvas.Surface, fg, bg func(color.Color) color.Color, keepUnsetBg bool) {
	for _, c := range s.Cells() {
		if fg != nil {
			c.Style.Fg = fg(s.Fg(c))
		}
		if bg != nil && (c.Style.Bg != nil || !keepUnsetBg) {
			c.Style.Bg = bg(s.Bg(c))
		}
	}
}

// hash returns a well-mixed value in [0, 1) for a cell and seed.
func hash(x, y int, seed uint32) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9 //nolint:gosec // wrapping is fine for a hash.
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) / (1 << 53)
}

// stepSeed returns seed mixed with step, for a pattern that changes in steps.
func stepSeed(seed, step uint32) uint32 { return seed ^ step*0x9e3779b9 }

// flicker picks a glyph from glyphs, a string of one-byte glyphs, for the
// cell at x, y during step. The pick is always the same for the same seed.
func flicker(glyphs string, x, y int, seed, step uint32) string {
	i := int(hash(x, y, stepSeed(seed, step)) * float64(len(glyphs)))
	return glyphs[i : i+1]
}

// smoothstep eases k, from 0 to 1, in and out.
func smoothstep(k float64) float64 { return k * k * (3 - 2*k) }

// shades are the glyphs for a partly filled cell, from least to most filled.
var shades = [...]string{"░", "▒", "▓"}

func lerpInt(a, b int, t float64) int { return int(math.Round(float64(a) + float64(b-a)*t)) }
