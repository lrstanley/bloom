// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"fmt"
	"testing"

	"getsteep.dev/steep/snapshot"
)

// TestLooks draws each kind of tour on each kind of terminal, in a few sizes.
func TestLooks(t *testing.T) {
	t.Parallel()
	news := []Step{
		{Target: "folders", Title: "Folders count", Items: []string{"Each shows how many messages are unread.", "Spam doesn't."}},
		{Title: "Search as you type"},
	}
	for name, open := range map[string]func() (*Tour, int){
		"spotlight": func() (*Tour, int) { return New(steps()...), 1 },
		"one-row":   func() (*Tour, int) { return New(steps()...), 3 },
		"centered":  func() (*Tour, int) { return New(steps()...), 0 },
		"whats-new": func() (*Tour, int) { return NewWhatsNew("What's new in 0.9", news...), 0 },
		"beacons":   func() (*Tour, int) { return NewBeacons(steps()[1:]...), -1 },
		"beacon":    func() (*Tour, int) { return NewBeacons(steps()[1:]...), 0 },
	} {
		for tname, tm := range terminals() {
			for _, size := range [][2]int{{84, 20}, {54, 16}, {30, 10}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", tname, name, size[0], size[1]), func(t *testing.T) {
					inTime(t, func(t *testing.T) {
						tour, at := open()
						r := newRig(t, tm, size[0], size[1], tour)
						r.run(tour.Start())
						if at >= 0 {
							r.run(tour.Go(at))
						}
						snapshot.RequireEqual(t, r.frame())
					})
				})
			}
		}
	}
}
