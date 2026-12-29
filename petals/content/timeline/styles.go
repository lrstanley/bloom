// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"charm.land/lipgloss/v2"
)

// Look is how a timeline lays out its events.
type Look uint8

const (
	// Rail has the rail at the left, with the times before it and the events
	// after it. Under an event is the first line of its body.
	Rail Look = iota
	// Alternating has the rail in the middle, with the events on either side
	// of it in turn, and the time of each across from it. Where there's too
	// little room for that, it's drawn as Rail.
	Alternating
	// Brief is Rail with only a line for each event. An arrow after an event
	// tells that it has a body, which shows once the event is expanded.
	Brief
)

var lookNames = [...]string{"rail", "alternating", "brief"}

// String returns the look's name, such as "alternating".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Density is how much room a timeline's events take.
type Density = collection.Density

const (
	// Compact puts events one under the other.
	Compact = collection.Compact
	// Comfortable puts a line with only the rail between events, and more
	// space on each side of them.
	Comfortable = collection.Comfortable
)

// Dot is what marks an event on the rail.
type Dot struct {
	Glyph string
	Style lipgloss.Style
}

// Text is the styles of an event's text.
type Text struct {
	// These are the parts of the sentence (see [Event]). TargetHover replaces
	// Target under the pointer, to show that it can be clicked.
	Actor, Action, Target, TargetHover, Note lipgloss.Style
	// Time is the style of the time, Body of the body under the event, and
	// Arrow of the arrow that expands it.
	Time, Body, Arrow lipgloss.Style
	// Match is the style of the letters that the filter matched.
	Match lipgloss.Style
	// More is the style of the row that loads more, and Failed of why that
	// didn't work.
	More, Failed lipgloss.Style
}

// onto returns t with each of its styles drawn onto fill (see [style.Onto]).
func (t Text) onto(fill lipgloss.Style) Text {
	for _, st := range []*lipgloss.Style{
		&t.Actor, &t.Action, &t.Target, &t.TargetHover, &t.Note, &t.Time, &t.Body, &t.Arrow, &t.Match, &t.More, &t.Failed,
	} {
		*st = style.Onto(*st, fill)
	}
	return t
}

// Styles is how a timeline looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Rows is how the rows look: their fills, the cursor's lead, and the
	// scrollbar. Its Gap is how many lines with only the rail go between
	// events. Expanded and Collapsed are the arrows of an event with details.
	// Its text styles aren't used, because Text has those.
	Rows collection.Styles
	// Text is the styles of an event's text. CursorText replaces it on the
	// cursor's row while the timeline has focus. Both are drawn onto the row's
	// fill.
	Text, CursorText Text

	// Dot returns what marks an event in the given tone. CursorDot replaces it
	// on the cursor's row while the timeline has focus.
	Dot, CursorDot func(tone style.Tone) Dot
	// Line is the rail between the dots, and LineStart its first line, beside
	// the first day. LineStyle draws both.
	Line, LineStart string
	LineStyle       lipgloss.Style
	// Day is the style of the heading of a day.
	Day lipgloss.Style

	// TimeWidth is how wide the column of times is. The names of the days go
	// in it too. With zero there's no such column, and a time goes at the end
	// of its event's line, as it does where there's too little room.
	TimeWidth int
	// Alternate is the least width, in cells, at which the events go on both
	// sides of the rail. Zero keeps them on one side.
	Alternate int
	// Preview is whether a folded event shows the first line of its body.
	Preview bool

	// MoreMark goes on the rail before the text that loads more, and
	// FailedMark once that didn't work. Spinner turns there while it loads.
	MoreMark, FailedMark string
	Spinner              feedback.SpinnerStyles

	// Filter is how the filter's line looks.
	Filter input.Styles

	// Frame is the box around the timeline, and FrameFocused is the box while
	// the timeline has focus. By default there is none.
	//
	// If the box has a top border, the title and the info go on it. Otherwise
	// they go on a line above the events. If the box has a right border, the
	// scrollbar goes on it. A thumb there with no color of its own takes the
	// border's color.
	Frame, FrameFocused lipgloss.Style
	// Title is the style of the title, and Info of the text at the other end
	// of its line.
	Title, Info lipgloss.Style

	// Empty is the style of the text that says there are no events, or that
	// the filter matched none. Query is the style of the filter's query in
	// that text. Hint is the style of the line under it, which says what to do
	// about it.
	Empty, Query, Hint lipgloss.Style
}

// DefaultStyles returns the default styles for drawing on sc, which are the
// [Rail] look and [Compact] density.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Rail, Compact) }

// StylesFor returns the styles for drawing on sc with the given look and
// density.
func StylesFor(sc style.Scope, look Look, density Density) Styles {
	rows := collection.StylesFor(sc, collection.Bar, density)
	sel := sc.Theme().On(style.SelectedRow)

	fs := input.StylesFor(sc, input.Inline)
	fs.Prefix = sc.ToneText(style.Primary).Bold(true)
	fs.Suffix = sc.Subtle()
	fs.Placeholder = sc.Subtle()

	s := Styles{
		Rows:         rows,
		Text:         textFor(sc),
		CursorText:   textFor(sel),
		Dot:          dots(sc),
		CursorDot:    dots(sel),
		Line:         "│",
		LineStart:    "╷",
		LineStyle:    sc.Line(),
		Day:          sc.Muted().Bold(true),
		TimeWidth:    10,
		Preview:      look != Brief,
		MoreMark:     "↓",
		FailedMark:   "✗",
		Spinner:      feedback.DefaultSpinnerStyles(sc),
		Filter:       fs,
		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
		Title:        sc.Heading(),
		Info:         sc.Subtle(),
		Empty:        sc.Muted(),
		Query:        sc.Text().Bold(true),
		Hint:         sc.Subtle(),
	}
	if look == Alternating {
		s.Alternate = 72
	}
	return s
}

func textFor(sc style.Scope) Text {
	return Text{
		Actor:       sc.Text().Bold(true),
		Action:      sc.Muted(),
		Target:      sc.ToneText(style.Info),
		TargetHover: sc.ToneText(style.Info).Underline(true),
		Note:        sc.Muted(),
		Time:        sc.Muted(),
		Body:        sc.Muted(),
		Arrow:       sc.Subtle(),
		Match:       sc.Text().Bold(true).Underline(true),
		More:        sc.ToneText(style.Primary),
		Failed:      sc.ToneText(style.Danger),
	}
}

// inked returns the styles of a row in reverse video, as the cursor's row can be
// with 16 colors. There, a color of its own would fill the cells of the text.
func inked(t *collection.RowText) Text {
	bold := t.Text.Bold(true)
	return Text{
		Actor: bold, Action: t.Muted, Target: t.Text, TargetHover: t.Text.Underline(true), Note: t.Muted,
		Time: t.Muted, Body: t.Muted, Arrow: t.Muted, Match: t.Match, More: bold, Failed: bold,
	}
}

// dots returns the function that makes the dots for drawing on sc.
//
// They are mostly the same in shape, for a calm rail, but for a warning, and for
// what happened to nothing in particular. Without colors, each tone has a shape
// of its own.
func dots(sc style.Scope) func(style.Tone) Dot {
	plain := sc.Theme().Depth() == style.DepthNone
	return func(t style.Tone) Dot {
		d := Dot{Glyph: "●", Style: sc.ToneText(t)}
		switch t {
		case style.Neutral:
			d.Glyph, d.Style = "○", sc.Muted()
		case style.Primary:
			d.Glyph = "◆"
		case style.Secondary:
			d.Glyph = "◇"
		case style.Warning:
			d.Glyph = "▲"
		case style.Danger:
			if plain {
				d.Glyph = "✗"
			}
		case style.Info:
			if plain {
				d.Glyph = "•"
			}
		case style.Success:
		}
		return d
	}
}

// boxed returns s with the timeline in a box drawn on sc. The border is brighter
// while the timeline has focus, and the scrollbar takes its color.
func boxed(s Styles, sc style.Scope) Styles {
	s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	s.Rows.Scrollbar.ThumbStyle = s.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	return s
}

// rows returns the styles that the collection draws the rows with. The timeline
// draws the gaps itself, to carry the rail on through them.
func (s *Styles) rows() collection.Styles {
	rows := s.Rows
	rows.Gap = 0
	return rows
}

// shell returns the styles of s that the shell around the rows is drawn with.
func (s *Styles) shell() shell.Styles {
	return shell.Styles{
		Rows: &s.Rows, Frame: s.Frame, FrameFocused: s.FrameFocused, Title: s.Title, Count: s.Info,
		Empty: s.Empty, Query: s.Query, Hint: s.Hint,
	}
}
