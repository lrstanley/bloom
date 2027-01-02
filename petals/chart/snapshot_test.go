// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true. Braille looks like a spinner to
// snapshot, which must not replace it.

func lines() []Series {
	api, web, old := wave(60, 940, 0), wave(60, 410, 2), wave(60, 700, 4)
	api.area = true
	return []Series{NewSeries("api", api), NewSeries("web", web), NewSeries("last week", old)}
}

func TestPlotSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for size, box := range map[string]bloom.Size{"wide": {W: 72, H: 16}, "narrow": {W: 30, H: 10}, "tiny": {W: 12, H: 4}} {
			t.Run(depth+"-"+size, func(t *testing.T) {
				t.Parallel()
				p := NewPlot(lines()...).Titles("minutes", "requests/s")
				p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 20}}
				snapshot.RequireEqual(t, tm.render(box.W, box.H, p), snapshot.WithSpinners(true))
			})
		}
	}
}

func TestPointSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		t.Run(depth, func(t *testing.T) {
			t.Parallel()
			p := NewPlot(NewSeries("a", cloud(9, 2, 3)), NewSeries("b", cloud(9, 6, 4)),
				NewSeries("c", cloud(9, 4, 7)).Tone(style.Danger), NewSeries("line", wave(9, 8, 1))).Reach(ReachNear)
			p.focused, p.aim = true, aim{by: aimKeys, at: hit{series: 1, index: 4}}
			snapshot.RequireEqual(t, tm.render(60, 14, p), snapshot.WithSpinners(true))
		})
	}
}

func TestMarkerSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for _, marker := range Markers() {
			t.Run(depth+"-"+marker.String(), func(t *testing.T) {
				t.Parallel()
				left := NewPlot(lines()...).Marker(marker).Legend(LegendBottom)
				left.focused, left.front = true, 1
				right := NewPlot(NewSeries("", bars{8, 5, -3, 2})).Marker(marker).
					Axes(AxisX | AxisY | GridX | GridY)
				snapshot.RequireEqual(t, tm.render(80, 12, bloom.Row(bloom.Fill(left), bloom.Fill(right)).Gap(2)),
					snapshot.WithSpinners(true))
			})
		}
	}
}

func TestBarSnapshots(t *testing.T) {
	t.Parallel()
	days := Categories("Mon", "Tue", "Wed", "Thu", "Fri")
	services := Categories("api", "billing", "search")
	week := func() *Plot {
		return NewPlot(NewSeries("requests", NewBars(420, 610, 910, 560, 340)), NewSeries("errors", NewBars(80, 160, 310, 120, 3)))
	}
	health := func() *Plot {
		return NewPlot(NewSeries("ok", NewBars(420, 300, 520)).Tone(style.Success),
			NewSeries("slow", NewBars(80, 160, 40)).Tone(style.Warning), NewSeries("failed", NewBars(30, 90, 20)).Tone(style.Danger))
	}
	for depth, tm := range terminals() {
		for name, p := range map[string]*Plot{
			"grouped":          week().X(days).Values(true),
			"stacked":          week().X(days).Stacked(true),
			"thin":             week().X(days).BarSize(1, 1).Legend(LegendRight),
			"sideways-grouped": health().Y(services).Values(true),
			"sideways-stacked": health().Y(services).Stacked(true).Values(true).Legend(LegendBottom),
			"below-zero":       NewPlot(NewSeries("in", NewBars(5, 3, 2.5, 6)), NewSeries("out", NewBars(-2, -1, -4, -3))).Stacked(true),
		} {
			t.Run(depth+"-"+name, func(t *testing.T) {
				t.Parallel()
				p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 1, y: 1}}
				snapshot.RequireEqual(t, tm.render(60, 14, p), snapshot.WithSpinners(true))
			})
		}
	}
}

func TestLineSnapshots(t *testing.T) {
	t.Parallel()
	latency := func() *Plot {
		return NewPlot(NewSeries("p99", NewLine(wave(90, 340, 0).ys...)), NewSeries("p50", NewLine(wave(90, 120, 2).ys...))).
			Titles("", "ms").Zoom(ZoomAlong)
	}
	for depth, tm := range terminals() {
		for name, p := range map[string]*Plot{
			"lines":  latency(),
			"zoomed": latency().ZoomTo(20, 44),
			"last":   latency().X(Linear().Last(120)),
			"steps": NewPlot(NewSeries("pool", NewLine(2, 2, 5, 9, 9, 6, 3, 2).Step(true).Area(true)),
				NewSeries("limit", NewLine(8, 8, 8, 8, 8, 8, 8, 8)).Tone(style.Danger)),
			"log": NewPlot(NewSeries("slow", NewPoints(0.05, 2, 0.4, 9, 0.12, 0.7, 0.03).At(3, 1, 7, 5, 2, 9, 6)),
				NewSeries("all", NewPoints(wave(80, 1, 0).ys...).At(wave(80, 10, 2).ys...).Dots(true))).Y(Log()).Reach(ReachNear),
		} {
			t.Run(depth+"-"+name, func(t *testing.T) {
				t.Parallel()
				p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 30}}
				snapshot.RequireEqual(t, tm.render(64, 14, p), snapshot.WithSpinners(true))
			})
		}
	}
}

func TestRangeSnapshots(t *testing.T) {
	t.Parallel()
	rs, mid := make([]Range, 12), make([]float64, 12)
	for i := range rs {
		mid[i] = 50 + 20*math.Sin(float64(i)/2)
		rs[i] = Range{mid[i] - 6 - float64(i%5)*2, mid[i] + 5 + float64(i%4)*4}
	}
	routes := Categories("orders", "search", "login")
	before := []Quartiles{{20, 60, 95, 140, 320}, {70, 130, 160, 190, 380}, {10, 40, 62, 75, 130}}
	after := []Quartiles{{10, 50, 70, 90, 140}, {40, 90, 110, 140, 220}, {12, 41, 60, 76, 120}}
	for depth, tm := range terminals() {
		sales, plan := NewLine(wave(60, 90, 0).ys...), NewLine(wave(60, 60, 0.6).ys...)
		for name, p := range map[string]*Plot{
			"candles": NewPlot(NewSeries("ACME", NewCandles(market(56)...))),
			"ranges": NewPlot(NewSeries("", NewRanges(rs...)).Tone(style.Neutral), NewSeries("mean", NewPoints(mid...)),
				NewSeries("", NewRanges(rs[6:]...).Thick(true)).Tone(style.Info)),
			"boxes":          NewPlot(NewSeries("before", NewBoxes(before...)), NewSeries("after", NewBoxes(after...))).X(routes),
			"boxes-sideways": NewPlot(NewSeries("", NewBoxes(before...))).Y(routes),
			"between": NewPlot(NewSeries("", NewBetween(sales, plan).Tones(style.Success, style.Danger)),
				NewSeries("plan", plan).Tone(style.Neutral), NewSeries("sales", sales)),
		} {
			t.Run(depth+"-"+name, func(t *testing.T) {
				t.Parallel()
				p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 1, y: 1}}
				snapshot.RequireEqual(t, tm.render(60, 14, p), snapshot.WithSpinners(true))
			})
		}
	}
}

func TestNoteSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for name, p := range map[string]*Plot{
			"lines": NewPlot(NewSeries("p95", NewLine(wave(80, 260, 0).ys...))).Titles("", "ms").Notes(
				SpanY(60, 120).Label("normal").Tone(style.Success),
				SpanX(41, 52).Label("outage").Tone(style.Danger),
				RuleY(200).Label("SLO 200ms").Tone(style.Warning),
				RuleX(20).Label("v2.3").Tone(style.Info),
				RuleX(54).Label("rolled back").Tone(style.Info),
			),
			"bars": NewPlot(NewSeries("used", NewBars(420, 610, 910, 560, 340))).
				Notes(RuleY(500).Label("quota").Tone(style.Danger), SpanY(0, 200)),
			"ascii": NewPlot(NewSeries("p95", NewLine(wave(80, 260, 0).ys...))).Marker(ASCII).
				Notes(SpanX(41, 52).Label("outage").Tone(style.Danger), RuleY(200).Label("SLO 200ms").Tone(style.Warning)),
		} {
			t.Run(depth+"-"+name, func(t *testing.T) {
				t.Parallel()
				p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 20}}
				if name == "bars" {
					p.aim.at.x = 1
				}
				snapshot.RequireEqual(t, tm.render(64, 14, p), snapshot.WithSpinners(true))
			})
		}
	}
}

func TestHistorySnapshots(t *testing.T) {
	t.Parallel()
	load := func(size, phase float64) *History { return NewHistory(wave(90, size, phase).ys...) }
	for depth, tm := range terminals() {
		for name, plot := range map[string]func() *Plot{
			"single": func() *Plot { return NewPlot(NewSeries("cpu", load(96, 0))).Y(Linear().Range(0, 100)) },
			"solid":  func() *Plot { return NewPlot(NewSeries("cpu", load(96, 0).Solid(true))).Y(Linear().Range(0, 100)) },
			"ramp": func() *Plot {
				return NewPlot(NewSeries("cpu", load(96, 0).Ramp(Heat).Labels(true))).Y(Linear().Range(0, 100)).Axes(NoAxes)
			},
			"mirrored": func() *Plot { return mirrored(load(112, 0), load(48, 2)).Titles("", "MB/s") },
			"split": func() *Plot {
				return mirrored(load(112, 0), load(9, 2)).Y(Linear().Split(true)).Axes(AxisX | AxisY | ZeroLine)
			},
			"half-block": func() *Plot {
				return mirrored(load(112, 0).Ramp(Heat).Labels(true), load(98, 2).Ramp(Heat).Labels(true)).Axes(NoAxes).Marker(HalfBlock)
			},
		} {
			for size, box := range map[string]bloom.Size{"wide": {W: 64, H: 14}, "small": {W: 24, H: 5}} {
				t.Run(depth+"-"+name+"-"+size, func(t *testing.T) {
					t.Parallel()
					p := plot()
					p.focused, p.aim = true, aim{by: aimKeys, at: hit{x: 30}}
					snapshot.RequireEqual(t, tm.render(box.W, box.H, p), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestSparklineSnapshots(t *testing.T) {
	t.Parallel()
	load := func() *Sparkline { return NewSparkline(wave(48, 96, 0).ys...).Y(percents()).Labels(SparkLast) }
	sparks := func(look SparklineLook) bloom.Child {
		return bloom.Column(
			load().Look(look),
			load().Look(look).Extremes(true).Labels(SparkLast|SparkHigh|SparkLow),
			load().Look(look).Thresholds(55, 80).Labels(SparkLast|SparkHigh|SparkLow),
			bloom.Fixed(1, nil),
			load().Look(look).Height(3).Tone(style.Info),
			bloom.Fixed(1, nil),
			load().Look(look).Height(2).Thresholds(55, 80),
			bloom.Fixed(1, nil),
			load().Look(look).Marker(Quadrant).Extremes(true).Height(2),
		)
	}
	for depth, tm := range terminals() {
		for _, look := range SparklineLooks() {
			for size, w := range map[string]int{"wide": 64, "narrow": 24, "tiny": 8} {
				t.Run(depth+"-"+look.String()+"-"+size, func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, tm.render(w, 13, sparks(look)), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestSignedSparklineSnapshots(t *testing.T) {
	t.Parallel()
	change := wave(48, 200, 0).ys
	for i := range change {
		change[i] -= 80
	}
	rows := func(look SparklineLook, marker Marker) bloom.Child {
		of := func() *Sparkline { return NewSparkline(change...).Look(look).Marker(marker).Labels(SparkLast) }
		return bloom.Column(of(), of().Tone(style.Success), bloom.Fixed(1, nil), of().Height(3))
	}
	for depth, tm := range terminals() {
		for _, look := range []SparklineLook{SparkHorizon, SparkWins} {
			for _, marker := range []Marker{Braille, ASCII} {
				t.Run(depth+"-"+look.String()+"-"+marker.String(), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, tm.render(54, 6, rows(look, marker)), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestPieSnapshots(t *testing.T) {
	t.Parallel()
	costs := func() []Slice {
		return []Slice{
			{Label: "compute", Value: 6720},
			{Label: "storage", Value: 4320},
			{Label: "network", Value: 2880},
			{Label: "databases", Value: 1640},
			{Label: "other", Value: 440},
		}
	}
	still := func(p *Pie, lit, selected int) *Pie {
		p.focused, p.cur, p.onSelect = true, lit, func(Share) tea.Cmd { return nil }
		return p.Select(selected)
	}
	for depth, tm := range terminals() {
		for _, look := range PieLooks() {
			for size, box := range map[string]bloom.Size{"wide": {W: 60, H: 14}, "narrow": {W: 26, H: 14}, "tiny": {W: 12, H: 3}} {
				t.Run(depth+"-"+look.String()+"-"+size, func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, tm.render(box.W, box.H, still(NewPie(costs()...).Look(look), 1, -1)), snapshot.WithSpinners(true))
				})
			}
			t.Run(depth+"-"+look.String()+"-selected", func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, tm.render(60, 14, still(NewPie(costs()...).Look(look), 3, 1)), snapshot.WithSpinners(true))
			})
		}
		for _, marker := range Markers() {
			t.Run(depth+"-"+marker.String(), func(t *testing.T) {
				t.Parallel()
				health := []Slice{
					{Label: "ok", Value: 60, Tone: style.Success},
					{Label: "slow", Value: 25, Tone: style.Warning},
					{Label: "failed", Value: 15, Tone: style.Danger},
				}
				left := NewPie(costs()...).Marker(marker).Legend(LegendBottom)
				right := still(NewPie(health...).Look(Disc).Marker(marker).Legend(NoLegend), 2, -1)
				snapshot.RequireEqual(t, tm.render(70, 14, bloom.Row(bloom.Fill(left), bloom.Fill(right)).Gap(2)),
					snapshot.WithSpinners(true))
			})
		}
	}
}

func TestStatSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for _, frame := range StatFrames() {
			t.Run(depth+"-"+frame.String(), func(t *testing.T) {
				t.Parallel()
				all := append(tiles(), latency().Tone(style.Danger))
				for _, s := range all {
					s.Frame(frame)
				}
				g := NewStatGrid(all...)
				if frame != StatOutlined {
					g.Gap(2, 1)
				}
				snapshot.RequireEqual(t, tm.render(84, 15, bloom.Column(g, latency().Look(StatInline))), snapshot.WithSpinners(true))
			})
		}
		for size, box := range map[string]bloom.Size{"narrow": {W: 40, H: 17}, "low": {W: 84, H: 2}} {
			t.Run(depth+"-"+size, func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, tm.render(box.W, box.H, NewStatGrid(tiles()...)), snapshot.WithSpinners(true))
			})
		}
	}
}
