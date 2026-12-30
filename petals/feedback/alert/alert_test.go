// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// page is a screen of alerts in a column with a gap, between a node "above" and
// a node "below" that take the focus. A Root routes its keys and the mouse.
type page struct {
	ui     *bloom.Root
	focus  bloom.Focus
	alerts []*Alert
	w      int
	sent   []tea.Msg
}

func newPage(w int, motion anim.MotionLevel, as ...*Alert) *page {
	p := &page{alerts: as, w: w}
	theme := style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(motion))
	p.ui = bloom.New(bloom.WithFocus(&p.focus), bloom.WithTheme(theme))
	for _, a := range as {
		a.FocusFrom(&p.focus)
	}
	p.draw()
	return p
}

func (p *page) draw() string {
	rows := []bloom.Child{bloom.Text("above").ID("above").Focusable()}
	for _, a := range p.alerts {
		rows = append(rows, a.Slot())
	}
	rows = append(rows, bloom.Text("below").ID("below").Focusable())
	lines := strings.Split(ansi.Strip(p.ui.Render(p.w, 16, bloom.Column(rows...).Gap(1))), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// run runs cmd to its end, and keeps what the alerts send.
func (p *page) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			p.run(c)
		}
	case ActionMsg, DismissMsg:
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

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var (
	tab   = tea.KeyPressMsg{Code: tea.KeyTab}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
)

func want(t *testing.T, got, want string) {
	t.Helper()
	if want = strings.Trim(want, "\n"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestActions(t *testing.T) {
	t.Parallel()

	a := New("Token expires").Action("Rotate", key.New("t.rotate", "rotate", "r"), nil)
	ran := 0
	a.Action("Later", key.Binding{}, func() tea.Cmd { ran++; return a.Hide() })
	p := newPage(40, anim.Off, a)

	// The key works wherever the focus is.
	p.focus.Set("above")
	p.send(letter('r'))
	p.click(t, "Rotate")
	if m := (ActionMsg{ID: a.ID(), Action: "Rotate"}); !slices.Equal(p.sent, []tea.Msg{m, m}) {
		t.Errorf("sent %v, want %v twice", p.sent, m)
	}
	if !a.Visible() {
		t.Error("an action hid the alert")
	}
	p.click(t, "Later")
	if ran != 1 || a.Visible() {
		t.Errorf("Later ran %d times, visible is %t", ran, a.Visible())
	}

	// The keys of a hidden alert do nothing.
	p.sent = nil
	p.send(letter('r'))
	if cmd, used := a.HandleKey(letter('r')); used || cmd != nil || len(p.sent) > 0 {
		t.Errorf("a hidden alert used its key, and sent %v", p.sent)
	}
	a.Focus()
	if a.Focused() {
		t.Error("a hidden alert took the focus")
	}
}

func TestDismiss(t *testing.T) {
	t.Parallel()

	first, second := New("one").Dismissible(true), New("two").Dismissible(true)
	p := newPage(20, anim.Off, first, second)
	want(t, p.draw(), `
above

▌ i one           ×

▌ i two           ×

below`)

	p.click(t, "×")
	want(t, p.draw(), `
above

▌ i two           ×

below`)
	if m := (DismissMsg{ID: first.ID()}); !slices.Equal(p.sent, []tea.Msg{m}) {
		t.Errorf("sent %v, want %v", p.sent, m)
	}

	told := 0
	second.OnDismiss(func() tea.Cmd { told++; return nil })
	p.run(second.Dismiss())
	p.run(second.Dismiss())
	if told != 1 || len(p.sent) != 1 {
		t.Errorf("OnDismiss ran %d times, and %d messages were sent, want 1 of each", told, len(p.sent))
	}
	p.run(second.Show())
	p.run(second.Hide())
	if told != 1 {
		t.Error("Hide told the program that the alert was dismissed")
	}
	want(t, p.draw(), "above\n\nbelow")
}

// With 16 colors, a banner is in reverse video, and its × shows that the pointer
// is on it only by not being reversed.
func TestBannerCloseHover(t *testing.T) {
	t.Parallel()

	p := newPage(20, anim.Off, New("one").Look(Banner).Dismissible(true))
	render := func() string { return p.ui.Render(p.w, 5, p.alerts[0]) }
	idle := render()
	x := strings.Index(ansi.Strip(idle), "×")
	p.ui.Update(tea.MouseMotionMsg{X: x})
	if hover := render(); hover == idle || !strings.Contains(hover, "\x1b[27") {
		t.Errorf("the × looks the same under the pointer: %q", hover)
	}
}

// The key that dismisses works only while the alert has the focus, and leaves
// the focus on what comes next.
func TestDismissKey(t *testing.T) {
	t.Parallel()

	a, plain := New("one").Dismissible(true).Action("Go", key.Binding{}, nil), New("two").Action("Go", key.Binding{}, nil)
	p := newPage(20, anim.Off, a, plain)
	p.focus.Set("above")
	p.send(letter('x'))
	if !a.Visible() {
		t.Fatal("dismissed without the focus")
	}
	p.send(tab)
	if !a.Focused() {
		t.Fatalf("tab went to %q", p.focus.Current())
	}
	p.send(letter('x'))
	if a.Visible() || !plain.Focused() {
		t.Fatalf("visible is %t, and the focus is on %q", a.Visible(), p.focus.Current())
	}
	p.send(letter('x'))
	if !plain.Visible() {
		t.Error("dismissed an alert that isn't dismissible")
	}
	p.run(plain.Hide())
	if got := p.focus.Current(); got != "below" {
		t.Errorf("the focus is on %q, want below", got)
	}

	// The × is a button.
	p.run(a.Show())
	p.draw()
	p.focus.Set("above")
	p.send(tab, tab, enter)
	if a.Visible() {
		t.Error("enter on the × didn't dismiss the alert")
	}
}

// In a banner that wraps, the × comes before the buttons.
func TestHideMovesFocus(t *testing.T) {
	t.Parallel()

	for _, w := range []int{58, 30} {
		for steps := 1; steps <= 2; steps++ {
			a := New("Maintenance tonight").Text("writes are paused").Look(Banner).
				Action("Details", key.Binding{}, nil).Dismissible(true)
			p := newPage(w, anim.Off, a)
			p.focus.Set("above")
			for range steps {
				p.send(tab)
			}
			p.send(letter('x'))
			if got := p.focus.Current(); a.Visible() || got != "below" {
				t.Errorf("%d cells, button %d: visible is %t, and the focus is on %q", w, steps, a.Visible(), got)
			}
		}
	}
}

// The program's styles are made once for each layout, not for each button.
func TestStylesFunc(t *testing.T) {
	t.Parallel()

	calls := 0
	a := New("one").Action("Go", key.Binding{}, nil).Action("Stop", key.Binding{}, nil).Dismissible(true).
		StylesFunc(func(sc style.Scope) Styles {
			calls++
			return StylesFor(sc, Soft, Compact, style.Info)
		})
	bloom.New().Render(40, 3, a)
	if calls != 1 {
		t.Errorf("made the styles %d times", calls)
	}
}

func TestOwnFocus(t *testing.T) {
	t.Parallel()

	a := New("one").Dismissible(true)
	if _, used := a.HandleKey(letter('x')); used {
		t.Error("used a key without the focus")
	}
	a.Focus()
	if !a.Focused() {
		t.Fatal("not focused")
	}
	if _, used := a.HandleKey(letter('x')); !used || a.Visible() || a.Focused() {
		t.Errorf("used %t, visible %t, focused %t", used, a.Visible(), a.Focused())
	}
}

var goKey = key.Register(key.New("t.go", "go", "o"))

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"alert.dismiss": {"d"}, "t.go": {"g"}})
	if err != nil {
		t.Fatal(err)
	}
	a := New("one").Dismissible(true).Rebind(km)
	a.Action("Go", goKey, nil) // also one added later
	p := newPage(30, anim.Off, a)
	if got := p.draw(); !strings.Contains(got, "Go g") {
		t.Errorf("the button doesn't show the new key:\n%s", got)
	}
	a.Focus()
	p.draw()
	p.send(letter('x'))
	if !a.Visible() {
		t.Error("the old key still works")
	}
	p.send(letter('g'), letter('d'))
	if a.Visible() || len(p.sent) != 2 {
		t.Errorf("visible is %t, and sent %v", a.Visible(), p.sent)
	}
}

// The alert unfolds from its top as it's shown, and what's under it moves
// along. While it folds, it takes no input.
func TestMotion(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_700_000_000, 0)
	a := New("one").Text("a\nb\nc").Dismissible(true).Hidden(true)
	a.now = func() time.Time { return now }
	p := newPage(20, anim.Full, a)
	rows := func() int { return strings.Count(p.draw(), "\n") }

	none := rows()
	p.run(a.Show())
	var seen []int
	for range 7 {
		seen = append(seen, rows()-none)
		now = now.Add(20 * time.Millisecond)
	}
	// With the gap, it's five rows.
	if last := seen[len(seen)-1]; last != 5 || !slices.IsSorted(seen) || len(slices.Compact(slices.Clone(seen))) < 4 {
		t.Errorf("unfolded through %v rows", seen)
	}

	p.run(a.Hide())
	now = now.Add(40 * time.Millisecond)
	if got := rows() - none; got < 2 || got > 5 {
		t.Errorf("%d rows as it folds", got)
	}
	// Shown again halfway, it turns back.
	p.run(a.Show())
	now = now.Add(time.Second)
	if got := rows() - none; got != 5 {
		t.Errorf("%d rows, want 5", got)
	}
	p.run(a.Hide())
	now = now.Add(time.Second)
	if got := rows(); got != none {
		t.Errorf("%d rows once hidden, want %d", got, none)
	}
}

// With motion reduced, the alert only fades, so nothing moves while it does.
func TestReducedMotion(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_700_000_000, 0)
	a := New("one").Text("a\nb\nc")
	a.now = func() time.Time { return now }
	p := newPage(20, anim.Reduced, a)
	full := p.draw()
	p.run(a.Hide())
	now = now.Add(20 * time.Millisecond)
	if got := p.draw(); strings.Count(got, "\n") != strings.Count(full, "\n") {
		t.Errorf("moved while fading:\n%s", got)
	}
	now = now.Add(time.Second)
	want(t, p.draw(), "above\n\nbelow")
}

func TestLineCuts(t *testing.T) {
	t.Parallel()

	for w, line := range map[int]string{
		60: "✗ Build failed · 2 errors in main.go · view log ×",
		40: "✗ Build failed · 2 errors… · view log ×",
		30: "✗ Build failed · view log ×",
		24: "✗ Build f… · view log ×",
	} {
		a := New("Build failed").Text("2 errors in main.go").Tone(style.Danger).Look(Line).
			Action("view log", key.Binding{}, nil).Dismissible(true)
		if got := strings.Split(newPage(w, anim.Off, a).draw(), "\n")[2]; got != line {
			t.Errorf("%d cells: got %q, want %q", w, got, line)
		}
	}
}

func TestBannerWraps(t *testing.T) {
	t.Parallel()

	a := New("Maintenance tonight").Text("writes are paused").Look(Banner).
		Action("Details", key.Binding{}, nil).Dismissible(true)
	want(t, newPage(58, anim.Off, a).draw(), `
above

 i Maintenance tonight · writes are paused     Details  ×

below`)
	want(t, newPage(30, anim.Off, a).draw(), `
above

 i Maintenance tonight ·    ×
   writes are paused
    Details

below`)
}

func TestTitled(t *testing.T) {
	t.Parallel()

	a := New("Deploy failed").Text("Check the registry.").Tone(style.Danger).Look(Titled).
		Action("Retry", key.Binding{}, nil).Dismissible(true)
	want(t, newPage(30, anim.Off, a).draw(), `
above

╭─ ✗ Deploy failed ────── × ─╮
│ Check the registry.        │
│  Retry                     │
╰────────────────────────────╯

below`)
	// The title is cut, and the × stays.
	p := newPage(18, anim.Off, a)
	want(t, p.draw(), `
above

╭─ ✗ Deplo… ─ × ─╮
│ Check the      │
│ registry.      │
│  Retry         │
╰────────────────╯

below`)
	p.click(t, "×")
	want(t, p.draw(), "above\n\nbelow")

	// With nothing under the title, or no title, it's in the box.
	for _, a := range []*Alert{New("only this"), New("").Text("only this")} {
		want(t, newPage(17, anim.Off, a.Look(Titled)).draw(), `
above

╭───────────────╮
│ i only this   │
╰───────────────╯

below`)
	}
}

func TestComfortable(t *testing.T) {
	t.Parallel()

	a := New("Deploy failed").Text("Check the registry.").Tone(style.Danger).Look(Bordered).
		Density(Comfortable).Action("Retry", key.Binding{}, nil).Dismissible(true)
	want(t, newPage(30, anim.Off, a).draw(), `
above

╭────────────────────────────╮
│                            │
│  ✗ Deploy failed        ×  │
│    Check the registry.     │
│                            │
│     Retry                  │
│                            │
╰────────────────────────────╯

below`)
	// Only the padding is above the buttons if there's nothing else in the box.
	want(t, newPage(30, anim.Off, a.Look(Titled).Text("")).draw(), `
above

╭─ ✗ Deploy failed ────── × ─╮
│                            │
│   Retry                    │
│                            │
╰────────────────────────────╯

below`)
	// These have no density.
	for _, look := range []Look{Banner, Line} {
		a.Look(look)
		if got, want := newPage(30, anim.Off, a).draw(), newPage(30, anim.Off, a.Density(Compact)).draw(); got != want {
			t.Errorf("comfortable %s:\n%s\nwant:\n%s", look, got, want)
		}
		a.Density(Comfortable)
	}
}

func TestContent(t *testing.T) {
	t.Parallel()

	bare := StylesFor(style.Default().Scope, Bordered, Compact, style.Info)
	bare.Glyph = ""
	p := newPage(24, anim.Off,
		New("icon").Glyph("★").Text("under it"),
		New("no glyph").Styles(bare),
		New("wraps when it is too long"),
	)
	want(t, p.draw(), `
above

▌ ★ icon
▌   under it

╭──────────────────────╮
│ no glyph             │
╰──────────────────────╯

▌ i wraps when it is
▌   too long

below`)
}

func TestLoading(t *testing.T) {
	t.Parallel()

	a := New("one").Action("Retry", key.Binding{}, nil)
	msg := a.Buttons()[0].SetLoading(true)()
	if cmd, used := a.Update(msg); !used || cmd == nil {
		t.Error("the spinner doesn't go on")
	}
	if _, used := a.Update(tea.BlurMsg{}); used {
		t.Error("used a message that isn't its own")
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()

	var got []string
	for _, l := range append(Looks(), Line+1) {
		got = append(got, l.String())
	}
	if want := []string{"soft", "filled", "bar", "bordered", "titled", "banner", "line", "look(7)"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	got = []string{Compact.String(), Comfortable.String(), (Comfortable + 1).String()}
	if want := []string{"compact", "comfortable", "density(2)"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
