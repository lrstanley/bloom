// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"image"
	"image/color"
	"math"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	uv "github.com/charmbracelet/ultraviolet"
)

// frameKey is all that the pixels of a frame depend on.
type frameKey struct {
	rev      int
	at       float64
	w, h     int // in cells
	hole     image.Rectangle
	clearing int
}

// view is the scene at one moment. It's a plain value, so that bloom can tell whether it has
// to be drawn again.
type view struct {
	b    *Backdrop
	inks *inks
	key  frameKey // without a size
}

// layout returns the scene as it is now, fading out around hole.
func (b *Backdrop) layout(ctx bloom.Context, hole image.Rectangle) view {
	st := b.styles.In(ctx)
	if len(st.Colors) == 0 {
		st.Depth = style.DepthNone
	}
	b.clock.laidOut()
	if b.inks == nil || !b.inks.of(&st) {
		b.inks = newInks(&st)
	}
	key := frameKey{rev: b.rev, at: b.time(b.level())}
	if !hole.Empty() && b.clearing > 0 {
		key.hole, key.clearing = hole, b.clearing
	}
	return view{b: b, inks: b.inks, key: key}
}

// Changed implements [bloom.Incremental].
func (v view) Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle {
	if prev == uv.Drawable(v) {
		return uv.Rectangle{}
	}
	return area
}

// Draw implements [uv.Drawable].
func (v view) Draw(scr uv.Screen, area uv.Rectangle) {
	if area.Empty() {
		return
	}
	v.key.w, v.key.h = area.Dx(), area.Dy()
	f := &v.b.px
	if v.b.drawn != v.key {
		v.b.paint(v.key)
		v.b.drawn = v.key
	}
	switch {
	case len(f.glyphs) > 0:
		v.cells(scr, area, func(i int, top, _ light) uv.Cell {
			if f.glyphs[i] == "" {
				return uv.Cell{}
			}
			return v.inks.glyph(f.glyphs[i], top)
		})
	case v.inks.depth == style.DepthNone:
		v.cells(scr, area, func(_ int, top, under light) uv.Cell { return shade(top, under) })
	default:
		bloom.Pixmap{At: func(x, y, w, _ int) color.Color { return v.inks.at(f.px[y*w+x], x, y) }}.Draw(scr, area)
	}
}

// paint works out the pixels of a frame.
func (b *Backdrop) paint(k frameKey) {
	f := &b.px
	f.reset(k.w, 2*k.h)
	if b.field == nil {
		b.scene.spec().draw(f, k.at, b.seed)
	} else {
		for y := range f.h {
			for x := range f.w {
				amount, hue := b.field(x, y, f.w, f.h, k.at)
				f.px[y*f.w+x] = light{amount: float32(clamp(amount)), hue: float32(clamp(hue))}
			}
		}
	}
	if k.clearing > 0 {
		f.clear(k.hole, float64(k.clearing))
	}
}

// clear fades out what's in hole, which is in cells, and up to r pixels around it.
func (f *field) clear(hole image.Rectangle, r float64) {
	hole.Min.Y, hole.Max.Y = 2*hole.Min.Y, 2*hole.Max.Y
	near := hole.Inset(-int(r)).Intersect(image.Rect(0, 0, f.w, f.h))
	for y := near.Min.Y; y < near.Max.Y; y++ {
		dy := float64(max(hole.Min.Y-y, y-hole.Max.Y+1, 0))
		for x := near.Min.X; x < near.Max.X; x++ {
			dx := float64(max(hole.Min.X-x, x-hole.Max.X+1, 0))
			// The pixel right beside the hole is dark too, or it would touch the text.
			f.px[y*f.w+x].amount *= float32(blend.Smoothstep((math.Sqrt(dx*dx+dy*dy) - 1) / max(r-1, 1)))
		}
	}
}

// cells draws the cells that cell returns for the two pixels in each, where i is the number of
// the cell. One without content is left as it is.
func (v view) cells(scr uv.Screen, area uv.Rectangle, cell func(i int, top, under light) uv.Cell) {
	f, vis := &v.b.px, area
	if s, ok := scr.(interface{ Visible() image.Rectangle }); ok {
		vis = vis.Intersect(s.Visible())
	}
	var c uv.Cell // one for all, because it escapes
	for cy := vis.Min.Y; cy < vis.Max.Y; cy++ {
		y := cy - area.Min.Y
		for cx := vis.Min.X; cx < vis.Max.X; cx++ {
			x := cx - area.Min.X
			c = cell(y*f.w+x, f.px[2*y*f.w+x], f.px[(2*y+1)*f.w+x])
			if c.Content == "" {
				continue
			}
			if on := scr.CellAt(cx, cy); on != nil {
				c.Style.Bg = on.Style.Bg
			}
			scr.SetCell(cx, cy, &c)
		}
	}
}

// shades are the characters for more and more light, without colors.
var shades = [...]string{"", ".", ":", "-", "=", "+", "*", "#", "%", "@"}

// shade returns the character for the light of two pixels.
func shade(top, under light) uv.Cell {
	// One of them alone, such as a star, counts for more than half.
	a := (2*max(top.amount, under.amount) + min(top.amount, under.amount)) / 3
	i := int(clamp(float64(a)) * (float64(len(shades)) - 0.01))
	return uv.Cell{Content: shades[i], Width: 1}
}

// hues is how many colors there are along [Styles.Colors].
const hues = 24

// inks turns light into colors. They're all made once for a theme, so that none are made for a
// frame. As there are only so many of them, a pixel that hardly changes keeps its color, and
// isn't sent to the terminal again.
type inks struct {
	colors   []color.Color
	page     color.Color
	strength float64
	depth    style.Depth

	mixed  []color.Color // levels for each hue, or nil if they can't be mixed
	levels int
}

// of reports whether k was made for st.
func (k *inks) of(st *Styles) bool {
	return k.strength == st.Strength && k.depth == st.Depth && blend.Same(k.page, st.Page) &&
		slices.EqualFunc(k.colors, st.Colors, blend.Same)
}

func newInks(st *Styles) *inks {
	k := &inks{colors: slices.Clone(st.Colors), page: st.Page, strength: st.Strength, depth: st.Depth}
	if k.depth > style.Depth256 || !blend.Mixable(append(k.colors, k.page)...) {
		return k
	}
	k.levels = 56
	if k.depth == style.Depth256 {
		k.levels = 14 // there are few dark colors, and they're dithered
	}
	k.mixed = make([]color.Color, 0, hues*k.levels)
	along := blend.Along(k.colors)
	pr, pg, pb, _ := k.page.RGBA()
	for h := range hues {
		r, g, b, _ := along(float64(h) / (hues - 1)).RGBA()
		for l := range k.levels {
			t := float64(l) / float64(k.levels-1)
			mix := func(a, b uint32) uint8 { return uint8(lerp(float64(a), float64(b), t)/0x101 + 0.5) }
			k.mixed = append(k.mixed, color.RGBA{R: mix(pr, r), G: mix(pg, g), B: mix(pb, b), A: 0xff})
		}
	}
	return k
}

// threshold is where a pixel turns from one color to the next, for ordered dithering.
func threshold(x, y int) float64 {
	return (float64([16]uint8{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}[y&3<<2|x&3]) + 0.5) / 16
}

// at returns the color of the pixel at x, y, or nil if there's no light.
func (k *inks) at(l light, x, y int) color.Color {
	if l.amount <= 0 {
		return nil
	}
	amount, hue, round := clamp(float64(l.amount))*k.strength, clamp(float64(l.hue)), 0.5
	if k.mixed == nil {
		round = threshold(x, y)
		if amount < round {
			return nil
		}
		return k.colors[int(hue*float64(len(k.colors)-1)+round)]
	}
	if k.depth == style.Depth256 {
		round = threshold(x, y)
	}
	level := int(amount*float64(k.levels-1) + round)
	if level == 0 {
		return nil
	}
	return k.mixed[int(hue*(hues-1)+0.5)*k.levels+level]
}

// glyph returns the cell of a glyph. Where its color can't be mixed, one with little light is
// faint, and the brightest are bold.
func (k *inks) glyph(g string, l light) uv.Cell {
	c := uv.Cell{Content: g, Width: 1}
	amount, hue := clamp(float64(l.amount))*k.strength, clamp(float64(l.hue))
	switch {
	case k.mixed != nil:
		level := int(amount*float64(k.levels-1) + 0.5)
		if level < 2 {
			return uv.Cell{} // it can't be seen
		}
		c.Style.Fg = k.mixed[int(hue*(hues-1)+0.5)*k.levels+level]
		return c
	case amount < 0.08:
		return uv.Cell{}
	case amount < 0.35:
		c.Style.Attrs = uv.AttrFaint
	case hue > 0.5:
		c.Style.Attrs = uv.AttrBold
	}
	if k.depth != style.DepthNone {
		// Body text has no color with 16 colors, and would be drawn as black if it were set.
		if fg := k.colors[int(hue*float64(len(k.colors)-1)+0.5)]; style.HasColor(fg) {
			c.Style.Fg = fg
		}
	}
	return c
}
