// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package picture shows images: on their own with a caption, as a grid of
// thumbnails, and in a viewer to zoom into. For drawing with
// [bloomfx.dev/bloom.Image] only, no petal is needed.
//
//	m.photo = picture.New(img).Alt("The harbor at dawn").Caption("Harbor, 6:12")
//
// Place a [Picture] in a layout like any other child. The terminal draws it with
// Kitty graphics, iTerm2 images or Sixel, if it has one of them. Otherwise, it's
// drawn with half blocks. Where there are too few colors for those, the
// [Picture.Alt] text shows instead, so set one.
//
// Return [tea.RequestImageSupport] from the program's Init. The pictures then have
// their right size from the start.
//
// # Sizing
//
// [Picture.Sizing] sets how large a picture is in the room it has, and it follows
// when that room changes:
//
//   - [Fit] is as large as there's room for, except that a small image stays small.
//   - [Natural] is the image's own size, or smaller if there's no room for that.
//   - [Fill] stretches the image to all of the room.
//   - [Crop] covers all of the room, and cuts off what sticks out.
//
// [Picture.Max] limits the room.
//
// # Files
//
// A [Loader] reads images from files once they're in sight, a few at a time, and
// turns photos the right way up. Until then, the picture's Alt text shows, and if
// it can't be read, why:
//
//	m.loader = picture.NewLoader(os.DirFS(dir))
//	m.photo = m.loader.Open("harbor.jpg")
//
//	// in Update, after the model has handled msg
//	cmd, _ := m.loader.Update(msg, m.ui.Frame())
//
// Files can come from anywhere, so one that is too large (see [Loader.Limits]),
// damaged, or slow gives an error. [Loader.Load] makes pictures from anything else,
// such as a download.
//
// A large image is kept no larger than it's shown, up to a power of 2, and is read
// again to show it larger. [Picture.Pixels] sets the size of an image ahead, so
// that the layout doesn't move once it's read.
//
// # Viewer
//
// A [Viewer] shows a picture to look at closely. The wheel zooms around the
// pointer, dragging moves the image, and a double click goes to its actual size and
// back. The zoom level is in the corner. The keys do the same (see [ViewerKeyMap]):
//
//	viewer.zoom-in      +      zoom in (also =)
//	viewer.zoom-out     -      zoom out (also _)
//	viewer.fit          0      show all of the image
//	viewer.actual-size  1      show a pixel of the image as a pixel of the screen
//	viewer.left         left   pan (also h)
//	viewer.right        right  pan (also l)
//	viewer.up           up     pan (also k)
//	viewer.down         down   pan (also j)
//
// An arrow that has nothing more to show is left to the program, for example to go
// to the next picture:
//
//	bloom.Auto(m.viewer).Keys(key.Do(m.keys.Next, m.next)) // also right
//
// Where the terminal draws the image, each step of zooming or panning sends the part
// in sight again, which can take a megabyte or more. Over a slow connection, drop
// some of the steps with [bloomfx.dev/bloom.ThrottleMouse], or use
// [Picture.HalfBlocks].
//
// # Thumbnails
//
// [Thumbnails] are a grid of pictures to move through and open. They come from the
// same pictures that a Viewer shows:
//
//	m.grid = picture.NewThumbnails(m.photos...).OnOpen(func(msg picture.OpenMsg) tea.Cmd {
//		m.viewer.Show(msg.Picture)
//		return m.viewer.Focus()
//	})
//
// Its keys are these (see [ThumbnailsKeyMap]):
//
//	thumbnails.left       left    move (also h)
//	thumbnails.right      right   move (also l)
//	thumbnails.up         up      move (also k)
//	thumbnails.down       down    move (also j)
//	thumbnails.page-up    pgup    move by as many rows as show
//	thumbnails.page-down  pgdown  move by as many rows as show
//	thumbnails.first      home    go to the first (also g)
//	thumbnails.last       end     go to the last (also G)
//	thumbnails.open       enter   open the selected one, as a double click does
//
// # Effects
//
// The pixels that a terminal draws are out of reach of effects: a picture stays
// bright beneath a dimmed backdrop. [Picture.HalfBlocks] draws one with half blocks
// in any terminal, which effects work on (see [bloomfx.dev/bloom.Picture]).
//
// [tea.RequestImageSupport]: https://pkg.go.dev/charm.land/bubbletea/v2#RequestImageSupport
package picture
