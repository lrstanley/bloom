// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Placement is where a form puts the labels of its fields.
type Placement uint8

const (
	// Auto puts the labels beside the fields, or above them where that would
	// leave a field less than [Styles.StackBelow] cells.
	Auto Placement = iota
	// Beside puts the labels in a column before the fields.
	Beside
	// Above puts each label on a line above its field.
	Above
)

var placementNames = [...]string{"auto", "beside", "above"}

// String returns the placement's name, such as "beside".
func (p Placement) String() string {
	if int(p) < len(placementNames) {
		return placementNames[p]
	}
	return "placement(" + strconv.Itoa(int(p)) + ")"
}

// StepLook is how a wizard's step looks in one state: its mark, and the styles
// of the mark and of the title.
type StepLook struct {
	Mark             string
	MarkStyle, Title lipgloss.Style
}

// Styles is how a [Form] looks. Make them with [DefaultStyles] or [StylesFor].
//
// The form draws what's around its controls. Each control has styles of its own.
type Styles struct {
	// Frame is the box of a [Form.Framed] form, with its border and padding.
	Frame lipgloss.Style

	// Title is the form's title. Dirty is the mark after it while the form has
	// changes, in DirtyStyle. Progress is the "step 2 of 3" of a wizard.
	Title      lipgloss.Style
	Dirty      string
	DirtyStyle lipgloss.Style
	Progress   lipgloss.Style

	// Label is a field's label, LabelFocused that of the field with focus,
	// LabelInvalid that of one whose error shows, and LabelDisabled that of
	// a disabled one.
	Label, LabelFocused, LabelInvalid, LabelDisabled lipgloss.Style
	// LabelsLeft aligns the labels beside the fields to the left. Otherwise they
	// end next to their fields.
	LabelsLeft bool
	// Required is the mark after a required field's label, in RequiredStyle.
	Required      string
	RequiredStyle lipgloss.Style

	// Rail is drawn down the side of the field with focus, in RailStyle, and
	// RailInvalid beside one whose error shows, in RailInvalidStyle. Both are one
	// cell wide. A boxed field has none, because its frame shows as much.
	Rail, RailInvalid           string
	RailStyle, RailInvalidStyle lipgloss.Style

	// Section is a section's heading, and Rule the line after it, made of
	// RuleChar.
	Section, Rule lipgloss.Style
	RuleChar      string

	// Help is the text under a field or a section's heading. Error takes its
	// place, after ErrorMark. An input draws its own error, with the mark inside
	// the field.
	Help, Error lipgloss.Style
	ErrorMark   string
	// Note is the text of a [Note].
	Note lipgloss.Style

	// These are the steps of a wizard: the pages that are filled in, the one
	// that's shown, those to come, and those with an error. StepHover is the title
	// of one under the pointer that a click goes to. StepLine joins them, in
	// StepLineStyle, or in StepLineDone up to the page that's shown.
	StepDone, StepCurrent, StepTodo, StepInvalid StepLook
	StepHover                                    lipgloss.Style
	StepLine                                     string
	StepLineStyle, StepLineDone                  lipgloss.Style

	// Unsaved is the question that's asked before changes are discarded.
	Unsaved lipgloss.Style

	// Hint draws the keys on the bottom border of a framed form, and HintText the
	// words after them.
	Hint     key.Kbd
	HintText lipgloss.Style

	// RowGap is how many blank rows go between fields. With the labels above, it's
	// at least one.
	RowGap int
	// StackBelow is how wide a field must be, in cells, for its label to go beside
	// it.
	StackBelow int
	// FieldMax is how wide a field can get. Zero means no limit. The whole form is
	// then no wider than its widest label and that.
	FieldMax int

	// Scrollbar is drawn while the fields don't fit, and ScrollbarHover while the
	// pointer is on it.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle

	// Page is how a wizard's next page comes in, and StepFill how the line to its
	// step fills in.
	Page, StepFill style.Transition
}

// DefaultStyles returns the styles for drawing on sc, in the [style.Primary]
// tone.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, style.Primary) }

// StylesFor returns the styles for drawing on sc, with the headings, the current
// step and the field with focus in tone t.
func StylesFor(sc style.Scope, t style.Tone) Styles {
	accent, danger := sc.ToneText(t), sc.ToneText(style.Danger)
	return Styles{
		Frame:      sc.Box(style.Idle).Padding(1, 2),
		Title:      sc.Heading(),
		Dirty:      "●",
		DirtyStyle: sc.ToneText(style.Warning),
		Progress:   sc.Muted(),

		Label:         sc.Muted(),
		LabelFocused:  sc.Text().Bold(true),
		LabelInvalid:  danger,
		LabelDisabled: sc.Subtle(),
		Required:      "*",
		RequiredStyle: danger,

		Rail:             "▎",
		RailInvalid:      "▌",
		RailStyle:        accent,
		RailInvalidStyle: danger,

		Section:   accent.Bold(true),
		Rule:      sc.Line(),
		RuleChar:  "─",
		Help:      sc.Subtle(),
		Error:     danger,
		ErrorMark: "✗ ",
		Note:      sc.Muted(),

		StepDone:      StepLook{Mark: "✓", MarkStyle: sc.ToneText(style.Success), Title: sc.Muted()},
		StepCurrent:   StepLook{Mark: "◉", MarkStyle: accent, Title: sc.Heading()},
		StepTodo:      StepLook{Mark: "○", MarkStyle: sc.Subtle(), Title: sc.Subtle()},
		StepInvalid:   StepLook{Mark: "✗", MarkStyle: danger.Bold(true), Title: danger},
		StepHover:     sc.Text().Underline(true),
		StepLine:      "────",
		StepLineStyle: sc.Line(),
		StepLineDone:  accent,

		Unsaved: sc.ToneText(style.Warning).Bold(true),

		Hint:     key.Bare(sc, style.Idle),
		HintText: sc.Subtle(),

		RowGap:     1,
		StackBelow: 24,
		FieldMax:   60,

		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},

		Page:     sc.Theme().Motion(style.MotionChange),
		StepFill: sc.Theme().Motion(style.MotionFeedback),
	}
}
