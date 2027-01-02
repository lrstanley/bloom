// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func TestCrosshair(t *testing.T) {
	t.Parallel()
	var cross Crosshair
	a := newScreen(bare(NewSeries("", ramp(0, 1, 2, 3, 4, 5, 6, 7, 8, 9))).CrosshairFrom(&cross), 10, 10)
	b := newScreen(bare(NewSeries("", NewLine(5, 6, 7).At(2, 5, 9))).CrosshairFrom(&cross), 20, 5)
	near := newScreen(bare(NewSeries("", ramp(0, 1, 2, 3, 4, 5, 6, 7, 8, 9))).Reach(ReachNear).CrosshairFrom(&cross), 10, 10)
	all := func(step, wantA, wantB, wantNear string) {
		t.Helper()
		for _, s := range []*screen{a, b, near} {
			s.draw()
		}
		a.want(t, step+", a", wantA)
		b.want(t, step+", b", wantB)
		near.want(t, step+", near", wantNear)
	}
	all("at first", "", "", "")
	if _, ok := cross.At(); ok {
		t.Error("it's somewhere")
	}
	a.hover(4, 0)
	all("the pointer in a", "0:4", "0:1", "")
	if v, ok := cross.At(); !ok || v != 4 {
		t.Errorf("it's at %v, %v", v, ok)
	}
	a.hover(0, 0)
	all("outside of what b has", "0:0", "", "")
	b.hover(19, 0)
	a.p.aim = aim{}
	all("the pointer in b", "0:9", "0:2", "")
	near.hover(3, 6)
	b.p.aim = aim{}
	all("the pointer on a point", "0:3", "0:0", "0:3")
	near.p.aim = aim{}
	all("nowhere", "", "", "")

	// The keys go on from there.
	b.press(tea.KeyEnd)
	all("the keys in b", "0:9", "0:2", "")
	a.press(tea.KeyLeft)
	all("the keys in a", "0:8", "0:2", "")
	a.press(tea.KeyEscape)
	all("cleared in a", "", "0:2", "")
	b.press(tea.KeyEscape)
	a.press(tea.KeyEnd)
	b.hover(0, 0)
	all("the pointer goes before the keys in a", "0:2", "0:0", "")
	b.p.aim = aim{}
	all("and then they're back", "0:9", "0:2", "")
	a.press(tea.KeyEscape)

	cross.Set(5)
	all("set", "0:5", "0:1", "")
	a.hover(2, 0)
	all("the pointer comes first", "0:2", "0:0", "")
	cross.Set(5)
	all("and goes on", "0:2", "0:0", "")
	a.p.aim = aim{}
	all("and then it's back", "0:5", "0:1", "")
	cross.Set(math.NaN())
	all("not a number", "", "", "")
	cross.Set(5)
	cross.Clear()
	all("taken away", "", "", "")
}

// Where the focus goes shows in the same frame, also in a plot that's drawn before.
func TestCrosshairFocus(t *testing.T) {
	t.Parallel()
	var cross Crosshair
	var focus bloom.Focus
	plot := func(id bloom.ID) *Plot {
		return bare(NewSeries("", ramp(0, 1, 2, 3, 4))).SetID(id).FocusFrom(&focus).CrosshairFrom(&cross)
	}
	a, b := plot("a"), plot("b")
	ui := bloom.New(bloom.WithFocus(&focus))
	show := func(to bloom.ID) {
		focus.Set(to)
		ui.Render(10, 10, bloom.Column(bloom.Fill(a), bloom.Fill(b)))
	}
	show("b")
	ui.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	for _, step := range []struct {
		to   bloom.ID
		want int
	}{{"b", 1}, {"a", 0}, {"b", 1}} {
		show(step.to)
		if len(a.Pointed()) != step.want || len(b.Pointed()) != step.want {
			t.Errorf("with the focus in %s, they're at %v and %v", step.to, a.Pointed(), b.Pointed())
		}
	}
}
