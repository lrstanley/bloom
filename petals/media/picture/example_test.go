// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture_test

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/media/picture"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// square returns a picture of one color.
func square(side int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{200, 80, 40, 255}), image.Point{}, draw.Src)
	return img
}

// A string has no images that a terminal draws, so these are half blocks.
func Example() {
	p := picture.New(square(6)).Alt("An orange square").Caption("Orange")
	fmt.Println(trim(bloom.New().Render(10, 4, p)))
	// Output:
	//   ▀▀▀▀▀▀
	//   ▀▀▀▀▀▀
	//   ▀▀▀▀▀▀
	//   Orange
}

func ExamplePicture_Sizing() {
	p := picture.New(square(200)).Sizing(picture.Crop)
	fmt.Println(trim(bloom.New().Render(12, 2, p)))
	// Output:
	// ▀▀▀▀▀▀▀▀▀▀▀▀
	// ▀▀▀▀▀▀▀▀▀▀▀▀
}

// gallery shows the images of a directory, and opens one in a viewer.
type gallery struct {
	ui     *bloom.Root
	loader *picture.Loader
	grid   *picture.Thumbnails
	viewer *picture.Viewer
}

func newGallery(dir string, names ...string) *gallery {
	g := &gallery{ui: bloom.New(), loader: picture.NewLoader(os.DirFS(dir)), viewer: picture.NewViewer(nil)}
	var ps []*picture.Picture
	for _, name := range names {
		ps = append(ps, g.loader.Open(name).Caption(name))
	}
	g.grid = picture.NewThumbnails(ps...).OnOpen(func(msg picture.OpenMsg) tea.Cmd {
		g.viewer.Show(msg.Picture)
		return g.viewer.Focus()
	})
	g.grid.Focus()
	return g
}

func (g *gallery) Init() tea.Cmd { return tea.Batch(g.ui.Init(), tea.RequestImageSupport) }

func (g *gallery) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := g.ui.Update(msg)
	load, _ := g.loader.Update(msg, g.ui.Frame())
	return g, tea.Batch(cmd, load)
}

func (g *gallery) View() tea.View {
	if g.viewer.Picture() != nil {
		return g.ui.View(g.viewer)
	}
	return g.ui.View(g.grid)
}

// The loader reads the pictures that are in sight, and all of the one that's
// open.
func ExampleLoader() { //nolint:testableexamples // it runs a program
	if _, err := tea.NewProgram(newGallery("photos", "harbor.jpg", "bridge.png")).Run(); err != nil {
		fmt.Println(err)
	}
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
