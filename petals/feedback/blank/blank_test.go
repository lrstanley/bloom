// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// page is a screen with a slate, over a node "below" that takes the focus. A
// Root routes its keys and the mouse.
type page struct {
	ui    *bloom.Root
	focus bloom.Focus
	slate *Slate
	w, h  int
	sent  []tea.Msg
	asked int // how often the page's own ? was pressed
}

func newPage(w, h int, s *Slate) *page {
	p := &page{slate: s, w: w, h: h}
	p.ui = bloom.New(bloom.WithFocus(&p.focus))
	s.FocusFrom(&p.focus)
	p.draw()
	return p
}

func (p *page) draw() string { return plain(p.render()) }

func (p *page) render() string {
	help := key.Do(key.New("t.help", "help", "?"), func() tea.Cmd { p.asked++; return nil })
	return p.ui.Render(p.w, p.h+1, bloom.Column(
		bloom.Fill(p.slate),
		bloom.Fixed(1, bloom.Text("below").ID("below").Focusable()),
	).Keys(help))
}

// plain returns a frame without styles, or spaces at the ends of its lines.
func plain(frame string) string {
	lines := strings.Split(ansi.Strip(frame), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// run runs cmd to its end, and keeps what the slate sends.
func (p *page) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			p.run(c)
		}
	case ActionMsg:
		p.sent = append(p.sent, msg)
	}
}

func (p *page) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		p.run(p.ui.Update(msg))
		p.draw()
	}
}

// at returns where the first s is on the screen.
func (p *page) at(t *testing.T, s string) (x, y int) {
	t.Helper()
	for y, l := range strings.Split(ansi.Strip(p.render()), "\n") {
		if before, _, ok := strings.Cut(l, s); ok {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("no %q on the screen:\n%s", s, p.draw())
	return 0, 0
}

func press(r rune) tea.KeyPressMsg {
	if r < ' ' || r > unicode.MaxASCII {
		return tea.KeyPressMsg{Code: r}
	}
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

var retryKey = key.Register(key.New("t.retry", "retry", "r"))

func TestActions(t *testing.T) {
	t.Parallel()

	ran := 0
	s := New(Failed, "Couldn't load").Action("Retry", retryKey, nil).
		Action("Back", key.Binding{}, func() tea.Cmd { ran++; return nil })
	p := newPage(40, 9, s)

	// The key works wherever the focus is.
	p.focus.Set("below")
	p.send(press('r'))
	if want := (ActionMsg{ID: s.ID(), Action: "Retry"}); !slices.Equal(p.sent, []tea.Msg{want}) {
		t.Errorf("sent %v, want %v", p.sent, want)
	}

	// Tab goes to each button, and then past the slate.
	p.send(press(tea.KeyTab), press(tea.KeyTab), press(tea.KeyEnter))
	if ran != 1 || !s.Focused() {
		t.Errorf("Back ran %d times, focused is %t", ran, s.Focused())
	}
	p.send(press(tea.KeyTab))
	if s.Focused() {
		t.Error("tab didn't leave the slate")
	}
}

func TestDetailsToggle(t *testing.T) {
	t.Parallel()

	s := New(Failed, "Couldn't load").Details("the whole story")
	p := newPage(40, 16, s)
	shows := func() bool { return strings.Contains(p.draw(), "the whole story") }
	if shows() {
		t.Error("the details show before they're asked for")
	}
	p.send(press('d'))
	if !shows() || !s.IsOpen() {
		t.Errorf("d didn't show the details:\n%s", p.draw())
	}
	x, y := p.at(t, "Details")
	p.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	if shows() {
		t.Error("a click on the button didn't hide the details")
	}

	// Without details there's no button, and nothing to open.
	s.Details("")
	p.send(press('d'))
	if s.IsOpen() || strings.Contains(p.draw(), "Details") {
		t.Errorf("there are still details:\n%s", p.draw())
	}
}

// A denial is explained with ?, which goes before the page's own.
func TestExplain(t *testing.T) {
	t.Parallel()

	s := New(Denied, "Admins only").Details("needs runs:read")
	p := newPage(40, 16, s)
	p.focus.Set("below")
	p.send(press('?'))
	if !s.IsOpen() || p.asked != 0 {
		t.Errorf("open is %t, and the page got %d", s.IsOpen(), p.asked)
	}
	p.send(press('d'))
	if !s.IsOpen() {
		t.Error("d is for the other kinds")
	}
	s.Kind(Failed)
	p.draw()
	p.send(press('?'), press('d'))
	if s.IsOpen() || p.asked != 1 {
		t.Errorf("another kind: open is %t, and the page got %d", s.IsOpen(), p.asked)
	}
}

func TestDetailsScroll(t *testing.T) {
	t.Parallel()

	var lines []string
	for i := range 30 {
		lines = append(lines, fmt.Sprintf("line %02d.", i))
	}
	s := New(Failed, "Couldn't load").Details(strings.Join(lines, "\n")).SetOpen(true)
	p := newPage(40, 12, s)
	top := func() string {
		_, after, _ := strings.Cut(p.draw(), "line ")
		return after[:2]
	}
	for _, tt := range []struct {
		name string
		msg  tea.Msg
		want string
	}{
		{"at first", nil, "00"},
		{"down", press(tea.KeyDown), "01"},
		{"up", press(tea.KeyUp), "00"},
	} {
		if tt.msg != nil {
			p.send(tt.msg)
		}
		if got := top(); got != tt.want {
			t.Errorf("%s: line %s is at the top, want %s", tt.name, got, tt.want)
		}
	}
	p.send(press(tea.KeyPgDown))
	paged := top()
	if paged <= "01" {
		t.Errorf("pgdown scrolled to line %s", paged)
	}
	p.send(press(tea.KeyPgUp))
	x, y := p.at(t, "line 00")
	p.send(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	if got := top(); got != "03" {
		t.Errorf("the wheel scrolled to line %s, want 03", got)
	}

	// They start from the top again once opened again.
	p.send(press('d'), press('d'))
	if got := top(); got != "00" {
		t.Errorf("opened again at line %s", got)
	}
}

// What doesn't fit is left out in order, and nothing is drawn past the pane.
func TestFits(t *testing.T) {
	t.Parallel()

	s := New(Empty, "No pipelines yet").Text("They run on every push.").Action("New", retryKey, nil)
	for _, tt := range []struct {
		h    int
		want []string // whether the art, the text and the action show
	}{
		{8, []string{"╎  +  ╎", "They run", "New r"}},
		{7, []string{"", "They run", "New r"}},
		{4, []string{"", "They run", "New r"}},
		{3, []string{"", "They run", "New r"}},
		{2, []string{"", "∅ No pipelines yet", "New r"}},
		{1, []string{"", "∅ No pipelines yet", "New r"}},
	} {
		got := plain(bloom.Render(40, tt.h, s))
		for _, part := range tt.want {
			if !strings.Contains(got, part) {
				t.Errorf("%d rows: no %q in:\n%s", tt.h, part, got)
			}
		}
		if tt.want[0] == "" && strings.Contains(got, "╎") {
			t.Errorf("%d rows: the art shows:\n%s", tt.h, got)
		}
	}

	// Buttons go on more rows, and art that is too wide is left out.
	s = New(Offline, "Offline").Action("Reconnect", key.Binding{}, nil).Action("Keep working", key.Binding{}, nil)
	want := "Offline\n\nReconnect\nKeep working"
	if got := strings.ReplaceAll(plain(bloom.Render(20, 10, s.Art(strings.Repeat("─", 21)))), "  ", ""); strings.ReplaceAll(got, " R", "R") != want {
		t.Errorf("20 cells: got:\n%s\nwant:\n%s", got, want)
	}

	// A compact slate cuts its title only if there's no second row.
	s = New(Failed, "Couldn't load runs").Look(Compact).Text("why").Action("Retry", retryKey, nil)
	for h, want := range map[int]string{1: "✗ Couldn't loa… · Retry r", 3: "✗ Couldn't load runs\n  Retry r"} {
		if got := plain(bloom.Render(25, h, s)); got != want {
			t.Errorf("compact in %d rows: got:\n%s\nwant:\n%s", h, got, want)
		}
	}

	// So does a centered one, whose buttons are cut before that.
	s = New(Failed, "Load failed").Action("Retry", retryKey, nil).Action("Go back", key.Binding{}, nil)
	if got := plain(bloom.Render(16, 2, s)); !strings.Contains(got, "✗ Load failed") || !strings.Contains(got, "Retry r") {
		t.Errorf("centered in 2 rows: got:\n%s", got)
	}

	// Open details leave room for the title.
	s = New(Failed, "Couldn't load runs").Text("why").Action("Retry", retryKey, nil).Details("1\n2\n3\n4\n5\n6").SetOpen(true)
	for h := 5; h < 16; h++ {
		if got := plain(bloom.Render(25, h, s)); !strings.Contains(got, "Couldn't load runs") || !strings.Contains(got, "│ 1") {
			t.Errorf("details in %d rows: no title or no details in:\n%s", h, got)
		}
	}

	// Every size draws without a panic, in both looks.
	for _, look := range Looks() {
		for w := range 24 {
			for h := range 12 {
				bloom.Render(w, h, New(Failed, "Failed").Text("why").Action("Retry", retryKey, nil).
					Details("a long line of details\nand more").SetOpen(true).Look(look))
			}
		}
	}
}

func TestTone(t *testing.T) {
	t.Parallel()

	s := New(Failed, "x")
	if got := s.toneNow(); got != style.Danger {
		t.Errorf("a failure is %s", got)
	}
	if got := s.Kind(Denied).toneNow(); got != style.Warning {
		t.Errorf("a denial is %s", got)
	}
	if got := s.Tone(style.Neutral).Kind(Failed).toneNow(); got != style.Neutral {
		t.Errorf("the kind changed the program's tone to %s", got)
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"blank.details": {"i"}, "t.retry": {"g"}, "button.press": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	s := New(Failed, "Couldn't load").Details("more").Rebind(km)
	s.Action("Retry", retryKey, nil) // also one added later
	p := newPage(40, 14, s)
	if got := p.draw(); !strings.Contains(got, "Retry g") || !strings.Contains(got, "Details i") {
		t.Errorf("the buttons don't show the new keys:\n%s", got)
	}
	p.send(press('d'), press('r'))
	if s.IsOpen() || len(p.sent) > 0 {
		t.Error("the old keys still work")
	}
	p.send(press('i'), press('g'))
	if !s.IsOpen() || len(p.sent) != 1 {
		t.Errorf("open is %t, and sent %v", s.IsOpen(), p.sent)
	}

	// The button for the details is pressed with the new key too.
	s.SetOpen(false).toggle.Focus()
	if _, used := s.HandleKey(press('x')); !used || !s.IsOpen() {
		t.Error("the new key doesn't press the button for the details")
	}

	// A program that routes keys itself has the same ones.
	if _, used := s.HandleKey(press('i')); !used || s.IsOpen() {
		t.Errorf("HandleKey: used is %t, open is %t", used, s.IsOpen())
	}
	if _, used := s.HandleKey(press('d')); used {
		t.Error("HandleKey used the old key")
	}
}

func TestOwnFocus(t *testing.T) {
	t.Parallel()

	s := New(Empty, "x")
	s.Focus()
	if s.Focused() {
		t.Error("a slate without buttons took the focus")
	}
	s.Action("a", key.Binding{}, nil).Buttons()[0].Disabled(true)
	s.Details("more").Focus()
	if !s.Focused() || s.actions[0].Focused() {
		t.Error("the focus isn't on the button for the details")
	}
	s.Blur()
	if s.Focused() {
		t.Error("still focused")
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		v    fmt.Stringer
		want string
	}{
		{Empty, "empty"},
		{Offline, "offline"},
		{Offline + 1, "kind(5)"},
		{Centered, "centered"},
		{Compact, "compact"},
		{Compact + 1, "look(2)"},
	} {
		if got := tt.v.String(); got != tt.want {
			t.Errorf("%T: got %q, want %q", tt.v, got, tt.want)
		}
	}
}
