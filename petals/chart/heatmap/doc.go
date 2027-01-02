// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package heatmap shows values as colors on a grid, such as what was done on each day of
// a year, or how busy each service is by the hour.
//
//	today := datetime.DateOf(time.Now())
//	m.year = heatmap.New(heatmap.NewDays(
//		datetime.Range{From: today.AddMonths(-12), To: today},
//		func(d datetime.Date) float64 { return commits[d] },
//	)).FocusFrom(&m.focus)
//
// The [Model] is as large as its cells. In less room, it shows those around the cursor,
// with arrows where there are more. The wheel scrolls it, or with shift, sideways.
//
// # Data
//
// [Days] is a calendar with a column for each week:
//
//	    Aug       Sep     Oct
//	Mon ░ ▒ · █ ▒ ░ · ▒ ▓ █ ·
//	    ▒ ▒ ░ █ · ░ ▓ ▒ · ▒ ░
//	Wed █ ░ ░ ▓ ▒ · ░ ▒ ▓ ░[█]
//	    ░ · ▒ ▒ ▓ ░ ░ · █ ▒
//	Fri · ░ ▓ ░ ░ ▒ · ▒ ▒ ▓
//	    · · ░ · · · ░ · · ·
//	    · ░ · · ░ · · · ▒ ·
//	    Less · ░ ▒ ▓ █ More   Wed, Oct 14 · 19
//
// [Matrix] is any table of values, with a label for each row and each column:
//
//	heatmap.New(heatmap.NewMatrix(
//		heatmap.Row{Label: "api", Values: api},
//		heatmap.Row{Label: "auth", Values: auth},
//	).Columns(hours...))
//
// A value that isn't a number leaves its cell empty. Give new values to
// [Model.SetData]. The cursor stays where it is, so that data can come in while someone
// looks at them.
//
// # Colors
//
// [Model.Ramp] sets the colors, such as [chart.Heat], or [chart.Diverging] for values on
// either side of a middle. [Model.Scale] says which color a value has:
//
//	continuous  a color for every value, from the lowest to the highest
//	even        a few colors, each for an equal part of the way
//	quantiles   a few colors, each for about as many cells, and one for zero
//	breaks      a few colors, from values that the program chooses
//
// Around a middle, [Scale.Around] says which value that is, so that a change of nothing has
// no color, however far the others go to one side:
//
//	m.changes.Ramp(ups).Scale(heatmap.Continuous().Around(0))
//
// The legend under the cells has the colors in order. Where the colors of a ramp can't be
// mixed, as with 16 colors or none, the cells are in shades of ·░▒▓█ as well.
//
// # Looks
//
// [Model.Look] sets what the cells are drawn with:
//
//	squares  ■ ■  a square for each cell, with gaps
//	filled   ██   cells filled with their color
//	half     ▀▄   the same with two rows to a row of the terminal, for small panes
//
// [Model.CellSize] makes the cells larger, or has them fill the room.
//
// # Pointing at cells
//
// The cell under the pointer is written beside the legend, with its value, and so is the
// one under the cursor while the heatmap has focus. [Model.Caption] is there otherwise.
// [Model.Tip] puts more about it in a box beside the cell, and [Model.Pointed] returns it,
// to show it elsewhere.
//
// A click on a cell or enter opens it. The heatmap sends an [ActivateMsg], or runs
// [Model.OnActivate], for example to list what was done that day:
//
//	m.year.OnActivate(func(e heatmap.ActivateMsg) tea.Cmd { return m.load(e.Date) })
//
// It sends a [MoveMsg], or runs [Model.OnMove], as the cursor moves. [Model.SetCursor] and
// [Model.SetDate] move it from code, and send nothing.
//
// # Keys
//
// While it has focus, the heatmap handles these keys (see [KeyMap]):
//
//	heatmap.left       left    move to the next cell that way (also h)
//	heatmap.right      right   (also l)
//	heatmap.up         up      (also k)
//	heatmap.down       down    (also j)
//	heatmap.row-start  home    go to the start of the row
//	heatmap.row-end    end     go to the end of the row
//	heatmap.first      g       go to the first cell (also ctrl+home)
//	heatmap.last       G       go to the last cell (also ctrl+end)
//	heatmap.page-up    pgup    go up by the rows in sight, or back a month
//	heatmap.page-down  pgdown  go down by the rows in sight, or on a month
//	heatmap.open       enter   open the cell (also space)
//
// In a calendar, up and down go through the days, so up from the first day of a week is
// the last one of the week before.
package heatmap
