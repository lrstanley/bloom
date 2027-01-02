// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package petals is bloom's library of ready-made widgets, called petals.
// Each package holds the petals of one category:
//
//   - [bloomfx.dev/petals/collection] is the model behind every
//     list-like petal.
//   - [bloomfx.dev/petals/collection/list] is a list to move through, filter
//     and pick from.
//   - [bloomfx.dev/petals/collection/cards] is a grid of cards to move over in
//     two dimensions, as many side by side as fit.
//   - [bloomfx.dev/petals/collection/board] is a kanban board, whose cards the
//     user moves from column to column.
//   - [bloomfx.dev/petals/collection/table] is a data grid.
//   - [bloomfx.dev/petals/collection/treetable] is a table with a tree in its
//     first column, whose branches total what's inside them.
//   - [bloomfx.dev/petals/collection/tree] is a tree whose branches expand,
//     and can read their children when first asked for them.
//   - [bloomfx.dev/petals/collection/files] browses a filesystem in columns
//     or as a tree, previews files, and picks them.
//   - [bloomfx.dev/petals/collection/finder] finds one of many things, such as a
//     file, by a few letters of its name, and shows a preview of it.
//   - [bloomfx.dev/petals/walk] lists the files for those two, and for any program. It can
//     leave out what .gitignore ignores, and what a program generated.
//   - [bloomfx.dev/petals/collection/kv] lists labels with their values, such
//     as the details of something. Values can be copied, and secrets revealed.
//   - [bloomfx.dev/petals/collection/props] changes the settings of a program in
//     place, and resets them, which takes them out of its config file again.
//   - [bloomfx.dev/petals/collection/spreadsheet] is a grid of cells with formulas, for
//     small calculations, with the sum and the average of what's selected.
//   - [bloomfx.dev/petals/content/chat] shows a conversation with an agent, with the tools
//     it calls and text as it's being written, however long it is.
//   - [bloomfx.dev/petals/content/code] shows source code or any other file,
//     with line numbers, syntax highlighting, a search, diagnostics, folds and
//     a minimap. [bloomfx.dev/petals/content/code/lang] highlights more than
//     100 languages, bloomfx.dev/petals/content/code/syntax/chroma and the packages
//     beside it, each a module of its own, do it with other libraries, and
//     [bloomfx.dev/petals/content/code/syntax] is what a highlighter
//     of your own implements.
//   - [bloomfx.dev/petals/content/data] explores structured data, such as a
//     JSON file, as a tree that folds, with a filter for paths and conditions.
//     [bloomfx.dev/petals/content/data/yaml], a module of its own, reads YAML
//     for it.
//   - [bloomfx.dev/petals/content/markdown], a module of its own, shows
//     Markdown, with a search, links to follow, and its contents to jump
//     around with, beside the text or anywhere else.
//   - [bloomfx.dev/petals/content/diff] shows what changed in files, side by side or
//     in one column, with the words that differ marked and actions for each hunk. It
//     compares texts, and reads and writes patches.
//   - [bloomfx.dev/petals/content/hex] shows bytes as numbers and as characters, with
//     a search, parts that stand out, and an inspector of the bytes at the cursor.
//   - [bloomfx.dev/petals/content/timeline] shows what happened, as events on a
//     rail, grouped by day.
//   - [bloomfx.dev/petals/overlay] holds what goes over the rest of
//     a program: popovers, hover cards, and dialogs that ask a question.
//   - [bloomfx.dev/petals/overlay/sheet] is a panel that slides in from an edge of
//     the screen, such as for the details of something, or a log.
//   - [bloomfx.dev/petals/overlay/tour] leads the user through a program, and
//     shows what's new in it.
//   - [bloomfx.dev/petals/feedback] shows status and progress, for example
//     whether an action can run or how many downloads are going, and has
//     badges, tags and avatars.
//   - [bloomfx.dev/petals/feedback/toast] shows brief messages over
//     a program.
//   - [bloomfx.dev/petals/feedback/alert] shows messages in the page, such as
//     a callout or a banner, with buttons to do something about them.
//   - [bloomfx.dev/petals/feedback/blank] shows what goes where there's
//     nothing to show, such as in an empty list or after an error.
//   - [bloomfx.dev/petals/feedback/gauge] shows how full things are and what
//     they're made of, as meters, a split bar or an arc.
//   - [bloomfx.dev/petals/feedback/timer] shows time that passes, as a stopwatch
//     with laps, a countdown, or how long until something expires.
//   - [bloomfx.dev/petals/input] is for entering text and numbers.
//   - [bloomfx.dev/petals/input/editor] edits code, with completions and
//     problems from what knows the language. Its keys are those of most
//     editors, or from [bloomfx.dev/petals/input/editor/vim] those of vim.
//     [bloomfx.dev/petals/input/editor/lsp] connects it to a language server,
//     in a process of its own or in the program.
//   - [bloomfx.dev/petals/input/query] is a search field whose filters, such as
//     status:open, become chips, with suggestions, a history and saved searches.
//   - [bloomfx.dev/petals/input/prompt] is where messages to an agent are written,
//     with commands, mentions of files, attachments, modes and a queue.
//   - [bloomfx.dev/petals/control] is for choices and actions: buttons,
//     radio buttons, checkboxes, switches, sliders and ratings.
//   - [bloomfx.dev/petals/control/dropdown] holds fields that open a menu of
//     options, such as a select, a multi-select or a combobox, and one for tags.
//   - [bloomfx.dev/petals/control/datetime] picks a date, or a range of dates,
//     from a calendar, and has fields for times and durations.
//   - [bloomfx.dev/petals/control/colors] picks a color, in a panel or in
//     a field that opens one.
//   - [bloomfx.dev/petals/control/toolbar] joins buttons into a group or a
//     toolbar, with toggles, split buttons, and a menu of what doesn't fit.
//   - [bloomfx.dev/petals/control/transfer] moves items between two lists,
//     from what's available to what's chosen.
//   - [bloomfx.dev/petals/form] arranges inputs and controls as labeled fields,
//     checks them, and submits them, on one page or as a wizard.
//   - [bloomfx.dev/petals/ask] asks questions one at a time in a plain command, and
//     shows the work between them. What was answered and done stays in the terminal.
//   - [bloomfx.dev/petals/nav] is for moving around a program with tabs,
//     breadcrumbs, steps and pages, for panes that the user can resize, and for
//     showing its state in a status bar.
//   - [bloomfx.dev/petals/nav/accordion] has sections that fold open and shut
//     under their headers, to save space.
//   - [bloomfx.dev/petals/nav/sidebar] lists the pages of a program down its
//     side, with content of the program's own among them, and folds to a rail
//     of icons.
//   - [bloomfx.dev/petals/nav/menu] is a menu of actions, for a right click
//     or a button, with submenus, and a menu bar.
//   - [bloomfx.dev/petals/nav/palette] is a command palette, which searches
//     every action from one box.
//   - [bloomfx.dev/petals/chart] draws lines, points, bars, candles and filled
//     histories, also live, on axes with a legend and a crosshair, and zooms into them. It also
//     shows the parts of a whole, as a donut, a disc or a strip, and numbers that
//     matter, as tiles with their change and trend.
//   - [bloomfx.dev/petals/chart/treemap] shows what takes up the most of
//     a whole, such as a disk, in tiles to zoom into.
//   - [bloomfx.dev/petals/chart/heatmap] colors the cells of a grid by their
//     values, or the days of a year as a calendar, with a cursor to open them.
//   - [bloomfx.dev/petals/chart/barlist] ranks items by a value, with a bar for
//     each, such as the busiest routes of a server, to open them.
//   - [bloomfx.dev/petals/chart/gantt] shows tasks as bars over time, such as a
//     roadmap, with what waits for what, and moves them to other days.
//   - [bloomfx.dev/petals/chart/graph] shows nodes and the edges between them, such
//     as the jobs of a pipeline or services that call each other, laid out by itself.
//   - [bloomfx.dev/petals/chart/ridge] shows how values are spread, such as
//     latencies, with a ridge for each moment or each thing to compare, one behind
//     the other.
//   - [bloomfx.dev/petals/chart/trace] shows where the time of a request or a build
//     went, as lanes, a flame graph or a waterfall, to zoom into.
//   - [bloomfx.dev/petals/chart/world] shows the earth, flat or as a globe, with
//     countries colored by their values, places, and what goes on between them.
//   - [bloomfx.dev/petals/media/ambient] shows living backdrops, such as rain, stars,
//     fire or an aurora, behind a splash screen, a login or an empty page.
//   - [bloomfx.dev/petals/media/fig] shows titles, clocks and metrics in
//     large letters and digits, and text in FIGlet fonts.
//   - [bloomfx.dev/petals/media/glyphs] picks a character or an emoji to insert or
//     copy, from those of Unicode, or an icon from the program's own.
//   - [bloomfx.dev/petals/media/minimap] shows all of a long text in a few
//     columns beside it, with the part in sight and the lines that matter marked.
//   - [bloomfx.dev/petals/media/picture] shows images, with captions, as
//     thumbnails, or in a viewer to zoom into, and reads them from files.
//   - [bloomfx.dev/petals/media/qr] shows text as a QR code to scan, such as a
//     link to open on a phone.
//   - [bloomfx.dev/petals/media/terminal] runs a program in a terminal of its own, such as the
//     user's shell, any other process, or a Bubble Tea program inside this one.
//     [bloomfx.dev/petals/media/terminal/ghostty] is its emulator, as is
//     bloomfx.dev/petals/media/terminal/cvt, a module of its own, or one that you bring.
//   - [bloomfx.dev/petals/help] shows the keys that work now.
//   - [bloomfx.dev/petals/help/rebind] lets the user change the keys.
//
// Every petal is drawn from [bloomfx.dev/bloom/style] roles, never from
// colors. It takes its keys from a [bloomfx.dev/bloom/key] keymap with
// stable IDs, and is placed in a layout like any other bloom child.
//
// # Themes and looks
//
// A petal is drawn with the theme of the program's Root. Set that theme once
// with [bloom.WithTheme], and change it with [bloom.Root.SetTheme]. The
// petal is drawn for the background layer, unless a box around it sets the
// theme and layer of its contents with [bloom.BoxNode.Theme]:
//
//	panel := theme.On(style.Surface)
//	bloom.Box(panel.Box(style.Idle), m.files).Theme(panel)
//
// A petal has its own options for how it looks, such as a button's tone and
// a list's look:
//
//	save := control.NewButton("Save").Tone(style.Primary)
//	files := list.New(items).Look(list.Inverted).Boxed(true)
//
// For a look that no option gives, start from the styles that a petal's
// StylesFor function makes. They are plain structs. Change them, then pass
// them to Styles if they stay as they are, or to StylesFunc to make them
// from the theme each time the petal is drawn:
//
//	save.StylesFunc(func(sc style.Scope) control.ButtonStyles {
//		st := control.ButtonStylesFor(sc, style.Primary, style.Solid)
//		st.Open, st.Close = "‹", "›"
//		return st
//	})
//
// To change every petal in a part of the screen instead, put a box around
// them with a [style.Override]. It can change the theme they are drawn with,
// and the styles that petals of one kind make from it:
//
//	bracketed := style.NewOverride(style.WithStyles(func(_ style.Scope, st *control.ButtonStyles) {
//		st.Open, st.Close = "‹", "›"
//	}))
//	bloom.Box(lipgloss.NewStyle(), m.buttons).Override(bracketed)
//
// Styles given to a petal itself win over an override. A petal that is
// placed over the whole screen, such as a toast or the command palette, takes
// only the root's theme.
//
// # Messages and keys
//
// Give every message to [bloom.Root.Update] first, then to each petal that
// has an Update. A petal's Update handles the petal's own messages, such as
// the frames of its animations or text the terminal pastes:
//
//	cmd := m.ui.Update(msg)
//	fcmd, _ := m.files.Update(msg, m.ui.Frame())
//	return m, tea.Batch(cmd, fcmd)
//
// Key presses reach a petal through the Root, which gives them to the
// bindings on the petal's node, so a petal's Update ignores them. A program
// that routes keys itself, without the Root, passes them to the HandleKey of
// the petal that should have them instead:
//
//	case tea.KeyPressMsg:
//		cmd, used := m.files.HandleKey(msg, m.ui.Frame())
//
// [bloom.WithTheme]: https://pkg.go.dev/bloomfx.dev/bloom#WithTheme
// [bloom.Root.SetTheme]: https://pkg.go.dev/bloomfx.dev/bloom#Root.SetTheme
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.BoxNode.Theme]: https://pkg.go.dev/bloomfx.dev/bloom#BoxNode.Theme
package petals
