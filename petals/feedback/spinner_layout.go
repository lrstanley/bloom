// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. The spinner is one line at its natural
// size: the glyph, the label, then the time spent. If the label doesn't fit,
// it's cut with "…", and its full text is in a tooltip. Until its
// [Spinner.Delay] has passed, the spinner takes no space at all.
func (s *Spinner) Layout(ctx bloom.Context) bloom.Child {
	el := s.Elapsed()
	st := s.styles.In(ctx)
	level, method := motion(st.Motion), ctx.WidthMethod()
	if s.spinning && el < s.delay {
		// It's laid out but still hidden, so ask for a beat when its
		// delay ends.
		s.metronome().laidOut(s.delay - el)
		return nil
	}
	// Draw the motion at moved, the start of the current step. The next
	// beat comes when the next step starts. Draw the time spent at el, the
	// actual time. It changes with a step, or when the spinner is drawn for
	// another reason.
	moved := el
	if s.spinning {
		var lasts time.Duration
		lasts, moved = s.step(&st, level, el, method)
		s.metronome().laidOut(lasts)
	}
	sw := st.Spin.WidthBy(method)
	enter := s.entering(&st, level, moved, sw)

	parts := make([]bloom.Child, 0, 4)
	// The glyph and the time keep their width. The label is cut first.
	glyph := s.glyph(&st, level, moved, sw, enter, method)
	parts = append(parts, bloom.Auto(bloom.Text(glyph).NoWrap()).Min(method.StringWidth(glyph)))
	if s.label != "" {
		label := st.Label.Render(s.label)
		switch {
		case enter != nil:
			label = arriving(&st, s.label, sw, enter, method)
		case s.spinning && level == anim.Full && st.Shimmer > 0:
			// The shimmer starts once the spinner shows and has filled in.
			// It uses el, not moved, so that it slides smoothly rather than
			// in the spin's steps.
			label = shimmer(&st, s.label, max(el-s.delay-st.Entrance, 0), method)
		}
		node := bloom.Auto(bloom.Text(label).Truncate())
		if st.Ellipsis && s.spinning {
			// The dots keep the same width as they count, so what follows
			// them doesn't move.
			node = bloom.Auto(bloom.Row(node, bloom.Fixed(3, bloom.Text(st.Dull.Render(ellipsis(level, moved))).NoWrap())))
		}
		parts = append(parts, node)
	}
	if s.after >= 0 && el >= s.after && !s.started.IsZero() {
		t := st.Elapsed
		if s.slowAfter > 0 && el > s.slowAfter {
			t = st.Slow
		}
		at := formatElapsed(el)
		parts = append(parts, bloom.Auto(bloom.Text(t.Render(at)).NoWrap()).Min(len(at)))
	}
	// Rows and columns stretch what's in them across their direction.
	// Nesting the row in a column keeps the spinner at its natural size
	// both ways.
	return bloom.Column(bloom.Auto(bloom.Row(parts...).Gap(st.Gap)))
}

// dotEvery is how long each step of the ellipsis shows.
const dotEvery = 400 * time.Millisecond

// pace returns how often what the spinner draws changes at el, apart from
// its shimmer. The first of these that applies decides:
//
//   - A spin that turns changes with each of its frames.
//   - A gradient that flows, an entrance under way, or a glyph that breathes
//     in place of a wide spin while motion is reduced changes 15 times a
//     second.
//   - The ellipsis changes with each dot it adds.
//   - The time changes each second.
//
// It returns 0 if nothing changes.
func (s *Spinner) pace(st *SpinnerStyles, level anim.MotionLevel, el time.Duration, method ansi.Method) time.Duration {
	if p := spinPace(st, level, method); p > 0 {
		return p
	}
	switch {
	case level == anim.Full && el-s.delay < st.Entrance:
		return time.Second / 15
	case level == anim.Full && s.label != "" && st.Ellipsis:
		return dotEvery
	case s.after >= 0:
		return time.Second
	}
	return 0
}

// step returns how long what the spinner draws at el stays the same, and the
// time to draw its motion at. el is past the delay. lasts is 0 if the
// drawing changes only when something else does. at is el moved back to the
// start of the current step.
//
// Steps come at the spinner's pace. Steps shorter than a second follow the
// clock, so spinners of the same pace change together. Longer ones count
// from the spinner's start, so its time changes on whole seconds.
//
// The shimmer slides instead of moving in steps, so while there is one,
// lasts is at most the time it takes to move one cell.
func (s *Spinner) step(st *SpinnerStyles, level anim.MotionLevel, el time.Duration, method ansi.Method) (lasts, at time.Duration) {
	at = el
	if p := s.pace(st, level, el, method); p > 0 {
		into := el % p
		if p < time.Second {
			into = time.Duration(s.started.Add(el).UnixNano() % int64(p))
		}
		lasts, at = p-into, max(el-into, s.delay)
	}
	if level == anim.Full && s.label != "" && st.Shimmer > 0 && el-s.delay >= st.Entrance {
		// The band crosses the label plus its own width, because it starts
		// and ends out of sight.
		cell := st.Shimmer / time.Duration(method.StringWidth(ansi.Strip(s.label))+max(st.ShimmerWidth, 1))
		if lasts == 0 || cell < lasts {
			lasts = cell
		}
	}
	return lasts, at
}

// ellipsis returns the dots after the label, padded to three cells. With
// full motion, there's one more dot every 400ms, from none to three.
// Otherwise it returns "…".
func ellipsis(level anim.MotionLevel, el time.Duration) string {
	if level != anim.Full {
		return "…"
	}
	return [...]string{"   ", ".  ", ".. ", "..."}[int(el/dotEvery)%4]
}

// entering returns a function that reports whether part i of the spinner has
// come in, for use during its [SpinnerStyles.Entrance]. The entrance runs
// from when the spinner first shows. Parts 0 to sw-1 are the cells of the
// spin, which is sw cells wide, and the parts after them are the characters
// of the label.
//
// Parts come in one at a time in a random order. The order is shuffled from
// the start time, so it's the same each time the spinner is drawn. entering
// returns nil if there's no entrance, or once it's over.
func (s *Spinner) entering(st *SpinnerStyles, level anim.MotionLevel, el time.Duration, sw int) func(i int) bool {
	in := el - s.delay
	if st.Entrance <= 0 || level != anim.Full || !s.spinning || in >= st.Entrance {
		return nil
	}
	n := sw
	for range graphemes(ansi.Strip(s.label), ansi.GraphemeWidth) {
		n++
	}
	seed := uint64(s.started.UnixNano())            //nolint:gosec // only bits, for a seed.
	order := rand.New(rand.NewPCG(seed, 0)).Perm(n) //nolint:gosec // a shuffle, not a secret.
	arrived := int(int64(n) * int64(max(in, 0)) / int64(st.Entrance))
	return func(i int) bool { return i >= n || order[i] < arrived }
}

// pending returns the dots that stand in for a part of the spinner that
// hasn't come in yet, gw cells wide.
func pending(gw int) string { return strings.Repeat("·", max(gw, 1)) }

// arriving draws label during the entrance. Characters that have come in are
// drawn in Label, and each other one is a dim "·". in reports whether a part
// has come in, and from is the part number of the label's first character.
func arriving(st *SpinnerStyles, label string, from int, in func(i int) bool, method ansi.Method) string {
	label = ansi.Strip(label)
	var sb, run strings.Builder
	runIn := true
	flush := func() {
		if run.Len() == 0 {
			return
		}
		if runIn {
			sb.WriteString(st.Label.Render(run.String()))
		} else {
			sb.WriteString(st.Dim.Render(run.String()))
		}
		run.Reset()
	}
	i := from
	for g, gw := range graphemes(label, method) {
		here := in(i) || g == " "
		i++
		if here != runIn {
			flush()
			runIn = here
		}
		if !here {
			g = pending(gw)
		}
		run.WriteString(g)
	}
	flush()
	return sb.String()
}

// glyph draws the spin, which is sw cells wide, or what replaces it. The
// result is padded so that the label doesn't move when one replaces the
// other. During the entrance, enter reports which cells have come in, and
// the others are drawn as a dim "·".
func (s *Spinner) glyph(st *SpinnerStyles, level anim.MotionLevel, el time.Duration, sw int, enter func(int) bool, method ansi.Method) string {
	return spinGlyph(st, s.outcome, s.spinning, level, el, sw, enter, method)
}

// spinGlyph draws the frame of a spin, sw cells wide, that shows after el,
// or what replaces it. A finished spin is replaced by the mark of outcome.
// A spin that isn't spinning, or can't move because of level (see
// [SpinnerStyles.moves]), is replaced by [SpinnerStyles.Still].
func spinGlyph(st *SpinnerStyles, outcome Outcome, spinning bool, level anim.MotionLevel, el time.Duration, sw int,
	enter func(int) bool, method ansi.Method,
) string {
	w := max(sw, method.StringWidth(st.Still))
	var sb strings.Builder
	switch {
	case outcome != Running:
		m := st.mark(outcome)
		sb.WriteString(m.Style.Render(m.Glyph))
		w = max(w, method.StringWidth(m.Glyph))
		padRight(&sb, w-method.StringWidth(m.Glyph))
	case spinning && st.Spin.Len() > 0 && st.moves(level, method):
		i := st.Spin.Index(el)
		if st.Reverse {
			i = st.Spin.Len() - 1 - i
		}
		frame := st.Spin.Frame(i)
		cells(&sb, st, frame, el, enter, method)
		padRight(&sb, w-frameWidth(frame, method))
	case spinning && level == anim.Reduced && st.Blend:
		// It breathes in place, from dim to lit and back.
		lit := breathAt(el, 0.3)
		c := blend.Mix(st.Dim.GetForeground(), st.color(0, 1, el), lit)
		sb.WriteString(st.Glyph.Foreground(c).Render(st.Still))
		padRight(&sb, w-method.StringWidth(st.Still))
	default:
		sb.WriteString(st.Glyph.Render(st.Still))
		padRight(&sb, w-method.StringWidth(st.Still))
	}
	return sb.String()
}

// moves reports whether the spin may move at level. With motion reduced, only
// a spin one cell wide does: it turns in place, where a wider one moves across
// its cells.
func (s *SpinnerStyles) moves(level anim.MotionLevel, method ansi.Method) bool {
	return level == anim.Full || level == anim.Reduced && s.Spin.WidthBy(method) == 1
}

// spinPace returns how often the glyph of a running spinner changes, or 0 if it
// holds still. A spin that turns changes with each of its frames.
// If only its gradient flows, or if it breathes in place of a wide spin while
// motion is reduced, it changes 15 times a second.
func spinPace(st *SpinnerStyles, level anim.MotionLevel, method ansi.Method) time.Duration {
	moves := st.moves(level, method)
	switch {
	case moves && st.Spin.Len() > 1 && st.Spin.Every > 0:
		return st.Spin.Every
	case moves && len(st.Gradient) > 1 && st.Flow > 0, !moves && level == anim.Reduced && st.Blend:
		return time.Second / 15
	}
	return 0
}

func padRight(sb *strings.Builder, n int) {
	if n > 0 {
		sb.WriteString(strings.Repeat(" ", n))
	}
}

// cells draws a frame's cells into sb. Each cell is colored by its place in
// the gradient, if there is one, and by how lit it is. If enter is set and
// reports that a cell hasn't come in, the cell is drawn as a dim "·".
func cells(sb *strings.Builder, st *SpinnerStyles, frame []Cell, el time.Duration, enter func(int) bool, method ansi.Method) {
	for x, c := range frame {
		if c.Glyph == " " {
			sb.WriteByte(' ')
			continue
		}
		if enter != nil && !enter(x) {
			sb.WriteString(st.Dim.Render(pending(method.StringWidth(c.Glyph))))
			continue
		}
		if !st.Blend {
			sb.WriteString(st.stepped(c.Lit, x, len(frame), el).Render(c.Glyph))
			continue
		}
		fg := blend.Mix(st.Dim.GetForeground(), st.color(x, len(frame), el), c.Lit)
		sb.WriteString(st.Glyph.Foreground(fg).Render(c.Glyph))
	}
}

// stepped returns the style of a cell where colors can't be mixed, by how
// lit it is, from 0 to 1. Below 0.35 it's Dim. Above that it's Glyph, in the
// nearest color of the gradient if there is one, and bold from 0.75.
func (s *SpinnerStyles) stepped(lit float64, x, w int, el time.Duration) lipgloss.Style {
	if lit < 0.35 {
		return s.Dim
	}
	g := s.Glyph
	if len(s.Gradient) > 1 {
		g = g.Foreground(s.color(x, w, el))
	}
	if lit >= 0.75 {
		g = g.Bold(true)
	}
	return g
}

// color returns the color of cell x of w at el. Without a gradient, that's
// Glyph's color. A gradient flows across the cells over Flow, from the first
// color to the last and back.
func (s *SpinnerStyles) color(x, w int, el time.Duration) color.Color {
	n := len(s.Gradient)
	if n < 2 {
		return s.Glyph.GetForeground()
	}
	// As u goes from 0 to 1, the gradient goes from the first color to the
	// last and back, so it loops without a jump. At rest, the cells show
	// half of that, from the first color to the last.
	u := float64(x) / float64(2*max(w-1, 1))
	if s.Flow > 0 {
		ph := float64(el%s.Flow) / float64(s.Flow)
		if s.Reverse {
			ph = -ph
		}
		u += ph
	}
	u -= math.Floor(u)
	pos := u * 2 * float64(n-1) // position along the stops, there and back
	if pos > float64(n-1) {
		pos = 2*float64(n-1) - pos
	}
	return blend.At(s.Gradient, s.Blend, pos)
}

// shimmer draws label in Dull, with a band of light in Shine sweeping across
// it once each st.Shimmer. The band is ShimmerWidth cells wide. It starts
// from the left, or from the right if Reverse is set. Where colors can be
// mixed, the band fades out toward both ends. Otherwise only its middle is
// drawn, in Shine.
func shimmer(st *SpinnerStyles, label string, el time.Duration, method ansi.Method) string {
	label = ansi.Strip(label)
	width := method.StringWidth(label)
	half := float64(max(st.ShimmerWidth, 1)) / 2
	// The middle of the band goes from just before the label to just past
	// it, or the other way if reversed.
	ph := float64(el%st.Shimmer) / float64(st.Shimmer)
	if st.Reverse {
		ph = 1 - ph
	}
	center := -half + ph*(float64(width)+2*half)

	from, to := st.Dull.GetForeground(), st.Shine.GetForeground()
	var sb, dull strings.Builder
	flush := func() {
		if dull.Len() > 0 {
			sb.WriteString(st.Dull.Render(dull.String()))
			dull.Reset()
		}
	}
	x := 0
	for g, gw := range graphemes(label, method) {
		k := 1 - math.Abs(float64(x)+float64(gw)/2-center)/half
		x += gw
		f := blend.Smoothstep(k)
		if k <= 0 || !st.Blend && f <= 0.5 {
			// Outside the band, characters are collected into one run of
			// dull text.
			dull.WriteString(g)
			continue
		}
		flush()
		cs := st.Shine
		if st.Blend {
			cs = st.Dull
			if f > 0.5 {
				cs = st.Shine
			}
			cs = cs.Foreground(blend.Mix(from, to, f))
		}
		sb.WriteString(cs.Render(g))
	}
	flush()
	return sb.String()
}
