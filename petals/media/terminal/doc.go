// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package terminal runs a program in a terminal of its own, as part of a layout: the user's
// shell, any other process, or a Bubble Tea program inside this one.
//
//	╭─ ~/src/bloom ───────────────────────────────────────╮
//	│$ go test ./...                                      │
//	│ok      bloomfx.dev/bloom        1.204s              │
//	│ok      bloomfx.dev/bloom/anim   0.311s              ┃
//	│$ █                                                  ┃
//	╰━━━━━━━━━━━━━━━━━━━━━━━──────────── ctrl+\ to leave ─╯
//
//	m.shell = terminal.New(ghostty.New, terminal.Shell()).
//		Look(terminal.Bordered).
//		FocusFrom(&m.focus)
//
//	func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.shell.Start()) }
//
// Give [View.Update] every message, as that's how the view learns that the program drew
// something. Call [View.Close] when the view isn't needed anymore, which ends the program.
//
// # Programs
//
// [Shell] is the user's shell, and [Exec] any other process, each on a pseudo-terminal. [Tea]
// runs a Bubble Tea model in this process, with an event loop of its own. Implement [Program]
// for anything else that reads and writes as a terminal does, such as a session over SSH.
//
// # Emulators
//
// What the program writes is read by an emulator. The view has none itself, so pass it an
// [Engine]:
//
//   - [bloomfx.dev/petals/media/terminal/ghostty] is the one of Ghostty. It's the one to
//     start with: it knows the most, and is the fastest.
//   - bloomfx.dev/petals/media/terminal/cvt, a module of its own, is the one of Charm. It
//     adds less to the size of a program.
//
// For another one, implement [Emulator], and test it with
// [bloomfx.dev/petals/media/terminal/terminaltest]. It doesn't have to be safe for concurrent
// use, and it can take its time: see below.
//
// # Speed
//
// The program, its emulator and the one around it don't wait for each other. Each view has a
// goroutine that owns the emulator. The layout draws the last frame that this made, which is
// there already, so moving the view around costs the same whatever runs in it. If a program
// writes more than can be read, hangs, or doesn't read what's typed, only its own terminal is
// behind. An emulator that panics ends its own terminal too, and nothing else.
//
// A frame is made once the program is done with it, which is right away for those that use
// synchronized output, as Bubble Tea does. While the view isn't drawn, such as in a tab that's
// not open, there are only a few frames a second, for the title and the like.
//
// [View.FPS] sets the most frames a second. The default is 60. For 120, the program around
// the view has to draw as many:
//
//	tea.NewProgram(m, tea.WithFPS(120))
//
// # Size
//
// A program is told the size of the view as by any terminal, so a shell sets $COLUMNS and $LINES
// to it, and wraps there. While the view is being resized, a program that fills the screen is told
// the next size once it has drawn the last one, so it's drawn as often as it can. See
// [View.ResizeEvery] to have it be told less often.
//
// # Colors
//
// What a program draws without a color, or in one of the 16 basic ones, is in those of the theme
// around the view ([Styles] has the 16), also when that changes. A program that asks for the
// default colors (OSC 10 and 11), or for whether they're dark (CSI ? 996 n), is told those of the
// theme too, and so is one that asks for any of the 16 (OSC 4). Programs that pick colors of their
// own have to do it again when the theme changes. Those that ask to be told (mode 2031), such as
// Neovim and Helix, are. So is a model of [Tea], with a [tea.BackgroundColorMsg].
//
// # Keyboard
//
// While the view has focus, the program gets all keys, also those that the program around it
// has bindings for. The release key, ctrl+\ by default, gives them back, and the keys of
// [KeyMap] then scroll, select and copy. So do the tab key and all else that's bound around
// the view. The enter key, or a click, gives the keyboard to the program again. Pressing the
// release key twice sends it to the program.
//
// With [View.CaptureOnFocus] off, a view that gets the focus doesn't take the keyboard until
// the user presses enter. It's for where the tab key goes through many fields.
//
// Some keys only reach a program if the terminal around it tells them apart. Ask for that in
// the View of your model:
//
//	v.KeyboardEnhancements.ReportEventTypes = true // for programs that want key releases
//	v.ReportFocus = true                           // for programs that want to know about that
//
// # Mouse
//
// A program that asks for the mouse gets clicks, drags, motion and the wheel. With shift held,
// they're the view's. In other programs, the wheel scrolls, and dragging selects text, which
// is then copied. Two clicks select a word, and three a line. With alt held, a drag selects a
// rectangle. A click on a link with ctrl held sends a [LinkMsg].
//
// # What programs tell
//
// The view sends a message when the program sets its title ([TitleMsg]), its directory
// ([DirMsg]) or how far it is ([ProgressMsg]), when it rings the bell ([BellMsg]), when it
// has something to tell the user ([NotifyMsg]), and when it ends ([ExitMsg]). A shell with
// integration also tells about its commands ([CommandMsg]). [View.State] has the last of each.
// With [Progress.Bar], it can go on to the terminal around the program.
//
// None of it is to be trusted more than the program is. The texts can have anything in them,
// so show them with [bloom.Text], which leaves out what could do harm, and ask before you open
// a link.
//
// # After the end
//
// When the program ends, what it drew stays, with a row that says how it ended. The enter key
// or the button in that row starts it again. To close the view instead, wait for [ExitMsg].
//
// # Keys
//
// The bindings are in [DefaultKeyMap], with these IDs. While the program has the keyboard:
//
//	terminal.release      ctrl+\                take the keyboard from the program
//	terminal.page-up      shift+pgup            scroll up a page
//	terminal.page-down    shift+pgdown          scroll down a page
//	terminal.top          shift+home            scroll to the start
//	terminal.bottom       shift+end             scroll to the end
//	terminal.copy         ctrl+shift+c, super+c copy what's selected
//
// Those that scroll are left to a program that fills the screen, as it has no history. While
// the program doesn't have the keyboard, these work too:
//
//	terminal.capture      enter, i              give the keyboard to the program
//	terminal.restart      enter, r              start the program again, once it has ended
//	terminal.line-up      up, k                 scroll up a row
//	terminal.line-down    down, j               scroll down a row
//	terminal.half-up      u, ctrl+u             scroll up half a page
//	terminal.half-down    d, ctrl+d             scroll down half a page
//	terminal.screen-up    pgup, ctrl+b          scroll up a page
//	terminal.screen-down  pgdown, ctrl+f, space scroll down a page
//	terminal.first        g, home               scroll to the start
//	terminal.last         G, end                scroll to the end
//	terminal.prev-prompt  [                     scroll to the command before
//	terminal.next-prompt  ]                     scroll to the next command
//	terminal.yank         y                     copy what's selected
//	terminal.clear        esc                   end the selection
package terminal
