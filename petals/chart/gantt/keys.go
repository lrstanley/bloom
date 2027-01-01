// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import "bloomfx.dev/bloom/key"

// KeyMap holds the chart's own keys. Those that move the cursor from row to row and open the
// task under it are in a [bloomfx.dev/petals/collection.KeyMap], for [Model.RowKeyMap].
type KeyMap struct {
	// Left and Right go to the task before or after in the same row, if there's one, as with
	// [Compact]. Otherwise they scroll through time.
	Left, Right key.Binding
	// PageLeft and PageRight scroll by half of the time in sight.
	PageLeft, PageRight key.Binding
	// Today brings today into sight.
	Today key.Binding
	// ZoomIn shows less time in more detail, and ZoomOut more time in less.
	ZoomIn, ZoomOut key.Binding
	// Earlier and Later move the task under the cursor by a day, and Shorten and Lengthen
	// move its end. They're bound only if the task can be moved (see [Model.Movable]).
	Earlier, Later, Shorten, Lengthen key.Binding
	// Cancel puts a task that's dragged back. It's bound only during a drag.
	Cancel key.Binding
}

// DefaultKeyMap returns the arrows or h and l to go through time, < and > to do so by half a
// page, t for today, + and - to zoom, shift with the arrows to move a task, and alt with them
// to move its end.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:      key.New("gantt.left", "earlier", "left", "h").WithHelp("←").WithGroup("time").WithOrder(-1),
		Right:     key.New("gantt.right", "later", "right", "l").WithHelp("→").WithGroup("time").WithOrder(-1),
		PageLeft:  key.New("gantt.page-left", "page earlier", "<").WithSecondary(),
		PageRight: key.New("gantt.page-right", "page later", ">").WithSecondary(),
		Today:     key.New("gantt.today", "today", "t"),
		ZoomIn:    key.New("gantt.zoom-in", "zoom in", "+", "=").WithGroup("zoom"),
		ZoomOut:   key.New("gantt.zoom-out", "zoom out", "-", "_").WithGroup("zoom"),
		Earlier:   key.New("gantt.earlier", "move earlier", "shift+left", "H").WithGroup("move task"),
		Later:     key.New("gantt.later", "move later", "shift+right", "L").WithGroup("move task"),
		Shorten:   key.New("gantt.shorten", "shorten", "alt+left").WithGroup("resize task"),
		Lengthen:  key.New("gantt.lengthen", "lengthen", "alt+right").WithGroup("resize task"),
		Cancel:    key.New("gantt.cancel", "cancel", "esc"),
	}
}

// Registered so that a [key.Map] knows the chart's IDs.
var _ = key.Register(DefaultKeyMap())
