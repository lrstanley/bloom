// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package chart draws data. Its [Plot] is what charts have in common: scales,
// axes with ticks, a grid, a legend, and a crosshair that shows the values
// under the pointer. What it shows are its marks, such as lines, histories, points or bars,
// which only say which values they cover and draw themselves. A [Pie] shows the parts of
// a whole, and a [Stat] a single number that matters.
//
//	m.load = chart.NewPlot(
//		chart.NewSeries("api", chart.NewLine(api...).At(times...)),
//		chart.NewSeries("web", chart.NewLine(web...).At(times...)),
//	).X(chart.Time()).Titles("", "requests/s").FocusFrom(&m.focus)
//
// Place it in a layout like any other child. It fills the room it has.
//
// # Lines
//
// A [Line] joins values. [Line.Area] fills what's under it, and [Line.Step] draws
// it as steps. A value that isn't a number leaves a gap. Lines with a hundred
// thousand values are fine.
//
// # Histories
//
// A [History] fills what's under its values, for how something went lately. Its colors
// go from faint to the full color of the series, or along a [History.Ramp]:
//
//	cpu := chart.NewHistory().Keep(600).Ramp(chart.Heat)
//	plot := chart.NewPlot(chart.NewSeries("cpu", cpu)).
//		X(chart.Time().Last(60)).Y(chart.Linear().Range(0, 100)).Axes(chart.NoAxes)
//
// With [History.Down] it hangs from zero, so that two of them are mirrored, such as what
// a network receives and sends:
//
//	chart.NewPlot(chart.NewSeries("rx", rx), chart.NewSeries("tx", tx.Down(true))).
//		Axes(chart.AxisY | chart.ZeroLine).Highlight(true)
//
// [ZeroLine] sets the two apart. They share a scale, so their sizes can be compared.
// With [Scale.Split], each has its own instead, so that a small one can be read beside
// a large one. [History.Labels] writes the last value and the highest
// one in the corners of the plot, and [History.Last] and [History.Peak] return them for
// a title.
//
// # Between two lines
//
// [NewBetween] fills what's between two lines, in one tone where the first is above the
// other, and in another where it's below, such as the sales and the plan for them:
//
//	sales, plan := chart.NewLine(sold...), chart.NewLine(planned...)
//	chart.NewPlot(
//		chart.NewSeries("", chart.NewBetween(sales, plan).Tones(style.Success, style.Danger)),
//		chart.NewSeries("plan", plan).Tone(style.Neutral),
//		chart.NewSeries("sales", sales),
//	)
//
// # Live data
//
// [Line.Push] adds a value to the end of a line, and [Line.Keep] limits how many
// there are. A [History], [Points] and [Candles] have both too. With [Scale.Last], the plot shows only the last of the data, which
// move on to the left as more come in:
//
//	m.cpu = chart.NewLine().Keep(10_000)
//	m.plot = chart.NewPlot(chart.NewSeries("cpu", m.cpu)).
//		X(chart.Time().Last((5 * time.Minute).Seconds())).Zoom(chart.ZoomAlong)
//
//	case sampleMsg: // in Update
//		m.cpu.Push(chart.Unix(msg.at), msg.load)
//
// With [Plot.Zoom], the user can go back to the older data, which then stay where
// they are. [Plot.Live] reports whether the plot is at the end, for example to say
// so in a title.
//
// # Zooming
//
// [Plot.Zoom] lets the user zoom into the data: with the wheel, around the pointer.
// A drag moves what's in sight, and so does the wheel sideways or with shift. Once
// it's let go, the plot coasts to a stop. A double click goes back to the start. With
// [ZoomAlong], that's along the data, and the other axis fits what's in sight.
// [ZoomBoth] zooms into both axes, for points. [Plot.ZoomTo] does it from the program,
// and [Plot.OnZoom] says what the user did.
//
// Plots of the same time can zoom together: each follows the other with [Plot.ZoomWith].
//
// What the user does glides into place, and what the program does is there at once. With
// reduced motion, all of it is (see [PlotStyles]).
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
// # Candles, ranges and boxes
//
// These show more than one value at each place. [Candles] are for prices: the thick part
// goes from the first to the last one of a period, in the success tone if it went up, and
// the thin one from the lowest to the highest. [Candles.Push] goes on with live ones.
//
//	chart.NewPlot(chart.NewSeries("ACME", chart.NewCandles(days...).At(dates...))).X(chart.Time())
//
// [Ranges] go from a low to a high value, such as the error bars behind some [Points].
// [Boxes] show how values are spread, with the middle half of them as a box, and the median
// as a line across it. [QuartilesOf] finds those in the values:
//
//	before, after := chart.NewBoxes(chart.QuartilesOf(a...)), chart.NewBoxes(chart.QuartilesOf(b...))
//	chart.NewPlot(chart.NewSeries("before", before), chart.NewSeries("after", after)).
//		X(chart.Categories("orders"))
//
// Boxes are laid out as bars are: side by side, and across with [Categories] on the y-axis.
// Each of these marks has all of its values in the box beside the pointer (see [Detailed]).
//
// # Histograms
//
// A [Histogram] counts how many of a lot of values are in each of a number of bins, along a
// scale. Draw the counts as bars:
//
//	h := chart.NewHistogram(chart.Linear().Range(0, 100), 20, ages...)
//	chart.NewPlot(chart.NewSeries("people", chart.NewBars(h.Counts()...).At(h.Centers()...))).X(h.Scale())
//
// More values can come in with [Histogram.Add]. [Histogram.Smooth] evens out the noise, and
// [Histogram.Quantile] returns a percentile. To see how the values are spread changes over
// time, give the counts of each moment to a [bloomfx.dev/petals/chart/ridge.Model].
//
// # Sparklines
//
// A [Sparkline] is a chart of its own, without a plot. It's one row high, for a cell of
// a table, a status bar, or beside a number. It takes no keys:
//
//	▅▆▇█▇▅▃▂▁▂▃▅▆ 63% ▲ 94% ▼ 12%
//
//	m.cpu = chart.NewSparkline().Keep(60).Y(chart.Linear().Range(0, 100)).
//		Thresholds(70, 90).Labels(chart.SparkLast)
//
//	m.cpu.Push(msg.load) // in Update
//
// [Sparkline.Look] draws it as blocks, a line or an area. [SparkHorizon] folds high values
// over themselves in stronger colors, so that one row shows as much as several do, and
// those below zero hang from the top in another color. [SparkWins] only says which side
// of zero each is on. [Sparkline.Thresholds] colors
// each cell by its value, and [Sparkline.Extremes] the highest and the lowest one. In a
// table, keep one for each row, and return it from the column's Render. [Spark] is one
// for text, such as a sentence.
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
//	box         1×1 dot   ╭─╯    lines of box drawing, with the rest as block
//	ascii       2×4 dots  _.-'"  only ASCII, also for the axes, bars and points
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
// [Points] are a mark of single values that aren't joined, as in a scatter plot.
// They suit [ReachNear], and often a [Log] scale:
//
//	chart.NewPlot(chart.NewSeries("requests", chart.NewPoints(durations...).At(sizes...))).
//		X(chart.Log()).Y(chart.Log()).Reach(chart.ReachNear).Zoom(chart.ZoomBoth)
//
// [Points.Color] gives each a color of its own, and [Points.Dots] draws them as
// small as the marker allows, for thousands of them.
//
// Otherwise they're drawn with [Canvas.Point]. Each takes a whole cell, whatever the
// marker, and has the [Shape] of its series: ● ▲ ◆ ■ ✕ ★. So they can be told apart
// without colors too. A mark of yours can do the same. Its Key method puts the shape
// in the legend (see [Keyed]):
//
//	a.Canvas.Point(a.X(x), a.Y(y), a.Pen)
//
//	func (p *points) Key(pen chart.Pen) string { return pen.Shape.Glyph() }
//
// # Pies
//
// A [Pie] shows what something is made of, with a legend that has the value and the
// percent of each part:
//
//	m.costs = chart.NewPie(
//		chart.Slice{Label: "compute", Value: 6720},
//		chart.Slice{Label: "storage", Value: 4320},
//	).Format(dollars).FocusFrom(&m.focus)
//
// It's a [Donut] with the total in the middle, a [Disc], or a [Strip] of one row (see
// [Pie.Look]). One with too little room for a circle is a strip. Every slice that isn't
// zero shows, however small it is.
//
// The slice under the pointer, or whose name is, sticks out, and shows in the middle.
// [Pie.OnSelect] lets the user select one, for example to filter by it:
//
//	m.costs.OnSelect(func(s chart.Share) tea.Cmd {
//		m.filter(s.Label, s.Index >= 0) // the index is -1 once nothing is selected
//		return nil
//	})
//
// [Pie.Set] replaces the slices, and with [Pie.To], they glide to their new sizes.
// [Slice.Tone] gives one a color that means something. Many slices are hard to compare,
// so put the small ones together. To compare sizes rather than shares, use [Bars].
//
// # Stats
//
// A [Stat] is a number that matters, with how much it changed, a trend and its period:
//
//	╭─ Latency p95 ────╮
//	│ 142ms ▲ 18%      │
//	│ ▂▄▄▆▆▆▆████▆▆ 7d │
//	╰──────────────────╯
//
//	m.latency = chart.NewStat("Latency p95", 0.142).Format(chart.Duration().Text).
//		Compare(0.120, "vs last week").Goal(chart.LessIsBetter).
//		Trend(chart.NewSparkline(week...)).Period("7d")
//
// The change is in the success or the danger tone, by [Stat.Goal]. The trend is a
// [Sparkline], with options of its own. [Stat.Look] draws the value in large digits, or
// all of it on one row, for a status bar. [Stat.Frame] is an outline, a fill, or nothing.
//
// A [StatGrid] puts tiles in as many columns as fit. A large one takes the room of four:
//
//	m.tiles = chart.NewStatGrid(uptime.Look(chart.StatLarge), requests, errors, latency, signups)
//
// [Stat.Set] changes the value. With [Stat.To], the digits that change roll over. For
// that, pass every message to [StatGrid.Update], or to [Stat.Update] without a grid.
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
// a name brings its series to the front, and fades the others. With [Plot.Highlight],
// so does pointing at what the series draws.
//
// [Plot.OnHover] and [Plot.OnClick] are for the parts of the plot: an axis, with the
// value there, a line or a bar, with its nearest datum, or a name in the legend.
//
// # Notes
//
// [Plot.Notes] marks what the data should be read against: a limit, a target, when a
// version went out, or how long something was down.
//
//	plot.Notes(
//		chart.RuleY(0.2).Label("SLO").Tone(style.Warning),
//		chart.RuleX(chart.Unix(deployed)).Label("v2.3"),
//		chart.SpanX(chart.Unix(down), chart.Unix(up)).Label("outage").Tone(style.Danger),
//	)
//
// They don't change the scales. [Scale.Include] makes room for one.
//
// # A crosshair for several plots
//
// Plots of the same time can share a [Crosshair]. Pointing at one of them then shows the
// values of that moment in all of them:
//
//	cpu.CrosshairFrom(&m.cross)
//	memory.CrosshairFrom(&m.cross)
//
// [Crosshair.At] returns where it is, for what isn't a plot, and [Crosshair.Set] moves it.
// Together with [Plot.ZoomWith], they act as one.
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
// With [Plot.Zoom], it also has these. The keys that move the crosshair bring data
// into sight that aren't.
//
//	plot.zoom-in      +            zoom in around the crosshair (also =)
//	plot.zoom-out     -            zoom out (also _)
//	plot.back         shift+left   go back to data before (also H)
//	plot.forward      shift+right  go on to later data (also L)
//	plot.reset-zoom   0            go back to the start
//
// In a plot with [Categories] on the y-axis, the data are one below the other. Up
// and down, and k and j, then go to the data before and after, and left and
// right, and h and l, through the series. That's only so while all of these are
// the default keys. If [Plot.KeyMap] or [Plot.Rebind] changes one of them, each
// does what its ID says. A keymap of the [bloom.Root] should change all four.
//
// The crosshair that the keys moved, and the series they brought to the front, show
// only while the plot has the focus. Both are there again when it comes back.
//
// Keys that have nothing to do are left to the program, such as up and down
// without a legend.
//
// A pie with [Pie.FocusFrom] has these (see [PieKeyMap]):
//
//	pie.prev    left   go to the slice before (also up, h and k)
//	pie.next    right  go to the next slice (also down, l and j)
//	pie.first   home   go to the first slice
//	pie.last    end    go to the last slice
//	pie.select  enter  select the slice, or let go of it (also space)
//	pie.clear   esc    go back to the total, with nothing selected
//
// # Styles
//
// [PlotStyles] says how a plot looks. [PlotStylesFor] makes one from a theme.
// [SparklineStyles] and [SparklineStylesFor] do the same for a sparkline, [PieStyles]
// and [PieStylesFor] for a pie, and [StatStyles] and [StatStylesFor] for a stat.
//
// [bloom.Root]: https://pkg.go.dev/bloomfx.dev/bloom#Root
package chart
