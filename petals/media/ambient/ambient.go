// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"image"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
)

// Field is a scene of a program's own, for [Backdrop.Field]. It returns what the pixel at x, y
// shows, in a grid of w×h pixels where 0, 0 is the top left, t seconds in. There's one pixel
// for each column of cells and two for each row, so they're about square.
//
// amount is how much light there is, from 0, which leaves the page as it is, to 1. hue is where
// the color is along [Styles.Colors], from 0 for the first to 1 for the last. What's outside
// of that is taken as the nearest.
//
// It's called for each pixel in each frame, so it should be quick. What it returns may depend on
// nothing else, as a scene that stands still isn't drawn again.
type Field func(x, y, w, h int, t float64) (amount, hue float64)

// Backdrop is a scene that moves behind something else, such as a login. Make one with [New].
//
// It fills the space it's given, and takes no keys, focus or mouse. Place it beneath other
// content with [Backdrop.Behind], or anywhere a [bloom.Child] goes.
type Backdrop struct {
	scene    Scene
	field    Field
	tones    []style.Tone
	strength float64 // zero for that of the scene
	clearing int
	seed     uint32
	styles   styled.Styles[Styles]
	rev      int // goes up as anything that the scene is drawn from changes, but the time

	clock clock

	// What the last frame was drawn in, for the next one.
	inks  *inks
	drawn frameKey
	px    field
}

// New returns a backdrop that shows scene. It's still until it's started.
func New(scene Scene) *Backdrop {
	b := &Backdrop{scene: scene, clearing: 8, clock: newClock()}
	b.styles = styled.New(b.own)
	return b
}

// own returns the styles made from the backdrop's options.
func (b *Backdrop) own(sc style.Scope) Styles {
	st := StylesFor(sc, b.scene, b.tones...)
	if b.strength > 0 {
		st.Strength = min(b.strength, 1)
	}
	return st
}

func (b *Backdrop) restyle() *Backdrop { b.styles.Reset(); return b }

// Show changes the scene, and starts it from its beginning. It moves if the one before did.
func (b *Backdrop) Show(scene Scene) *Backdrop {
	return b.show(scene, nil)
}

func (b *Backdrop) show(scene Scene, f Field) *Backdrop {
	b.scene, b.field = scene, f
	b.clock.at = 0
	b.rev++
	b.styles.Refresh() // those that the program set are for any scene
	return b
}

// Scene returns the scene that's shown. That's [Plasma] for one of the program's own.
func (b *Backdrop) Scene() Scene { return b.scene }

// Field shows a scene of the program's own, with the colors and strength of [Plasma] unless
// [Backdrop.Tone] and [Backdrop.Strength] set others:
//
//	ripples := func(x, y, w, h int, t float64) (amount, hue float64) {
//		d := math.Hypot(float64(x-w/2), float64(y-h/2))
//		return 0.5 + 0.5*math.Sin(d/6-t*2), d / float64(w)
//	}
//	m.back = ambient.New(ambient.Plasma).Field(ripples)
func (b *Backdrop) Field(f Field) *Backdrop {
	return b.show(Plasma, f)
}

// Tone colors the scene with a gradient of tones, in place of its own colors. What is the
// faintest in the scene has the first one.
func (b *Backdrop) Tone(tones ...style.Tone) *Backdrop { b.tones = tones; return b.restyle() }

// Strength sets how much the scene stands out from the page, from just over 0 to 1, where its
// brightest parts have the full colors of the theme. Zero is the default, which depends on the
// scene.
func (b *Backdrop) Strength(amount float64) *Backdrop { b.strength = amount; return b.restyle() }

// Clearing sets over how many columns the scene fades out around what [Backdrop.Behind] is
// behind, so that text without a box of its own stays easy to read. The default is 8. With 0,
// the scene reaches up to the content, and shows through its blanks.
func (b *Backdrop) Clearing(columns int) *Backdrop { b.clearing = max(columns, 0); return b }

// Seed changes what's random in a scene, such as where its stars are. Scenes with the same
// seed are the same.
func (b *Backdrop) Seed(seed uint32) *Backdrop { b.seed = seed; b.rev++; return b }

// Speed sets how fast the scene moves. The default is 1, and 0.5 is half as fast.
func (b *Backdrop) Speed(times float64) *Backdrop { b.clock.speed = max(times, 0); return b }

// FPS sets how many frames a second are drawn while the terminal has focus. The default is 24.
func (b *Backdrop) FPS(n int) *Backdrop {
	b.clock.every = time.Second / time.Duration(max(n, 1))
	return b
}

// PauseAfter sets how long the scene still moves for once the terminal has lost focus. The
// default is 30 seconds. If d is negative, it never pauses for that.
//
// Terminals tell about focus only while the ReportFocus field of [tea.View] is set.
//
// [tea.View]: https://pkg.go.dev/charm.land/bubbletea/v2#View
func (b *Backdrop) PauseAfter(d time.Duration) *Backdrop { b.clock.patience = d; return b }

// Styles sets how the scene looks, whatever the theme. It replaces the styles made by the
// backdrop's options, such as [Backdrop.Tone].
func (b *Backdrop) Styles(st Styles) *Backdrop { b.styles.Set(st); return b }

// StylesFunc sets fn to return the styles, in place of those made by the backdrop's options,
// such as [Backdrop.Tone]. It's called each time the backdrop is drawn, with the scope of the
// theme and layer it's drawn on (see [bloom.Context.Theme]).
func (b *Backdrop) StylesFunc(fn func(sc style.Scope) Styles) *Backdrop {
	b.styles.Func(fn)
	return b
}

// Layout implements [bloom.Child]. The scene fills the space it's given. It asks for none, so
// in a row or a column it goes in a slot such as [bloom.Fill].
func (b *Backdrop) Layout(ctx bloom.Context) bloom.Child {
	return bloom.Drawable(b.layout(ctx, image.Rectangle{}))
}

// Behind returns content in the middle of the scene, at its natural size. The scene fades out
// around it: see [Backdrop.Clearing]. For another width, put the content in a slot, as in a row:
//
//	return m.sky.Behind(bloom.Fixed(44, m.login))
//
// For content that fills the screen, such as a page with panels, place the backdrop beneath it
// as any other child instead:
//
//	bloom.Overlay(m.sky, bloom.Layer(m.page).Transparent())
func (b *Backdrop) Behind(content bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w, h := ctx.Width(), ctx.Height()
		content := bloom.Row(content) // which gives a slot its size
		size := ctx.Measure(w, h, content)
		at := image.Pt((w-size.W)/2, (h-size.H)/2)
		hole := image.Rectangle{Min: at, Max: at.Add(image.Pt(size.W, size.H))}
		scene := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return bloom.Drawable(b.layout(ctx, hole)) })
		if hole.Empty() {
			return scene
		}
		return bloom.Overlay(scene, bloom.Layer(content).Place(hole).Transparent())
	})
}
