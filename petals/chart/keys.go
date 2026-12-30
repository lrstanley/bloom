// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"slices"

	"bloomfx.dev/bloom/key"
)

// PlotKeyMap holds the keys a [Plot] handles while it has focus.
type PlotKeyMap struct {
	// Prev and Next move the crosshair to the data before and after it, and
	// First and Last to the ends.
	Prev, Next, First, Last key.Binding
	// SeriesUp and SeriesDown go through the series in the legend, and bring
	// each to the front. Toggle hides that series, or shows it again. They're
	// left to the nodes around the plot unless it has a legend.
	SeriesUp, SeriesDown, Toggle key.Binding
	// Pick runs [Plot.OnPick] with the data at the crosshair.
	Pick key.Binding
	// Clear takes the crosshair and the mark in the legend away.
	Clear key.Binding
}

// DefaultPlotKeyMap returns left and right, and h and l, to move the crosshair,
// home and end to go to the ends, up and down, and k and j, to go through the
// legend, space to hide or show a series, enter to pick, and esc to clear.
func DefaultPlotKeyMap() PlotKeyMap {
	return PlotKeyMap{
		Prev:       key.New("plot.prev", "previous", "left", "h").WithGroup("move").WithOrder(-1),
		Next:       key.New("plot.next", "next", "right", "l").WithGroup("move").WithOrder(-1),
		First:      key.New("plot.first", "first", "home").WithSecondary(),
		Last:       key.New("plot.last", "last", "end").WithSecondary(),
		SeriesUp:   key.New("plot.series-up", "previous series", "up", "k").WithGroup("series"),
		SeriesDown: key.New("plot.series-down", "next series", "down", "j").WithGroup("series"),
		Toggle:     key.New("plot.toggle", "show or hide series", "space"),
		Pick:       key.New("plot.pick", "pick", "enter"),
		Clear:      key.New("plot.clear", "clear", "esc").WithSecondary(),
	}
}

// usual reports whether the keys that move are the default ones, rather than
// chosen by the program or the user.
func (km *PlotKeyMap) usual() bool {
	def := DefaultPlotKeyMap()
	return slices.Equal(km.Prev.Keys, def.Prev.Keys) && slices.Equal(km.Next.Keys, def.Next.Keys) &&
		slices.Equal(km.SeriesUp.Keys, def.SeriesUp.Keys) && slices.Equal(km.SeriesDown.Keys, def.SeriesDown.Keys)
}

// Registered so that a [key.Map] knows the plot's IDs.
var _ = key.Register(DefaultPlotKeyMap())
