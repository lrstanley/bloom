// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// page is a screen with an accordion between a node "above" and a node "below" that
// take the focus. A Root routes its keys and the mouse.
type page struct {
	ui    *bloom.Root
	focus bloom.Focus
	a     *Accordion
	w     int
	sent  []ToggleMsg
	keys  []string // those the accordion left
}

func newPage(w int, motion anim.MotionLevel, a *Accordion) *page {
	p := &page{a: a, w: w}
	theme := style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(motion))
	p.ui = bloom.New(bloom.WithFocus(&p.focus), bloom.WithTheme(theme))
	p.share(a)
	p.draw()
	return p
}

// share gives the page's focus to a and the accordions that are bodies in it.
func (p *page) share(a *Accordion) {
	a.FocusFrom(&p.focus)
	for _, s := range a.Sections() {
		if in, ok := s.body.(*Accordion); ok {
			p.share(in)
		}
	}
}

func (p *page) draw() string {
	left := key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
		p.keys = append(p.keys, k.String())
		return nil, false
	})
	return screen(p.ui.Render(p.w, 20, bloom.Column(
		bloom.Text("above").ID("above").Focusable(),
		p.a,
		bloom.Text("below").ID("below").Focusable(),
	).Keys(left)))
}

// screen returns s without its styles or the spaces at the ends of its lines.
func screen(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// run runs cmd to its end, and keeps what the accordion sends.
func (p *page) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			p.run(c)
		}
	case ToggleMsg:
		p.sent = append(p.sent, msg)
	}
}

func (p *page) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		p.run(p.ui.Update(msg))
		p.draw()
	}
}

// click clicks the first s on the screen.
func (p *page) click(t *testing.T, s string) {
	t.Helper()
	for y, l := range strings.Split(p.draw(), "\n") {
		if before, _, ok := strings.Cut(l, s); ok {
			x := ansi.StringWidth(before)
			p.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
			return
		}
	}
	t.Fatalf("no %q on the screen:\n%s", s, p.draw())
}

func press(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

var (
	up, down    = press(tea.KeyUp), press(tea.KeyDown)
	left, right = press(tea.KeyLeft), press(tea.KeyRight)
	home, end   = press(tea.KeyHome), press(tea.KeyEnd)
	tab, enter  = press(tea.KeyTab), press(tea.KeyEnter)
	blank       = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
)

func want(t *testing.T, got, want string) {
	t.Helper()
	if want = strings.Trim(want, "\n"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// on fails the test unless the focus is on the node with id.
func (p *page) on(t *testing.T, id bloom.ID) {
	t.Helper()
	if got := p.focus.Current(); got != id {
		t.Fatalf("the focus is on %q, want %q", got, id)
	}
}

// text returns a section with the ID and the body of its title.
func text(title string) *Section {
	return NewSection(title).SetID(bloom.ID(title)).Body(bloom.Text("in " + title))
}

func TestToggle(t *testing.T) {
	t.Parallel()

	one, two := text("one"), text("two")
	p := newPage(12, anim.Off, New(one, two))
	want(t, p.draw(), `
above
 ▸ one
────────────
 ▸ two
below`)

	p.click(t, "two")
	p.on(t, "two")
	want(t, p.draw(), `
above
 ▸ one
────────────
 ▾ two
   in two
below`)
	p.click(t, "in two") // only the header closes it
	if !two.IsOpen() {
		t.Error("a click in the body closed the section")
	}
	p.focus.Set("one")
	p.send(enter)
	p.send(blank)
	p.send(right, right) // the second has nothing to do
	p.send(left, left)
	msg := func(s *Section, open bool) ToggleMsg { return ToggleMsg{ID: p.a.ID(), Section: s, Open: open} }
	if w := []ToggleMsg{msg(two, true), msg(one, true), msg(one, false), msg(one, true), msg(one, false)}; !slices.Equal(p.sent, w) {
		t.Errorf("sent %v, want %v", p.sent, w)
	}
	if !slices.Equal(p.keys, []string{"right", "left"}) {
		t.Errorf("left %q to the page", p.keys)
	}

	// What the program does isn't told.
	p.sent = nil
	p.run(p.a.OpenAll())
	if !one.IsOpen() || !two.IsOpen() {
		t.Error("OpenAll left a section closed")
	}
	p.run(p.a.CloseAll())
	p.run(one.Open())
	p.run(one.Close())
	if one.IsOpen() || two.IsOpen() || len(p.sent) > 0 {
		t.Errorf("open are %t and %t, sent %v", one.IsOpen(), two.IsOpen(), p.sent)
	}
	two.Disabled(true, "")
	p.run(p.a.OpenAll())
	if !one.IsOpen() || two.IsOpen() {
		t.Errorf("OpenAll with the second disabled: open are %t and %t", one.IsOpen(), two.IsOpen())
	}
	two.Opened(true).Disabled(true, "")
	p.run(p.a.CloseAll())
	if one.IsOpen() || !two.IsOpen() {
		t.Errorf("CloseAll with the second disabled: open are %t and %t", one.IsOpen(), two.IsOpen())
	}
	told := 0
	p.a.OnToggle(func(ToggleMsg) tea.Cmd { told++; return nil })
	p.run(one.Toggle())
	if told != 1 || len(p.sent) > 0 {
		t.Errorf("OnToggle ran %d times, and %v was sent", told, p.sent)
	}
}

func TestSingle(t *testing.T) {
	t.Parallel()

	one, two, three := text("one"), text("two").Opened(true), text("three").Opened(true)
	open := func() string {
		var titles []string
		for _, s := range []*Section{one, two, three} {
			if s.IsOpen() {
				titles = append(titles, s.title)
			}
		}
		return strings.Join(titles, " ")
	}
	p := newPage(12, anim.Off, New(one, two, three).Single(true))
	for _, tt := range []struct {
		do   func()
		want string
	}{
		{func() {}, "two"},
		{func() { p.click(t, "one") }, "one"},
		{func() { p.run(three.Open()) }, "three"},
		{func() { two.Opened(true) }, "two"},
		{func() { p.run(p.a.OpenAll()) }, "two"},
		{func() { p.click(t, "two") }, ""},
	} {
		tt.do()
		if open() != tt.want {
			t.Errorf("open are %q, want %q", open(), tt.want)
		}
	}
	if len(p.sent) != 2 {
		t.Errorf("sent %v, want one for each click", p.sent)
	}
}

func TestMove(t *testing.T) {
	t.Parallel()

	field := bloom.Text("field").ID("field").Focusable()
	one, off, two := text("one").Body(field).Opened(true), text("off").Disabled(true, "needs admin"), text("two")
	p := newPage(12, anim.Off, New(one, off, two))
	p.focus.Set("above")
	p.send(tab)
	p.on(t, "one")
	p.send(tab)
	p.on(t, "field")
	p.send(tab) // past the disabled one
	p.on(t, "two")
	p.keys = nil

	p.send(up)
	p.on(t, "one")
	p.send(up) // left to the page
	p.on(t, "one")
	p.send(end)
	p.on(t, "two")
	p.send(down)
	p.on(t, "two")
	p.send(home)
	p.on(t, "one")
	if !slices.Equal(p.keys, []string{"up", "down"}) {
		t.Errorf("left %q to the page", p.keys)
	}

	// From inside a body, to the headers around it.
	p.focus.Set("field")
	p.send(down)
	p.on(t, "two")
	p.focus.Set("field")
	p.send(left) // the field's to use
	p.on(t, "field")
	p.send(up)
	p.on(t, "one")

	// The keys work only while the focus is in the accordion.
	p.focus.Set("below")
	p.send(up, enter)
	p.on(t, "below")
	if len(p.sent) > 0 {
		t.Errorf("sent %v from outside", p.sent)
	}
}

func TestDisabled(t *testing.T) {
	t.Parallel()

	off := text("off").Disabled(true, "needs admin")
	p := newPage(12, anim.Off, New(off))
	p.click(t, "off")
	p.run(off.Toggle())
	p.run(p.a.Focus())
	if off.IsOpen() || p.a.Focused() || len(p.sent) > 0 {
		t.Errorf("open is %t, focused is %t, sent %v", off.IsOpen(), p.a.Focused(), p.sent)
	}
	p.run(off.Open())
	if !off.IsOpen() {
		t.Error("the program couldn't open it")
	}
}

// The header takes the focus from what goes out of sight in its body.
func TestCloseAroundFocus(t *testing.T) {
	t.Parallel()

	field := bloom.Text("field").ID("field").Focusable()
	one, two := text("one").Body(field).Opened(true), text("two")
	p := newPage(12, anim.Off, New(one, two).Single(true))
	for name, hide := range map[string]func() tea.Cmd{"close": one.Close, "single": two.Open, "all": p.a.CloseAll} {
		p.run(one.Open())
		p.draw()
		p.focus.Set("field")
		p.draw()
		p.run(hide())
		if got := p.focus.Current(); got != "one" {
			t.Errorf("%s: the focus is on %q", name, got)
		}
	}

	p.run(one.Open())
	p.draw()
	p.focus.Set("field")
	p.draw()
	p.run(one.Disabled(true, "").Close())
	p.on(t, "")

	// The focus elsewhere stays.
	p.focus.Set("below")
	p.run(two.Close())
	p.on(t, "below")

	// Two are open, and only the first can stay so.
	two.Body(field).Opened(true)
	one.Disabled(false, "").Body(nil)
	p.a.Single(false)
	p.run(one.Open())
	p.draw()
	p.focus.Set("field")
	p.draw()
	p.a.Single(true)
	p.on(t, "two")
}

// The tab key goes from each header into its body, and then to the next header.
func TestTabOrder(t *testing.T) {
	t.Parallel()

	for _, look := range Looks() {
		one := text("one").Body(bloom.Text("a").ID("a").Focusable()).Opened(true)
		two := text("two").Body(bloom.Text("b").ID("b").Focusable()).Opened(true)
		p := newPage(20, anim.Off, New(one, two, text("three")).Look(look))
		p.focus.Set("above")
		for _, id := range []bloom.ID{"one", "a", "two", "b", "three", "below"} {
			p.send(press(tea.KeyTab))
			if got := p.focus.Current(); got != id {
				t.Errorf("%s: the focus is on %q, want %q", look, got, id)
			}
		}
	}
}

// The arrows go through an accordion in another one as through a tree.
func TestNested(t *testing.T) {
	t.Parallel()

	deep := New(text("deep")).Look(Nested)
	in := New(text("a"), text("b").Body(deep).Opened(true)).Look(Nested)
	p := newPage(20, anim.Off, New(text("one").Body(in).Opened(true), text("two")))
	want(t, p.draw(), `
above
 ▾ one
   │ ▸ a
   │ ▾ b
   │   │ ▸ deep
────────────────────
 ▸ two
below`)

	p.focus.Set("one")
	for _, id := range []bloom.ID{"a", "b", "deep", "two", "two"} {
		p.send(down)
		p.on(t, id)
	}
	for _, id := range []bloom.ID{"deep", "b", "a", "one", "one"} {
		p.send(up)
		p.on(t, id)
	}
	p.send(end)
	p.on(t, "two")
	p.send(home, right)
	p.on(t, "a")
	p.send(down, right)
	p.on(t, "deep")

	// Left closes a section, and goes out of one that's closed.
	p.send(left)
	p.on(t, "b")
	p.send(left, left)
	p.on(t, "one")
	p.send(left)
	want(t, p.draw(), "above\n ▸ one\n────────────────────\n ▸ two\nbelow")
	p.send(down)
	p.on(t, "two")

	// Without the focus shared, the arrows pass it by.
	p.run(p.a.OpenAll())
	in.FocusFrom(nil)
	p.focus.Set("one")
	p.send(down)
	p.on(t, "two")
}

// A click on something at the end of the header that takes clicks is its own.
func TestEnd(t *testing.T) {
	t.Parallel()

	pressed := 0
	edit := control.NewButton("edit").SetID("edit").Variant(style.Ghost).OnPress(func() tea.Cmd { pressed++; return nil })
	one := text("one").Badge("3", style.Info).End(edit)
	for _, look := range []Look{Ruled, Titled} {
		p := newPage(24, anim.Off, New(one, text("two")).Look(look))
		edit.FocusFrom(&p.focus)
		p.draw()
		pressed = 0
		p.click(t, "edit")
		p.on(t, "edit")
		p.send(enter)
		if pressed != 2 || one.IsOpen() {
			t.Errorf("%s: the button was pressed %d times, open is %t", look, pressed, one.IsOpen())
		}
		p.send(down)
		p.on(t, "two")
		p.focus.Set("one")
		p.draw()
		p.send(tab)
		p.on(t, "edit")
		p.click(t, "3") // the badge is only part of the header
		if !one.IsOpen() {
			t.Errorf("%s: a click on the badge did nothing", look)
		}
		one.Opened(false)
	}
}

// In a narrow header the title is cut first, to no less than a few cells, and then the
// end goes, from the last on.
func TestNarrow(t *testing.T) {
	t.Parallel()

	a := New(NewSection("Environment").Badge("4 vars", style.Info).End(control.NewButton("edit").Variant(style.Ghost)))
	for w, lines := range map[int][2]string{
		40: {" ▾ Environment          [4 vars]  edit", "╭─ ▾ Environment ──── [4 vars]  edit  ─╮"},
		28: {" ▾ Environ… [4 vars]  edit", "╭─ ▾ Environme…  [4 vars] ─╮"},
		21: {" ▾ Environ… [4 vars]", "╭─ ▾ Environment ───╮"},
		20: {" ▾ Environment", "╭─ ▾ Environment ──╮"},
		9:  {" ▾ Envi…", "╭─ ▾ … ─╮"},
		1:  {"", "╭"},
	} {
		a.Sections()[0].Opened(true)
		for i, look := range []Look{Ruled, Titled} {
			got, _, _ := strings.Cut(screen(bloom.New().Render(w, 3, a.Look(look))), "\n")
			if got != lines[i] {
				t.Errorf("%s in %d: %q, want %q", look, w, got, lines[i])
			}
		}
	}
}

// A box whose sides are only implied by its border keeps them.
func TestImpliedSides(t *testing.T) {
	t.Parallel()

	a := New(text("one").Opened(true)).StylesFunc(func(sc style.Scope) Styles {
		st := StylesFor(sc, Titled, style.Primary)
		st.Box = lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder())
		return st
	})
	for _, b := range []Boxes{Joined, Stacked, Split} {
		want(t, screen(bloom.New().Render(12, 3, a.Boxes(b))), "╭─ ▾ one ──╮\n│ in one   │\n╰──────────╯")
	}
}

func TestSections(t *testing.T) {
	t.Parallel()

	one, two := text("one").Opened(true), text("two")
	a := New(one, two)
	a.SetSections(two, one)
	want(t, screen(bloom.New().Render(12, 9, a)), " ▸ two\n────────────\n ▾ one\n   in one")
	if got := a.Sections(); !slices.Equal(got, []*Section{two, one}) {
		t.Errorf("sections are %v", got)
	}
	a.SetSections(two)
	if cmd := one.Close(); cmd != nil || one.IsOpen() {
		t.Error("a section on its own didn't close at once")
	}
	if got := screen(bloom.New().Render(12, 3, New())); got != "" {
		t.Errorf("an empty accordion drew %q", got)
	}
}

// Without the model's focus, the accordion keeps its own, and HandleKey gives it keys.
func TestOwnFocus(t *testing.T) {
	t.Parallel()

	one, two := text("one"), text("two")
	a := New(text("off").Disabled(true, ""), one, two)
	if _, used := a.HandleKey(enter); used {
		t.Error("used a key without the focus")
	}
	a.Focus()
	for _, k := range []tea.KeyPressMsg{enter, down, enter} {
		if _, used := a.HandleKey(k); !used {
			t.Errorf("%s wasn't used", k)
		}
	}
	if _, used := a.HandleKey(down); used {
		t.Error("used down on the last header")
	}
	if !one.IsOpen() || !two.IsOpen() || !a.Focused() {
		t.Errorf("open are %t and %t, focused is %t", one.IsOpen(), two.IsOpen(), a.Focused())
	}

	// With a Root, it has its keys while it's focused.
	ui := bloom.New()
	ui.Render(12, 9, a)
	ui.Update(enter)
	if two.IsOpen() {
		t.Error("the root didn't give it its keys")
	}
	a.Blur()
	ui.Render(12, 9, a)
	ui.Update(enter)
	if two.IsOpen() || a.Focused() {
		t.Error("it had keys after Blur")
	}
}

func TestHandleKeyInBody(t *testing.T) {
	t.Parallel()

	p := newPage(12, anim.Off, New(text("one").Body(bloom.Text("field").ID("field").Focusable()).Opened(true), text("two")))
	p.focus.Set("field")
	p.draw()
	if _, used := p.a.HandleKey(down); !used {
		t.Error("down wasn't used")
	}
	p.on(t, "two")
	p.focus.Set("below")
	p.draw()
	if _, used := p.a.HandleKey(down); used {
		t.Error("used a key from outside")
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	one := text("one")
	km, err := key.NewMap(map[string][]string{"accordion.toggle": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	a := New(one).Rebind(km)
	a.Focus()
	a.HandleKey(enter)
	if one.IsOpen() {
		t.Error("enter still works")
	}
	a.HandleKey(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !one.IsOpen() {
		t.Error("x does nothing")
	}
}

// A section unfolds from its top as it opens, and what's below moves down with it.
func TestUnfold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1000, 0)
	one := NewSection("one").Body(bloom.Text("1\n2\n3\n4"))
	a := New(one, text("two")).Look(Flush)
	a.now = func() time.Time { return now }
	p := newPage(12, anim.Full, a)
	rows := func() int { return strings.Count(p.draw(), "\n") - 3 }
	total := a.styles.Get().Motion.Duration

	if one.Open() == nil {
		t.Fatal("no command to draw the frames")
	}
	if rows() != 0 {
		t.Errorf("%d rows show at the start", rows())
	}
	now = now.Add(total / 2)
	half := rows()
	if half <= 0 || half >= 4 || !strings.Contains(p.draw(), "1") {
		t.Errorf("%d rows show halfway:\n%s", half, p.draw())
	}
	// It folds from where it is.
	one.Close()
	if rows() != half {
		t.Errorf("%d rows show as it turns around, want %d", rows(), half)
	}
	now = now.Add(total)
	if rows() != 0 {
		t.Errorf("%d rows show once closed", rows())
	}
	one.Open()
	now = now.Add(total)
	if rows() != 4 {
		t.Errorf("%d rows show once open", rows())
	}

	// With reduced motion it only fades, in all of its room.
	now = now.Add(time.Hour)
	reduced := New(NewSection("one").Body(bloom.Text("1\n2\n3\n4")), text("two")).Look(Flush)
	reduced.now = a.now
	p = newPage(12, anim.Reduced, reduced)
	reduced.Sections()[0].Open()
	now = now.Add(time.Millisecond)
	if rows() != 4 {
		t.Errorf("%d rows show with reduced motion", rows())
	}
}

// A closed section isn't laid out.
func TestClosedBody(t *testing.T) {
	t.Parallel()

	n := 0
	body := bloom.LayoutFunc(func(bloom.Context) bloom.Child { n++; return bloom.Text("x") })
	one := NewSection("one").Body(body)
	ui := bloom.New()
	ui.Render(12, 3, New(one))
	if n != 0 {
		t.Error("a closed body was laid out")
	}
	one.Opened(true)
	ui.Render(12, 3, New(one))
	if n == 0 {
		t.Error("an open body wasn't laid out")
	}
}

// A box without a top has no line for the headers, and other borders keep their joins.
func TestStyles(t *testing.T) {
	t.Parallel()

	a := New(text("one"), text("two").Opened(true)).StylesFunc(func(sc style.Scope) Styles {
		st := StylesFor(sc, Titled, style.Primary)
		st.Box = st.Box.BorderStyle(lipgloss.DoubleBorder())
		st.Opened, st.Closed = "-", "+"
		return st
	})
	want(t, screen(bloom.New().Render(14, 9, a)), `
╔═ + one ════╗
╠═ - two ════╣
║ in two     ║
╚════════════╝`)

	st := StylesFor(style.Default().Scope, Titled, style.Primary)
	st.Box = lipgloss.NewStyle()
	st.Opened, st.Closed = "", ""
	want(t, screen(bloom.New().Render(14, 9, a.Styles(st))), " one\n two\n in two")
}

func TestLookString(t *testing.T) {
	t.Parallel()

	var got []string
	for _, l := range append(Looks(), 9) {
		got = append(got, l.String())
	}
	if s := strings.Join(got, " "); s != "ruled boxed titled divided flush nested look(9)" {
		t.Error(s)
	}
	if s := fmt.Sprint(Joined, Stacked, Split, Boxes(9)); s != "joined stacked split boxes(9)" {
		t.Error(s)
	}
}
