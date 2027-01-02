// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"bloomfx.dev/bloom/anim"
	"getsteep.dev/steep"
	"github.com/charmbracelet/x/ansi"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// wrapping takes one row when there is room for it, and two when there
// isn't.
type wrapping struct{}

func (wrapping) Layout(ctx Context) Child {
	if ctx.Width() >= 5 {
		return Row(Text("abc"), Text("de"))
	}
	return Column(Text("abc"), Text("de"))
}

func TestMeasure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		w, h int
		c    Child
		want Size
	}{
		{"natural", 0, 0, Text("ab\ncde"), Size{W: 3, H: 2}},
		{"cut", 2, 1, Text("ab\ncde"), Size{W: 2, H: 1}},
		{"layouter with room", 0, 0, wrapping{}, Size{W: 5, H: 1}},
		{"layouter without room", 4, 0, wrapping{}, Size{W: 3, H: 2}},
		{"nil", 10, 10, nil, Size{}},
	}
	for _, tt := range tests {
		if got := Measure(tt.w, tt.h, tt.c); got != tt.want {
			t.Errorf("%s: Measure(%d, %d) = %v, want %v", tt.name, tt.w, tt.h, got, tt.want)
		}
	}
}

// What a component measures in its Layout is as big as it is when it's drawn there.
func TestContextMeasure(t *testing.T) {
	t.Parallel()

	var f Focus
	f.Set("pane")
	theme := paintedTheme()
	themed := LayoutFunc(func(ctx Context) Child {
		if ctx.Theme() == theme.On(style.Raised) {
			return Text("raised")
		}
		return Text("not")
	})
	focused := LayoutFunc(func(ctx Context) Child {
		if on, _ := ctx.Focus(); on {
			return Text("focused")
		}
		return Text("not")
	})
	tests := []struct {
		name string
		w, h int
		c    Child
		want [2]Size // by ansi.Method
	}{
		{"text", 0, 0, Text("a\n❤️ b"), [...]Size{{3, 2}, {4, 2}}},
		{"cut", 2, 1, Text("a\n❤️ b"), [...]Size{{1, 1}, {2, 1}}},
		{"wrapped", 3, 0, Text("❤️ b"), [...]Size{{3, 1}, {2, 2}}},
		{"theme", 0, 0, themed, [...]Size{{6, 1}, {6, 1}}},
		{"focus", 0, 0, focused, [...]Size{{7, 1}, {7, 1}}},
		{"focus inside", 0, 0, Box(lipgloss.NewStyle(), focused).ID("other").Focusable(), [...]Size{{3, 1}, {3, 1}}},
		{"measures too", 0, 0, LayoutFunc(func(ctx Context) Child {
			return Text(strings.Repeat("x", ctx.Measure(0, 0, Text("❤️❤️")).W))
		}), [...]Size{{2, 1}, {4, 1}}},
		{"nil", 10, 10, nil, [2]Size{}},
	}
	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		for _, tt := range tests {
			var got Size
			r := New(WithWidthMethod(method), WithFocus(&f), WithTheme(theme))
			r.Render(20, 5, Box(lipgloss.NewStyle(), LayoutFunc(func(ctx Context) Child {
				got = ctx.Measure(tt.w, tt.h, tt.c)
				return nil
			})).ID("pane").Focusable().Theme(theme.On(style.Raised)))
			if got != tt.want[method] {
				t.Errorf("%s, by %d: %v, want %v", tt.name, method, got, tt.want[method])
			}
		}
	}
	// Nothing of the root is left for who measures next.
	if got := Measure(0, 0, focused).W; got != 3 {
		t.Errorf("Measure found a focus")
	}
	if got := (Context{}).Measure(0, 0, Text("❤️")).W; got != 2 {
		t.Errorf("a Context of no root measures ❤️ as %d cells, want 2", got)
	}
}

func TestSolveMatchesRoot(t *testing.T) {
	t.Parallel()

	for _, size := range []image.Point{{200, 60}, {120, 30}, {70, 20}} {
		tree := benchTree(4, 1, 0.5)
		r := New()
		r.Render(size.X, size.Y, tree)
		solved := Solve(size.X, size.Y, tree)
		for _, id := range []ID{"sidebar", "log", benchItemIDs[4], "dialog"} {
			want, wantOK := r.Frame().Rect(id)
			got, gotOK := solved.Rect(id)
			if id == "dialog" {
				// Solve does not run effects, so a layer that slides is
				// where it was laid out.
				continue
			}
			if got != want || gotOK != wantOK {
				t.Errorf("%v at %v: Solve %v %v, Root %v %v", id, size, got, gotOK, want, wantOK)
			}
		}
	}
}

// TestRenderAfterSolve checks that Render draws new text after many calls to
// Solve. Solve ends frames of a renderer's cache without drawing them. If it
// used Render's renderers, that cache would parse other text into the
// canvases of the last drawn frame, and Render would take the new frame for
// that one.
func TestRenderAfterSolve(t *testing.T) {
	if got := ansi.Strip(Render(5, 1, Text("aaaaa"))); got != "aaaaa" {
		t.Fatalf("first frame: %q", got)
	}
	for range 2 * 64 {
		Solve(5, 1, Text("x"))
	}
	if got := ansi.Strip(Render(5, 1, Text("bbbbb"))); got != "bbbbb" {
		t.Fatalf("after Solve: got %q, want %q", got, "bbbbb")
	}
}

func TestUnchangedFrame(t *testing.T) {
	t.Parallel()

	r := New()
	first := r.Render(80, 24, benchTree(2, 0, -1))
	frame := r.Frame()
	again := r.Render(80, 24, benchTree(2, 0, -1))
	if unsafe.StringData(first) != unsafe.StringData(again) || r.Frame() != frame {
		t.Fatal("an unchanged frame was drawn again")
	}
	if changed := r.Render(80, 24, benchTree(3, 0, -1)); changed == first {
		t.Fatal("a changed frame was not drawn")
	}
}

func TestMouseMode(t *testing.T) {
	t.Parallel()

	var f Focus
	nothing := func() tea.Cmd { return nil }
	tests := []struct {
		name string
		opts []Option
		tree Child
		want tea.MouseMode
	}{
		{"nothing", nil, Text("x").ID("x"), tea.MouseModeNone},
		{"click handler", nil, Text("x").On(on.Click(nothing)), tea.MouseModeCellMotion},
		{"wheel handler", nil, Text("x").On(on.Scroll(func(_, _ int) tea.Cmd { return nil })), tea.MouseModeCellMotion},
		{"scrolled viewport", nil, Viewport(NewBuffer("a\nb\nc")).OnScroll(func(ViewportPos) tea.Cmd { return nil }), tea.MouseModeCellMotion},
		{"selectable", nil, Text("x").Selectable(), tea.MouseModeCellMotion},
		{"hover style", nil, Text("x").HoverStyle(lipgloss.NewStyle().Bold(true)), tea.MouseModeAllMotion},
		{"hover handler", nil, Column(Text("x").On(on.Click(nothing)), Text("y").On(on.Hover(func(bool) tea.Cmd { return nil }))), tea.MouseModeAllMotion},
		{"focusable without focus", nil, Text("x").ID("x").Focusable(), tea.MouseModeNone},
		{"click to focus", []Option{WithFocus(&f)}, Text("x").ID("x").Focusable(), tea.MouseModeCellMotion},
		{"tooltip with tooltips off", nil, Text("x").Tooltip("tip"), tea.MouseModeNone},
		{"tooltip", []Option{WithTooltips(Tooltips{})}, Text("x").Tooltip("tip"), tea.MouseModeAllMotion},
		{"tooltips on without any", []Option{WithTooltips(Tooltips{})}, Text("x").On(on.Click(nothing)), tea.MouseModeCellMotion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := New(tt.opts...).ViewSize(10, 2, tt.tree).MouseMode; got != tt.want {
				t.Fatalf("mouse mode %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCursor(t *testing.T) {
	t.Parallel()

	input := Text("> abc").Cursor(tea.NewCursor(3, 0))
	tree := Row(Fixed(10, Text("label")), input)

	v := New().ViewSize(30, 3, tree)
	if v.Cursor == nil || v.Cursor.X != 13 || v.Cursor.Y != 0 {
		t.Fatalf("cursor = %+v, want 13,0", v.Cursor)
	}

	covered := Overlay(tree, Layer(Text("dialog over the input")).Anchor(End, Start))
	if cur := New().ViewSize(30, 3, covered).Cursor; cur != nil {
		t.Fatalf("cursor under a layer is shown at %+v", cur)
	}
}

func TestSetColors(t *testing.T) {
	t.Parallel()

	var (
		paper  = color.RGBA{R: 0xf3, G: 0xed, B: 0xe2, A: 0xff}
		ink    = color.RGBA{R: 0x2d, G: 0x2a, B: 0x26, A: 0xff}
		termBg = color.RGBA{R: 0x10, G: 0x10, B: 0x20, A: 0xff}
		termFg = color.RGBA{R: 0xc0, G: 0xc0, B: 0xd0, A: 0xff}
		echoBg = color.RGBA{R: 0x20, G: 0x20, B: 0x30, A: 0xff}
	)
	want := func(r *Root, fg, bg color.Color) {
		t.Helper()
		r.Render(1, 1, Text("a"))
		if got := r.r.env; !got.Equal(canvas.Env{Fg: fg, Bg: bg}) {
			t.Fatalf("colors are %v on %v, want %v on %v", got.Fg, got.Bg, fg, bg)
		}
	}

	r := New()
	want(r, canvas.DefaultEnv.Fg, canvas.DefaultEnv.Bg)
	// The terminal's reports fill in the colors that the model did not set.
	r.Update(tea.BackgroundColorMsg{Color: termBg})
	want(r, canvas.DefaultEnv.Fg, termBg)
	r.SetColors(nil, paper)
	want(r, canvas.DefaultEnv.Fg, paper)
	// A report never replaces a color that the model set. It is kept for
	// when the model sets the color back to nil.
	r.Update(tea.BackgroundColorMsg{Color: echoBg})
	r.Update(tea.ForegroundColorMsg{Color: termFg})
	want(r, termFg, paper)
	r.SetColors(ink, paper)
	want(r, ink, paper)
	r.SetColors(nil, nil)
	want(r, termFg, echoBg)

	r = New(WithColors(ink, paper))
	want(r, ink, paper)
	r.Update(tea.BackgroundColorMsg{Color: termBg})
	r.Update(tea.ForegroundColorMsg{Color: termFg})
	want(r, ink, paper)
}

func TestSetColorsRedraws(t *testing.T) {
	t.Parallel()

	tree := Overlay(Text("behind the dialog"), Layer(Text("dialog")).Anchor(End, Start).Modal().Backdrop(fx.Dim{Amount: 0.5}))
	r := New(WithColors(color.White, color.Black))
	dark := r.Render(20, 1, tree)
	r.SetColors(color.RGBA{R: 0x2d, G: 0x2a, B: 0x26, A: 0xff}, color.RGBA{R: 0xf3, G: 0xed, B: 0xe2, A: 0xff})
	if light := r.Render(20, 1, tree); light == dark {
		t.Fatalf("the backdrop is drawn the same after the colors changed: %q", light)
	}
	r.SetColors(color.White, color.Black)
	if again := r.Render(20, 1, tree); again != dark {
		t.Fatalf("the backdrop is drawn as %q after the colors changed back, want %q", again, dark)
	}
}

func TestEnvWithUncomparableColors(t *testing.T) {
	t.Parallel()

	r := New(WithColors(sliceColor{0xff}, sliceColor{0}))
	r.Render(4, 1, Text("a"))
	r.Render(4, 1, Text("a"))
}

// sliceColor is a valid [color.Color] that cannot be compared with ==.
type sliceColor []uint8

func (c sliceColor) RGBA() (r, g, b, a uint32) {
	v := uint32(c[0]) * 0x101
	return v, v, v, 0xffff
}

// goid returns the ID of the calling goroutine, read from its stack trace.
func goid() string {
	buf := make([]byte, 64)
	buf = buf[:runtime.Stack(buf, false)]
	// "goroutine 123 [running]:..."
	buf = bytes.TrimPrefix(buf, []byte("goroutine "))
	id, _, _ := bytes.Cut(buf, []byte(" "))
	return string(id)
}

// firstWrite is an output that reports when the program first draws. That is
// the first write that contains want, which is the view's text, because
// Bubble Tea writes its startup queries before it.
type firstWrite struct {
	once  sync.Once
	want  []byte
	drawn chan struct{}
}

func (w *firstWrite) Write(p []byte) (int, error) {
	if bytes.Contains(p, w.want) {
		w.once.Do(func() { close(w.drawn) })
	}
	return len(p), nil
}

type doneMsg struct{}

// loopModel records on which goroutine, and in what order, Bubble Tea runs a
// click's handler, Update, and View. It also records where the handler's
// command runs.
type loopModel struct {
	ui      *Root
	clicked bool
	steps   []string // each is "what goroutine"
	cmdOn   string
}

func (m *loopModel) Init() tea.Cmd { return nil }

func (m *loopModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.MouseReleaseMsg:
		// This is recorded before Root.Update, which would run the handler
		// if OnMouse had not.
		m.steps = append(m.steps, "update "+goid())
	case doneMsg:
		return m, tea.Quit
	}
	return m, m.ui.Update(msg)
}

func (m *loopModel) View() tea.View {
	if m.clicked && !slices.ContainsFunc(m.steps, func(s string) bool { return s[:4] == "view" }) {
		m.steps = append(m.steps, "view "+goid())
	}
	v := m.ui.ViewSize(20, 2, Text("click").On(on.Click(func() tea.Cmd {
		m.clicked = true
		m.steps = append(m.steps, "handler "+goid())
		return func() tea.Msg {
			m.cmdOn = goid()
			return doneMsg{}
		}
	})))
	return v
}

// TestBubbleTeaEventLoop pins the Bubble Tea behavior that handlers rely on.
// For an event, Bubble Tea calls OnMouse, then Update with the event, then
// View, all on its event loop. It runs the command that OnMouse returns
// there too, but if that command returns a batch, it runs the commands of
// the batch elsewhere.
func TestBubbleTeaEventLoop(t *testing.T) {
	t.Parallel()

	in, feed := io.Pipe()
	out := &firstWrite{want: []byte("click"), drawn: make(chan struct{})}
	m := &loopModel{ui: New()}
	p := tea.NewProgram(m,
		tea.WithInput(in), tea.WithOutput(out), tea.WithWindowSize(20, 2),
		tea.WithoutSignalHandler(), tea.WithoutCatchPanics(),
	)
	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()

	// Drawing, reading the input, and running the command share one
	// deadline. When it passes, the program is stopped before its steps are
	// read.
	timeout := time.After(5 * time.Second)
	fail := func(why string) {
		t.Helper()
		p.Kill()
		<-done
		_ = feed.Close()
		t.Fatalf("%s; steps %q", why, m.steps)
	}
	// OnMouse comes from the last view drawn, so wait until one is drawn.
	select {
	case <-out.drawn:
	case <-timeout:
		fail("nothing was drawn")
	}
	// These are SGR mouse reports, which count from 1: a left press and
	// release at 0,0. The pipe blocks until the program reads them, and the
	// write fails once the pipe is closed.
	go func() { _, _ = feed.Write([]byte("\x1b[<0;1;1M\x1b[<0;1;1m")) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-timeout:
		fail("the click's command never ran")
	}
	_ = feed.Close()

	if len(m.steps) != 3 {
		t.Fatalf("steps %q, want the handler, Update, and View", m.steps)
	}
	loop := m.steps[0][len("handler "):]
	want := []string{"handler " + loop, "update " + loop, "view " + loop}
	if !slices.Equal(m.steps, want) {
		t.Fatalf("steps %q, want %q", m.steps, want)
	}
	if m.cmdOn == loop {
		t.Fatal("the handler's command ran on the event loop")
	}
}

// TestViewSameContentRoutesLatestFrame checks that a view routes events with
// the latest frame when that frame draws the same content. Bubble Tea keeps
// the view it painted when newer views have the same content. This holds
// even after a view with other content that was never painted.
func TestViewSameContentRoutesLatestFrame(t *testing.T) {
	t.Parallel()

	var l log
	r := New()
	shown := r.ViewSize(10, 1, Text("same").On(on.Click(l.add("old"))))
	r.ViewSize(10, 1, Text("other").On(on.Click(l.add("other"))))
	r.ViewSize(10, 1, Text("same").On(on.Click(l.add("new"))))
	shown.OnMouse(down(0, 0))
	shown.OnMouse(release(0, 0))
	expect(t, &l, "new")
}

// TestViewSameContentTooltip checks a node that is given a tooltip while the
// pointer is over it, and still draws the same. The next motion must arm the
// tooltip. An editor that shows the diagnostic under the pointer does this.
func TestViewSameContentTooltip(t *testing.T) {
	t.Parallel()

	over := false
	tree := func() Child {
		n := Text("alpha").On(on.Mouse(func(e on.Event) tea.Cmd {
			over = e.Inside
			return nil
		}))
		if over {
			n = n.Tooltip("tip a")
		}
		return Column(Text(" "), Row(Fixed(6, n), Fill(Text(" "))))
	}
	g := newTipRig(t, 30, 2, tree)
	// Every event goes to the first view, as it would in Bubble Tea until it
	// paints a newer one.
	shown := g.r.ViewSize(g.w, g.h, tree())
	for _, msg := range []tea.MouseMsg{move(1, 1), move(2, 1)} {
		shown.OnMouse(msg)
		g.send(msg)
	}
	g.wait(defaultTipDelay)
	g.want("tip a")
}

// swapModel has a click handler that replaces itself with one that quits.
// The view draws the same with either.
type swapModel struct {
	ui      *Root
	swapped bool
}

func (m *swapModel) Init() tea.Cmd { return nil }

func (m *swapModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, m.ui.Update(msg)
}

func (m *swapModel) View() tea.View {
	fn := func() tea.Cmd { m.swapped = true; return nil }
	if m.swapped {
		fn = func() tea.Cmd { return tea.Quit }
	}
	return m.ui.ViewSize(20, 2, Text("click").On(on.Click(fn)))
}

// TestBubbleTeaSameContent checks, in a running program, that a click is
// routed with the frame drawn after the previous click, even though that
// frame draws the same content.
func TestBubbleTeaSameContent(t *testing.T) {
	t.Parallel()

	in, feed := io.Pipe()
	out := &firstWrite{want: []byte("click"), drawn: make(chan struct{})}
	m := &swapModel{ui: New()}
	p := tea.NewProgram(m,
		tea.WithInput(in), tea.WithOutput(out), tea.WithWindowSize(20, 2),
		tea.WithoutSignalHandler(), tea.WithoutCatchPanics(),
	)
	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()
	defer func() { _ = feed.Close() }()

	timeout := time.After(5 * time.Second)
	select {
	case <-out.drawn:
	case <-timeout:
		p.Kill()
		<-done
		t.Fatal("nothing was drawn")
	}
	// Two clicks at 0,0. The first swaps the handler, and the second quits.
	go func() { _, _ = feed.Write([]byte("\x1b[<0;1;1M\x1b[<0;1;1m\x1b[<0;1;1M\x1b[<0;1;1m")) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-timeout:
		p.Kill()
		<-done
		t.Fatalf("the second click ran the first handler again (swapped %t)", m.swapped)
	}
}

// itemID is the parent ID of the sidebar's items. Item i is itemID.Sub(i).
const itemID ID = "item"

// app is a small program that uses every part of the package together. It
// has a collapsible sidebar of clickable, focusable items, and a modal help
// dialog. The dialog slides in over a dimmed backdrop, and closes on a click
// outside it.
type app struct {
	ui       *Root
	w, h     int
	selected int
	focus    Focus
	help     anim.Presence
}

func newApp() *app {
	m := &app{selected: -1, help: anim.NewPresence(anim.Duration(120 * time.Millisecond))}
	m.ui = New(WithFocus(&m.focus))
	return m
}

func (m *app) Init() tea.Cmd { return m.ui.Init() }

func (m *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "?":
			return m, tea.Batch(cmd, m.toggleHelp())
		}
	}
	return m, tea.Batch(cmd, m.help.Update(msg))
}

func (m *app) toggleHelp() tea.Cmd {
	if m.help.Shown() {
		m.focus.Pop()
	} else {
		m.focus.Push("help")
	}
	return m.help.Toggle()
}

func (m *app) View() tea.View {
	items := make([]Child, 0, 5)
	focus := "none"
	for i := range 4 {
		label := fmt.Sprintf(" item %02d", i)
		if m.focus.Is(itemID.Sub(i)) {
			label = ">" + label[1:]
			focus = strconv.Itoa(i)
		}
		items = append(items, Text(label).ID(itemID.Sub(i)).Focusable().
			On(on.Click(func() tea.Cmd { m.selected = i; return nil })))
	}
	items = append(items, Space())

	base := Column(
		Fill(Row(
			Fixed(14, Box(rounded, Column(items...))).ID("sidebar").Collapsible(1),
			Fill(Box(rounded, Text(fmt.Sprintf("selected: %d", m.selected)))).Min(24),
		)),
		Text("focus: "+focus),
	)

	var layers []LayerNode
	if m.help.Visible() {
		layers = append(layers, Layer(Box(rounded.Padding(0, 1), Text("Keyboard help\n\ntab  focus\n?    close"))).
			ID("help").
			Modal().
			On(on.ClickOutside(m.toggleHelp)).
			Backdrop(fx.Dim{Amount: 0.5}).
			Transition(m.help.Progress(), fx.Slide{From: fx.Bottom}, fx.Fade{}))
	}

	v := m.ui.ViewSize(m.w, m.h, Overlay(base, layers...))
	v.AltScreen = true
	return v
}

func TestApp(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newApp(), steep.WithWindowSize(50, 12), steep.WithTimeout(10*time.Second))
	h.Wait("item 03")

	// The sidebar's border takes the first row and column, so item 2 is at
	// 2,3.
	h.LeftClick(3, 3).Wait("selected: 2").Wait("focus: 2")

	h.Key("tab").Wait(">item 03")
	h.Key("tab").Wait(">item 00")

	// The dialog slides in from the bottom, and is beside item 02 only once
	// it is in place. Waiting for the screen to settle is not enough,
	// because on a busy machine that can stop on a frame of the slide.
	h.Key("?").Wait("│ item 02    ││ ╭───────────────╮").WaitSettle()
	h.AssertSnapshot()

	// Focus is confined to the dialog, which has nothing to focus. The
	// screen shows "focus: none" as soon as the dialog opens, so a wait for
	// that text would pass before the tab is handled. Settle first, then
	// check that the tab did not leave the dialog.
	h.Key("tab").WaitSettle().Assert("focus: none")

	// A click on the backdrop closes the dialog and gives focus back.
	h.LeftClick(1, 1).WaitNot("Keyboard help").Wait("focus: 0")

	// The harness has no pseudo-terminal through which to signal a resize,
	// so the resize is reported in band, as in steep's own resize tests.
	if _, err := h.Session().Write([]byte(ansi.SetModeInBandResize)); err != nil {
		t.Fatal(err)
	}
	h.Resize(30, 12).WaitNot("item 00").Wait("selected: 2")
	h.QuitProgram()
	h.WaitFinished()
}
