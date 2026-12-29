// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"testing/fstest"
	"time"
)

const layerGo = `package layer

import "slices"

// Layer is one sheet of cells, drawn over those below it.
type Layer struct {
	Name string
	Z    int
	Open bool
}

// Above reports whether l is drawn over o.
func (l Layer) Above(o Layer) bool { return l.Z > o.Z }

// Top returns the open layer that is drawn last.
func Top(ls []Layer) (Layer, bool) {
	ls = slices.DeleteFunc(slices.Clone(ls), func(l Layer) bool { return !l.Open })
	if len(ls) == 0 {
		return Layer{}, false
	}
	return slices.MaxFunc(ls, func(a, b Layer) int { return a.Z - b.Z }), true
}
`

const stackGo = `package layer

// Stack holds the layers that are open, with the last one on top.
type Stack struct {
	layers []Layer
}

// Push opens l over the rest.
func (s *Stack) Push(l Layer) {
	l.Z, l.Open = len(s.layers), true
	s.layers = append(s.layers, l)
}

// Pop closes the layer on top.
func (s *Stack) Pop() (Layer, bool) {
	if len(s.layers) == 0 {
		return Layer{}, false
	}
	top := s.layers[len(s.layers)-1]
	s.layers = s.layers[:len(s.layers)-1]
	return top, true
}
`

const readme = `# Bloom

Bloom lays out terminal programs as a tree of nodes.

## Use it

    go get bloomfx.dev/bloom

Layers, focus, and the mouse work without any arithmetic.
`

// project returns the files of a project, in memory.
func project() fs.FS {
	at := time.Date(2026, 3, 4, 15, 6, 0, 0, time.UTC)
	fsys := fstest.MapFS{}
	add := func(name, text string, mode fs.FileMode) {
		at = at.Add(-7 * time.Hour)
		fsys[name] = &fstest.MapFile{Data: []byte(text), Mode: mode, ModTime: at}
	}
	add("code/bloom/layer/layer.go", layerGo, 0o644)
	add("code/bloom/layer/stack.go", stackGo, 0o644)
	add("code/bloom/layer/layer_test.go", "package layer\n\nimport \"testing\"\n\nfunc TestTop(t *testing.T) {}\n", 0o644)
	add("code/bloom/fx/fade.go", "package fx\n\n// Fade is how opaque a node is.\ntype Fade float64\n", 0o644)
	add("code/bloom/fx/slide.go", "package fx\n\n// Slide is how far a node has to go.\ntype Slide struct{ X, Y int }\n", 0o644)
	add("code/bloom/assets/sunset.png", string(sunset(120, 72)), 0o644)
	add("code/bloom/assets/icon.png", string(sunset(32, 32)), 0o644)
	add("code/bloom/.env", "BLOOM_TOKEN=not-a-real-one\n", 0o600)
	add("code/bloom/.gitignore", "/dist\n*.test\n", 0o644)
	add("code/bloom/README.md", readme, 0o644)
	add("code/bloom/go.mod", "module bloomfx.dev/bloom\n\ngo 1.26\n", 0o644)
	add("code/bloom/release.sh", "#!/bin/sh\nset -eu\ngo test ./...\ngit push --tags\n", 0o755)
	add("code/steep/go.mod", "module getsteep.dev/steep\n\ngo 1.26\n", 0o644)
	add("code/steep/harness.go", "package steep\n", 0o644)
	add("notes.txt", "water the plants\n", 0o644)
	return fsys
}

// sunset returns a PNG image of a sun over the sea, w×h pixels large.
func sunset(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	mix := func(a, b color.NRGBA, t float64) color.NRGBA {
		at := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*min(max(t, 0), 1)) }
		return color.NRGBA{at(a.R, b.R), at(a.G, b.G), at(a.B, b.B), 255}
	}
	night, dusk := color.NRGBA{38, 30, 84, 255}, color.NRGBA{250, 134, 92, 255}
	sun, sea := color.NRGBA{255, 226, 138, 255}, color.NRGBA{22, 36, 74, 255}
	horizon := float64(h) * 0.64
	for y := range h {
		for x := range w {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			c := mix(night, dusk, fy/horizon)
			if math.Hypot(fx-float64(w)/2, fy-horizon) < float64(h)*0.3 {
				c = sun
			}
			if fy > horizon {
				// The sun's reflection narrows, and breaks up in the waves.
				c = mix(dusk, sea, (fy-horizon)/float64(h)*4+0.3)
				if math.Abs(fx-float64(w)/2) < float64(h)*0.3-(fy-horizon)*0.5 && y%4 < 2 {
					c = mix(sun, sea, 0.25)
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}
