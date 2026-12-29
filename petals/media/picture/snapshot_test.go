// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"image"
	"image/color"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/colorprofile"
)

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true.

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, one with 16 colors, and one without
// any. None can draw images.
func terminals() map[string]terminal {
	return map[string]terminal{
		"truecolor": {style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)), colorprofile.TrueColor},
		"16":      {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor": {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
}

func (tm terminal) render(w, h int, c bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(tm.theme))
	ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	return ui.Render(w, h, c)
}

// sky returns an image of a gradient, with a sun on it.
func sky(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{uint8(40 + 200*y/h), uint8(60 + 60*y/h), uint8(160 - 60*y/h), 255} //nolint:gosec // up to 240
			if dx, dy := x-w*2/3, y-h/2; dx*dx+dy*dy < h*h/25 {
				c = color.RGBA{255, 220, 120, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestPictureSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for size, box := range map[string]bloom.Size{"wide": {W: 60, H: 12}, "narrow": {W: 24, H: 12}} {
			t.Run(depth+"-"+size, func(t *testing.T) {
				t.Parallel()
				loader := NewLoader(nil)
				failed := loader.Open("missing.png")
				failed.err = errNotImage
				snapshot.RequireEqual(t, tm.render(box.W, box.H, bloom.Row(
					bloom.Fill(New(sky(60, 40)).Alt("Sunset over the bay").Caption("Sunset, 21:04")),
					bloom.Fill(bloom.Column(bloom.Fill(loader.Open("photo.jpg").Sizing(Fill)), bloom.Fill(failed), bloom.Fixed(1, loader.Open("one row.png")))),
				).Gap(1)))
			})
		}
	}
}

func TestThumbnailsSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for size, box := range map[string]bloom.Size{"wide": {W: 60, H: 14}, "narrow": {W: 20, H: 14}} {
			t.Run(depth+"-"+size, func(t *testing.T) {
				t.Parallel()
				g := NewThumbnails(
					New(sky(60, 40)).Alt("sunset.png").Caption("Sunset"),
					New(sky(30, 60)).Alt("tall.png").Caption("A picture with a long caption"),
					NewLoader(nil).Open("photo.jpg").Caption("Photo"),
					New(sky(90, 20)).Alt("wide.png").Caption("Wide"),
				).Tile(14, 4).Select(1)
				g.Focus()
				snapshot.RequireEqual(t, tm.render(box.W, box.H, g))
			})
		}
	}
}

func TestViewerSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		t.Run(depth, func(t *testing.T) {
			t.Parallel()
			fits, zoomed := NewViewer(New(sky(300, 200)).Alt("Sunset")), NewViewer(New(sky(300, 200)).Alt("Sunset"))
			zoomed.Focus()
			page := bloom.Row(bloom.Fill(fits), bloom.Fill(zoomed)).Gap(1)
			tm.render(60, 12, page)
			zoomed.ZoomTo(3)
			zoomed.PanBy(10, 0)
			snapshot.RequireEqual(t, tm.render(60, 12, page))
		})
	}
}
