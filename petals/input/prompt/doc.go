// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package prompt is a composer for messages to an agent or in a chat. The text grows
// upward from the bottom of the screen, a menu suggests commands and files, and what's
// sent while the program is busy waits in a queue:
//
//	╭─ queued · 1 ─────────────────────────────────────────────────╮
//	│ 1 then open a PR as draft                                  × │
//	╰──────────────────────────────────────────────────────────────╯
//	╭─ ▸ plan  edit  auto ──────────────────────────── sonnet-5.5 ─╮
//	│  ▣ serve.go ×   ▣ trace.png ×                                │
//	│ Make wildcards match last in  @internal/router               │
//	╰─ alt+enter newline · up history ──── ~9 tokens ─ send enter ─╯
//
// For text that isn't sent, such as the description in a form, use an [input.Area].
//
// # Sending
//
// Keep the composer in the model, and put it at the bottom of a column:
//
//	m.prompt = prompt.New().
//		Sources(prompt.Commands(commands...), prompt.Files(os.DirFS("."))).
//		Modes(prompt.Mode{Name: "plan", Tone: style.Info}, prompt.Mode{Name: "edit"}).
//		Badge("sonnet-5.5").Counter(prompt.Tokens).
//		History(input.NewHistory(past...)).
//		FocusFrom(&m.focus)
//
//	bloom.Column(bloom.Fill(m.transcript), bloom.Auto(m.prompt))
//
// Pass it every message after [bloom.Root.Update] has handled it, for pasted text and for
// the menu:
//
//	cmd, _ := m.prompt.Update(msg, m.ui.Frame())
//
// A [SubmitMsg] has the [Message], and [Model.SetBusy] says whether the program is working
// on one. Until it's done, messages are queued, and the user can stop it, which sends a
// [StopMsg]. They can take a message back out of the queue to change it. If one can't be
// sent, put it back with [Model.SetMessage], and say why with [Model.SetErr].
//
// # Suggestions
//
// A [Source] is what the menu suggests after a trigger. [Commands] go after "/", and [Files]
// become chips after "@". A composer can have any number of sources, each with a trigger of its
// own, and what they stand for is up to the program:
//
//	m.prompt.Sources(
//		prompt.Commands(commands...),
//		prompt.Files(os.DirFS(".")),
//		prompt.Source{Trigger: "$", Title: "skills", Items: skills},
//		prompt.Source{Trigger: "#", Title: "issues", Chip: true, Find: m.findIssues},
//	)
//
// Items that take a moment to get can come from Load, which sends them in the background while
// the menu is open. The menu finds what's typed among them, as a
// [bloomfx.dev/petals/collection/finder] does. With Find, the source does the finding, for
// example on a server. With First, a source is only for the start of a message.
//
// [Files] finds those in every directory, except for those that a .gitignore file ignores.
// [FilesWith] takes the options of [bloomfx.dev/petals/walk], for example to leave out hidden
// or generated files too. To let the user change them, set the sources again, and have the menu
// read them if it's open:
//
//	m.skip ^= walk.Ignored
//	m.prompt.Sources(prompt.FilesWith(fsys, walk.Options{Skip: m.skip}))
//	return m, m.prompt.Suggest(m.ui.Frame())
//
// What's picked from a source without Chip stays text. It's in the Commands of the [Message],
// each with its trigger, so that the program can tell /review from $review. Most programs run a
// command when the message starts with it, and leave others to the agent:
//
//	switch cmd := msg.Command(); cmd.Name {
//	case "model":
//		return m, m.use(cmd.Fields()...)
//	}
//
// Enter on a command that's all there is sends it, unless it has Args to fill in first.
//
// # Arguments
//
// The [Arg] of a command can have suggestions too, which the menu shows as the user gets to
// it. They can depend on the arguments before it, or come from another source, such as
// [Files]:
//
//	prompt.Item{Name: "model", Detail: "switch model", Args: []prompt.Arg{
//		{Name: "name", Items: models},
//		{Name: "effort", Optional: true, From: func(before []string) prompt.Source {
//			return prompt.Source{Items: efforts[before[0]]}
//		}},
//	}}
//
// Enter takes a suggestion, and with the last argument sends the message. An optional one can
// be left out: before anything is typed for it, enter sends the message without it. What the
// user types doesn't have to be one of the suggestions, so check it, and say what's wrong with
// [Model.SetErr]. An argument with a space in it goes in double quotes, which
// [Command.Fields] takes off.
//
// # Attachments
//
// [Model.Attach] adds something that goes along with the text, such as an image that was
// pasted. To have it within the text instead, use [Model.InsertChip].
//
// # Pasted text
//
// A long paste becomes a chip, which ctrl+o turns back into text. Characters in a paste that
// can't be seen, such as a zero-width space, are dropped, since a model reads them and the
// user doesn't know that they're there. The composer says how many there were. The joiners in
// emoji and in scripts that need them stay.
//
// # Copying
//
// [bloom.Root.CopySelection] copies what's selected in the composer, as it does anywhere else,
// and a chip is copied as the text it stands for. The program binds a key to it. Ctrl+c can
// both copy and quit, with [Model.SetNote] to say that it takes another press. The prompt
// example does that.
//
// # Keys
//
// The composer's bindings are in [DefaultKeyMap], with these IDs:
//
//	prompt.submit        enter                            send the message, or queue it
//	prompt.newline       shift+enter, alt+enter, ctrl+j   start a line
//	prompt.stop          esc                              stop the program, while it's busy
//	prompt.mode          shift+tab                        the next mode
//	prompt.badge         alt+p                            what a click on the badge does
//	prompt.detach        backspace                        remove the last attachment, at the start of the text
//	prompt.edit-queued   up                               take back the last message in the queue, with nothing typed
//	area.older           up                               the message sent before, from the first row
//	area.newer           down                             the message sent after, from the last row
//	prompt.next          down, ctrl+n                     the next suggestion
//	prompt.prev          up, ctrl+p                       the suggestion before
//	prompt.accept        tab                              take the suggestion, as enter does
//	prompt.close         esc                              close the menu
//
// The others edit, with the IDs of [textedit.DefaultKeyMap]. Shift+enter needs a terminal that
// can tell it apart from enter. The hint at the bottom names another key until the terminal
// has said that it can.
//
// # Mouse
//
// A click takes a suggestion, picks a mode, and presses the buttons. The "×" removes an
// attachment or a message from the queue, and a click on a message in the queue takes it back. If
// there's text in the composer already, the two trade places.
//
// # Styles
//
// [Model.Look] sets how the composer is framed, and where the modes, the badge, the keys and
// the buttons go. [Boxed], the default, has them all on the line around it. [Inset],
// [Underline] and [Inline] are the other looks of a text input. Three more are only for a
// composer: [Ruled] has a line above and below the text, [Barred] is a panel with a thick bar
// down its side, and [Filled] is a band of color with little else. They name only the mode
// that's picked, and a click on it goes to the next one. In [Ruled] and [Barred], the lines
// and the bar take the tone of the mode.
//
// For anything else, give a [Styles] to [Model.Styles], or build one in [Model.StylesFunc],
// starting from [StylesFor]. Its Places put each part above, in, or under the frame, or leave
// it out, Marker goes before the text, and Tint colors the frame by the mode.
//
// [input.Area]: https://pkg.go.dev/bloomfx.dev/petals/input#Area
// [textedit.DefaultKeyMap]: https://pkg.go.dev/bloomfx.dev/petals/input/textedit#DefaultKeyMap
// [bloom.Root.CopySelection]: https://pkg.go.dev/bloomfx.dev/bloom#Root.CopySelection
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package prompt
