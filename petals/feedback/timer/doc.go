// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package timer shows time that passes: a stopwatch with laps, a countdown, or how
// long until something expires. All of them are a [Timer]:
//
//   - [NewStopwatch] counts up.
//   - [New] counts down from a duration, such as the length of a break.
//   - [NewExpiry] counts down to a time, such as when a token expires.
//
// For how long some work has taken, use a [feedback.Spinner] or
// [feedback.Progress] instead, which show that as well. For the time left as plain
// text, such as in a status bar, use [nav.NewCountdown].
//
// # Starting
//
// Keep the timer in the model. Start it, return the command, and pass it every
// message:
//
//	m.rest = timer.New(5 * time.Minute).Title("Break").OnDone(m.work)
//	return m.rest.Start()
//
//	// in Update, for every message:
//	if cmd, ok := m.rest.Update(msg); ok {
//		return m, cmd
//	}
//
// [Timer.Pause], [Timer.Resume] and [Timer.Reset] do what they say, and
// [Timer.Add] gives a countdown more time. When no time is left, the timer runs
// [Timer.OnDone], or else sends a [DoneMsg]. [Timer.State] is where it is now.
//
// The program is drawn again only when the timer looks different. That's once a
// second for a [Clock], ten times for [Tenths], and once a minute for the days and
// hours of [Units]. Where all motion is allowed, the bar or the ring moves in
// between as well.
//
// # Looks
//
// [Timer.Look] sets how it's laid out. [Inline], the default, is one row:
//
//	● 04:12 ██████████████▋░░░░░
//
// [Digits] are large, with the bar or the laps under them. They get smaller where
// there's less room, down to plain text. This one is also [Timer.Boxed], with a
// title and [Timer.Controls]:
//
//	╭─ Session ─────────────── ■ paused ─╮
//	│ ┌─┐ ┌─┐   ╷ ╷ ╶─┐                  │
//	│ │ │ │ │ · └─┤ ┌─┘                  │
//	│ └─┘ └─┘ ·   ╵ └─╴                  │
//	│ ███████▉░░░░░░░░░                  │
//	╰─────────── space resume · r reset ─╯
//
// [Ring] shows the time in a circle.
//
// # Close to zero
//
// A countdown changes to the warning tone and then to the danger tone as its time
// runs out. [Timer.Thresholds] says when. Where there are no colors, the time is
// followed by "!" and then "!!" instead.
//
// # Laps
//
// [Timer.Lap] ends a lap of a stopwatch. The laps are listed from the last, under
// the one that's under way. Each has its time, how that compares to the lap before,
// and the time on the stopwatch when it ended:
//
//	lap 4  00:30.5
//	lap 3  01:11.0  +22.8s  03:04.5
//	lap 2  00:48.2  -17.1s  01:53.5  best
//	lap 1  01:05.3          01:05.3
//
// Those that there's no room for are counted in the last row. [Timer.Laps] returns
// all of them.
//
// # Expiry
//
// An expiry is for a time that something else decides, so it runs from the start and
// can't be paused:
//
//	12m 08s ████████████████▏░░░
//	    42s ▉░░░░░░░░░░░░░░░░░░░
//	expired ░░░░░░░░░░░░░░░░░░░░
//
//	timer.NewExpiry(token.ExpiresAt).Lifetime(15 * time.Minute)
//
// [Timer.Lifetime] is how long it had in all, for the bar. Once it's renewed, call
// [Timer.Until] with the new time.
//
// # Formats
//
// A [Format] writes the time. [Clock] is the default for a countdown, [Tenths] for a
// stopwatch, and [Units] for an expiry. A program can make its own.
//
// # Keys
//
// The keys work while the timer has focus (see [Timer.FocusFrom]). A click on one of
// the [Timer.Controls] does the same. An expiry has no keys, and takes no focus.
//
//   - timer.toggle, space: start, pause, resume, or start again once it's done
//   - timer.lap, l: end a lap, while a stopwatch runs
//   - timer.reset, r: go back to the beginning, and clear the laps
//
// [Timer.OnChange] runs after any of them, such as to save the state.
//
// # Styles
//
// [Styles] says how a timer looks, and [StylesFor] makes them from a theme.
//
// [nav.NewCountdown]: https://pkg.go.dev/bloomfx.dev/petals/nav#NewCountdown
package timer
