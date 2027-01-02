// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// BenchmarkPlot measures drawing a plot of three series with more and more
// values. The ones called still draw the same frame again, and the others
// a crosshair that moves.
func BenchmarkPlot(b *testing.B) {
	for _, n := range []int{100, 10_000, 100_000} {
		api, web, old := wave(n, 940, 0), wave(n, 410, 2), wave(n, 700, 4)
		p := NewPlot(NewSeries("api", api), NewSeries("web", web), NewSeries("old", old))
		r := bloom.New()
		b.Run("still/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 30, p)
			}
		})
		b.Run("move/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				p.aim = aim{by: aimPointer, cell: [2]int{10 + i%100, 5}}
				r.Render(120, 30, p)
				i++
			}
		})
	}
}

// BenchmarkLine measures drawing three lines of the petal's own, and zooming in on
// a part of them.
func BenchmarkLine(b *testing.B) {
	for _, n := range []int{100, 10_000, 100_000} {
		p := NewPlot(NewSeries("api", NewLine(wave(n, 940, 0).ys...).Area(true)),
			NewSeries("web", NewLine(wave(n, 410, 2).ys...)), NewSeries("old", NewLine(wave(n, 700, 4).ys...).Step(true)))
		r := bloom.New()
		draw := func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 30, p)
			}
		}
		b.Run("all/"+strconv.Itoa(n), draw)
		p.ZoomTo(float64(n)*0.5, float64(n)*0.5+60)
		b.Run("zoomed/"+strconv.Itoa(n), draw)
	}
}

// BenchmarkHistory measures drawing a mirrored history that moves on with each frame.
func BenchmarkHistory(b *testing.B) {
	for _, n := range []int{100, 10_000, 100_000} {
		rx, tx := NewHistory(wave(n, 940, 0).ys...).Keep(n), NewHistory(wave(n, 410, 2).ys...).Keep(n).Down(true)
		p := NewPlot(NewSeries("rx", rx.Ramp(Heat)), NewSeries("tx", tx.Ramp(Heat)))
		r := bloom.New()
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := n; b.Loop(); i++ {
				rx.Push(float64(i), 500)
				tx.Push(float64(i), 200)
				r.Render(120, 30, p)
			}
		})
	}
}

// BenchmarkPointsColor measures points that each have a color of their own.
func BenchmarkPointsColor(b *testing.B) {
	for _, colors := range []int{1, 2, 10_000} {
		p := NewPlot(NewSeries("", NewPoints(wave(100_000, 940, 0).ys...).Dots(true).Color(func(i int, _ float64) color.Color {
			i %= colors
			return color.RGBA{uint8(i), uint8(i >> 8), 0, 255} //nolint:gosec // the low bits
		})))
		r := bloom.New()
		b.Run(strconv.Itoa(colors), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 30, p)
			}
		})
	}
}

// BenchmarkPush measures a line that new values push on.
func BenchmarkPush(b *testing.B) {
	l := NewLine().Keep(10_000)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		l.Push(float64(i), 1)
	}
}

// BenchmarkBars measures drawing bars side by side and stacked.
func BenchmarkBars(b *testing.B) {
	for _, stacked := range []bool{false, true} {
		p := NewPlot(NewSeries("a", NewBars(wave(40, 940, 0).ys...)), NewSeries("b", NewBars(wave(40, 410, 2).ys...))).
			Stacked(stacked).Values(true)
		r := bloom.New()
		b.Run("stacked="+strconv.FormatBool(stacked), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 30, p)
			}
		})
	}
}

// BenchmarkCandles measures drawing candles that move on with each frame, and what's between
// two lines.
func BenchmarkCandles(b *testing.B) {
	for _, n := range []int{100, 100_000} {
		c, r := NewCandles(market(n)...).Keep(n), bloom.New()
		p := NewPlot(NewSeries("", c))
		b.Run("push/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := n; b.Loop(); i++ {
				c.Push(float64(i), Candle{100, 104, 98, 102})
				r.Render(120, 30, p)
			}
		})
		between := NewPlot(NewSeries("", NewBetween(NewLine(wave(n, 940, 0).ys...), NewLine(wave(n, 410, 2).ys...))))
		b.Run("between/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 30, between)
			}
		})
	}
}

// BenchmarkSparkline measures drawing sparklines that move on with each frame, one in
// each row of a table.
func BenchmarkSparkline(b *testing.B) {
	for _, look := range SparklineLooks() {
		for _, n := range []int{60, 10_000} {
			rows, sparks := make([]bloom.Child, 40), make([]*Sparkline, 40)
			for i := range rows {
				sparks[i] = NewSparkline(wave(n, 100, float64(i)).ys...).Look(look).Keep(n).Thresholds(55, 70).Labels(SparkLast)
				rows[i] = bloom.Fixed(1, bloom.Row(bloom.Fixed(24, sparks[i])))
			}
			page, r := bloom.Column(rows...), bloom.New()
			b.Run(look.String()+"/"+strconv.Itoa(n), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					for _, s := range sparks {
						s.Push(float64(i % 100))
					}
					r.Render(30, 40, page)
				}
			})
		}
	}
}

// BenchmarkPie measures drawing a donut again, and one whose slices change their size.
func BenchmarkPie(b *testing.B) {
	of := []Slice{{Label: "compute", Value: 6720}, {Label: "storage", Value: 4320}, {Label: "network", Value: 2880}, {Label: "other", Value: 2080}}
	for _, look := range PieLooks() {
		p, r := NewPie(of...).Look(look), bloom.New()
		b.Run(look.String(), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 30, p)
			}
		})
	}
	p, r := NewPie(of...), bloom.New()
	b.Run("moving", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			of[0].Value = float64(1000 + i%1000)
			r.Render(120, 30, p.Set(of...))
			i++
		}
	})
}

// BenchmarkStatGrid measures drawing the tiles of a dashboard again, and with new values.
func BenchmarkStatGrid(b *testing.B) {
	all := tiles()
	g, r := NewStatGrid(all...), bloom.New()
	b.Run("still", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			r.Render(120, 30, g)
		}
	})
	b.Run("measured", func(b *testing.B) {
		b.ReportAllocs()
		page := bloom.Column(g, bloom.Fill(nil))
		for b.Loop() {
			r.Render(120, 30, page)
		}
	})
	b.Run("live", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			for _, s := range all {
				s.Set(float64(100 + i%100))
			}
			r.Render(120, 30, g)
		}
	})
}
