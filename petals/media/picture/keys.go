// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import "bloomfx.dev/bloom/key"

// ViewerKeyMap holds the keys that a [Viewer] handles while it has focus.
type ViewerKeyMap struct {
	// ZoomIn and ZoomOut zoom around the middle.
	ZoomIn, ZoomOut key.Binding
	// Fit shows all of the image. ActualSize shows a pixel of it as a pixel of the
	// screen.
	Fit, ActualSize key.Binding
	// Left, Right, Up and Down pan. If there's no more of the image on that side,
	// the key is left to the program, for example to go to the next image.
	Left, Right, Up, Down key.Binding
}

// DefaultViewerKeyMap returns + and - to zoom, 0 to fit, 1 for the actual size,
// and the arrows or h, j, k and l to pan.
func DefaultViewerKeyMap() ViewerKeyMap {
	return ViewerKeyMap{
		ZoomIn:     key.New("viewer.zoom-in", "zoom", "+", "=").WithHelp("+/-"),
		ZoomOut:    key.New("viewer.zoom-out", "zoom out", "-", "_").WithSecondary(),
		Fit:        key.New("viewer.fit", "fit", "0"),
		ActualSize: key.New("viewer.actual-size", "actual size", "1"),
		Left:       key.New("viewer.left", "pan", "left", "h").WithHelp("←↓↑→"),
		Right:      key.New("viewer.right", "pan right", "right", "l").WithSecondary(),
		Up:         key.New("viewer.up", "pan up", "up", "k").WithSecondary(),
		Down:       key.New("viewer.down", "pan down", "down", "j").WithSecondary(),
	}
}

// ThumbnailsKeyMap holds the keys that [Thumbnails] handle while they have focus.
type ThumbnailsKeyMap struct {
	// Left and Right move to the thumbnail before or after, also in another row.
	// Up and Down move by a row, and PageUp and PageDown by as many as show.
	Left, Right, Up, Down, PageUp, PageDown key.Binding
	// First and Last move to the first and last thumbnail.
	First, Last key.Binding
	// Open opens the selected thumbnail (see [Thumbnails.OnOpen]).
	Open key.Binding
}

// DefaultThumbnailsKeyMap returns the arrows or h, j, k and l, pgup, pgdown, home
// and end to move, and enter to open.
func DefaultThumbnailsKeyMap() ThumbnailsKeyMap {
	return ThumbnailsKeyMap{
		Left:     key.New("thumbnails.left", "move", "left", "h").WithHelp("←↓↑→"),
		Right:    key.New("thumbnails.right", "move right", "right", "l").WithSecondary(),
		Up:       key.New("thumbnails.up", "move up", "up", "k").WithSecondary(),
		Down:     key.New("thumbnails.down", "move down", "down", "j").WithSecondary(),
		PageUp:   key.New("thumbnails.page-up", "page up", "pgup").WithSecondary(),
		PageDown: key.New("thumbnails.page-down", "page down", "pgdown").WithSecondary(),
		First:    key.New("thumbnails.first", "first", "home", "g").WithSecondary(),
		Last:     key.New("thumbnails.last", "last", "end", "G").WithSecondary(),
		Open:     key.New("thumbnails.open", "open", "enter"),
	}
}

// Registered so that a [key.Map] knows the IDs of the bindings.
var (
	_ = key.Register(DefaultViewerKeyMap())
	_ = key.Register(DefaultThumbnailsKeyMap())
)
