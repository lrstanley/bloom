// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"image/color"
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
)

// Scene is what a [Backdrop] shows.
type Scene uint8

// Scenes.
const (
	// Rain is streams of glyphs that fall, each led by a bright one.
	Rain Scene = iota
	// Starfield is a flight through stars.
	Starfield
	// Fire is flames along the bottom, with embers that rise from them.
	Fire
	// Plasma is slow waves that run through the colors of the theme.
	Plasma
	// Aurora is curtains of light in the night sky, over hills.
	Aurora
	// Blossom is a tree that grows until it's in full bloom, in about 13 seconds. The wind then
	// carries its petals across the screen. It stands to the left where there's room, as the
	// middle is for what's in front of it.
	Blossom
)

// spec is what makes up a scene.
type spec struct {
	name string
	draw func(f *field, t float64, seed uint32)
	// glyphs is whether it's made of characters, and not of pixels.
	glyphs bool
	// from is how many seconds in it starts, and still what it shows while it doesn't move.
	from, still float64
	strength    float64
	// colors returns those that it has without tones of the program's own.
	colors func(p paints) []color.Color
	// keep is how many of them stay with tones of the program's own, such as the wood of a tree.
	keep int
}

var specs = [...]spec{
	Rain: {
		name: "rain", draw: drawRain, glyphs: true, from: 20, still: 20, strength: 0.85,
		colors: func(p paints) []color.Color { return []color.Color{p.tone(style.Success), p.text} },
	},
	Starfield: {
		name: "starfield", draw: drawStarfield, from: 20, still: 20, strength: 0.95,
		colors: func(p paints) []color.Color {
			return []color.Color{p.text, p.tone(style.Info), p.tone(style.Secondary)}
		},
	},
	Fire: {
		name: "fire", draw: drawFire, from: 20, still: 20, strength: 0.85,
		colors: func(p paints) []color.Color {
			if !p.dark {
				// On a light page, the faintest color is the lightest.
				return []color.Color{p.tone(style.Warning), p.tone(style.Danger)}
			}
			return []color.Color{p.tone(style.Danger), p.tone(style.Warning), p.toward(style.Warning, p.text, 0.3)}
		},
	},
	Plasma: {
		name: "plasma", draw: drawPlasma, from: 20, still: 20, strength: 0.6,
		colors: func(p paints) []color.Color {
			return []color.Color{p.tone(style.Primary), p.tone(style.Secondary), p.tone(style.Info)}
		},
	},
	Aurora: {
		name: "aurora", draw: drawAurora, from: 20, still: 20, strength: 0.75,
		colors: func(p paints) []color.Color {
			return []color.Color{p.tone(style.Success), p.tone(style.Info), p.tone(style.Primary)}
		},
	},
	Blossom: {
		name: "blossom", draw: drawBlossom, still: grown + 27, strength: 0.9, keep: 1,
		colors: func(p paints) []color.Color {
			pale := p.text
			if !p.dark {
				pale = p.page
			}
			return []color.Color{p.subtle, p.tone(style.Danger), p.toward(style.Danger, pale, 0.55)}
		},
	},
}

func (s Scene) spec() *spec {
	if int(s) < len(specs) {
		return &specs[s]
	}
	return &specs[Rain]
}

// String returns the scene's name, such as "aurora".
func (s Scene) String() string {
	if int(s) < len(specs) {
		return specs[s].name
	}
	return "scene(" + strconv.Itoa(int(s)) + ")"
}

// Scenes returns every scene, for example for a picker.
func Scenes() []Scene { return []Scene{Rain, Starfield, Fire, Plasma, Aurora, Blossom} }

// paints are the colors of a theme that scenes are made of.
type paints struct {
	sc                 style.Scope
	text, subtle, page color.Color
	dark               bool
}

func (p paints) tone(t style.Tone) color.Color { return p.sc.ToneText(t).GetForeground() }

// toward returns the color of t, mixed with c if that's possible.
func (p paints) toward(t style.Tone, c color.Color, k float64) color.Color {
	a := p.tone(t)
	if !blend.Mixable(a, c) {
		return a
	}
	return blend.Mix(a, c, k)
}
