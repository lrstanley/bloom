// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package editor edits code, or any other text of many lines, in the terminal. It has
// what one expects of an editor: undo, find and replace, indentation, matching brackets,
// completions, and problems shown where they are.
//
//	  1   package main
//	  2
//	  3   func main() {
//	  4 ┃     fmt.Pr
//	  5   }       │ Print   func(a ...any)  │
//	              │ Printf  func(format str…│
//	 INSERT                              4:8
//
//	m.edit = editor.New(string(data)).
//		Language(lang.For("main.go")).
//		FocusFrom(&m.focus)
//
// Return [Editor.Init] from the model's Init, and give [Editor.Update] every message. The
// editor sends a [ChangeMsg] when the text changed. [Editor.Text] returns the text, and
// [Editor.Modified] whether it's still to be saved.
//
// [Editor.Language] takes a language of [bloomfx.dev/petals/content/code/lang], or one that
// the program describes itself in the same way. It has the text highlighted, and tells the
// keys how to comment and indent it. [Editor.Highlighter] uses another highlighter.
//
// For a message or a comment in a form, use the text area of
// [bloomfx.dev/petals/input] instead.
//
// # The view
//
// The text is in a [code.View], which [Editor.View] returns. It has the options for how
// it looks, such as line numbers, wrapping, a border and what's beside the lines:
//
//	m.edit.View().Numbers(code.Relative).Minimap(code.MinimapBeside).Boxed(true)
//
// It also shows the text safely: what's typed or pasted can't change the terminal, and
// characters that can't be seen are drawn as codes. They stay in the text as they are.
//
// The wheel, the scrollbar and the minimap move the caret along, so that it stays in
// sight, with [Editor.ScrollMargin] rows around it. [Editor.ScrollMoves] turns that off.
//
// # Keys
//
// [Editor.Keys] sets what the keys do:
//
//   - [Modeless] keys are the default. They're those of most editors, where letters are
//     typed, shift selects, and ctrl with a letter does the rest.
//   - [bloomfx.dev/petals/input/editor/vim] has those of vim, with its modes.
//
// A program can make its own from the methods of [Editor]. See [Keys].
//
// The modeless keys are in [DefaultKeyMap]. Shift with a key that moves the caret
// selects, with the IDs editor.select-left and so on:
//
//	editor.left, right, up, down    arrows                       move
//	editor.word-left                ctrl+left, alt+left, alt+b   go back a word
//	editor.word-right               ctrl+right, alt+right, alt+f go on a word
//	editor.home                     home                         go to the line's text, or its start
//	editor.end                      end, ctrl+e                  go to the line's end
//	editor.page-up, page-down       pgup, pgdown                 go a page up or down
//	editor.top, bottom              ctrl+home, ctrl+end          go to the start or the end
//	editor.bracket                  alt+m, ctrl+shift+\          go to the matching bracket
//	editor.go-to-line               ctrl+g                       go to a line
//	editor.select-all               ctrl+a                       select everything
//	editor.select-line              ctrl+l                       select the line, then the next
//	editor.select-word              ctrl+d                       select the word
//	editor.clear                    esc                          end the selection and the search
//	editor.newline                  enter                        start a line
//	editor.line-below               ctrl+enter, alt+enter        start a line below this one
//	editor.line-above               ctrl+shift+enter, alt+shift+enter   start one above
//	editor.backspace, delete        backspace, delete            delete a character
//	editor.delete-word-left         ctrl+backspace, alt+backspace, ctrl+w   delete to the word's start
//	editor.delete-word-right        ctrl+delete, alt+delete, alt+d   delete to the word's end
//	editor.delete-line              ctrl+shift+k, alt+x          delete the lines
//	editor.delete-to-line-end       ctrl+k                       delete the rest of the line
//	editor.join                     ctrl+j, alt+j                join the lines
//	editor.indent, dedent           tab, shift+tab               indent the lines, or take it back
//	editor.comment                  ctrl+/                       comment the lines out, or back in
//	editor.move-up, move-down       alt+up, alt+down             move the lines
//	editor.copy-up, copy-down       alt+shift+up, alt+shift+down copy the lines
//	editor.undo, redo               ctrl+z, ctrl+y               undo, and redo
//	editor.copy, cut, paste         ctrl+c, ctrl+x, ctrl+v       use the clipboard
//	editor.find, replace            ctrl+f, ctrl+r               find text, and replace it
//	editor.next-match, prev-match   f3, shift+f3                 go through the matches
//	editor.next-problem, prev-problem   f8, shift+f8             go through the problems
//	editor.fold                     alt+-, ctrl+shift+[          fold the block at the caret, or open it
//	editor.fold-all, unfold-all     alt+0, alt+=                 fold all blocks, or open them
//	editor.complete                 ctrl+space                   complete what's typed
//	editor.hover                    f1, alt+k                    say what's at the caret
//	editor.signatures               alt+shift+k, ctrl+shift+space   say how the function is called
//	editor.definition               f12, alt+.                   go to where it's from
//	editor.format                   alt+shift+f                  format the text
//	editor.wrap                     alt+z                        wrap long lines
//	editor.whitespace               alt+s                        show spaces, tabs and line ends
//
// Tab types a tab only while the editor may be changed. In one that's read-only, it goes
// to the next thing to focus. Copy only has its keys while something is selected, so that
// ctrl+c can also quit the program.
//
// The keys of the find bar are in [code.DefaultFindKeyMap]. While the menu of completions
// is open, these come first. They're in [DefaultMenuKeyMap]:
//
//	complete.next, prev             down, up, ctrl+n, ctrl+p     go through the completions
//	complete.page-down, page-up     pgdown, pgup                 go through them faster
//	complete.accept                 tab, enter                   take the one that's selected
//	complete.close                  esc                          close the menu
//
// # What knows the language
//
// [Editor.Assist] takes what knows about the text: what's wrong with it, completions, what
// to say about what's at the caret, how a function is called, where a name is defined, what
// the names are, and how to format it. Each is a function that gets a [Doc], and runs
// outside the program's Update.
// They can come from:
//
//   - The program itself, for a language that only it has. The functions are all it takes.
//     See [Assist].
//   - A language server, such as gopls, with [bloomfx.dev/petals/input/editor/lsp]. The
//     server can also be a part of the program.
//   - [CompleteWords], which completes the words that are in the text.
//
// [Join] uses several of them at once.
//
// The menu of completions opens while a word is typed, and after a character that asks for
// it, such as ".". Those that start with what's typed come first, in the order of what
// knows the language, and then those that only have its letters. If a name is typed in full,
// enter starts a line rather than taking a longer one.
//
// While the arguments of a call are typed, a box above them says how the function is called,
// with the parameter that's next marked.
//
// When the mouse rests on a name, a box says what it is, and what's wrong with it. It stays
// while the pointer is on it, and the wheel scrolls it. [Editor.MouseHover] turns that off.
// The terminal then only reports the mouse while a button is down.
//
// # Large files
//
// Only the lines in sight are laid out and highlighted, so a file of a million lines
// takes as long to draw as a short one.
package editor
