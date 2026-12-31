// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/petals/overlay/tour"
	tea "charm.land/bubbletea/v2"
)

// tourSteps holds the title and text the tour shows for each card.
var tourSteps = [...][2]string{
	{"Traffic", "Requests served each minute, live."},
	{"Latency", "How long the slowest 5% of requests take."},
	{"Errors", "Failed requests in the past hour."},
}

// newTour returns a tour that spotlights each card in turn. What it says decodes
// into place, as text runs from 0 to 1.
func newTour(text *anim.Value) *tour.Tour {
	var steps []tour.Step
	for i, s := range tourSteps {
		decode := fx.Decode{Seed: uint32(i)} //nolint:gosec // i is small.
		steps = append(steps, tour.Step{
			Target: cardID.Sub(i),
			Title:  s[0],
			Body: bloom.LayoutFunc(func(bloom.Context) bloom.Child {
				return bloom.Transition(text.Float(), bloom.Text(s[1]), decode)
			}),
			Before: func() tea.Cmd { return text.Play(0, 1) },
		})
	}
	return tour.New(steps...)
}
