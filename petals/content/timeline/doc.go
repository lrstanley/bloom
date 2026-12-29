// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package timeline shows what happened, such as the activity of a repository or
// the history of a deploy. The events are on a vertical rail, under the days they
// happened on. Each is a sentence of who did what to what, with a dot in the tone
// of what happened. Events with details expand, and older ones can be loaded at
// the bottom.
//
//	Today      ╷
//	2m ago     ◆  ana merged #412 retry on 5xx
//	5m ago     ●  ci failed on main
//	           │  ▾ TestRefund timed out after 30s
//	           │    retry 2 of 3 · runner-eu-4
//	Yesterday  │
//	1d ago     ○  ana assigned #409 to marek
//	           ↓  load 20 more
//
//	m.feed = timeline.New(
//		timeline.Event{Time: at, Actor: "ana", Action: "merged", Target: "#412", Note: "retry on 5xx", Tone: style.Primary},
//		timeline.Event{Time: before, Actor: "ci", Action: "failed on", Target: "main", Tone: style.Danger, Body: log},
//	).Title("Activity").FocusFrom(&m.focus)
//
// It is built on [bloomfx.dev/petals/collection], which moves the cursor and lays
// out only the events in sight.
//
// # Events
//
// An [Event] is drawn in the order it's given, which is usually the newest first.
// A heading goes before each event that's on another day than the one before it.
// [Model.SetEvents] replaces the events. [Model.Prepend] adds those that just
// happened, and [Model.Append] older ones. The cursor and what's expanded stay
// with their events.
//
// The first line of an event's Body shows under it, and expanding the event shows
// the rest, along with its Child. An arrow marks an event that has more to show.
//
// # Times
//
// The times say how long ago the events were (see [Ago]). In a program with
// [bloom.WithTooltips], pointing at one shows the whole date and time. The t key,
// or [Model.ExactTimes], shows the time of day instead. [Model.TimeFormat] and
// [Model.DayFormat] change how the times and the days are written, and
// [Model.Zone] sets the time zone.
//
// Return [Model.Start] from Init, and pass [Model.Update] every message. The times
// are then drawn again each minute.
//
// # Loading more
//
// [Model.More] adds a row at the end that loads more events. Activating it runs
// [Model.OnMore], or sends a [MoreMsg], and shows a spinner until the program adds
// the events or says why it can't:
//
//	case page:
//		if msg.err != nil {
//			m.feed.LoadFailed(msg.err) // the row then tries again
//			break
//		}
//		m.feed.Append(msg.events...)
//		if msg.last {
//			m.feed.More("")
//		}
//
// [Model.LoadMore] does the same as the row, for example once the cursor is on the
// last event.
//
// # Looks
//
// [Model.Look] sets how the events are laid out:
//
//   - [Rail] has the times, the rail, and then the events.
//   - [Alternating] has the rail in the middle, with the events on either side in
//     turn. It needs 72 cells, and is drawn as Rail in fewer.
//   - [Brief] is Rail with one line for each event until it's expanded.
//
// [Comfortable] density puts a line between events. Where there's no room for a
// column of times, they go after the events. For anything else, change what
// [StylesFor] returns and give it to [Model.Styles] or [Model.StylesFunc].
//
// The glyphs of the dots differ between the neutral, primary, secondary and
// warning tones, and between all of them without colors. An event can have a
// glyph of its own in its Mark.
//
// # Mouse
//
// A click on an event expands or folds it, and a click on its target activates it.
// A click on the details only moves the cursor there. The wheel, a drag across the
// events and the scrollbar move the cursor too.
//
// # Keys
//
// The timeline's own bindings are in [DefaultKeyMap], with these IDs:
//
//	timeline.filter        /         open the filter
//	timeline.apply-filter  enter     back to the events (while typing)
//	timeline.clear-filter  esc       clear the filter
//	timeline.fold          space     expand or fold the event
//	timeline.expand        right, l  expand the event
//	timeline.collapse      left, h   fold the event
//	timeline.open          o         activate the event, to open its target
//	timeline.times         t         switch between "2m ago" and "14:02"
//
// The events take the collection's keys, with the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]). The arrows, j, k and the
// paging keys move. Enter expands or folds, activates an event that has nothing to
// expand, and loads more on the last row.
//
// The bindings are on the timeline's node, and [bloom.Root.Update] routes keys to
// them. Pass every other message to [Model.Update].
package timeline
