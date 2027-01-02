// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"image/color"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
)

// Styles is how a [Backdrop] looks. Get one from [StylesFor].
type Styles struct {
	// Colors are what the scene is colored with, from its faintest parts to its brightest. Those in
	// between are mixed.
	Colors []color.Color
	// Page is the color of what's behind the scene, which it's mixed with. Without one, or if the
	// terminal decides what one of the colors looks like, as it does with its own 16, a scene of
	// pixels is dithered instead.
	Page color.Color
	// Depth is how many colors there are. With [style.DepthNone], the scene is made of characters,
	// from "." to "@".
	Depth style.Depth
	// Strength is how much the scene stands out from the page, from 0 to 1.
	Strength float64
	// Motion is how much the scene moves. Anything less than [anim.Full] shows one still
	// frame. If the program's level, set with [anim.SetMotion], allows less, that applies.
	Motion anim.MotionLevel
}

// StylesFor returns the styles of scene for drawing on sc. Without tones, it has the colors
// that suit it, such as the danger and warning tones for [Fire]. With tones, it's a gradient of
// them.
func StylesFor(sc style.Scope, scene Scene, tones ...style.Tone) Styles {
	t, spec := sc.Theme(), scene.spec()
	p := paints{
		sc: sc, dark: t.Dark(), page: blend.PageOf(sc),
		text: sc.Text().GetForeground(), subtle: sc.Subtle().GetForeground(),
	}
	colors := spec.colors(p)
	if len(tones) > 0 {
		colors = append(colors[:spec.keep:spec.keep], blend.Tones(sc, tones)...)
	}
	if !spec.glyphs {
		// Body text has no color of its own with 16 colors, as the terminal picks it. That does
		// for glyphs, but a pixel needs one.
		for i, c := range colors {
			if !style.HasColor(c) {
				colors[i] = p.subtle
			}
		}
	}
	return Styles{Colors: colors, Page: p.page, Depth: t.Depth(), Strength: spec.strength, Motion: t.MotionLevel()}
}
