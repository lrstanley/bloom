// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"github.com/charmbracelet/x/ansi"
)

const (
	// samples is the most lines that are read for a row of dots. More would hardly
	// change what most of them have in common.
	samples = 8
	// tabStop is how far apart the tab stops of a [bloom.Buffer] are.
	tabStop = 4
)

// shape is the text in dots, and what they were made for.
type shape struct {
	of   shapeOf
	dots []bool // row by row
	ink  []int  // for a row of dots, how many of its lines have something at each
}

type shapeOf struct {
	rev          uint64
	first, per   int // the line of the first row of dots, and how many lines a row has
	across, down int // in dots
	columns      int
	method       ansi.Method
	buf          *bloom.Buffer
}

// make fills in the dots of the text for of, unless they're the same as before.
func (s *shape) make(of shapeOf) {
	if of == s.of {
		return
	}
	s.of = of
	n := of.across * of.down
	s.dots = slices.Grow(s.dots[:0], n)[:n]
	s.ink = slices.Grow(s.ink[:0], of.across)[:of.across]
	clear(s.dots)
	// The lines that are read depend only on how many share a row. So while a log
	// grows, the rows that are there stay as they are.
	step := max((of.per+samples-1)/samples, 1)
	for y := range of.down {
		clear(s.ink)
		lines, from := 0, of.first+y*of.per
		for l := from; l < min(from+of.per, of.buf.Len()); l += step {
			if s.scan(of.buf.Line(l)) {
				lines++
			}
		}
		// Blank lines don't count, or a few lines between many of them wouldn't show.
		for x, ink := range s.ink {
			s.dots[y*of.across+x] = ink > 0 && 2*ink >= lines
		}
	}
}

// scan adds a line to the ink, and reports whether there's anything in it but
// spaces. It reads only as far as the map shows, however long the line is.
func (s *shape) scan(line string) (inked bool) {
	last := -1 // the last dot with ink
	fill := func(col, w int) {
		x := col * s.of.across / s.of.columns
		for end := (min(col+w, s.of.columns) - 1) * s.of.across / s.of.columns; x <= end; x++ {
			if x > last {
				s.ink[x]++
				last = x
			}
		}
		inked = true
	}
	var state byte
	for col, i := 0, 0; i < len(line) && col < s.of.columns; {
		if state == ansi.NormalState {
			switch b := line[i]; {
			case b == '\t':
				col += tabStop - col%tabStop
				i++
				continue
			case b == ' ':
				col++
				i++
				continue
			case b > ' ' && b < 0x7f && (i+1 == len(line) || line[i+1] < 0x80): // no accent follows
				fill(col, 1)
				col++
				i++
				continue
			}
		}
		decode := ansi.DecodeSequence[string]
		if s.of.method == ansi.WcWidth {
			decode = ansi.DecodeSequenceWc[string]
		}
		seq, w, n, next := decode(line[i:], state, nil)
		if w > 0 && strings.TrimSpace(seq) != "" {
			fill(col, w)
		}
		col, i, state = col+w, i+max(n, 1), next
	}
	return inked
}
