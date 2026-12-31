// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/overlay/tour"
)

// newTour returns the tour, which spotlights each part of the screen in turn.
func newTour() *tour.Tour {
	return tour.New(
		tour.Step{Target: paneTints, Title: "Tints", Text: "Every color is from a bubbletint theme. Click one to switch."},
		tour.Step{Target: paneActivity, Title: "Panes", Text: "Drag a title to move a pane. Double click to zoom."},
		tour.Step{Target: paneServices, Title: "Responsive", Text: "Narrow the terminal and panes collapse, lowest priority first."},
	).Tone(style.Info)
}
