// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// StepperLook is how a [Stepper] lays out its steps.
type StepperLook uint8

const (
	// StepperNumbers puts the number of each step on a line, with its label
	// below. The line is as wide as the width it's given. It is two rows tall.
	StepperNumbers StepperLook = iota
	// StepperDots puts a dot for each step on a line, and says which step it is
	// after them. It is one row, at its own width.
	StepperDots
	// StepperInline puts the steps in a row, each with a mark before its label
	// and a short line between them. It is one row, at its own width.
	StepperInline
	// StepperVertical puts the steps in a column, each with its detail under its
	// label, and a line down the side. It fills the width it's given.
	StepperVertical
)

var stepperLookNames = [...]string{"numbers", dotsName, "inline", "vertical"}

// String returns the look's name, such as "numbers".
func (l StepperLook) String() string {
	if int(l) < len(stepperLookNames) {
		return stepperLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// StepperLooks returns every look, from [StepperNumbers] to [StepperVertical].
func StepperLooks() []StepperLook {
	return []StepperLook{StepperNumbers, StepperDots, StepperInline, StepperVertical}
}

// StepLook is how a step looks in one state.
type StepLook struct {
	// Mark is the step's mark, such as "✓". If it's empty, the mark is the
	// step's number. Open and Close go on either side of it, such as "(" and
	// ")". All three are drawn in MarkStyle.
	Open, Mark, Close string
	MarkStyle         lipgloss.Style
	// Label draws the step's label, and Detail the text under it.
	Label, Detail lipgloss.Style
}

// StepperStyles is how a [Stepper] looks. Make them with [StepperStylesFor],
// from a [StepperLook] and a tone.
type StepperStyles struct {
	// Look is how the steps are laid out.
	Look StepperLook

	// Current is the step the user is on. The others are steps in the
	// [StepState] of the same name. Invalid is a step with [StepError], and
	// CurrentInvalid is the current step with one.
	Current, CurrentInvalid          StepLook
	Upcoming, Done, Skipped, Invalid StepLook
	// Hover draws the label of a step under the pointer that a click goes to,
	// or its mark with [StepperDots].
	Hover lipgloss.Style

	// Optional goes after the label of an optional step, such as "?", in
	// OptionalStyle.
	Optional      string
	OptionalStyle lipgloss.Style

	// Line is one cell of the line between two steps, in LineStyle. LineDone
	// takes its place up to the current step, in LineDoneStyle.
	Line, LineDone           string
	LineStyle, LineDoneStyle lipgloss.Style
	// LineLen is how many cells long the line between two steps is. With
	// [StepperNumbers], it's at least that long if the stepper isn't given a
	// width, and [StepperVertical] doesn't use it.
	LineLen int

	// Count draws the text after the dots of [StepperDots] (see [Stepper.Count]).
	Count lipgloss.Style

	// More draws how many steps are out of sight on either side, such as "↑ 2",
	// where [StepperVertical] doesn't have a row for each.
	More lipgloss.Style

	// Fill is how the line fills when the stepper goes to another step. If it
	// may not move, the line only changes color. The zero value fills it at
	// once.
	Fill style.Transition
}

// DefaultStepperStyles returns the styles of [StepperNumbers] in the
// [style.Primary] tone, for drawing on sc.
func DefaultStepperStyles(sc style.Scope) StepperStyles {
	return StepperStylesFor(sc, StepperNumbers, style.Primary)
}

// StepperStylesFor returns the styles of look, with the current step in tone t,
// for drawing on sc. Steps are marked:
//
//	 3   ◉   current      the tone, its label bold
//	(3)  ○   upcoming     subtle
//	 ✓   ✓   done         the success tone, as is the line behind it
//	(⊘)  ⊘   skipped      subtle
//	 ✗   ✗   error        the danger tone, its label too
//
// The marks on the left are for [StepperNumbers], where those of the current
// step, done steps and steps with an error are on a fill. [StepperDots] marks a
// done step with "●".
//
// Each state has a different mark, and the line is heavier up to the current
// step, so neither is shown by color alone. The width of ◉, ○, ● and ⊘ is
// ambiguous: for a terminal set to draw them two cells wide, as for CJK text, set
// the marks to others.
func StepperStylesFor(sc style.Scope, look StepperLook, t style.Tone) StepperStyles {
	muted, subtle := sc.Muted(), sc.Subtle()
	success, danger := sc.ToneText(style.Success), sc.ToneText(style.Danger)
	s := StepperStyles{
		Look:          look,
		Current:       StepLook{Mark: "◉", MarkStyle: sc.ToneText(t), Label: sc.Heading(), Detail: muted},
		Upcoming:      StepLook{Mark: "○", MarkStyle: subtle, Label: subtle, Detail: subtle},
		Done:          StepLook{Mark: "✓", MarkStyle: success, Label: muted, Detail: subtle},
		Skipped:       StepLook{Mark: "⊘", MarkStyle: subtle, Label: subtle, Detail: subtle},
		Invalid:       StepLook{Mark: "✗", MarkStyle: danger.Bold(true), Label: danger, Detail: danger},
		Hover:         sc.Text().Underline(true),
		Optional:      "?",
		OptionalStyle: subtle,
		Line:          "─",
		LineDone:      "━",
		LineStyle:     sc.Line(),
		LineDoneStyle: success,
		LineLen:       4,
		Count:         muted,
		More:          muted,
		Fill:          sc.Theme().Motion(style.MotionFeedback),
	}
	switch look {
	case StepperNumbers:
		fill := func(l *StepLook, t style.Tone, mark string) {
			box := onFill(sc.Tone(t, style.Solid, style.Idle), TabLook{}, lipgloss.NewStyle()).Box
			l.Open, l.Mark, l.Close, l.MarkStyle = " ", mark, " ", box.Bold(true)
		}
		fill(&s.Current, t, "")
		fill(&s.Done, style.Success, "✓")
		fill(&s.Invalid, style.Danger, "✗")
		s.Upcoming.Open, s.Upcoming.Mark, s.Upcoming.Close = "(", "", ")"
		s.Skipped.Open, s.Skipped.Close = "(", ")"
		s.LineLen = 12
	case StepperDots:
		s.Done.Mark = "●"
		s.LineLen = 5
	case StepperVertical:
		s.Line, s.LineDone = "│", "┃"
		s.Optional = " optional"
	case StepperInline:
	}
	s.CurrentInvalid = s.Invalid
	s.CurrentInvalid.Label = s.Invalid.Label.Bold(true)
	return s
}

// look returns the look of a step in state st. current is whether it's the one
// the user is on.
func (s *StepperStyles) look(st StepState, current bool) *StepLook {
	switch {
	case current && st == StepError:
		return &s.CurrentInvalid
	case current:
		return &s.Current
	}
	switch st {
	case StepDone:
		return &s.Done
	case StepSkipped:
		return &s.Skipped
	case StepError:
		return &s.Invalid
	case StepAuto, StepUpcoming:
	}
	return &s.Upcoming
}
