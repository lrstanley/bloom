// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{100, 30}, {60, 20}, {44, 14}} {
		for _, pointed := range []string{"", "FR"} {
			widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := New(Country{Code: "FR", Value: 10}, Country{Code: "US", Value: 30}).SetID("world").
					SetPlaces(
						Place{Lat: 52.4, Lon: 4.9, Text: heart + " Amsterdam " + heart},
						Place{Lat: -33.9, Lon: 151.2, Text: "Sydney " + heart},
					).
					Caption(heart + " visits that have a long caption " + heart).
					Format(func(v float64) string { return strconv.Itoa(int(v)) + heart })
				if pointed != "" {
					m.Focus()
					m.SetCursor(pointed)
				}
				return func() bloom.Child { return m }, nil
			})
		}
	}
}
