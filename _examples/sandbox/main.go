// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command sandbox demonstrates bloom.Drawable with a falling-sand toy. The
// world is a grid of pixels, two to a cell. A uv.Drawable paints them as half
// blocks straight onto the frame, every cell of every frame. Pour rainbow
// sand, water, stone, and lava with the mouse. Sand piles up in bands of
// color, water spreads, and lava that meets water turns to stone and steam.
//
// The world takes its size from the area it was last drawn in, which Update
// reads from the frame. Its mouse handlers are on the Drawable itself, and
// get the pointer's position relative to it. A sidebar measures what a frame
// costs: a step of the simulation, the world's Draw, and the whole frame. A
// second Drawable graphs the frame times.
//
// Keys: 1-5 pick a material, [ and ] or the wheel size the brush, r makes it
// rain, c clears, space pauses, q quits. Drag over the world to pour, or drag
// the slider in the sidebar to size the brush. The styles are made from
// a bloom/style theme in styles.go, and the key bindings are in keys.go. The
// materials keep their own colors, which are in draw.go.
package main

import (
	"fmt"
	"image"
	"os"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// fps is how many frames the example draws a second. It is the most that
// Bubble Tea draws. Drawing the whole world takes a small fraction of a
// frame's time.
const fps = 120

// stepRate is how many steps the simulation takes a second, whatever the
// frame rate. Gravity and drift are counted in steps, so a higher rate would
// make everything fall faster, not more smoothly.
const stepRate = 60

// worldID is the ID of the world's Drawable. fit uses it to find the size the
// world was drawn at.
const worldID bloom.ID = "world"

// tools are the materials to pour, in the order of their keys (see
// keys.Tools).
var tools = []struct {
	name string
	m    material
}{
	{"Sand", sand},
	{"Water", water},
	{"Stone", stone},
	{"Lava", lava},
	{"Eraser", empty},
}

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys
	bar  *help.Bar // the key hints, in the status line

	world   *world
	clock   anim.Ticker
	steps   int             // steps taken so far, stepRate for each second of the clock
	tool    int             // index into tools
	brush   *control.Slider // the brush's radius, in pixels
	pointer brush           // the pointer over the world, in pixels
	pouring stroke          // the left button, which pours the picked material
	erasing stroke          // the right button, which erases
	raining bool
	poured  int // steps spent pouring, which advance sand's hue

	perf   perf
	meters *kv.Model       // what a frame costs, in the sidebar
	times  []time.Duration // scratch for the frame time graph
}

func newModel() *model {
	m := &model{
		st:    newStyles(theme.New(tint.TintRosePine, colorprofile.TrueColor)),
		keys:  defaultKeys(),
		world: newWorld(1),
		clock: anim.NewTicker(anim.FPS(fps)),
		brush: control.NewSlider().Min(1).Max(12).SetValue(3).ShowValue(true).
			Format(func(v float64) string { return fmt.Sprintf("%.0f px", v) }),
		meters: kv.New().Copyable(false),
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.clock.Start()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	glide, _ := m.brush.Update(msg)
	cmds = append(cmds, anim.Update(msg, &m.clock), glide)
	m.fit()
	m.advance()
	return m, tea.Batch(cmds...)
}

// fit sizes the world to the cells its Drawable was given in the last frame.
// The first frame lays out the Drawable while the world is still empty, and
// the next message sizes the world from that frame. The first time the world
// gets a size, fit also builds the scene.
func (m *model) fit() {
	r, ok := m.ui.Frame().Rect(worldID)
	if !ok {
		return
	}
	first := m.world.w == 0
	m.world.resize(r.Dx(), 2*r.Dy())
	if first && m.world.w > 0 {
		m.world.scene()
	}
}

// advance takes the steps that are due since the last call, from the clock.
// It takes at most four at once and skips the others, so that a slow frame
// doesn't make the next one slower still.
func (m *model) advance() {
	want := int(m.clock.Seconds() * stepRate)
	n := min(want-m.steps, 4)
	m.steps = want
	for range n {
		start := time.Now()
		if m.pouring.held {
			m.pour(m.pouring.last, m.pouring.last, tools[m.tool].m)
		}
		if m.raining {
			m.world.rain(m.hue())
		}
		if m.pouring.held || m.raining {
			m.poured++
		}
		m.world.update()
		m.perf.sim.add(time.Since(start))
	}
}

// hue returns the hue that sand is poured in. It advances as sand is poured.
func (m *model) hue() int { return m.poured / 5 }

// stroke is a button held down over the world.
type stroke struct {
	held bool
	last image.Point // where the pointer was at the last event, in pixels
}

// to moves the stroke to p, and returns where it was before. If the stroke
// starts at p, it returns p.
func (s *stroke) to(p image.Point) image.Point {
	from := p
	if s.held {
		from = s.last
	}
	s.held, s.last = true, p
	return from
}

// pour pours mat along the line from a to b, in pixels, so that a fast
// drag leaves no gaps.
func (m *model) pour(a, b image.Point, mat material) {
	d := b.Sub(a)
	steps := max(abs(d.X), abs(d.Y), 1)
	for s := 0; s <= steps; s += max(m.radius()/2, 1) {
		m.world.paint(a.X+d.X*s/steps, a.Y+d.Y*s/steps, m.radius(), mat, m.hue())
	}
	m.world.paint(b.X, b.Y, m.radius(), mat, m.hue())
}

// radius returns the brush's radius, in pixels.
func (m *model) radius() int { return int(m.brush.Value()) }

func (m *model) View() tea.View {
	start := time.Now()
	v := m.ui.View(m.layout())
	m.perf.framed(time.Since(start))
	v.WindowTitle = "bloom · sandbox"
	return v
}

// handlers returns the app's key handlers, for the outermost node. The labels
// of rain and pause include their state, so that the status line shows it.
func (m *model) handlers() []key.Handler {
	km := m.keys
	if m.raining {
		km.Rain.Label = "rain (on)"
	} else {
		km.Rain.Label = "rain (off)"
	}
	if !m.clock.Animating() {
		km.Pause.Label = "play (paused)"
	}
	hs := []key.Handler{
		key.Do(km.Smaller, func() tea.Cmd { return m.brush.StepBy(-1) }),
		key.Do(km.Bigger, func() tea.Cmd { return m.brush.StepBy(1) }),
		key.Do(km.Rain, func() tea.Cmd { m.raining = !m.raining; return nil }),
		key.Do(km.Clear, func() tea.Cmd { m.world.clear(); return nil }),
		key.Do(km.Pause, m.clock.Toggle),
		key.Do(km.Quit, func() tea.Cmd { return tea.Quit }),
	}
	for i, b := range &km.Tools {
		hs = append(hs, key.Do(b, func() tea.Cmd { m.tool = i; return nil }))
	}
	return hs
}

// layout places the world and the sidebar side by side, above the status
// line. The sidebar is dropped when the screen is too narrow for it. The
// app's bindings go on the outermost node. The status line shows what the
// mouse does, then the help bar, which makes its hints from those bindings.
func (m *model) layout() bloom.Child {
	mouse := bloom.Text(" drag pour · right drag erase · wheel brush · ").Style(m.st.status)
	return bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fill(bloom.Box(m.st.panel, m.worldNode())),
			bloom.Fixed(30, bloom.Box(m.st.panel.Padding(0, 1), m.sidebar())).Collapsible(1),
		)),
		bloom.Fixed(1, bloom.Row(mouse, bloom.Fill(m.bar))),
	).Keys(m.handlers()...)
}

// worldNode returns the world's Drawable with its mouse handlers, which get
// the pointer's position relative to it. A cell is two pixels tall, so the
// pointer is taken to be on the top pixel of its cell.
func (m *model) worldNode() bloom.Child {
	b := m.pointer
	b.r = m.radius()
	view := worldView{w: m.world, brush: b, ghost: m.st.ghost, took: &m.perf.drew}
	at := func(e on.Event) image.Point { return image.Pt(e.X, 2*e.Y) }
	return bloom.Drawable(view).ID(worldID).On(
		on.Drag(func(e on.Event) tea.Cmd {
			if e.Canceled { // wherever the pointer is now, nothing was poured up to there
				m.pouring.held = false
				return nil
			}
			p := at(e)
			m.pour(m.pouring.to(p), p, tools[m.tool].m)
			m.pouring.held = !e.Done
			return nil
		}),
		// Show the brush only while the pointer is over the world, and end an
		// erasing stroke when the pointer leaves it.
		on.Hover(func(over bool) tea.Cmd {
			m.pointer.shown = over
			m.erasing.held = m.erasing.held && over
			return nil
		}),
		// The right button erases, whatever material is picked. on.Drag
		// follows only the left button, so the stroke is tracked here. These
		// events come only while the pointer is over the world, so a stroke
		// stops at its edge.
		on.Mouse(func(e on.Event) tea.Cmd {
			p := at(e)
			m.pointer.x, m.pointer.y, m.pointer.shown = p.X, p.Y, true
			switch e.Msg.(type) {
			case tea.MouseClickMsg, tea.MouseMotionMsg:
				if e.Msg.Mouse().Button == tea.MouseRight {
					m.pour(m.erasing.to(p), p, empty)
				} else {
					m.erasing.held = false
				}
			case tea.MouseReleaseMsg:
				// End the stroke where the button came up. The throttle may
				// have dropped the last move, so the stroke may not have
				// reached that spot. Older terminals don't say which button
				// came up, so MouseNone counts too.
				if b := e.Msg.Mouse().Button; b != tea.MouseRight && b != tea.MouseNone {
					break
				}
				if m.erasing.held {
					m.pour(m.erasing.to(p), p, empty)
				}
				m.erasing.held = false
			}
			return nil
		}),
		on.Scroll(func(_, dy int) tea.Cmd { return m.brush.StepBy(-dy) }),
	)
}

// sidebar returns the materials to pick, the brush's size, and the meters.
func (m *model) sidebar() bloom.Child {
	st := &m.st
	rows := []bloom.Child{
		bloom.Text("bloom · sandbox").Style(st.title),
		bloom.Text("Material").Style(st.heading),
	}
	for i, t := range tools {
		style := st.item
		if i == m.tool {
			style = st.picked
		}
		swatch := "██"
		if t.m == empty {
			swatch = "░░"
		}
		rows = append(rows, bloom.Row(
			bloom.Text(swatch).Style(st.swatch(t.m, m.hue())),
			bloom.Fill(bloom.Text(m.keys.Tools[i].HelpKey()+" "+t.name).Style(style).HoverStyle(st.hovered)),
		).On(on.Click(func() tea.Cmd {
			m.tool = i
			return nil
		})))
	}

	wd := m.world
	m.meters.SetItems(
		kv.Item{Label: "world", Value: fmt.Sprintf("%d×%d px", wd.w, wd.h)},
		kv.Item{Label: "cells", Value: fmt.Sprintf("%d×%d = %d", wd.w, wd.h/2, wd.w*(wd.h/2))},
		kv.Item{Label: "grains", Value: strconv.Itoa(wd.grains)},
		kv.Item{Label: "step", Value: ms(m.perf.sim.avg())},
		kv.Item{Label: "draw", Value: ms(m.perf.draw.avg())},
		kv.Item{Label: "frame", Value: ms(m.perf.frame.avg())},
		kv.Item{Label: "views/s", Value: strconv.Itoa(m.perf.views)},
	)
	m.times = m.perf.frame.samples(m.times[:0])
	rows = append(rows,
		bloom.Text("Brush").Style(st.heading),
		m.brush,
		bloom.Text("Performance").Style(st.heading),
		m.meters,
		bloom.Text("").Style(st.label),
		bloom.Fill(bloom.Drawable(graph{samples: m.times, ramp: st.ramp})),
		bloom.Text("frame times, 0 to "+graphScale.String()).Style(st.muted).Truncate(),
	)
	return bloom.Column(rows...)
}

// options returns the program's options. It draws at fps, and drops mouse
// motion that comes faster than that.
func options() []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithFPS(fps), tea.WithFilter(bloom.ThrottleMouse(time.Second / fps))}
}

func main() {
	p := tea.NewProgram(newModel(), options()...)
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
