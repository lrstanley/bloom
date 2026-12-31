// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// terminal is a kind of terminal to draw on.
type terminal struct {
	palette style.Palette
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, one with 16 colors, and one
// without any.
func terminals() map[string]terminal {
	return map[string]terminal{
		"truecolor": {style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
			ANSI: [16]color.Color{
				style.Red: lipgloss.Color("#f7768e"), style.Green: lipgloss.Color("#9ece6a"),
				style.Yellow: lipgloss.Color("#e0af68"), style.Blue: lipgloss.Color("#7aa2f7"),
				style.Magenta: lipgloss.Color("#bb9af7"), style.Cyan: lipgloss.Color("#7dcfff"),
			},
		}, style.DepthTrue), colorprofile.TrueColor},
		"16":      {style.Derive(style.Colors{}, style.Depth16), colorprofile.ANSI},
		"nocolor": {style.Derive(style.Colors{}, style.DepthNone), colorprofile.ASCII},
	}
}

// rig is a mail app with a tour over it, on a w×h screen. Nothing moves on it, so
// a frame shows a change at once. A Root routes its keys and the mouse.
type rig struct {
	t     *testing.T
	ui    *bloom.Root
	focus bloom.Focus
	tour  *Tour
	w, h  int
	page  func() bloom.Child
	keys  int       // how many keys the page got
	sent  []tea.Msg // the messages of the tour
}

func newRig(t *testing.T, tm terminal, w, h int, tour *Tour) *rig {
	t.Helper()
	r := &rig{t: t, tour: tour, w: w, h: h}
	r.page = r.mail
	r.ui = bloom.New(bloom.WithFocus(&r.focus), bloom.WithTheme(style.New(tm.palette, style.WithMotion(anim.Off))))
	r.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	tour.Focus(&r.focus)
	r.focus.Set("list")
	r.draw()
	return r
}

// steps are the steps of a tour of the mail app.
func steps() []Step {
	return []Step{
		{Title: "Welcome to Mail", Text: "A quick look around. It takes less than a minute."},
		{Target: "folders", Title: "Folders live here", Text: "Press g then a letter to jump."},
		{Target: "message", Title: "Read here", Text: "Press enter on a message to open it."},
		{Target: "compose", Title: "Write a message", Text: "Press c from anywhere."},
	}
}

func (r *rig) mail() bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		sc := ctx.Theme()
		pane := sc.Frame(style.Neutral, style.Idle).Padding(0, 1)
		box := func(id bloom.ID, title, text string) bloom.Child {
			return bloom.Box(pane, bloom.Text(text).Style(sc.Text())).
				Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(sc.Heading())).ID(id)
		}
		return bloom.Column(
			bloom.Fixed(1, bloom.Row(
				bloom.Fill(bloom.Text(" Mail").Style(sc.Heading())),
				bloom.Auto(bloom.Text("Compose").Style(sc.ToneText(style.Primary)).ID("compose")),
				bloom.Fixed(2, nil),
			)),
			bloom.Fill(bloom.Row(
				bloom.Fixed(18, box("folders", "Folders", "Inbox     12\nDrafts     2\nSent\nArchive")),
				bloom.Fill(bloom.Box(pane, bloom.Text("Ana    Release notes\nBen    Lunch on Friday?\nCleo   Invoice 2041").Style(sc.Text())).
					ID("list").Focusable()),
				bloom.Fill(box("message", "Message", "Hi all,\n\nthe notes for 0.9 are ready to read. Please look over them today.")).
					Min(24).Collapsible(1),
			)),
			bloom.Fixed(1, bloom.Text(" c compose   g go to   ? tour").Style(sc.Muted())),
		)
	})
}

// draw draws the next frame, and returns it without styles.
func (r *rig) draw() string {
	return trimmed(r.frame())
}

func (r *rig) frame() string {
	page := bloom.Box(lipgloss.NewStyle(), r.page()).Keys(key.Do(key.New("test.any", "any", "x"), func() tea.Cmd {
		r.keys++
		return nil
	}))
	return r.ui.Render(r.w, r.h, r.tour.Attach(page))
}

// run runs cmd, gives the tour what it sends, and draws until nothing changes.
func (r *rig) run(cmd tea.Cmd) {
	r.collect(cmd)
	r.draw()
	r.draw() // the light follows a frame later
}

func (r *rig) collect(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil, redraw.Msg:
	case EndMsg, SeenMsg:
		r.sent = append(r.sent, msg)
	default:
		// A batch or a sequence, whose type isn't exported.
		if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice {
			for _, c := range v.Seq2() {
				if c, ok := reflect.TypeAssert[tea.Cmd](c); ok {
					r.collect(c)
				}
			}
		}
	}
}

func (r *rig) send(msg tea.Msg) {
	r.t.Helper()
	cmd := r.ui.Update(msg)
	own, _ := r.tour.Update(msg, r.ui.Frame())
	r.collect(cmd)
	r.run(own)
}

// press presses keys, such as "enter" or "x".
func (r *rig) press(names ...string) {
	r.t.Helper()
	codes := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "left": tea.KeyLeft, "right": tea.KeyRight,
		"up": tea.KeyUp, "down": tea.KeyDown, "pgdown": tea.KeyPgDown, "space": tea.KeySpace,
	}
	for _, name := range names {
		k := tea.KeyPressMsg{Code: codes[name]}
		if k.Code == 0 {
			k = tea.KeyPressMsg{Code: rune(name[0]), Text: name}
		}
		r.send(k)
	}
}

// inTime runs fn where time only moves while everything waits.
func inTime(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, fn)
}

// click clicks the middle of the node with the given ID.
func (r *rig) click(id bloom.ID) {
	r.t.Helper()
	at, ok := r.ui.Frame().Rect(id)
	if !ok {
		r.t.Fatalf("%s isn't on screen:\n%s", id, r.draw())
	}
	x, y := (at.Min.X+at.Max.X)/2, (at.Min.Y+at.Max.Y)/2
	r.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	r.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// rect returns where the callout is.
func (r *rig) rect() image.Rectangle {
	at, _ := r.ui.Frame().Rect(r.tour.ID())
	return at
}

func trimmed(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
