// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command ambient is a tour of the ambient petal, which draws living backdrops:
//
//   - The scenes are rain, stars, fire, a plasma, an aurora, and a tree that grows
//     and blossoms. One more, ripples, is the example's own.
//   - In front is a splash screen, a sign-in form, or an empty page. The scene fades
//     out around it, so that it's easy to read.
//   - The colors come from the theme, dark or light. With the 16 colors of the
//     terminal, the scene is dithered, and without any it's made of characters.
//
// The scene pauses half a minute after the terminal loses focus.
//
// Keys: f2 shows the next scene, f3 what's in front, f4 the next theme, f5 draws with
// fewer colors, f6 pauses, f7 reduces motion, and ctrl+c quits. The form takes letters,
// so the app's keys have none.
package main

import (
	"fmt"
	"math"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/blank"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/media/ambient"
	"bloomfx.dev/petals/media/fig"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	sceneKey  = key.Register(key.New("app.scene", "scene", "f2"))
	frontKey  = key.Register(key.New("app.front", "front", "f3"))
	themeKey  = key.Register(key.New("app.theme", "theme", "f4"))
	depthKey  = key.Register(key.New("app.depth", "colors", "f5"))
	pauseKey  = key.Register(key.New("app.pause", "pause", "f6"))
	motionKey = key.Register(key.New("app.motion", "motion", "f7"))
	quitKey   = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority())
)

var (
	tints  = []*tint.Tint{tint.TintTokyoNight, tint.TintCatppuccinLatte, tint.TintGruvboxDark}
	depths = []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI, colorprofile.ASCII}
)

// ripples is a scene of the program's own: circles that leave the middle.
func ripples(x, y, w, h int, t float64) (amount, hue float64) {
	d := math.Hypot(float64(x-w/2), float64(y-h/2))
	return 0.5 + 0.5*math.Sin(d/5-t*2), 0.5 + 0.5*math.Sin(d/23-t*0.6)
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	bar   *help.Bar

	back  *ambient.Backdrop
	scene int // an index into ambient.Scenes, or one past it for ripples

	front int // an index into what fronts returns
	title *fig.Display
	login *form.Form
	empty *blank.Slate

	tint, depth int // indexes into tints and depths
}

func newModel() *model {
	m := &model{scene: int(ambient.Aurora)}
	m.ui = bloom.New(bloom.WithTheme(m.theme()), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)
	m.back = ambient.New(ambient.Aurora)
	m.title = fig.NewDisplay("bloom").Tone(style.Primary, style.Secondary)
	m.login = form.New(
		form.Field("User", input.NewText().SetValue("liam")),
		form.Field("Password", input.NewSecret().SetValue("hunter2")),
	).Title("Sign in").SubmitLabel("Sign in").Framed(true).FocusFrom(&m.focus)
	m.empty = blank.New(blank.Empty, "Nothing planted yet").
		Text("Your projects will grow here.").FocusFrom(&m.focus)
	return m
}

func (m *model) theme() *style.Theme { return theme.New(tints[m.tint], depths[m.depth]) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.back.Start(), m.title.Reveal()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, update := range []func(tea.Msg) (tea.Cmd, bool){m.back.Update, m.title.Update} {
		cmd, _ := update(msg)
		cmds = append(cmds, cmd)
	}
	cmd, _ := m.login.Update(msg, m.ui.Frame())
	return m, tea.Batch(append(cmds, cmd)...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "bloom · ambient"
	v.ReportFocus = true // the scene pauses while nobody looks
	return v
}

// name returns what's shown, for the bar.
func (m *model) name() string {
	if m.scene == len(ambient.Scenes()) {
		return "ripples"
	}
	return m.back.Scene().String()
}

func (m *model) nextScene() tea.Cmd {
	scenes := ambient.Scenes()
	m.scene = (m.scene + 1) % (len(scenes) + 1)
	if m.scene == len(scenes) {
		m.back.Field(ripples)
	} else {
		m.back.Show(scenes[m.scene])
	}
	return nil
}

func (m *model) nextFront() tea.Cmd {
	m.front = (m.front + 1) % len(m.fronts())
	m.focus.Clear()
	if m.front == 1 {
		return m.login.Focus()
	}
	return nil
}

func (m *model) pause() tea.Cmd {
	if m.back.Started() {
		m.back.Stop()
		return nil
	}
	return m.back.Start()
}

func (m *model) nextMotion() tea.Cmd {
	if anim.Motion() == anim.Full {
		anim.SetMotion(anim.Reduced)
		return nil
	}
	anim.SetMotion(anim.Full)
	m.back.Stop()
	return m.back.Start()
}

// fronts returns what can be in front of the scene.
func (m *model) fronts() []bloom.Child {
	return []bloom.Child{
		bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			return bloom.Column(
				m.title,
				bloom.Text("layouts that come alive").Style(ctx.Theme().Muted()),
			).Gap(1).Align(bloom.Center)
		}),
		bloom.Fixed(44, m.login),
		m.empty,
	}
}

func (m *model) layout() bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		sc := ctx.Theme().On(style.Surface)
		return bloom.Column(
			bloom.Fill(m.back.Behind(m.fronts()[m.front])),
			bloom.Fixed(1, bloom.Box(sc.Fill().Padding(0, 1), bloom.Row(
				bloom.Auto(bloom.Text(m.name()).Style(sc.ToneText(style.Primary).Bold(true))),
				bloom.Fill(m.bar),
			).Gap(2)).Theme(sc)),
		).Keys(
			key.Do(sceneKey, m.nextScene), key.Do(frontKey, m.nextFront),
			key.Do(themeKey, func() tea.Cmd { m.tint = (m.tint + 1) % len(tints); return m.ui.FadeTheme(m.theme()) }),
			key.Do(depthKey, func() tea.Cmd { m.depth = (m.depth + 1) % len(depths); m.ui.SetTheme(m.theme()); return nil }),
			key.Do(pauseKey, m.pause), key.Do(motionKey, m.nextMotion),
			key.Do(quitKey, func() tea.Cmd { return tea.Quit }),
		)
	})
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
