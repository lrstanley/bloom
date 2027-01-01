// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import "bloomfx.dev/bloom/style"

// Range is a part of the data that stands out, such as the header of a file.
type Range struct {
	// From is the offset of the first byte, and To that of the one after the last.
	From, To int
	// Label says what the part is. The view shows it while the cursor is there.
	Label string
	Tone  style.Tone
}

func (r *Range) has(off int) bool { return off >= r.From && off < r.To }

// Ranges sets the parts that stand out. Where they overlap, the later one is on top, so give
// a part after what it's in. The ] and [ keys go from one to the next.
func (v *View) Ranges(rs ...Range) *View { v.ranges = rs; return v }

// RangeAt returns the range that the byte at an offset is in, which is the last of those
// given to [View.Ranges]. ok is false if it's in none.
func (v *View) RangeAt(offset int) (r Range, ok bool) {
	for i := len(v.ranges) - 1; i >= 0; i-- {
		if v.ranges[i].has(offset) {
			return v.ranges[i], true
		}
	}
	return Range{}, false
}

// toRange goes to where the next range after the cursor starts, or the one before it, around
// the ends of the data.
func (v *View) toRange(next bool) {
	n := len(v.data)
	to, least := v.at, n
	for _, r := range v.ranges {
		if r.From < 0 || r.From >= min(r.To, n) {
			continue
		}
		away := r.From - v.at
		if !next {
			away = -away
		}
		if away = (away - 1 + n) % n; away < least {
			to, least = r.From, away
		}
	}
	v.Go(to)
}
