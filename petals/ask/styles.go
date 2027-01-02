// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
)

// Look is how a [Session] lays out its questions, work and lines.
type Look uint8

const (
	// Columns puts the labels in a column, with the answers beside them, and a
	// blank row between the questions and the work after them.
	Columns Look = iota
	// Marks starts each question with a mark that changes once it's answered.
	// Answers go right after the labels.
	Marks
	// Guide joins everything with a line down the left side.
	Guide
)

var lookNames = [...]string{"columns", "marks", "guide"}

// String returns the look's name, such as "columns".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns all the looks.
func Looks() []Look { return []Look{Columns, Marks, Guide} }

// Styles is how a [Session] looks. Make them with [DefaultStyles] or [StylesFor].
//
// A session draws what's around its controls. The controls, the spinners and the
// bars take their styles from the theme. To change those, give the session a theme
// made with [style.WithStyles] (see [Session.Theme]).
type Styles struct {
	// Look is how everything is laid out.
	Look Look

	// Indent is how many cells everything is set in from the left.
	Indent int
	// LabelWidth is how wide the column of labels is in [Columns]. A longer label
	// has its question's control under it, and its answer right after it.
	LabelWidth int
	// StackBelow is how much room a control needs beside its label, in cells, to
	// not go under it.
	StackBelow int
	// Width is how wide a question and a text can get, and TimeWidth how wide the
	// work can, which ends with the time it took. Both count from the left edge.
	Width, TimeWidth int
	// Gap is how many rows go between two questions, two pieces of work, or two
	// lines, and GroupGap how many go between one of these and another.
	Gap, GroupGap int

	// Asking, Answered and Canceled are the marks before a question's label, in
	// [Marks] and [Guide].
	Asking, Answered, Canceled feedback.OutcomeMark
	// Label is the label of the question being asked, and LabelDone that of one
	// that's answered. Answer is the answer, and CanceledText what's in place of
	// one, which is CanceledWord.
	Label, LabelDone, Answer, CanceledText lipgloss.Style

	// Help is the text under a question. Error takes its place, after ErrorMark.
	Help, Error lipgloss.Style
	ErrorMark   string

	// Rail is the line down the left side in [Guide]. RailStart is its first row,
	// beside a title, and RailEnd its last. Each is one cell wide.
	Rail, RailStart, RailEnd string
	RailStyle                lipgloss.Style

	// Title is the text of [Session.Title], Name and Value the two parts of a
	// [Session.Line], and End the text of [Session.End].
	Title, Name, Value, End lipgloss.Style

	// Output is what failed work printed, after Gutter, which is one cell wide, and
	// Warning what it warned of. Why it failed is drawn in Error. Tail is how many of the
	// last lines it printed are shown. Without a terminal, all that were kept are.
	Output, Warning lipgloss.Style
	Gutter          string
	GutterStyle     lipgloss.Style
	Tail            int
	// BarWidth is how wide a progress bar can get.
	BarWidth int

	// Yes and No are the answers of a confirm, and None the answer of a
	// multi-select with nothing marked. Mask is the answer of a password, which
	// doesn't tell how long it is. Canceling is next to work that was asked to
	// stop, and More after the number of steps that don't fit.
	Yes, No, None, Mask, CanceledWord, Canceling, More string
}

// DefaultStyles returns the styles of [Columns], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Columns) }

// StylesFor returns the styles of look l, for drawing on sc.
func StylesFor(sc style.Scope, l Look) Styles {
	accent, success, danger := sc.ToneText(style.Primary), sc.ToneText(style.Success), sc.ToneText(style.Danger)
	st := Styles{
		Look:       l,
		LabelWidth: 16,
		StackBelow: 24,
		Width:      80,
		TimeWidth:  50,
		GroupGap:   1,

		Asking:       feedback.OutcomeMark{Glyph: "?", Style: accent.Bold(true)},
		Answered:     feedback.OutcomeMark{Glyph: "✓", Style: success},
		Canceled:     feedback.OutcomeMark{Glyph: "✗", Style: danger},
		Label:        sc.Text().Bold(true),
		LabelDone:    sc.Muted(),
		Answer:       sc.Text(),
		CanceledText: sc.ToneText(style.Warning),

		Help:      sc.Muted(),
		Error:     danger,
		ErrorMark: "✗ ",

		Title: sc.Heading(),
		Name:  sc.Text().Bold(true),
		Value: sc.Text(),
		End:   sc.Text(),

		Output:      sc.Muted(),
		Warning:     sc.ToneText(style.Warning),
		Gutter:      "│",
		GutterStyle: sc.Line(),
		Tail:        10,
		BarWidth:    20,

		Yes:          "Yes",
		No:           "No",
		None:         "none",
		Mask:         "●●●●●●●●",
		CanceledWord: "canceled",
		Canceling:    "canceling",
		More:         "more",
	}
	switch l {
	case Columns:
		st.Indent = 2
	case Marks:
	case Guide:
		st.Asking.Glyph, st.Answered.Glyph, st.Canceled.Glyph = "◆", "◇", "■"
		st.Rail, st.RailStart, st.RailEnd = "│", "┌", "└"
		st.RailStyle = sc.Line()
		st.Gap = 1
	}
	return st
}
