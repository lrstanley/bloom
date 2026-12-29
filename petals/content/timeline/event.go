// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

// Event is something that happened: who did it, what they did, and to what, as in
// "ana merged #412". The texts are plain, without styles, and any of them can be
// empty.
type Event struct {
	// Key identifies the event. It must be unique in the timeline, and the
	// same each time the events are set, so that the cursor and what's
	// expanded stay with the event. If it's empty, the key is made of the
	// event's time and texts.
	Key string
	// Time is when it happened. An event without one shows no time, and is
	// part of the day of the event before it.
	Time time.Time

	// Actor is who or what did it, Action what they did, and Target what they
	// did it to. Note goes after the target, for the rest of the sentence.
	// "ana assigned #409 to marek" has the note "to marek".
	Actor, Action, Target, Note string

	// Tone sets the dot on the rail. Mark is a glyph of at most two cells to
	// show instead of the tone's own, for example "✎".
	Tone style.Tone
	Mark string

	// Body is the details under the event, which can have many lines. While
	// the event is folded, only the first line shows, or in the [Brief] look
	// none. Child goes under Body, and shows only while the event is expanded.
	// It can be anything, for example a diff.
	Body  string
	Child bloom.Child
}

// text returns the event as a sentence, which is what the filter searches.
func (e *Event) text() string {
	var sb strings.Builder
	for _, s := range [...]string{e.Actor, e.Action, e.Target, e.Note} {
		if s == "" {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(s)
	}
	return sb.String()
}

// key returns the event's key. text is what its text method returns.
func (e *Event) key(text string) string {
	if e.Key != "" {
		return e.Key
	}
	return strconv.FormatInt(e.Time.UnixNano(), 36) + " " + text
}

// Ago returns how long before now t is, in a few cells: "now", "2m ago", "3h
// ago", "5d ago", "7w ago" or "2y ago". A time after now is "in 5m". It's how a
// timeline shows its times, unless [Model.TimeFormat] is set.
func Ago(t, now time.Time) string {
	d := now.Sub(t)
	future := d < 0
	if future {
		d = -d
	}
	const day = 24 * time.Hour
	var n time.Duration
	var unit string
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		n, unit = d/time.Minute, "m"
	case d < day:
		n, unit = d/time.Hour, "h"
	case d < 7*day:
		n, unit = d/day, "d"
	case d < 365*day:
		n, unit = d/(7*day), "w"
	default:
		n, unit = d/(365*day), "y"
	}
	s := strconv.Itoa(int(n)) + unit
	if future {
		return "in " + s
	}
	return s + " ago"
}

// midnight returns the day of t as a time in UTC, where every day has 24 hours.
func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// dayName returns the heading of the day that t is in, as seen from now.
func dayName(t, now time.Time) string {
	switch n := int(midnight(now).Sub(midnight(t)) / (24 * time.Hour)); {
	case n == -1:
		return "Tomorrow"
	case n == 0:
		return "Today"
	case n == 1:
		return "Yesterday"
	case n > 1 && n < 7:
		return t.Weekday().String()
	}
	if t.Year() == now.Year() {
		return t.Format("2 Jan")
	}
	return t.Format(time.DateOnly)
}
