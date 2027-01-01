// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import "bloomfx.dev/bloom/key"

// KeyMap is the keys of a finder. They work while it's focused, before those of
// the query, which takes all others.
type KeyMap struct {
	// Up and Down move the cursor by a result, and PageUp and PageDown by a page
	// of them.
	Up, Down, PageUp, PageDown key.Binding
	// Pick picks the marked items, or without any, the one under the cursor.
	Pick key.Binding
	// Mark marks the item under the cursor, or takes its mark off, and goes on to
	// the next best result. MarkBack goes to the one before instead. MarkAll
	// marks all results, or takes their marks off if they all have one. They
	// only work with [Model.Multiple].
	Mark, MarkBack, MarkAll key.Binding
	// Preview hides the preview, or shows it again. PreviewUp and PreviewDown
	// scroll it by half of its height. They only work with [Model.Preview].
	Preview, PreviewUp, PreviewDown key.Binding
	// Clear empties the query, and Cancel sends a [CancelMsg]. By default they're the
	// same key, so that it takes two presses to leave with text in the query. Turn
	// Clear off to leave at once.
	Clear, Cancel key.Binding
}

// DefaultKeyMap returns the default keys:
//
//   - the arrows, ctrl+p, ctrl+n, pgup and pgdown move the cursor
//   - enter picks, and esc clears the query or cancels
//   - tab and shift+tab mark, and alt+m marks all
//   - ctrl+o hides the preview, and shift with up or down scrolls it
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:          key.New("finder.up", "up", "up", "ctrl+p").WithHelp("↑").WithGroup("move").WithOrder(-1),
		Down:        key.New("finder.down", "down", "down", "ctrl+n").WithHelp("↓").WithGroup("move").WithOrder(-1),
		PageUp:      key.New("finder.page-up", "page up", "pgup").WithSecondary(),
		PageDown:    key.New("finder.page-down", "page down", "pgdown").WithSecondary(),
		Pick:        key.New("finder.pick", "open", "enter"),
		Mark:        key.New("finder.mark", "mark", "tab"),
		MarkBack:    key.New("finder.mark-back", "mark, go back", "shift+tab").WithSecondary(),
		MarkAll:     key.New("finder.mark-all", "mark all", "alt+m").WithSecondary(),
		Preview:     key.New("finder.preview", "preview", "ctrl+o"),
		PreviewUp:   key.New("finder.preview-up", "scroll preview up", "shift+up").WithSecondary(),
		PreviewDown: key.New("finder.preview-down", "scroll preview down", "shift+down").WithSecondary(),
		Clear:       key.New("finder.clear", "clear", "esc"),
		Cancel:      key.New("finder.cancel", "cancel", "esc"),
	}
}

// Registered so that a [key.Map] knows the finder's IDs.
var _ = key.Register(DefaultKeyMap())
