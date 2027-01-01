// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package trace shows what a request, a build or any other run did, and where its time went: a
// bar for each span, with the ones that it made below it.
//
//	m.chart = trace.New(
//		trace.Span{Key: "a", Lane: "api", Name: "GET /cart", Duration: 200 * ms},
//		trace.Span{Key: "b", Parent: "a", Lane: "db", Name: "SELECT cart", Start: 20 * ms, Duration: 90 * ms},
//		trace.Span{Key: "c", Parent: "a", Lane: "api", Name: "render", Start: 150 * ms, Duration: 45 * ms},
//	).FocusFrom(&m.focus)
//
// The [Model] fills the width it has, and has as many rows as it needs. If it's too low for them,
// it scrolls. Only what's in sight is drawn, so there can be a hundred thousand spans.
//
//	      ┊0s             ┊50ms            ┊100ms          ┊150ms
//	▾ api █GET /cart░░░░░░░░░░███░░░░░░░░░░░░░░░░░░░░░░░░░░░███░░░░░░░200ms█
//	      ┊               ┊                ┊               ┊  ▊█render████▍
//	  db  ┊  ▎█SELECT cart███▊   ▓SELECT item ×40██████████▒
//	200ms ██████████████████████████████████████████████████████████████████
//	api GET /cart                                  200ms at 0s · 35ms itself
//
// # Reading it
//
// A bar is bright while its span works itself, and soft while it waits for those it made. So what's
// bright is where the time goes, and a bar that's soft from one end to the other is only as slow as
// what's below it.
//
// Spans that are too short and too close to each other to tell apart are one block, which says what
// most of them are, and how many: "SELECT price ×420 +7" is the same query 420 times, and seven
// others. That doesn't need any zooming, so a query that runs once for each item stands out at
// once. Zoom in, and the block comes apart.
//
// However short a span is, it shows, and one with a [Span] Tone such as [style.Danger] is in that
// tone even in a block with many others.
//
// The line over the bars has the time. The closer it is, the finer its steps are. Once they'd be
// too long to write, they're counted from the time in the corner, such as +20µs.
//
// Below the bars is all of the trace, by how many spans were working at each time, with what's in
// sight of it. Under that is what there is to know about the span under the pointer, or the cursor:
// where it ran, what made it, how long it took and how much of that itself, and how often the same
// call was made. [Model.Overview] and [Model.Readout] leave these out, and so does a chart that's
// low.
//
// # Spans
//
// A [Span] has the key of the one that made it, as its Parent. They can be in any order. If a parent
// isn't there, or a span made itself, it's at the top. A child can start before its parent or end
// after it, as it does when the clocks of two computers aren't the same.
//
// A Lane is where a span ran, such as a service. Without one, it's that of its parent. Spans of a
// lane with the same name are the same call.
//
// # Looks
//
// [Model.Look] sets how the spans are arranged. [Lanes] is the default, and has each service by
// itself. A line goes from the span under the cursor to the one in another lane that made it.
//
// [Flame] leaves out when it was. All of the spans that were made the same way are in one bar, which
// is as wide as all of them took, and the longest are on the left.
//
// [Waterfall] has a row for each span, with its name beside it, which suits the steps of a build.
//
// # Going through it
//
// The wheel zooms around the pointer. A drag goes through time, and coasts when it's let go. So does
// the wheel sideways or with shift, and over the names, it scrolls the rows. In the overview, a drag
// moves what's in sight, or one of its ends.
//
// A click moves the cursor, and a double click or enter fills the chart with the span. Doing so again
// opens it. The chart then sends a [MoveMsg] and an [ActivateMsg], or runs [Model.OnMove] and
// [Model.OnActivate]. A click on the name of a lane folds it into one row, which shows how busy it is.
//
// To find what's slow, n goes to the call that worked the longest itself, all of its spans together,
// and shows all of them. Again, and it goes to the next one. All the spans of the call under the
// cursor are lit, also in the overview.
//
// Nothing moves by itself for a user who wants less motion (see [style.Theme.Motion]): the chart is
// at once where it's going, and doesn't coast.
//
// # Keys
//
// While it has focus, the chart handles these keys (see [KeyMap]):
//
//	trace.left          left         go to the span before, in the same row (also h)
//	trace.right         right        go to the one after (also l)
//	trace.up            up           go to the nearest span in the row above (also k)
//	trace.down          down         go to the one in the row below (also j)
//	trace.caller        c            go to the span that made this one
//	trace.next-slowest  n            go to the next of the slowest calls
//	trace.prev-slowest  N            go to the one before
//	trace.next-same     .            go to the next time the same call was made
//	trace.prev-same     ,            go to the time before
//	trace.open          enter        zoom to the span, or open it
//	trace.back          backspace    go back to what was in sight
//	trace.zoom-in       w            zoom in (also + and =)
//	trace.zoom-out      s            zoom out (also - and _)
//	trace.whole         0            show all of the trace
//	trace.pan-left      a            go earlier (also shift+left and H)
//	trace.pan-right     d            go later (also shift+right and L)
//	trace.start         home         go to the start (also g)
//	trace.end           end          go to the end (also G)
//	trace.fold          space        fold the lane, or with [Waterfall], the span
package trace
