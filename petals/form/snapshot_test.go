// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

// draw draws m in theme t, after Update has seen what the test did to it.
func draw(t *style.Theme, m *Form, w, h int) string {
	m.Update(nil, nil)
	return bloom.New(bloom.WithTheme(t)).Render(w, h, bloom.Column(bloom.Auto(m)))
}

// full is a form with a field in each state worth drawing: with focus, valid,
// invalid in the control and in the form, disabled, and with changes.
func full() *Form {
	var name string
	port := input.NewNumber().Min(1).Max(65535).SetValue(8080)
	m := New(
		Section("Basics",
			Field("Name", input.NewText().Placeholder("my-service")).Bind(&name).Required().Help("Lowercase letters, digits and dashes."),
			Field("Region", dropdown.New(regions()...)).Required(),
		).Help("What it's called, and where it runs."),
		Section("Network",
			Field("Port", port).Help("Ports below 1024 need root."),
			Field("Domain", input.NewText().SetValue("api.example.com").Disabled(true)),
			Field("Public", control.NewSwitch("reachable from the internet").SetChecked(true)),
			Note("Traffic is billed by the gigabyte."),
			Field("", control.NewCheckbox("I accept the terms of the service")).Required(),
		),
	).Title("New service").SubmitLabel("Create")
	m.Focus()
	m.rows[1].check(m.focus)
	m.rows[5].check(m.focus)
	port.SetValue(443)
	return m
}

func TestFrames(t *testing.T) {
	t.Parallel()

	for name, theme := range depths() {
		for size, w := range map[string]int{"wide": 72, "narrow": 34} {
			t.Run(name+"-"+size, func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, draw(theme, full().Framed(true), w, 40))
			})
		}
		t.Run(name+"-boxed", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, draw(theme, full().Look(input.Boxed), 60, 44))
		})
		t.Run(name+"-wizard", func(t *testing.T) {
			t.Parallel()
			m := full().Framed(true).Wizard(true)
			m.pages[0].tried = true
			m.turn(m.pages[1])
			m.turned = time.Time{}
			m.err = errors.New("the server can't be reached")
			snapshot.RequireEqual(t, draw(theme, m, 72, 30))
		})
		t.Run(name+"-asking", func(t *testing.T) {
			t.Parallel()
			m := New(Field("Name", input.NewText().SetValue("api"))).Title("New service")
			m.rows[0].base.value = value{v: "", ok: true}
			m.asking = true
			m.buttons.keep.Focus()
			m.seen = m.focus.Session()
			snapshot.RequireEqual(t, draw(theme, m, 60, 6))
		})
	}
}

// Where there's little room, the form scrolls, and then leaves out its steps and
// its buttons.
func TestShortFrames(t *testing.T) {
	t.Parallel()

	theme := depths()["truecolor"]
	for name, size := range map[string]struct {
		w, h   int
		framed bool
	}{
		"scrolls": {60, 12, false},
		"framed":  {60, 14, true},
		"short":   {60, 5, false},
		"tiny":    {18, 6, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, draw(theme, full().Framed(size.framed).Wizard(!size.framed), size.w, size.h))
		})
	}
}

// A page that's coming in is between the sides and its place.
func TestPageArrives(t *testing.T) {
	t.Parallel()

	now := time.Unix(100, 0)
	m := full().Wizard(true)
	m.now = func() time.Time { return now }
	theme := style.New(depths()["truecolor"].Palette())
	draw(theme, m, 60, 20)
	m.turn(m.pages[1])
	now = now.Add(m.styles.Get().Page.Duration / 2)
	mid := draw(theme, m, 60, 20)
	now = now.Add(time.Second)
	if end := draw(theme, m, 60, 20); mid == end {
		t.Error("the page is in its place halfway")
	}
}

func TestNaturalSize(t *testing.T) {
	t.Parallel()

	name := ""
	row := Field("Name", input.NewText()).Bind(&name).Required().Help("Lowercase letters, digits and dashes only.")
	m := New(row).Framed(true).Title("Service")
	before := bloom.Measure(120, 40, m)
	m.Submit()
	if after := bloom.Measure(120, 40, m); after != before {
		t.Errorf("size = %v with an error, want the %v it has without", after, before)
	}
	if narrow := bloom.Measure(30, 40, m); narrow.W != 30 {
		t.Errorf("width = %d in 30 cells, want 30", narrow.W)
	}

	// In exactly the height it asks for, the form keeps its padding.
	out := strings.Split(screen(bloom.Render(before.W, before.H, m)), "\n")
	if blank := strings.Trim(out[1], "│ "); blank != "" {
		t.Errorf("first row = %q, want the padding", blank)
	}
}

// The line to the next step fills in, and empties on the way back. Where colors
// can't be mixed, it does so a cell at a time.
func TestStepLineFills(t *testing.T) {
	t.Parallel()

	line := func(depth string, level anim.MotionLevel, at, was int, share float64) string {
		theme := style.New(depths()[depth].Palette(), style.WithMotion(level))
		now := time.Unix(100, 0)
		m := full().Wizard(true)
		m.now = func() time.Time { return now }
		m.page = m.pages[was]
		draw(theme, m, 60, 20)
		if at != was {
			m.filled = float64(was)
			m.turn(m.pages[at])
		}
		st := m.styles.Get()
		now = now.Add(time.Duration(share * float64(st.StepFill.Duration)))
		return m.stepLine(&st, 1, at)
	}
	for _, depth := range []string{"16", "truecolor"} {
		empty, filled := line(depth, anim.Full, 0, 0, 0), line(depth, anim.Full, 1, 1, 0)
		if empty == filled {
			t.Fatalf("%s: a filled line looks like an empty one", depth)
		}
		half := line(depth, anim.Full, 1, 0, 0.5)
		if half == empty || half == filled {
			t.Errorf("%s: the line is %q halfway", depth, half)
		}
		if back := line(depth, anim.Full, 0, 1, 0.5); back != half {
			t.Errorf("%s: the line is %q halfway back, want %q", depth, back, half)
		}
		if start, end := line(depth, anim.Full, 1, 0, 0), line(depth, anim.Full, 1, 0, 1); start != empty || end != filled {
			t.Errorf("%s: the line goes from %q to %q", depth, start, end)
		}
		if off := line(depth, anim.Off, 1, 0, 0); off != filled {
			t.Errorf("%s: the line is %q without motion, want it filled at once", depth, off)
		}
	}
}
