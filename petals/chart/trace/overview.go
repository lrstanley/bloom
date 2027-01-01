// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/cells"
	uv "github.com/charmbracelet/ultraviolet"
)

// profile is how much was going on at each time of a whole trace: how many spans worked
// themselves, or with [Flame], how deep the stack is.
type profile struct {
	busy []float64 // by cell, from 0 to 1
	bad  []bool    // whether a span in it has the danger tone

	// same says where a call is made, if it is more than once.
	same []bool
	call int32
}

func (s *scene) profile(w int) profile {
	p := profile{busy: make([]float64, w+2), bad: make([]bool, w)}
	scale := float64(w) / s.whole.Size
	// Spans are added where they start and end, and then up, so a long one isn't slower.
	part := make([]float64, w+2)
	add := func(from, to, by float64) {
		a, b := min((from-s.whole.Lo)*scale, float64(w)), min((to-s.whole.Lo)*scale, float64(w))
		i, j := int(a), int(b)
		if i == j {
			part[i] += (b - a) * by
			return
		}
		part[i] += (float64(i+1) - a) * by
		part[j] += (b - float64(j)) * by
		p.busy[i+1] += by
		p.busy[j] -= by
	}
	for i := range s.boxes {
		b := &s.boxes[i]
		add(b.from, b.to, 1)
		if s.look != Flame {
			for _, w := range s.waits[b.waits[0]:b.waits[1]] {
				add(w.from, w.to, -1)
			}
		}
		if b.tone == style.Danger {
			from := min(int((b.from-s.whole.Lo)*scale), w-1)
			for x := from; x == from || float64(x) < (b.to-s.whole.Lo)*scale && x < w; x++ {
				p.bad[x] = true
			}
		}
	}
	most, going := 0.0, 0.0
	for x := range w {
		going += p.busy[x]
		p.busy[x] = max(going+part[x], 0)
		most = max(most, p.busy[x])
	}
	p.busy = p.busy[:w]
	for x := range p.busy {
		p.busy[x] /= max(most, math.SmallestNonzeroFloat64)
	}
	return p
}

// window returns the cells of the overview that are in sight, up to the second. It's at least one.
func (p *painter) window() (from, to int) {
	whole := p.m.scene.whole
	scale := float64(p.w) / whole.Size
	from = min(max(int(math.Floor((p.view.Lo-whole.Lo)*scale+0.01)), 0), p.w-1)
	to = min(max(int(math.Ceil((p.view.Hi()-whole.Lo)*scale-0.01)), from+1), p.w)
	return from, to
}

// overview draws all of the trace, with the part in sight of it.
type overview struct{ p *painter }

// Measure implements [bloom.Measurer].
func (o overview) Measure(bloom.Size) bloom.Size { return bloom.Size{W: o.p.w, H: o.p.over} }

var heights = [...]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// Draw implements [uv.Drawable].
func (o overview) Draw(scr uv.Screen, in uv.Rectangle) {
	p := o.p
	if len(p.m.profile.busy) != p.w {
		p.m.profile = p.m.scene.profile(p.w)
	}
	pr, h := &p.m.profile, in.Dy()
	call := int32(-1)
	if b := p.m.box(); b != nil && p.focused {
		call = b.call
	}
	p.m.scene.repeats(pr, call)
	from, to := p.window()
	rest, on := cells.Style(p.st.Overview), cells.Style(p.st.OverviewOn)
	on.Bg = p.st.Window
	for x := range p.w {
		st := rest
		if x >= from && x < to {
			st = on
		}
		switch {
		case pr.bad[x]:
			st.Fg = cells.Style(p.st.OverviewBad).Fg
		case pr.same[x]:
			st.Fg = cells.Style(p.st.OverviewSame).Fg
			st.Attrs |= cells.Style(p.st.OverviewSame).Attrs
		}
		level := int(math.Round(pr.busy[x] * float64(h*eighths)))
		if pr.busy[x] > 0 {
			level = max(level, 1)
		}
		for y := range h {
			p.Put(scr, in, x, y, heights[min(max(level-(h-1-y)*eighths, 0), eighths)], 1, st)
		}
	}
	if p.st.Window == nil && !p.view.Near(p.m.scene.whole) {
		// Without a fill, what's in sight is in brackets.
		st := cells.Style(p.st.Handle)
		for y := range h {
			p.Put(scr, in, max(from-1, 0), y, "[", 1, st)
			p.Put(scr, in, min(to, p.w-1), y, "]", 1, st)
		}
	}
}

// repeats finds where a call is made.
func (s *scene) repeats(p *profile, call int32) {
	w := len(p.busy)
	if p.same != nil && p.call == call {
		return
	}
	p.call, p.same = call, make([]bool, w)
	if call < 0 || len(s.g.calls[call].spans) < 2 {
		return
	}
	part := make([]int32, w+1)
	scale := float64(w) / s.whole.Size
	for _, i := range s.g.calls[call].spans {
		b := &s.boxes[s.boxOf[i]]
		from := min(int((b.from-s.whole.Lo)*scale), w-1)
		part[from]++
		part[max(min(int((b.to-s.whole.Lo)*scale), w), from+1)]--
	}
	n := int32(0)
	for x := range p.same {
		n += part[x]
		p.same[x] = n > 0
	}
}
