// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package treemap shows what takes up the most of a whole, such as the files on a disk,
// the packages in a binary or the resources of a cluster. Each item is a tile as large
// as its share, inside the tile of what it's in.
//
//	m.usage = treemap.New(treemap.Item{Text: "dutch/", Children: []treemap.Item{
//		{Text: "cache/", Children: caches},
//		{Text: "go.sum", Value: 18_400},
//	}}).Format(feedback.Bytes)
//
// The [Model] fills the room it's given. The arrows, or a click, move the cursor from
// tile to tile. Enter, a double click or the wheel zooms into one with items inside it,
// and backspace, the wheel or a click on the title goes back up.
//
// # Items
//
// An [Item] has a value, or children that add up to one. Its key is what the map knows
// it by, so the cursor and the zoom stay where they are when [Model.SetRoot] replaces
// the items. With [Model.Refresh], the tiles glide to their new sizes, so that a change
// can be followed.
//
// Items that would be too small to see are in one tile together, such as "12 more". It
// opens like any other, and shows them with all of the room to themselves. Those of
// a folder with thousands of files can take a few steps.
//
// [Model.Levels] sets how many levels show at once. What's in a tile that isn't large
// enough for it shows once it's zoomed into.
//
// # Looks
//
// [Model.Look] sets what the tiles are drawn with:
//
//	lines    ┬┤  lines between the tiles, joined where they meet
//	filled   █▊  tiles in their color, an eighth of a cell apart
//	soft     █▊  the same in quieter shades
//	boxes    ╭╮  a border around each tile, with an optional gap
//	cushion  ▀▄  tiles lit like pillows, whose shapes show the levels
//	compact  ▀▄  tiles in their color, with few labels, for small panes
//
// # Tilings
//
// [Model.Tiling] sets how the room is split:
//
//	squarified  about square, the largest first
//	sliced      columns, with rows in them, with columns in those
//	strips      rows of about square tiles, in the order of the items
//	icicle      a row for each level, each item below what it's in
//	jigsaw      pieces of a puzzle, in the order of the items
//
// # Colors
//
// By default, each item in the one zoomed into has a color of its own, which what's
// inside it has too. [Model.Color] can color them by their value or their
// [Item.Ratio] instead, along a [chart.Ramp]. An item with a [Item.Tone] always has that
// color, for example for its status.
//
// [Model.Gauge] fills each tile up to its ratio, like a tank. A disk is then as large as
// what it can hold, and as full as it is.
//
// # Labels
//
// A tile has its name and its value. As it gets smaller, they share a row, then the
// value goes, then the name is cut, and then it goes too. The whole label is then in
// a box beside the tile while it has the cursor or the pointer. [Model.Label] and
// [Model.Tip] change what's in either.
//
// # Beside other petals
//
// The map sends a [MoveMsg], a [ZoomMsg] and an [ActivateMsg], or runs [Model.OnMove],
// [Model.OnZoom] and [Model.OnActivate]. [Model.SetCursor] and [Model.Zoom] do the same
// from code, and send nothing, so a tree or breadcrumbs beside the map can follow it and
// lead it:
//
//	m.usage.OnZoom(func(e treemap.ZoomMsg) tea.Cmd { m.crumbs.SetCrumbs(crumbs(e.Path)...); return nil })
//	m.crumbs.OnGo(func(e nav.CrumbMsg[string]) tea.Cmd { return m.usage.Zoom(m.usage.Zoomed()[:e.Index]...) })
//
// # Keys
//
// While it has focus, the map handles these keys (see [KeyMap]):
//
//	treemap.left   left       move to the next tile that way (also h)
//	treemap.right  right      (also l)
//	treemap.up     up         (also k)
//	treemap.down   down       (also j)
//	treemap.first  home       go to the first tile (also g)
//	treemap.last   end        go to the last tile (also G)
//	treemap.open   enter      zoom into the item, or activate it
//	treemap.in     +          zoom in by a level (also =)
//	treemap.out    -          zoom out by a level (also backspace and esc)
package treemap
