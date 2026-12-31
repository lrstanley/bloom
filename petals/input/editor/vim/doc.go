// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package vim has the keys of vim for an [editor.Editor], with its modes, operators,
// text objects, registers, macros and commands.
//
//	m.edit = editor.New(text).Keys(vim.New())
//
// The line under the text shows the mode, and the keys of a command so far.
//
// The keys do what they do in Neovim with its default options. A program doesn't rebind
// them, since what one does depends on the ones before it. The keys of the find bar and
// of the menu of completions can be changed as in any editor.
//
// # Commands
//
// These are typed after a colon. All of them take a range first, such as "%", "2,5" or
// "'<,'>", if they work on lines:
//
//	:12                     go to a line
//	:s/what/with/gi         replace text, where what is a regular expression of Go
//	:d :y :j :> :<          delete, copy, join, indent and dedent lines
//	:sort :sort! :sort u    sort lines, backwards or without those that are the same
//	:u :red :noh            undo, redo, and end the search
//	:set                    nu, rnu, wrap, list and ro, or with no before them, and
//	                        ts=4 and so=2 for the width of a tab and the rows around the caret
//
// Any other command goes to the program as a [CommandMsg], or to [Keys.OnCommand]. That's
// how to save a file and quit:
//
//	case vim.CommandMsg:
//		switch msg.Name {
//		case "w":
//			return m, m.save()
//		case "q":
//			return m, tea.Quit
//		}
//
// # What's in it
//
//	motions     h j k l w b e ge W B E gE 0 ^ $ g_ | + - _ gg G { } % H M L
//	            f F t T ; , n N * # ` ' gj gk
//	operators   d c y > < gu gU g~ gc
//	objects     iw iW i" i' i` i( i[ i{ i< ip, and the same with a
//	changes     x X D C s S Y r R J gJ ~ p P . u ctrl+r ctrl+a ctrl+x
//	insert      i a I A o O gi, and in it ctrl+w ctrl+u ctrl+t ctrl+d ctrl+r ctrl+n ctrl+k
//	visual      v V ctrl+v o gv, with I and A in a block
//	registers   "a to "z, "A to add to one, "0, "_ and "+ for the clipboard
//	macros      q @ @@
//	marks       m ` ' and ctrl+o, ctrl+i to go through the jumps
//	scrolling   ctrl+d ctrl+u ctrl+f ctrl+b ctrl+e ctrl+y zt zz zb
//	folds       za zo zc zM zR, with [editor.Editor.Folding]
//	code        gd K ]d [d, for what [editor.Assist] and the diagnostics know
//
// # What differs
//
// Regular expressions, in a search as well as in :s, are those of [regexp]. A search only
// is one if that's switched on in the find bar, and the keys typed in the bar or after a
// colon aren't recorded in a macro. There are no text objects for sentences and tags, and
// no windows, since those are up to the program.
package vim
