// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package props is an inspector: a screen or a pane of settings that are changed in
// place, such as the settings of a program or the properties of an object.
//
//	m.settings = props.New(
//		props.Category("Editor",
//			props.Setting("editor.tab-size", "Tab size", input.NewNumber().Min(1).Max(8)).
//				Bind(&cfg.TabSize).Default(4).Help("How many columns a tab takes."),
//			props.Setting("editor.spaces", "Insert spaces", control.NewSwitch("")).
//				Bind(&cfg.Spaces).Default(true),
//		),
//		props.Category("Appearance",
//			props.Setting("theme", "Theme", dropdown.New(themes...)).
//				Bind(&cfg.Theme).Default("nord"),
//		),
//	).FocusFrom(&m.focus).IsSet(file.Has).SaveWith(m.save)
//
// Each [Setting] has a label and a control, which is any petal that takes input, or one of
// the program's own (see [Control]). The user moves between the settings with up and down,
// and changes the one under the cursor with left and right, or with enter. An inspector has
// one tab stop, however many settings it has.
//
// It fills the space it's given, and scrolls. Pass it every message, after the root:
//
//	cmd := m.ui.Update(msg)
//	changed, _ := m.settings.Update(msg, m.ui.Frame())
//	return m, tea.Batch(cmd, changed)
//
// For a dialog or a page that's filled in once and then submitted, use the form package.
//
// # Set, and its default
//
// A config file has only what someone chose to put in it. So the inspector tells these
// apart, by the mark before the label:
//
//	●   it's set, to something else than its default
//	○   it's set, to the same value as its default
//	    it isn't set, so it has its default
//
// Changing a setting sets it. Resetting it unsets it, which also gives it its default. The
// two show as the same value now, but not once a later version of the program has another
// default. A [Change] with Unset says to take the key out of the file, rather than to write
// the default to it.
//
// The user resets a setting with a click on its mark or on "↺", or with the Reset key. On
// a category, the key resets all that's in it. Undo brings it back, as it was.
//
// The inspector finds out what's set as it loads, from the first of these that it has:
//
//   - [Model.IsSet], a function that says whether the file has a key
//   - a pointer that's nil while the setting isn't set, if [Row.Bind] got one
//   - whether the value differs from the default
//
// The last one can't tell "○" from unset. With [Model.DropDefaults], a setting that the user
// changes back to its default is unset, for a program that doesn't need to tell them apart
// either.
//
// # Saving
//
// [Model.SaveWith] gives the inspector a function that writes changes to the file. It runs
// after each change, in a command, and never twice at once. The inspector shows that it
// saved, or why it couldn't. What couldn't be saved has the mark "!", and goes with the next
// save, or with the Retry key. An error made with [At] shows under its setting.
//
// A program can also save by itself. It gets each change with [Model.OnChange], or as
// a [ChangeMsg], and shows an error with [Model.SetErr]. What's typed is a change once the
// edit ends, which is with enter, or as the cursor or the focus leaves. Escape puts back what
// was there.
//
// Once the file changed from elsewhere, update the variables and call [Model.Load].
//
// # Arrangements
//
// [Model.Arrange] sets where the categories are:
//
//   - [Sections] has them under each other, and each folds
//   - [Flat] has one list, with the category before each label
//   - [Split] has them at the left, and the settings of one beside them
//   - [Tabbed] has them in tabs, above the settings of one
//
// A category in another one is a group under a heading. Settings outside of any category
// come first, and have a page called "General" in Split and Tabbed. In a narrow pane, Split
// has tabs too.
//
// # Looks
//
// [Model.Look] sets how each setting is drawn:
//
//   - [Lines] has one line for each, and describes the one under the cursor at the bottom
//   - [Detailed] has the description under each label, and the control at the right
//   - [Cards] is the same, in a box for each group
//   - [Grid] has two columns with a line between them, and no space around the groups
//
// All of them go with each arrangement. In a narrow pane there are no columns: each control
// goes at the right edge, or under its label when they don't both fit. A short pane has less
// of the description at the bottom, or none.
//
// [Model.Align] has the labels and the controls of Lines and Grid at the left, in the middle
// or at the right of their columns.
//
// # Search
//
// The search is above the settings. It shows those that have each of its words in their label,
// key, description, [Row.Terms] or category, whatever category is folded or in sight. Up
// and down still move the cursor while typing. [Model.OnlyModified] shows only what's set.
//
// # Marking a setting
//
// [Row.Overridden] marks one whose value comes from a flag or the environment in this run,
// with "◆". [Row.Locked] keeps one from being changed, and says why. [Row.Tag] puts a word
// after the label, for example "restart". [Row.When] shows a setting only while it
// matters.
//
// # Keys
//
// The keys work while the inspector has focus. They're bound by ID, so that
// a [key.Map] can rebind them:
//
//	props.change         enter, space          flip, pick, open or type; fold a category
//	props.less           left, h               a step back; turn off; fold
//	props.more           right, l              a step on; turn on; unfold
//	props.reset          r, backspace, delete  unset it, or all of a category
//	props.undo           u, ctrl+z             take back the last change or reset
//	props.redo           U, ctrl+y             do it again, as ctrl+shift+z does
//	props.commit         enter                 keep what's typed
//	props.cancel         esc                   put back what was there
//	props.search         /, ctrl+f             search
//	props.clear-search   esc                   show every setting again
//	props.modified       m                     show only what's set
//	props.next-category  ], ctrl+pgdown        the next category
//	props.prev-category  [, ctrl+pgup          the one before
//	props.next-pane      tab                   from the categories to the settings (Split)
//	props.prev-pane      shift+tab             from the settings to the categories (Split)
//	props.retry          ctrl+s                save again what couldn't be
//
// The cursor moves with the keys of the collection package, such as collection.up. See
// [Model.RowKeyMap]. A control has its own keys only while it's edited.
//
// [bloom.Root.Update] routes the keys to the inspector. A program that routes keys itself
// uses [Model.HandleKey].
//
// # Styles
//
// The marks, the fills and the widths are in [Styles]. Give one to [Model.Styles], or build
// one in [Model.StylesFunc], starting from [StylesFor]. The controls have styles of their own,
// and [Model.Fields] sets how all their fields are framed.
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [key.Map]: https://pkg.go.dev/bloomfx.dev/bloom/key#Map
package props
