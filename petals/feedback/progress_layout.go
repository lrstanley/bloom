// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minBar is the width in cells that a bar filling its room keeps. The rate
// and the times are dropped before the bar gets narrower.
const minBar = 4

// Layout implements [bloom.Child]. It draws the bar, then the readouts, on
// one line. The bar fills the room it's given, or is as wide as
// [Progress.Width] sets. A segmented bar with a whole number as its total is
// no wider than its segments need. When there isn't enough room, the bar
// shrinks first, and then the rate and the times are dropped.
func (p *Progress) Layout(ctx bloom.Context) bloom.Child {
	st := p.styles.In(ctx)
	level, method := motion(st.Motion), ctx.WidthMethod()
	el := p.Elapsed()

	inside, within := "", Readout(0)
	if st.Inside && st.Bar.Gap <= 0 && p.Known() {
		switch {
		case p.readouts&Percent != 0:
			inside, within = strings.TrimSpace(p.percent()), Percent
		case p.readouts&Count != 0:
			inside, within = strings.TrimSpace(p.count(method)), Count
		}
		if p.width > 0 && p.width < method.StringWidth(inside) {
			inside, within = "", 0 // it doesn't fit, so it's drawn after the bar
		}
	}

	parts := make([]bloom.Child, 0, 6)
	bar := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w := ctx.Width()
		if p.ticking(&st) {
			p.metronome().laidOut(p.lasts(&st, level, el, w))
		}
		return bloom.Text(p.draw(&st, level, el, w, inside, method)).NoWrap()
	})
	// Keep the bar wide enough for the readout drawn inside it.
	switch slot := bloom.Fill(bar).Min(max(minBar, method.StringWidth(inside))); {
	case p.width > 0:
		parts = append(parts, bloom.Fixed(p.width, bar))
	case st.Bar.Gap > 0 && p.Known() && p.steps() > 0:
		// Make the bar only as wide as one segment for each step needs.
		parts = append(parts, slot.Max(p.steps()*(1+st.Bar.Gap)-st.Bar.Gap))
	default:
		parts = append(parts, slot)
	}

	// A readout drawn inside the bar isn't drawn again after it.
	add := func(r Readout, text string, s lipgloss.Style, collapse bool) {
		if p.readouts&r == 0 || r == within || text == "" {
			return
		}
		n := bloom.Auto(bloom.Text(s.Render(text)).NoWrap()).Min(method.StringWidth(text))
		if collapse {
			n = n.Collapsible(1)
		}
		parts = append(parts, n)
	}
	pct := st.Percent
	if f := p.Fraction(); st.TintPercent && p.Known() {
		pct = pct.Foreground(st.fillAt(f, f))
	}
	if p.Known() {
		add(Percent, p.percent(), pct, false)
	}
	add(Count, p.count(method), pct, false)
	if p.readouts&Rate != 0 {
		add(Rate, p.speed(), st.Detail, true)
	}
	if !p.started.IsZero() {
		add(Elapsed, formatElapsed(el), st.Detail, true)
	}
	if p.Known() {
		add(ETA, etaLabel+p.left(), st.Detail, true)
	}
	return bloom.Row(parts...).Gap(st.Gap)
}

// etaLabel goes before the time left.
const etaLabel = "eta "

// speed returns the rate, such as "11 MB/s", or "–/s" while it isn't known.
func (p *Progress) speed() string {
	if r, ok := p.Rate(); ok {
		return p.unit(r) + "/s"
	}
	return "–/s"
}

// left returns the time left, such as "3s", or "–" while it isn't known.
func (p *Progress) left() string {
	if d, ok := p.ETA(); ok {
		return formatETA(d)
	}
	return "–"
}

// percent returns the percent done as a whole number, such as " 62%". It's
// 100% only once everything is done. It's padded to the width of "100%", so
// what follows it doesn't move.
func (p *Progress) percent() string {
	// Add a little before rounding down, because 0.29*100 is just under 29.
	pct := int(math.Floor(p.Fraction()*100 + 1e-9))
	if p.Done() {
		pct = 100
	} else {
		pct = min(pct, 99) // the addition above can't make it read as done
	}
	s := strconv.Itoa(pct) + "%"
	return strings.Repeat(" ", 4-len(s)) + s
}

// count returns how much is done of the total, such as "7/10". It's padded
// to the width it has once everything is done, so what follows it doesn't
// move. While the total isn't known, it's only how much is done.
func (p *Progress) count(method ansi.Method) string {
	if !p.Known() {
		return p.unit(p.value)
	}
	total := p.unit(p.total)
	done := p.unit(p.value)
	return strings.Repeat(" ", max(method.StringWidth(total)-method.StringWidth(done), 0)) + done + "/" + total
}

// lasts returns how long the bar, w cells wide at el, looks the same. It's
// the shortest of the times until the sweep or glint moves by a cell, until
// the next step of the sweep's breathing while motion is reduced, and until
// the time shown changes.
func (p *Progress) lasts(st *ProgressStyles, level anim.MotionLevel, el time.Duration, w int) time.Duration {
	var d time.Duration
	if p.readouts&(Rate|Elapsed|ETA) != 0 {
		d = time.Second - el%time.Second
	}
	var step time.Duration
	switch {
	case p.glints(st):
		step = st.Glint / time.Duration(max(glintTravel(st, w), 1))
	case p.Known() || st.Sweep <= 0:
	case level == anim.Full:
		c, bw := sweepCells(st, w)
		step = st.Sweep / time.Duration(max(c+bw, 1))
	case level == anim.Reduced && st.Blend:
		step = time.Second / 15
	}
	if step > 0 && (d == 0 || step < d) {
		d = step
	}
	return d
}

// draw returns the bar drawn w cells wide, with text, if any, over
// its middle.
func (p *Progress) draw(st *ProgressStyles, level anim.MotionLevel, el time.Duration, w int, text string, method ansi.Method) string {
	if w <= 0 {
		return ""
	}
	pt := painter{}
	switch {
	case !p.Known():
		p.drawSweep(&pt, st, level, el, w)
	case st.Bar.Gap > 0:
		drawSegments(&pt, st, p.shown(), w, p.steps())
	default:
		var glint func(x float64) float64
		if p.glints(st) {
			glint = glintAt(st, el, w)
		}
		drawBar(&pt, st, p.shown(), w, text, glint, method)
	}
	return pt.String()
}

// steps returns how many steps the total has, to draw a segment for each.
// That's the total itself if it's a whole number from 2 to 65,535. Otherwise
// steps returns 0, which means as many segments as fit.
func (p *Progress) steps() int {
	if p.total >= 2 && p.total == math.Trunc(p.total) && p.total < 1<<16 {
		return int(p.total)
	}
	return 0
}

// The kinds of ink: which part of the bar a cell belongs to.
const (
	runFill = iota + 1
	runTrack
	runInsideFill
	runInsideTrack
	runGlint
)

// ink describes how a cell is drawn, so that a painter can tell where one
// run of cells ends and the next starts. kind is the part of the bar the
// cell belongs to. fg and bg are set only if they replace the colors of that
// part's style.
type ink struct {
	kind   int
	fg, bg color.Color
}

func (a ink) is(b ink) bool {
	return a.kind == b.kind && blend.Same(a.fg, b.fg) && blend.Same(a.bg, b.bg)
}

// painter draws a line of cells. It renders neighboring cells with the same
// ink together, rather than one at a time.
type painter struct {
	sb, run strings.Builder
	in      ink
	st      lipgloss.Style
	gap     int // blank cells before the next cell
}

// put adds the glyph g, drawn in st. in describes st, and neighboring glyphs
// with the same ink are rendered together.
func (pt *painter) put(in ink, st lipgloss.Style, g string) {
	if pt.run.Len() == 0 || !in.is(pt.in) {
		pt.flush()
		pt.in, pt.st = in, st
	}
	if pt.gap > 0 {
		// A gap inside a run can be rendered with the run, because blanks
		// show nothing of a style that has no background. Otherwise, write
		// the gap without a style.
		b := &pt.run
		if pt.run.Len() == 0 || style.HasColor(st.GetBackground()) {
			pt.flush()
			b = &pt.sb
		}
		b.WriteString(strings.Repeat(" ", pt.gap))
		pt.gap = 0
	}
	pt.run.WriteString(g)
}

// skip leaves the next n cells blank.
func (pt *painter) skip(n int) { pt.gap += max(n, 0) }

func (pt *painter) flush() {
	if pt.run.Len() > 0 {
		pt.sb.WriteString(pt.st.Render(pt.run.String()))
		pt.run.Reset()
	}
}

func (pt *painter) String() string {
	pt.flush()
	if pt.gap > 0 {
		pt.sb.WriteString(strings.Repeat(" ", pt.gap))
		pt.gap = 0
	}
	return pt.sb.String()
}

// paint returns base with the colors that in sets.
func paint(base lipgloss.Style, in ink) lipgloss.Style {
	if in.fg != nil {
		base = base.Foreground(in.fg)
	}
	if in.bg != nil {
		base = base.Background(in.bg)
	}
	return base
}

// glintStrength is how far a glint moves colors toward Shine at its middle,
// from 0 to 1.
const glintStrength = 0.55

// glintTravel returns how many cells the glint's band moves in each pass
// over a bar w cells wide. That's the bar's width plus the band's, because
// the band starts and ends out of sight. Half as much again is added as a
// rest between passes.
func glintTravel(st *ProgressStyles, w int) int { return (w + max(st.GlintWidth, 1)) * 3 / 2 }

// glintAt returns a function that gives how lit the glint makes the place x
// cells along a bar, from 0 to 1. The bar is w cells wide, and the time is
// el. The glint is a band GlintWidth cells wide, brightest in its middle. It
// passes from the left once each st.Glint.
func glintAt(st *ProgressStyles, el time.Duration, w int) func(x float64) float64 {
	half := float64(max(st.GlintWidth, 1)) / 2
	ph := float64(el%st.Glint) / float64(st.Glint)
	center := ph*float64(glintTravel(st, w)) - half
	return func(x float64) float64 { return blend.Smoothstep(1 - math.Abs(x-center)/half) }
}

// glinted returns color c moved toward Shine by a glint of strength lit,
// from 0 to 1. If lit is 0, it returns c. Where colors can't be mixed, it
// returns either c or Shine.
func (s *ProgressStyles) glinted(c color.Color, lit float64) color.Color {
	if lit <= 0 {
		return c
	}
	shine := s.Shine.GetForeground()
	if !s.Blend {
		if lit >= 0.5 && style.HasColor(shine) {
			return shine
		}
		return c
	}
	return blend.Mix(c, shine, lit*glintStrength)
}

// drawBar draws a bar w cells wide, filled to the fraction shown. The end of
// the fill is as fine as the bar's partial glyphs allow. text is drawn over
// the middle of the bar, if it fits. If glint isn't nil, it returns how lit
// the glint makes each place along the bar.
func drawBar(pt *painter, st *ProgressStyles, shown float64, w int, text string, glint func(float64) float64, method ansi.Method) {
	levels := len(st.Bar.Partial) + 1
	units := int(math.Floor(shown*float64(w*levels) + 1e-9))
	full, part := units/levels, units%levels
	track := st.trackColor()
	halves := st.Blend && st.Bar.Half != "" && st.Color != nil

	// colorAt returns the color of the fill x cells along, lit by the glint.
	colorAt := func(x float64) color.Color {
		c := st.fillAt(shown, x/float64(w))
		if glint != nil {
			c = st.glinted(c, glint(x))
		}
		return c
	}

	tw := method.StringWidth(text)
	if tw > w {
		text, tw = "", 0
	}
	from := (w - tw) / 2

	x := 0
	for x < w {
		fx := float64(x)
		if text != "" && x >= from {
			g, gw := ansi.FirstGraphemeCluster(text, method)
			text = text[len(g):]
			if x < full {
				c := colorAt(fx + 0.5)
				pt.put(ink{kind: runInsideFill, fg: c}, blend.OnFill(st.InsideFill, c), g)
			} else {
				in := ink{kind: runInsideTrack, bg: track}
				pt.put(in, paint(st.InsideTrack, in), g)
			}
			x += gw
			continue
		}
		switch {
		case x < full && halves:
			// Draw two colors in the cell, one for each half.
			in := ink{kind: runFill, fg: colorAt(fx + 0.25), bg: colorAt(fx + 0.75)}
			g := st.Bar.Half
			if blend.Same(in.fg, in.bg) {
				in.bg, g = nil, st.Bar.Full
			}
			pt.put(in, paint(st.Fill, in), g)
		case x < full:
			in := ink{kind: runFill, fg: colorAt(fx + 0.5)}
			pt.put(in, paint(st.Fill, in), st.Bar.Full)
		case x == full && part > 0:
			in := ink{kind: runFill, fg: colorAt(fx + float64(part)/float64(levels)/2), bg: track}
			pt.put(in, paint(st.Fill, in), st.Bar.Partial[part-1])
		case track != nil:
			in := ink{kind: runTrack, bg: track}
			pt.put(in, paint(st.Track, in), " ")
		default:
			pt.put(ink{kind: runTrack}, st.Track, st.Bar.Empty)
		}
		x++
	}
}

// segmentsIn returns how many segments to draw in w cells, gap cells apart.
// That's steps if they fit, or else as many as fit. If steps is 0, it's as
// many as fit.
func segmentsIn(w, gap, steps int) int {
	fit := (w + gap) / (1 + gap)
	if steps > 0 && steps <= fit {
		return steps
	}
	return fit
}

// drawSegments draws a bar w cells wide as segments. Each segment is lit
// once shown reaches its share.
func drawSegments(pt *painter, st *ProgressStyles, shown float64, w, steps int) {
	gap := st.Bar.Gap
	n := segmentsIn(w, gap, steps)
	lit := int(math.Floor(shown*float64(n) + 1e-9))
	for i := range n {
		if i > 0 {
			pt.skip(gap)
		}
		if i >= lit {
			pt.put(ink{kind: runTrack}, st.Track, st.Bar.Empty)
			continue
		}
		in := ink{kind: runFill, fg: st.fillAt(shown, (float64(i)+0.5)/float64(n))}
		pt.put(in, paint(st.Fill, in), st.Bar.Full)
	}
	pt.skip(w - n*(1+gap) + gap)
}

// sweepCells returns the size of the sweep on a bar w cells wide. c is
// how many cells or segments it crosses, and bw is how many of them the
// band covers.
func sweepCells(st *ProgressStyles, w int) (c, bw int) {
	c = w
	if st.Bar.Gap > 0 {
		c = segmentsIn(w, st.Bar.Gap, 0)
	}
	bw = min(max(int(math.Round(st.SweepWidth*float64(c))), 1), max(c, 1))
	return c, bw
}

// drawSweep draws a bar w cells wide whose total isn't known. A band of
// light sweeps across it from the left once each [ProgressStyles.Sweep],
// brightest at its head and fading toward its tail. The band uses the colors
// of a full bar, spread along the band by how lit each cell is.
//
// If motion isn't full, or the bar hasn't started, the band stands still in
// the middle. While motion is reduced and colors can be mixed, it also fades
// in and out.
func (p *Progress) drawSweep(pt *painter, st *ProgressStyles, level anim.MotionLevel, el time.Duration, w int) {
	c, bw := sweepCells(st, w)
	sweeps := level == anim.Full && !p.started.IsZero() && st.Sweep > 0
	head := float64(el%max(st.Sweep, 1)) / float64(max(st.Sweep, 1)) * float64(c+bw)
	breath := 1.0
	if !sweeps {
		// The band stands still in the middle, evenly lit.
		head = float64(c+bw) / 2
		if level == anim.Reduced && st.Blend && !p.started.IsZero() {
			breath = breathAt(el, 0.4)
		}
	}
	track := st.Track.GetForeground()
	filled := st.trackColor()
	if st.Bar.Gap > 0 {
		filled = nil
	}
	for x := range c {
		if x > 0 {
			pt.skip(st.Bar.Gap)
		}
		lit := 0.0
		if d := head - (float64(x) + 0.5); d >= 0 && d < float64(bw) {
			lit = breath
			if sweeps {
				lit *= 1 - d/float64(bw)
			}
		}
		fill := st.fillAt(1, lit)
		var in ink
		g := st.Bar.Full
		switch {
		case st.Blend && lit > 0:
			in = ink{kind: runFill, fg: blend.Mix(track, fill, lit), bg: filled}
		case !st.Blend && lit >= 0.4:
			in = ink{kind: runFill, fg: fill}
		case filled != nil:
			in, g = ink{kind: runTrack, bg: filled}, " "
		default:
			in, g = ink{kind: runTrack}, st.Bar.Empty
		}
		base := st.Fill
		if in.kind == runTrack {
			base = st.Track
		}
		if !style.HasColor(in.fg) {
			in.fg = nil
		}
		pt.put(in, paint(base, in), g)
	}
	pt.skip(w - c*(1+st.Bar.Gap) + st.Bar.Gap)
}
