// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"time"
)

// perf measures frames. It shows the average of each half second, so that the
// numbers can be read.
type perf struct {
	since time.Time // when the current half second began
	views int       // frames made in it
	spent time.Duration

	frame time.Duration // what making a frame took, in the last half second
	rate  int           // frames a second
}

// framed records a frame that took d.
func (p *perf) framed(d time.Duration) {
	p.views++
	p.spent += d
	if past := time.Since(p.since); past >= time.Second/2 {
		p.frame = p.spent / time.Duration(p.views)
		p.rate = int(float64(p.views)/past.Seconds() + 0.5)
		p.since, p.views, p.spent = time.Now(), 0, 0
	}
}

// ms formats d in milliseconds.
func ms(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
}
