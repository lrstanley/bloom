// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// photo returns a w×h image in one color.
func photo(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	return img
}

// pictureRoot returns a Root in a terminal that draws images with p.
func pictureRoot(p tea.ImageProtocol, opts ...Option) *Root {
	r := New(opts...)
	r.Update(tea.ImageSupportMsg{Protocol: p, CellWidth: 10, CellHeight: 20})
	return r
}

// clips returns the clips of a view's images.
func clips(v tea.View) []image.Rectangle {
	out := []image.Rectangle{}
	for _, im := range v.Images {
		out = append(out, *im.Clip)
	}
	return out
}

func boxOf(im tea.Image) image.Rectangle {
	return image.Rect(im.X, im.Y, im.X+im.Width, im.Y+im.Height)
}

func wantClips(t *testing.T, what string, v tea.View, want ...image.Rectangle) {
	t.Helper()
	if got := clips(v); !slices.Equal(got, want) {
		t.Errorf("%s: clips = %v, want %v", what, got, want)
	}
	if strings.Contains(v.Content, "\x00") || strings.Contains(v.Content, "\x1b]8") {
		t.Errorf("%s: the frame has marks: %q", what, v.Content)
	}
}

var at = image.Rect

func TestPicturePlaced(t *testing.T) {
	t.Parallel()

	frame := lipgloss.NewStyle().Border(lipgloss.NormalBorder())
	v := pictureRoot(tea.ImageProtocolKitty).ViewSize(20, 6, Column(Fixed(6, Box(frame, Image(photo(40, 40))))))
	wantClips(t, "in a box", v, at(1, 1, 19, 5))
	if got := boxOf(v.Images[0]); got != at(1, 1, 19, 5) {
		t.Errorf("box = %v", got)
	}
}

// Until the terminal has answered, the view lists the images, which has Bubble
// Tea ask. Once it's known that the terminal can't draw them, bloom does.
func TestPictureProtocols(t *testing.T) {
	t.Parallel()

	r := New()
	tree := Image(photo(40, 40))
	if v := r.ViewSize(4, 2, tree); len(v.Images) != 1 || strings.Contains(v.Content, "▀") {
		t.Errorf("before the answer: %d images, %q", len(v.Images), v.Content)
	}
	for _, p := range []tea.ImageProtocol{tea.ImageProtocolSixel, tea.ImageProtocolHalfBlocks, tea.ImageProtocolITerm2, tea.ImageProtocolKitty} {
		r.Update(tea.ImageSupportMsg{Protocol: p, CellWidth: 10, CellHeight: 20})
		blocks := p == tea.ImageProtocolHalfBlocks
		v := r.ViewSize(4, 2, tree)
		if (len(v.Images) == 0) != blocks || strings.Contains(v.Content, "▀") != blocks {
			t.Errorf("%v: %d images, %q", p, len(v.Images), v.Content)
		}
	}
	// A picture can ask for half blocks, and a string has nothing else.
	if v := r.ViewSize(4, 2, Drawable(Picture{Image: photo(40, 40), HalfBlocks: true})); len(v.Images) != 0 || !strings.Contains(v.Content, "▀") {
		t.Errorf("HalfBlocks: %d images, %q", len(v.Images), v.Content)
	}
	if s := r.Render(4, 2, tree); !strings.Contains(s, "▀") {
		t.Errorf("Root.Render = %q", s)
	}
	if s := Render(4, 2, tree); !strings.Contains(s, "▀") {
		t.Errorf("Render = %q", s)
	}
	if v := r.ViewSize(4, 2, tree); len(v.Images) != 1 {
		t.Errorf("a view after Render has %d images", len(v.Images))
	}
	if v := r.ViewSize(4, 2, Drawable(Picture{})); len(v.Images) != 0 {
		t.Error("a picture without an image is listed")
	}
}

func TestPictureNoColor(t *testing.T) {
	t.Parallel()

	r := New()
	r.Update(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	if !r.ImageSupport().CanDraw() {
		t.Error("ruled out before the terminal answered")
	}
	r.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 10, CellHeight: 20})
	if r.ImageSupport().CanDraw() {
		t.Error("half blocks without colors can draw")
	}
	if v := r.ViewSize(4, 2, Image(photo(40, 40))); strings.Contains(v.Content, "▀") {
		t.Errorf("content = %q", v.Content)
	}
	r.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	if v := r.ViewSize(4, 2, Image(photo(40, 40))); !strings.Contains(v.Content, "▀") {
		t.Errorf("with 16 colors, content = %q", v.Content)
	}
}

func TestPictureScrolled(t *testing.T) {
	t.Parallel()

	content := Column(Fixed(2, Text("above")), Fixed(4, Image(photo(40, 40))), Fixed(10, Text("below")))
	r := pictureRoot(tea.ImageProtocolKitty)
	for _, c := range []struct {
		offset    int
		box, clip image.Rectangle
	}{
		{0, at(0, 2, 10, 6), at(0, 2, 10, 3)},
		{3, at(0, -1, 10, 3), at(0, 0, 10, 3)},
	} {
		v := r.ViewSize(10, 3, Scroll(content, c.offset))
		wantClips(t, fmt.Sprint("offset ", c.offset), v, c.clip)
		if got := boxOf(v.Images[0]); got != c.box {
			t.Errorf("offset %d: box = %v, want %v", c.offset, got, c.box)
		}
	}
	wantClips(t, "out of sight", r.ViewSize(10, 3, Scroll(content, 6)))
}

func TestPictureUnderLayers(t *testing.T) {
	t.Parallel()

	img := photo(40, 40)
	r := pictureRoot(tea.ImageProtocolSixel)
	dialog := Layer(Text("hi")).Place(at(4, 2, 10, 6))
	v := r.ViewSize(20, 10, Overlay(Fill(Image(img)), dialog))
	wantClips(t, "a dialog", v, at(0, 0, 20, 2), at(0, 2, 4, 6), at(10, 2, 20, 6), at(0, 6, 20, 10))
	for _, im := range v.Images {
		if boxOf(im) != at(0, 0, 20, 10) || im.Image != img {
			t.Errorf("a part has the box %v", boxOf(im))
		}
	}

	// A picture that is wholly covered stays with the terminal. One that is gone
	// doesn't.
	wantClips(t, "covered", r.ViewSize(20, 10, Overlay(Image(img), Layer(Text("hi")).Place(at(0, 0, 20, 10)))), image.Rectangle{})
	wantClips(t, "gone", r.ViewSize(20, 10, Text("hi")))

	// The picture shows between what a transparent layer draws.
	wantClips(t, "transparent", r.ViewSize(20, 3, Overlay(Image(img), Layer(Text("a  b")).Place(at(0, 1, 20, 2)).Transparent())),
		at(0, 0, 20, 1), at(1, 1, 3, 2), at(4, 1, 20, 2), at(0, 2, 20, 3))
	// And in one.
	wantClips(t, "in a transparent layer", r.ViewSize(20, 3, Overlay(Text("base"), Layer(Image(img)).Place(at(2, 1, 6, 2)).Transparent())),
		at(2, 1, 6, 2))
}

func TestPictureOverPicture(t *testing.T) {
	t.Parallel()

	a, b := photo(40, 40), photo(20, 20)
	v := pictureRoot(tea.ImageProtocolKitty).ViewSize(8, 2, Overlay(Image(a), Layer(Image(b)).Place(at(4, 0, 8, 2))))
	wantClips(t, "two", v, at(0, 0, 4, 2), at(4, 0, 8, 2))
	if v.Images[0].Image != a || v.Images[1].Image != b {
		t.Error("the images are mixed up")
	}
}

func TestPictureMovedByEffects(t *testing.T) {
	t.Parallel()

	r := pictureRoot(tea.ImageProtocolKitty)
	img := Image(photo(40, 40))
	slide := func(t float64) Child {
		return Overlay(Text("base"), Layer(img).Place(at(2, 0, 8, 4)).Transition(t, fx.Slide{From: fx.Bottom, Cells: 4}))
	}
	v := r.ViewSize(10, 6, slide(0.5))
	wantClips(t, "sliding", v, at(2, 2, 8, 6))
	if got := boxOf(v.Images[0]); got != at(2, 2, 8, 6) {
		t.Errorf("box = %v", got)
	}
	v = r.ViewSize(10, 6, slide(0))
	wantClips(t, "half out of the screen", v, at(2, 4, 8, 6))
	if got := boxOf(v.Images[0]); got != at(2, 4, 8, 8) {
		t.Errorf("box = %v", got)
	}

	// A wipe shows a part, a fade shows all of it once it's halfway.
	wantClips(t, "wiping", r.ViewSize(10, 4, Transition(0.5, img, fx.Wipe{From: fx.Left})), at(0, 0, 5, 4))
	wantClips(t, "fading", r.ViewSize(10, 4, Transition(0.4, img, fx.Fade{})), image.Rectangle{})
	wantClips(t, "faded in", r.ViewSize(10, 4, Transition(0.6, img, fx.Fade{})), at(0, 0, 10, 4))
}

// A picture in too many parts is drawn with half blocks, in the same cells.
func TestPictureInPieces(t *testing.T) {
	t.Parallel()

	tree := Transition(0.5, Image(photo(40, 40)), fx.Dissolve{})
	r := pictureRoot(tea.ImageProtocolSixel)
	v := r.ViewSize(20, 10, tree)
	wantClips(t, "dissolving", v, image.Rectangle{})
	blocks := pictureRoot(tea.ImageProtocolHalfBlocks).ViewSize(20, 10, tree)
	if v.Content != blocks.Content {
		t.Errorf("drew\n%q\nwant\n%q", v.Content, blocks.Content)
	}
	if again := r.ViewSize(20, 10, tree); !slices.Equal(clips(again), clips(v)) || again.Content != v.Content {
		t.Error("the same frame again differs")
	}
}

func TestPictureUnderBackdrop(t *testing.T) {
	t.Parallel()

	bg := lipgloss.Color("#336699")
	base := Box(lipgloss.NewStyle().Background(bg), Row(Fixed(4, Image(photo(40, 40))), Fill(Text("text"))))
	tree := Overlay(base, Layer(Text("hi")).Place(at(8, 2, 12, 3)).Backdrop(fx.Dim{Amount: 0.5}))
	for _, tt := range []struct {
		protocol tea.ImageProtocol
		kept     bool
	}{
		{tea.ImageProtocolSixel, true},
		{tea.ImageProtocolITerm2, true},
		{tea.ImageProtocolKitty, false},
		{tea.ImageProtocolHalfBlocks, false},
	} {
		r := pictureRoot(tt.protocol)
		r.ViewSize(16, 4, tree)
		// Changing the cells under a Sixel image would send it again.
		if got := r.r.canvas.CellAt(1, 1).Style.Bg; sameRGBA(got, bg) != tt.kept {
			t.Errorf("%v: the picture's background is %v", tt.protocol, got)
		}
		if got := r.r.canvas.CellAt(5, 0).Style.Bg; sameRGBA(got, bg) {
			t.Errorf("%v: the text's background isn't dimmed", tt.protocol)
		}
	}
}

func TestPictureInLeavingLayer(t *testing.T) {
	t.Parallel()

	p := anim.NewPresence()
	tree := func() Child {
		return Overlay(Text("base"), Layer(Image(photo(40, 40))).Place(at(2, 1, 8, 3)).Presence(p, fx.Dim{Amount: 0.1}))
	}
	r := pictureRoot(tea.ImageProtocolKitty)
	p.Show()
	wantClips(t, "shown", r.ViewSize(10, 4, tree()), at(2, 1, 8, 3))
	p.Hide()
	wantClips(t, "leaving", r.ViewSize(10, 4, tree()), image.Rectangle{})
}

// A layer that is drawn as it exits has what it last showed, but not the
// pictures.
func TestPictureInExitingLayer(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	r := pictureRoot(tea.ImageProtocolKitty, WithClock(func() time.Time { return now }))
	r.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	img := Image(photo(40, 40))
	under := Fixed(4, Image(photo(20, 20)))
	with := Overlay(Row(under), Layer(Row(Fixed(2, img), Text("x"))).ID("l").Place(at(5, 0, 9, 2)).Exit([]anim.Option{anim.Duration(time.Second)}, fx.Slide{}))
	r.ViewSize(10, 2, with)
	r.Update(nil)
	wantClips(t, "shown", r.ViewSize(10, 2, with), at(0, 0, 4, 2), at(5, 0, 7, 2))
	r.Update(nil)
	v := r.ViewSize(10, 2, Overlay(Row(under)))
	if !strings.Contains(v.Content, "x") {
		t.Fatalf("the layer is gone at once: %q", v.Content)
	}
	wantClips(t, "exiting", v, at(0, 0, 4, 2))
}

func TestPictureUnderTooltip(t *testing.T) {
	t.Parallel()

	r := pictureRoot(tea.ImageProtocolKitty, WithTooltips(Tooltips{}))
	tree := func(open bool) Child {
		return Column(Fixed(1, Text("node").ID("n").Tooltip("tip").TooltipOpen(open)), Fill(Image(photo(40, 40))))
	}
	whole := at(0, 1, 12, 6)
	wantClips(t, "closed", r.ViewSize(12, 6, tree(false)), whole)
	for range 2 { // the second frame is the same
		v := r.ViewSize(12, 6, tree(true))
		area, n := image.Rectangle{}, 0
		for _, c := range clips(v) {
			area, n = area.Union(c), n+c.Dx()*c.Dy()
		}
		if !strings.Contains(v.Content, "tip") || n >= whole.Dx()*whole.Dy() || area != whole {
			t.Errorf("open: %d cells of %v, in %q", n, area, v.Content)
		}
	}
	wantClips(t, "closed again", r.ViewSize(12, 6, tree(false)), whole)
}

// The same picture draws the same frame, without compositing it again.
func TestPictureKept(t *testing.T) {
	t.Parallel()

	for _, p := range []tea.ImageProtocol{tea.ImageProtocolKitty, tea.ImageProtocolHalfBlocks} {
		img := photo(40, 40)
		r := pictureRoot(p)
		first := r.ViewSize(8, 4, Image(img))
		r.r.canvas.CellAt(0, 0).Content = "?" // shows if the frame is rendered again
		again := r.ViewSize(8, 4, Image(img))
		if again.Content != first.Content || !slices.Equal(clips(again), clips(first)) {
			t.Errorf("%v: the frame was drawn again", p)
		}
		if other := r.ViewSize(8, 4, Drawable(Picture{Image: img, Fit: tea.FitCover})); p == tea.ImageProtocolKitty && other.Images[0].Fit != tea.FitCover {
			t.Errorf("%v: another fit isn't drawn", p)
		}
		if n := r.r.blocks.Len(); n > 1 {
			t.Errorf("%v: %d scaled pictures are kept", p, n)
		}
		r.ViewSize(8, 4, Text("gone"))
		if r.r.blocks.Len() != 0 {
			t.Errorf("%v: a scaled picture is kept once it's gone", p)
		}
	}
}

func TestPictureMeasure(t *testing.T) {
	t.Parallel()

	img := photo(200, 100)
	natural := func(r *Root, w, h int) Size {
		r.ViewSize(w, h, Column(Row(Image(img).ID("p"))))
		rect, _ := r.Frame().Rect("p")
		return Size{rect.Dx(), rect.Dy()}
	}
	a, b := pictureRoot(tea.ImageProtocolKitty), New()
	b.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 20, CellHeight: 20})
	for _, tt := range []struct {
		root *Root
		w, h int
		want Size
	}{
		{a, 40, 20, Size{20, 5}},
		{a, 10, 20, Size{10, 3}},
		{a, 40, 2, Size{8, 2}},
		{b, 40, 20, Size{10, 5}}, // each Root has its own cell size
		{a, 40, 20, Size{20, 5}},
	} {
		if got := natural(tt.root, tt.w, tt.h); got != tt.want {
			t.Errorf("in %d×%d: %v, want %v", tt.w, tt.h, got, tt.want)
		}
	}
	if got := Measure(0, 0, Image(img)); got != (Size{20, 5}) {
		t.Errorf("Measure = %v", got)
	}
	if got := Measure(0, 0, Drawable(Picture{})); got != (Size{}) {
		t.Errorf("Measure without an image = %v", got)
	}
}

func TestContextImageSupport(t *testing.T) {
	t.Parallel()

	var got ImageSupport
	probe := LayoutFunc(func(ctx Context) Child { got = ctx.ImageSupport(); return nil })
	Render(1, 1, probe)
	if want := (ImageSupport{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 10, CellHeight: 20}); got != want {
		t.Errorf("Render: %+v", got)
	}
	r := New()
	r.ViewSize(1, 1, probe)
	if want := (ImageSupport{CellWidth: 10, CellHeight: 20}); got != want {
		t.Errorf("before the answer: %+v", got)
	}
	r.Render(1, 1, probe)
	if want := (ImageSupport{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 10, CellHeight: 20}); got != want {
		t.Errorf("Root.Render: %+v", got)
	}
	r.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 9, CellHeight: 18})
	r.ViewSize(1, 1, probe)
	if want := (ImageSupport{Protocol: tea.ImageProtocolKitty, CellWidth: 9, CellHeight: 18}); got != want || r.ImageSupport() != want {
		t.Errorf("after it: %+v", got)
	}
}

// wrappedImage is an image of a type that can be compared, around one that may
// not be.
type wrappedImage struct{ image.Image }

// uncomparableImage is an image of a type that can't be compared.
type uncomparableImage struct {
	*image.NRGBA

	_ []uint8
}

func TestPictureSame(t *testing.T) {
	t.Parallel()

	img := photo(2, 2)
	bad := uncomparableImage{NRGBA: img}
	for _, tt := range []struct {
		name string
		a, b Picture
		want bool
	}{
		{"image", Picture{Image: img}, Picture{Image: img}, true},
		{"other image", Picture{Image: img}, Picture{Image: photo(2, 2)}, false},
		{"key", Picture{Image: bad, Key: "k"}, Picture{Image: bad, Key: "k"}, true},
		{"other key", Picture{Image: img, Key: "k"}, Picture{Image: img, Key: "l"}, false},
		{"fit", Picture{Image: img}, Picture{Image: img, Fit: tea.FitCover}, false},
		{"half blocks", Picture{Image: img}, Picture{Image: img, HalfBlocks: true}, false},
		{"none", Picture{}, Picture{}, true},
		{"uncomparable", Picture{Image: bad}, Picture{Image: bad}, false},
		{"wrapped", Picture{Image: wrappedImage{img}}, Picture{Image: wrappedImage{img}}, true},
		{"wrapped uncomparable", Picture{Image: wrappedImage{bad}}, Picture{Image: wrappedImage{bad}}, false},
	} {
		if got := tt.a.same(tt.b); got != tt.want {
			t.Errorf("%s: same = %v, want %v", tt.name, got, tt.want)
		}
	}
	// It's drawn all the same.
	r := pictureRoot(tea.ImageProtocolHalfBlocks)
	for range 2 {
		if v := r.ViewSize(2, 1, Image(wrappedImage{bad})); !strings.Contains(v.Content, "▀") {
			t.Errorf("content = %q", v.Content)
		}
	}
}

// Half blocks are ordinary cells, which effects change.
func TestPictureBlocksFade(t *testing.T) {
	t.Parallel()

	r := pictureRoot(tea.ImageProtocolHalfBlocks, WithColors(color.White, color.Black))
	r.ViewSize(2, 1, Transition(1, Image(photo(20, 20)), fx.Func(func(s *canvas.Surface, _ float64) {
		for _, c := range s.Cells() {
			c.Style.Fg = color.Black
		}
	})))
	if got := r.r.canvas.CellAt(0, 0); got.Content != "▀" || !sameRGBA(got.Style.Fg, color.Black) {
		t.Errorf("cell = %+v", got)
	}
}
