// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"image/color"
	"reflect"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom/internal/halfblock"
	"bloomfx.dev/bloom/internal/memo"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Picture is an image shown in a layout. Place one with [Image], or with
// [Drawable] to set more than its Image.
//
// If the terminal can draw images (with Kitty graphics, iTerm2 images, or
// Sixel), it draws the picture itself. The node's own cells are then blank,
// and the [tea.View] of [Root.View] lists the picture in its Images. In any
// other terminal, bloom draws the picture with half blocks, two pixels to a
// cell.
//
// A picture drawn by the terminal still follows the layout. It's clipped to
// what it's in, such as a scroll, it moves with effects that move all of its
// layer or box, such as a slide, and whatever is drawn over it, such as
// a dialog, covers it. Its pixels are
// out of bloom's reach, however:
//
//   - Effects that change colors don't change it. It stays bright beneath a
//     dimmed backdrop, and a [bloomfx.dev/bloom/fx.Fade] shows it from halfway
//     on.
//   - It disappears as soon as the layer it's in starts to leave.
//   - It's drawn with half blocks while what covers it leaves too many separate
//     parts of it in sight, for example during a dissolve.
//
// Half blocks are ordinary cells, so effects work on them as on text. Set
// HalfBlocks to always use them. They're also what a layout drawn as a string
// has, for example by [Render].
//
// The natural size of a picture is one pixel of the image to a pixel of the
// screen, however it's drawn, and smaller if there's no room for that. It
// needs the size of a cell, which the terminal reports with a
// [tea.ImageSupportMsg]. Until then, a cell is taken to be 10×20 pixels.
// Bubble Tea asks the terminal once there's an image in the view. Return
// [tea.RequestImageSupport] from Init to ask sooner, so that the layout
// doesn't change with the answer.
type Picture struct {
	// Image is the picture to show. Nothing is drawn if it's nil.
	//
	// It's recognized by its value, so changing its pixels doesn't change
	// what's on screen. Use a new image for that, or set Key.
	Image image.Image

	// Key, if set, identifies the picture instead of the value of Image. Set
	// it when each layout makes a new value for the same picture, for example
	// with SubImage. A picture that isn't recognized is sent to the terminal
	// again every frame.
	Key string

	// Fit is how the picture fills the node. The zero value is
	// [tea.FitContain], which shows all of it.
	Fit tea.Fit

	// HalfBlocks draws the picture with half blocks even if the terminal can
	// draw images, for example for one that fades in, or is behind a dimmed
	// backdrop.
	HalfBlocks bool
}

// Image returns a node that shows img. See [Picture] for how it's drawn, and
// for its natural size. In a slot of another size, img is made as large as
// fits, in the middle.
//
// Example:
//
//	bloom.Row(bloom.Fixed(24, bloom.Image(m.photo)), bloom.Fill(m.details))
func Image(img image.Image) DrawableNode { return Drawable(Picture{Image: img}) }

// Draw implements [uv.Drawable]. It draws the picture with half blocks. A
// [Root] doesn't call it for a picture that the terminal can draw.
func (p Picture) Draw(scr uv.Screen, area uv.Rectangle) {
	if p.Image == nil {
		return
	}
	s := defaultImageSupport
	drawBlocks(scr, area, halfblock.Scale(p.Image, p.Fit, area.Dx(), area.Dy(), s.CellWidth, s.CellHeight))
}

// Measure implements [Measurer]. It returns the picture's natural size for
// cells of 10×20 pixels. In a [Root], the size of the terminal's cells is
// used instead.
func (p Picture) Measure(avail Size) Size { return p.measure(avail, defaultImageSupport) }

func (p Picture) measure(avail Size, s ImageSupport) Size {
	size := s.ImageSize(p.Image, 0, 0)
	if size.W > avail.W {
		size = s.ImageSize(p.Image, avail.W, 0)
	}
	if size.H > avail.H {
		size = s.ImageSize(p.Image, 0, avail.H)
	}
	return size
}

// pictureID tells pictures apart. Equal ones look the same.
type pictureID struct {
	key        string
	img        image.Image // nil with a key
	fit        tea.Fit
	halfBlocks bool
}

// id returns what p is recognized by, and whether it can be.
func (p Picture) id() (id pictureID, ok bool) {
	id = pictureID{key: p.Key, fit: p.Fit, halfBlocks: p.HalfBlocks}
	if p.Key != "" || p.Image == nil {
		return id, true
	}
	// Comparing with == panics for a type that can be compared but holds a
	// value that can't, such as a struct around an image.Image. Most images are
	// pointers, for which the full check would only allocate.
	if reflect.TypeOf(p.Image).Kind() != reflect.Pointer && !reflect.ValueOf(p.Image).Comparable() {
		return id, false
	}
	id.img = p.Image
	return id, true
}

// same reports whether p and q look the same.
func (p Picture) same(q Picture) bool {
	a, okA := p.id()
	b, okB := q.id()
	return okA && okB && a == b
}

// ImageSupport is how pictures are drawn, for components that adapt to it. Get
// it from [Context.ImageSupport], or in Update from [Root.ImageSupport].
type ImageSupport struct {
	// Protocol is how the terminal draws images. It's
	// [tea.ImageProtocolAuto] until the terminal has answered, and
	// [tea.ImageProtocolHalfBlocks] if it can't draw them.
	Protocol tea.ImageProtocol

	// CellWidth and CellHeight are the size of a cell in pixels, or 10 and 20
	// if the terminal hasn't told.
	CellWidth, CellHeight int

	// Depth is how many colors the terminal shows, whatever the theme uses.
	// With [style.DepthNone], half blocks can't show a picture, and it's left
	// blank. With [style.Depth16], it's hard to recognize.
	Depth style.Depth
}

var defaultImageSupport = ImageSupport{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 10, CellHeight: 20}

// CanDraw reports whether a picture shows at all. If it doesn't, show what it
// is as text instead. Until the terminal has answered, it's assumed to.
func (s ImageSupport) CanDraw() bool {
	return s.Depth != style.DepthNone || s.Protocol != tea.ImageProtocolHalfBlocks
}

// ImageSize returns the size in cells of img, w cells wide or h cells tall, and
// with the other side as the shape of img has it. If both are zero, it
// returns the natural size of img.
func (s ImageSupport) ImageSize(img image.Image, w, h int) Size {
	if img == nil {
		return Size{}
	}
	cols, rows := tea.ImageSupportMsg{CellWidth: s.CellWidth, CellHeight: s.CellHeight}.ImageSize(img, w, h)
	return Size{W: cols, H: rows}
}

// ImageSupport returns how the terminal draws pictures. A component can use it
// to pick an image with enough pixels for its size, or to show text where
// there can be no picture. In a layout drawn as a string, for example by
// [Root.Render], pictures are drawn with half blocks.
func (c Context) ImageSupport() ImageSupport {
	if c.images == (ImageSupport{}) {
		return defaultImageSupport
	}
	return c.images
}

// ImageSupport returns how the terminal draws pictures, as last reported to
// [Root.Update].
func (r *Root) ImageSupport() ImageSupport { return r.images }

// drawBlocks draws img, made by [halfblock.Scale], in area.
func drawBlocks(scr uv.Screen, area image.Rectangle, img *image.NRGBA) {
	var c uv.Cell // one for all, because it escapes
	for y := range min(area.Dy(), img.Rect.Dy()/2) {
		for x := range min(area.Dx(), img.Rect.Dx()) {
			at := area.Min.Add(image.Pt(x, y))
			c = halfblock.Cell(img, x, y, bgOf(scr.CellAt(at.X, at.Y)))
			scr.SetCell(at.X, at.Y, &c)
		}
	}
}

func bgOf(c *uv.Cell) color.Color {
	if c == nil {
		return nil
	}
	return c.Style.Bg
}

// blockKey is what a picture scaled for half blocks depends on. The scaled
// picture is kept for as long as it's the same.
type blockKey struct {
	pic        pictureID
	size, cell image.Point
}

// blockSlot returns the slot that p, scaled for half blocks in size cells, is
// kept in for the next frame. It's nil if p can't be recognized then. A frame
// that is the same as the last one isn't drawn, so this is also called for each
// picture that is laid out.
func (r *renderer) blockSlot(p Picture, size image.Point) *memo.Slot[*image.NRGBA] {
	id, ok := p.id()
	if !ok {
		return nil
	}
	s := r.support()
	return r.blocks.At(blockKey{pic: id, size: size, cell: image.Pt(s.CellWidth, s.CellHeight)})
}

// blocksOf returns p scaled for half blocks in size cells.
func (r *renderer) blocksOf(p Picture, size image.Point) *image.NRGBA {
	slot := r.blockSlot(p, size)
	if slot != nil && slot.OK {
		return slot.V
	}
	s := r.support()
	img := halfblock.Scale(p.Image, p.Fit, size.X, size.Y, s.CellWidth, s.CellHeight)
	if slot != nil {
		slot.OK, slot.V = true, img
	}
	return img
}

// placedPicture is a picture of the frame that the terminal draws.
//
// Its op draws blank cells that are marked with its index. Once the frame is
// drawn, the cells that still have the mark, and are still blank, are those
// where the picture is in sight, whatever effects and layers there were.
type placedPicture struct {
	pic  Picture
	rect image.Rectangle // where it was laid out
	op   int             // the index of its op

	// at is where effects moved rect. shown are the parts of it in sight,
	// before what the renderer's top draws over it. If there are too many of
	// them, blocks is set, and the picture is drawn with half blocks.
	at     image.Rectangle
	shown  []image.Rectangle
	blocks bool

	// drawn are the cells the op drew, and bgs their backgrounds. inPass is
	// whether they were drawn into separate cells, for an effect.
	drawn  image.Rectangle
	bgs    []color.Color
	inPass bool
}

// maxPieces returns in how many parts a picture can be in sight before it's
// drawn with half blocks. Each part is an image to Bubble Tea. For Kitty, parts
// are only text. For the others, each one has pixels of its own to send.
func (r *renderer) maxPieces() int {
	if r.images.Protocol == tea.ImageProtocolKitty {
		return 128
	}
	return 16
}

// support returns how pictures are drawn.
func (r *renderer) support() ImageSupport { return Context{images: r.images}.ImageSupport() }

// native reports whether the terminal draws p, or will once it has told how.
func (r *renderer) native(p Picture) bool {
	return !p.HalfBlocks && r.support().Protocol != tea.ImageProtocolHalfBlocks
}

// paintDrawable adds the op for box i, drawable d, visible at vis.
func (r *renderer) paintDrawable(i int, d uv.Drawable, vis image.Rectangle) {
	if p, ok := d.(Picture); ok {
		r.paintPicture(i, p, vis)
		return
	}
	r.ops = append(r.ops, op{kind: opDraw, draw: d, rect: r.boxes[i].rect, clip: vis})
}

// paintPicture adds the op for box i, picture p, visible at vis.
func (r *renderer) paintPicture(i int, p Picture, vis image.Rectangle) {
	if p.Image == nil {
		return
	}
	rect := r.boxes[i].rect
	o := op{kind: opPicture, draw: p, rect: rect, clip: vis}
	if r.native(p) {
		r.pics = append(r.pics, placedPicture{pic: p, rect: rect, op: len(r.ops)})
		if o.pic = len(r.pics); r.leaving > 0 {
			o.pic = -1
		}
	}
	r.blockSlot(p, rect.Size())
	r.ops = append(r.ops, o)
}

// executePicture draws the cells of picture op o on t.
func (r *renderer) executePicture(o *op, t target) {
	p, _ := o.draw.(Picture)
	area := o.rect.Intersect(o.clip)
	switch {
	case o.pic == 0 && r.support().CanDraw():
		scr := t.c.Screen(o.rect.Min.Sub(t.origin), o.rect.Size(), o.clip.Sub(t.origin))
		drawBlocks(scr, scr.Bounds(), r.blocksOf(p, o.rect.Size()))
		return
	case o.pic <= 0:
		t.c.Blank(area.Sub(t.origin))
		return
	}
	pl := &r.pics[o.pic-1]
	pl.drawn, pl.bgs, pl.inPass = area, nil, len(r.targets) > 1
	// Kitty images are text, whose backgrounds can change at no cost.
	keep := r.images.Protocol != tea.ImageProtocolKitty
	if keep {
		pl.bgs = make([]color.Color, 0, area.Dx()*area.Dy())
	}
	scr := t.c.Screen(image.Point{}, t.c.Bounds().Size(), area.Sub(t.origin))
	cell := uv.Cell{Content: " ", Width: 1, Link: uv.Link{Params: pictureMark(o.pic - 1)}}
	for y := area.Min.Y - t.origin.Y; y < area.Max.Y-t.origin.Y; y++ {
		for x := area.Min.X - t.origin.X; x < area.Max.X-t.origin.X; x++ {
			scr.SetCell(x, y, &cell)
			if keep {
				pl.bgs = append(pl.bgs, bgOf(t.c.CellAt(x, y)))
			}
		}
	}
}

// markPrefix starts the link params of a cell that a picture's op drew. The
// picture's index follows, as a character. Effects carry a cell's link along
// with it. Params that come from a string can't hold a NUL.
const markPrefix = "\x00picture\x00"

func pictureMark(i int) string {
	return markPrefix + string(rune(i+1)) //nolint:gosec // a frame has few pictures
}

// markedPicture returns the index of the picture that drew c, if one did.
func markedPicture(c *uv.Cell) (int, bool) {
	_, mark, ok := strings.Cut(c.Link.Params, markPrefix)
	if !ok {
		return 0, false
	}
	i, _ := utf8.DecodeRuneInString(mark)
	return int(i) - 1, true
}

// findPictures finds where the pictures are in sight, once the ops have been
// executed, and takes their marks off the canvas.
func (r *renderer) findPictures() {
	if len(r.pics) == 0 {
		return
	}
	for k := range r.pics {
		p := &r.pics[k]
		p.at, p.shown, p.blocks = p.rect, nil, false
		for i := p.op + 1; i < len(r.ops); i++ {
			if o := &r.ops[i]; o.kind == opPop && o.push < p.op {
				p.at = p.at.Add(o.offset)
			}
		}
	}
	r.locatePictures()
	r.unmarkPictures()
}

// locatePictures sets which parts of the pictures are in sight.
func (r *renderer) locatePictures() {
	size := r.canvas.Bounds().Max
	limit := r.maxPieces()
	for y := range size.Y {
		for x := 0; x < size.X; {
			i, ok := r.pictureAt(x, y)
			if !ok {
				x++
				continue
			}
			from := x
			for x++; x < size.X; x++ {
				if j, same := r.pictureAt(x, y); !same || j != i {
					break
				}
			}
			if p := &r.pics[i]; !p.blocks {
				p.shown = addRun(p.shown, image.Rect(from, y, x, y+1))
				p.blocks = len(p.shown) > limit
			}
		}
	}
}

// unmarkPictures takes the pictures' marks off the canvas, and draws those in
// too many parts with half blocks.
func (r *renderer) unmarkPictures() {
	size := r.canvas.Bounds().Max
	blocks := make([]*image.NRGBA, len(r.pics)) // of those drawn with them
	for i := range r.pics {
		if p := &r.pics[i]; p.blocks {
			if p.shown = nil; r.images.Depth != style.DepthNone {
				blocks[i] = r.blocksOf(p.pic, p.at.Size())
			}
		}
	}
	for y := range size.Y {
		for x := range size.X {
			c := r.canvas.CellAt(x, y)
			if c == nil || c.Link.Params == "" {
				continue
			}
			if i, ok := r.pictureAt(x, y); ok {
				p := &r.pics[i]
				if in := image.Pt(x, y).Sub(p.at.Min); blocks[i] != nil {
					*c = halfblock.Cell(blocks[i], in.X, in.Y, c.Style.Bg)
				} else {
					*c = uv.Cell{Content: " ", Width: 1, Style: uv.Style{Bg: p.bgAt(in, c.Style.Bg)}}
				}
			} else if _, marked := markedPicture(c); marked {
				c.Link = uv.Link{}
			}
		}
	}
}

// pictureAt returns the index of the picture in sight at a cell of the canvas.
func (r *renderer) pictureAt(x, y int) (int, bool) {
	c := r.canvas.CellAt(x, y)
	if c == nil || c.Link.Params == "" || c.Content != " " {
		return 0, false
	}
	i, ok := markedPicture(c)
	return i, ok && i < len(r.pics) && image.Pt(x, y).In(r.pics[i].at)
}

// bgAt returns the background that the cell at in, counted from the picture's
// corner, should have. now is the one it has.
//
// It's the one it was drawn with, without what effects did to it since. The
// terminal draws the picture over the cell, so an effect such as a dimmed
// backdrop would hardly show. But with Sixel and iTerm2 images, a changed cell
// has the whole picture sent again, in every frame that the effect runs.
func (p *placedPicture) bgAt(in image.Point, now color.Color) color.Color {
	at := in.Add(p.rect.Min)
	if p.bgs == nil || !at.In(p.drawn) {
		return now
	}
	bg := p.bgs[(at.Y-p.drawn.Min.Y)*p.drawn.Dx()+at.X-p.drawn.Min.X]
	if bg == nil && p.inPass {
		return now // it shows the one beneath the effect's cells
	}
	return bg
}

// addRun adds the cells of run, a part of a row, to rects, which cover the rows
// above it and what's left of it.
func addRun(rects []image.Rectangle, run image.Rectangle) []image.Rectangle {
	for i := len(rects) - 1; i >= 0; i-- {
		if b := &rects[i]; b.Max.Y == run.Min.Y && b.Min.X == run.Min.X && b.Max.X == run.Max.X {
			b.Max.Y = run.Max.Y
			return rects
		}
	}
	return append(rects, run)
}

// samePictures takes over where the pictures were in the last frame, for a
// frame whose ops are the same.
func (r *renderer) samePictures() {
	for i := range r.pics {
		p, was := &r.pics[i], &r.prevPics[i]
		p.at, p.shown, p.blocks = was.at, was.shown, was.blocks
	}
}

// placePictures lists the pictures for the view, each cut around what the
// renderer's top drew over it. Each part in sight is an image of its own, with
// the same picture and box.
//
// A picture that is wholly covered is listed with an empty clip. The terminal
// then keeps it, and it needn't be sent again to show again. A picture that is
// no longer in the layout isn't listed, so the terminal deletes it.
func (r *renderer) placePictures() {
	r.shown = nil
	for i := range r.pics {
		p := &r.pics[i]
		if p.at.Empty() {
			continue
		}
		img := tea.Image{
			Image: p.pic.Image, Key: p.pic.Key, Fit: p.pic.Fit,
			X: p.at.Min.X, Y: p.at.Min.Y, Width: p.at.Dx(), Height: p.at.Dy(),
		}
		parts := p.shown
		for j := range r.topOps {
			if o := &r.topOps[j]; o.kind == opBlit {
				parts = cutOut(parts, o.rect.Intersect(o.clip))
			}
		}
		if len(parts) == 0 {
			parts = []image.Rectangle{{}}
		}
		for _, part := range parts {
			img.Clip = &part
			r.shown = append(r.shown, img)
		}
	}
}

// cutOut returns what is left of parts without the cells of hole.
func cutOut(parts []image.Rectangle, hole image.Rectangle) []image.Rectangle {
	out := make([]image.Rectangle, 0, len(parts)+3)
	for _, p := range parts {
		for _, rest := range outside(p, hole) {
			if !rest.Empty() {
				out = append(out, rest)
			}
		}
	}
	return out
}
