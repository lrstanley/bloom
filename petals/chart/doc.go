// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package chart draws data. Its [Plot] is what charts have in common: scales,
// axes with ticks, a grid, a legend, and a crosshair that shows the values
// under the pointer. What it shows are its marks, such as lines or bars, which
// only say which values they cover and draw themselves.
//
//	m.load = chart.NewPlot(
//		chart.NewSeries("api", &line{m.api}),
//		chart.NewSeries("web", &line{m.web}),
//	).X(chart.Time()).Titles("", "requests/s").FocusFrom(&m.focus)
//
// Place it in a layout like any other child. It fills the room it has.
//
// # Bars
//
// [Bars] are a mark with a bar for each value. Their names are in the scale,
// from [Categories]:
//
//	chart.NewPlot(
//		chart.NewSeries("requests", chart.NewBars(420, 610, 910)),
//		chart.NewSeries("errors", chart.NewBars(80, 160, 310)),
//	).X(chart.Categories("Mon", "Tue", "Wed"))
//
// The bars of the series are side by side, or on top of each other with
// [Plot.Stacked]. They go across if the categories are on the y-axis instead:
// give them to [Plot.Y]. [Plot.BarSize] makes them thinner, with gaps between
// them, and [Plot.Values] writes the values at their ends. They end at an eighth
// of a cell, ▁▂▃▄▅▆▇█ or ▏▎▍▌▋▊▉█, so that small differences show.
//
// [Bars.At] puts them elsewhere than at 0, 1, 2 and so on, for example at times,
// and [Bars.Color] gives each a color of its own.
//
// # Marks
//
// A [Mark] has two methods. Extent adds the values it covers, which the scales
// then fit. Draw draws it on an [Area], which turns values into places on
// a [Canvas], and has the [Pen] of the series:
//
//	func (l *line) Extent(x, y *chart.Extent) {
//		x.Add(l.xs...)
//		y.Add(l.ys...)
//	}
//
//	func (l *line) Draw(a *chart.Area) {
//		for i := range l.xs {
//			if i > 0 {
//				a.Canvas.Line(a.X(l.xs[i-1]), a.Y(l.ys[i-1]), a.X(l.xs[i]), a.Y(l.ys[i]), a.Pen)
//			}
//			a.Hit(i, l.xs[i], l.ys[i])
//		}
//	}
//
// [Area.Hit] is what makes a value something to point at, and [Area.HitRect]
// one that takes up space, such as a bar. [Area.Label] writes text over the
// marks. The plot asks its marks again for every frame, so a mark that has
// a pointer to its data shows changes by itself.
//
// # Markers
//
// A canvas has several dots to a cell. [Plot.Marker] sets how they're drawn:
//
//	braille     2×4 dots  ⢀⡠⠔⠊⠁  the finest that nearly every terminal draws
//	octant      2×4 dots         as fine, but solid, with two colors to a cell
//	sextant     2×3 dots         solid, with two colors to a cell
//	quadrant    2×2 dots  ▗▄▞▀▘  solid, with two colors to a cell
//	half-block  1×2 dots  ▄▄▀▀   square dots, with two colors to a cell
//	block       1×1 dot   ████   works in every font
//
// Octants and sextants are recent, and only show in terminals that draw them
// (see [Octant] and [Sextant]). Some fonts have no braille either, or draw it
// badly. A program can't find that out, so let the user choose. This changes
// every chart of a theme:
//
//	style.New(spec, style.WithStyles(func(_ style.Scope, st *chart.PlotStyles) {
//		st.Marker = chart.Quadrant
//	}))
//
// # Points
//
// [Canvas.Point] draws single values, as in a scatter plot. Each takes a whole
// cell, whatever the marker, and has the [Shape] of its series: ● ▲ ◆ ■ ✕ ★. So
// they can be told apart without colors too. A mark of points has a Key method,
// which puts the shape in the legend (see [Keyed]):
//
//	a.Canvas.Point(a.X(x), a.Y(y), a.Pen)
//
//	func (p *points) Key(pen chart.Pen) string { return pen.Shape.Glyph() }
//
// # Scales
//
// [Plot.X] and [Plot.Y] set the scales: [Linear], [Log], [Time] for values from
// [Unix], [Duration] for seconds, or [Categories] for names. A scale fits the
// data, unless it has a [Scale.Range]. [Scale.Include] adds values that are
// always in it, such as zero.
//
// Ticks are at round values, as many as there's room to label: 0, 250, 500, or
// 10:15, 10:30, 10:45, or Jan, Feb, Mar. [Scale.Format] writes them another way,
// for example with a unit.
//
// # Colors
//
// Series take the theme's colors in turn, in an order that keeps neighbors easy
// to tell apart, also for people who are color-blind (see [SeriesPens]). Once
// the colors run out, or if there are none, lines are dashed. Points also have
// another shape for each series, and bars another shade: █ ▒ ░ ▓. [Series.Tone]
// gives a series a color that means something, such as red for errors. For
// values rather than series, a [Ramp] goes from one color to another:
// [Sequential] and [Heat] from low to high, and [Diverging] away from a middle.
//
// # Pointing at data
//
// While the pointer is over the plot, a line goes through the nearest data of
// every series, with their values in a box beside it. [Plot.Reach] with
// [ReachNear] finds a single point instead, for scattered data. [Plot.Tip]
// replaces what's in the box, and [Plot.Pointed] returns the data, for example
// to show them elsewhere. [Plot.OnPick] runs when the user clicks on data.
// Around bars, the place they're at is lit up instead of the line.
//
// A click on a name in the legend hides its series, or shows it again. The
// other series keep their colors, and the scales fit what's left. Pointing at
// a name brings its series to the front, and fades the others.
//
// # Keys
//
// A plot with [Plot.FocusFrom] can do the same with keys (see [PlotKeyMap]):
//
//	plot.prev         left   move the crosshair to the data before (also h)
//	plot.next         right  move it to the next data (also l)
//	plot.first        home   move it to the first data
//	plot.last         end    move it to the last data
//	plot.series-up    up     bring the series before to the front (also k)
//	plot.series-down  down   bring the next series to the front (also j)
//	plot.toggle       space  hide the series at the front, or show it
//	plot.pick         enter  pick the data at the crosshair
//	plot.clear        esc    remove the crosshair, and fade no series
//
// In a plot with [Categories] on the y-axis, the data are one below the other. Up
// and down, and k and j, then go to the data before and after, and left and
// right, and h and l, through the series. That's only so while all of these are
// the default keys. If [Plot.KeyMap] or [Plot.Rebind] changes one of them, each
// does what its ID says. A keymap of the [bloom.Root] should change all four.
//
// Keys that have nothing to do are left to the program, such as up and down
// without a legend.
//
// # Styles
//
// [PlotStyles] says how a plot looks. [PlotStylesFor] makes one from a theme.
//
// [bloom.Root]: https://pkg.go.dev/bloomfx.dev/bloom#Root
package chart
