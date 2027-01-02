// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// unit writes numbers with a heart.
func unit(heart string) func(float64) string {
	return func(v float64) string { return pieNumber(v) + heart }
}

// still returns a clock that stands still.
func still() func() time.Time {
	now := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	return func() time.Time { return now }
}

func TestWidthPlot(t *testing.T) {
	t.Parallel()
	plots := map[string]func(heart string) *Plot{
		"lines": func(heart string) *Plot {
			return NewPlot(
				NewSeries(heart+" first "+heart, NewLine(0, 10, 20, 30, 40)),
				NewSeries("second", NewLine(5, 5, 50, 5, 5)),
			).Titles("time "+heart+heart, heart+" requests").
				X(Linear().Format(unit(heart))).Y(Linear().Format(unit(heart)))
		},
		"bars": func(heart string) *Plot {
			return NewPlot(NewSeries("a", NewBars(10, 30, 20))).Values(true).
				X(Categories(heart+"one", "two"+heart, "three")).Y(Linear().Format(unit(heart)))
		},
		"sideways": func(heart string) *Plot {
			return NewPlot(NewSeries("a", NewBars(10, 30, 20))).Values(true).
				Y(Categories(heart+" a long name "+heart, "two"+heart, "three")).X(Linear().Format(unit(heart)))
		},
		"near": func(heart string) *Plot {
			return NewPlot(NewSeries(heart+" points", NewPoints(1, 5, 3))).Reach(ReachNear).
				Titles(heart, "y").Y(Linear().Format(unit(heart)))
		},
		"history": func(heart string) *Plot {
			return NewPlot(NewSeries(heart, NewHistory(1, 5, 30, 8, 7).Labels(true))).Y(Linear().Format(unit(heart)))
		},
		"notes": func(heart string) *Plot {
			return NewPlot(NewSeries("a", NewLine(0, 10, 20, 30, 40))).Notes(
				RuleX(1).Label(heart+" deployed "+heart), RuleY(30).Label("the limit "+heart+heart),
				SpanX(2, 3).Label(heart+" a label too long for most plots "+heart),
			)
		},
		"candles": func(heart string) *Plot {
			return NewPlot(NewSeries(heart+" price", NewCandles(Candle{Open: 1, High: 4, Low: 1, Close: 3}, Candle{Open: 3, High: 5, Low: 1, Close: 2}))).
				Y(Linear().Format(unit(heart)))
		},
		"empty": func(heart string) *Plot { return NewPlot().EmptyText("no " + heart + " data " + heart) },
	}
	for name, plot := range plots {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, legend := range []Legend{LegendTop, LegendRight} {
				for _, size := range [][2]int{{60, 16}, {30, 12}, {22, 9}} {
					widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := plot(heart).Legend(legend)
						m.now = still()
						m.Focus()
						m.StylesFunc(func(sc style.Scope) PlotStyles {
							st := PlotStylesFor(sc, Braille)
							st.Point = heart
							return st
						})
						return func() bloom.Child { return m }, func(tea.Msg) tea.Cmd {
							m.HandleKey(tea.KeyPressMsg{Code: tea.KeyHome}) // which shows the box with the values
							return nil
						}
					})
				}
			}
		})
	}
}

func TestWidthPie(t *testing.T) {
	t.Parallel()
	for _, look := range PieLooks() {
		for _, legend := range []Legend{LegendRight, LegendTop, LegendBottom, NoLegend} {
			for _, size := range [][2]int{{60, 14}, {34, 12}, {20, 8}} {
				for _, pointed := range []bool{false, true} {
					if legend == NoLegend && !pointed && look != Donut {
						continue // it has no text
					}
					widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := NewPie(
							Slice{Label: heart + " first " + heart, Value: 50}, Slice{Label: "second", Value: 30},
							Slice{Label: heart + heart, Value: 15}, Slice{Label: "the fourth", Value: 5},
						).Look(look).Legend(legend).Format(unit(heart)).TotalLabel("all " + heart)
						m.now = still()
						if pointed {
							m.pointer.name = 0
						}
						return func() bloom.Child { return m }, nil
					})
				}
			}
		}
	}
	widthtest.Check(t, 12, 3, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := NewPie().EmptyText(heart + " no data " + heart)
		return func() bloom.Child { return m }, nil
	})
}

// What wraps in a legend is counted as [bloom.Wrap] does.
func TestPieFlow(t *testing.T) {
	t.Parallel()
	all := make([]bloom.Child, 0, 9)
	sizes := make([]bloom.Size, 0, 9)
	for i, cells := range []int{5, 9, 3, 12, 7, 7, 20, 1, 4} {
		all = append(all, bloom.Text(pad("", cells, ansi.WcWidth)).NoWrap())
		sizes = append(sizes, bloom.Size{W: cells, H: 1})
		for w := 1; w < 60; w++ {
			n, rows := flow(sizes, 2, w, unlimited)
			if want := bloom.Measure(w, unlimited, bloom.Wrap(all...).Gap(2, 0)).H; n != i+1 || rows != want {
				t.Errorf("%d boxes in %d cells take %d rows for %d of them, want %d", i+1, w, rows, n, want)
			}
			if n, rows = flow(sizes, 2, w, 2); rows > 2 || n < i+1 && bloom.Measure(w, unlimited, bloom.Wrap(all[:n+1]...).Gap(2, 0)).H <= 2 {
				t.Errorf("%d of %d boxes in %d cells fit in two rows, which are %d", n, i+1, w, rows)
			}
		}
	}
}

// hearts are the styles of a sparkline with a heart in each glyph.
func hearts(look SparklineLook, heart string) func(style.Scope) SparklineStyles {
	return func(sc style.Scope) SparklineStyles {
		st := SparklineStylesFor(sc, look, style.Primary)
		st.HighGlyph, st.LowGlyph, st.WarnMark, st.DangerMark = heart, heart, heart, heart+heart
		return st
	}
}

func TestWidthSparkline(t *testing.T) {
	t.Parallel()
	for _, look := range SparklineLooks() {
		for _, limited := range []bool{false, true} {
			for _, w := range []int{40, 20, 14} {
				widthtest.Check(t, w, 2, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					s := NewSparkline(3, 8, 120, 40, 7).Labels(SparkLast | SparkHigh | SparkLow).Look(look).
						Y(Linear().Format(unit(heart))).StylesFunc(hearts(look, heart))
					if limited {
						s.Thresholds(30, 100)
					}
					return func() bloom.Child { return s }, nil
				})
			}
		}
	}
}

// What a sparkline needs with its labels is what it takes where there's room for all.
func TestSparklineLabeled(t *testing.T) {
	t.Parallel()
	for _, s := range []*Sparkline{
		NewSparkline(), NewSparkline(1, 2, 3).Labels(SparkLast | SparkHigh), NewSparkline(1, 2, 3).Width(9).Labels(SparkLow),
		NewSparkline(5, 30, 4).Labels(SparkLast|SparkLow).Thresholds(10, 20), NewSparkline().Keep(7).Labels(SparkLast),
	} {
		st := s.styles.Get()
		if got, want := s.labeled(&st, ansi.GraphemeWidth), bloom.Measure(0, 1, s).W; got != want {
			t.Errorf("it needs %d cells, and takes %d", got, want)
		}
	}
}

// heartStat returns a stat with a heart in all of its texts but the value.
func heartStat(heart string, look StatLook, frame StatFrame) *Stat {
	return NewStat("Latency "+heart, 142).Look(look).Period(heart+" 7d").
		Compare(120, "vs "+heart+" last week").Goal(LessIsBetter).
		StylesFunc(func(sc style.Scope) StatStyles {
			st := StatStylesFor(sc, frame, style.Neutral)
			st.Up, st.Down, st.Level, st.WorseMark = heart, heart, heart, heart
			return st
		})
}

func TestWidthStat(t *testing.T) {
	t.Parallel()
	for _, look := range StatLooks() {
		for _, frame := range StatFrames() {
			for _, trend := range []bool{false, true} {
				for _, size := range [][2]int{{70, 9}, {36, 6}, {24, 4}, {18, 1}} {
					widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						s := heartStat(heart, look, frame)
						if trend {
							s.Trend(NewSparkline(3, 8, 120, 40, 7).Labels(SparkLast | SparkHigh).
								Y(Linear().Format(unit(heart))).StylesFunc(hearts(SparkBlocks, heart)))
						}
						return func() bloom.Child { return s }, nil
					})
				}
			}
		}
	}
}

func TestWidthStatGrid(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{120, 12}, {70, 14}, {50, 20}, {40, 6}} {
		widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			g := NewStatGrid(
				heartStat(heart+heart, StatLarge, StatOutlined),
				heartStat(heart, StatCompact, StatOutlined),
				heartStat(heart, StatCompact, StatFilled).Trend(NewSparkline(1, 2, 3)),
				heartStat("", StatCompact, StatOutlined),
			)
			return func() bloom.Child { return g }, nil
		})
	}
}
