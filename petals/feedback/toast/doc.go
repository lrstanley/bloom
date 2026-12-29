// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package toast shows results and events briefly in a corner of the screen,
// without taking the focus. A [Stack] holds the toasts, with the newest
// nearest the edge. Each toast has a tone and a glyph. It slides in, counts
// down, and goes away on its own. For a message that stays in the page, see
// [bloomfx.dev/petals/feedback/alert].
//
//	╭──────────────────────────────╮
//	│ ✓ Deployed web-api           │
//	│   v2.14.0 · 3 replicas       │
//	│   ━━━━━━━━━━━━━━━━━╾──────── │
//	╰──────────────────────────────╯
//
//	m.toasts = toast.New(m.ui).Focus(&m.focus)
//
//	// in View, around the whole layout, its own layers too:
//	return m.ui.View(m.toasts.Attach(page))
//
//	// in Update, for every message:
//	cmd, _ := m.toasts.Update(msg)
//
//	// wherever something happens:
//	return m.toasts.Show(toast.Success("Deployed web-api").Detail("v2.14.0 · 3 replicas"))
//
// # Toasts
//
// A [Toast] is a value. [Info], [Success], [Warning], [Error] and [Neutral]
// make one in their tone, and [Of] makes one in any other, such as
// [style.Primary]. Its methods return a changed copy. [Toast.Detail] adds a
// quieter second line, [Toast.Action] adds a button, such as Undo, and
// [Toast.Duration] sets how long it shows.
//
// If a toast says the same as one that already shows, that one is counted up
// instead, as in "Connection lost ×3", and its time restarts. If a toast has
// the [Toast.ID] of one that shows, that one is changed in place.
//
// Once there are more than [Stack.Max] toasts, the oldest go. Those with
// actions go only after those without, and the one under the pointer or with
// the focus goes last.
//
// # Waiting
//
// With [Stack.Queue], no toast is pushed out. Past the most shown, new ones
// wait, and come in as others go:
//
//	m.toasts = toast.New(m.ui).Queue(true)
//
//	                     +4 more
//	╭──────────────────────────╮
//	│ ✗ Couldn't publish       │
//	│   Retry r                │
//	│   ━━━━━━━━━━━━━━━╾────── │
//	╰──────────────────────────╯
//
// The time of a toast starts once it's shown, not when it was sent. While it
// waits, a toast that says the same still counts it up, and one with its ID
// still changes it. Its actions' keys work only once it's shown.
//
// # Time
//
// A toast shows for 4 seconds, an error for 8, and a toast with actions for
// 10 (see [Stack.Durations]). A bar empties as its time runs out. A toast
// with a [Toast.Duration] below zero shows until it's dismissed.
//
// The time of all toasts is paused while the pointer is over them, while the
// focus is in them, and while the terminal isn't focused. To learn of the
// terminal's focus, the program has to set ReportFocus on its [tea.View].
//
// # Work under way
//
// A [Loading] toast shows a spinner in place of its glyph and has no
// countdown. It shows until another toast replaces it. [Stack.Promise] shows
// one while it runs some work, and then shows the toast that the work
// returns in its place:
//
//	return m.toasts.Promise(toast.Loading("Publishing release"), func() toast.Toast {
//		if err := publish(); err != nil {
//			return toast.Error("Couldn't publish").Detail(err.Error())
//		}
//		return toast.Success("Published v2.14.0")
//	})
//
// An app that runs the work itself shows a Loading toast with an ID. Later
// it shows a toast with the same ID, which takes the first one's place.
//
// # Actions
//
// An action is a button on the toast, from the control petal. Clicking it,
// or pressing its key, dismisses the toast and runs the action. The key
// works wherever the focus is while the toast shows, because [Stack.Attach]
// or [Stack.Handlers] gives it to the app's outermost node:
//
//	m.toasts.Show(toast.Neutral("Moved 3 files to the trash").Action("Undo", keys.Undo, m.undo))
//
// If the actions of two toasts have the same key, the newest toast's
// action runs.
//
// # Focus
//
// To let users act on the toasts with the keyboard, give the stack the
// model's focus with [Stack.Focus]. Then [KeyMap] Focus, alt+t, moves the
// focus to the newest toast, and back again.
//
// The toasts take the focus only when it's moved to them in this way, so
// they never join the app's own focus order. Their time is paused while they
// have the focus. The focus goes back when the last toast goes, when the
// focus leaves some other way, or on a click elsewhere.
//
// # Mouse
//
// While the pointer is over the toasts, their time is paused, and the toast
// under it shows an ×. A click on the × dismisses the toast, as [KeyMap]
// Dismiss does. A click on an action runs it.
//
// # Keys
//
// The stack's bindings, in [DefaultKeyMap], by ID:
//
//	toast.focus    alt+t      focus the newest toast, or give the focus back
//	toast.up       up, k      the toast above
//	toast.down     down, j    the toast below
//	toast.act      enter      run the toast's first action, or dismiss it
//	toast.dismiss  x, delete  dismiss the toast
//	toast.leave    esc        give the focus back
//
// All but toast.focus work only while a toast has the focus.
//
// # Styles
//
// [Stack.Variant] sets how toasts are drawn. A [Card] is a box with a border
// in its tone. A [Bar] is a card with a bar down its left edge instead of a
// border. A [Pill] is one line filled with its tone, and its fill drains as
// its countdown.
//
// For anything else, give [Stack.Styles] or [Stack.StylesFunc] a [Styles],
// starting from [StylesFor] a variant. [Styles.Tones] holds a [Look] for
// each tone, built from [bloomfx.dev/bloom/style] roles. Toasts can
// therefore be read in 16 colors and in none. Each tone has its own glyph,
// and the toast with the focus has a heavier border, a wider bar or an
// underline as well as a different color.
//
// Toasts come in with the theme's [style.MotionToast] transition. They slide
// in from the edge they sit on, and the others glide out of the way. They go
// with its [style.MotionClose] transition, which fades them. With motion
// reduced, they only fade. With motion off, they come and go at once.
package toast
