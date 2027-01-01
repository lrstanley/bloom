// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/decode"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Sizing is how large a [Picture] is in the room it has.
type Sizing uint8

const (
	// Fit shows all of the image, as large as there's room for. A small image
	// stays small: up to twice its own size, or with half blocks, up to one of
	// their pixels for each of its own.
	Fit Sizing = iota
	// Natural shows all of the image at its own size, a pixel of it to a pixel
	// of the screen, or smaller if there's no room for that.
	Natural
	// Fill stretches the image to all of the room.
	Fill
	// Crop makes the image cover all of the room, and cuts off what sticks out.
	Crop
)

var sizingNames = [...]string{"fit", "natural", "fill", "crop"}

// String returns the sizing's name, such as "fit".
func (s Sizing) String() string {
	if int(s) < len(sizingNames) {
		return sizingNames[s]
	}
	return "sizing(" + strconv.Itoa(int(s)) + ")"
}

// Picture is an image with a text that stands in for it, and optionally
// a caption. Make one with [New], or with a [Loader] to read it from a file once
// it's in sight.
type Picture struct {
	id, thumbID, viewID bloom.ID // of its own node, and those in Thumbnails and a Viewer

	alt, caption string
	sizing       Sizing
	limit        bloom.Size // from Max; 0 for no limit
	halfBlocks   bool
	styles       styled.Styles[Styles]

	img  image.Image // nil until it's read
	size image.Point // of the whole image, in pixels; zero if it isn't known

	// The rest is for a picture of a Loader. img is the image with its sides
	// divided by factor, which is 0 until it's read. wants are where the picture
	// was laid out since the loader last looked, if that needs more of it.
	loader  *Loader
	read    func(ctx context.Context) (image.Image, error)
	factor  int
	err     error
	reading bool
	seq     int  // changes when what is being read is no longer wanted
	partial bool // whether the loader counts it as not read in full
	wants   []want
}

// want is a node that shows a picture, box pixels large. A side of box that is 0
// has no limit. cover is whether the picture covers the box, or fits in it.
type want struct {
	id    bloom.ID
	box   image.Point
	cover bool
}

// New returns a picture that shows img. Don't change img afterwards.
func New(img image.Image) *Picture {
	p := &Picture{styles: styled.New(DefaultStyles)}
	return p.SetID(bloom.NewID("picture")).SetImage(img)
}

// ID returns the picture's ID, which is the ID of its node in the frame.
func (p *Picture) ID() bloom.ID { return p.id }

// SetID replaces the ID that [New] made.
func (p *Picture) SetID(id bloom.ID) *Picture {
	p.id, p.thumbID, p.viewID = id, id.Sub("thumbnail"), id.Sub("viewer")
	return p
}

// SetImage shows img instead of what the picture showed. A picture of a
// [Loader] is no longer read from its file.
func (p *Picture) SetImage(img image.Image) *Picture {
	if p.loader != nil {
		p.read = nil
		p.seq++
		p.loader.count(p)
		p.loader = nil
	}
	p.img, p.size, p.err = img, image.Point{}, nil
	if img != nil {
		p.size = img.Bounds().Size()
	}
	return p
}

// Image returns the image, or nil if it hasn't been read, or was only read for
// a [Viewer] that now shows another. An image that was read by a [Loader] can be
// smaller than the one in the file.
func (p *Picture) Image() image.Image { return p.img }

// Err returns why the picture couldn't be read, or nil.
func (p *Picture) Err() error { return p.err }

// Alt sets the text that says what the picture shows. It takes the picture's
// place where the terminal can't draw it, and until it's read. A picture that a
// [Loader] opened has the name of its file.
func (p *Picture) Alt(s string) *Picture { p.alt = s; return p }

// AltText returns the text that [Picture.Alt] set, or else one with the picture's
// size, such as "Image, 640 × 480". A program can show it in place of the picture,
// for example for a user who wants no pictures.
func (p *Picture) AltText() string {
	switch {
	case p.alt != "":
		return p.alt
	case p.size != image.Point{}:
		return fmt.Sprintf("Image, %d × %d", p.size.X, p.size.Y)
	}
	return "Image"
}

// Caption sets a line that goes under the picture. It's cut if it doesn't fit.
func (p *Picture) Caption(s string) *Picture { p.caption = s; return p }

// Sizing sets how large the picture is in the room it has. The default is [Fit].
func (p *Picture) Sizing(s Sizing) *Picture { p.sizing = s; return p }

// Max sets the most cells that the picture takes, with its caption. Zero leaves
// that side to the layout.
func (p *Picture) Max(w, h int) *Picture { p.limit = bloom.Size{W: w, H: h}; return p }

// Pixels sets the size of an image that a [Loader] hasn't read yet, for a
// program that knows it. The picture then has the right room from the start,
// and what's around it doesn't move once it's read.
func (p *Picture) Pixels(w, h int) *Picture {
	if p.img == nil {
		p.size = image.Pt(w, h)
	}
	return p
}

// HalfBlocks sets whether to draw the picture with half blocks even if the
// terminal can draw images. Effects, such as a fade, then work on it (see
// [bloom.Picture]).
func (p *Picture) HalfBlocks(on bool) *Picture { p.halfBlocks = on; return p }

// Reload reads the picture from its file again, once it's in sight, for example
// because the file changed, or couldn't be read. The old image shows until then.
// It does nothing for a picture that isn't from a [Loader].
func (p *Picture) Reload() {
	if p.loader != nil {
		p.factor, p.err = 0, nil
		p.seq++
		p.loader.count(p)
	}
}

// Styles sets how the picture's texts look, whatever the theme.
func (p *Picture) Styles(s Styles) *Picture { p.styles.Set(s); return p }

// StylesFunc sets fn to return the styles for the theme and layer the picture is
// drawn on (see [bloom.Context.Theme]).
func (p *Picture) StylesFunc(fn func(sc style.Scope) Styles) *Picture { p.styles.Func(fn); return p }

// CanDraw reports whether the terminal can show pictures in a layout of ctx. If
// it can't draw images, it needs more than 16 colors for half blocks to be
// recognizable. A picture shows its [Picture.Alt] text otherwise.
func (p *Picture) CanDraw(ctx bloom.Context) bool {
	s := p.support(ctx)
	return s.Depth <= style.Depth256 || s.Protocol != tea.ImageProtocolHalfBlocks
}

// support returns how the picture is drawn in a layout of ctx.
func (p *Picture) support(ctx bloom.Context) bloom.ImageSupport {
	s := ctx.ImageSupport()
	if p.halfBlocks {
		s.Protocol = tea.ImageProtocolHalfBlocks
	}
	return s
}

// Layout implements [bloom.Child]. The picture is in the middle of its room,
// with its caption under it.
func (p *Picture) Layout(ctx bloom.Context) bloom.Child {
	st := p.styles.Ref(ctx)
	room := bloom.Size{W: ctx.Width(), H: ctx.Height()}
	if p.limit.W > 0 {
		room.W = min(room.W, p.limit.W)
	}
	if p.limit.H > 0 {
		room.H = min(room.H, p.limit.H)
	}
	if p.caption == "" || room.H < 2 {
		return bloom.Centered(p.body(ctx, st, p.id, p.sizing, room))
	}
	room.H--
	return bloom.Centered(bloom.Column(
		bloom.Auto(bloom.Centered(p.body(ctx, st, p.id, p.sizing, room))),
		bloom.Fixed(1, bloom.Centered(bloom.Text(p.caption).Style(st.Caption).Truncate())),
	))
}

// body returns the picture without its caption, or what stands in for it. It's
// as large as it is in room, and its node has the given ID.
func (p *Picture) body(ctx bloom.Context, st *Styles, id bloom.ID, sizing Sizing, room bloom.Size) bloom.Child {
	if !p.CanDraw(ctx) {
		return p.standIn(st, id, sizing, room, "", false)
	}
	s := p.support(ctx)
	size := sizeIn(s, sizing, p.size, room)
	need := size
	if p.size == (image.Point{}) {
		need = room
	}
	p.want(want{id, pixelsOf(s, need), sizing == Crop || sizing == Fill})
	if p.img == nil {
		if p.size != (image.Point{}) {
			room, sizing = size, Fill // it's as large as the picture will be
		}
		if p.err != nil {
			return p.standIn(st, id, sizing, room, reason(p.err), true)
		}
		note := ""
		if p.read != nil {
			note = "Loading…"
		}
		return p.standIn(st, id, sizing, room, note, false)
	}
	fit := tea.FitContain
	switch sizing {
	case Fill:
		fit = tea.FitStretch
	case Crop:
		fit = tea.FitCover
	case Fit, Natural:
	}
	return sized(id, size, bloom.Drawable(bloom.Picture{Image: p.img, Fit: fit, HalfBlocks: p.halfBlocks}))
}

// lacks reports whether more of the picture can be read than has been, and w needs
// that.
func (p *Picture) lacks(w want) bool {
	return p.partial && (p.factor == 0 || decode.Factor(p.size, w.box, w.cover) < p.factor)
}

// inSight reports whether a node shows the picture in f.
func (p *Picture) inSight(f *bloom.Frame) bool {
	return slices.ContainsFunc([]bloom.ID{p.id, p.thumbID, p.viewID}, func(id bloom.ID) bool {
		_, ok := f.Rect(id)
		return ok
	})
}

// want has the loader read the picture for w, if its node is in sight, and if
// what's been read of it isn't enough.
func (p *Picture) want(w want) {
	if !p.lacks(w) {
		return
	}
	// A node can be laid out more than once for a frame. The last one counts.
	if i := slices.IndexFunc(p.wants, func(o want) bool { return o.id == w.id }); i >= 0 {
		p.wants[i] = w
	} else {
		p.wants = append(p.wants, w)
	}
	p.loader.laid(p)
}

// standIn returns what shows where the picture would be: its text, and note under
// it. In a room that it needn't fill, it's only as large as it has to be.
func (p *Picture) standIn(st *Styles, id bloom.ID, sizing Sizing, room bloom.Size, note string, failed bool) bloom.Child {
	alt := p.alt
	if alt == "" && note == "" {
		alt = p.AltText()
	}
	fills := sizing == Fill || sizing == Crop
	frame := st.Placeholder
	if room.H < frame.GetVerticalFrameSize()+1 || room.W < frame.GetHorizontalFrameSize()+3 {
		frame = lipgloss.NewStyle() // there's only room for the text
	}
	line := func(text string, look lipgloss.Style) bloom.Child {
		return bloom.Auto(bloom.Centered(bloom.Text(text).Style(look).Truncate()))
	}
	var lines []bloom.Child
	if alt != "" {
		lines = append(lines, line(alt, st.Alt))
	}
	tight := room.H-frame.GetVerticalFrameSize() <= 1
	look := st.Note
	if failed {
		look = st.Error
		if tight {
			lines = nil // why it doesn't show is more important than what it is
		}
	}
	if note != "" && (!tight || len(lines) == 0) {
		lines = append(lines, line(note, look))
	}
	text := bloom.Column(lines...)
	if fills && room.W < unbounded && room.H < unbounded {
		return sized(id, room, bloom.Box(frame, bloom.Centered(text)))
	}
	return bloom.Box(frame, text).ID(id)
}

// unbounded is the size from which the room of a layout has no limit, such as
// when a [bloom.Scroll] measures what's in it.
const unbounded = 1 << 15

// sized returns child at exactly size, in a node with the given ID.
func sized(id bloom.ID, size bloom.Size, child bloom.Child) bloom.Child {
	return bloom.Row(bloom.Fixed(size.W, bloom.Column(bloom.Fixed(size.H, child)))).ID(id)
}

// pixelsOf returns the size of a box in pixels of the screen, with a side of 0 if
// it has no limit.
func pixelsOf(s bloom.ImageSupport, box bloom.Size) image.Point {
	var out image.Point
	if box.W < unbounded {
		out.X = max(box.W*s.CellWidth, 1)
	}
	if box.H < unbounded {
		out.Y = max(box.H*s.CellHeight, 1)
	}
	return out
}

// upscale returns how many pixels of the screen a pixel of an image covers at
// most, unless the user zooms in.
func upscale(s bloom.ImageSupport) float64 {
	if s.Protocol == tea.ImageProtocolHalfBlocks {
		return max(min(float64(s.CellWidth), float64(s.CellHeight)/2), 1)
	}
	return 2
}

// scaleIn returns how large an image of px pixels can be shown whole in a room, as
// how many pixels of the screen one of its pixels covers. It's infinite in a room
// without limits.
func scaleIn(s bloom.ImageSupport, px image.Point, room bloom.Size) float64 {
	scale, box := math.Inf(1), pixelsOf(s, room)
	if box.X > 0 {
		scale = float64(box.X) / float64(px.X)
	}
	if box.Y > 0 {
		scale = min(scale, float64(box.Y)/float64(px.Y))
	}
	return scale
}

// sizeIn returns how many cells an image of px pixels takes in a room.
func sizeIn(s bloom.ImageSupport, sizing Sizing, px image.Point, room bloom.Size) bloom.Size {
	wide, tall := room.W < unbounded, room.H < unbounded
	if (sizing == Fill || sizing == Crop) && wide && tall {
		return room
	}
	if px.X <= 0 || px.Y <= 0 {
		return bloom.Size{}
	}
	scale := scaleIn(s, px, room)
	switch {
	case sizing == Natural || !wide && !tall:
		scale = min(scale, 1)
	case sizing == Fit:
		scale = min(scale, upscale(s))
	}
	return cellsOf(s, px, scale, room)
}

// cellsOf returns how many cells an image of px pixels takes at a scale, and no
// more than room has.
func cellsOf(s bloom.ImageSupport, px image.Point, scale float64, room bloom.Size) bloom.Size {
	cells := func(n, cell, most int) int {
		return min(max(int(math.Round(float64(n)*scale/float64(cell))), 1), most)
	}
	return bloom.Size{W: cells(px.X, s.CellWidth, room.W), H: cells(px.Y, s.CellHeight, room.H)}
}
