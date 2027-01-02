// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"image/color"
	"math"
	"time"

	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/redraw"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// glide is the highlight of the cursor's row on its way to the row the cursor
// moved to. The cursor itself is already there. Positions are in rows, so
// that half a row is a highlight shared evenly by two rows.
type glide struct {
	pos   anim.Value // where the highlight is, as of the last move
	to    int        // the cursor's row
	first int        // the first row in sight when it started
	// until is when the last frame asked for is due. It outlives the glide, so
	// that one started before then asks only for the frames after it.
	until time.Time
}

// laid is what a glide needs from the last layout, so that a move doesn't have
// to work out the styles again to find that there's no glide.
type laid struct {
	ctx   bloom.Context // for the frame on screen
	glide style.Transition
	mixes bool // whether two rows can share the highlight; see [Styles.mixes]
}

// stop puts the highlight on the cursor's row.
func (g *glide) stop() { *g = glide{until: g.until} }

// jump puts the highlight on the cursor's row, and has moves before the next
// layout be at once, because the rows may hold other items than those on
// screen. In a grid, the cursor may be in another column now, which up and down
// then keep to.
func (m *Model) jump() {
	m.glide.stop()
	m.laid = laid{}
	m.goal = -1
}

// at returns where the highlight is at now, and whether it's still moving.
func (g *glide) at(now time.Time) (float64, bool) {
	v := g.pos // a copy, because drawing doesn't change the collection
	moving := v.Advance(now)
	return v.Float(), moving
}

// startGlide starts the highlight gliding to the cursor, which has just moved
// from row from. It returns the command for the glide's frames, or nil if the
// highlight goes there at once.
func (m *Model) startGlide(from int) tea.Cmd {
	tr := m.laid.glide
	if !tr.Enabled() || !tr.Move || anim.Motion() != anim.Full || m.gridded() {
		m.glide.stop()
		return nil
	}
	now := m.now()
	was, moving := float64(from), false
	if at, ok := m.glide.at(now); ok && m.glide.to == from {
		was, moving = at, true
	}
	m.glide.stop()

	// Glide only between rows in sight, because the rows scroll to any other.
	// Don't glide far either, for example a page, or after a drag, which has
	// the pointer to follow. The frame says what's in sight, rather than the
	// last sync, because a program can move the cursor without one.
	v, ok := m.laid.ctx.Frame().List(m.listID)
	far := math.Abs(float64(m.cur) - was)
	inSight := func(j int) bool { return j >= v.First+v.Covered && j < v.First+v.Visible }
	if !ok || v.Count != m.count() || !inSight(from) || !inSight(m.cur) ||
		far > float64(v.Visible)/2 || m.held.phase == dragMoved {
		return nil
	}
	if !m.laid.mixes && far <= 1 {
		return nil // there's nothing between the two rows to show
	}

	opts := tr.Options()
	if moving {
		// It's moving already, so don't start slowly again. While a key is
		// held, it would otherwise fall further behind with each row.
		opts = append(opts, anim.Ease(anim.OutCubic))
	}
	g := &m.glide
	g.pos, g.to, g.first = anim.NewValue(was, opts...), m.cur, v.First
	g.pos.SetTarget(float64(m.cur), now)
	cmd := redraw.Frames(g.until.Sub(now), tr.Duration)
	g.until = now.Add(tr.Duration)
	return cmd
}

// mixes reports whether two rows can share the highlight of the cursor's row,
// each in a mix of its colors and the row's own.
func (st *Styles) mixes() bool {
	c := st.Cursor.GetBackground()
	if !style.HasColor(c) {
		c = st.LeadStyle.GetForeground()
	}
	return !st.Cursor.GetReverse() && blend.Mixable(c)
}

// highlight is where the highlight of the cursor's row is in one layout, in
// rows. It's below 0 when there's no cursor.
type highlight float64

// highlightAt returns where to draw the highlight, where f is the frame on
// screen.
func (m *Model) highlightAt(f *bloom.Frame) highlight {
	g, rest := &m.glide, highlight(m.cur)
	at, ok := g.at(m.now())
	if !ok {
		return rest
	}
	// If something else moved the cursor since, that move was at once. If the
	// rows weren't on screen or have scrolled since, there's no way between
	// the two rows to follow. Stop here, so that a later frame doesn't pick up
	// a glide that this one didn't show.
	if v, shown := f.List(m.listID); g.to != m.cur || !shown || v.First != g.first || m.offsetIn(f, 1) != g.first {
		g.stop()
		return rest
	}
	to := float64(g.to)
	switch {
	case m.laid.mixes:
		// A curve can go past its end, but the rows don't.
		return highlight(min(max(at, 0), float64(m.count()-1)))
	case at < to:
		// Whole rows go to the next row at once, rather than once the
		// highlight is halfway there.
		return highlight(math.Floor(at) + 1)
	case at > to:
		return highlight(math.Ceil(at) - 1)
	}
	return rest
}

// on returns how much of the highlight is on row j, from 0 to 1.
func (h highlight) on(j int) float64 {
	return max(1-math.Abs(float64(h)-float64(j)), 0)
}

// passing draws a row that has part of the highlight. It draws row, and
// mixes t of lit into it, which is the same row with all of the highlight.
// Only row takes input.
func passing(row, lit bloom.Child, t float64) bloom.Child {
	const all = 1 << 16 // more than there is, so the layer is as big as the row
	return bloom.Overlay(row, bloom.Layer(lit).Size(all, all).Inert().Transition(t, mix{}))
}

// mix is an effect that mixes a node's colors into those of what's beneath it.
// A glyph that is only in one of the two fades with it, such as the cursor's
// lead. [bloomfx.dev/bloom/fx.Fade] fades every glyph out and in again, which
// makes text that is the same in both blink.
type mix struct{}

// Rowwise implements [bloomfx.dev/bloom/fx.RowwiseEffect].
func (mix) Rowwise() bool { return true }

// Apply implements [bloomfx.dev/bloom/fx.Effect].
func (mix) Apply(s *canvas.Surface, t float64) {
	between := func(a, b color.Color) color.Color {
		switch {
		case blend.Mixable(a, b):
			return s.Mix(a, b, t)
		case t < 0.5:
			return a
		}
		return b
	}
	for at, c := range s.Cells() {
		under := s.Under(at.X, at.Y)
		if under == nil || under.Width != c.Width {
			// Don't break a wide glyph, by drawing one row or the other here.
			if t < 0.5 {
				s.Hide(at.X, at.Y)
			}
			continue
		}
		noneUnder, none := blank(under), blank(c)
		bg := s.Bg(under)
		if c.Style.Bg != nil {
			bg = between(bg, c.Style.Bg)
		}
		fgUnder, fgLit := s.Fg(under), s.Fg(c)
		out, fg := *c, between(fgUnder, fgLit)
		switch {
		case noneUnder && !none:
			fg = between(s.Bg(under), fgLit)
		case none && !noneUnder:
			out, fg = *under, between(fgUnder, bg)
		default:
			if t < 0.5 {
				out = *under
			}
			if blend.Mixable(fgUnder, fgLit, bg) {
				fg = blend.Ink(fgUnder, fgLit, fg, bg)
			}
		}
		out.Style.Fg, out.Style.Bg = fg, nil
		if under.Style.Bg != nil || c.Style.Bg != nil {
			out.Style.Bg = bg
		}
		*c = out
	}
}

// blank reports whether c has no glyph.
func blank(c *uv.Cell) bool { return c.Content == "" || c.Content == " " }
