// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package gantt shows tasks as bars over time, such as the roadmap of a project: what's done,
// what waits for what, and where that is from today.
//
//	m.plan = gantt.New(
//		gantt.Task{Key: "auth", Text: "Auth rewrite", Start: mar(3), End: mar(23), Progress: 1},
//		gantt.Task{Key: "billing", Text: "Billing API", Start: mar(27), End: apr(16), Progress: 0.2,
//			After: []string{"auth"}},
//		gantt.Task{Text: "Beta launch", Start: apr(28), Milestone: true, After: []string{"billing"}},
//	).Title("Platform v2").FocusFrom(&m.focus)
//
// The [Model] has a row for each task, and fills the width it has. If it's too low for all of
// them, it scrolls. Only the rows in sight are drawn, so there can be many.
//
//	  Platform v2         March 2026                    April
//	  day week month      2      9      16     23     30     6      13     20     27
//	  ───────────────────┬───────────────────────────▾─────────────────────────────────
//	› Auth rewrite  100% │ █████████████████████╮    ┆
//	  Billing API    20% │                      ╰─▸████░░░░░░░░░░░░░░░░░╮
//	  Beta launch        │                           ┆                  ╰─────────▸◆
//	                      ┆ today Mar 29   Auth rewrite  Mar 3 → Mar 23 · 21d · 100%
//
// # Tasks
//
// A [Task] goes from one day to another, both included. One that's a milestone is a ◆ on its
// day. One without a start isn't planned yet, and has only its name.
//
// [Task] Progress fills the bar up to where it's done. A line goes from each of the tasks in
// After to the start of this one. If that's before they end, the line is in the danger tone.
// The chart never moves a task by itself.
//
// [Task] Baseline has the days that the task was first planned for. They're a thin line along the
// bottom of the bar, or a ◇ for a milestone, which stays where it is when the task moves. The
// line under the chart says how many days late or early the task ends. Where a terminal has too
// few colors for the line to be on the bar, it's only beside it.
//
// Tasks with the same Group are under its name, which shows how long all of them take. They're
// in the order that they're given in, after those without a group.
//
// # Looks
//
// [Model.Look] sets how the tasks are drawn. Solid is the default. Outlined has a line around
// each bar, and takes three lines for it. Compact has one row for each group, with the names on
// the bars. Tasks at the same time are below each other in it.
//
//	                  March 2026                    April                         May
//	  day week month  2      9      16     23     30     6      13     20     27     4
//	  ───────────────┬───────────────────────────▾─────────────────────────────────────────
//	› Platform       │ █Auth rewrite██░░░░░░──▸░Billing API░░░░░░░░░╮
//	                 │                           ┆    ░Rate limiter░░░
//	  Data       50% │       █Schema migration░░░░░░░░░░            │
//	  Launch         │                           ┆                  ╰───▸◆ Beta launch
//
// [Model.Tone] sets the color of the bars, and [Task] Tone that of one. Without colors, a mark
// before its percentage says so.
//
// In little room, the percentages go first, and then the names, which are on the bars instead.
//
// # Time
//
// A cell is a day with [Week], a third of one with [Day], and three days with [Month]. The user
// changes that with a click on its name, with ctrl and the wheel, or with the keys. The chart
// then sends a [ScaleMsg], or runs [Model.OnScale]. Some terminals keep ctrl and the wheel for
// themselves.
//
// A drag goes through time, and so does the wheel sideways, with shift, or over the axis. An
// arrow at the edge of a row says that its task is out of sight, and a click on it shows it.
//
// At first, the chart starts at the first task, or if they don't all fit, around today.
// [Model.ShowDate] goes elsewhere. [Model.Clock] sets what day today is.
//
// # Moving tasks
//
// With [Model.Movable], the user can drag a bar to other days, or one of its ends to make it
// longer or shorter. Esc puts it back during the drag. The task then has its new dates, and the
// chart sends a [RescheduleMsg], or runs [Model.OnReschedule], for the program to save them:
//
//	m.plan.Movable(true).OnReschedule(func(e gantt.RescheduleMsg) tea.Cmd {
//		return m.save(e.Key, e.Start, e.End)
//	})
//
// To take it back, give the chart the tasks as they were, with [Model.SetTasks]. That's also for
// when there are new ones. The cursor stays with its key, and so does a drag.
//
// # Opening tasks
//
// The task under the cursor has its dates under the chart, and what it waits for. A click moves
// the cursor, and a double click or enter opens the task. The chart sends a [MoveMsg] and an
// [ActivateMsg], or runs [Model.OnMove] and [Model.OnActivate].
//
// # Keys
//
// While it has focus, the chart handles these keys of its own (see [KeyMap]):
//
//	gantt.left        left         go earlier (also h)
//	gantt.right       right        go later (also l)
//	gantt.page-left   <            go earlier by half of the time in sight
//	gantt.page-right  >            go later by that
//	gantt.today       t            go to today
//	gantt.zoom-in     +            show less time in more detail (also =)
//	gantt.zoom-out    -            show more time in less (also _)
//	gantt.earlier     shift+left   move the task a day earlier (also H)
//	gantt.later       shift+right  move it a day later (also L)
//	gantt.shorten     alt+left     end it a day earlier
//	gantt.lengthen    alt+right    end it a day later
//	gantt.cancel      esc          put back the task that's dragged
//
// With several tasks in a row, left and right first go from one to the next. The keys that move
// a task work only with [Model.Movable].
//
// These are those of the [bloomfx.dev/petals/collection] that holds the rows (see
// [Model.RowKeyMap]):
//
//	collection.up         up      move the cursor up (also k and ctrl+p)
//	collection.down       down    (also j and ctrl+n)
//	collection.page-up    pgup    move it by the rows in sight
//	collection.page-down  pgdown
//	collection.home       home    move it to the first row
//	collection.end        end     move it to the last row
//	collection.activate   enter   open the task
//
// The wheel scrolls the rows and leaves the cursor where it is.
package gantt
