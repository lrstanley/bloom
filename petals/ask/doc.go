// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package ask asks questions and shows progress in a plain command, one at a time. Each
// answer stays in the terminal as one line, and the command carries on from there.
//
//	q := ask.New()
//	name, err := q.Text("Project").Default("tui-web").Ask(ctx)
//	if errors.Is(err, ask.ErrCanceled) {
//		os.Exit(130)
//	}
//	prod, err := q.Confirm("Production?").Ask(ctx)
//	...
//	err = q.Spin(ctx, "Build", func(ctx context.Context, w *ask.Work) error {
//		cmd := exec.CommandContext(ctx, "make")
//		cmd.Stdout, cmd.Stderr = w, w
//		return cmd.Run()
//	})
//	q.Line("Production", url)
//
// It leaves this in the terminal:
//
//	Project         tui-web
//	Production?     Yes
//
//	✓ Build                                     4.2s
//
//	Production      https://tui-web.dev
//
// Use it when a question depends on the last answer, or there's work in between. To ask
// several things at once, where the user can go back and change them, run a form instead
// (see [bloomfx.dev/petals/form.Form.Run]). Inside a Bubble Tea program, use the controls
// themselves: each call here runs a program of its own.
//
// # Questions
//
// A [Session] makes them: [Session.Text], [Session.Password], [Session.Confirm],
// [Session.Select] and [Session.MultiSelect]. [Question.Ask] shows one and waits for the
// answer. [Question.Validate] checks it, and what's wrong shows under the question, with
// what was typed still there.
//
// Keys that are pressed before a question shows are dropped, so an extra enter or y doesn't
// answer it. Text that's pasted never answers a question by itself.
//
// # Work
//
// [Session.Spin] runs a function beside a spinner, [Session.Progress] beside a bar, and
// [Session.Steps] runs several in order. Each leaves a line with the time it took. The
// function is given a [Work] to say how it goes: what it prints, how much is done, or that
// it ended with a warning. If it fails, the last lines it printed stay under it.
//
// # Canceling
//
// In a terminal, esc and ctrl+c, and the signals that interrupt or end a program, leave a
// question with [ErrCanceled]. During work they end the context that the function was given,
// and the session waits for it to return. A second time, it doesn't wait. Without a terminal,
// signals are left to the program, which can use [signal.NotifyContext].
//
// # Without a terminal
//
// Everything is drawn to stderr, so stdout can be piped. If stderr isn't a terminal, or
// the CI environment variable is set, questions and work are written as plain lines once
// they're done. Failed work is then written with the last 10,000 lines that it printed, of up
// to a megabyte, rather than the last few.
//
// A question is only asked if stdin is a terminal as well. Otherwise it's answered with
// its default, and one without a default returns an error that names it and wraps
// [ErrNoAnswer]. [Session.Unattended] does the same for a --yes flag.
//
// # Looks
//
// [Session.Look] lays everything out in [Columns], with [Marks], or along a [Guide].
// [Styles] holds the marks, words, widths and colors. The controls take their styles from
// the theme (see [Session.Theme]).
//
// # Keys
//
// The keys are in [DefaultKeyMap], with these IDs for a [key.Map]:
//
//	ask.submit      enter    answers
//	ask.cancel      esc      cancels
//	ask.interrupt   ctrl+c   cancels, whatever has the focus
//	ask.yes         y        answers a confirm with yes
//	ask.no          n        answers a confirm with no
//
// The controls have their own besides: those of [input.Text], [input.Secret],
// [control.Choice] and [list.Model]. In a list with more options than it shows, / opens
// a filter.
package ask
