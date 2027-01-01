// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package finder provides a fuzzy finder: type a few letters, and the items that match
// them show, best first. It's for finding one of many things, such as a file, a symbol or
// a command that was run before.
//
//	m.finder = finder.New(items...).FocusFrom(&m.focus)
//	...
//	case finder.PickMsg:
//		return m, m.open(msg.Items[0].Key)
//
// The query takes the keys, so there's no key to start typing. The letters that it matched
// are highlighted in each result, and the line of the query says how many there are.
// Matching is fuzzy: "lyrst" finds "layer/stack.go". [Model.Matcher] sets another way, and
// [Model.KeepOrder] leaves the results in the order of the items.
//
// Use a [bloomfx.dev/petals/collection/list] instead for items to look through that can
// also be filtered, and the [bloomfx.dev/petals/nav/palette] for the actions of
// a program.
//
// # Many items
//
// [Model.Load] reads the items in the background, and they show as they come. The user can
// type and pick before it's done. The cursor stays on the best result until the user moves
// it, and then on its item.
//
// Up to 10,000 items are matched as the user types. More than that are matched in the
// background, by all processors, while the results of the query before stay on the screen.
// Only the rows in sight are laid out.
//
// # Marks
//
// With [Model.Multiple], the user can mark several items and pick them together. Marks stay
// while the query changes, so the items can come from several searches. [PickMsg] has all of
// them, in the order they were marked.
//
// # Preview
//
// [Model.Preview] shows more about the item under the cursor beside the results, such as the
// contents of a file:
//
//	m.finder.Preview(func(_ context.Context, it finder.Item) (finder.Preview, error) {
//		b, err := fs.ReadFile(fsys, it.Text)
//		return finder.Preview{Text: string(b), Numbers: true}, err
//	})
//
// It's made in the background, once the cursor has rested on the item. The user can drag the
// line beside it to give it more room, or hide it.
//
// # Layout
//
// A finder fills the space it's given. [Model.Inline] makes it only as tall as its results,
// up to a number of rows, for a dialog or for a program that runs below the shell's prompt
// and leaves what's above it alone:
//
//	size := m.ui.Size()
//	return m.ui.ViewSize(size.W, 0, m.finder) // as tall as the finder
//
// [Model.Reverse] puts the query at the bottom, and the best result right above it.
//
// # Your own layout
//
// A program can also draw the finder entirely its own way, and keep what it does.
// [Model.Parts] has the query, the rows in sight, the spinner and the preview, for the
// program's own layout to put where it likes:
//
//	func (v view) Layout(ctx bloom.Context) bloom.Child {
//		p := v.finder.Parts(ctx)
//		count := bloom.Text(strconv.Itoa(p.Matches) + " files")
//		return p.Box(v.frame, bloom.Column(
//			bloom.Fixed(1, bloom.Row(bloom.Fill(p.Query()), bloom.Auto(count))),
//			bloom.Fill(p.Rows(v.card)),
//		))
//	}
//
// If the query is typed somewhere else, such as after an "@" in a text editor, use
// [Model.Detached]. That's how the menu of [bloomfx.dev/petals/input/prompt] works.
//
// Text from items and previews is never sent to the terminal as it is: characters that could
// change it are shown as symbols. Only the styles in the text of a [Preview] are kept.
//
// # Mouse
//
// A click puts the cursor on a result, and a double click picks it. With [Model.Multiple], a
// click before its text marks it. The wheel moves the cursor, or scrolls the preview.
//
// # Keys
//
// The bindings are in [DefaultKeyMap], with these IDs:
//
//	finder.up            up, ctrl+p    go to the result above
//	finder.down          down, ctrl+n  go to the result below
//	finder.page-up       pgup          go up a page
//	finder.page-down     pgdown        go down a page
//	finder.pick          enter         pick the marked items, or the one under the cursor
//	finder.mark          tab           mark the item, and go to the next best
//	finder.mark-back     shift+tab     mark the item, and go to the one before
//	finder.mark-all      alt+m         mark all results, or none of them
//	finder.preview       ctrl+o        hide the preview, or show it
//	finder.preview-up    shift+up      scroll the preview up
//	finder.preview-down  shift+down    scroll the preview down
//	finder.clear         esc           empty the query
//	finder.cancel        esc           leave without picking, if the query is empty
//
// All other keys edit the query, as in any [input.Text].
package finder
