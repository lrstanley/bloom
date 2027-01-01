// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package diff shows what changed in files, side by side or in one column, with the words
// that differ marked. Each hunk can be folded, and have actions such as staging it.
//
//	▾ @@ -5,4 +5,4 @@ func main()                    stage s  revert r
//	 5   func main() {                │ 5   func main() {
//	 6 -     fmt.Println("hello")     │ 6 +     fmt.Println("hi")
//	 7   }                            │ 7   }
//
//	m.diff = diff.New(diff.Compare("main.go", "main.go", before, after)).
//		Highlighter(lang.For).
//		Boxed(true).
//		FocusFrom(&m.focus)
//
// Return [View.Init] from the model's Init, and give [View.Update] every message.
//
// # Where the changes come from
//
// [Compare] finds what changed between two texts, and [Parse] reads a patch, such as the
// output of git diff. Both return a [File], which has the changes as [Hunk]s, and a view
// takes any number of them.
//
// A patch only has the lines around each change. With [File.WithOld], a file from one gets
// the rest of the text too, so that the view can show it. [Compare] always has all of it.
//
// [File.Patch] writes a patch of all hunks or of some, for example to stage them with git
// apply. [File.Revert] returns the file without the changes of a hunk.
//
// The changes are few rather than the fewest there could be. In a text with many of them,
// that would take too long to find.
//
// # Layout
//
// [View.Mode] sets whether the texts are side by side, or in one column with the removed
// lines above the added ones. By default, it depends on how wide the view is. Side by side,
// a line is next to the one it was before, if they're alike, and both sides scroll at once.
//
// [Fills], the default [Look], has a color behind the lines that changed. [Bars] has a bar
// beside them instead, and is quieter. In both, the words that differ stand out. Where a
// terminal has 16 colors, the text of the lines is in color instead, and without colors, the
// words are underlined.
//
// The header of a hunk says which lines it has, as in a patch, and what they're in. With
// more than one file, each has a header too. The headers of the lines at the top stay in
// sight (see [View.Sticky]).
//
// Lines that didn't change are left out, and a row says how many. A click on it shows them,
// and so does the e key for those around the current hunk.
//
// # Actions
//
// The view is always at a hunk, whose header is marked (see [View.Current]). It's the one
// that the user went to, or if that's scrolled away, one that's in sight. The keys of the
// [View.Actions] are for this hunk, and each hunk has their buttons:
//
//	m.diff.Actions(diff.Stage(), diff.Revert())
//
// The view doesn't change any file. It sends an [ActionMsg], and the program does it, and
// then gives the view the new files with [View.SetFiles]. What's folded stays as it is.
// [View.Badge] shows the state of a hunk, for example that it's staged.
//
// # Colors
//
// [View.Highlighter] takes what finds the keywords, strings and so on in each file, as the
// view of [bloomfx.dev/petals/content/code] does. All of a file is read, if it's known, so a
// comment that started before the hunk has the right color too.
//
// What a file or a patch holds is never sent to the terminal as it is. Characters that
// can't be shown are drawn as codes, such as "^[". If only some lines end in "\r\n", they
// show "^M".
//
// # Mouse
//
// A click on a header folds the hunk or the file, and one on a line goes to its hunk.
// Dragging selects text, on one side if there are two. Copying it leaves out the numbers and
// the headers, and joins lines that wrap.
//
// # Keys
//
// The bindings are in [DefaultKeyMap], with these IDs:
//
//	diff.up           up, k             scroll up
//	diff.down         down, j           scroll down
//	diff.left         left, h           scroll left
//	diff.right        right, l          scroll right
//	diff.page-up      pgup, b           scroll up a page
//	diff.page-down    pgdown, f, space  scroll down a page
//	diff.half-up      ctrl+u, u         scroll up half a page
//	diff.half-down    ctrl+d, d         scroll down half a page
//	diff.top          home, g           go to the start
//	diff.bottom       end, G            go to the end
//	diff.next-hunk    n, ]              go to the next hunk
//	diff.prev-hunk    N, p, [           go to the hunk before
//	diff.next-file    }                 go to the next file
//	diff.prev-file    {                 go to the file before
//	diff.fold         enter             fold the hunk, or open it
//	diff.fold-file    F                 fold the file, or open it
//	diff.fold-all     -                 fold all files, or all hunks of the only one
//	diff.unfold-all   +, =              open all files and hunks
//	diff.context      e                 show the lines around the hunk, or hide them
//	diff.all-context  E                 show all lines, or only those around the changes
//	diff.split        v                 put the texts side by side, or in one column
//	diff.wrap         w                 wrap the lines, or scroll them sideways
//	diff.copy         y                 copy what's selected, or the hunk as a patch
//	diff.copy-all     Y                 copy the patch of all files
//	diff.clear        esc               end the selection
//
// Those of [Stage] and [Revert] only work in a view that has them:
//
//	diff.stage        s                 stage the hunk
//	diff.revert       r                 revert the hunk
package diff
