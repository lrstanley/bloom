// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"math"
	"sort"
	"time"

	"bloomfx.dev/petals/internal/camera"
	"bloomfx.dev/petals/internal/elapsed"
	"github.com/charmbracelet/x/ansi"
)

// ladder has the steps of the ruler, in nanoseconds. Each is a multiple of the one before, so
// that what's marked with one is also marked with those below it, and nothing jumps as the chart
// zooms.
var ladder = func() (out []int64) {
	for s := int64(1); s < int64(time.Second); s *= 10 {
		out = append(out, s, 5*s)
	}
	for _, s := range []time.Duration{
		time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second,
		time.Minute, 5 * time.Minute, 10 * time.Minute, 30 * time.Minute,
		time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour,
	} {
		out = append(out, int64(s))
	}
	for s := int64(24 * time.Hour); s < math.MaxInt64/100; s *= 10 {
		out = append(out, s, 5*s)
	}
	return out
}()

// tick is a place on the ruler.
type tick struct {
	x     int // in eighths of a cell from the left
	line  float64
	label string
	name  float64 // how much of the label shows, from 0 to 1, as line is for the line
}

const (
	leastTicks = 4  // how many cells are between lines when they start to show
	clearTicks = 16 // and when all of them does
	fadeLabel  = 4  // over how many cells more a label gets all of its color
	faintLabel = 0.5
)

// labelOf writes the time t, as one of those step apart. With a base, it's counted from the last
// whole one of those.
func labelOf(t, step, base int64) string {
	sec := func(ns int64) float64 { return time.Duration(ns).Seconds() }
	if base > 0 && t%base > 0 {
		return "+" + elapsed.Exact(sec(t%base), sec(step))
	}
	return elapsed.Exact(sec(t), sec(step))
}

// baseOf returns the unit that times which are step apart are counted from, in a trace that takes
// total: the next larger one, up to a second. It's 0 if they don't take too many digits without.
func baseOf(step int64, total float64) int64 {
	const digits = 1e4
	if total/float64(step) <= digits {
		return 0
	}
	for _, unit := range []time.Duration{time.Microsecond, time.Millisecond, time.Second} {
		if step < int64(unit) {
			return int64(unit)
		}
	}
	return 0
}

// ticks appends the ruler for v to out, with w cells for it. With a base, that's the time that the
// labels with a + are counted from.
func ticks(out []tick, v camera.View, w int, total float64) (_ []tick, base string) {
	if w <= 0 {
		return out, ""
	}
	scale := float64(w) / v.Size
	// From the largest step that isn't longer than all of it.
	i := max(sort.Search(len(ladder), func(i int) bool { return float64(ladder[i]) > v.Size })-1, 0)
	unit := baseOf(ladder[i], total) // the same for all steps, as their labels are mixed
	var above int64                  // the step before, whose times are marked already
	widest := 0
	for ; i >= 0; i-- {
		step := ladder[i]
		room := float64(step) * scale
		if room <= leastTicks {
			break
		}
		line := min((room-leastTicks)/(clearTicks-leastTicks), 1)
		start, from := len(out), int64(math.Ceil(v.Lo/float64(step)))*step
		for t := from; float64(t) <= v.Hi(); t += step {
			if above > 0 && t%above == 0 {
				continue
			}
			label := labelOf(t, step, unit)
			widest = max(widest, ansi.StringWidth(label))
			out = append(out, tick{x: int(math.Round((float64(t) - v.Lo) * scale * eighths)), line: line, label: label})
		}
		// All of the labels of a step show, or none.
		if left := room - float64(widest+2); left > 0 {
			for j := start; j < len(out); j++ {
				out[j].name = min(faintLabel+(1-faintLabel)*left/fadeLabel, 1)
			}
			base = ""
			if unit > 0 {
				base = labelOf(int64(math.Floor(v.Lo/float64(unit)))*unit, unit, 0)
			}
		}
		above = step
	}
	return out, base
}
