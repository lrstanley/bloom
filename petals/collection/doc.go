// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package collection is the model behind every list-like petal: lists,
// selects, menus, trees, tables and the command palette. It holds items, a
// cursor over them, a selection and a filter, and lays out only the rows in
// sight. Because those petals share it, they all move, scroll and filter the
// same way.
//
// It is also a petal of its own, which lists the items' text. The other
// petals build on it by drawing their own rows with [Model.Render].
//
//	files := collection.New(collection.Strings("go.mod", "main.go", "README.md")).
//		Selection(collection.SelectMultiple).FocusFrom(&m.focus)
//
// # Items
//
// A [Source] says how many items there are and returns each of them. Items
// are read only when they're needed, so a source can hold far more than is
// ever built at once. [Items], [Strings] and [Of] make a source from what
// the program has.
//
// An [Item] has a key, and text for filtering and typing ahead. It can be
// disabled with a reason, dangerous, or inert. A heading, for example, is
// inert. It can also have children, which make it a branch of a tree.
//
// Keys are stable. When [Model.SetSource] replaces the items, for example
// after a listing is read again, the cursor, the selection and the expanded
// branches stay with their keys.
//
// # The cursor and scrolling
//
// There is one cursor. Keys, clicks, the mouse wheel, the scrollbar and a
// drag across the rows all move it, and the rows scroll as little as they
// can to keep it in sight. A right click only moves the cursor, and passes
// to what the rows are in, so that a context menu around them opens for the
// row that was clicked. Rows can be any height. Only those in sight are
// laid out, with [bloom.List]. [Model.Drag] turns dragging off.
//
// [Model.Sticky] keeps the heading of the group at the top in sight while its
// rows scroll. In a tree, it keeps the branches that the top row is in.
//
// # Following new rows
//
// [Model.Follow] keeps the newest row in sight as rows are added, as tail -f
// does, whether they go after the last one or before the first:
//
//	events := collection.New(nil).Follow(collection.FollowEnd)
//
//	case eventMsg:
//		m.list = append(m.list, item(msg))
//		m.events.SetSource(m.list)
//
// Scrolling away stops it, and the rows being read then stay in place, whatever
// is added or removed above them. Coming back starts it again. Meanwhile,
// [Model.Added] says how many rows are new, and [Model.Newest] goes to them:
//
//	if n := m.events.Added(); n > 0 {
//		label = bloom.Text(strconv.Itoa(n)+" new").On(on.Click(m.events.Newest))
//	}
//
// The cursor moves along while it's on the newest row, and otherwise stays on its
// own. To have the wheel and the new rows scroll past it, use [Model.Free].
//
// # Grids
//
// [Model.Grid] puts the items in as many columns as fit the width, such as cards
// or thumbnails. The arrows then move across and down. Everything else works as
// it does in a list, one line of items at a time.
// [bloomfx.dev/petals/collection/cards] is built on it. For hundreds of small items on
// screen, [Model.RenderLine] draws a line of them at a time, which is many times faster.
//
// # Selection
//
// [SelectNone] only activates items. [SelectSingle] selects the item
// activated. [SelectMultiple] marks any number of items, one at a time or as
// a range. Shift with a move or a click marks a range, and so does a drag.
//
// In a tree, marking a branch marks everything inside it, and a branch with
// only some of its contents marked shows [Styles] Partial. [Model.Cascade]
// turns that off.
//
// # Filtering
//
// [Model.Filter] shows the items whose text matches a query, best first, and
// tells where they matched so that rows can highlight it. [Fuzzy] is the
// default [Matcher], and [Contains] is the plain one.
//
// A heading stays above the matches of its group, and they are sorted best
// first within the group. [Model.FilterHeadings] turns that off.
//
// [Model.Typeahead] moves the cursor to the item whose text starts with
// what's typed.
//
// # Moving items
//
// [Model.Movable] lets items be dragged to another place, or moved with alt
// and an arrow. Each move sends a [DropMsg] that says where the items go,
// and the program moves them in its source. During a drag, a line shows
// where it would put them.
//
// # Keys
//
// The keys are bound by ID, so that a [key.Map] can rebind them:
//
//	collection.up               up, k, ctrl+p
//	collection.down             down, j, ctrl+n
//	collection.page-up          pgup
//	collection.page-down        pgdown
//	collection.home             home
//	collection.end              end
//	collection.left             left, h (grids)
//	collection.right            right, l (grids)
//	collection.expand           right, l (trees)
//	collection.collapse         left, h (trees)
//	collection.activate         enter
//	collection.toggle           space (with a selection)
//	collection.extend-up        shift+up (multiple selection)
//	collection.extend-down      shift+down (multiple selection)
//	collection.extend-home      shift+home (multiple selection)
//	collection.extend-end       shift+end (multiple selection)
//	collection.extend-left      shift+left (multiple selection in a grid)
//	collection.extend-right     shift+right (multiple selection in a grid)
//	collection.select-all       ctrl+a (multiple selection)
//	collection.clear-selection  esc (multiple selection, with marks)
//	collection.move-up          alt+up (movable)
//	collection.move-down        alt+down (movable)
//	collection.outdent          alt+left (movable trees)
//	collection.indent           alt+right (movable trees)
//
// The bindings are on the collection's node, and [bloom.Root.Update] routes
// keys to them. For a program that routes keys itself, [Model.HandleKey]
// handles them as [key.Run] does.
//
// # Styles
//
// [Styles] is how rows look. Set it with [Model.Styles], or with
// [Model.StylesFunc] to build it from a [style.Scope]. [DefaultStyles]
// returns the default, and [StylesFor] returns the styles of a [Look] at a
// [Density]. The looks are a soft [Bar], [Inverted], and an [Arrow]. In a
// tree, a [Guide] draws lines in the indent, for example [GuideLines] or
// [GuideRounded].
//
// The highlight of the cursor's row moves with the cursor at once. With
// [Styles] Glide set, it glides there instead, which makes it easier to
// follow. It never falls far behind a key that is held down. To have it
// glide, set it to the theme's [style.MotionChange]:
//
//	files.StylesFunc(func(sc style.Scope) collection.Styles {
//		st := collection.DefaultStyles(sc)
//		st.Glide = sc.Theme().Motion(style.MotionChange)
//		return st
//	})
//
// With the zero Styles, a collection draws nothing of its own. Each row is
// only what [Model.Render] returns for it, as many lines tall as that is.
// The keys and the mouse still work on it.
//
// [key.Map]: https://pkg.go.dev/bloomfx.dev/bloom/key#Map
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [style.MotionChange]: https://pkg.go.dev/bloomfx.dev/bloom/style#MotionChange
package collection
