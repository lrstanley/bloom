// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strconv"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// TasksLook is how [Tasks] are drawn. Set it with [Tasks.Look], or pass it to
// [TasksStylesFor].
type TasksLook uint8

// Looks of tasks.
const (
	// TasksBlock draws each bar with blocks, as [BlockBar].
	TasksBlock TasksLook = iota
	// TasksLine draws each bar as a thin line, as [LineBar].
	TasksLine
	// TasksCompact has no bars, only the name of each task and its percent.
	TasksCompact
)

var tasksLookNames = [...]string{"block", "line", "compact"}

// String returns the look's name, such as "line".
func (l TasksLook) String() string {
	if int(l) < len(tasksLookNames) {
		return tasksLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// TaskColumn is a column of [Tasks], which shows something of each task that
// runs. Use one of the package's, such as [ColumnPercent], or make one:
//
//	peers := feedback.TaskColumn{Title: "PEERS", Text: func(t feedback.TaskInfo) string {
//		return strconv.Itoa(m.peers[t.Key])
//	}}
//	m.pull.Columns(feedback.ColumnBar, feedback.ColumnPercent, peers)
type TaskColumn struct {
	// Title is what [Tasks.Header] shows above the column.
	Title string
	// Min is the least width of the column. The column is as wide as the
	// widest text in it, so a Min keeps what's after it from moving as the
	// text changes.
	Min int
	// Text returns what the column shows for a task that runs. It's called each
	// time the task is drawn. The last row has nothing in such a column. The
	// package's columns don't use Text.
	Text func(t TaskInfo) string

	kind columnKind
}

// columnKind tells the package's columns apart.
type columnKind uint8

const (
	columnText columnKind = iota // calls Text
	columnBar
	columnPercent
	columnRate
	columnETA
	columnSize
	columnElapsed
)

// Columns to use with [Tasks.Columns].
var (
	// ColumnBar is the task's bar. It takes the width that's left.
	ColumnBar = TaskColumn{kind: columnBar}
	// ColumnPercent is how much is done, such as " 62%". It's "–" while the
	// task's total isn't known.
	ColumnPercent = TaskColumn{Title: "DONE", Min: 4, kind: columnPercent}
	// ColumnRate is how much is done a second, such as "18 MB/s".
	ColumnRate = TaskColumn{Title: "SPEED", Min: 8, kind: columnRate}
	// ColumnETA is the time left at that rate, such as "eta 7s", or only "7s"
	// under the column's title.
	ColumnETA = TaskColumn{Title: "ETA", Min: 5, kind: columnETA}
	// ColumnSize is how much is done of the total, such as "4.2 MB/12 MB".
	ColumnSize = TaskColumn{Title: "SIZE", kind: columnSize}
	// ColumnElapsed is how long the task has run, such as "12s".
	ColumnElapsed = TaskColumn{Title: "TIME", Min: 5, kind: columnElapsed}
)

// TasksStyles is how [Tasks] look and move. Get one from [DefaultTasksStyles] or
// [TasksStylesFor].
type TasksStyles struct {
	// Spinner is how the mark of a task that runs looks and moves. Its label
	// and time styles aren't used.
	Spinner SpinnerStyles
	// Waiting, Done and Failed are the marks of tasks in those states, such as
	// ○, ✓ and ✗. Overall is the mark of the last row until all tasks have
	// finished, such as Σ.
	Waiting, Done, Failed, Overall OutcomeMark

	// Columns are what each row shows after the name, unless [Tasks.Columns]
	// sets others.
	Columns []TaskColumn
	// Bar is how the bar of each task looks and moves, and OverallBar is how
	// that of the last row does. Their Percent draws the percent, and their
	// Detail the other columns. Inside, TintPercent and Gap aren't used.
	Bar, OverallBar ProgressStyles
	// Size draws [ColumnSize].
	Size lipgloss.Style

	// Name draws the name of a task that runs or failed, NameWaiting of one
	// that waits, and NameDone of one that's done. NameOverall draws the name
	// of the last row. Note draws the notes after the names.
	Name, NameWaiting, NameDone, NameOverall, Note lipgloss.Style
	// Result draws what's in place of the columns once a task is done: how much
	// it was and how long it took. Idle draws it for one that waits, Error why
	// one failed, and Rest the line that counts the tasks there's no room for.
	Result, Idle, Error, Rest lipgloss.Style
	// Retry draws the "retry" of a task that failed, and RetryHover draws it
	// under the pointer. Kbd draws its key, while a press of it would retry that
	// task.
	Retry, RetryHover lipgloss.Style
	Kbd               key.Kbd
	// Gap is the number of cells between a mark and a name, and between columns.
	Gap int

	// Title draws the title, Summary the counts beside it, and Header the
	// titles of the columns.
	Title, Summary, Header lipgloss.Style
	// Rule is drawn over the last row, with the top of its border. Empty leaves
	// it out. In a box, it's joined to the sides with the border's MiddleLeft
	// and MiddleRight, in the color of the box. RuleStyle draws it.
	Rule      lipgloss.Border
	RuleStyle lipgloss.Style
	// Box is drawn around the tasks if they're [Tasks.Boxed], and BoxFocused
	// while they also have focus.
	Box, BoxFocused lipgloss.Style
}

// DefaultTasksStyles returns the styles of [TasksBlock] in the [style.Primary]
// tone, for drawing on sc.
func DefaultTasksStyles(sc style.Scope) TasksStyles { return TasksStylesFor(sc, TasksBlock) }

// TasksStylesFor returns the styles of look in tones, for drawing on sc. The
// spinners are in the first tone, and the bars in a gradient of them if there
// are several. With none, it's [style.Primary]. The last row is in the
// [style.Secondary] tone, to set it apart.
//
// Tasks are marked:
//
//	○ waiting      subtle, its name muted
//	⠴ running      a spinner
//	✓ done         the success tone, its name muted
//	✗ failed       the danger tone, with why it failed in it
//	Σ all tasks    the secondary tone, until all have finished
//
// The columns are the bar, the percent, the rate, the time left and the size,
// or only the percent if look is [TasksCompact].
func TasksStylesFor(sc style.Scope, look TasksLook, tones ...style.Tone) TasksStyles {
	if len(tones) == 0 {
		tones = []style.Tone{style.Primary}
	}
	bar := pick(look == TasksLine, LineBar, BlockBar)
	spin := SpinnerStylesFor(sc, QuadGap, tones[0])
	s := TasksStyles{
		Spinner:     spin,
		Waiting:     OutcomeMark{Glyph: "○", Style: sc.Subtle()},
		Done:        spin.Succeeded,
		Failed:      spin.Failed,
		Overall:     OutcomeMark{Glyph: "Σ", Style: sc.ToneText(style.Secondary).Bold(true)},
		Columns:     []TaskColumn{ColumnBar, ColumnPercent, ColumnRate, ColumnETA, ColumnSize},
		Bar:         ProgressStylesFor(sc, bar, tones...),
		OverallBar:  ProgressStylesFor(sc, bar, style.Secondary),
		Size:        sc.Subtle(),
		Name:        sc.Text(),
		NameWaiting: sc.Muted(),
		NameDone:    sc.Muted(),
		NameOverall: sc.Text().Bold(true),
		Note:        sc.Muted(),
		Result:      sc.Subtle(),
		Idle:        sc.Subtle(),
		Error:       sc.ToneText(style.Danger),
		Rest:        sc.Subtle(),
		Retry:       sc.Muted(),
		RetryHover:  sc.Text().Underline(true),
		Kbd:         key.Bare(sc, style.Idle),
		Gap:         1,
		Title:       sc.Heading(),
		Summary:     sc.Muted(),
		Header:      sc.Subtle(),
		Rule:        lipgloss.NormalBorder(),
		RuleStyle:   sc.Line(),
		Box:         sc.Frame(style.Neutral, style.Idle).Padding(0, 1),
		BoxFocused:  sc.Frame(style.Neutral, style.Focus).Padding(0, 1),
	}
	if look == TasksCompact {
		s.Columns = []TaskColumn{ColumnPercent}
		s.Rule = lipgloss.Border{}
	}
	return s
}

// mark returns the mark of a task in state st that isn't running.
func (s *TasksStyles) mark(st TaskState) OutcomeMark {
	switch st {
	case TaskDone:
		return s.Done
	case TaskFailed:
		return s.Failed
	case TaskWaiting, TaskRunning:
	}
	return s.Waiting
}

// name returns the style of the name of a task in state st.
func (s *TasksStyles) name(st TaskState) lipgloss.Style {
	switch st {
	case TaskWaiting:
		return s.NameWaiting
	case TaskDone:
		return s.NameDone
	case TaskRunning, TaskFailed:
	}
	return s.Name
}
