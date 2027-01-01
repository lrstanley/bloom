// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package list is a list of items to move through and pick from. Its rows
// have a title, a detail, a hint and a badge, and can be grouped under
// headings. A filter is typed into a line above them, and one item or many
// can be selected.
//
// It is built on [bloomfx.dev/petals/collection], which moves the cursor,
// selects, filters, and lays out only the rows in sight. Ten thousand items
// therefore cost what ten do.
//
//	services := list.New(list.Items{
//		list.Heading("Deployed"),
//		{Key: "gw", Title: "api-gateway", Detail: "12 replicas", Hint: "v2.4.1"},
//		{Key: "router", Title: "apps-router", Badge: "new", Tone: style.Info},
//		list.Heading("Staging"),
//		{Key: "mock", Title: "api-mock", Disabled: true, Reason: "read-only"},
//	}).Title("Services").Selection(list.SelectMultiple).FocusFrom(&m.focus)
//
// # Items
//
// A [Source] says how many items there are and returns each of them. Items
// are read only when they're needed. [Items], [Strings] and [Of] make a
// source from what the program has.
//
// An [Item] has these parts:
//
//   - a key, which is stable: the cursor and the selection follow it when
//     [Model.SetSource] replaces the items
//   - a title, which is what a filter matches
//   - a detail beside the title, or wrapped under it to as many lines as
//     [Model.DetailLines] allows
//   - a hint at the right edge, for example a key or a version
//   - a badge in a tone
//
// It can be disabled, which shows the reason in place of its detail, or
// dangerous, which tints it. [Heading] starts a group, and [Separator] draws
// a line between groups. The cursor passes over both. With [Model.Sticky], the
// heading of the group at the top stays there while the group's items scroll.
//
// Text that doesn't fit is cut with "…", the detail first. If the Root's
// tooltips are on, the whole text shows as its tooltip.
//
// # Rows of your own
//
// [Model.Render] lets the program draw each row's content, as many lines
// tall as it likes. It is given a [Row], which has the item, where the
// filter matched its title, and the styles of the row's text. The list still
// draws the cursor's lead, the selection's check and the row's fill.
// [Model.Content] returns the list's own content, to place inside the
// program's:
//
//	services.Render(func(r list.Row) bloom.Child {
//		return bloom.Row(bloom.Text(icon(r.Item)+" "), bloom.Fill(services.Content(r)))
//	})
//
// # Following new items
//
// [Model.Follow] keeps the newest item in sight as items are added, until the user
// scrolls away from it, and again once they come back. [Model.Added] says how
// many are new since, and [Model.Newest] goes to them.
//
// # Filtering
//
// The / key opens the filter, a line above the rows. It shows the items
// whose titles fuzzily match what's typed, with the matched letters
// highlighted, and says how many match of how many there are. A heading
// stays above the matches of its group, and they are sorted best first
// within the group. [Model.FilterHeadings] turns that off.
//
// While the filter is open, it takes the keys that type. The rows take only
// the arrows and the paging keys, so the cursor can move while the query is
// typed. Enter applies the filter: it keeps what it shows, and the keys move
// through the rows again. A click on its line opens it again. Esc clears it.
// When nothing matches, the list says so, and how to clear the filter.
// [Model.EmptyView] shows something else in place of the rows, here and in a
// list without items.
//
// [Model.Filterable] turns filtering off, and [Model.Filter] filters from
// the program.
//
// # Selection
//
// [SelectNone] only activates items. [SelectSingle] selects the item
// activated. [SelectMultiple] marks any number of items: space marks one,
// shift with a move or a click marks a range, and a drag marks every row
// dragged over. The number marked shows beside the title.
//
// # Mouse
//
// The keys, a click, the wheel, a drag across the rows, and the scrollbar
// all move the same cursor. A click also activates the item, which selects
// it in a single selection. In a multiple selection, a click marks the item
// instead, and a double click activates it.
//
// # Keys
//
// The list's own bindings are in [DefaultKeyMap], with these IDs:
//
//	list.filter        /      open the filter
//	list.apply-filter  enter  apply the filter, back to the rows (while typing)
//	list.clear-filter  esc    clear the filter
//
// The rows take the collection's keys, with the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]):
//
//   - the arrows, j and k, and ctrl+n and ctrl+p move the cursor, as do the
//     paging keys
//   - enter activates, and space selects
//   - shift with a move marks a range, and ctrl+a marks all
//   - esc clears the marks, and once there are none, the filter
//
// The bindings are on the list's node, and [bloom.Root.Update] routes keys
// to them while the list has focus. Give it the model's focus with
// [Model.FocusFrom]. [Model.Update] takes text pasted into the open filter.
// A program that routes keys itself gives them to [Model.HandleKey], which
// handles them as [key.Run] does. [Model.Keys] adds the program's own
// bindings, for example a key that deletes the item under the cursor.
//
// # Styles
//
// [Model.Look] sets how the row under the cursor is marked: with a soft
// [Bar], [Inverted], or with an [Arrow]. [Model.Density] sets how far apart
// rows are, [Compact] or [Comfortable]. [Model.Boxed] puts the list in a
// box, with its title and count on the top border and its scrollbar on the
// right one.
//
// For anything else, give a [Styles] to [Model.Styles], or build one in
// [Model.StylesFunc]. [StylesFor] returns the styles for a look and a
// density over a [style.Scope], as a starting point.
//
// [key.Run]: https://pkg.go.dev/bloomfx.dev/bloom/key#Run
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package list
