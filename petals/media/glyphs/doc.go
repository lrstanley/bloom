// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package glyphs is a picker of glyphs, for the box corner or the arrow that a
// keyboard doesn't have. It shows them in a grid, set by set, and says what the one
// under the cursor is called, what its code point and its bytes are, and how many
// cells it takes. Pick from Unicode, from emoji, or from the icons of the program.
//
// It is built on [bloomfx.dev/petals/collection], which moves the cursor and lays out
// only the glyphs in sight.
//
//	picker := glyphs.New(glyphs.Symbols()...).Title("Characters").
//		OnPick(func(e glyphs.Event) tea.Cmd {
//			return tea.Batch(m.message.Focus(), glyphs.Insert(e.Glyph))
//		}).
//		FocusFrom(&m.focus)
//
// # Sets
//
// A [Set] is glyphs that belong together, under a heading. With more than one, there
// are tabs to go from set to set, and the one that the cursor is in is selected.
//
// [Symbols] returns the blocks of Unicode that text interfaces draw with: boxes,
// blocks, braille, arrows, shapes, math and more. [Blocks] has those and a few others,
// and [Block] returns one by its name. [Emoji] returns the emoji. The names are part of
// the program only if it calls one of these, which adds about 110 KB to it for the
// characters, and as much for the emoji.
//
// For icons of the program's own, make a set of them. Keywords are more words to find
// one by:
//
//	icons := glyphs.New(glyphs.Set{Name: "Icons", Glyphs: []glyphs.Glyph{
//		{Text: "✓", Name: "check", Keywords: "done ok"},
//		{Text: "✗", Name: "cross", Keywords: "error failed"},
//	}}).Look(glyphs.Named)
//
// # Search
//
// The / key opens the search, a line above the glyphs. It finds the glyphs that have
// every word of it in their name or keywords, such as "double left". It also finds a
// glyph by its code point, as U+2503 or 2503, and by the glyph itself, pasted.
//
// What doesn't match stays where it is, dimmed, so that you keep your place. The
// arrows then go from match to match, and a set without a match can't be gone to.
// [Model.OnlyMatches] hides the rest instead, which suits a popover. Once the search is
// cleared, the cursor stays on what was found, among its neighbors.
//
// # Picking
//
// Enter or a click picks the glyph under the cursor, which sends a [PickMsg] or runs
// the function of [Model.OnPick]. [Insert] inserts it into the input that has the
// focus, as a paste does. The y key copies it, and [Model.OnCopy] sets how.
//
// To insert from a popover, open the search as the popover opens, and close it before
// the insert, which gives the focus back to the input:
//
//	m.popover.OnOpen(func() tea.Cmd { m.picker.ClearFilter().OpenFilter(); return nil })
//	m.picker.OnPick(func(e glyphs.Event) tea.Cmd {
//		return tea.Sequence(m.popover.Close(), glyphs.Insert(e.Glyph))
//	})
//
// # Widths
//
// The width in the details is how many cells the glyph takes in the user's terminal, which
// bloom lays text out with (see [bloom.Context.WidthMethod]). If most glyphs of the set have
// another, it's in the color of a warning, because such a glyph moves what comes after it.
// Terminals and fonts don't agree on every glyph. The grid's columns are as wide as the
// widest glyph.
//
// A space shows as "␣", and a character that can't be seen as "▯". A mark that goes on
// the character before it is shown on "◌". What's picked is the character alone.
//
// # Emoji
//
// [Emoji] returns the emoji in their groups. They're found by what people call them too,
// such as "lol" or "thumbs up". Terminals draw them in their own colors, so they don't
// look dimmed: use [Model.OnlyMatches] with them.
//
//	emoji := glyphs.New(glyphs.Emoji()...).Look(glyphs.Compact).OnlyMatches(true).
//		SetTone(m.config.Tone).
//		OnTone(func(t glyphs.Tone) tea.Cmd { m.config.Tone = t; return m.save() })
//
// The t key goes from skin tone to skin tone, for all the emoji that come in them, and
// [Model.OnTone] is told which, to keep it for the next time.
//
// Many emoji are made of several characters, such as families, and those in a skin tone.
// Some terminals draw the characters side by side, in up to 11 cells. There, only the first
// one shows, such as the man of a family, and the details have the name and the width of the
// whole emoji, which is still what's picked. A few that are drawn in one color without
// U+FE0F, such as "✌", are measured as one cell wide in a skin tone, where most terminals
// draw two.
//
// # Keys
//
// The picker's own bindings are in [DefaultKeyMap], with these IDs:
//
//	glyphs.filter        /      open the search
//	glyphs.apply-filter  enter  keep what was found, back to the glyphs (while typing)
//	glyphs.clear-filter  esc    clear the search
//	glyphs.copy          y      copy the glyph under the cursor
//	glyphs.next-set      ]      go to the next set with a match
//	glyphs.prev-set      [      go to the set before
//	glyphs.tone          t      go to the next skin tone (with emoji)
//
// The rest are the collection's, with the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]): the arrows, h, j, k and l and the
// paging keys move the cursor, and enter picks.
//
// The bindings are on the picker's node, and [bloom.Root.Update] routes keys to them
// while the picker has the focus. Give it the model's focus with [Model.FocusFrom].
// [Model.Update] takes text pasted into the open search, and follows the pointer. A
// program that routes keys itself gives them to [Model.HandleKey], which handles them
// as [key.Run] does.
//
// # Mouse
//
// A click picks a glyph, or with [Model.PickOnDoubleClick], moves the cursor to it. The
// wheel and the scrollbar look around without moving the cursor. The tabs, and what the
// details say that the keys do, can be clicked too. While the pointer moves, the
// details are about the glyph under it, if the program passes its messages to
// [Model.Update].
//
// # Styles
//
// [Model.Look] sets how the picker looks: [Grid] has a preview and the details under
// the glyphs, [Compact] has them on one line, and [Named] has the name beside each
// glyph. [Model.Boxed] puts it in a box. With few lines, the preview goes first, then
// the tabs, and then the details.
//
// For anything else, give a [Styles] to [Model.Styles], or build one in
// [Model.StylesFunc]. [StylesFor] returns the styles for a look over a
// [style.Scope], as a starting point.
//
// [key.Run]: https://pkg.go.dev/bloomfx.dev/bloom/key#Run
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.Context.WidthMethod]: https://pkg.go.dev/bloomfx.dev/bloom#Context.WidthMethod
package glyphs
