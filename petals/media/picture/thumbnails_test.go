// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"fmt"
	"strings"
	"testing"

	"bloomfx.dev/petals/internal/decode/decodetest"
	tea "charm.land/bubbletea/v2"
)

func numbered(n int) []*Picture {
	ps := make([]*Picture, n)
	for i := range ps {
		ps[i] = New(decodetest.Halves(200, 100)).Caption(fmt.Sprintf("pic %d", i))
	}
	return ps
}

func TestThumbnailsKeys(t *testing.T) {
	t.Parallel()
	// Three to a row, and three rows in sight of the four, the last with one.
	g := NewThumbnails(numbered(10)...).Tile(8, 2)
	onScreen(t, tea.ImageProtocolKitty, 34, 15, nil, child(g), func(s *screen) {
		g.FocusFrom(&s.focus).Focus()
		s.send(nil)
		for _, tt := range []struct {
			keys string
			want int
		}{
			{"left", 0},
			{"up", 0},
			{"right", 1},
			{"right right", 3},
			{"down", 6},
			{"right right", 8},
			{"down", 9}, // the last row is shorter
			{"down", 9},
			{"right", 9},
			{"up", 6},
			{"home", 0},
			{"right pgdown", 9},
			{"pgup", 1}, // back to its column
			{"end", 9},
		} {
			s.press(strings.Fields(tt.keys)...)
			if got, _ := g.Selected(); got != tt.want {
				t.Fatalf("%s: %d is selected, want %d", tt.keys, got, tt.want)
			}
			s.shows(fmt.Sprintf("pic %d", tt.want))
		}
		s.press("enter")
		if msg, ok := s.sent[len(s.sent)-1].(OpenMsg); !ok || msg.Index != 9 || msg.ID != g.ID() || msg.Picture != g.pics[9] {
			t.Errorf("enter sent %+v", s.sent[len(s.sent)-1])
		}
	})
}

func TestThumbnailsMouse(t *testing.T) {
	t.Parallel()
	opened := -1
	g := NewThumbnails(numbered(30)...).Tile(8, 2).OnOpen(func(msg OpenMsg) tea.Cmd { opened = msg.Index; return nil })
	onScreen(t, tea.ImageProtocolKitty, 34, 15, nil, child(g), func(s *screen) {
		s.click(15, 7)
		if i, _ := g.Selected(); i != 4 || !g.Focused() || opened != -1 {
			t.Errorf("a click selects %d, and opens %d", i, opened)
		}
		s.click(15, 7)
		if opened != 4 {
			t.Errorf("a double click opens %d", opened)
		}
		// The wheel leaves the selection, and only what's in sight is laid out.
		s.wheel(5, 5, -3)
		s.shows("pic 9", "pic 17")
		if i, _ := g.Selected(); i != 4 || len(s.boxes()) != 9 {
			t.Errorf("%d is selected, and %d are drawn", i, len(s.boxes()))
		}
		s.press("down")
		s.shows("pic 7")
	})
}

func TestThumbnailsEmpty(t *testing.T) {
	t.Parallel()
	g := NewThumbnails()
	onScreen(t, tea.ImageProtocolKitty, 34, 15, nil, child(g), func(s *screen) {
		g.FocusFrom(&s.focus).Focus()
		s.press("down", "enter", "pgdown", "end", "home")
		s.shows("No pictures")
		if i, p := g.Selected(); i != -1 || p != nil {
			t.Errorf("%d is selected", i)
		}
	})
}

// The selection follows its picture.
func TestThumbnailsPictures(t *testing.T) {
	t.Parallel()
	ps := numbered(5)
	g := NewThumbnails(ps...).Select(3)
	if i, _ := g.Pictures(ps[2:]...).Selected(); i != 1 {
		t.Errorf("%d is selected", i)
	}
	if i, _ := g.Pictures(ps[:2]...).Selected(); i != 0 {
		t.Errorf("%d is selected once it's gone", i)
	}
}

// Keys work before the first frame too, one thumbnail to a row.
func TestThumbnailsBeforeLayout(t *testing.T) {
	t.Parallel()
	g := NewThumbnails(numbered(30)...)
	g.Focus()
	g.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	g.HandleKey(tea.KeyPressMsg{Code: tea.KeyPgDown})
	g.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight})
	if i, _ := g.Selected(); i != 3 {
		t.Errorf("%d is selected", i)
	}
}

// Without the focus, they take no keys.
func TestThumbnailsWithoutFocus(t *testing.T) {
	t.Parallel()
	g := NewThumbnails(numbered(30)...).Tile(8, 2)
	onScreen(t, tea.ImageProtocolKitty, 34, 15, nil, child(g), func(s *screen) {
		g.FocusFrom(&s.focus)
		s.focus.Set("elsewhere")
		s.send(nil)
		s.press("pgdown", "down", "right")
		if i, _ := g.Selected(); i != 0 {
			t.Errorf("%d is selected", i)
		}
	})
}

// TestThumbnailsWheelFromSelected checks that the wheel goes on from the
// pictures in sight, with one selected before the first layout.
func TestThumbnailsWheelFromSelected(t *testing.T) {
	t.Parallel()
	g := NewThumbnails(numbered(30)...).Tile(8, 2).Select(25)
	onScreen(t, tea.ImageProtocolKitty, 34, 15, nil, child(g), func(s *screen) {
		s.shows("pic 18", "pic 26")
		s.wheel(5, 5, -1)
		s.shows("pic 21", "pic 29")
	})
}
