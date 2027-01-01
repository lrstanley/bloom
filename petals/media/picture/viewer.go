// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"image"
	"math"
	"reflect"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/decode"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// zoomStep is how much a key or a step of the wheel zooms.
	zoomStep = 1.25
	// zoomMax is how many pixels of the screen a pixel of the image covers, at
	// most, unless all of the image is in sight even so.
	zoomMax = 16
)

// Viewer shows a [Picture] to zoom into and move around in. Make one with
// [NewViewer].
type Viewer struct {
	id   bloom.ID
	pic  *Picture
	keys key.Keys[ViewerKeyMap]

	styles  styled.Styles[ViewerStyles]
	noLabel bool
	focus   *bloom.Focus
	focused bool

	// zoom is how many pixels of the screen a pixel of the image covers, or 0 for
	// all of the image. at is the point of the image in the middle, as a part of
	// its size, so that it stays when the image is read again.
	zoom float64
	at   point
	grab *point // at, where a drag started

	pressed image.Point // the cell of the viewer that the last press or drag was in

	// From the last layout.
	area    bloom.Size
	support bloom.ImageSupport

	cut struct { // the part of the image in sight, kept so that it's sent only once
		of   image.Image
		rect image.Rectangle
		img  image.Image
	}
}

type point struct{ x, y float64 }

// NewViewer returns a viewer of p, which can be nil. It shows all of the image
// until the user zooms in.
func NewViewer(p *Picture) *Viewer {
	v := &Viewer{
		id: bloom.NewID("viewer"), pic: p, at: point{0.5, 0.5},
		keys: key.NewKeys(DefaultViewerKeyMap()),
	}
	v.styles = styled.New(DefaultViewerStyles)
	return v
}

// ID returns the viewer's ID, which is the ID of its node in the frame.
func (v *Viewer) ID() bloom.ID { return v.id }

// SetID replaces the ID that [NewViewer] made.
func (v *Viewer) SetID(id bloom.ID) *Viewer { v.id = id; return v }

// Show shows p, all of it. If p is already shown, the viewer stays where it is.
// Whatever p shows elsewhere, a [Loader] reads all of it for a viewer.
func (v *Viewer) Show(p *Picture) *Viewer {
	if p != v.pic {
		if v.pic != nil && v.pic.loader != nil {
			v.pic.loader.release(v.pic)
		}
		v.pic, v.grab, v.cut.of, v.cut.img = p, nil, nil, nil
		v.Fit()
	}
	return v
}

// Picture returns the picture that the viewer shows.
func (v *Viewer) Picture() *Picture { return v.pic }

// ShowZoom sets whether the zoom level shows in the corner. The default is true.
func (v *Viewer) ShowZoom(show bool) *Viewer { v.noLabel = !show; return v }

// Styles sets how the viewer looks, whatever the theme.
func (v *Viewer) Styles(s ViewerStyles) *Viewer { v.styles.Set(s); return v }

// StylesFunc sets fn to return the styles for the theme and layer the viewer is
// drawn on (see [bloom.Context.Theme]).
func (v *Viewer) StylesFunc(fn func(sc style.Scope) ViewerStyles) *Viewer {
	v.styles.Func(fn)
	return v
}

// KeyMap sets the keys the viewer handles while it has focus.
func (v *Viewer) KeyMap(km ViewerKeyMap) *Viewer { v.keys.Set(km); return v }

// Rebind makes the viewer take its keys from lk, such as the user's keymap, by
// the IDs of their bindings.
func (v *Viewer) Rebind(lk key.Lookup) *Viewer { v.keys.Use(lk); return v }

// FocusFrom makes the viewer take its focus from f, the model's focus. It's then
// a stop for the tab key, and a click focuses it.
//
// Without FocusFrom, the viewer keeps its own focus, which [Viewer.Focus] and
// [Viewer.Blur] change.
func (v *Viewer) FocusFrom(f *bloom.Focus) *Viewer { v.focus = f; return v }

// Focus focuses the viewer.
func (v *Viewer) Focus() tea.Cmd {
	if v.focus != nil {
		v.focus.Set(v.id)
	}
	v.focused = true
	return nil
}

// Blur removes the focus from the viewer.
func (v *Viewer) Blur() {
	if v.focus != nil && v.focus.Is(v.id) {
		v.focus.Clear()
	}
	v.focused = false
}

// Focused reports whether the viewer has focus.
func (v *Viewer) Focused() bool {
	if v.focus != nil {
		return v.focus.Is(v.id)
	}
	return v.focused
}

// Zoom returns how many pixels of the screen a pixel of the image covers. It's 0
// before the image has been drawn.
func (v *Viewer) Zoom() float64 {
	g, ok := v.geometry()
	if !ok {
		return 0
	}
	return g.scale
}

// Fits reports whether the viewer shows all of the image, as it does at first and
// after [Viewer.Fit].
func (v *Viewer) Fits() bool { return v.zoom == 0 }

// Fit shows all of the image. It stays that way when the viewer's size changes.
func (v *Viewer) Fit() { v.zoom, v.at = 0, point{0.5, 0.5} }

// ZoomTo sets how many pixels of the screen a pixel of the image covers, and
// keeps the middle where it is. 1 is the actual size.
func (v *Viewer) ZoomTo(zoom float64) {
	if g, ok := v.geometry(); ok {
		v.zoomAt(g, zoom, point{})
	}
}

// zoomAt zooms, and keeps the image where it is at a point of the screen, which
// is counted in pixels from the middle of the viewer.
func (v *Viewer) zoomAt(g geometry, zoom float64, at point) {
	fit := g.fit
	zoom = min(max(zoom, min(fit, 1)), max(fit, zoomMax))
	// Stop at these on the way, because a step seldom ends right on them.
	for _, stop := range []float64{1, fit} {
		if g.scale < stop*0.999 && zoom > stop || g.scale > stop*1.001 && zoom < stop {
			zoom = stop
		}
	}
	under := point{g.middle.x + at.x/g.scale, g.middle.y + at.y/g.scale}
	if v.zoom = zoom; math.Abs(zoom-fit) < 1e-9 {
		v.zoom = 0
	}
	v.moveTo(g.zoomed(zoom), point{under.x - at.x/zoom, under.y - at.y/zoom})
}

// moveTo shows the point m of the image in the middle, or as near to it as the
// image goes. It reports whether that changed anything.
func (v *Viewer) moveTo(g geometry, m point) bool {
	m = g.clamp(m)
	at := point{m.x / g.px.x, m.y / g.px.y}
	moved := math.Abs(at.x-v.at.x) > 1e-9 || math.Abs(at.y-v.at.y) > 1e-9
	v.at = at
	return moved
}

// PanBy moves over the image by dx and dy cells, no further than its edges. It
// reports whether that changed anything.
func (v *Viewer) PanBy(dx, dy int) bool {
	g, ok := v.geometry()
	if !ok {
		return false
	}
	return v.moveTo(g, point{
		g.middle.x + float64(dx*g.support.CellWidth)/g.scale,
		g.middle.y + float64(dy*g.support.CellHeight)/g.scale,
	})
}

// geometry is where the image is in the viewer, in pixels of the image.
type geometry struct {
	support bloom.ImageSupport
	area    bloom.Size
	px      point   // the size of the image
	view    point   // the size of the viewer, in pixels of the screen
	fit     float64 // the scale that shows all of it
	scale   float64
	middle  point
}

// geometry returns where the image is, as of the last layout, and whether there is
// one.
func (v *Viewer) geometry() (geometry, bool) {
	s, area := v.support, v.area
	if v.pic == nil || v.pic.img == nil || v.pic.size.X <= 0 || v.pic.size.Y <= 0 || area.W <= 0 || area.H <= 0 {
		return geometry{}, false
	}
	size := v.pic.size
	g := geometry{
		support: s,
		area:    area,
		px:      point{float64(size.X), float64(size.Y)},
		view:    point{float64(area.W * s.CellWidth), float64(area.H * s.CellHeight)},
		fit:     min(scaleIn(s, size, area), upscale(s)),
	}
	g.scale = v.zoom
	if g.scale == 0 {
		g.scale = g.fit
	}
	g.middle = g.clamp(point{v.at.x * g.px.x, v.at.y * g.px.y})
	return g, true
}

func (g geometry) zoomed(scale float64) geometry { g.scale = scale; return g }

// clamp returns the middle nearest to m that leaves no room beside the image that
// more of it could take.
func (g geometry) clamp(m point) point {
	in := func(v, size, view float64) float64 {
		half := min(size, view/g.scale) / 2
		return min(max(v, half), size-half)
	}
	return point{in(m.x, g.px.x, g.view.x), in(m.y, g.px.y, g.view.y)}
}

// visible returns the pixels of the image in sight, and how many cells they take.
func (g geometry) visible() (image.Rectangle, bloom.Size) {
	size := cellsOf(g.support, image.Pt(int(g.px.x), int(g.px.y)), g.scale, g.area)
	span := func(middle, size, view float64) (from, to int) {
		half := min(size, view/g.scale) / 2
		from = min(int(math.Round(middle-half)), int(size)-1)
		return from, min(max(int(math.Round(middle+half)), from+1), int(size))
	}
	var r image.Rectangle
	r.Min.X, r.Max.X = span(g.middle.x, g.px.x, g.view.x)
	r.Min.Y, r.Max.Y = span(g.middle.y, g.px.y, g.view.y)
	return r, size
}

// Layout implements [bloom.Child]. The viewer takes all the room it's given.
func (v *Viewer) Layout(ctx bloom.Context) bloom.Child {
	st := v.styles.Ref(ctx)
	area := bloom.Size{
		W: max(ctx.Width()-st.Canvas.GetHorizontalFrameSize(), 0),
		H: max(ctx.Height()-st.Canvas.GetVerticalFrameSize(), 0),
	}
	v.area = area
	if v.pic != nil {
		v.support = v.pic.support(ctx)
	}

	var body bloom.Child
	g, ok := v.geometry()
	drawn := ok && v.pic.CanDraw(ctx)
	switch {
	case drawn:
		body = bloom.Centered(v.image(g))
		if label := strconv.Itoa(int(math.Round(g.scale*100))) + "%"; !v.noLabel && area.W >= 2*ansi.StringWidth(label) && area.H > 2 {
			look := st.Zoom
			if drawfocus.Shown(ctx, v.Focused(), v.focus) {
				look = st.ZoomFocused
			}
			body = bloom.Overlay(body, bloom.Layer(bloom.Text(label).Style(look).NoWrap()).Anchor(bloom.End, bloom.End).Inert())
		}
	case v.pic != nil:
		body = bloom.Centered(v.pic.body(ctx, &st.Picture, v.pic.viewID, Fit, area))
	}
	if v.pic != nil {
		v.pic.want(want{id: v.pic.viewID}) // all of it, to zoom into
	}

	inner := bloom.Row(bloom.Fill(body))
	if drawn {
		inner = inner.ID(v.id.Sub("area")).On(on.ScrollAt(v.onWheel), on.Drag(v.onDrag), on.DoubleClick(v.toggle))
	}
	node := bloom.Box(st.Canvas, inner).ID(v.id)
	if v.focus != nil || v.focused {
		node = node.Keys(v.handlers()...)
	}
	if v.focus != nil {
		node = node.Focusable()
	}
	return node
}

// image returns the part of the image in sight.
func (v *Viewer) image(g geometry) bloom.Child {
	r, size := g.visible()
	img, fit := v.pic.img, tea.FitContain
	if r.Size() != v.pic.size {
		// The image can be smaller than the one in the file, until all of it is read.
		fit = tea.FitStretch
		b := img.Bounds()
		scaled := func(n, of, to int) int { return int(math.Round(float64(n) * float64(to) / float64(of))) }
		r = image.Rect(
			scaled(r.Min.X, v.pic.size.X, b.Dx()), scaled(r.Min.Y, v.pic.size.Y, b.Dy()),
			scaled(r.Max.X, v.pic.size.X, b.Dx()), scaled(r.Max.Y, v.pic.size.Y, b.Dy()),
		)
		r.Max.X, r.Max.Y = max(r.Max.X, r.Min.X+1), max(r.Max.Y, r.Min.Y+1)
		if c := &v.cut; c.img == nil || !reflect.ValueOf(img).Comparable() || c.of != img || c.rect != r {
			c.of, c.rect, c.img = img, r, decode.Crop(img, r.Add(b.Min))
		}
		img = v.cut.img
	}
	return sized(v.pic.viewID, size, bloom.Drawable(bloom.Picture{Image: img, Fit: fit, HalfBlocks: v.pic.halfBlocks}))
}

// onWheel zooms around the pointer. It takes every step, so that what's around the
// viewer stays where it is.
func (v *Viewer) onWheel(e on.Event, _, dy int) tea.Cmd {
	g, ok := v.geometry()
	if !ok || dy == 0 {
		return nil
	}
	scale := g.scale * zoomStep
	if dy > 0 {
		scale = g.scale / zoomStep
	}
	v.zoomAt(g, scale, g.at(image.Pt(e.X, e.Y)))
	return nil
}

// at returns the middle of a cell of the viewer, in pixels of the screen counted
// from the middle of the viewer.
func (g geometry) at(cell image.Point) point {
	return point{
		(float64(cell.X)+0.5)*float64(g.support.CellWidth) - g.view.x/2,
		(float64(cell.Y)+0.5)*float64(g.support.CellHeight) - g.view.y/2,
	}
}

// onDrag moves the image with the pointer. It runs for each press too. The image
// stays where it is if the drag is canceled.
func (v *Viewer) onDrag(e on.Event) tea.Cmd {
	if e.Canceled {
		v.grab = nil
		return nil
	}
	v.pressed = image.Pt(e.X, e.Y)
	if v.focus == nil {
		v.focused = true
	}
	g, ok := v.geometry()
	if !ok || e.Done && v.grab == nil {
		v.grab = nil
		return nil
	}
	if v.grab == nil {
		v.grab = &point{g.middle.x, g.middle.y}
	}
	d := e.Screen.Sub(e.Start)
	v.moveTo(g, point{
		v.grab.x - float64(d.X*g.support.CellWidth)/g.scale,
		v.grab.y - float64(d.Y*g.support.CellHeight)/g.scale,
	})
	if e.Done {
		v.grab = nil
	}
	return nil
}

// toggle goes from all of the image to its actual size at the pointer, and back.
func (v *Viewer) toggle() tea.Cmd {
	g, ok := v.geometry()
	switch {
	case !ok:
	case v.zoom != 0:
		v.Fit()
	case g.fit < 1:
		v.zoomAt(g, 1, g.at(v.pressed))
	default:
		v.zoomAt(g, 2*g.fit, g.at(v.pressed))
	}
	return nil
}

// HandleKey handles the viewer's keys while it has focus, and reports whether it
// used k. It's for a program that routes keys itself. With [bloom.Root.Update],
// the Root gives the viewer its keys.
func (v *Viewer) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !v.Focused() {
		return nil, false
	}
	return key.Run(k, v.handlers()...)
}

func (v *Viewer) handlers() []key.Handler {
	km := v.keys.Get()
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return nil })
	}
	// A key pans by an eighth of what's in sight.
	pan := func(b key.Binding, dx, dy int) key.Handler {
		return key.Do(b, func() tea.Cmd {
			g, _ := v.geometry()
			if !v.PanBy(dx*max(g.area.W/8, 1), dy*max(g.area.H/8, 1)) {
				return on.Pass
			}
			return nil
		})
	}
	return []key.Handler{
		do(km.ZoomIn, func() { v.ZoomTo(v.Zoom() * zoomStep) }),
		do(km.ZoomOut, func() { v.ZoomTo(v.Zoom() / zoomStep) }),
		do(km.Fit, v.Fit),
		do(km.ActualSize, func() { v.ZoomTo(1) }),
		pan(km.Left, -1, 0), pan(km.Right, 1, 0), pan(km.Up, 0, -1), pan(km.Down, 0, 1),
	}
}
