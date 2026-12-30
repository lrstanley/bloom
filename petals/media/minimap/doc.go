// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package minimap shows a long text in a few columns, such as a file or a log
// beside the viewport it's read in. It marks the part in sight, and the lines that
// matter, such as errors and the matches of a search.
//
//	m.buf = bloom.NewBuffer(text)
//	m.overview = minimap.New(m.buf, "text", &m.pos)
//
// The [Map] is for the text in a [bloom.Viewport]. New takes the viewport's buffer,
// its ID, and the position the model keeps for it. Place the two beside each other:
//
//	bloom.Row(
//		bloom.Fill(bloom.Viewport(m.buf).ID("text").At(m.pos).OnScroll(m.scroll)),
//		bloom.Auto(m.overview),
//	)
//
// The map follows the position wherever the program sets it, and sets it itself
// when the user clicks on the map or drags the part in sight. Turning the wheel over
// the map scrolls too.
//
// # The text
//
// Each row of dots is one line, or several if the text is too long for that. The
// dots keep the indentation and the lengths of the lines, so the shape of the text
// can be recognized. A row for several lines shows what most of them have in common.
//
// By default, all of the text is on the map. [Map.LinesPerDot] limits how many lines
// share a row of dots, which keeps their shape clear. The map of a longer text then
// scrolls along with the text. [Map.Columns] sets how much of each line is shown.
//
// Only a few lines are read for each row of dots, and only when the text changes. So
// a log of a million lines can grow while it's shown.
//
// # Marks
//
// [Map.SetMarks] marks lines, in groups with a tone each:
//
//	m.overview.SetMarks(
//		minimap.Marks{Name: "errors", Tone: style.Danger, Lines: errors},
//		minimap.Marks{Name: "matches", Tone: style.Primary, Lines: matches},
//	)
//
// A mark colors its line, and has a glyph at the edge of the map. The glyph depends
// on the tone, so groups can be told apart without color. Where marks share a cell,
// the one of the last group shows. [Map.Legend] shows each group's glyph, and how
// many lines are in it.
//
// A click on a glyph goes to the first line it stands for. [Map.Next] and [Map.Prev]
// go from mark to mark, for a program to call from its own keys. All of them send
// a [MarkMsg], or run [Map.OnMark].
//
// # Looks
//
// [Map.Look] sets what the map is drawn with:
//
//	braille     ⣿⡟  4 lines or more to a cell, the finest
//	half-block  █▀  2 lines or more to a cell, for fonts without braille
//	marks       ┃✗  a scrollbar with the marks on it, without the text
//
// Marks needs only a column or two. It also goes on the border of a box, in place
// of a scrollbar:
//
//	bloom.Box(panel, text).Edge(bloom.Right, bloom.Stretch, m.overview.Look(minimap.MarksOnly))
//
// In a single column, a mark on the line of the part in sight is reversed. The other
// looks are drawn the same way where they have fewer than three columns.
//
// # Keys
//
// The map takes no focus by default, since the keys that scroll the text do the
// same. With [Map.FocusFrom], it can be focused, and then handles these keys (see
// [KeyMap]):
//
//	minimap.up         up      scroll by a row of the map (also k)
//	minimap.down       down    (also j)
//	minimap.page-up    pgup    scroll by a page of the text
//	minimap.page-down  pgdown
//	minimap.top        home    go to the start (also g)
//	minimap.bottom     end     go to the end (also G)
//	minimap.next       n       go to the next mark (also ])
//	minimap.prev       N       go to the mark before (also [)
package minimap
