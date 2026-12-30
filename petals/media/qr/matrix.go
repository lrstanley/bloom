// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr

import "math/bits"

// drawing is a matrix that's being made. fixed is where the patterns are that
// aren't data, which a mask doesn't change.
type drawing struct {
	*Matrix

	fixed []bool
}

// newDrawing draws the bytes of a code, with the patterns that a scanner finds it
// by. It has no mask yet.
func newDrawing(version int, level Level, data []byte) drawing {
	size := version*4 + 17
	d := drawing{
		Matrix: &Matrix{version: version, level: level, size: size, dark: make([]bool, size*size)},
		fixed:  make([]bool, size*size),
	}
	d.patterns()
	d.data(data)
	return d
}

// newMatrix draws the bytes of a code, with the mask that suits it best.
func newMatrix(version int, level Level, data []byte) *Matrix {
	d := newDrawing(version, level, data)
	best, least := 0, 0
	for mask := range masks {
		d.format(mask)
		d.mask(mask)
		if p := d.penalty(); mask == 0 || p < least {
			best, least = mask, p
		}
		d.mask(mask) // again, which undoes it
	}
	d.format(best)
	d.mask(best)
	return d.Matrix
}

// set draws a module of a pattern.
func (d drawing) set(x, y int, dark bool) {
	d.dark[y*d.size+x], d.fixed[y*d.size+x] = dark, true
}

// patterns draws what depends only on the version.
func (d drawing) patterns() {
	for i := range d.size { // the timing patterns, which count the modules
		d.set(6, i, i%2 == 0)
		d.set(i, 6, i%2 == 0)
	}
	last := d.size - 7
	d.rings(3, 3, 4)
	d.rings(last+3, 3, 4)
	d.rings(3, last+3, 4)
	at := d.alignments()
	for i, y := range at {
		for j, x := range at {
			// Three corners have a finder pattern instead.
			if end := len(at) - 1; (i > 0 || j > 0) && (i > 0 || j < end) && (i < end || j > 0) {
				d.rings(x, y, 2)
			}
		}
	}
	d.format(0) // to mark it as fixed
	if d.version >= 7 {
		v := withCheck(d.version, 12, 0x1F25)
		for i := range 18 {
			a, b := d.size-11+i%3, i/3
			d.set(a, b, v>>i&1 != 0)
			d.set(b, a, v>>i&1 != 0)
		}
	}
}

// rings draws a pattern of squares inside each other, reaching r modules from its
// middle, as far as it's in the code. A finder pattern has an r of 4, which takes in
// the light ring around it, and an alignment pattern has an r of 2. In both, the
// ring halfway out is light.
func (d drawing) rings(cx, cy, r int) {
	for y := max(cy-r, 0); y <= min(cy+r, d.size-1); y++ {
		for x := max(cx-r, 0); x <= min(cx+r, d.size-1); x++ {
			ring := max(x-cx, cx-x, y-cy, cy-y)
			d.set(x, y, ring != r/2 && ring != 4)
		}
	}
}

// alignments returns the rows, which are also the columns, that alignment patterns
// are centered on.
func (d drawing) alignments() []int {
	if d.version == 1 {
		return nil
	}
	n := d.version/7 + 2
	step := (d.version*8 + n*3 + 5) / (n*4 - 4) * 2
	at := make([]int, n)
	at[0] = 6
	for i := range n - 1 {
		at[n-1-i] = d.size - 7 - i*step
	}
	return at
}

// format draws the level and the mask, twice.
func (d drawing) format(mask int) {
	level := [...]int{L: 1, M: 0, Q: 3, H: 2}[d.level]
	v := withCheck(level<<3|mask, 10, 0x537) ^ 0x5412
	for i := range 15 {
		dark := v>>i&1 != 0
		// Around the finder pattern in the top left, but not on the timing
		// patterns.
		switch {
		case i < 6:
			d.set(8, i, dark)
		case i < 8:
			d.set(8, i+1, dark)
		case i == 8:
			d.set(7, 8, dark)
		default:
			d.set(14-i, 8, dark)
		}
		// Beside the other two.
		if i < 8 {
			d.set(d.size-1-i, 8, dark)
		} else {
			d.set(8, d.size-15+i, dark)
		}
	}
	d.set(8, d.size-8, true)
}

// withCheck returns v followed by n bits that a scanner checks it with, which are
// the remainder of dividing it by the polynomial poly.
func withCheck(v, n, poly int) int {
	rem := v << n
	for i := bits.Len(uint(rem)) - 1; i >= n; i-- { //nolint:gosec // it's positive
		if rem>>i&1 != 0 {
			rem ^= poly << (i - n)
		}
	}
	return v<<n | rem
}

// data draws the bytes of the code on the modules that aren't fixed. They go up
// and down in columns 2 modules wide, from the right.
func (d drawing) data(data []byte) {
	i, up := 0, true
	for right := d.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right-- // the column of the timing pattern is skipped
		}
		for n := range d.size {
			y := n
			if up {
				y = d.size - 1 - n
			}
			for x := right; x >= right-1; x-- {
				if at := y*d.size + x; !d.fixed[at] && i < len(data)*8 {
					d.dark[at] = data[i>>3]>>(7-i&7)&1 != 0
					i++
				}
			}
		}
		up = !up
	}
}

// masks report which modules of the data to flip.
var masks = [...]func(x, y int) bool{
	func(x, y int) bool { return (x+y)%2 == 0 },
	func(_, y int) bool { return y%2 == 0 },
	func(x, _ int) bool { return x%3 == 0 },
	func(x, y int) bool { return (x+y)%3 == 0 },
	func(x, y int) bool { return (x/3+y/2)%2 == 0 },
	func(x, y int) bool { return x*y%2+x*y%3 == 0 },
	func(x, y int) bool { return (x*y%2+x*y%3)%2 == 0 },
	func(x, y int) bool { return ((x+y)%2+x*y%3)%2 == 0 },
}

// mask flips the modules of a mask. Doing it again puts them back.
func (d drawing) mask(mask int) {
	flip := masks[mask]
	for y := range d.size {
		for x := range d.size {
			if at := y*d.size + x; !d.fixed[at] && flip(x, y) {
				d.dark[at] = !d.dark[at]
			}
		}
	}
}

// penalty returns how hard the code is to scan. Modules of one shade next to each
// other, what looks like a finder pattern, and more of one shade than the other
// all count.
func (d drawing) penalty() int {
	p, dark := 0, 0
	for i := range d.size {
		p += d.linePenalty(i*d.size, 1) + d.linePenalty(i, d.size)
	}
	for y := range d.size {
		for x := range d.size {
			at := y*d.size + x
			c := d.dark[at]
			if c {
				dark++
			}
			if x > 0 && y > 0 && c == d.dark[at-1] && c == d.dark[at-d.size] && c == d.dark[at-d.size-1] {
				p += 3
			}
		}
	}
	// 10 for every 5% away from half.
	total := d.size * d.size
	return p + max(dark*2-total, total-dark*2)*10/total*10
}

// linePenalty returns the penalty of a row or a column, which starts at a module
// and has the next one step after it.
func (d drawing) linePenalty(at, step int) int {
	const (
		window = 1<<11 - 1
		before = 0b00001011101 // a finder pattern after 4 light modules
		after  = 0b10111010000 // one before 4 light modules
	)
	p, run, last := 0, 0, 0
	for i := range d.size {
		bit := 0
		if d.dark[at+i*step] {
			bit = 1
		}
		if i > 0 && bit == last&1 {
			run++
		} else {
			run = 1
		}
		switch {
		case run == 5:
			p += 3
		case run > 5:
			p++
		}
		last = (last<<1 | bit) & window
		if i >= 10 && (last == before || last == after) {
			p += 40
		}
	}
	return p
}
