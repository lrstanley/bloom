// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"fmt"
	"image"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/decode/decodetest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

func TestSizing(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		w, h   int // of the image, in pixels
		sizing Sizing
		half   bool
		want   image.Rectangle // on 40×20 cells of 10×20 pixels
	}{
		"fit, wide":              {800, 200, Fit, false, image.Rect(0, 7, 40, 12)},
		"fit, tall":              {100, 800, Fit, false, image.Rect(17, 0, 22, 20)},
		"fit, small":             {20, 40, Fit, false, image.Rect(18, 8, 22, 12)},
		"fit, small half blocks": {20, 40, Fit, true, image.Rect(10, 0, 30, 20)},
		"fit, tiny half blocks":  {6, 6, Fit, true, image.Rect(17, 8, 23, 11)},
		"natural":                {100, 100, Natural, false, image.Rect(15, 7, 25, 12)},
		"natural, wide":          {1600, 400, Natural, false, image.Rect(0, 7, 40, 12)},
		"natural, a pixel":       {1, 1, Natural, false, image.Rect(19, 9, 20, 10)},
		"fill":                   {20, 40, Fill, false, image.Rect(0, 0, 40, 20)},
		"crop":                   {20, 40, Crop, false, image.Rect(0, 0, 40, 20)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := New(decodetest.Halves(tt.w, tt.h)).Sizing(tt.sizing)
			protocol := tea.ImageProtocolKitty
			if tt.half {
				protocol = tea.ImageProtocolHalfBlocks
			}
			onScreen(t, protocol, 40, 20, nil, child(p), func(s *screen) {
				if got, _ := s.ui.Frame().Rect(p.ID()); got != tt.want {
					t.Errorf("it's at %v, want %v", got, tt.want)
				}
				if tt.half {
					if len(s.boxes()) != 0 {
						t.Errorf("the terminal draws %v", s.boxes())
					}
				} else if got := s.boxes(); len(got) != 1 || got[0] != tt.want {
					t.Errorf("the terminal draws %v, want %v", got, tt.want)
				}
			})
		})
	}
}

// In a scroll, the room has no height, and a picture is as tall as its width makes
// it.
func TestSizingInScroll(t *testing.T) {
	t.Parallel()
	for sizing, want := range map[Sizing]image.Point{
		Fit: image.Pt(40, 20), Natural: image.Pt(30, 15), Fill: image.Pt(40, 20), Crop: image.Pt(40, 20),
	} {
		p := New(decodetest.Halves(300, 300)).Sizing(sizing)
		onScreen(t, tea.ImageProtocolKitty, 40, 10, nil, child(bloom.Scroll(p, 0)), func(s *screen) {
			if got, _ := s.ui.Frame().Rect(p.ID()); got.Size() != want {
				t.Errorf("%v: it's %v, want %v", sizing, got.Size(), want)
			}
		})
	}
}

func TestMaxAndCaption(t *testing.T) {
	t.Parallel()
	p := New(decodetest.Halves(800, 800)).Caption("Two halves").Max(20, 11)
	onScreen(t, tea.ImageProtocolKitty, 40, 15, nil, child(bloom.Column(p, bloom.Text("after"))), func(s *screen) {
		if got, want := s.boxes(), image.Rect(10, 0, 30, 10); len(got) != 1 || got[0] != want {
			t.Errorf("it's at %v, want %v", got, want)
		}
		s.shows("\n               Two halves\nafter")
	})
}

// Where a picture can't be drawn, its text shows.
func TestAlt(t *testing.T) {
	t.Parallel()
	p := New(decodetest.Halves(30, 20))
	onScreen(t, tea.ImageProtocolHalfBlocks, 30, 5, nil, child(p), func(s *screen) {
		s.shows("▀▀▀")
		for _, tt := range []struct {
			profile colorprofile.Profile
			half    bool
		}{
			{colorprofile.TrueColor, true},
			{colorprofile.ANSI256, true},
			{colorprofile.ANSI, false},
			{colorprofile.NoTTY, false},
			{colorprofile.ASCII, false},
		} {
			s.send(tea.ColorProfileMsg{Profile: tt.profile})
			if tt.half {
				s.shows("▀▀▀")
			} else {
				s.shows("Image, 30 × 20")
			}
		}
		p.Alt("Two halves")
		s.send(nil)
		s.shows("Two halves")

		// A terminal that draws images needs no colors for its text.
		s.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 10, CellHeight: 20})
		if len(s.boxes()) != 1 {
			t.Errorf("Sixel draws nothing:\n%s", s.text())
		}
		p.HalfBlocks(true)
		s.send(nil)
		s.shows("Two halves")
	})
}

func TestSetImage(t *testing.T) {
	t.Parallel()
	p := New(nil)
	onScreen(t, tea.ImageProtocolKitty, 20, 5, nil, child(p), func(s *screen) {
		s.shows("Image")
		p.SetImage(decodetest.Halves(50, 50))
		s.send(nil)
		if len(s.boxes()) != 1 || p.Image() == nil {
			t.Errorf("it doesn't show:\n%s", s.text())
		}
	})
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for want, s := range map[string]fmt.Stringer{
		"fit": Fit, "natural": Natural, "fill": Fill, "crop": Crop, "sizing(9)": Sizing(9),
	} {
		if got := s.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
