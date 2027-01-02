// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
)

// The size of a map with no limit to its room, as when a [bloom.Scroll] measures what's
// in it.
const (
	unlimited     = 1 << 15
	defaultWidth  = 60
	defaultHeight = 16
)

// Layout implements [bloom.Child]. The map fills the room it's given. The less there is,
// the more of the small items are in one tile for the rest.
//
// Layout keeps what it drew, to draw the next frame faster. It doesn't change the map
// otherwise. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	w, h := ctx.Width(), ctx.Height()
	if w >= unlimited {
		w = defaultWidth
	}
	if h >= unlimited {
		h = defaultHeight
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	st := m.styles.Ref(ctx)
	m.sync(st, w, h)
	if d, method := &m.drawn, ctx.WidthMethod(); method != d.method {
		d.method = method
		for _, s := range [...]*scene{d.scene, d.from} {
			if s != nil {
				s.texts, s.custom = nil, nil
			}
		}
	}
	s, f := m.drawn.scene, m.compose(st, m.now())
	p := &painter{
		m: m, st: st, f: f, look: m.drawn.setup.look, size: image.Pt(w, h), cur: -1, over: -1, method: m.drawn.method,
		focused: drawfocus.Visible(ctx, m.Focused(), m.focus), mixes: st.mixes(), dark: st.Page, bright: st.Glow,
	}
	if p.mixes && blend.Readable(st.Glow, color.Black, color.White) == color.White {
		p.dark, p.bright = st.Glow, st.Page
	}
	cur, first := m.cursor(s), 0
	for first < len(f.shown) && f.shown[first].of != s {
		first++
	}
	if cur >= 0 && first < len(f.shown) {
		p.cur = first + cur
	}
	if m.pointer.on && f.still {
		p.over = s.ownerAt(m.pointer.x, m.pointer.y)
	}

	node := bloom.Drawable(p).ID(m.id).On(
		on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick), on.DoubleClick(m.onDoubleClick),
		on.ScrollAt(m.onWheel),
	)
	// With the model's focus, the Root moves the focus to this node on a click, and
	// gives it keys while it has the focus. Without, the node would get keys wherever
	// the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	i := -1
	switch {
	case !f.still:
	case p.over > 0 && s.tiles[p.over].pick && m.pointer.recent:
		i = p.over
	case p.focused && !m.pointer.recent:
		i = p.cur
	}
	if i < 0 {
		return node
	}
	tip := m.tipFor(p, i)
	if tip == nil {
		return node
	}
	return bloom.Overlay(node, bloom.Layer(bloom.Box(st.Tip, tip)).
		AnchorTo(m.id, bloom.Right).AnchorIn(f.cells(s.tiles[i].r)).AnchorAlign(bloom.Center).
		Float().Inert())
}

// tipFor returns what's in the box beside tile i, or nil for none.
func (m *Model) tipFor(p *painter, i int) bloom.Child {
	s := p.f.shown[i].of
	if m.tip != nil {
		return m.tip(s.tile(i))
	}
	l, t := p.labelOf(i)
	if !l.cut {
		return nil
	}
	st, tile := p.st, s.tile(i)
	lines := []bloom.Child{bloom.Text(st.TipName.Render(t.name))}
	if up := m.names(tile.Path, tile.Rest > 0); up != "" {
		lines = append(lines, bloom.Text(st.TipPath.Render(up)))
	}
	value := t.value + " · " + percent(tile.Share)
	return bloom.Column(append(lines, bloom.Text(st.TipValue.Render(value)))...)
}

// names returns the names of the items that the one at path is in, or with rest, of
// that one too.
func (m *Model) names(path []string, rest bool) string {
	if !rest {
		path = path[:len(path)-1]
	}
	at := ref{it: m.root}
	var names []string
	for _, k := range path {
		next, ok := at.child(m.sums, k)
		if !ok {
			break
		}
		name := next.it.Text
		if name == "" {
			name = k
		}
		names, at = append(names, canvas.Sanitize(name)), next
	}
	return strings.Join(names, " › ")
}

// percent writes a share, with a digit after the point if it's small.
func percent(v float64) string {
	switch v *= 100; {
	case v > 0 && v < 0.1:
		return "<0.1%"
	case v < 10:
		return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + "%"
	}
	return strconv.Itoa(int(math.Round(v))) + "%"
}
