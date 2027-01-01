// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package camera

import (
	"math"
	"testing"
	"time"

	"bloomfx.dev/bloom/style"
)

const ms = time.Millisecond

var (
	start = time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	moves = style.Transition{Duration: 200 * ms, Move: true}
)

func at(past time.Duration) time.Time { return start.Add(past) }

func newCamera() *Camera {
	c := &Camera{}
	c.Limit(View{0, 1000}, 1)
	c.Set(c.Whole())
	return c
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestZoomHoldsThePlace(t *testing.T) {
	t.Parallel()
	c := newCamera()
	if c.Zoom(0.1, 300, moves, start) == nil {
		t.Fatal("there are no frames")
	}
	// What's under the pointer stays there, all the way, and also if it zooms again before that.
	for past := time.Duration(0); past <= 500*ms; past += 20 * ms {
		if past == 100*ms {
			c.Zoom(0.5, 300, moves, at(past))
		}
		v := c.At(at(past))
		if part := (300 - v.Lo) / v.Size; !near(part, 0.3) {
			t.Fatalf("after %v it's at %v", past, part)
		}
	}
	if v := c.At(at(time.Second)); !near(v.Size, 50) {
		t.Errorf("it's %v wide", v.Size)
	}
	if c.Moving(at(time.Second)) {
		t.Error("it still moves")
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()
	c := newCamera()
	if c.Zoom(2, 300, moves, start) != nil {
		t.Error("it zooms out of all of it")
	}
	c.Zoom(1e-9, 500, style.Transition{}, start)
	if v := c.Goal(); !near(v.Size, 1) || !near(v.Lo, 499.5) {
		t.Errorf("the closest is %v", v)
	}
	c.Slide(View{-50, 1}, style.Transition{}, start)
	if v := c.Goal(); v.Lo != 0 {
		t.Errorf("it starts at %v", v.Lo)
	}
	// With less to see, it's still within that.
	c.Set(View{900, 100})
	c.Limit(View{0, 400}, 1)
	if v := c.At(start); v.Hi() > 400 {
		t.Errorf("it ends at %v", v.Hi())
	}
}

func TestReducedMotion(t *testing.T) {
	t.Parallel()
	for name, tr := range map[string]style.Transition{"none": {}, "fades only": {Duration: 200 * ms}} {
		c := newCamera()
		to := View{100, 50}
		if c.Fly(to, tr, start) != nil || c.At(start) != to {
			t.Errorf("%s: it's at %v", name, c.At(start))
		}
		if c.Slide(View{300, 50}, tr, start) != nil || c.At(start).Lo != 300 {
			t.Errorf("%s: it's at %v", name, c.At(start))
		}
		if c.Zoom(0.5, 300, tr, start) != nil || c.At(start).Size != 25 {
			t.Errorf("%s: it's at %v", name, c.At(start))
		}
	}
}

func TestFly(t *testing.T) {
	t.Parallel()
	c := newCamera()
	from, to := View{10, 5}, View{900, 20}
	c.Set(from)
	c.Fly(to, moves, start)
	if v := c.At(start); !near(v.Lo, from.Lo) || !near(v.Size, from.Size) {
		t.Errorf("it starts at %v", v)
	}
	// It goes up to see both, and down again, and always forward.
	widest, last := 0.0, from.Lo+from.Size/2
	for past := time.Duration(0); past <= time.Second; past += 5 * ms {
		v := c.At(at(past))
		widest = max(widest, v.Size)
		mid := v.Lo + v.Size/2
		if mid < last-1e-6 {
			t.Fatalf("it goes back to %v from %v", mid, last)
		}
		last = mid
	}
	if widest < 300 {
		t.Errorf("it's never wider than %v", widest)
	}
	if v := c.At(at(time.Second)); v != to {
		t.Errorf("it ends at %v", v)
	}

	c.Set(View{0, 1000})
	c.Fly(View{495, 10}, moves, start)
	if v := c.At(at(100 * ms)); v.Size >= 1000 || v.Size <= 10 || !near(v.Lo+v.Size/2, 500) {
		t.Errorf("straight down, it's at %v", v)
	}
	if c.Fly(c.Goal(), moves, start) != nil {
		t.Error("it flies to where it's going")
	}
}

func TestCoast(t *testing.T) {
	t.Parallel()
	c := newCamera()
	c.Set(View{500, 100})
	if c.Coast(200, 1, start) == nil {
		t.Fatal("it doesn't coast")
	}
	last, step := 500.0, math.Inf(1)
	for past := 20 * ms; c.Moving(at(past)); past += 20 * ms {
		v := c.At(at(past))
		if v.Lo <= last || v.Lo-last > step {
			t.Fatalf("after %v it goes from %v to %v", past, last, v.Lo)
		}
		last, step = v.Lo, v.Lo-last
	}
	if end := c.At(at(time.Minute)).Lo; end < last || end-last > 2 {
		t.Errorf("it jumps from %v to %v at the end", last, end)
	}

	c.Set(View{890, 100})
	c.Coast(1000, 1, start)
	if v := c.At(at(time.Minute)); v.Hi() != 1000 {
		t.Errorf("it ends at %v", v.Hi())
	}
	c.Set(View{0, 100})
	c.Coast(1e6, 1, start)
	if v := c.At(at(time.Minute)); v.Lo > 100 || v.Lo < 95 {
		t.Errorf("as fast as it can, it goes to %v", v.Lo)
	}
	if c.Coast(0.1, 1, start) != nil {
		t.Error("it coasts by less than what shows")
	}

	c.Set(View{500, 100})
	c.Coast(200, 1, start)
	v := c.At(at(50 * ms))
	c.Hold(at(50 * ms))
	if c.Moving(at(50*ms)) || c.At(at(time.Second)) != v {
		t.Error("it can't be held")
	}
}

func TestTrack(t *testing.T) {
	t.Parallel()
	var k Track
	if k.Speed(start) != 0 {
		t.Error("nothing moved")
	}
	for i := range 20 {
		k.Add(i, at(time.Duration(i)*10*ms))
	}
	if s := k.Speed(at(190 * ms)); math.Abs(s-100) > 1 {
		t.Errorf("it's %v cells a second", s)
	}
	if s := k.Speed(at(400 * ms)); s != 0 {
		t.Errorf("after a rest, it's %v", s)
	}
	k.Reset()
	k.Add(5, at(0))
	if s := k.Speed(at(0)); s != 0 {
		t.Errorf("after one, it's %v", s)
	}
}

// TestFollow moves the end of the axis on while the camera goes there.
func TestFollow(t *testing.T) {
	t.Parallel()
	for name, begin := range map[string]func(c *Camera){
		"zoom":  func(c *Camera) { c.Zoom(0.5, 1000, moves, start) },
		"slide": func(c *Camera) { c.Slide(View{950, 50}, moves, start) },
		"fly":   func(c *Camera) { c.Fly(View{950, 50}, moves, start) },
	} {
		c := newCamera()
		c.Set(View{900, 100})
		begin(c)
		to, last := c.Goal(), c.At(start)
		for i := range 20 {
			now := at(time.Duration(i) * 20 * ms)
			c.Limit(View{0, 1000 + float64(i)}, 1)
			to.Lo = 1000 + float64(i) - to.Size
			c.Follow(to, now)
			v := c.At(now)
			if name != "fly" && !near(v.Hi(), 1000+float64(i)) || v.Size > last.Size+1e-6 && name != "fly" {
				t.Errorf("%s: step %d is at %v", name, i, v)
			}
			last = v
		}
		if last != to {
			t.Errorf("%s: it ends at %v, want %v", name, last, to)
		}
	}
}
