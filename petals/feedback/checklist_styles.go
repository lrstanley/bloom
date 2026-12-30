// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// ChecklistLook is how a [Checklist] is laid out. Set it with
// [Checklist.Look], or pass it to [ChecklistStylesFor].
type ChecklistLook uint8

// Checklist looks.
const (
	// ChecklistPlain lists the steps, with sub-steps indented under
	// their step.
	ChecklistPlain ChecklistLook = iota
	// ChecklistTree joins sub-steps to their step with the lines of a tree:
	// ├ and └.
	ChecklistTree
	// ChecklistBoxed puts the steps in a box, with the title and the state
	// of the whole checklist on its top border. A running step shows the
	// last three lines it printed, rather than one.
	ChecklistBoxed
)

var checklistLookNames = [...]string{"plain", "tree", "boxed"}

// String returns the look's name, such as "boxed".
func (l ChecklistLook) String() string {
	if int(l) < len(checklistLookNames) {
		return checklistLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// ChecklistGuide holds the lines that join sub-steps to their step in a
// [ChecklistTree]. Each part should be as wide as [ChecklistStyles.Indent].
// Narrower parts are padded with blanks, so with every part empty, as in a
// [ChecklistPlain], sub-steps are only indented.
type ChecklistGuide struct {
	// Tee goes before a sub-step that has more sub-steps after it, and
	// Elbow before the last one. Pipe continues the line past the rows
	// between them.
	Pipe, Tee, Elbow string
}

// ChecklistStyles is how a [Checklist] looks. Get one from
// [DefaultChecklistStyles] or [ChecklistStylesFor].
type ChecklistStyles struct {
	// Spinner is how a running step's mark looks and moves: its spin, colors
	// and motion. Its label and time styles aren't used, because the
	// checklist has its own.
	Spinner SpinnerStyles
	// Pending, Done, Warned, Failed and Skipped are the marks of the steps
	// in those states, such as ○, ✓, !, ✗ and ⊘.
	Pending, Done, Warned, Failed, Skipped OutcomeMark

	// Label draws the label of a step that's done, warned or failed.
	// Running, Waiting and Off draw the label of a step that's running,
	// pending or skipped.
	Label, Running, Waiting, Off lipgloss.Style
	// Time draws how long a step took.
	Time lipgloss.Style
	// Gap is the number of cells between a step's mark, its label, its
	// summary if it has one (see [Checklist.Summary]), and its time.
	Gap int

	// Indent sets how far in each level of sub-steps is drawn, by its width.
	// Guide holds the lines drawn in that indent, in GuideStyle.
	Indent     string
	Guide      ChecklistGuide
	GuideStyle lipgloss.Style

	// Gutter goes before each line under a step, such as "│ ". What a step
	// printed is drawn in Output, after a gutter in GutterStyle.
	//
	// If the step failed, what it printed and why it failed are drawn in
	// Error, after a gutter in ErrorGutter. What a step warned of is drawn
	// in Warning, after a gutter in WarnGutter.
	Gutter              string
	GutterStyle, Output lipgloss.Style
	ErrorGutter, Error  lipgloss.Style
	WarnGutter, Warning lipgloss.Style
	// Tail is how many of its last lines a running step shows. FailTail is
	// how many a failed step shows before why it failed.
	//
	// Open is the most rows the output of an expanded step takes, for
	// example after a click on the step. Longer output scrolls. Zero sets
	// no limit.
	Tail, FailTail, Open int
	// Scrollbar draws the scrollbar beside an expanded step's output, which
	// shows while some of the output is out of sight. ScrollbarHover draws
	// it while it's under the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle

	// Title draws the checklist's title. Status draws the state of the
	// whole checklist beside it. Once the checklist is done, warned or
	// failed, the state takes the color of that state's mark.
	Title, Status lipgloss.Style
	// Box is drawn around the steps if it has a top border. The title and
	// the state of the whole checklist are drawn on that border. BoxFocused
	// is used instead while the checklist has focus.
	Box, BoxFocused lipgloss.Style

	// Cursor is the fill of the row under the cursor while the checklist has
	// focus, and CursorHover is its fill while it's also under the pointer.
	// Hover is the fill of any other row under the pointer. CursorText draws
	// the label on the cursor's row.
	Cursor, CursorHover, Hover lipgloss.Style
	CursorText                 lipgloss.Style
}

// DefaultChecklistStyles returns the styles of [ChecklistPlain], for drawing
// on sc.
func DefaultChecklistStyles(sc style.Scope) ChecklistStyles {
	return ChecklistStylesFor(sc, ChecklistPlain)
}

// ChecklistStylesFor returns the styles of look, for drawing on sc. Steps
// are marked:
//
//	○ pending      subtle, its label muted
//	⠴ running      a spinner in the primary tone, its label bold
//	✓ done         the success tone
//	! warned       the warning tone, with what it warned of in it
//	✗ failed       the danger tone, with what it printed in it
//	⊘ skipped      subtle, its label too
//
// Each state has a different glyph, so it can be told apart without color.
//
// The marks are plain text that most fonts have, not Nerd Font icons. The
// width of ⊘ and ○ is ambiguous: a terminal set to draw them two cells wide,
// as for CJK text, misaligns what follows them. For such a terminal, set the
// marks to others, for example those of an icon set.
func ChecklistStylesFor(sc style.Scope, look ChecklistLook) ChecklistStyles {
	sel := sc.Theme().On(style.SelectedRow)
	spin := DefaultSpinnerStyles(sc)
	s := ChecklistStyles{
		Spinner:        spin,
		Pending:        OutcomeMark{Glyph: "○", Style: sc.Subtle()},
		Done:           spin.Succeeded,
		Warned:         spin.Warned,
		Failed:         spin.Failed,
		Skipped:        OutcomeMark{Glyph: "⊘", Style: sc.Subtle()},
		Label:          sc.Text(),
		Running:        sc.Text().Bold(true),
		Waiting:        sc.Muted(),
		Off:            sc.Subtle(),
		Time:           sc.Muted(),
		Gap:            1,
		Indent:         "  ",
		GuideStyle:     sc.Line(),
		Gutter:         "│ ",
		GutterStyle:    sc.Line(),
		Output:         sc.Muted(),
		ErrorGutter:    sc.ToneText(style.Danger),
		Error:          sc.ToneText(style.Danger),
		WarnGutter:     sc.ToneText(style.Warning),
		Warning:        sc.ToneText(style.Warning),
		Tail:           1,
		FailTail:       3,
		Open:           12,
		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},
		Title:          sc.Heading(),
		Status:         sc.Muted(),
		Cursor:         sc.Row(style.Selected | style.Focus),
		CursorHover:    sc.Row(style.Selected | style.Focus | style.Hover),
		Hover:          sc.Row(style.Hover),
		CursorText:     sel.Text(),
	}
	switch look {
	case ChecklistTree:
		s.Guide = ChecklistGuide{Pipe: "│ ", Tee: "├ ", Elbow: "└ "}
	case ChecklistBoxed:
		s.Box = sc.Frame(style.Neutral, style.Idle).Padding(0, 1)
		s.BoxFocused = sc.Frame(style.Neutral, style.Focus).Padding(0, 1)
		s.Tail = 3
	case ChecklistPlain:
	}
	return s
}

// mark returns the mark of a step in state st. A running step has no mark
// here, because it shows a spinner.
func (s *ChecklistStyles) mark(st StepState) OutcomeMark {
	switch st {
	case StepDone:
		return s.Done
	case StepWarned:
		return s.Warned
	case StepFailed:
		return s.Failed
	case StepSkipped:
		return s.Skipped
	case StepPending, StepRunning:
	}
	return s.Pending
}

// label returns the style of the label of a step in state st.
func (s *ChecklistStyles) label(st StepState) lipgloss.Style {
	switch st {
	case StepRunning:
		return s.Running
	case StepPending:
		return s.Waiting
	case StepSkipped:
		return s.Off
	case StepDone, StepWarned, StepFailed:
	}
	return s.Label
}

// status returns the style for the state of the whole checklist, st.
func (s *ChecklistStyles) status(st StepState) lipgloss.Style {
	switch st {
	case StepDone:
		return s.Status.Foreground(s.Done.Style.GetForeground())
	case StepWarned:
		return s.Status.Foreground(s.Warned.Style.GetForeground())
	case StepFailed:
		return s.Status.Foreground(s.Failed.Style.GetForeground())
	case StepPending, StepRunning, StepSkipped:
	}
	return s.Status
}

// boxed reports whether the steps are drawn in a box.
func (s *ChecklistStyles) boxed() bool { return s.Box.GetBorderTopSize() > 0 }
