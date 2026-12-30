// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package gauge shows how full things are: a disk, a quota, or the cores of
// a CPU. Its petals are:
//
//   - [Meters] are bars with labels and values, in rows or standing side by side.
//   - [Split] is one bar that shows what something is made of, with a legend.
//   - [Arc] is a dial with the value in it.
//
// To show how much of some work is done, with its rate and the time left, use
// a [feedback.Progress] instead. To compare values on an axis, use the bars of
// a [chart.Plot].
//
// # Meters
//
// The labels and the values of [Meters] are in columns, so that the bars line up:
//
//	disk ███████████░░░░  72%
//	mem  ██████░░░░░░░░░  41%
//	swap █████████████▉░  93%
//
//	m.usage = gauge.NewMeters(
//		gauge.Meter{Label: "disk", Value: 0.72},
//		gauge.Meter{Label: "mem", Value: 0.41},
//		gauge.Meter{Label: "swap", Value: 0.93},
//	).Thresholds(0.7, 0.9)
//
// Values are fractions, unless [Meter.Max] says what a full meter is. Give the
// meters all of their values again each time they're measured:
//
//	return m, m.usage.To(measure()...) // springs there, and Set jumps
//
//	// in Update, for every message:
//	if cmd, ok := m.usage.Update(msg); ok {
//		return m, cmd
//	}
//
// [Meters.Vertical] stands them side by side, which suits many meters with short
// labels. They fill the height they're given:
//
//	         ▂▂ ██
//	      ▅▅ ██ ██
//	▄▄ ██ ██ ██ ██
//	██ ██ ██ ██ ██
//	c0 c1 c2 c3 c4
//
// [Meters.Bar] draws the bars with [feedback.LineBar], [feedback.SegmentBar] or
// glyphs of the program's own, and [Meters.Tone] with a gradient from cool to hot.
//
// # Thresholds
//
// [Meters.Thresholds] and [Arc.Thresholds] color a gauge by how full it is: in
// the success tone at first, then in the warning tone, then in the danger tone.
// A [Meter] can have thresholds of its own. If the second one is lower than the
// first, less is worse, such as for a battery.
//
// The value has the color too. Where there are no colors, it's followed by "!"
// or "!!" instead.
//
// # A split bar
//
// A [Split] stacks parts in one bar. With a [Split.Total], what they leave of it
// is the track, which [Split.Rest] names:
//
//	██████████████████▒▒▒▒▒▒▒▒░░░░░░░░░░░░
//	█ used 9.4 GB  ▒ cached 4.1 GB  ░ free 6.5 GB
//
//	gauge.NewSplit(
//		gauge.Part{Label: "used", Value: 9.4e9},
//		gauge.Part{Label: "cached", Value: 4.1e9},
//	).Total(20e9).Rest("free").Format(gauge.Amount(feedback.Bytes))
//
// The parts take the theme's colors in turn, or have a [Part.Tone]. Without
// colors, each has another shade. [Split.Legend] puts the names in a list, or
// leaves them out.
//
// # An arc
//
// An [Arc] is a half circle, or more of one with [Arc.Sweep]:
//
//	 ⢀⣠⣴⣶⣶⣶⣦⣄⡀
//	⣰⣿⠟⠉   ⠉⠙⢦
//	⣿⡏  72%  ⢸
//	    cpu
//
//	gauge.NewArc("cpu").Width(18).Set(0.72)
//
// It's as large as fits in its room and in [Arc.Width]. It's drawn in braille.
// [Arc.Marker] changes that for fonts without it.
//
// # Values
//
// Every gauge has a Format for its values: [Percent], which is the default,
// [Amount] or [AmountOf] with a unit such as [feedback.Bytes], or a function of
// the program's own. Values that aren't shown are in a tooltip, if the program
// has those on (see [bloom.WithTooltips]).
//
// # Motion
//
// A gauge springs to each value given to its To method. With motion reduced or
// off, it jumps. One whose values never move needs no messages, and can be made
// in View.
//
// # Keys
//
// Gauges have nothing to press, so they have no keymap, and take no focus.
//
// # Styles
//
// [MetersStyles], [SplitStyles] and [ArcStyles] say how each looks.
// [MetersStylesFor], [SplitStylesFor] and [ArcStylesFor] make them from a theme.
//
// [bloom.WithTooltips]: https://pkg.go.dev/bloomfx.dev/bloom#WithTooltips
// [chart.Plot]: https://pkg.go.dev/bloomfx.dev/petals/chart#Plot
// [feedback.Progress]: https://pkg.go.dev/bloomfx.dev/petals/feedback#Progress
// [feedback.LineBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
// [feedback.SegmentBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
// [feedback.Bytes]: https://pkg.go.dev/bloomfx.dev/petals/feedback#Bytes
package gauge
