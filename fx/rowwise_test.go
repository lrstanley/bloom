// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fx

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"bloomfx.dev/bloom/canvas"
	"github.com/charmbracelet/x/ansi"
)

// mine is an effect that says whether it's rowwise, and whether it moves cells.
type mine struct {
	Func

	rowwise, moves bool
}

func (e mine) Rowwise() bool { return e.rowwise }
func (e mine) Moves() bool   { return e.moves }

func TestRowwise(t *testing.T) {
	t.Parallel()

	tests := []struct {
		e    Effect
		want bool
	}{
		{Fade{}, true},
		{Dim{Amount: 0.4}, true},
		{Recolor{Fg: red, Bg: blue, Amount: 0.4}, true},
		{Desaturate{Amount: 0.8}, true},
		{Wipe{From: Left}, true},
		{Wipe{From: Right}, true},
		{Wipe{From: Top}, false},
		{Wipe{}, false},
		{Shimmer{From: Left}, true},
		{Shimmer{From: Right, Color: red, Width: 3}, true},
		{Shimmer{From: BottomLeft}, false},
		{Shimmer{}, false},
		{Delay{Effect: Fade{}, From: 0.2, To: 0.9}, true},
		{Delay{Effect: Dissolve{}}, false},
		{Reverse{Effect: Wipe{From: Left}}, true},
		{Reverse{Effect: Slide{}}, false},
		{Ease{Effect: Delay{Effect: Dim{Amount: 1}}, Easing: func(t float64) float64 { return t * t }}, true},
		{Ease{Effect: Wipe{}}, false},
		{Delay{}, true},
		{Stagger{Effect: Fade{}}, false},
		{Slide{From: Left}, false},
		{Typewriter{}, false},
		{Func(Dim{Amount: 1}.Apply), false},
		{mine{Func(Dim{Amount: 1}.Apply), true, false}, true},
		{mine{Func(Dim{Amount: 1}.Apply), false, false}, false},
		{mine{Func(Slide{From: Left}.Apply), true, true}, false},
		{struct{ Dim }{}, false}, // it could have an Apply of its own
		{nil, false},
	}
	const text = "\x1b[31;44mab 世\x1b[m cd\n世界 \x1b[1mefg\x1b[m \n\x1b[42m        \x1b[m\nxyz 世 1"
	const under = "........\n世\x1b[41m ab世\x1b[m.\n 世界世.\n\x1b[32;45mabcdefgh\x1b[m"
	size := image.Rect(0, 0, 8, 4)
	// draw applies e to the rows of text, n at a time.
	draw := func(e Effect, at float64, n int) string {
		frame, mixer := canvas.Parse(under, ansi.GraphemeWidth), &canvas.Mixer{}
		lines := strings.Split(text, "\n")
		for y := 0; y < len(lines); y += n {
			rows := canvas.New(size.Dx(), n, ansi.GraphemeWidth)
			rows.Blit(canvas.Parse(strings.Join(lines[y:y+n], "\n"), ansi.GraphemeWidth), rows.Bounds(), rows.Bounds())
			s := rows.Layer(image.Rect(0, y, size.Max.X, y+n), size, frame, env, mixer)
			e.Apply(s, at)
			frame.Composite(s, size)
		}
		return frame.Render()
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%T%+v", tt.e, tt.e), func(t *testing.T) {
			t.Parallel()

			if got := Rowwise(tt.e); got != tt.want {
				t.Fatalf("Rowwise = %t, want %t", got, tt.want)
			}
			for at := 0.0; tt.want && at <= 1; at += 0.05 {
				if got, want := draw(tt.e, at, 1), draw(tt.e, at, size.Dy()); got != want {
					t.Errorf("at %.2f, a row at a time it draws\n%s\nwant\n%s", at, got, want)
				}
			}
		})
	}
}
