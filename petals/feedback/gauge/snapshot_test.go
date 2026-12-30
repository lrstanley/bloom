// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true. Bars and braille look like spinners to
// snapshot, which must not replace them.

func usage() []Meter {
	return []Meter{{Label: "disk", Value: 0.72}, {Label: "memory", Value: 0.41}, {Label: "swap", Value: 0.93}}
}

// gauges draws every gauge in its looks.
func gauges() map[string]bloom.Child {
	parts := []Part{
		{Label: "used", Value: 9.4e9},
		{Label: "cached", Value: 4.1e9},
		{Label: "tiny", Value: 1e6},
		{Label: "broken", Value: 1e9, Tone: style.Danger},
	}
	looks := func(each func(*Meters) *Meters) bloom.Child {
		var row []bloom.Child
		for _, b := range []feedback.Bar{feedback.BlockBar, feedback.LineBar, feedback.SegmentBar} {
			row = append(row, bloom.Fill(each(NewMeters(usage()...).Bar(b).Thresholds(0.7, 0.9))),
				bloom.Fill(each(NewMeters(usage()...).Bar(b).Tone(style.Success, style.Warning, style.Danger))))
		}
		return bloom.Grid(2, row...).Gap(2, 1)
	}
	split := func() *Split { return NewSplit(parts...).Total(20e9).Rest("free").Format(Amount(feedback.Bytes)) }
	return map[string]bloom.Child{
		"meters":  looks(func(m *Meters) *Meters { return m }),
		"upright": looks(func(m *Meters) *Meters { return m.Vertical(true).Length(5) }),
		"split":   bloom.Column(split(), bloom.Fixed(1, nil), split().Legend(LegendList)),
		"arc": bloom.Column(
			bloom.Row(NewArc("cpu").Width(16).Set(0.72), NewArc("temp").Width(16).Set(0.8).Sweep(270).Thresholds(0.7, 0.9)).Gap(2),
			bloom.Row(NewArc("cpu").Width(16).Set(0.42).Marker(chart.Quadrant),
				NewArc("heat").Width(16).Set(0.9).Tone(style.Success, style.Warning, style.Danger)).Gap(2),
		),
	}
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for name := range gauges() {
			for size, w := range map[string]int{"wide": 64, "narrow": 26} {
				t.Run(name+"/"+depth+"-"+size, func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, tm.render(w, 22, gauges()[name]), snapshot.WithSpinners(true))
				})
			}
		}
	}
}
