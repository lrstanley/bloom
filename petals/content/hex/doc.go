// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package hex shows bytes as numbers and as characters, side by side. It has a cursor in both,
// a search, parts that stand out, and an inspector that reads the bytes at the cursor.
//
//	00000000  7f 45 4c 46 02 01 01 00 │ ·ELF····  │ Inspector  little endian
//	00000008  00 00 00 00 00 00 00 00 │ ········  │ offset     0x10
//	00000010  03 00 3e 00 01 00 00 00 │ ··>·····  │ u16        3
//	00000018  40 10 00 00 00 00 00 00 │ @·······  │ u32        4063235
//
//	m.hex = hex.New(data).
//		Title("a.out").
//		Ranges(hex.Range{From: 0, To: 4, Label: "magic", Tone: style.Info}).
//		Inspect(true).
//		FocusFrom(&m.focus)
//
// Give [View.Update] every message, for what's pasted into the find bar.
//
// The view doesn't copy the data, so don't change it while it's shown. Give the view other
// data with [View.SetData]. Only the rows in sight are read for a frame, so the data can be
// as large as what the program can hold, or a file that it has mapped into memory.
//
// # Layout
//
// A row has as many bytes as there's room for: 32, 16, 8 and so on. [View.Columns] sets
// another limit than 32. Where not even 4 fit, the offsets are left out, and then the
// characters.
//
// [View.Group] sets how many bytes are written together, and [View.Format] whether they're
// hexadecimal or binary. [View.Ruler] has a row above them with the last digits of the
// offsets. [View.Base] is for data from the middle of something, such as the memory of a
// program: it's added to all offsets that are shown, but not to those in the API.
//
// A byte that isn't a character of ASCII that can be shown is a faint dot. [Colored], a
// [Look], also has a color for each kind of byte, which shows at a glance whether it's text,
// numbers or packed.
//
// # Cursor and selection
//
// The cursor is on the same byte in both panes, and solid in the one that it's in. This is
// also the one that [View.Copy] copies from: digits, or the characters as they are. The
// program gets a [MoveMsg] when the user moves it. Holding shift selects bytes, and so does
// dragging, or moving after the v key.
//
// # Ranges
//
// [View.Ranges] marks parts of the data, such as the headers of a file, each in the color of
// its tone. The title and the inspector have the label of the one at the cursor, or the one
// that the selection starts in. The ] and [ keys go from one to the next.
//
// # Search
//
// The / key opens a bar under the bytes. Among the digits, it looks for bytes, such as
// "7f 45" or "0x7f45", and among the characters, for text. Its 0x button switches between the
// two. [View.Find] does the same for a program. It reads all the data before it returns,
// which takes a while for hundreds of megabytes.
//
// # Inspector
//
// [View.Inspect] shows what the bytes at the cursor are as numbers of all sizes, in little
// endian or big endian order. It's left out where there's too little room for it beside the
// bytes. To have it somewhere else, put [View.Inspector] there. [Inspector.Fields] sets what
// it reads, for example the time in a header.
//
// # Keys
//
// The bindings are in [DefaultKeyMap], with these IDs:
//
//	hex.left          left, h               go to the byte before
//	hex.right         right, l              go to the next byte
//	hex.up            up, k                 go up a row
//	hex.down          down, j               go down a row
//	hex.row-start     home, 0               go to the start of the row
//	hex.row-end       end, $                go to the end of the row
//	hex.page-up       pgup, ctrl+b          go up a page
//	hex.page-down     pgdown, ctrl+f, space go down a page
//	hex.half-up       ctrl+u, u             go up half a page
//	hex.half-down     ctrl+d, d             go down half a page
//	hex.top           g, ctrl+home          go to the start
//	hex.bottom        G, ctrl+end           go to the end
//	hex.select-left   shift+left, H         select, going left
//	hex.select-right  shift+right, L        select, going right
//	hex.select-up     shift+up, K           select, going up
//	hex.select-down   shift+down, J         select, going down
//	hex.select        v                     select with all of these, or stop that
//	hex.text          tab                   go to the characters
//	hex.digits        shift+tab             go back to the digits
//	hex.find          /                     open the find bar
//	hex.next          n                     go to the next match
//	hex.prev          N                     go to the match before
//	hex.find-bytes    alt+x                 look for bytes, or for text
//	hex.next-range    ]                     go to the next range
//	hex.prev-range    [                     go to the range before
//	hex.copy          y                     copy what's selected, or the byte
//	hex.copy-offset   Y                     copy the offset
//	hex.endian        e                     switch the order that the inspector reads in
//	hex.inspect       i                     show the inspector, or hide it
//	hex.group         w                     write 1, 2, 4 or 8 bytes together
//	hex.binary        b                     write the bytes in binary, or not
//	hex.clear         esc                   end the selection, and then the search
//
// Those of the find bar are of [bloomfx.dev/petals/content/code.FindKeyMap].
package hex
