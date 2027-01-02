// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
)

// throw drags from one cell to another, and lets go while still moving.
func throw(h *steep.Harness, from, to [2]int) {
	const frames = 20
	h.Mouse(vt.MousePress, vt.MouseLeft, from[0], from[1])
	for i := 1; i <= frames; i++ {
		x := from[0] + (to[0]-from[0])*i/frames
		y := from[1] + (to[1]-from[1])*i/frames
		h.Mouse(vt.MouseMotion, vt.MouseLeft, x, y).Sleep(demo.Hold(30 * time.Millisecond))
	}
	h.Mouse(vt.MouseRelease, vt.MouseLeft, to[0], to[1])
}

func TestPixels(t *testing.T) {
	t.Parallel()

	// Every pixel changes in every frame, so the recording has fewer of them than
	// others do, to stay small.
	opts := append(demo.Options("pixels", 120, 36, effects.Mouse()),
		steep.WithProgramOptions(options()...),
		steep.WithRecording(reel.Profile{FPS: 15}), steep.WithTimeout(30*time.Second))
	h := steep.NewHarness(t, newModel(), opts...)
	h.Wait("bloom · pixels").Wait("planet").Wait("aurora").Sleep(demo.Hold(1500 * time.Millisecond))

	// Throw the planet, and zoom in on it.
	throw(h, [2]int{24, 12}, [2]int{54, 16})
	h.Sleep(demo.Hold(900 * time.Millisecond))
	for range 5 {
		h.Wheel(vt.MouseWheelUp, 54, 16).Sleep(demo.Hold(90 * time.Millisecond))
	}
	h.Sleep(demo.Hold(900 * time.Millisecond))

	// The other scenes, each over another backdrop.
	for i, name := range []string{"rings", "liquid metal", "knot"} {
		h.Key("b").Wait(backdrops[i+1].name + ", ")
		h.Key("tab").Wait(name).Sleep(demo.Hold(1500 * time.Millisecond))
	}
	h.Key("s").Sleep(demo.Hold(1200 * time.Millisecond))

	h.Key("d").Wait("Pixels all the way down").Sleep(demo.Hold(1500 * time.Millisecond))
	h.Key("esc").WaitNot("Pixels all the way down")

	h.Key("f").WaitNot("in flight").Sleep(demo.Hold(1500 * time.Millisecond))
	h.Key("f").Wait("in flight")
	h.Key("space").Wait("play (paused)").Sleep(demo.Hold(400 * time.Millisecond))
	h.Key("q")
	h.WaitFinished()
}

// It draws at any size, and says what it needs without colors.
func TestSizes(t *testing.T) {
	t.Parallel()

	m := newModel()
	m.flow.burst(20)
	m.dialog.Toggle()
	for _, s := range []bloom.Size{{}, {W: 1, H: 1}, {W: 5, H: 3}, {W: 40, H: 9}, {W: 60, H: 60}, {W: 200, H: 12}} {
		for m.scene = range scenes {
			m.ui.ViewSize(s.W, s.H, bloom.LayoutFunc(m.layout))
		}
	}

	h := steep.NewHarness(t, newModel(), steep.WithWindowSize(80, 24), steep.WithColor(steep.ColorASCII))
	h.Wait("needs a terminal with colors").Key("q")
	h.WaitFinished()
}

// BenchmarkScene times working out a frame of each scene, on all cores.
func BenchmarkScene(b *testing.B) {
	for _, s := range scenes {
		b.Run(s.name, func(b *testing.B) {
			v := newModel().cam.view()
			var r raster
			for i := 0; b.Loop(); i++ {
				r.fill(150, 100, func(x, y int) color.NRGBA {
					return s.at(v.ray(float64(x)/50-1.5, 1-float64(y)/50), v, 0.01, float64(i)/fps)
				})
			}
		})
	}
}
