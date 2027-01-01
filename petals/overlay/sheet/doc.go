// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package sheet has a panel that slides in from an edge of the screen, also called a
// drawer. It's for what needs more room than a popover, such as the details of a row, a
// form, or a log.
//
// Make a [Sheet], put it over the app's whole layout, and open it when there's something
// to show:
//
//	m.details = sheet.New("billing v1.13").Focus(&m.focus)
//
//	layout := m.details.Attach(page, details) // m.details.Open() shows it
//
// At the end of the model's Update, once the Root has had the message, update the sheet
// too:
//
//	cmd, _ := m.details.Update(msg, m.ui.Frame())
//
// [Sheet.Side] sets the edge that it's at. The default is the right.
//
// # Modal or not
//
// A sheet is modal by default. The page under it is dimmed, and takes no keys or clicks
// until the sheet closes, which a click on the page does. The focus moves into the sheet
// as it opens, and back as it closes.
//
// With [Sheet.Modal] off, the page stays live beside the sheet, and keeps the focus. It
// suits a log along the bottom, or details that follow the row that's picked in the page.
// To keep something in sight that the sheet would cover, such as a line of key hints, leave
// that out of what the sheet is attached to.
//
// # Looks
//
// [Sheet.Look] sets what sets the sheet apart from the page. A [Panel] is a fill with a line
// beside the page, and [Accent] the same with a heavy line in the sheet's tone. [Boxed] has a
// border, and [Floating] also some of the page around that. [Spacious] has more space
// around the content, and no line where the fill sets it apart.
//
// # Content
//
// The sheet gives its content all of its room, so a list, a table or a viewport fills it
// and scrolls by itself. For text, or anything else that could be too tall, turn on
// [Sheet.Scroll].
//
// The content is laid out only while the sheet is open. If it's slow to build, pass a
// [bloom.LayoutFunc].
//
// # Size
//
// The user can drag the edge that faces the page, and a double click on it goes back to
// [Sheet.Start]. Dragged well past the smallest size, the sheet closes. [Sheet.Limits] sets
// how small and how large it can get, and some of the page always shows beside it, where
// the screen has room. A [ResizeMsg] says that the size changed, to remember it.
//
// # Stacks
//
// A sheet can open over another, such as a commit over the release it's in:
//
//	m.commit = sheet.New("commit a1f3c09").Over(m.details).Focus(&m.focus)
//
//	layout := m.commit.Attach(m.details.Attach(page, details), commit)
//
// It starts a little smaller, so that the one below shows at its side. Its title leads
// from the one below, and a click on that goes back to it. When a sheet closes, those
// over it do too, and also when it opens under them.
//
// # Keys
//
// The sheet's bindings, in [DefaultKeyMap], by ID. Those that scroll work with
// [Sheet.Scroll], while there's something out of sight:
//
//	sheet.close        esc         close the sheet
//	sheet.left         ctrl+left   move the edge of a sheet on the left or right
//	sheet.right        ctrl+right
//	sheet.up           ctrl+up     move the edge of a sheet at the top or bottom
//	sheet.down         ctrl+down
//	sheet.reset        alt+0       go back to the size it started with
//	sheet.scroll-up    up          scroll up
//	sheet.scroll-down  down        scroll down
//	sheet.page-up      pgup        scroll up a page
//	sheet.page-down    pgdown      scroll down a page
//
// What has the focus takes a key first. A text field uses ctrl+left and ctrl+right itself,
// to move by a word.
package sheet
