// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
)

// Candle is how a value, such as a price, went in some period of time: where it was at the
// start and at the end, and how high and how low it got.
type Candle struct{ Open, High, Low, Close float64 }

// Candles are a [Mark] with a candle for each period, as for the price of a share. Make them
// with [NewCandles]:
//
//	chart.NewPlot(chart.NewSeries("ACME", chart.NewCandles(days...).At(dates...))).X(chart.Time())
//
// The thick part goes from the start to the end, and the thin one from the highest to the
// lowest value: ╽┃╿│. They end at half a cell. One that ends higher than it started is in
// the success tone, and the others in the danger tone (see [Candles.Tones]). Where the colors
// don't tell them apart, those that fell are wider: █.
//
// If there are more of them than columns, those in the same column are drawn as the one
// candle that they'd be together.
type Candles struct {
	closes     samples // and where they are
	candles    []Candle
	rise, fall style.Tone
}

// NewCandles returns candles at 0, 1, 2 and so on. One that has a value that isn't a number
// isn't drawn.
func NewCandles(candles ...Candle) *Candles {
	return (&Candles{rise: style.Success, fall: style.Danger}).SetValues(candles...)
}

// SetValues replaces the candles. They keep the places from [Candles.At] or [Candles.Push],
// so set those again if there are more of them now, or fewer.
func (k *Candles) SetValues(candles ...Candle) *Candles {
	closes := make([]float64, len(candles))
	for i := range candles {
		closes[i] = candles[i].Close
	}
	k.candles = append(k.candles[:0], candles...)
	k.closes.set(closes)
	return k.trim()
}

// At sets where the candles are, for example at times from [Unix], in order.
func (k *Candles) At(at ...float64) *Candles { k.closes.place(at); return k.trim() }

// Push adds a candle at x to the end. If the last one is at x too, it takes its place, so
// that the candle of a period that isn't over yet can change.
func (k *Candles) Push(x float64, c Candle) *Candles {
	if n := k.closes.len(); n > 0 && n == len(k.candles) && k.closes.x(n-1) == x {
		k.candles[n-1], k.closes.ys[n-1] = c, c.Close
		return k
	}
	k.candles = append(k.candles[:k.closes.len()], c)
	k.closes.push(x, c.Close)
	return k.trim()
}

// Keep sets how many candles there are at most. The first ones are dropped, as with
// [Line.Keep]. The default is 0, for no limit.
func (k *Candles) Keep(n int) *Candles { k.closes.limit(n); return k.trim() }

// trim drops the candles whose samples are gone.
func (k *Candles) trim() *Candles {
	k.candles = k.candles[max(len(k.candles)-len(k.closes.ys), 0):]
	return k
}

// Tones sets the tones of the candles that rose and of those that fell. The defaults are
// [style.Success] and [style.Danger]. In some countries, it's the other way around.
func (k *Candles) Tones(rise, fall style.Tone) *Candles { k.rise, k.fall = rise, fall; return k }

// Key implements [Keyed].
func (k *Candles) Key(Pen) string { return usual.stemsUp[thickStem][thickStem] }

// Details implements [Detailed].
func (k *Candles) Details(index int) []Detail {
	i := index - k.closes.gone
	if i < 0 || i >= len(k.candles) {
		return nil
	}
	c := k.candles[i]
	return []Detail{{"open", c.Open}, {"high", c.High}, {"low", c.Low}, {"close", c.Close}} //nolint:goconst // they say what they are
}

func (c *Candle) whole() bool {
	return finite(c.Open) && finite(c.High) && finite(c.Low) && finite(c.Close)
}

// Extent implements [Mark].
func (k *Candles) Extent(x, y *Extent) {
	s := &k.closes
	s.extent(x, y)
	lo, hi := x.Within()
	if lo > hi {
		return
	}
	for i, to := s.between(lo, hi); i < to; i++ {
		if c, at := &k.candles[i], s.x(i); c.whole() && lo <= at && at <= hi {
			y.Add(c.Low, c.High, c.Open)
		}
	}
}

// Draw implements [Mark].
func (k *Candles) Draw(a *Area) {
	rise, fall := a.pen(k.rise), a.pen(k.fall)
	falling := thickStem
	if !blend.Apart(rise.Color, fall.Color) {
		falling = wideStem
	}
	var all Candle
	at := -1 // the column of all
	flush := func() {
		if at < 0 {
			return
		}
		pen, size := rise, thickStem
		if all.Close < all.Open {
			pen, size = fall, falling
		}
		a.stem(at, all.Low, all.High, thinStem, pen)
		a.stem(at, all.Open, all.Close, size, pen)
		at = -1
	}
	across := float64(a.Canvas.across)
	// hit makes candle i something to point at, and returns where it is.
	hit := func(i int) (px float64, col int) {
		c, x := &k.candles[i], k.closes.x(i)
		px = a.X(x)
		if !c.whole() || !finite(px) {
			return math.NaN(), 0
		}
		left := math.Floor(math.Round(px)/across) * across
		a.HitRect(k.closes.gone+i, x, c.Close, left, a.Y(c.High), left+across-1, a.Y(c.Low))
		a.hits[len(a.hits)-1].at[0] = px
		return px, int(left / across)
	}
	first, from, to, last := k.closes.reach(a)
	if first < from { // the ends are there for the keys to go to
		hit(first)
	}
	if last >= to {
		defer hit(last)
	}
	for i := from; i < to; i++ {
		c := k.candles[i]
		px, col := hit(i)
		if !(px >= -0.5 && px <= float64(a.w)-0.5) { //nolint:staticcheck // false for NaN too
			continue
		}
		if col != at {
			flush()
			at, all = col, c
			continue
		}
		all.High, all.Low, all.Close = max(all.High, c.High), min(all.Low, c.Low), c.Close
	}
	flush()
}

// Range is from one value to another, such as the coldest and the warmest of a day, or how
// far off a measurement can be.
type Range struct{ Low, High float64 }

// Ranges are a [Mark] with a thin line from one value to another at each place. Make them
// with [NewRanges]. They suit how certain the values of another series are, which then goes
// after them:
//
//	chart.NewPlot(
//		chart.NewSeries("", chart.NewRanges(errors...)).Tone(style.Neutral),
//		chart.NewSeries("latency", chart.NewPoints(means...)),
//	)
//
// With [Ranges.Thick], they stand for themselves. They go across if the plot's y-axis has
// [Categories], and up otherwise, and end at half a cell.
type Ranges struct {
	ranges []Range
	at     []float64
	thick  bool
}

// NewRanges returns ranges at 0, 1, 2 and so on. One with an end that isn't a number isn't
// drawn.
func NewRanges(ranges ...Range) *Ranges { return &Ranges{ranges: ranges} }

// SetValues replaces the ranges.
func (r *Ranges) SetValues(ranges ...Range) *Ranges { r.ranges = ranges; return r }

// At sets where the ranges are, for example at times from [Unix].
func (r *Ranges) At(at ...float64) *Ranges { r.at = at; return r }

// Thick draws the ranges as thick lines.
func (r *Ranges) Thick(thick bool) *Ranges { r.thick = thick; return r }

// Key implements [Keyed].
func (r *Ranges) Key(Pen) string { s := r.size(); return usual.stemsUp[s][s] }

// Details implements [Detailed].
func (r *Ranges) Details(index int) []Detail {
	if index < 0 || index >= len(r.ranges) {
		return nil
	}
	return []Detail{{"high", r.ranges[index].High}, {"low", r.ranges[index].Low}}
}

func (r *Ranges) size() stemSize {
	if r.thick {
		return thickStem
	}
	return thinStem
}

// each calls fn with the ranges that have numbers, and where they are.
func (r *Ranges) each(fn func(i int, at float64, v Range)) {
	for i, v := range r.ranges {
		at := float64(i)
		if r.at != nil {
			if i >= len(r.at) {
				return
			}
			at = r.at[i]
		}
		if finite(v.Low) && finite(v.High) && finite(at) {
			fn(i, at, v)
		}
	}
}

// Extent implements [Mark].
func (r *Ranges) Extent(x, y *Extent) {
	if y.categories && !x.categories {
		x, y = y, x
	}
	lo, hi := x.Within()
	r.each(func(_ int, at float64, v Range) {
		x.Add(at)
		if lo <= at && at <= hi {
			y.Add(v.Low, v.High)
		}
	})
}

// Draw implements [Mark].
func (r *Ranges) Draw(a *Area) {
	side := sideways(&a.XScale, &a.YScale)
	c := a.Canvas
	r.each(func(i int, at float64, v Range) {
		mid := (v.Low + v.High) / 2
		if side {
			y := a.Y(at)
			if !finite(y) {
				return
			}
			row := math.Floor(math.Round(y) / float64(c.down))
			a.HitRect(i, mid, at, a.X(v.Low), row*float64(c.down), a.X(v.High), (row+1)*float64(c.down)-1)
			a.hits[len(a.hits)-1].at[1] = y
			a.stem(int(row), v.Low, v.High, r.size(), a.Pen)
			return
		}
		x := a.X(at)
		if !finite(x) {
			return
		}
		col := math.Floor(math.Round(x) / float64(c.across))
		a.HitRect(i, at, mid, col*float64(c.across), a.Y(v.High), (col+1)*float64(c.across)-1, a.Y(v.Low))
		a.hits[len(a.hits)-1].at[0] = x
		a.stem(int(col), v.Low, v.High, r.size(), a.Pen)
	})
}

// stem draws a line from one value to another in a column of cells, or in a row if the data
// go down the y-axis.
func (a *Area) stem(lane int, from, to float64, size stemSize, pen Pen) {
	c := a.Canvas
	s, n, side := &a.YScale, c.rows*2, sideways(&a.XScale, &a.YScale)
	if side {
		s, n = &a.XScale, c.cols*2
	}
	half := func(v float64) float64 {
		at := s.at(v)
		if !side {
			at = 1 - at
		}
		return at * float64(n-1)
	}
	first, last, ok := span(half(from), half(to), n)
	if ok {
		c.stem(lane, first, last, side, size, pen.Color)
	}
}

// pen returns the pen of a tone, or that of the series if that's faded.
func (a *Area) pen(t style.Tone) Pen {
	if a.faded || int(t) >= len(a.styles.Tones) {
		return a.Pen
	}
	return a.styles.Tones[t]
}
