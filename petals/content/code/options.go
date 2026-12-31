// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

// none is the name of what shows nothing.
const none = "none"

// Numbers is how the lines are numbered.
type Numbers uint8

const (
	// NoNumbers leaves out the numbers.
	NoNumbers Numbers = iota
	// Absolute numbers the lines from the first.
	Absolute
	// Relative numbers them from the caret's line, which has its own number. In a
	// view without a caret, it's the same as Absolute.
	Relative
)

var numbersNames = [...]string{none, "absolute", "relative"}

// String returns the name, such as "relative".
func (n Numbers) String() string { return name(numbersNames[:], uint8(n), "numbers") }

// Whitespace is which spaces, tabs and line ends are shown.
type Whitespace uint8

const (
	// HideWhitespace shows none.
	HideWhitespace Whitespace = iota
	// TrailingWhitespace shows those after the last character of a line.
	TrailingWhitespace
	// AllWhitespace shows all of them.
	AllWhitespace
)

var whitespaceNames = [...]string{"hidden", "trailing", "all"} //nolint:goconst // each type names its own values.

// String returns the name, such as "trailing".
func (w Whitespace) String() string { return name(whitespaceNames[:], uint8(w), "whitespace") }

// Messages is which diagnostics have their message after the end of their line.
type Messages uint8

const (
	// NoMessages shows none.
	NoMessages Messages = iota
	// CaretMessages shows those of the caret's line.
	CaretMessages
	// AllMessages shows all of them.
	AllMessages
)

var messagesNames = [...]string{none, "caret", "all"} //nolint:goconst // each type names its own values.

// String returns the name, such as "caret".
func (m Messages) String() string { return name(messagesNames[:], uint8(m), "messages") }

// Minimap is whether an overview of the text is shown, and where.
type Minimap uint8

const (
	// NoMinimap leaves it out.
	NoMinimap Minimap = iota
	// MinimapBeside puts it in columns of its own, on the right of the text.
	MinimapBeside
	// MinimapOver draws it over the end of the text, which keeps all of the width.
	MinimapOver
)

var minimapNames = [...]string{none, "beside", "over"}

// String returns the name, such as "beside".
func (m Minimap) String() string { return name(minimapNames[:], uint8(m), "minimap") }

// Guides is which of the lines are drawn that go down from where blocks are indented.
type Guides uint8

const (
	// NoGuides draws none.
	NoGuides Guides = iota
	// AllGuides draws them at every level. The one of the block that the caret is in
	// stands out.
	AllGuides
	// CaretGuide draws only the one of the block that the caret is in.
	CaretGuide
)

var guidesNames = [...]string{none, "all", "caret"}

// String returns the name, such as "all".
func (g Guides) String() string { return name(guidesNames[:], uint8(g), "guides") }

// Blame is which lines have what [View.Blame] says about them at their end.
type Blame uint8

const (
	// CaretBlame is only the caret's line.
	CaretBlame Blame = iota
	// LineBlame is each line.
	LineBlame
)

var blameNames = [...]string{"caret", "line"}

// String returns the name, such as "caret".
func (b Blame) String() string { return name(blameNames[:], uint8(b), "blame") }

// Bar is what the bar beside a line says about it.
type Bar uint8

const (
	// NoBar leaves out the bar, for example for a line without code.
	NoBar Bar = iota
	// Covered is for a line that the tests run, Partial for one they run a part of, and
	// Uncovered for one they don't.
	Covered
	Partial
	Uncovered
	// Added is for a line that wasn't there before, and Modified for one that was
	// different. With Removed, lines are missing above it.
	Added
	Modified
	Removed

	bars
)

var barNames = [...]string{none, "covered", "partial", "uncovered", "added", "modified", "removed"}

// String returns the name, such as "covered".
func (b Bar) String() string { return name(barNames[:], uint8(b), "bar") }

func name(names []string, i uint8, kind string) string {
	if int(i) < len(names) {
		return names[i]
	}
	return kind + "(" + strconv.Itoa(int(i)) + ")"
}

// Diagnostic is something to say about a part of the code, such as an error that a
// compiler found.
type Diagnostic struct {
	// From and To are the part it's about. If they're the same, it's about the
	// character there.
	From, To bloom.Pos
	// Tone is how bad it is: [style.Danger] for an error, [style.Warning],
	// [style.Info], or [style.Neutral] for a hint.
	Tone    style.Tone
	Message string
	// Source is what found it, such as "vet", and Code its name there, such as
	// "SA4006".
	Source, Code string
	// Unused draws the part faint, for code that has no effect, and Deprecated
	// strikes it through.
	Unused, Deprecated bool

	owner string // see [View.DiagnosticsOf]
}

// severity orders tones by how much they matter.
func severity(t style.Tone) int {
	switch t {
	case style.Danger:
		return 3
	case style.Warning:
		return 2
	case style.Info:
		return 1
	case style.Neutral, style.Primary, style.Secondary, style.Success:
	}
	return 0
}

// on returns the diagnostics that start on line, which are next to each other.
func (v *View) on(line int) []Diagnostic {
	i, j := 0, len(v.problems)
	for i < j {
		if m := (i + j) / 2; v.problems[m].From.Line < line {
			i = m + 1
		} else {
			j = m
		}
	}
	j = i
	for j < len(v.problems) && v.problems[j].From.Line == line {
		j++
	}
	return v.problems[i:j]
}

// worst returns the diagnostic of ds that matters most, the first of those that
// matter as much, or nil if there are none.
func worst(ds []Diagnostic) *Diagnostic {
	var out *Diagnostic
	for i := range ds {
		if out == nil || severity(ds[i].Tone) > severity(out.Tone) {
			out = &ds[i]
		}
	}
	return out
}
