// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fx

import (
	"image"
	"math"
	"testing"

	"bloomfx.dev/bloom/canvas"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// boxSurface returns a surface over a 6×4 rounded box with dots inside.
func boxSurface() *canvas.Surface {
	return textLayer("╭────╮\n│.  .│\n│.  .│\n╰────╯")
}

func TestPerimeter(t *testing.T) {
	t.Parallel()

	for _, size := range []image.Point{{6, 4}, {1, 3}, {4, 1}, {1, 1}, {2, 2}} {
		c := canvas.New(size.X, size.Y, ansi.GraphemeWidth)
		s := c.Layer(c.Bounds(), c.Bounds(), c, env, &canvas.Mixer{})
		seen := map[*uv.Cell]bool{}
		next := 0
		perimeter(s, func(cell *uv.Cell, i, n int) {
			if i != next || seen[cell] || i >= n {
				t.Fatalf("%v: cell %d of %d out of order or seen twice", size, i, n)
			}
			seen[cell] = true
			next++
		})
		w, h := size.X, size.Y
		want := w * h
		if w > 2 && h > 2 {
			want -= (w - 2) * (h - 2)
		}
		if next != want {
			t.Fatalf("%v: visited %d cells, want %d", size, next, want)
		}
	}

	// The edge is walked clockwise from the top-left corner. The cell after
	// the top row is below the top-right corner, and the last cell is below
	// the top-left corner.
	s := boxSurface()
	var order []*uv.Cell
	perimeter(s, func(c *uv.Cell, _, _ int) { order = append(order, c) })
	if order[6] != s.Cell(5, 1) || order[len(order)-1] != s.Cell(0, 1) {
		t.Fatal("the edge is not walked clockwise")
	}
}

func TestBorderEffectsChangeOnlyTheEdge(t *testing.T) {
	t.Parallel()

	for name, e := range map[string]Effect{
		"chase": Chase{From: red, To: blue},
		"pulse": Pulse{Color: red},
		"comet": Comet{Color: red},
		"lead":  Comet{Color: red, Lead: 3},
		"march": March{},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boxSurface()
			e.Apply(s, 0.4)
			// No cell inside the box has changed, and some of the edge has.
			fresh := boxSurface()
			w, h := s.Width(), s.Height()
			edge := 0
			for y := range h {
				for x := range w {
					if sameCell(s, fresh, x, y) {
						continue
					}
					if x > 0 && y > 0 && x < w-1 && y < h-1 {
						t.Fatalf("changed the cell inside at %d,%d: %+v", x, y, s.Cell(x, y))
					}
					edge++
				}
			}
			if edge == 0 {
				t.Fatal("changed nothing on the edge at t=0.4")
			}
			// The whole box looks the same at t=0 and t=1, so the loop does
			// not jump.
			a, b := boxSurface(), boxSurface()
			e.Apply(a, 0)
			e.Apply(b, 1)
			for y := range h {
				for x := range w {
					if !sameCell(a, b, x, y) {
						t.Fatalf("t=0 and t=1 differ at %d,%d", x, y)
					}
				}
			}
		})
	}
}

// sameCell reports whether cell x, y shows the same glyph in the same colors
// in a and b.
func sameCell(a, b *canvas.Surface, x, y int) bool {
	ca, cb := a.Cell(x, y), b.Cell(x, y)
	return ca.Content == cb.Content && rgba(a.Fg(ca)) == rgba(b.Fg(cb)) && rgba(a.Bg(ca)) == rgba(b.Bg(cb))
}

func TestComet(t *testing.T) {
	t.Parallel()

	// The edge is 16 cells, so at t=0.25 the head is at cell 4 of the top
	// row, with the tail fading behind it.
	s := boxSurface()
	Comet{Color: red, Length: 3}.Apply(s, 0.25)
	if got := rgba(s.Fg(s.Cell(4, 0))); got != rgba(red) {
		t.Fatalf("head is %v, want red", got)
	}
	if got := rgba(s.Fg(s.Cell(3, 0))); got == rgba(red) || got == rgba(white) {
		t.Fatalf("tail is %v, want a mix of red and white", got)
	}
	if got := rgba(s.Fg(s.Cell(5, 0))); got != rgba(white) {
		t.Fatalf("ahead of the head is %v, want the cell's own white", got)
	}
}

func TestCometLead(t *testing.T) {
	t.Parallel()

	// The head is at cell 4 of the top row. The cell after it is lit too, but
	// the one two ahead is where the lead ends.
	s := boxSurface()
	Comet{Color: red, Length: 3, Lead: 2}.Apply(s, 0.25)
	if got := rgba(s.Fg(s.Cell(4, 0))); got != rgba(red) {
		t.Fatalf("head is %v, want red", got)
	}
	if got := rgba(s.Fg(s.Cell(5, 0))); got == rgba(red) || got == rgba(white) {
		t.Fatalf("ahead of the head is %v, want a mix of red and white", got)
	}
	if got := rgba(s.Fg(s.Cell(5, 1))); got != rgba(white) {
		t.Fatalf("past the lead is %v, want the cell's own white", got)
	}

	// The head moves a tenth of a cell each step, so no cell's color jumps,
	// even when the tail and the lead are longer than the edge.
	for _, e := range []Comet{
		{Color: red, Length: 6, Lead: 2},
		{Color: red, Length: 100, Lead: 100},
	} {
		const steps = 160
		prev := boxSurface()
		e.Apply(prev, 0)
		for i := 1; i <= steps; i++ {
			next := boxSurface()
			e.Apply(next, float64(i)/steps)
			perimeter(next, func(c *uv.Cell, j, _ int) {
				perimeter(prev, func(p *uv.Cell, k, _ int) {
					if j != k {
						return
					}
					a, b := rgba(prev.Fg(p)), rgba(next.Fg(c))
					if d := math.Abs(float64(a.G) - float64(b.G)); d > 32 {
						t.Fatalf("%+v: cell %d jumps from %v to %v at step %d", e, j, a, b, i)
					}
				})
			})
			prev = next
		}
	}
}

func TestMarch(t *testing.T) {
	t.Parallel()

	s := boxSurface()
	March{Length: 1}.Apply(s, 0)
	if got := rowText(s, 0); got != "╭╌─╌─╮" {
		t.Fatalf("top edge is %q", got)
	}
	if got := s.Cell(5, 1).Content; got != "│" {
		t.Fatalf("right edge at index 6 is %q, want a solid line", got)
	}
	if got := s.Cell(5, 2).Content; got != "╎" {
		t.Fatalf("right edge at index 7 is %q, want a dashed line", got)
	}
}
