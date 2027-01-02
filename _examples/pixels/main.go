// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command pixels demonstrates bloom.Pixels, which draws two pixels to a cell in
// the colors that a function returns. Everything that isn't text is drawn with
// it, anew in every frame:
//
//   - A backdrop over the whole screen: an aurora, stars, fire, or a plasma.
//   - A scene in 3D on top: a planet, one with rings, liquid metal, or a knot.
//     What's around it is transparent, and its edges are partly, so they're
//     smooth over whatever moves behind them.
//   - A strip of events with fading tails, drawn into a slice first.
//   - A sprite that walks over text, which shows wherever it has no pixels.
//   - A banner that fades into the dialog it's in. The dialog itself fades in
//     over all of the above.
//
// The scene and the backdrop are worked out on several cores before they are
// drawn (see raster.go). A panel shows what that and a whole frame take.
//
// Keys: tab shows the next scene, b the next backdrop, s sends a burst of
// events, f gives the scene the full screen, d opens the dialog, space pauses,
// q quits. Drag the scene to turn it, and let go while moving to throw it. The
// wheel zooms.
package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// fps is how many frames the example draws a second.
const fps = 60

type model struct {
	ui    *bloom.Root
	st    styles
	keys  keys
	bar   *help.Bar // the key hints, in the status line
	clock anim.Ticker
	last  float64 // what the clock read at the last step

	backdrop, scene int    // indexes into backdrops and scenes
	full            bool   // whether the scene has the whole screen
	behind, solid   raster // what the backdrop and the scene are worked out in
	cam             camera
	hand            hand
	flow            flow
	dialog          anim.Presence

	perf   perf
	meters *kv.Model // what a frame costs
}

func newModel() *model {
	m := &model{
		st:     newStyles(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		keys:   defaultKeys(),
		clock:  anim.NewTicker(anim.FPS(fps)),
		cam:    camera{pitch: 0.35, zoom: 1, turn: idleTurn},
		dialog: anim.NewPresence(anim.Duration(500 * time.Millisecond)),
		meters: kv.New().Copyable(false),
	}
	m.flow = newFlow(&m.st)
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.clock.Start()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := tea.Batch(m.ui.Update(msg), anim.Update(msg, &m.clock, &m.dialog))
	now := m.clock.Seconds()
	if dt := now - m.last; dt > 0 {
		m.flow.step(now, dt)
		if !m.hand.holds {
			m.cam.step(dt)
		}
	}
	m.last = now
	return m, cmd
}

func (m *model) View() tea.View {
	start := time.Now()
	v := m.ui.View(bloom.LayoutFunc(m.layout))
	m.perf.framed(time.Since(start))
	v.WindowTitle = "bloom · pixels"
	return v
}

// handlers returns the app's key handlers, for the outermost node.
func (m *model) handlers() []key.Handler {
	km := m.keys
	if !m.clock.Animating() {
		km.Pause.Label = "play (paused)"
	}
	return []key.Handler{
		key.Do(km.Scene, func() tea.Cmd { m.scene = (m.scene + 1) % len(scenes); return nil }),
		key.Do(km.Backdrop, func() tea.Cmd { m.backdrop = (m.backdrop + 1) % len(backdrops); return nil }),
		key.Do(km.Burst, func() tea.Cmd { m.flow.burst(60); return nil }),
		key.Do(km.Full, func() tea.Cmd { m.full = !m.full; return nil }),
		key.Do(km.Dialog, m.dialog.Toggle),
		key.Do(km.Pause, m.clock.Toggle),
		key.Do(km.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

// layout draws the backdrop, with everything else in transparent layers on top.
func (m *model) layout(ctx bloom.Context) bloom.Child {
	if ctx.ImageSupport().Depth == style.DepthNone {
		// Without colors, pixels aren't drawn.
		return bloom.Centered(bloom.Text("This example needs a terminal with colors.")).Keys(m.handlers()...)
	}

	w, h, t := ctx.Width(), ctx.Height(), m.clock.Seconds()
	at := backdrops[m.backdrop].at
	m.behind.fill(w, 2*h, func(x, y int) color.NRGBA { return at(x, y, w, 2*h, t) })

	page := m.page
	if m.full {
		page = m.sceneNode
	}
	layers := []bloom.LayerNode{bloom.Layer(page()).Place(image.Rect(0, 0, w, h)).Transparent()}
	if m.dialog.Visible() {
		layers = append(layers, bloom.Layer(m.dialogNode()).Modal().
			Backdrop(fx.Dim{Amount: 0.65}).
			Presence(m.dialog, fx.Fade{}, fx.Slide{From: fx.Bottom}))
	}
	return bloom.Overlay(bloom.Pixels(m.behind.at), layers...).Keys(m.handlers()...)
}

// page places the scene beside the panels, above the events and the status line.
// The panels are dropped when the screen is too narrow for them.
func (m *model) page() bloom.Child {
	st := &m.st
	panel := func(title string, c bloom.Child) bloom.BoxNode {
		return bloom.Box(st.panel, c).Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(st.title))
	}
	name := bloom.Text(" " + scenes[m.scene].name + " ").Style(st.name)
	count := bloom.Text(fmt.Sprintf(" %d in flight ", len(m.flow.events))).Style(st.note)
	return bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fill(bloom.Box(st.frame, m.sceneNode()).Edge(bloom.Top, bloom.Start, name)),
			bloom.Fixed(40, bloom.Column(
				panel("bloom · pixels", m.stats()),
				panel("sprite", m.spriteNode()),
			)).Collapsible(1),
		).Gap(1)),
		bloom.Fixed(8, panel("events", &m.flow).Edge(bloom.Top, bloom.End, count)),
		bloom.Fixed(1, bloom.Box(st.status, bloom.Row(
			bloom.Text(" drag turn · wheel zoom · ").Style(st.note),
			bloom.Fill(m.bar),
		))),
	)
}

// sceneNode draws the scene, seen by the camera.
func (m *model) sceneNode() bloom.Child {
	return bloom.Auto(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w, h, t := ctx.Width(), 2*ctx.Height(), m.clock.Seconds()
		at, v := scenes[m.scene].at, m.cam.view()
		size := 2 / float64(max(min(w, h), 1)) // of a pixel, which is about square
		m.solid.fill(w, h, func(x, y int) color.NRGBA {
			right, up := float64(x)+0.5-float64(w)/2, float64(h)/2-float64(y)-0.5
			return at(v.ray(right*size, up*size), v, size/v.focal, t)
		})
		return bloom.Pixels(m.solid.at)
	})).ID("scene").On(
		on.Drag(func(e on.Event) tea.Cmd {
			m.hand.drag(e, &m.cam)
			return nil
		}),
		on.Scroll(func(_, dy int) tea.Cmd {
			m.cam.zoomBy(dy)
			return nil
		}),
	)
}

// stats shows what a frame costs.
func (m *model) stats() bloom.Child {
	m.meters.SetItems(
		kv.Item{Label: "backdrop", Value: backdrops[m.backdrop].name + ", " + ms(m.behind.took)},
		kv.Item{Label: "scene", Value: fmt.Sprintf("%d×%d px, %s", m.solid.w, m.solid.h, ms(m.solid.took))},
		kv.Item{Label: "whole frame", Value: ms(m.perf.frame)},
		kv.Item{Label: "views/s", Value: strconv.Itoa(m.perf.rate)},
	)
	return m.meters
}

// sprite is the two steps of the sprite's walk, with a # for each pixel.
var sprite = [2][8]string{{
	"..#.....#..", //nolint:goconst // it's a picture
	"...#...#...",
	"..#######..",
	".##.###.##.",
	"###########",
	"#.#######.#",
	"#.#.....#.#",
	"...##.##...",
}, {
	"..#.....#..",
	"#..#...#..#",
	"#.#######.#",
	"###.###.###",
	"###########",
	".#########.",
	"..#.....#..",
	".#.......#.",
}}

// spriteNode is a sprite that walks over text. It shows what's beneath where it
// has no pixels, and has a size, so that it can be anchored.
func (m *model) spriteNode() bloom.Child {
	t := m.clock.Seconds()
	step := &sprite[int(t*3)%len(sprite)]
	walker := bloom.Pixmap{
		Size: bloom.Size{W: len(step[0]), H: len(step) / 2},
		At: func(x, y, _, _ int) color.Color {
			if step[y][x] != '#' {
				return nil
			}
			return m.st.sprite[y]
		},
	}
	return bloom.Overlay(
		bloom.Text("The quick brown fox jumps over the lazy dog, and an alien walks over both. Where it has no pixels, there's text.").
			Style(m.st.text),
		bloom.Layer(bloom.Drawable(walker)).
			Anchor(bloom.Start, bloom.Start).
			Offset(int(13.5+13.5*math.Sin(t*0.9)), 0).
			Transparent().Inert(),
	)
}

// dialogNode is the dialog. Its banner gets more transparent toward the bottom,
// and is blended with the dialog's own background.
func (m *model) dialogNode() bloom.Child {
	st, t := &m.st, m.clock.Seconds()
	banner := bloom.Pixels(func(x, y, _, h int) color.Color {
		wave := 0.5 + 0.5*math.Sin(float64(x)*0.16+1.5*math.Sin(float64(y)*0.5+t)+t*1.3)
		fade := 1 - float64(y)/float64(h)
		return color.NRGBA{R: u8(0.5 + 0.5*wave), G: u8(0.65 - 0.3*wave), B: 0xff, A: u8(fade * (0.3 + 0.7*wave))}
	})
	return bloom.Fixed(46, bloom.Box(st.panel, bloom.Column(
		bloom.Fixed(5, banner),
		bloom.Box(st.text.Padding(0, 2, 1), bloom.Column(
			bloom.Text("Pixels all the way down").Style(st.title),
			bloom.Text("Everything behind this is still moving.").Style(st.text),
			bloom.Text(m.keys.Close.HelpKey()+" closes it").Style(st.note),
		)),
	))).Keys(
		key.Do(m.keys.Close, m.dialog.Toggle),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

// options returns the program's options. It draws at fps, and drops mouse
// motion that comes faster than that.
func options() []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithFPS(fps), tea.WithFilter(bloom.ThrottleMouse(time.Second / fps))}
}

func main() {
	if _, err := tea.NewProgram(newModel(), options()...).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
