// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image"
	"image/color"
	"math"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/redraw"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// edge is how many rows fade at the top and the bottom.
	edge = 3
	// fades is how far the outermost one does. It can still be read.
	fades = 0.6
	// glows is how many of the newest characters glow.
	glows = 14
	// slides is how far to the side a message starts when it slides in.
	slides = 6
	// coming is how many messages can come in at once.
	coming = 4
)

// light is everything that happens to what's in sight after it was drawn. It compares equal
// to another that does the same, so that a frame in which nothing changed isn't drawn again.
type light struct {
	// page is what the rows at the top and the bottom fade into. above and below are how
	// many more rows there are, up to [edge].
	page         color.Color
	above, below int

	// enter are the messages that are coming in.
	enter [coming]entering

	// cursor goes after the text on row at, which starts in column from. What's before it
	// glows.
	cursor uv.Cell
	at     int
	from   int
	glow   color.Color
}

// entering is a message that's coming in: its rows, how far it has come, and how many columns
// it has to go.
type entering struct {
	from, to int
	t        float64
	slide    int
}

func (l light) does() bool { return l != light{at: l.at, from: l.from} }

// light returns what happens to what's in sight now.
func (m *Model) light() light {
	l, st := &m.laid, m.laid.st
	out := light{at: -1}
	if m.opts.Edges && blend.Mixable(st.Page) && l.h >= 3*edge && m.motion() != anim.Off {
		out.page = st.Page
		if out.above = min(l.cut, edge); l.first > 0 {
			out.above = edge
		}
		if out.below = min(l.behind, edge); m.follow {
			out.below = 0
		}
	}
	now := m.now()
	if m.comes(now) {
		n := 0
		for u := l.first; u <= l.last && n < coming; u++ {
			e := m.units[u].e
			t := redraw.Progress(st.Enter, e.born, now)
			if t >= 1 || u > l.first && m.units[u-1].e == e {
				continue
			}
			from := m.rowOf(u)
			to := m.rowOf(min(e.end(), l.last) + 1)
			in := entering{from: max(from, 0), to: min(to, l.h), t: t}
			if m.opts.Effects == Lively && st.Enter.Move && m.motion() == anim.Full {
				if in.slide = int(float64(slides)*(1-t) + 0.5); e.role != User {
					in.slide = -in.slide
				}
			}
			out.enter[n] = in
			n++
		}
	}
	if e := m.writing(); e != nil && st.Cursor.Text != "" {
		u := e.first + len(e.parts)
		if row := m.rowOf(u+1) - 1; u >= l.first && u <= l.last && row < l.h && m.rows(u) > 0 {
			if c := canvas.Parse(st.Cursor.Style.Render(st.Cursor.Text), m.method).CellAt(0, 0); c != nil {
				out.cursor, out.at = *c, row
				r := m.roleOf(e)
				out.from = r.railWidth(m.method) + r.Panel.GetPaddingLeft()
				if m.opts.Effects == Lively && m.smooth() {
					out.glow = st.Glow
				}
			}
		}
	}
	return out
}

// rowOf returns which row in sight a unit starts on. It can be one that's out of sight.
func (m *Model) rowOf(u int) int { return m.tall.above(u) - m.top() }

// writing returns the last message, if a text in it is being written.
func (m *Model) writing() *Entry {
	if m.open == 0 || len(m.entries) == 0 {
		return nil
	}
	e := m.entries[len(m.entries)-1]
	if p := e.last(); !e.open || p == nil || p.kind != textPart || !p.tail {
		return nil
	}
	return e
}

// comes reports whether a message is coming in.
func (m *Model) comes(now time.Time) bool {
	st := m.laid.st
	return st != nil && m.opts.Effects > Still && st.Enter.Enabled() && !m.born.IsZero() &&
		now.Before(m.born.Add(st.Enter.Duration)) && m.motion() != anim.Off
}

// Apply implements [fx.Effect].
func (l light) Apply(s *canvas.Surface, _ float64) {
	if l.cursor.Width > 0 {
		l.write(s)
	}
	for _, in := range l.enter {
		if in.from < in.to {
			r := image.Rect(0, in.from, s.Width(), in.to)
			s.Move(r, image.Pt(in.slide, 0))
			fx.Fade{}.Apply(s.Sub(r), in.t)
		}
	}
	for i := range edge {
		if n := l.above - i; n > 0 {
			l.fade(s, i, float64(n)*fades/edge)
		}
		if n := l.below - i; n > 0 {
			l.fade(s, s.Height()-1-i, float64(n)*fades/edge)
		}
	}
}

// fade has row y fade into the page.
func (l light) fade(s *canvas.Surface, y int, t float64) {
	for x := range s.Width() {
		c := s.Cell(x, y)
		if c == nil || c.Width == 0 {
			continue
		}
		c.Style.Fg = s.Mix(s.Fg(c), l.page, t)
		if c.Style.Bg != nil {
			c.Style.Bg = s.Mix(c.Style.Bg, l.page, t)
		}
	}
}

// write draws the cursor after the last character on its row, and has the newest ones glow.
func (l light) write(s *canvas.Surface) {
	if l.at < 0 || l.at >= s.Height() {
		return
	}
	last := l.from - 1
	for x := s.Width() - 1; x >= l.from; x-- {
		if c := s.Cell(x, l.at); c != nil && c.Width > 0 && c.Content != " " && c.Content != "" {
			last = x + c.Width - 1
			break
		}
	}
	if l.glow != nil {
		for i := range glows {
			x := last - i
			if x < l.from {
				break
			}
			if c := s.Cell(x, l.at); c != nil && c.Width > 0 {
				c.Style.Fg = s.Mix(s.Fg(c), l.glow, 1-float64(i)/glows)
			}
		}
	}
	if at := last + 1; at < s.Width() {
		c := l.cursor
		if was := s.Cell(at, l.at); was != nil && c.Style.Bg == nil {
			c.Style.Bg = was.Style.Bg
		}
		s.Set(at, l.at, &c)
	}
}

// shine has light run over a label once. Unlike [fx.Shimmer], it leaves what's behind it dark.
type shine struct{ color color.Color }

// Apply implements [fx.Effect].
func (e shine) Apply(s *canvas.Surface, t float64) {
	const half = 5.0
	// It starts and ends out of sight, and rests there for a moment.
	at := -half + t*1.4*(float64(s.Width())+2*half)
	for p, c := range s.Cells() {
		if d := math.Abs(float64(p.X) - at); d < half && c.Width > 0 {
			c.Style.Fg = s.Mix(s.Fg(c), e.color, 1-d/half)
		}
	}
}

// Rowwise implements [fx.RowwiseEffect].
func (shine) Rowwise() bool { return true }
