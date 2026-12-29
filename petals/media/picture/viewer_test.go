// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"image"
	"math"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/decode/decodetest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func viewing(t *testing.T, p *Picture, w, h int, fn func(s *screen, v *Viewer)) {
	t.Helper()
	v := NewViewer(p)
	onScreen(t, tea.ImageProtocolKitty, w, h, nil, child(v), func(s *screen) {
		v.FocusFrom(&s.focus).Focus()
		s.send(nil)
		fn(s, v)
	})
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// under returns the point of the image at the middle of a cell.
func (v *Viewer) under(x, y int) point {
	g, _ := v.geometry()
	at := g.at(image.Pt(x, y))
	return point{g.middle.x + at.x/g.scale, g.middle.y + at.y/g.scale}
}

func TestViewerZoom(t *testing.T) {
	t.Parallel()
	// The image takes 400×200 of the 400×400 pixels.
	viewing(t, New(decodetest.Halves(1600, 800)), 40, 20, func(s *screen, v *Viewer) {
		if !v.Fits() || !near(v.Zoom(), 0.25) {
			t.Fatalf("it starts at %v", v.Zoom())
		}
		s.shows("25%")

		// The wheel keeps what's under the pointer there.
		was := v.under(30, 11)
		s.wheel(30, 11, 5)
		if now := v.under(30, 11); !near(now.x, was.x) {
			t.Errorf("%v was under the pointer, and now %v", was, now)
		}
		if v.Fits() || v.Zoom() < 0.7 {
			t.Errorf("it's at %v", v.Zoom())
		}

		// It stops at the actual size, which no step ends on.
		s.wheel(30, 11, 2)
		s.shows("100%")
		if !near(v.Zoom(), 1) {
			t.Errorf("it's at %v", v.Zoom())
		}
		was = v.under(20, 5)
		s.wheel(20, 5, 3)
		if now := v.under(20, 5); !near(now.x, was.x) || !near(now.y, was.y) {
			t.Errorf("%v was under the pointer, and now %v", was, now)
		}
		s.wheel(30, 11, 40)
		if !near(v.Zoom(), zoomMax) {
			t.Errorf("it zooms in to %v", v.Zoom())
		}
		s.wheel(30, 11, -40)
		if !v.Fits() {
			t.Errorf("it zooms out to %v", v.Zoom())
		}

		for k, want := range map[string]float64{"+": 0.3125, "1": 1, "0": 0.25, "-": 0.25} {
			v.Fit()
			s.press(k)
			if !near(v.Zoom(), want) {
				t.Errorf("%s: it's at %v, want %v", k, v.Zoom(), want)
			}
		}
	})
}

// A small image starts no larger than it does as a Picture.
func TestViewerSmall(t *testing.T) {
	t.Parallel()
	viewing(t, New(decodetest.Halves(20, 20)), 40, 20, func(s *screen, v *Viewer) {
		if !near(v.Zoom(), 2) {
			t.Errorf("it starts at %v", v.Zoom())
		}
		s.press("-", "-", "-", "-", "-")
		if !near(v.Zoom(), 1) {
			t.Errorf("it zooms out to %v", v.Zoom())
		}
		s.press("+", "+", "+", "+", "+", "+")
		if got := s.boxes(); len(got) == 0 || got[0].Dx() < 5 {
			t.Errorf("it's at %v", got)
		}
	})
}

func TestViewerPan(t *testing.T) {
	t.Parallel()
	viewing(t, New(decodetest.Halves(1600, 1600)), 40, 20, func(s *screen, v *Viewer) {
		s.press("1")
		if !near(v.at.x, 0.5) {
			t.Fatalf("it's at %v", v.at)
		}
		visible := func() image.Rectangle {
			g, _ := v.geometry()
			r, _ := g.visible()
			return r
		}
		if got, want := visible(), image.Rect(600, 600, 1000, 1000); got != want {
			t.Errorf("it shows %v, want %v", got, want)
		}
		s.press("right", "down")
		if got, want := visible(), image.Rect(650, 640, 1050, 1040); got != want {
			t.Errorf("after two keys, it shows %v, want %v", got, want)
		}

		// The image moves with the pointer, and stops at its edge.
		s.send(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft})
		s.send(tea.MouseMotionMsg{X: 10, Y: 6, Button: tea.MouseLeft})
		if got, want := visible(), image.Rect(600, 620, 1000, 1020); got != want {
			t.Errorf("dragged, it shows %v, want %v", got, want)
		}
		s.send(tea.MouseMotionMsg{X: 200, Y: 6, Button: tea.MouseLeft})
		s.send(tea.MouseMotionMsg{X: 10, Y: 6, Button: tea.MouseLeft})
		s.send(tea.MouseReleaseMsg{X: 10, Y: 6, Button: tea.MouseLeft})
		if got, want := visible(), image.Rect(600, 620, 1000, 1020); got != want {
			t.Errorf("dragged past the edge and back, it shows %v, want %v", got, want)
		}
		v.PanBy(-1000, 0)
		if visible().Min.X != 0 {
			t.Errorf("it stops at %v", visible())
		}
	})
}

// An arrow that has nowhere to go is the program's.
func TestViewerPassesKeys(t *testing.T) {
	t.Parallel()
	v := NewViewer(New(decodetest.Halves(400, 200)))
	next := 0
	root := func() bloom.Child {
		return bloom.Column(bloom.Fill(v)).Keys(key.Do(key.New("t.next", "next", "right"), func() tea.Cmd { next++; return nil }))
	}
	onScreen(t, tea.ImageProtocolKitty, 40, 20, nil, root, func(s *screen) {
		v.FocusFrom(&s.focus).Focus()
		s.press("right")
		if next != 1 {
			t.Errorf("all of the image shows, and right went to the program %d times", next)
		}
		v.ZoomTo(2)
		s.press("right")
		if next != 1 {
			t.Error("the program took a key that pans")
		}
		v.PanBy(1000, 0)
		s.press("right")
		if next != 2 {
			t.Error("the edge took the key")
		}
	})
}

func TestViewerDoubleClick(t *testing.T) {
	t.Parallel()
	viewing(t, New(decodetest.Halves(1600, 1600)), 40, 20, func(s *screen, v *Viewer) {
		was := v.under(12, 8)
		s.click(12, 8)
		s.click(12, 8)
		if now := v.under(12, 8); !near(v.Zoom(), 1) || !near(now.x, was.x) || !near(now.y, was.y) {
			t.Errorf("it's at %v, with %v under the pointer, which was %v", v.Zoom(), now, was)
		}
		s.send(tea.MouseMotionMsg{X: 13, Y: 8})
		s.click(20, 3)
		s.click(20, 3)
		if !v.Fits() {
			t.Errorf("it's at %v", v.Zoom())
		}
	})
}

// The part in sight is cut out only once, or it would be sent for each frame.
func TestViewerKeepsWhatItCut(t *testing.T) {
	t.Parallel()
	viewing(t, New(decodetest.Halves(1600, 1600)), 40, 20, func(s *screen, _ *Viewer) {
		s.press("1")
		was := s.last.Images[0].Image
		s.send(nil)
		if s.last.Images[0].Image != was {
			t.Error("the same part is another image")
		}
		s.press("right")
		if s.last.Images[0].Image == was {
			t.Error("another part is the same image")
		}
	})
}

// A viewer has all of an image read, though a thumbnail doesn't.
func TestViewerLoads(t *testing.T) {
	t.Parallel()
	l := NewLoader(files(map[string][]byte{"a.png": decodetest.PNG(1600, 1600)}))
	p := l.Open("a.png")
	v := NewViewer(nil)
	root := func() bloom.Child {
		if v.Picture() == nil {
			return bloom.Column(bloom.Fixed(5, p))
		}
		return v
	}
	onScreen(t, tea.ImageProtocolKitty, 40, 20, l, root, func(s *screen) {
		if got := p.Image().Bounds().Dx(); got != 100 {
			t.Errorf("the thumbnail has %d pixels", got)
		}
		v.Show(p)
		s.draw()
		if got := v.Zoom(); !near(got, 0.25) {
			t.Errorf("it starts at %v", got)
		}
		s.send(nil)
		if got := p.Image().Bounds().Dx(); got != 1600 {
			t.Errorf("it has %d pixels", got)
		}
	})
}

// A viewer that moves on lets go of what was read for it, but not of what's in
// sight elsewhere until that is read again.
func TestViewerLetsGo(t *testing.T) {
	t.Parallel()
	l := NewLoader(files(map[string][]byte{"a.png": decodetest.PNG(1600, 1600), "b.png": decodetest.PNG(1600, 1600)}))
	a, b := l.Open("a.png"), l.Open("b.png")
	v := NewViewer(a)
	beside := false
	root := func() bloom.Child {
		if beside {
			return bloom.Row(bloom.Fill(v), bloom.Fixed(10, bloom.Column(bloom.Fixed(5, a))))
		}
		return v
	}
	onScreen(t, tea.ImageProtocolKitty, 40, 20, l, root, func(s *screen) {
		v.Show(b)
		s.send(nil)
		if a.Image() != nil || b.Image() == nil || b.Image().Bounds().Dx() != 1600 {
			t.Errorf("a is %v, and b %v", a.Image() != nil, b.Image() != nil)
		}
		beside = true
		v.Show(a)
		s.send(nil)
		if a.Image() == nil || a.Image().Bounds().Dx() != 1600 {
			t.Fatal("a isn't read again")
		}
		v.Show(b)
		if a.Image() == nil {
			t.Error("a is gone while it's in sight")
		}
		s.send(nil)
		if a.Image() == nil || a.Image().Bounds().Dx() != 100 {
			t.Error("a isn't read at the size it has beside the viewer")
		}

		// The image that shows until a is read again isn't kept either.
		v.Show(a)
		s.send(nil)
		beside = false
		a.Reload()
		v.Show(b)
		s.send(nil)
		if a.Image() != nil {
			t.Error("a is kept after it was reloaded")
		}

		// An image from the program is its own to keep.
		v.Show(a)
		s.send(nil)
		beside = false
		v.Show(b)
		own := decodetest.Halves(1600, 1600)
		a.SetImage(own)
		s.send(nil)
		if a.Image() != image.Image(own) {
			t.Error("the image that a was given is gone")
		}
	})
}

// The canvas can have a border, which the image stays inside of.
func TestViewerFrame(t *testing.T) {
	t.Parallel()
	viewing(t, New(decodetest.Halves(1600, 800)), 24, 12, func(s *screen, v *Viewer) {
		v.StylesFunc(func(sc style.Scope) ViewerStyles {
			st := DefaultViewerStyles(sc)
			st.Canvas = st.Canvas.Border(lipgloss.NormalBorder()).Padding(0, 1)
			return st
		})
		s.send(nil)
		if got := s.boxes(); len(got) != 1 || got[0] != image.Rect(2, 3, 22, 8) {
			t.Errorf("it's at %v", got)
		}
		// The cell at 11, 5 is the last one left of the middle.
		s.wheel(11, 5, 3)
		if now := v.under(9, 4); !near(now.x, 800-0.5*10/0.125) {
			t.Errorf("%v is under the pointer", now)
		}
	})
}

// structImage is an image that == panics for.
type structImage struct {
	image.Image

	_ []string
}

func TestViewerOddImage(t *testing.T) {
	t.Parallel()
	viewing(t, New(structImage{Image: decodetest.Halves(1600, 1600)}), 40, 20, func(s *screen, _ *Viewer) {
		s.press("1")
		s.send(nil)
		if len(s.boxes()) != 1 {
			t.Error("it's gone")
		}
	})
}
