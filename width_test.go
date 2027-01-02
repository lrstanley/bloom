// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep"
	"github.com/charmbracelet/x/ansi"
)

// family is one emoji made of four. It is eight cells wide to ansi.WcWidth,
// and two to ansi.GraphemeWidth. A heart is one to the first, and two to the
// second.
const family = "👨‍👩‍👧‍👦"

// unicodeCore is the terminal's report on whether it measures text by
// grapheme cluster.
func unicodeCore(v ansi.ModeSetting) tea.Msg {
	return tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: v}
}

func TestWidthFollowsTerminal(t *testing.T) {
	t.Parallel()

	wc, grapheme := ansi.WcWidth, ansi.GraphemeWidth
	tests := []struct {
		name string
		opts []Option
		msg  tea.Msg
		want ansi.Method
	}{
		{"no report", nil, nil, wc},
		{"not recognized", nil, unicodeCore(ansi.ModeNotRecognized), wc},
		{"permanently reset", nil, unicodeCore(ansi.ModePermanentlyReset), wc},
		{"reset", nil, unicodeCore(ansi.ModeReset), grapheme},
		{"set", nil, unicodeCore(ansi.ModeSet), grapheme},
		{"permanently set", nil, unicodeCore(ansi.ModePermanentlySet), grapheme},
		{"another mode", nil, tea.ModeReportMsg{Mode: ansi.ModeSynchronizedOutput, Value: ansi.ModeReset}, wc},
		{"option wins", []Option{WithWidthMethod(wc)}, unicodeCore(ansi.ModeSet), wc},
		{"option without a report", []Option{WithWidthMethod(grapheme)}, nil, grapheme},
		{"option the terminal lacks", []Option{WithWidthMethod(grapheme)}, unicodeCore(ansi.ModeNotRecognized), grapheme},
	}
	bg := lipgloss.NewStyle().Background(lipgloss.Color("#333333"))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, s := range []string{"❤️", "⚙️ ok", family, "ab", "🇯🇵", "日本"} {
				r := New(tt.opts...)
				tree := Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), Text(s).Style(bg))
				r.ViewSize(16, 3, tree)
				r.Update(tt.msg)
				c := canvas.Parse(r.ViewSize(16, 3, tree).Content, tt.want)
				if c.Width() != 16 {
					t.Fatalf("%q: the frame is %d cells wide", s, c.Width())
				}
				if got := c.CellAt(15, 1); got == nil || got.Content != "│" {
					t.Errorf("%q: the right border isn't in the last column, which has %v", s, got)
				}
				for x := 1; x < 15; x++ {
					if got := c.CellAt(x, 1); got.Width > 0 && got.Style.Bg == nil {
						t.Errorf("%q: cell %d has no background", s, x)
					}
				}
			}
		})
	}
}

// TestWidthSwitch checks that a frame after the terminal's report is the one
// that a root measuring that way from the start draws, so that nothing
// measured the old way is kept.
func TestWidthSwitch(t *testing.T) {
	t.Parallel()

	text := "❤️ one " + family + " two ❤️❤️ three " + family + family
	buf := NewBuffer(strings.Repeat(text+"\n", 20))
	st := lipgloss.NewStyle().Background(lipgloss.Color("#333333"))
	emoji := lipgloss.Border{Top: "❤️", Bottom: "═", Left: "│", Right: "│", TopLeft: "┌", TopRight: "┐", BottomLeft: "└", BottomRight: "┘"}
	var methods []ansi.Method
	trees := map[string]Child{
		"plain":     Text(text),
		"wrapped":   Text(text).Style(st),
		"centered":  Text(text).Style(st.Align(lipgloss.Center)),
		"one line":  Text(text).Style(st).NoWrap(),
		"truncated": Text(text).Style(st.Padding(0, 1)).Truncate(),
		"marquee":   Marquee(text, 0.3),
		"row":       Row(Text("❤️"), Text(family), Fill(Text("end"))),
		"frame":     Box(lipgloss.NewStyle().Border(emoji), Text("a")),
		"rule":      Rule(emoji).Ends("❤️", family).Place(Start, Text("a")),
		"viewport":  Viewport(buf).Wrap(WrapWords),
		"unwrapped": Viewport(buf),
		"list":      List(9, func(int) Child { return Text(text) }),
		"effect":    Transition(0.5, Text(text).Style(st), fx.Dim{Amount: 0.5}),
		"tooltip":   Column(Text("a").ID("a").Tooltip(text).TooltipOpen(true)),
		"fold":      Column(Fixed(1, Row(Fixed(9, Text(text).ID("a").Truncate().TooltipOpen(true))))),
		"its method": LayoutFunc(func(ctx Context) Child {
			methods = append(methods, ctx.WidthMethod())
			return Text("a")
		}),
	}
	for name, tree := range trees {
		opts := []Option{WithTooltips(Tooltips{})}
		r := New(opts...)
		before := r.Render(21, 7, tree)
		if want := New(append(opts, WithWidthMethod(ansi.WcWidth))...).Render(21, 7, tree); before != want {
			t.Errorf("%s, before the report:\n%s\nwant\n%s", name, before, want)
		}
		r.Update(unicodeCore(ansi.ModeReset))
		got := r.Render(21, 7, tree)
		if want := New(append(opts, WithWidthMethod(ansi.GraphemeWidth))...).Render(21, 7, tree); got != want {
			t.Errorf("%s, after the report:\n%s\nwant\n%s", name, got, want)
		}
		if name != "its method" && got == before {
			t.Errorf("%s: both methods draw the same, so it tests nothing", name)
		}
	}
	if len(methods) != 4 || methods[0] != ansi.WcWidth || methods[2] != ansi.GraphemeWidth {
		t.Errorf("a component saw the methods %v", methods)
	}
}

// TestWidthSwitchLayers checks that a layer goes on entering over the report,
// and that one exits only once it was drawn since.
func TestWidthSwitchLayers(t *testing.T) {
	setMotion(t, anim.Full)

	in := newProgress()
	r, wait := presenceRoot()
	view := func(open bool) string {
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("❤️b")).ID("d").Anchor(Start, Start).Enter(linear, in).Exit(linear, fx.Fade{}))
		}
		r.Update("msg") // a frame follows each message
		return ansi.Strip(r.Render(6, 1, Overlay(Text("......"), layers...)))
	}
	view(false)
	view(true)
	wait(time.Second / 4)
	view(true)
	r.Update(unicodeCore(ansi.ModeReset))
	wait(time.Second / 4)
	view(true)
	if got := in.take(); got != 0.5 {
		t.Fatalf("entering at %v after the report, want 0.5", got)
	}
	wait(time.Second)
	if got := view(true); got != "❤️b..." {
		t.Fatalf("entered: %q", got)
	}
	if got := view(false); got != "❤️b..." {
		t.Fatalf("exiting: %q", got)
	}

	// What the layer last showed was measured the old way.
	for _, exiting := range []bool{false, true} {
		r, wait = presenceRoot()
		view(true)
		if exiting {
			view(false)
			wait(time.Second / 4)
			view(false)
		}
		r.Update(unicodeCore(ansi.ModeReset))
		if got := view(false); got != "......" {
			t.Fatalf("gone with the report, exiting %v: %q", exiting, got)
		}
	}
}

// remembers is a component that is as wide as its text, measured as in its last
// layout, since a Measurer isn't told how.
type remembers struct {
	text   string
	method ansi.Method
}

func (c *remembers) Measure(Size) Size { return Size{c.method.StringWidth(c.text), 1} }

func (c *remembers) Layout(ctx Context) Child {
	c.method = ctx.WidthMethod()
	return Text(c.text)
}

func TestWidthSwitchRemeasures(t *testing.T) {
	t.Parallel()

	r, c := New(), &remembers{text: "❤️❤️"}
	view := func() string { return ansi.Strip(r.ViewSize(8, 1, Row(Auto(c), Fixed(1, Text("|")))).Content) }
	view()
	cmd := r.Update(unicodeCore(ansi.ModeSet))
	view() // c is still measured as before here, and learns of the change
	quiet := false
	for _, msg := range drain(cmd) {
		if _, ok := msg.(QuietMsg); ok {
			quiet = true
		}
	}
	if !quiet {
		t.Error("no second frame was asked for")
	}
	if got, want := view(), "❤️❤️|   "; got != want {
		t.Errorf("the second frame is %q, want %q", got, want)
	}
	if len(drain(r.Update(unicodeCore(ansi.ModeReset)))) > 0 {
		t.Error("a report that changes nothing asked for another frame")
	}
}

// boxed draws text in a box as wide as the terminal, over a row that changes on
// a key. Bubble Tea turns grapheme clustering on along with the next frame that
// differs, so there has to be one after the terminal's report.
type boxed struct {
	ui    *Root
	text  string
	ready bool
	w, h  int
}

func (boxed) Init() tea.Cmd { return nil }

func (m boxed) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.KeyPressMsg:
		m.ready = true
	}
	return m, m.ui.Update(msg)
}

func (m boxed) View() tea.View {
	state := "press a key"
	if m.ready {
		state = "ready"
	}
	v := m.ui.ViewSize(m.w, m.h, Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), Column(Text(m.text), Text(state))))
	v.AltScreen = true
	return v
}

// TestWidthInTerminal checks that borders are straight in a terminal that has
// grapheme clustering, and in one that doesn't.
func TestWidthInTerminal(t *testing.T) {
	t.Parallel()

	for _, clusters := range []bool{false, true} {
		for name, text := range map[string]string{"gear": "⚙️ gear", "family": family + " all"} {
			t.Run(name+" "+strconv.FormatBool(clusters), func(t *testing.T) {
				t.Parallel()

				h := steep.NewHarness(t, boxed{ui: New(), text: text}, steep.WithWindowSize(18, 4),
					steep.WithTimeout(10*time.Second), steep.WithGraphemeClusters(clusters))
				h.Wait("press a key").Key("enter").Wait("ready").WaitSettle()
				screen := h.Session().Terminal().Screen()
				for y, want := range []string{"┐", "│", "│", "┘"} {
					if got := screen.CellAt(17, y).Content; got != want {
						t.Errorf("row %d ends in %q, want %q:\n%s", y, got, want, h.View())
					}
				}
			})
		}
	}
}
