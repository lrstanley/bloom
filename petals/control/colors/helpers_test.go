// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	pink = RGB{0xff, 0x6f, 0x91}
	blue = RGB{0x7a, 0xa2, 0xf7}
)

// screen returns s without its styles, and without the spaces at the ends of its
// lines.
func screen(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// press returns the press of key k, for example "enter", "shift+up" or a letter.
func press(k string) tea.KeyPressMsg {
	codes := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "left": tea.KeyLeft, "right": tea.KeyRight,
		"up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"backspace": tea.KeyBackspace, "tab": tea.KeyTab,
	}
	name, shift := strings.CutPrefix(k, "shift+")
	var mod tea.KeyMod
	if shift {
		mod = tea.ModShift
	}
	if c, ok := codes[name]; ok {
		return tea.KeyPressMsg{Code: c, Mod: mod}
	}
	if k == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: r, Text: k}
}

// petal is a picker or a field.
type petal interface {
	bloom.Child
	Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
}

// rig is a petal in a Root on a 70×24 screen, at the third cell of its third row,
// under something else that takes the focus.
type rig struct {
	t      *testing.T
	ui     *bloom.Root
	focus  *bloom.Focus
	p      petal
	sent   []ChangeMsg
	picked []RGB
}

const (
	rigX = 2
	rigY = 2
)

func newRig(t *testing.T, p petal) *rig {
	t.Helper()
	r := &rig{t: t, focus: &bloom.Focus{}, p: p}
	r.ui = bloom.New(bloom.WithFocus(r.focus))
	switch p := p.(type) {
	case *Picker:
		p.SetID("pick").FocusFrom(r.focus)
	case *Field:
		p.SetID("field").FocusFrom(r.focus).Styles(still(p.styles.Get()))
	}
	r.draw()
	return r
}

// still returns st with a popover that opens and closes at once, because no
// program runs here to draw the frames of a fade.
func still(st FieldStyles) FieldStyles {
	st.Float.Open, st.Float.Close = style.Transition{}, style.Transition{}
	return st
}

func (r *rig) draw() string {
	return r.ui.Render(70, 24, bloom.Column(
		bloom.Fixed(rigY, bloom.Text("other").ID("other").Focusable()),
		bloom.Auto(bloom.Row(bloom.Fixed(rigX, nil), bloom.Fill(r.p))),
		bloom.Fill(nil),
	))
}

// run runs cmd and those that follow from it, and keeps the messages it sends.
func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case ChangeMsg:
		r.sent = append(r.sent, msg)
	case PickMsg:
		r.picked = append(r.picked, msg.Color)
	default:
		c, _ := r.p.Update(msg, r.ui.Frame())
		r.run(c)
	}
}

// send gives msgs to the Root and then the petal, and draws the screen.
func (r *rig) send(msgs ...tea.Msg) *rig {
	for _, msg := range msgs {
		r.run(r.ui.Update(msg))
		cmd, _ := r.p.Update(msg, r.ui.Frame())
		r.run(cmd)
		r.draw()
	}
	return r
}

func (r *rig) keys(ks ...string) *rig {
	for _, k := range ks {
		r.send(press(k))
	}
	return r
}

// down, move and up are the mouse button at a cell of the petal.
func down(x, y int) tea.Msg {
	return tea.MouseClickMsg{X: rigX + x, Y: rigY + y, Button: tea.MouseLeft}
}

func move(x, y int) tea.Msg {
	return tea.MouseMotionMsg{X: rigX + x, Y: rigY + y, Button: tea.MouseLeft}
}

func up(x, y int) tea.Msg {
	return tea.MouseReleaseMsg{X: rigX + x, Y: rigY + y, Button: tea.MouseLeft}
}

func wheel(x, y int) tea.Msg {
	return tea.MouseWheelMsg{X: rigX + x, Y: rigY + y, Button: tea.MouseWheelDown}
}

// click clicks the middle of the first s on screen.
func (r *rig) click(s string) *rig {
	r.t.Helper()
	for y, line := range strings.Split(ansi.Strip(r.draw()), "\n") {
		if before, _, ok := strings.Cut(line, s); ok {
			x := ansi.StringWidth(before) + ansi.StringWidth(s)/2 - rigX
			return r.send(down(x, y-rigY), up(x, y-rigY))
		}
	}
	r.t.Fatalf("no %q on screen:\n%s", s, screen(r.draw()))
	return r
}

// want checks the color and the changes sent since the last want.
func (r *rig) want(c RGB, done ...bool) {
	r.t.Helper()
	var got RGB
	switch p := r.p.(type) {
	case *Picker:
		got = p.Value()
	case *Field:
		got, _ = p.Value()
	}
	if got != c {
		r.t.Errorf("the color is %v, not %v", got, c)
	}
	if len(r.sent) != len(done) {
		r.t.Errorf("sent %v, not %d changes", r.sent, len(done))
	} else {
		for i, msg := range r.sent {
			if msg.Done != done[i] {
				r.t.Errorf("change %d, %v, has the wrong Done", i, msg)
			}
		}
	}
	if n := len(r.sent); n > 0 && r.sent[n-1].OK && r.sent[n-1].Color != c {
		r.t.Errorf("the last change is %v, not %v", r.sent[n-1], c)
	}
	r.sent = nil
}

// depths returns a scope for each color depth the frames are drawn in: true color
// with a theme of its own, the terminal's 16 colors, and no color.
func depths() map[string]style.Scope {
	return map[string]style.Scope{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)).On(style.Surface),
		"16":      style.Default().Scope,
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope,
	}
}
