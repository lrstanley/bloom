// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"math"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func TestSquareMouse(t *testing.T) {
	t.Parallel()

	p := NewPicker()
	r := newRig(t, p)
	// The corners are the ends of both ranges.
	r.send(down(0, 0)).want(RGB{255, 255, 255}, false)
	r.send(up(0, 0)).want(RGB{255, 255, 255}, true)
	if !r.focus.Is("pick/square") {
		t.Errorf("the focus is on %q", r.focus.Current())
	}
	// A drag goes on outside the square, and stays at its edge.
	r.send(down(15, 4), move(60, -2)).want(RGB{255, 0, 0}, false, false)
	r.send(move(61, -2)).want(RGB{255, 0, 0}) // still the same corner
	r.send(up(61, -2)).want(RGB{255, 0, 0}, true)
	r.send(down(30, 8), up(30, 8)).want(RGB{}, false, true)

	// A press on the thumb isn't a change, although it isn't in the middle of
	// the cell.
	p.SetValue(pink)
	r.draw()
	r.send(down(17, 0), up(17, 0)).want(pink)
	// It is once it goes elsewhere and comes back.
	r.send(down(17, 0), move(18, 0), move(17, 0), up(17, 0))
	if len(r.sent) != 3 || !r.sent[2].Done {
		t.Errorf("sent %v", r.sent)
	}
}

func TestDragCanceled(t *testing.T) {
	t.Parallel()

	p := NewPicker().SetValue(pink)
	r := newRig(t, p)
	r.send(down(2, 2), move(9, 5)).keys("esc")
	if n := len(r.sent); n != 3 || r.sent[1].Done || !r.sent[2].Done || r.sent[2].Color != pink || p.Value() != pink {
		t.Errorf("sent %v, and it's %v", r.sent, p.Value())
	}
	r.sent = nil
	r.send(up(9, 5)).want(pink)

	// The hue of a gray goes back too, though the color never changed.
	p.SetValue(RGB{128, 128, 128})
	r.draw()
	was := p.at
	strip, ok := r.ui.Frame().Rect(p.id.Sub("hue"))
	if !ok {
		t.Fatal("no hue strip")
	}
	y := strip.Min.Y - rigY
	r.send(down(0, y), move(9, y))
	if p.at == was {
		t.Fatal("the drag left the hue")
	}
	r.keys("esc")
	if p.at != was {
		t.Errorf("the hue is %v, want %v", p.at, was)
	}
}

func TestSquareKeys(t *testing.T) {
	t.Parallel()

	p := NewPicker()
	r := newRig(t, p)
	p.Focus()
	r.draw()
	r.keys("shift+left", "shift+left").want(RGB{255, 51, 51}, true, true)
	r.keys("shift+down", "k", "j", "l", "h").want(RGB{230, 46, 46}, true, true, true, true, true)
	p.SetValue(RGB{255, 0, 0})
	r.keys("right", "up").want(RGB{255, 0, 0}) // already at both ends
	r.keys("]").want(RGB{255, 21, 0}, true)
	r.keys("[", "[").want(RGB{255, 0, 21}, true, true)

	// The hue and the saturation aren't lost on the way through black.
	p.SetValue(blue)
	for range 11 {
		r.keys("shift+down")
	}
	if p.Value() != (RGB{}) {
		t.Fatalf("got %v", p.Value())
	}
	for range 11 {
		r.keys("shift+up")
	}
	if got := p.Value(); got.B != 255 || got.R < 120 || got.R > 130 {
		t.Errorf("got %v", got)
	}
	r.keys("enter")
	if !slices.Equal(r.picked, []RGB{p.Value()}) {
		t.Errorf("picked %v", r.picked)
	}
}

func TestHueStrip(t *testing.T) {
	t.Parallel()

	p := NewPicker()
	r := newRig(t, p)
	const row = defaultHeight
	r.send(down(15, row), up(15, row)).want(RGB{0, 255, 255}, false, true)
	r.send(down(30, row), up(30, row)).want(RGB{255, 0, 0}, false, true) // the hue goes all the way round
	// With the keys it goes on past the end.
	r.keys("right").want(RGB{255, 4, 0}, true)
	r.keys("left", "left").want(RGB{255, 0, 4}, true, true)
	r.keys("home").want(RGB{255, 0, 0}, true)

	// The wheel needs the focus, so that scrolling a page doesn't change colors.
	r.send(wheel(9, row))
	if len(r.sent) != 1 || p.Value() == (RGB{255, 0, 0}) {
		t.Errorf("sent %v", r.sent)
	}
	// Turns between two frames add up.
	p.SetValue(RGB{255, 0, 0})
	r.draw()
	for range 2 {
		r.run(r.ui.Update(wheel(9, row)))
	}
	if turned := min(p.at.h, 360-p.at.h); math.Abs(turned-7.2) > 0.01 {
		t.Errorf("the hue turned by %v", turned)
	}
	r.focus.Set("other")
	r.sent = nil
	was := p.Value()
	r.draw()
	r.send(wheel(9, row), wheel(9, 2)).want(was)
}

func TestSliders(t *testing.T) {
	t.Parallel()

	p := NewPicker().Look(Sliders).SetValue(pink)
	r := newRig(t, p)
	p.Focus()
	r.draw()
	r.keys("left").want(RGB{0xfe, 0x6f, 0x91}, true)
	r.keys("right", "right").want(pink, true) // it stops at the end
	r.keys("tab", "shift+left").want(RGB{0xff, 0x5f, 0x91}, true)
	r.keys("tab", "end").want(RGB{0xff, 0x5f, 0xff}, true)
	// The strip starts after its label, and ends before its value.
	r.send(down(2, 1), up(2, 1)).want(RGB{0xff, 0, 0xff}, false, true)
	r.send(down(26, 1), up(26, 1)).want(RGB{0xff, 0xff, 0xff}, false, true)
}

func TestSwatches(t *testing.T) {
	t.Parallel()

	a, b, c := RGB{R: 1}, RGB{R: 2}, RGB{R: 3}
	recent := NewRecent(blue)
	p := NewPicker().Look(Grid).Parts().Palette(a, b, c, pink, b, c).Columns(4).Recent(recent).SetValue(c)
	r := newRig(t, p)
	p.Focus()
	r.draw()
	// The cursor starts at the color. The rows are of 4, 2 and 1.
	r.keys("space").want(c)
	r.keys("right", "space").want(pink, true)
	r.keys("down", "space").want(c, true) // the last of a shorter row
	r.keys("down", "space").want(blue, true)
	r.keys("up", "home", "enter").want(a, true)
	if !slices.Equal(r.picked, []RGB{a}) || !slices.Equal(recent.Colors(), []RGB{a, blue}) {
		t.Errorf("picked %v, recent: %v", r.picked, recent.Colors())
	}
	r.keys("end", "right", "space").want(blue, true)
	// The cursor follows a recent color that moves to the front.
	r.keys("enter", "enter").want(blue)
	if !slices.Equal(recent.Colors(), []RGB{blue, a}) {
		t.Errorf("recent: %v", recent.Colors())
	}
	r.picked = r.picked[:1]

	// A click on a swatch of a Grid picks it. One between them doesn't.
	r.send(down(4, 0), up(4, 0)).want(b, true)
	r.send(down(6, 0), up(6, 0)).want(b)
	if !slices.Equal(r.picked, []RGB{a, b}) {
		t.Errorf("picked %v", r.picked)
	}
	// In another look, it only takes its color.
	p.Look(Square).Parts(Swatches)
	r.draw()
	r.send(down(7, 11), up(7, 11)).want(c, true)
	if len(r.picked) != 2 {
		t.Errorf("picked %v", r.picked)
	}

	// With no swatches, tab skips them.
	p.Palette().Recent(nil).Parts(Swatches)
	r.focus.Set("pick/hue")
	r.draw()
	r.keys("tab")
	if r.focus.Is("pick/swatches") {
		t.Error("the focus is on swatches that aren't there")
	}
}

func TestInputs(t *testing.T) {
	t.Parallel()

	p := NewPicker().SetValue(pink)
	r := newRig(t, p)
	r.focus.Set(p.inputs[0].field.ID())
	r.draw()
	// Each digit counts at once.
	r.keys("7", "a", "a", "2").want(RGB{0x7a, 0xa2, 0x91}, true, true, true, true)
	r.keys("f", "7").want(blue, true, true)
	if got := [2]string{p.inputs[1].field.Value(), p.inputs[2].field.Value()}; got != [2]string{"122 162 247", "221 89% 72%"} {
		t.Errorf("the other inputs have %q", got)
	}

	// What's typed only in part goes back to the color once the focus leaves.
	r.keys("backspace", "backspace").want(RGB{0x7a, 0xa2, 0x0f}, true)
	r.send(down(0, defaultHeight+2), up(0, defaultHeight+2))
	if p.inputs[0].field.Value() != "#7aa20f" || p.inputs[0].field.ShowsErr() {
		t.Errorf("the input has %q", p.inputs[0].field.Value())
	}

	r.focus.Set(p.inputs[1].field.ID())
	r.draw()
	r.keys("1", "2", "space", "3", "0", "0") // 300 is out of range
	if p.Value().G == 44 || !p.inputs[1].field.ShowsErr() {
		t.Errorf("the color is %v", p.Value())
	}
	r.sent = nil
	r.send(tea.PasteMsg{Content: "rgb(1, 2, 3)"})
	r.send(tea.PasteMsg{Content: "1,2,3"}).want(RGB{1, 2, 3}, true)
	r.focus.Set(p.inputs[2].field.ID())
	r.draw()
	r.send(tea.PasteMsg{Content: "120 100 50"}).want(RGB{0, 255, 0}, true)
	r.keys("enter")
	if !slices.Equal(r.picked, []RGB{{0, 255, 0}}) {
		t.Errorf("picked %v", r.picked)
	}
}

func TestPickerDisabled(t *testing.T) {
	t.Parallel()

	p := NewPicker()
	r := newRig(t, p)
	p.Focus()
	p.Disabled(true)
	r.draw()
	if p.Focused() || !p.IsDisabled() || r.focus.Current() != "" {
		t.Errorf("the focus is on %q", r.focus.Current())
	}
	p.Focus()
	r.send(down(3, 3), up(3, 3), down(5, defaultHeight), up(5, defaultHeight), down(2, 11), up(2, 11))
	r.keys("tab", "left").want(RGB{255, 0, 0})
	if p.Focused() {
		t.Error("focused")
	}
	p.Disabled(false).Focus()
	if !p.Focused() {
		t.Error("not focused")
	}
}

// Without the model's focus, the program gives the picker its keys.
func TestPickerHandleKey(t *testing.T) {
	t.Parallel()

	p := NewPicker()
	if _, used := p.HandleKey(press("left"), nil); used {
		t.Error("a picker without focus used a key")
	}
	p.Focus()
	if _, used := p.HandleKey(press("shift+left"), nil); !used || p.Value() != (RGB{255, 25, 25}) {
		t.Errorf("used: %v, %v", used, p.Value())
	}
	p.focus.Set(p.inputs[0].field.ID())
	if _, used := p.HandleKey(press("a"), nil); !used {
		t.Error("the input didn't take a digit")
	}
	p.Blur()
	if p.Focused() {
		t.Error("still focused")
	}
}

// Each part is dropped in its turn as the height goes, and moves under the look as
// the width does.
func TestPickerRoom(t *testing.T) {
	t.Parallel()

	p := NewPicker().SetValue(pink).Against(RGB{})
	draw := func(w, h int) string { return screen(bloom.Render(w, h, p)) }
	for _, want := range []string{"hex", "hsl", "text", "256", "16 "} {
		if got := draw(64, 14); !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
		if got := draw(34, 22); !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if got := draw(34, 17); strings.Contains(got, "256") || !strings.Contains(got, "text") || !strings.Contains(got, "hsl") {
		t.Errorf("got:\n%s", got)
	}
	if got := draw(34, 13); strings.Contains(got, "text") || !strings.Contains(got, "hsl") {
		t.Errorf("got:\n%s", got)
	}
	for w := range 70 {
		for h := range 24 {
			draw(w, h) // no size panics
		}
	}
}

// Drawing the same picker again doesn't make its colors again.
func TestPlaneIsKept(t *testing.T) {
	t.Parallel()

	p := NewPicker()
	bloom.Render(64, 14, p)
	was := &p.planes[p.areaID()].colors[0]
	p.SetValue(RGB{200, 100, 100}) // of the same hue
	bloom.Render(64, 14, p)
	if now := p.planes[p.areaID()]; &now.colors[0] != was || now.key.hue != 0 {
		t.Error("the colors were made again")
	}
	p.SetValue(blue)
	bloom.Render(64, 14, p)
	if got := p.planes[p.areaID()].key.hue; got == 0 {
		t.Error("the square kept the old hue")
	}
}
