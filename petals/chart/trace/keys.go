// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import "bloomfx.dev/bloom/key"

// KeyMap holds the chart's keys.
type KeyMap struct {
	// Left and Right go to the span before or after in the same row, and Up and Down to the
	// nearest one in the row above or below.
	Left, Right, Up, Down key.Binding
	// Caller goes to the span that made the one under the cursor.
	Caller key.Binding
	// NextSlowest and PrevSlowest go through the calls by how long they worked themselves.
	NextSlowest, PrevSlowest key.Binding
	// NextSame and PrevSame go to the same call when it repeats.
	NextSame, PrevSame key.Binding

	// Open zooms to the span under the cursor. If it's in sight as large as it can be, the
	// span is opened. Back goes back to what was in sight before.
	Open, Back key.Binding
	// ZoomIn and ZoomOut zoom around the cursor, and Whole brings all of the trace into sight.
	ZoomIn, ZoomOut, Whole key.Binding
	// PanLeft and PanRight go through time, and Start and End to where the trace starts
	// and ends.
	PanLeft, PanRight, Start, End key.Binding
	// Fold folds or unfolds the lane of the cursor, or with [Waterfall], the span.
	Fold key.Binding
}

// DefaultKeyMap returns the arrows or h, j, k and l to go from span to span, and w, a, s and d to
// zoom and move, as in other tools for traces.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:        key.New("trace.left", "previous", "left", "h").WithHelp("←").WithGroup("span").WithOrder(-1),
		Right:       key.New("trace.right", "next", "right", "l").WithHelp("→").WithGroup("span").WithOrder(-1),
		Up:          key.New("trace.up", "up", "up", "k").WithHelp("↑").WithGroup("span").WithOrder(-1),
		Down:        key.New("trace.down", "down", "down", "j").WithHelp("↓").WithGroup("span").WithOrder(-1),
		Caller:      key.New("trace.caller", "caller", "c"),
		NextSlowest: key.New("trace.next-slowest", "slowest", "n"),
		PrevSlowest: key.New("trace.prev-slowest", "previous slowest", "N").WithSecondary(),
		NextSame:    key.New("trace.next-same", "next same call", ".").WithSecondary(),
		PrevSame:    key.New("trace.prev-same", "previous same call", ",").WithSecondary(),
		Open:        key.New("trace.open", "zoom to", "enter"),
		Back:        key.New("trace.back", "back", "backspace"),
		ZoomIn:      key.New("trace.zoom-in", "zoom in", "w", "+", "=").WithGroup("zoom"),
		ZoomOut:     key.New("trace.zoom-out", "zoom out", "s", "-", "_").WithGroup("zoom"),
		Whole:       key.New("trace.whole", "all of it", "0"),
		PanLeft:     key.New("trace.pan-left", "move earlier", "a", "shift+left", "H").WithGroup("move"),
		PanRight:    key.New("trace.pan-right", "move later", "d", "shift+right", "L").WithGroup("move"),
		Start:       key.New("trace.start", "start", "home", "g").WithSecondary(),
		End:         key.New("trace.end", "end", "end", "G").WithSecondary(),
		Fold:        key.New("trace.fold", "fold", "space"),
	}
}

// Registered so that a [key.Map] knows the chart's IDs.
var _ = key.Register(DefaultKeyMap())
