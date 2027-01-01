// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package handle

import (
	"slices"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// rig is a panel of size cells with an edge in the middle of the screen. sent is what
// the edge asked for: the size, and 1000 more once it's done.
type rig struct {
	ui     *bloom.Root
	h      Handle
	e      Edge
	size   int
	sent   []int
	resets int
}

func newRig(down, before bool) *rig {
	r := &rig{ui: bloom.New(), size: 10}
	r.e = Edge{
		Down: down, Before: before,
		Size: func() int { return r.size },
		Drag: func(size int, done bool) tea.Cmd {
			r.size = size
			if done {
				size += 1000
			}
			r.sent = append(r.sent, size)
			return nil
		},
		Reset: func() tea.Cmd { r.resets++; return nil },
		Step: func(by int) func() tea.Cmd {
			to := min(max(r.size+by, 0), 20)
			if to == r.size {
				return nil
			}
			return func() tea.Cmd { r.size = to; return nil }
		},
	}
	r.draw()
	return r
}

func (r *rig) draw() {
	edge := bloom.Fixed(1, bloom.Text("|")).ID("edge").On(r.h.Mouse(r.e)...)
	if r.e.Down {
		r.ui.Render(41, 21, bloom.Column(bloom.Fixed(10, nil), edge, bloom.Fill(nil)))
		return
	}
	r.ui.Render(41, 21, bloom.Row(bloom.Fixed(20, nil), edge, bloom.Fill(nil)))
}

func (r *rig) mouse(msgs ...tea.Msg) {
	for _, msg := range msgs {
		r.ui.Update(msg)
		r.draw()
	}
}

func down(x, y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }
func move(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft} }
func up(x, y int) tea.Msg   { return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft} }

func TestDrag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		down, before bool
		msgs         []tea.Msg
		want         []int
	}{
		{"right", false, false, []tea.Msg{down(20, 0), move(23, 0), move(17, 0), up(17, 0)}, []int{13, 7, 1007}},
		{"before", false, true, []tea.Msg{down(20, 0), move(23, 0), move(17, 0), up(17, 0)}, []int{7, 13, 1013}},
		{"down", true, false, []tea.Msg{down(5, 10), move(5, 12), up(5, 13)}, []int{12, 1013}},
		{"down before", true, true, []tea.Msg{down(5, 10), move(5, 12), up(5, 12)}, []int{8, 1008}},
		{"past zero", false, false, []tea.Msg{down(20, 0), move(5, 0), up(5, 0)}, []int{-5, 995}},
		{"along the edge", false, false, []tea.Msg{down(20, 0), move(20, 3), up(20, 3)}, nil},
		{"there and back", false, false, []tea.Msg{down(20, 0), move(21, 0), move(20, 0), up(20, 0)}, []int{11, 10, 1010}},
		{"a click", false, false, []tea.Msg{down(20, 0), up(20, 0)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(tt.down, tt.before)
			r.mouse(tt.msgs...)
			if !slices.Equal(r.sent, tt.want) {
				t.Errorf("sent %v, want %v", r.sent, tt.want)
			}
			if r.h.Held() {
				t.Error("still held")
			}
		})
	}
}

func TestStates(t *testing.T) {
	t.Parallel()

	r := newRig(false, false)
	r.mouse(tea.MouseMotionMsg{X: 20})
	if !r.h.Hovered() || r.h.Held() {
		t.Error("not hovered, or held already")
	}
	r.mouse(down(20, 0), move(25, 0))
	if !r.h.Held() {
		t.Error("not held")
	}
	r.mouse(up(25, 0), tea.MouseMotionMsg{X: 30})
	if r.h.Hovered() || r.h.Held() {
		t.Error("still hovered or held")
	}
	r.mouse(down(20, 0), up(20, 0), down(20, 0), up(20, 0))
	if r.resets != 1 {
		t.Errorf("%d resets", r.resets)
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()

	keys := Keys{
		Left: key.New("left", "", "left"), Right: key.New("right", "", "right"),
		Up: key.New("up", "", "up"), Down: key.New("down", "", "down"),
		Back: key.New("back", "", "b"), Forward: key.New("forward", "", "f"),
		Min: key.New("min", "", "home"), Max: key.New("max", "", "end"),
		Reset: key.New("reset", "", "enter"),
	}
	left, right := tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyRight}
	upKey, downKey := tea.KeyPressMsg{Code: tea.KeyUp}, tea.KeyPressMsg{Code: tea.KeyDown}
	back, forward := tea.KeyPressMsg{Code: 'b', Text: "b"}, tea.KeyPressMsg{Code: 'f', Text: "f"}
	home, end := tea.KeyPressMsg{Code: tea.KeyHome}, tea.KeyPressMsg{Code: tea.KeyEnd}
	tests := []struct {
		name         string
		down, before bool
		press        tea.KeyPressMsg
		from, want   int
		unused       bool
	}{
		{"left", false, false, left, 10, 9, false},
		{"right", false, false, right, 10, 11, false},
		{"left before", false, true, left, 10, 11, false},
		{"up", true, false, upKey, 10, 9, false},
		{"down before", true, true, downKey, 10, 9, false},
		{"up beside", false, false, upKey, 10, 10, true},
		{"back", false, false, back, 10, 5, false},
		{"forward before", false, true, forward, 10, 5, false},
		{"smallest", false, false, home, 10, 0, false},
		{"largest before", false, true, end, 10, 20, false},
		{"at the end", false, false, right, 20, 20, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(tt.down, tt.before)
			r.size = tt.from
			_, used := key.Run(tt.press, r.e.Keys(keys)...)
			if r.size != tt.want || used == tt.unused {
				t.Errorf("size %d, used %t; want %d", r.size, used, tt.want)
			}
		})
	}
}

func TestLine(t *testing.T) {
	t.Parallel()

	line := Line{Down: true, Line: "-", Grip: "=", GripLen: 3}
	titled := line
	titled.Start, titled.End, titled.Corners = bloom.Text("logs"), bloom.Text("x"), [2]string{"/", "%"}
	for name, tc := range map[string]struct {
		line Line
		w, h int
		want string
	}{
		"plain":   {line, 9, 1, "---===---"},
		"short":   {line, 4, 1, "----"},
		"titled":  {titled, 16, 1, "/-logs-===---x-%"},
		"corners": {Line{Down: true, Line: "-", Grip: "=", GripLen: 3, Corners: [2]string{"/", "%"}}, 6, 1, "/----%"},
		"upright": {Line{Line: "|", Grip: "#", GripLen: 1, Corners: [2]string{"/", ""}}, 1, 5, "/\n|\n#\n|\n|"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := ansi.Strip(bloom.New().Render(tc.w, tc.h, tc.line)); got != tc.want {
				t.Errorf("it's %q, not %q", got, tc.want)
			}
		})
	}
}
