// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image/color"
	"reflect"
	"strings"
	"testing"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// screen is the part that the models of TestByHand share: two nodes to move
// the focus between, and a key bound in the layout.
type screen struct {
	ui    *Root
	focus Focus
	count int
}

func newScreen() *screen {
	m := &screen{}
	m.ui = New(WithFocus(&m.focus), WithTheme(paintedTheme()))
	return m
}

func (m *screen) Init() tea.Cmd { return m.ui.Init() }

func (m *screen) layout() Child {
	return Column(
		Text("a").ID("a").Focusable(),
		Text("b").ID("b").Focusable(),
		Text(strings.Repeat("+", m.count)),
	).Keys(key.Do(key.New("add", "add", "+"), func() tea.Cmd { m.count++; return nil }))
}

// short leaves everything to bloom. byHand handles the size and the keys
// itself, as the doc comment of Root shows. It takes one key before bloom
// sees it, and records the keys that bloom does not use.
type (
	short  struct{ *screen }
	byHand struct {
		*screen

		width, height int
		taken, unused []string
	}
)

func (m short) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m, m.ui.Update(msg) }
func (m short) View() tea.View                          { return m.ui.View(m.layout()) }

func (m *byHand) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil // bloom isn't told
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+z" {
			m.taken = append(m.taken, msg.String())
			return m, nil
		}
		cmd, used := m.ui.Key(msg)
		if !used {
			m.unused = append(m.unused, msg.String())
		}
		return m, cmd
	}
	return m, m.ui.Update(msg)
}

func (m *byHand) View() tea.View {
	v := m.ui.ViewSize(m.width, m.height-1, m.layout())
	v.SetContent(v.Content + "\n" + "footer")
	v.AltScreen = true
	return v
}

// paintedTheme returns a theme that paints its own background, instead of
// leaving the terminal's.
func paintedTheme() *style.Theme {
	c := style.Colors{Bg: lipgloss.Color("#101020"), Fg: lipgloss.Color("#e0e0f0")}
	p := style.Derive(c, style.DepthTrue)
	p.Background.Fill.Color = c.Bg
	return style.New(p)
}

// A model that handles the window's size and the keys itself, as the doc
// comment of Root shows, must behave like a model that leaves them to bloom.
func TestByHand(t *testing.T) {
	t.Parallel()

	a, b := short{newScreen()}, &byHand{screen: newScreen()}
	a.Update(tea.WindowSizeMsg{Width: 10, Height: 4})
	b.Update(tea.WindowSizeMsg{Width: 10, Height: 5})
	press := func(k tea.KeyPressMsg) {
		a.Update(k)
		b.Update(k)
		short, hand := a.View(), b.View()
		if got := strings.TrimSuffix(hand.Content, "\nfooter"); got != short.Content {
			t.Fatalf("%s: by hand it's\n%s\nand short\n%s", k, got, short.Content)
		}
		if a.focus.Current() != b.focus.Current() || a.count != b.count {
			t.Fatalf("%s: by hand, focus %q and count %d, and short, %q and %d", k, b.focus.Current(), b.count, a.focus.Current(), a.count)
		}
	}
	a.View()
	b.View()
	tab, plus := tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: '+', Text: "+"}
	for _, k := range []tea.KeyPressMsg{tab, plus, tab, plus, {Code: 'x', Text: "x"}, {Code: 'z', Mod: tea.ModCtrl}} {
		press(k)
	}
	if a.focus.Current() != "b" || a.count != 2 {
		t.Errorf("focus %q and count %d, want b and 2", a.focus.Current(), a.count)
	}
	if want := []string{"x"}; !reflect.DeepEqual(b.unused, want) {
		t.Errorf("unused keys %q, want %q", b.unused, want)
	}
	if want := []string{"ctrl+z"}; !reflect.DeepEqual(b.taken, want) {
		t.Errorf("taken keys %q, want %q", b.taken, want)
	}
}

// View draws what ViewSize does at the window's size, but in the alternate
// screen and in the theme's colors. Where the theme has no color, View
// leaves the terminal's.
func TestView(t *testing.T) {
	t.Parallel()

	for name, theme := range map[string]*style.Theme{"plain": nil, "painted": paintedTheme()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := New(WithTheme(theme))
			if got := r.View(Text("a")).Content; got != "" {
				t.Errorf("before the window's size is known, it draws %q", got)
			}
			r.Update(tea.WindowSizeMsg{Width: 3, Height: 2})
			if got, want := r.Size(), (Size{W: 3, H: 2}); got != want {
				t.Errorf("size %v, want %v", got, want)
			}
			v, w := r.View(Text("a")), r.ViewSize(3, 2, Text("a"))
			if v.Content != w.Content || !v.AltScreen || w.AltScreen {
				t.Errorf("View gave %q (alt screen %v), and ViewSize %q (%v)", v.Content, v.AltScreen, w.Content, w.AltScreen)
			}
			var fg, bg color.Color
			if theme != nil {
				p := theme.Palette().Background
				fg, bg = p.Text.Color, p.Fill.Color
			}
			if v.ForegroundColor != fg || v.BackgroundColor != bg {
				t.Errorf("painted in %v on %v, want %v on %v", v.ForegroundColor, v.BackgroundColor, fg, bg)
			}
		})
	}
}

// Components take their styles from the root's theme, for the layer that the
// nearest box says it is. Outside a root, they take them from the default
// theme.
func TestContextTheme(t *testing.T) {
	t.Parallel()

	var got style.Scope
	probe := LayoutFunc(func(ctx Context) Child { got = ctx.Theme(); return Text("x") })
	Render(5, 5, probe)
	if got != style.Default().Scope {
		t.Error("outside a root, it isn't the default theme")
	}
	theme := paintedTheme()
	r := New(WithTheme(theme))
	r.Render(5, 5, probe)
	if got != theme.Scope {
		t.Error("it isn't the root's theme")
	}
	raised := theme.On(style.Raised)
	r.Render(5, 5, Box(lipgloss.NewStyle(), Column(probe)).Theme(raised))
	if got != raised {
		t.Error("it isn't the box's")
	}
	r.SetTheme(nil)
	r.Render(5, 5, probe)
	if got != style.Default().Scope || r.Theme() != style.Default() {
		t.Error("a nil theme isn't the default one")
	}
}

// Overrides change the theme that a box would have without them, so boxes
// inside each other combine theirs, and keep the layer.
func TestBoxOverride(t *testing.T) {
	t.Parallel()

	var got style.Scope
	probe := LayoutFunc(func(ctx Context) Child { got = ctx.Theme(); return Text("x") })
	box := func(c Child) BoxNode { return Box(lipgloss.NewStyle(), c) }
	danger := style.NewOverride(style.WithTone(style.Primary, style.Danger))
	double := style.NewOverride(style.WithBorder(lipgloss.DoubleBorder()))
	theme := paintedTheme()
	raised := theme.On(style.Raised)
	r := New(WithTheme(theme))

	for name, tt := range map[string]struct {
		tree Child
		want style.Scope
	}{
		"root":    {box(probe).Override(danger), theme.With(danger)},
		"nil":     {box(probe).Override(nil), theme.Scope},
		"nested":  {box(Column(box(probe).Override(double))).Override(danger), theme.With(danger).With(double)},
		"layer":   {box(box(probe).Override(danger)).Theme(raised), raised.With(danger)},
		"both":    {box(probe).Theme(raised).Override(danger), raised.With(danger)},
		"replace": {box(box(probe).Theme(raised)).Override(danger), raised},
		"overlay": {box(Overlay(Text("x"), Layer(probe))).Override(danger), theme.With(danger)},
		"edge":    {Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), Text("x")).Edge(Top, Start, probe).Override(danger), theme.With(danger)},
	} {
		got = style.Scope{}
		for range 2 { // the second frame gives the same theme
			r.Render(9, 5, tt.tree)
			if got != tt.want {
				t.Errorf("%s: it isn't the theme expected", name)
			}
		}
	}

	Render(5, 5, box(probe).Override(danger))
	if got != style.Default().With(danger) {
		t.Error("outside a root, it doesn't change the default theme")
	}
}
