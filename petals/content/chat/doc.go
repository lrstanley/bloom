// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package chat shows a conversation with an agent, or between people: who said what, text as
// it's being written, what the agent thinks, and the tools it calls with what came back:
//
//	▌ you 12:41
//	▌ TestShutdown is flaky. Find out why.
//
//	▌ claude 12:42                                         copy
//	│ ▸ Thought for 4.2s
//	│ ▸ ✓ Read 2 files, searched once server/server.go +2
//	│
//	│ ▾ ✗ Bash go test -race ./server  3 failed 12s
//	│   │ … 20 earlier lines
//	│   │ --- FAIL: TestShutdown (0.01s)
//	│
//	│ The workers are stopped before the last request is done▌
//	│
//	│ ⠋ Working 31s                                    ▼ latest
//
// Package [bloomfx.dev/petals/input/prompt] is where the user writes. The prompt example has
// both.
//
// # Messages
//
// Keep the conversation in the model, above where the user writes:
//
//	md := markdown.New("")
//	m.chat = chat.New().Format(func(r chat.Role) chat.Prose {
//		if r == chat.User {
//			return nil // as they wrote it
//		}
//		return md.Prose()
//	})
//
//	bloom.Column(bloom.Fill(m.chat), bloom.Auto(m.prompt))
//
// [Model.Add] adds a [Message] that's complete, and [Model.SetMessages] replaces all of them,
// for example with a session from a file. [Model.Start] adds one that's still to come, and the
// [Entry] that it returns takes the rest of it:
//
//	m.reply = m.chat.Start(chat.Message{Role: chat.Assistant, Name: "claude", Time: time.Now()})
//	m.reply.Think("It's likely a race.")
//	m.call = m.reply.Call(chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go test ./..."})
//	m.call.Write(output)
//	m.call.Done("42 passed")
//	m.reply.Write("All tests pass now.")
//	m.reply.Done()
//
// Each of these can be called with as little or as much as there is at the time. Pass the
// conversation every message at the end of Update, after the program did the above. The command
// that it returns draws what moves, and is nil while nothing does:
//
//	cmd, _ := m.chat.Update(msg, m.ui.Frame())
//
// While the end is in sight, it stays there. Once the user scrolls up, nothing moves, and a
// button goes back to what's new.
//
// # Long conversations
//
// A conversation can have millions of lines. Only the messages in sight are laid out, and only
// those of their lines that are. How tall the others are is estimated from their length until
// they're scrolled to. So opening a long session, scrolling in it, and adding to it take about
// as long as they do in a short one.
//
// # Searching
//
// The / key, or [Model.OpenFind] from a key of the program's own, opens a bar to look for text
// in the whole conversation: what's said and thought, and what tools were called with, changed
// and returned. [Model.Find] does so without the bar. What a match is in is unfolded while it's
// the current one, and folded again once it's out of sight.
//
// The command that [Model.Update] returns does the looking, apart from the program's loop, and
// from what's in sight on. So the first match shows at once, however long the conversation is,
// and [Model.Matches] gets to the rest within moments. What's added later is looked through as
// it comes in. To have a [Prose] of your own searched as it reads, implement [Finder].
//
// # Code, diffs and pictures
//
// The output of a [Tool] with a File is highlighted as that file, and its Diff is shown as
// package [bloomfx.dev/petals/content/diff] does. In Markdown, a block of code without a
// language is highlighted as what it seems to be. Set [Model.Highlighter] for another
// highlighter. An [Image] is drawn by the terminal if it can, and otherwise with half blocks.
// Anything else, such as a question with buttons, can be a [Widget].
//
// # Options
//
// [Options] are what each user wants to have another way, and go in a settings file as they
// are. The names of their values are words, such as "brief":
//
//   - Tools, ToolsBy, Diffs and Reasoning are how much shows: nothing ([Hidden]), a line
//     ([Brief]), some lines of what came back ([Preview]), or everything ([Full]). Each can
//     still be unfolded, if it isn't hidden.
//   - Lines, DiffLines, CommandLines and From are how many lines a preview has, and which.
//   - Split and SplitFrom are whether a diff has both texts side by side, and how wide it has to
//     be at least for that.
//   - PictureLines is how tall pictures get, or that only what they're called shows.
//   - Group puts calls that only looked at something in one line.
//   - Times, Numbers, Pin and Scrollbar turn what's around the text on and off.
//   - Effects are how much moves: nothing ([Still]), spinners and what fades ([Calm]), or also
//     what slides, shines and glows ([Lively]). Edges has lines fade out at the top and the
//     bottom.
//
// Whatever the options say, nothing moves for a user who turned motion off with
// [anim.SetMotion] or in the theme. With less motion, only spinners turn, and messages fade in.
//
// # Copying
//
// What's selected is copied as it was written: a line that wraps is still one line, tabs are
// tabs, and the rails, the numbers and the buttons are left out. A selection can go from one
// message to another and to what's out of sight. What a preview leaves out is counted in it.
// [bloom.Root.SelectAll] with [Model.TextID] selects everything.
//
// The buttons and the key copy the source of a message, such as its Markdown, all of what came
// back from a call, or a change as a patch.
//
// # Keys
//
// The conversation's bindings are in [DefaultKeyMap], with these IDs:
//
//	chat.up            up, k                  scroll up
//	chat.down          down, j                scroll down
//	chat.page-up       pgup, b                scroll up by a screen
//	chat.page-down     pgdown, f, space       scroll down by a screen
//	chat.half-up       ctrl+u, u              scroll up by half a screen
//	chat.half-down     ctrl+d, d              scroll down by half a screen
//	chat.top           home, g                go to the first message
//	chat.bottom        end, G                 go to the end, and stay there
//	chat.prev-message  {                      go to the message before
//	chat.next-message  }                      go to the next message
//	chat.prev-block    [                      go to the call or the thought before
//	chat.next-block    ]                      go to the next one
//	chat.toggle        enter                  unfold it, or fold it
//	chat.toggle-all    e                      unfold everything, or go back to the options
//	chat.find          /, ctrl+f              open the find bar
//	chat.next-match    n                      go to the next match
//	chat.prev-match    N                      go to the match before
//	chat.copy          y                      copy the message or the output, or the last answer
//	chat.clear         esc                    end the search, or leave the message or the call
//
// They're for while the conversation has focus. In most programs the user's message has it, so
// bind a few keys of the program's own to [Model.Page], [Model.ToggleAll], [Model.OpenFind] and
// [Model.Focus]. The keys of the find bar are those of [code.DefaultFindKeyMap].
//
// # Mouse
//
// The wheel scrolls. A click on the line of a call, a thought or a group unfolds it, and so
// does one on the line that says how many more there are. The copy button of a message or a call
// is there while the pointer is on it.
//
// # Styles
//
// [Model.Look] sets how messages are set apart. [Rails], the default, has a thick line down
// their side, [Flat] only names, [Filled] has the user's on a panel, and [Compact] has a mark in
// place of the name, and fewer empty lines. For anything else, give a [Styles] to
// [Model.Styles], or build one in [Model.StylesFunc], starting from [StylesFor].
//
// [code.DefaultFindKeyMap]: https://pkg.go.dev/bloomfx.dev/petals/content/code#DefaultFindKeyMap
// [anim.SetMotion]: https://pkg.go.dev/bloomfx.dev/bloom/anim#SetMotion
// [bloom.Root.SelectAll]: https://pkg.go.dev/bloomfx.dev/bloom#Root.SelectAll
package chat
