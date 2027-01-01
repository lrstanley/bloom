// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package camera

import "time"

// recent is how far back the speed of a pointer is measured, and rested how long it can be still
// before it has none.
const (
	recent = 80 * time.Millisecond
	rested = 50 * time.Millisecond
)

// Track is where a pointer was lately, to tell how fast it is when it lets go. The zero value is
// ready to use.
type Track struct {
	at [8]struct {
		when time.Time
		x    int
	}
	n int // how many there were
}

// Reset forgets where the pointer was.
func (t *Track) Reset() { t.n = 0 }

// Add says where the pointer is now.
func (t *Track) Add(x int, now time.Time) {
	p := &t.at[t.n%len(t.at)]
	p.when, p.x = now, x
	t.n++
}

// Speed returns how many cells a second the pointer moves now.
func (t *Track) Speed(now time.Time) float64 {
	if t.n == 0 {
		return 0
	}
	last := t.at[(t.n-1)%len(t.at)]
	if now.Sub(last.when) > rested {
		return 0
	}
	first := last
	for i := 2; i <= min(t.n, len(t.at)); i++ {
		p := t.at[(t.n-i)%len(t.at)]
		if now.Sub(p.when) > recent {
			break
		}
		first = p
	}
	past := now.Sub(first.when).Seconds()
	if past <= 0 {
		return 0
	}
	return float64(last.x-first.x) / past
}
