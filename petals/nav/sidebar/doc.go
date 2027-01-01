// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package sidebar lists the pages of a program down its side, and marks the one that the
// user is on. The user can make the [Sidebar] wider, or fold it to a rail of icons.
//
//	  ✿ bloom ops            │      ✿  │
//	                         │         │
//	  WORKSPACE              │      ⌂  │
//	  ⌂ Overview          1  │    ▌ ▲³ │
//	▌ ▲ Deployments     3 2  │      ◇  │
//	  ◇ Services ▾           │      ┈┈ │
//	  │ api                  │      ⚙  │
//	  │ worker         down  │         │
//	                         │         │
//	  ACCOUNT                │         │
//	  ⚙ Settings          s  │         │
//
//	m.sidebar = sidebar.New(
//		sidebar.Section[route]{Title: "WORKSPACE", Items: []sidebar.Item[route]{
//			{Value: overview, Label: "Overview", Icon: "⌂"},
//			{Value: deploys, Label: "Deployments", Icon: "▲", Badge: "3", Tone: style.Info},
//			{Value: services, Label: "Services", Icon: "◇", Items: []sidebar.Item[route]{
//				{Value: api, Label: "api"},
//				{Value: worker, Label: "worker", Badge: "down", Tone: style.Danger},
//			}},
//		}},
//	).Title("✿", "bloom ops").FocusFrom(&m.focus)
//	m.sidebar.SetValue(overview)
//
// In View, place it with [Sidebar.Beside], around the page that [Sidebar.Value] is at:
//
//	m.sidebar.Beside(m.page(m.sidebar.Value()))
//
// In Update, pass every message to [Sidebar.Update].
//
// # Items
//
// Each [Item] has a value, such as a constant for the page it shows. Going to it makes it
// the current page, and runs [Sidebar.OnGo]. Without that, the sidebar sends a [GoMsg].
// [Sidebar.Go] does the same from the program, and [Sidebar.SetValue] only marks the page,
// for example once the program went there in another way.
//
// An item with items of its own is a branch, which opens and closes. With [Item.Page], it's
// a page as well. A click on its label then goes there, and one on its "▾" only opens it.
// While a branch is closed, it's marked in place of the current page in it.
//
// To change an item, such as its badge, change what [Sidebar.Item] returns.
//
// The icons can be any glyphs, each as wide as it's drawn. Those of an icon font need
// that font in the user's terminal.
//
// With [Item.Run], an item is an action, such as "New project…". [Item.Actions] and
// [Section.Actions] are buttons at the end of a row or a header, such as a star or a "+",
// with keys that work while the keys are on it. [Sidebar.OnContext] opens a menu for a
// right click.
//
// # Content of your own
//
// A [Draw] returns content of the program's, for each place that takes some:
//
//   - [Sidebar.Header] and [Sidebar.Footer] are at the top and the bottom, and don't scroll.
//   - [Section.Above] and [Section.Below] are over and under a section, and scroll with it.
//   - A [Block] is among the items, and a [Note] is a line of text there, such as
//     "loading…".
//   - [Item.Draw] draws an item itself, which is still gone to as the others are.
//
// Each can be as tall as it likes, and have buttons and inputs in it. Its [State] says
// whether the sidebar is the rail, which has room for only an icon:
//
//	m.sidebar.Footer(func(in sidebar.State) bloom.Child {
//		if in.Rail {
//			return nil
//		}
//		return bloom.Row(bloom.Fixed(2, nil), bloom.Fill(bloom.Text(m.user)), m.logout)
//	})
//
// # Many items
//
// Items that don't fit in the height scroll. The header of the section at the top stays in
// sight (see [Sidebar.Sticky]), and a section with [Section.Bottom] stays at the bottom. To
// have fewer to scroll through:
//
//   - [Section.Peek] shows the first few of a section, with a row for the others.
//   - [Section.Foldable] lets the user close a section, and [Section.Closed] starts it so.
//   - [Sidebar.Single] keeps only one branch and one such section open.
//   - [Sidebar.Filterable] lets the user filter all of them with "/".
//
// For hundreds, show those that matter, such as the recent ones, and an item that opens a
// [bloomfx.dev/petals/nav/palette] for the others.
//
// What's hidden still shows that it's there. A closed section has a dot for the loudest
// badge in it, by its tone, and so has the row for the rest of a section, and a closed
// branch that has no badge of its own. A section
// says how many items it hides, and never hides the current page with Peek. An arrow over
// or under the scrollbar says that a loud badge or the current page is out of sight there.
// A click on it goes there. Badges in the [style.Neutral] and [style.Success] tones aren't
// loud.
//
//	  ENGINES ▾          + /
//	  ▤ billing            2
//	▌ ▤ reports            3
//	  ▾ 12 more            •
//
//	  ACCESS ▸             4
//
// # Size
//
// The edge of [Sidebar.Beside] can be dragged. Dragged to less than half of the way
// between the rail and the narrowest sidebar of [Sidebar.Limits], it folds to the rail,
// and back out it unfolds. A double click goes back to the width of [Sidebar.Start]. To
// remember the size, save it in [Sidebar.OnResize], and give it back with
// [Sidebar.SetWidth] and [Sidebar.SetRail].
//
// The page keeps the room of [Sidebar.PageMin]. Where there's too little, the sidebar
// folds by itself. [KeyMap.Rail] then shows all of it over the page, until the user goes
// to a page, presses esc, or clicks somewhere else.
//
// The rail shows each icon, with a digit or a dot for its badge. The tooltip has the
// label. A branch opens a [menu.Model] of what's in it, which [Sidebar.Menu] returns. So
// does a "⋯" for a closed section, or for the rest of one.
//
// A sidebar that's placed in a layout without Beside has no edge. It's the rail if it was
// folded, or is given less than its narrowest.
//
// # Looks
//
// [Sidebar.Look] sets how the current page is marked:
//
//   - [Bar] has a bar before it, on a soft fill.
//   - [Filled] puts it on a solid fill.
//   - [Soft] puts it on a soft fill.
//   - [Plain] has a thin bar before it, without a fill.
//
// [Sidebar.Frame] sets what sets the sidebar apart from the page:
//
//   - [Divided] is a line between them.
//   - [Panel] is a fill of another shade.
//   - [Boxed] is a border around the sidebar, with the title on it.
//   - [Bare] is nothing.
//
// Any look goes with any frame, and [Sidebar.Tone] colors them. The edge can be dragged
// with every frame. With Panel and Bare, it shows once the pointer is on it. Boxed in the
// Bar look:
//
//	╭─ ✿ bloom ops ───────────╮
//	│  WORKSPACE              │
//	│  ⌂ Overview          1  │
//	│▌ ▲ Deployments     3 2  │
//	│  ◇ Services ▸           │
//	╰─────────────────────────╯
//
// For anything else, such as another border or other glyphs, give [Sidebar.Styles] or
// [Sidebar.StylesFunc] a [Styles], starting from [StylesFor] a look, a frame and a tone.
//
// # Keys
//
// Each page shows the key that goes to it. That's its [Item.Key], or else a number for the
// first nine pages that aren't in a branch. To do without the numbers, disable
// [KeyMap.Jump]. To let the user rebind an [Item.Key], give it an ID, and register it with
// [key.Register].
//
// These keys work wherever the focus is, unless what has it takes them first:
//
//	sidebar.rail      ctrl+b       fold to the rail, or unfold
//	sidebar.close     esc          hide the sidebar that's over the page
//	sidebar.prev      alt+up       go to the page before the current one
//	sidebar.next      alt+down     go to the page after it
//	sidebar.jump-1    1            go to the first page, and so on up to sidebar.jump-9
//
// These work while the sidebar has the focus:
//
//	sidebar.up        ↑ k          move to the item before
//	sidebar.down      ↓ j          move to the item after
//	sidebar.first     home         move to the first item
//	sidebar.last      end          move to the last item
//	sidebar.go        enter space  go to the page, or open or close the branch or section
//	sidebar.expand    → l          open the branch, or move into it
//	sidebar.collapse  ← h          close the branch, or move out of it
//	sidebar.narrower  shift+← H    make the sidebar narrower, or fold it
//	sidebar.wider     shift+→ L    make it wider, or unfold it
//	sidebar.filter    /            filter the items
//	sidebar.menu      shift+f10    open the menu of the item
//
// While the filter is open, esc clears it, as sidebar.clear-filter, and the letters are
// typed into it. The arrows and enter work as before.
package sidebar
