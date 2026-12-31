// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestMouse(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		id := r.tour.ID()
		at := func(want int) {
			t.Helper()
			if got := r.tour.Index(); got != want {
				t.Fatalf("at %d, want %d", got, want)
			}
		}
		r.run(r.tour.Start())
		r.click(id.Sub("next"))
		at(1)
		r.click(id.Sub("back"))
		at(0)

		// The page gets no clicks.
		r.click("list")
		at(0)
		if r.focus.Is("list") {
			t.Error("a click went through to the page")
		}

		// The last dot is that of the last step.
		dots, _ := r.ui.Frame().Rect(id.Sub("dots"))
		r.send(tea.MouseClickMsg{X: dots.Max.X - 2, Y: dots.Min.Y, Button: tea.MouseLeft})
		r.send(tea.MouseReleaseMsg{X: dots.Max.X - 2, Y: dots.Min.Y, Button: tea.MouseLeft})
		at(3)
		r.run(r.tour.Back())
		r.click(id.Sub("skip"))
		r.ended(2, false)
	})
}

func TestMouseBeacons(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, NewBeacons(steps()[1:]...))
		r.run(r.tour.Start())
		r.click(r.tour.beaconID(2))
		r.shows("Write a message", "┃Compose┃")
		r.click(r.tour.ID().Sub("skip"))
		r.hides("Write a message")
		r.click(r.tour.beaconID(1))
		r.click(r.tour.ID().Sub("next"))
		if got := r.tour.Seen(); len(got) != 1 || got[0] != 1 {
			t.Errorf("seen %v, want 1", got)
		}
	})
}

func TestWheel(t *testing.T) {
	inTime(t, func(t *testing.T) {
		all := steps()
		for range 5 {
			all[0].Text += all[0].Text
		}
		r := newRig(t, terminals()["nocolor"], 40, 12, New(all...))
		r.run(r.tour.Start())
		r.shows("Welcome to Mail")
		at := r.rect()
		r.send(tea.MouseWheelMsg{X: at.Min.X + 4, Y: at.Min.Y + 2, Button: tea.MouseWheelDown})
		r.hides("Welcome to Mail")
	})
}
