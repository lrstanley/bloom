// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package rebind is a keybinding editor: a screen with every key binding of a program, where
// the user presses the keys they want instead.
//
//	m.keymap, err = key.NewMap(file.Keys) // what the user set before
//	m.ui = bloom.New(bloom.WithFocus(&m.focus), bloom.WithKeymap(m.keymap))
//
//	m.editor = rebind.New(m.keymap).
//		Only(func(b key.Binding) bool { return !strings.HasPrefix(b.ID, "internal.") }).
//		Group("app", "Everywhere").
//		SaveWith(func(overrides map[string][]string) error {
//			file.Keys = overrides
//			return file.Write()
//		}).
//		FocusFrom(&m.focus)
//
// It lists the bindings that are registered with [key.Register], under the widget that each
// belongs to, which is the part of its ID before the dot. A program registers those of every
// petal it imports, so [Model.Only] leaves out what it doesn't use. Bindings that are
// disabled by default aren't listed.
//
// The editor changes the keymap itself. If that's also the one of [bloom.WithKeymap], a new
// key works at once, in the editor as well.
//
// It fills the space it's given, and scrolls. Pass it every message, after the root:
//
//	cmd := m.ui.Update(msg)
//	changed, _ := m.editor.Update(msg, m.ui.Frame())
//	return m, tea.Batch(cmd, changed)
//
// To only show the keys that work now, use the help package.
//
// # Pressing a key
//
// A binding has one key or more, and left and right pick one of them, or the "+" after the
// last. Enter or a click then records what goes there. The next key the user presses is it,
// whatever it does elsewhere: ctrl+c too. If another follows within [Model.Wait], the two are
// a sequence, such as "g g". Enter ends the recording at once, and backspace takes back the
// last key. As the first key, those two are recorded themselves.
//
// Only esc can't be pressed, since it cancels. The Type key has a key written as text
// instead, which also does for one that the terminal doesn't send, or that it keeps to
// itself.
//
// # Conflicts
//
// Two bindings that are registered together can't have the same key. Before the editor binds
// one that's taken, it says by which binding, and asks what to do:
//
//   - Swap gives the other one the key that this one had
//   - Unbind takes the key from the other one
//   - Keep both leaves it, and the key does what the first handler that gets it does
//
// A conflict that's in the keymap already, for example from the config file, shows beside
// both bindings. The Conflict key goes from one to the next.
//
// A key that another binding's sequence starts with, such as "g" beside "g g", works as well,
// but only once no other key followed for a moment. The editor says so as the key is pressed
// and beside the binding, and doesn't ask. It leaves out those that are like that by default.
//
// Two bindings that share a key by default don't conflict. They take turns, such as enter to
// open a row and enter to keep what's typed in it. The editor knows of conflicts only between
// the bindings of one [key.Register] call, which is most often one keymap. Those of two
// widgets can share a key, because only one of them has the focus. So register the bindings
// that work everywhere in the program in one call.
//
// # Modified
//
// A binding whose keys aren't the default ones has the mark "●", and its default keys at the
// end of its row. A click on either resets it, as the Reset key does. On a widget's row that
// resets the whole widget, and [Model.ResetAll] resets everything. Undo takes back a change
// or a reset.
//
// The mark "○" is on a binding that the config file gives its default keys. It keeps those
// once a later version of the program has others.
//
// # Saving
//
// [Model.Overrides] returns the keys that the user changed, by binding ID, as [key.NewMap]
// takes them. A binding without keys is turned off. What isn't in there has its default keys,
// so a config file needs nothing else:
//
//	[keys]
//	"files.delete" = ["ctrl+d"]
//	"files.top" = ["g g", "home"]
//	"app.quit" = []
//
// [Model.SaveWith] gives the editor a function that writes them. It runs after each change, in
// a command, and never twice at once. The editor shows that they were saved, or why not. A
// program can also save by itself, with each change that it gets with [Model.OnChange] or as
// a [ChangeMsg].
//
// # Search
//
// The search shows the bindings that have each of its words in their label, ID, keys or
// widget. A key in quotes, such as "k", finds only what that very key does, and the sequences
// that start with it. The Find key records one to search for. [Model.OnlyModified] shows only
// what's modified.
//
// # Keys
//
// The keys work while the editor has focus. They're bound by ID, and are in the editor's own
// list unless [Model.Only] leaves them out:
//
//	rebind.change        enter                 record a key; fold a widget
//	rebind.add           a, +                  record one more key
//	rebind.type          e                     write a key as text
//	rebind.remove        x, backspace, delete  take the picked key away
//	rebind.prev          left, h               pick the key before; fold
//	rebind.next          right, l              pick the key after; unfold
//	rebind.reset         r                     the default keys, of one or of a widget
//	rebind.undo          u, ctrl+z             take back the last change or reset
//	rebind.redo          U, ctrl+y             do it again, as ctrl+shift+z does
//	rebind.search        /, ctrl+f             search
//	rebind.clear-search  esc                   show every binding again
//	rebind.find          f                     press a key to search for it
//	rebind.modified      m                     show only what's modified
//	rebind.next-widget   ], ctrl+pgdown        the next widget
//	rebind.prev-widget   [, ctrl+pgup          the one before
//	rebind.conflict      c                     the next binding with a conflict
//	rebind.retry         ctrl+s                save again what couldn't be
//
// These work while a key is recorded or typed, and for the question about one that's taken:
//
//	rebind.keep          enter                 end it; the picked answer
//	rebind.back          backspace             take back the last key
//	rebind.cancel        esc                   change nothing
//	rebind.swap          s                     swap the keys
//	rebind.unbind        u                     take it from the other one
//	rebind.both          b                     keep both
//
// The cursor moves with the keys of the collection package, such as collection.up. See
// [Model.RowKeyMap].
//
// [bloom.Root.Update] routes the keys to the editor. A program that routes keys itself uses
// [Model.HandleKey], and only uses the keys that the editor didn't. It gets every key first
// while one is recorded or typed.
//
// # Styles
//
// The marks, the fills and how keys are drawn are in [Styles]. Give one to [Model.Styles], or
// build one in [Model.StylesFunc], starting from [DefaultStyles].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.WithKeymap]: https://pkg.go.dev/bloomfx.dev/bloom#WithKeymap
// [key.NewMap]: https://pkg.go.dev/bloomfx.dev/bloom/key#NewMap
// [key.Register]: https://pkg.go.dev/bloomfx.dev/bloom/key#Register
package rebind
