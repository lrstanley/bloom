// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

// Recorded, the tour shows the real pictures, drawn by the terminal.
func TestGallery(t *testing.T) {
	t.Parallel()

	paintings()
	fetch, opts := painted, demo.Options("gallery", 116, 34, effects.Mouse())
	if demo.Recording() {
		fetch = downloadOrPaint
		opts = append(opts, steep.WithProgramOptions(tea.WithImageProtocol(tea.ImageProtocolKitty)))
	}
	h := steep.NewHarness(t, newModel(fetch), opts...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	settle := func() { h.WaitSettle(steep.WithSettle(400 * time.Millisecond)) }
	snap := func(name string) {
		if !demo.Recording() {
			h.AssertSnapshot(snapshot.WithSuffix(name))
		}
	}

	h.Wait("The Harvesters").WaitNot("Loading…")
	settle()
	snap("wall")
	beat(1200)

	// The wheel zooms around the pointer, and dragging pans, as the arrows do
	// until there's no more to see.
	h.Key("right")
	beat(250)
	h.Key("right")
	beat(400)
	h.Key("enter").Wait("3 of 9").Wait("Pieter Bruegel")
	settle()
	snap("open")
	beat(1000)
	const x, y = 80, 22
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, x, y)
	beat(400)
	for range 4 {
		h.Wheel(vt.MouseWheelUp, x, y)
		beat(180)
	}
	h.Wait("276%")
	beat(900)
	h.Mouse(vt.MousePress, vt.MouseLeft, x, y)
	for i := range 24 {
		h.Mouse(vt.MouseMotion, vt.MouseLeft, x-2*i, y-i/3)
		beat(30)
	}
	h.Mouse(vt.MouseRelease, vt.MouseLeft, x-46, y-7)
	beat(700)
	h.Key("left")
	settle()
	h.Wait("3 of 9").Wait("276%")
	beat(500)
	h.Key("0").Wait("113%")
	beat(600)
	h.Key("right").Wait("4 of 9").Wait("Johannes Vermeer")
	beat(1000)
	h.Key("esc").WaitNot("4 of 9")
	settle()

	// Any terminal can draw them with half blocks.
	h.Key("b").Wait("drawn with half blocks")
	beat(1500)
	h.Key("b")
	beat(700)

	// The article reads its figures as they come into sight.
	h.Key("tab").Wait("Pictures in a page").Wait("Katsushika Hokusai")
	beat(700)
	for range 14 {
		h.Key("down")
		beat(80)
	}
	h.Wait("Earthrise — NASA")
	beat(1500)
	h.Key("q")
	h.WaitFinished()
}

// The terminal draws the pictures in sight, around the one that's open.
func TestGalleryImages(t *testing.T) {
	t.Parallel()

	m := newModel(painted)
	run := func(msgs ...tea.Msg) {
		for _, msg := range msgs {
			m.Update(msg)
			m.View()
		}
	}
	run(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20}, tea.WindowSizeMsg{Width: 116, Height: 34})
	// Read them all, in place of the commands.
	for i, p := range m.photos {
		p.SetImage(painting(i))
	}
	run(nil)
	count := func() (pictures, pieces int) {
		seen := map[image.Point]bool{}
		for _, im := range m.View().Images {
			if !im.Clip.Empty() {
				pieces++
			}
			seen[image.Pt(im.X, im.Y)] = true
		}
		return len(seen), pieces
	}
	if n, pieces := count(); n != 9 || pieces != 9 {
		t.Errorf("the wall has %d pictures in %d pieces", n, pieces)
	}
	m.useHalfBlocks(true)
	if n, _ := count(); n != 0 {
		t.Errorf("with half blocks, the terminal draws %d pictures", n)
	}
}

// A picture that couldn't be downloaded says so, and r tries again. One that could
// is downloaded only once.
func TestGalleryOffline(t *testing.T) {
	t.Parallel()

	paintings()
	var online atomic.Bool
	var fetched atomic.Int32
	h := steep.NewHarness(t, newModel(func(ctx context.Context, url string) ([]byte, error) {
		if !online.Load() {
			return nil, errors.New("can't be downloaded")
		}
		fetched.Add(1)
		return painted(ctx, url)
	}), steep.WithWindowSize(116, 34), steep.WithTimeout(20*time.Second))
	h.Wait("Can't be downloaded").Wait("try again")
	online.Store(true)
	h.Key("r").WaitNot("Can't be downloaded").WaitNot("Loading…").WaitNot("try again")
	h.Key("enter").Wait("1 of 9").Key("esc").WaitNot("1 of 9")
	h.WaitSettle()
	if n := int(fetched.Load()); n != len(works) {
		t.Errorf("it downloaded %d files, for %d pictures", n, len(works))
	}
	h.Key("q")
	h.WaitFinished()
}

// downloadOrPaint paints the pictures that can't be downloaded, so that a recording
// doesn't depend on the network.
func downloadOrPaint(ctx context.Context, url string) ([]byte, error) {
	if b, err := download(ctx, url); err == nil {
		return b, nil
	}
	return painted(ctx, url)
}

// painted stands in for the web, with a picture as large as the real one. Its file
// is only the number of a painting, in a format of the tests' own.
func painted(_ context.Context, url string) ([]byte, error) {
	i := slices.IndexFunc(works, func(w work) bool { return w.url == url })
	if i < 0 {
		return nil, errors.New("not found")
	}
	return append([]byte(paintedMagic), byte(i)), nil
}

const paintedMagic = "painted:"

// Decoding files this large takes so long with the race detector that, on a busy
// machine, the loader gives up on them.
func init() {
	read := func(r io.Reader) (image.Image, error) {
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		return paintings()[b[len(paintedMagic)]], nil
	}
	image.RegisterFormat("painted", paintedMagic, read, func(r io.Reader) (image.Config, error) {
		img, err := read(r)
		if err != nil {
			return image.Config{}, err
		}
		return image.Config{ColorModel: img.ColorModel(), Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}, nil
	})
}

// paintings returns the painting for each of the works. The tests call it before the
// program starts, so that the loader doesn't wait for it.
var paintings = sync.OnceValue(func() []image.Image {
	imgs := make([]image.Image, len(works))
	for i := range works {
		imgs[i] = painting(i)
	}
	return imgs
})

// painting is a sky over a field, in colors of its own for each of the works.
func painting(i int) image.Image {
	size := works[i].size
	img := image.NewRGBA(image.Rectangle{Max: size})
	hue := uint8(20 * i)
	for y := range size.Y {
		shade := uint8(160 * y / size.Y)
		c := color.RGBA{hue, 80 + shade/2, 220 - shade/2, 255}
		if y > size.Y*2/3 {
			c = color.RGBA{220 - hue, 60 + shade/2, 40, 255}
		}
		for x := range size.X {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
