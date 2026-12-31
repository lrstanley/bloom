// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package code shows code, such as a file or a snippet, with its keywords and
// strings in color, line numbers, and what there is to say about its lines: who
// changed them, whether the tests run them, and what's wrong with them.
//
//	    1 ┃ package main
//	    2
//	  ! 3 ┃ import "fmt"  ■ "fmt" is unused
//	    4
//	    5 ┃ func main() {
//
//	m.file = code.New(string(data)).
//		Title("main.go").
//		Highlighter(lang.For("main.go")).
//		Boxed(true).
//		FocusFrom(&m.focus)
//
// Return [View.Init] from the model's Init, and give [View.Update] every message.
//
// To edit the text, use [bloomfx.dev/petals/input/editor], which shows it in a view
// like this one.
//
// # Colors
//
// [View.Highlighter] takes what finds the keywords, strings and so on. There are three
// places to get one from:
//
//   - [bloomfx.dev/petals/content/code/lang] has more than 100 languages. It needs no
//     other module, and is fast enough to read a line while it's drawn.
//   - [bloomfx.dev/petals/content/code/syntax/chroma] uses chroma, which has hundreds.
//     [bloomfx.dev/petals/content/code/syntax/glint] and
//     [bloomfx.dev/petals/content/code/syntax/crayon] use glint and crayon, which are
//     faster than chroma, but young and experimental. Each is a module of its own, so
//     that only the programs that use one depend on it.
//   - It's an interface with one method, for a highlighter of your own. See
//     [bloomfx.dev/petals/content/code/syntax].
//
// [View.Names] adds what only a compiler or a language server knows, such as which names
// are types.
//
// The highlighter says what each part is, and the theme says what color that has. The
// view checks each color against what it's drawn on, such as a highlighted line or the
// match of a search. It makes a color lighter or darker where it couldn't be read. This
// also goes for colors that a program puts in the [Styles] itself.
//
// # What's in the file
//
// The view shows every byte of the text, and sends none of it to the terminal as it is,
// so a file can't change the terminal's state or hide anything:
//
//   - An escape sequence is drawn as the characters it's made of, such as "^[[31m".
//   - Characters that can't be seen, or that turn around the direction of the text, are
//     drawn as codes, such as "<200b>" and "<202e>". So are bytes that aren't UTF-8.
//   - The "\r" of "\r\n" isn't shown if every line ends that way. If only some do,
//     they show "^M".
//
// They're the notation of vim. Copying takes the characters themselves.
// [View.Whitespace] shows spaces, tabs and line ends too.
//
// # Beside the lines
//
// From left to right, the columns are:
//
//   - [View.Diagnostics]: a sign for the worst problem of a line. The part it's about is
//     underlined, and the message is after the end of the line (see [View.Messages]).
//   - [View.Numbers]: the line numbers, from [View.FirstLine].
//   - [View.Bars]: whether the tests run a line, or how it was changed.
//   - [View.Folding]: a sign to fold a block away, and to open it again.
//
// [View.Blame] shows any text about a line at the right of it, such as who last changed
// it.
//
// [View.HighlightLines] puts a color behind lines, for example those that a link points
// to. [View.Minimap] adds an overview of all of the text. If its look is
// [minimap.MarksOnly], it takes no room, and puts its marks on the scrollbar.
//
// # Finding one's way
//
// These are off by default:
//
//   - [View.Guides] draws a line down from where a block is indented. That of the block
//     that the caret is in stands out, or is the only one.
//   - [View.Sticky] keeps the first lines of the function and the blocks around the top of
//     the text in sight above it. [View.Scopes] returns them, for example to show them
//     somewhere else.
//   - [View.HighlightWord] marks the other uses of the word at the caret.
//   - [View.Swatches] draws a color that's written in the text, such as #ff8800, in itself.
//
// # Search
//
// The / key opens a bar under the text to find something in it (see
// [View.OpenFind]). The matches are marked as the user types, and it says how many there
// are. After enter, the n and N keys go through them.
//
// A program can search too. [View.Find] takes what the user can enter in the bar, and
// [View.Search] a regular expression. [View.Matches] tells which match was gone to, of
// how many.
//
// # Mouse
//
// Dragging selects text, a double click a word, and a triple click a line. A press on a
// line number selects the line, and dragging from there, the lines up to the pointer. With
// shift held, it selects all lines from the one before. The
// view then sends a [LinesMsg], for example to make a link to them.
//
// # Keys
//
// The bindings are in [DefaultKeyMap], with these IDs:
//
//	code.up            up, k             scroll up
//	code.down          down, j           scroll down
//	code.left          left, h           scroll left
//	code.right         right, l          scroll right
//	code.page-up       pgup, b           scroll up a page
//	code.page-down     pgdown, f, space  scroll down a page
//	code.half-up       ctrl+u, u         scroll up half a page
//	code.half-down     ctrl+d, d         scroll down half a page
//	code.top           home, g           go to the start
//	code.bottom        end, G            go to the end
//	code.find          /, ctrl+f         find something in the text
//	code.next          n                 go to the next match
//	code.prev          N                 go to the match before
//	code.next-problem  ]                 go to the next diagnostic
//	code.prev-problem  [                 go to the diagnostic before
//	code.copy          y                 copy what's selected, or all
//	code.copy-all      Y                 copy all
//	code.clear         esc               end the search and the selection
//	code.wrap          w                 wrap the lines, or scroll them sideways
//	code.whitespace    s                 show spaces, tabs and line ends
//	code.fold-all      -                 fold all blocks away, with [View.Folding]
//	code.unfold-all    +, =              open all folds
//
// While the find bar is typed in, these work, besides those of
// [bloomfx.dev/petals/input/textedit]. They are in [DefaultFindKeyMap]:
//
//	find.done          enter                   go on in the text, at the match
//	find.next          down                    go to the next match
//	find.prev          up, shift+enter         go to the match before
//	find.case          alt+c                   tell upper case from lower case
//	find.word          alt+w                   find only whole words
//	find.regexp        alt+r                   find a regular expression
//	find.field         tab, shift+tab          go to what to replace it with, and back
//	find.replace       enter                   replace the match
//	find.replace-all   alt+enter, ctrl+enter   replace all matches
//	find.close         esc                     close the bar and end the search
package code
