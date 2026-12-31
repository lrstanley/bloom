// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"fmt"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true. Bars and braille look like spinners to
// snapshot, which must not replace them.

// scenes returns functions for what's drawn. Time has to be faked while one is made and
// drawn.
func scenes() map[string]func() bloom.Child {
	laps := func(l Look) *Timer {
		s := NewStopwatch().Look(l).Title("Stopwatch").Boxed(true).Controls(true)
		s.Focus()
		s.Start()
		for _, d := range []int{65300, 48200, 71000} {
			time.Sleep(time.Duration(d) * time.Millisecond)
			s.Lap()
		}
		time.Sleep(30500 * time.Millisecond)
		return s
	}
	// at returns a countdown of a minute with left to go.
	at := func(l Look, left time.Duration) *Timer {
		c := New(time.Minute).Look(l).Title("Session").Controls(true)
		c.Start()
		time.Sleep(time.Minute - left)
		return c.Pause()
	}
	running := func(tm *Timer) *Timer { tm.Resume(); return tm }

	return map[string]func() bloom.Child{
		"laps":   func() bloom.Child { return laps(Digits) },
		"ring":   func() bloom.Child { return laps(Ring).Pause() },
		"calm":   func() bloom.Child { return running(at(Digits, 40*time.Second)) },
		"warn":   func() bloom.Child { return running(at(Digits, 12*time.Second)) },
		"danger": func() bloom.Child { return running(at(Ring, 5*time.Second)) },
		"paused": func() bloom.Child { return at(Digits, 40*time.Second).Boxed(true) },
		"done":   func() bloom.Child { return at(Digits, 0).Boxed(true) },
		"countdown": func() bloom.Child {
			paused, done := at(Inline, 12*time.Second), at(Inline, 0)
			return bloom.Column(running(at(Inline, 40*time.Second)), paused, done, New(time.Minute))
		},
		"expiries": func() bloom.Child {
			var out []bloom.Child
			for i, left := range []time.Duration{50 * time.Hour, 728 * time.Second, 42 * time.Second, 6 * time.Second, 0} {
				e := NewExpiry(time.Now().Add(left)).Lifetime(max(left*5/4, 15*time.Minute))
				if i%2 == 1 {
					e.Bar(feedback.LineBar)
				}
				out = append(out, e)
			}
			return bloom.Column(out...)
		},
	}
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for name, scene := range scenes() {
			for _, size := range [][2]int{{60, 14}, {44, 9}, {22, 6}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, depth, size[0], size[1]), func(t *testing.T) {
					inTime(t, func(t *testing.T) {
						snapshot.RequireEqual(t, tm.render(size[0], size[1], scene()), snapshot.WithSpinners(true))
					})
				})
			}
		}
	}
}
