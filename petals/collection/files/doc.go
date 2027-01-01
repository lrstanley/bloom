// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package files is a browser of files, and a picker of them. It shows the
// parent of the current directory, the directory itself, and a preview of
// what's under the cursor, side by side. It can also show a tree, or a single
// column for a dialog.
//
//	disk, at, err := files.DiskOf(".")
//	if err != nil {
//		return err
//	}
//	m.files = files.New(disk.FS()).At(at).Multiple(true).FocusFrom(&m.focus).
//		OnPick(func(msg files.PickMsg) tea.Cmd { return m.open(msg.Entries) })
//
//	func (m *model) Init() tea.Cmd { return m.files.Init() }
//
// The browser only reads. To rename or delete files, the program adds keys with
// [Model.Keys], and calls [Model.Refresh] afterwards. It doesn't watch the
// filesystem for changes either.
//
// # Filesystems
//
// A browser reads any [fs.FS]. Which one decides what the user can reach:
//
//   - [DiskOf] returns the volume that a path is on, for a browser that can go
//     anywhere the program can.
//   - The FS of an [os.Root] keeps the user in one directory. Symbolic links
//     that lead out of it show as links that can't be opened. Use it when the
//     directory's contents aren't trusted. [os.DirFS] doesn't do this: it
//     follows links anywhere.
//   - Files in memory, such as an [embed.FS], a [zip.Reader], or a filesystem of
//     the program's own for a remote machine, work the same.
//
// Paths are those of [fs.FS]: separated by slashes, relative, and with "." as
// the root. Every path given to the browser is held inside the root.
//
// All reading happens in commands. A directory that was read before shows at
// once while it's read again. A slow one says that it's being read, and doesn't
// keep the user from going elsewhere.
//
// # Looks
//
// [Model.Look] sets the layout: [Miller] columns, a [Tree], or a [Single]
// column. Where it's narrow, the parent goes first, and then the preview. The
// breadcrumbs and the status line go where it's short.
//
// A browser fills the space it's given. In a dialog, which is as large as what's
// in it asks for, give it a fixed size, so that the dialog keeps still:
//
//	dialog.Body(bloom.Row(bloom.Fixed(58, bloom.Column(bloom.Fixed(12, m.picker)))))
//
// [Model.Icons] sets the glyphs before the names. The default, [PlainIcons],
// needs no special font.
//
// # What shows, and what can be picked
//
// [Model.Skip], [Model.Glob] and [Model.Sort] decide which files show, in which
// order. By default, hidden files don't, nor those that a .gitignore file
// ignores. Files that a program generated can be left out too, as a
// .gitattributes file or the comment at their top says. The user has a key for
// each. See [bloomfx.dev/petals/walk] for the rules. The user narrows them down
// with a filter, which takes letters of a name, or patterns such as "*.go
// *.mod". A jump opens a [bloomfx.dev/petals/collection/finder] of the paths
// below the current directory that show, up to a million. It takes the same
// letters and patterns.
//
// [Model.Picks] sets whether files or directories are picked, and
// [Model.Multiple] lets several be marked, in any number of directories.
// [Model.Reject] rules entries out, and says why.
//
// # Previews
//
// The browser previews directories, text, and PNG, JPEG and GIF images. Other
// formats work if the program imports their decoder for the image package.
// [Model.Previewer] adds previews of other files, and [Model.Highlight] styles
// text by its syntax. Photos show the right way up. A terminal that can draw
// images does (see [bloom.Picture]). Others show them with half blocks, or with
// 16 colors or fewer, only their size.
//
// # Safety
//
// Files can come from anywhere, and moving the cursor onto one is enough to
// read it. The browser therefore takes care of these:
//
//   - Escape sequences in names and contents show as text, and so do characters
//     that reverse or hide text. See [Clean], which is also for text that the
//     program shows from [Model.Previewer].
//   - Only regular files are opened. A pipe or a device could hang, or do
//     something.
//   - [Model.Limits] bounds how much of a file is read, and how large an image
//     is once it's decoded. A preview that takes too long is given up, and a
//     decoder that panics doesn't take the program with it.
//   - Files that likely hold secrets don't show until the user asks for it. See
//     [Model.Conceal].
//   - No other program is run, for any file.
//
// The program has to do the rest. What's picked is a path, and the file there
// can change before it's opened. Open it through the same [fs.FS], or the same
// [os.Root], as the browser. Don't rely on [Model.Reject] or [Model.Glob] to
// keep the user from a file, but check again what was picked.
//
// # Mouse
//
// A click moves the cursor, or marks a file with [Model.Multiple], and a double
// click opens a directory or picks a file. A click on a crumb, or in the parent
// or the preview, goes there. The wheel scrolls what it's over.
//
// # Keys
//
// The browser's own bindings are in [DefaultKeyMap], with these IDs:
//
//	files.enter          right, l            go into the directory
//	files.up             left, h, backspace  go to the parent directory
//	files.pick           o                   pick what's marked, or under the cursor
//	files.pick-here      O                   pick the current directory
//	files.clear-marks    esc                 take off every mark
//	files.hidden         .                   show or hide hidden files
//	files.ignored        i                   show or hide what .gitignore ignores
//	files.generated      I                   show or hide generated files
//	files.jump           z                   find a path below here
//	files.jump-go        enter               go to the path (while finding)
//	files.jump-close     esc                 stop finding (while finding)
//	files.bookmarks      b                   list the bookmarks
//	files.bookmark       B                   bookmark the directory, or stop to
//	files.refresh        r                   read the directory again
//	files.preview        p                   show or hide the preview
//	files.preview-up     K                   scroll the preview up
//	files.preview-down   J                   scroll the preview down
//	files.show-contents  v                   show a file that may hold secrets
//
// The rows take the keys of [bloomfx.dev/petals/collection/tree]: the arrows
// and j and k move, space marks, / filters, and enter opens a directory or
// picks a file. In a [Tree], right and left expand and collapse directories.
// While finding, the other keys are the finder's.
//
// The bindings are on the browser's node, and [bloom.Root.Update] routes keys
// to them while it has the focus. Pass every message to [Model.Update] after
// that, because the preview follows the cursor there.
//
// # Styles
//
// [Model.Boxed] puts the browser in a box. For anything else, give a [Styles]
// to [Model.Styles], or build one in [Model.StylesFunc]. [StylesFor] returns
// the styles of a look, as a starting point.
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package files
