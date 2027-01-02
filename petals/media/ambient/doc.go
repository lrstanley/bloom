// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package ambient shows living backdrops behind a splash screen, a login or an empty page.
//
//	m.sky = ambient.New(ambient.Aurora)
//
//	// In Init. Pass every message to its Update.
//	return m.sky.Start()
//
//	// In the layout.
//	return m.sky.Behind(bloom.Fixed(44, m.login))
//
// # Scenes
//
//	rain       streams of glyphs that fall, each led by a bright one
//	starfield  a flight through stars
//	fire       flames along the bottom, with embers
//	plasma     slow waves that run through the colors of the theme
//	aurora     curtains of light in the night sky, over hills
//	blossom    a tree that grows, blossoms, and loses its petals to the wind
//
// All but the rain are made of pixels, two to a cell (see [bloom.Pixels]). [Backdrop.Show]
// changes the scene, and [Backdrop.Field] shows one of the program's own, from a function that
// returns how much light a pixel has.
//
// # Content in front
//
// [Backdrop.Behind] puts content in the middle, and fades the scene out around it, so that
// text is easy to read without a box. [Backdrop.Clearing] sets how far. A backdrop is also a
// child like any other, to place beneath a whole page:
//
//	bloom.Overlay(m.sky, bloom.Layer(m.page).Transparent())
//
// # Colors
//
// Each scene takes its colors from the theme, such as the danger and warning tones for the
// fire, and mixes them with the page. It suits dark and light themes. [Backdrop.Tone] gives it
// others, and [Backdrop.Strength] has it stand out more or less.
//
// Where colors can't be mixed, as with the terminal's own 16, the pixels are dithered. Without
// colors, the scene is made of characters, from "." for a little light to "@" for the most.
//
// # When it moves
//
// A backdrop draws 24 frames a second, or as many as [Backdrop.FPS] sets, and only while
// somebody can see it:
//
//   - While it isn't laid out, such as in a hidden tab, it stands still, and goes on from there
//     once it is.
//   - While the terminal is without focus, it draws fewer frames, and pauses after 30 seconds
//     (see [Backdrop.PauseAfter]). Terminals tell about focus only if the ReportFocus field of
//     the program's [tea.View] is set.
//   - With less than full motion (see [bloomfx.dev/bloom/anim.SetMotion]), and until it's
//     started, it shows a single still frame.
//
// Colors come in a limited number of steps, so that a pixel that hardly changes isn't sent to
// the terminal again. The plasma, the fire and the aurora still change most of the screen in each
// frame, which can be megabytes a second. Over a slow connection, prefer another, or lower
// [Backdrop.FPS].
//
// [tea.View]: https://pkg.go.dev/charm.land/bubbletea/v2#View
package ambient
