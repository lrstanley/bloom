// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package cards is a grid of cards to move over in two dimensions, for a gallery
// or a wall of services. A card has a title, a line or more about the item,
// badges such as its status, and actions. As many cards go side by side as fit.
//
// It is built on [bloomfx.dev/petals/collection], which moves the cursor,
// selects, filters, and lays out only the cards in sight. Ten thousand items
// therefore cost what ten do.
//
//	services := cards.New(cards.Items{
//		{Title: "api-gateway", Meta: "eu-west · 3 pods", Badges: []cards.Badge{{"● running", style.Success}}},
//		{Title: "auth", Meta: "eu-west · 2 pods", Badges: []cards.Badge{{"▲ degraded", style.Warning}}},
//		{Title: "api-mock", Disabled: true, Reason: "read-only"},
//	}).Title("Services").
//		Actions(cards.Action{Key: key.New("app.edit", "edit", "e"), Run: m.edit}).
//		FocusFrom(&m.focus)
//
// # Items
//
// A [Source] says how many items there are and returns each of them. Items are
// read only when they're needed. [Items] and [Of] make a source from what the
// program has.
//
// An [Item] has a key, which the cursor and the selection follow when
// [Model.SetSource] replaces the items. If it's empty, the title is the key. It
// can be disabled, which shows the reason in place of its meta, or dangerous,
// which tints it. [Heading] starts a group, and [Separator] draws a line between
// groups. Each has a line of its own, and the cursor passes over it.
//
// A title that doesn't fit is cut with "…". The meta is too, or it's wrapped at
// words to as many lines as [Model.MetaLines] allows. If the Root's tooltips are
// on, the whole text shows as its tooltip.
//
// # Columns
//
// [Model.CardWidth] sets the least width of a card, and the most. The columns
// follow the width there is, and share it. With a least width of zero, there's
// one card on each line, as in a column of a board.
//
// Left and right move to the item before and after, on to the next line at the
// end of one. Up and down move to the line above and below in the same column,
// and come back to that column after a line that's too short for it.
//
// # Actions
//
// [Model.Actions] sets what can be done with an item. The card under the cursor
// shows the keys and labels, and help and the footer list them too:
//
//	┏━━━━━━━━━━━━━━━━━━━━━━━┓ ╭───────────────────────╮
//	┃ api-gateway           ┃ │ auth                  │
//	┃ eu-west · 3 pods      ┃ │ eu-west · 2 pods      │
//	┃ ● running             ┃ │ ▲ degraded            │
//	┃ enter open  e edit    ┃ │                       │
//	┗━━━━━━━━━━━━━━━━━━━━━━━┛ ╰───────────────────────╯
//
// The first is what enter does. Its label is that of the collection's Activate
// binding (see [Model.RowKeyMap]). The card under the pointer shows its actions
// as well, without their keys, to click on.
//
// # Cards of your own
//
// [Model.Render] lets the program draw what's in each card, as many lines tall
// as it likes. It is given a [Card], which has the item, where the filter
// matched its title, and the styles of the card's text. The box, the selection's
// check and the actions are still drawn around it. [Model.Content] returns the
// default content, to place inside the program's:
//
//	nodes.Render(func(c cards.Card) bloom.Child {
//		return bloom.Column(bloom.Auto(nodes.Content(c)), bloom.Fixed(1, m.load(c.Key)))
//	})
//
// # Filtering
//
// The / key opens the filter, a line above the cards. It shows the items whose
// titles fuzzily match what's typed, with the matched letters highlighted, and
// says how many match of how many there are. While it's open, it takes the keys
// that type, left and right among them, and up and down still move the cursor.
// Enter applies the filter, and esc clears it. [Model.Filterable] turns filtering
// off, and [Model.Filter] filters from the program.
//
// # Selection
//
// [SelectNone] only activates items. [SelectSingle] selects the item activated.
// [SelectMultiple] marks any number of items: space marks one, shift with a move
// or a click marks a range in reading order, and a drag marks what's between its
// ends. A check on a card's border shows whether it's selected.
//
// # Mouse
//
// The keys, a click, the wheel, a drag and the scrollbar all move the same
// cursor. A click also activates the item, or marks it in a multiple selection,
// where a double click activates it. The wheel goes a line at a time.
//
// # Keys
//
// The cards' own bindings are in [DefaultKeyMap], with these IDs:
//
//	cards.filter        /      open the filter
//	cards.apply-filter  enter  apply the filter, back to the cards (while typing)
//	cards.clear-filter  esc    clear the filter
//
// The rest are the collection's, with the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]):
//
//   - the arrows, h, j, k and l, and ctrl+n and ctrl+p move the cursor, as do
//     the paging keys
//   - enter activates, and space selects
//   - shift with a move marks a range, and ctrl+a marks all
//   - esc clears the marks, and once there are none, the filter
//
// The bindings are on the cards' node, and [bloom.Root.Update] routes keys to
// them while the cards have focus. Give them the model's focus with
// [Model.FocusFrom]. [Model.Update] takes text pasted into the open filter. A
// program that routes keys itself gives them to [Model.HandleKey], which handles
// them as [key.Run] does. [Model.Keys] adds the program's bindings that aren't
// about one item.
//
// # Styles
//
// [Model.Look] sets how the cards look: [Outlined], [Filled], or [Compact], which
// has only titles and badges. [Model.Boxed] puts them all in a box, with the
// title and the count on its top border and the scrollbar on its right one.
//
// For anything else, give a [Styles] to [Model.Styles], or build one in
// [Model.StylesFunc]. [StylesFor] returns the styles for a look over a
// [style.Scope], as a starting point.
//
// [key.Run]: https://pkg.go.dev/bloomfx.dev/bloom/key#Run
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package cards
