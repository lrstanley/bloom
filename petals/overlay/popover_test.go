// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// stage is a program around a popover. It has a field "other" in the top-left
// corner, and at x, y a focusable link "[open]" with the ID "btn", which the
// popover is attached to. The popover holds the items "one" and "two".
//
// Its waits end only when a test calls rest, however long they are.
type stage struct {
	t       *testing.T
	ui      *bloom.Root
	focus   bloom.Focus
	p       *Popover
	content bloom.Child
	trigger bloom.Child
	x, y    int
	page    func() bloom.Child // replaces the page, if set

	waits  []tea.Msg
	delays []time.Duration
	closed []Reason
}

func newStage(t *testing.T, p *Popover) *stage {
	t.Helper()
	s := &stage{t: t, p: p, x: 6, y: 4, content: menu("one", "two")}
	s.ui = bloom.New(bloom.WithFocus(&s.focus), bloom.WithTheme(style.New(style.Default().Palette(), style.WithMotion(anim.Off))))
	s.trigger = bloom.Text("[open]").ID("btn").Focusable().On(on.Press(p.Toggle))
	p.Focus(&s.focus)
	p.after = func(d time.Duration, msg tea.Msg) tea.Cmd {
		s.waits, s.delays = append(s.waits, msg), append(s.delays, d)
		return nil
	}
	s.draw()
	return s
}

func (s *stage) draw() {
	if s.page != nil {
		s.ui.Render(30, 12, s.page())
		return
	}
	s.ui.Render(30, 12, bloom.Column(
		bloom.Fixed(1, bloom.Row(bloom.Auto(bloom.Text("other").ID("other").Focusable()))),
		bloom.Fixed(s.y-1, nil),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(s.x, nil), bloom.Auto(s.p.Attach(s.trigger, s.content)))),
	))
}

// send gives msg to the program, as Bubble Tea does, and then what its
// commands send.
func (s *stage) send(msg tea.Msg) {
	s.t.Helper()
	switch msg := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, cmd := range msg {
			s.run(cmd)
		}
		return
	case ClosedMsg:
		if msg.ID != s.p.ID() {
			s.t.Errorf("closed %q, want %q", msg.ID, s.p.ID())
		}
		s.closed = append(s.closed, msg.Reason)
	}
	cmd := s.ui.Update(msg)
	pcmd, _ := s.p.Update(msg, s.ui.Frame())
	s.draw()
	s.run(cmd)
	s.run(pcmd)
}

func (s *stage) run(cmd tea.Cmd) {
	s.t.Helper()
	if cmd != nil {
		s.send(cmd())
	}
}

// rest ends every wait so far.
func (s *stage) rest() {
	s.t.Helper()
	waits := s.waits
	s.waits = nil
	for _, msg := range waits {
		s.send(msg)
	}
}

func (s *stage) move(x, y int) { s.t.Helper(); s.send(tea.MouseMotionMsg{X: x, Y: y}) }

func (s *stage) click(x, y int) {
	s.t.Helper()
	s.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	s.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (s *stage) press(keys ...string) {
	s.t.Helper()
	for _, k := range keys {
		s.send(keyPress(k))
	}
}

// want checks whether the popover is open, and what has the focus.
func (s *stage) want(what string, open bool, focus bloom.ID) {
	s.t.Helper()
	if s.p.IsOpen() != open || s.focus.Current() != focus {
		s.t.Fatalf("%s: open %v with the focus on %q, want %v on %q", what, s.p.IsOpen(), s.focus.Current(), open, focus)
	}
}

// wantClosed checks why the popover has closed so far.
func (s *stage) wantClosed(want ...Reason) {
	s.t.Helper()
	if !slices.Equal(s.closed, want) {
		s.t.Errorf("closed for %v, want %v", s.closed, want)
	}
}

func TestPopoverFocus(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewPopover())
	s.click(8, 4)
	s.want("a click on the trigger", true, "item-one")
	if s.focus.Visible() {
		t.Error("a click made the focus visible in the popover")
	}
	s.press("esc")
	s.want("esc", false, "btn")

	s.press("enter")
	s.want("enter on the trigger", true, "item-one")
	if !s.focus.Visible() {
		t.Error("enter didn't leave the focus visible in the popover")
	}
	s.click(8, 4)
	s.want("a click on the trigger of an open popover", false, "btn")

	// Tab goes through the popover and out of it.
	s.press("enter", "tab")
	s.want("tab in the popover", true, "item-two")
	s.press("tab")
	s.want("tab out of the popover", false, "other")
	s.wantClosed(Escape, Closed, FocusLeft)

	// Something that the program focuses as it opens keeps the focus.
	s.focus.Set("btn")
	s.run(s.p.Open())
	s.want("Open", true, "item-one")
	s.run(s.p.Close())
	cmd := s.p.Open()
	s.focus.Set("item-two")
	s.run(cmd)
	s.want("Open, then a focus of the program's", true, "item-two")
}

// A popover with nothing to focus leaves the focus on the trigger, whose key
// closes it again.
func TestPopoverNothingToFocus(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewPopover())
	s.content = bloom.Text("details")
	s.focus.Set("btn")
	s.press("enter")
	s.want("enter", true, "btn")
	s.press("enter")
	s.want("a second enter", false, "btn")
}

// A button handles the mouse itself, so one press must toggle only once.
func TestPopoverButton(t *testing.T) {
	t.Parallel()

	p := NewPopover()
	s := newStage(t, p)
	s.trigger = control.NewButton("Filter").SetID("btn").FocusFrom(&s.focus).OnPress(p.Toggle)
	s.draw()
	s.click(8, 4)
	s.want("a click on the button", true, "item-one")
	s.click(8, 4)
	s.want("a second click", false, "btn")
	s.press("enter")
	s.want("enter", true, "item-one")
}

func TestPopoverNoFocus(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewHoverCard())
	s.p.Focus(nil)
	s.click(8, 4)
	s.want("a click", true, "btn")
	s.move(20, 11)
	s.rest()
	s.want("the pointer leaving", true, "btn")
	s.press("esc")
	s.want("esc", false, "btn")
}

func TestHoverCard(t *testing.T) {
	t.Parallel()

	opened := 0
	s := newStage(t, NewHoverCard().Side(bloom.Bottom, bloom.Start).OnOpen(func() tea.Cmd { opened++; return nil }))

	// Crossing the trigger doesn't open the card.
	s.move(8, 4)
	s.want("the pointer on the trigger", false, "")
	s.move(20, 11)
	s.rest()
	s.want("the pointer only crossing", false, "")

	s.move(8, 4)
	s.rest()
	s.want("the pointer resting", true, "")
	// Into the card, and off it and back.
	s.move(9, 6)
	s.rest()
	s.want("the pointer in the card", true, "")
	s.move(20, 11)
	s.move(9, 6)
	s.rest()
	s.want("the pointer back in time", true, "")
	s.move(20, 11)
	s.want("the pointer just gone", true, "")
	s.rest()
	s.want("the pointer gone", false, "")
	s.wantClosed(PointerLeft)
	if want := []time.Duration{hoverOpen, hoverOpen, hoverClose, hoverClose}; !slices.Equal(s.delays, want) {
		t.Errorf("waited %v, want %v", s.delays, want)
	}
	if opened != 1 {
		t.Errorf("OnOpen ran %d times, want once", opened)
	}

	// Esc closes the card, and it stays closed until the pointer comes back.
	s.move(8, 4)
	s.rest()
	s.press("esc")
	s.move(9, 4)
	s.rest()
	s.want("esc under the pointer", false, "")
}

// Pressing the trigger keeps the card open, and moves the focus into it.
func TestHoverCardPress(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewHoverCard().Side(bloom.Bottom, bloom.Start))
	s.focus.Set("other")
	s.move(8, 4)
	s.rest()
	s.want("the pointer resting", true, "other")
	s.click(8, 4)
	s.want("a click", true, "item-one")
	s.move(20, 11)
	s.rest()
	s.want("the pointer gone after a click", true, "item-one")
	s.press("esc")
	s.want("esc", false, "btn")
	s.wantClosed(Escape) // and not also as the click moved the focus

	// A press that does something else keeps the card from opening.
	s.trigger = bloom.Text("[open]").ID("btn").Focusable().On(on.Press(func() tea.Cmd { return nil }))
	s.move(8, 4)
	s.click(8, 4)
	s.rest()
	s.want("a click on a link", false, "btn")
}

func TestHoverCardKeys(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewHoverCard())
	s.press("tab", "tab")
	s.want("tab onto the trigger", false, "btn")
	s.rest()
	s.want("the focus resting", true, "btn")
	s.press("esc")
	s.rest()
	s.want("esc", false, "btn")

	// Tab only going past doesn't open it.
	s.press("shift+tab", "tab", "shift+tab")
	s.rest()
	s.want("tab going past", false, "other")

	// The pointer leaving doesn't close it while the focus is there.
	s.press("tab")
	s.rest()
	s.move(8, 4)
	s.move(20, 11)
	s.rest()
	s.want("the pointer leaving a focused trigger", true, "btn")
	s.press("tab")
	s.want("tab into the card", true, "item-one")
	s.press("esc")
	s.rest()
	s.want("esc in the card", false, "btn")

	s.press("enter")
	s.want("enter", true, "item-one")
	s.press("shift+tab")
	s.want("shift+tab back to the trigger", true, "btn")
	s.press("shift+tab")
	s.want("shift+tab off the trigger", false, "other")
	s.wantClosed(Escape, Escape, FocusLeft)

	// A click or the program putting the focus there doesn't open it.
	s.focus.Set("btn")
	s.send(nil)
	s.send(tea.FocusMsg{})
	s.rest()
	s.want("the program's focus", false, "btn")
}

func TestHoverCardDelay(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewHoverCard().Delay(0, 0))
	s.move(8, 4)
	s.want("the pointer on the trigger", true, "")
	s.move(20, 11)
	s.want("the pointer gone", false, "")

	// The focus opens a card that has never been drawn, too.
	keys := newStage(t, NewHoverCard().Delay(0, 0))
	keys.press("tab", "tab")
	keys.want("tab onto the trigger", true, "btn")

	keep := true
	s.p.OnDismiss(func(r Reason) bool { return r != PointerLeft || !keep })
	s.move(8, 4)
	s.move(20, 11)
	s.want("OnDismiss", true, "")
	keep = false
	s.move(8, 4)
	s.move(20, 11)
	s.want("OnDismiss letting go", false, "")
}

func TestPopoverLooks(t *testing.T) {
	t.Parallel()

	palettes := map[string]style.Palette{
		"truecolor": style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue),
		"16":      style.Derive(style.Colors{}, style.Depth16),
		"nocolor": style.Derive(style.Colors{}, style.DepthNone),
	}
	kinds := map[string]func() *Popover{
		"popover":           NewPopover,
		"hover":             NewHoverCard,
		"plain":             func() *Popover { return NewPopover().Arrow(false) },
		"borderless":        func() *Popover { return NewPopover().Look(Borderless) },
		"borderless-hover":  func() *Popover { return NewHoverCard().Look(Borderless) },
		"borderless-beside": func() *Popover { return NewPopover().Look(Borderless).Side(bloom.Right, bloom.Center) },
		"borderless-plain":  func() *Popover { return NewPopover().Look(Borderless).Arrow(false) },
		"beside":            func() *Popover { return NewPopover().Side(bloom.Right, bloom.Center) },
	}
	places := map[string]image.Point{"top": {2, 0}, "middle": {8, 6}, "edge": {24, 11}}
	content := bloom.Column(bloom.Text("Deploy api"), bloom.Text("to prod-eu-1 now"))
	for kind, pop := range kinds {
		for place, at := range places {
			for depth, palette := range palettes {
				if place != "middle" && depth != "truecolor" {
					continue
				}
				t.Run(kind+"-"+place+"-"+depth, func(t *testing.T) {
					t.Parallel()
					p := pop()
					p.Open()
					ui := bloom.New(bloom.WithTheme(style.New(palette, style.WithMotion(anim.Off))))
					snapshot.RequireEqual(t, ui.Render(36, 12, bloom.Column(
						bloom.Fixed(at.Y, nil),
						bloom.Fixed(1, bloom.Row(bloom.Fixed(at.X, nil), bloom.Auto(p.Attach(bloom.Text("Filter"), content)))),
					)))
				})
			}
		}
	}
}

// The trigger keeps its own size in a larger slot. The popover points at it, and
// the pointer beside it doesn't open a hover card.
func TestPopoverLargeSlot(t *testing.T) {
	t.Parallel()

	p := NewHoverCard().Delay(0, 0)
	ui := bloom.New(bloom.WithTheme(style.New(style.Default().Palette(), style.WithMotion(anim.Off))))
	draw := func() string {
		return ansi.Strip(ui.Render(20, 6, p.Attach(bloom.Text("Filter"), bloom.Text("fields"))))
	}
	draw()
	ui.Update(tea.MouseMotionMsg{X: 10, Y: 0})
	ui.Update(tea.MouseMotionMsg{X: 3, Y: 3})
	if p.IsOpen() {
		t.Error("the pointer beside the trigger opened the card")
	}
	ui.Update(tea.MouseMotionMsg{X: 3, Y: 0})
	if out := draw(); !strings.Contains(out, "╭─▲") {
		t.Errorf("the card doesn't point at its trigger:\n%s", out)
	}
}

// Text that's too wide for the popover wraps, up to its Max.
func TestPopoverMax(t *testing.T) {
	t.Parallel()

	p := NewPopover().Max(20, 0)
	p.Open()
	ui := bloom.New()
	out := ansi.Strip(ui.Render(60, 12, bloom.Row(bloom.Auto(p.Attach(bloom.Text("?"), bloom.Text(strings.Repeat("words ", 10)))))))
	if r, _ := ui.Frame().Rect(p.ID()); r.Dx() > 20 || r.Dy() < 5 {
		t.Errorf("popover at %v, want it 20 wide at most, with its text wrapped:\n%s", r, out)
	}
}

// newRows returns a stage whose popover has a link on each of the rows 4, 6 and 8, with
// the keys and IDs "a", "b" and "c". Set gone to leave a row out.
func newRows(t *testing.T, p *Popover) (s *stage, gone map[string]bool) {
	t.Helper()
	s = newStage(t, p)
	gone = map[string]bool{}
	links := map[string]bloom.Child{}
	for _, k := range []string{"a", "b", "c"} {
		links[k] = bloom.Text("[open]").ID(bloom.ID(k)).Focusable().On(on.Press(p.For(k).Toggle))
	}
	s.page = func() bloom.Child {
		lines := []bloom.Child{
			bloom.Fixed(1, bloom.Row(bloom.Auto(bloom.Text("other").ID("other").Focusable()))),
			bloom.Fixed(3, nil),
		}
		for _, k := range []string{"a", "b", "c"} {
			if gone[k] {
				continue
			}
			lines = append(lines,
				bloom.Fixed(1, bloom.Row(bloom.Fixed(6, nil), bloom.Auto(p.For(k).Attach(links[k], menu(k+"1", k+"2"))))),
				bloom.Fixed(1, nil),
			)
		}
		return bloom.Column(lines...)
	}
	s.draw()
	return s, gone
}

// wantAt checks which trigger the popover is open for, or "" for none, and what
// has the focus.
func (s *stage) wantAt(what, key string, focus bloom.ID) {
	s.t.Helper()
	s.want(what, key != "", focus)
	for _, k := range []string{"a", "b", "c"} {
		if got := s.p.For(k).IsOpen(); got != (k == key) {
			s.t.Fatalf("%s: open for %q: %v, want it open for %q", what, k, got, key)
		}
	}
	if key == "" {
		return
	}
	if s.p.Key() != key {
		s.t.Fatalf("%s: Key is %q, want %q", what, s.p.Key(), key)
	}
	if _, ok := s.ui.Frame().Rect(bloom.ID("item-" + key + "1")); !ok {
		s.t.Fatalf("%s: the popover doesn't show the content for %q", what, key)
	}
}

func TestPopoverFor(t *testing.T) {
	t.Parallel()

	var opened []string
	p := NewPopover().Side(bloom.Right, bloom.Start)
	p.OnOpen(func() tea.Cmd { opened = append(opened, p.Key()); return nil })
	s, gone := newRows(t, p)
	s.click(8, 4)
	s.wantAt("a click on a", "a", "item-a1")
	s.click(8, 6)
	s.wantAt("a click on b", "b", "item-b1")
	s.click(8, 6)
	s.wantAt("a second click on b", "", "b")
	s.wantClosed(ClickOutside, Closed)

	// The program moves it, and the focus goes back to where it was.
	s.closed = nil
	s.run(s.p.For("a").Open())
	s.wantAt("Open for a", "a", "item-a1")
	s.run(s.p.For("c").Open())
	s.wantAt("Open for c", "c", "item-c1")
	s.press("esc")
	s.wantAt("esc", "", "b")
	s.run(s.p.Toggle())
	s.wantAt("Toggle", "c", "item-c1")
	s.wantClosed(Moved, Escape)

	// It stays with its row, and closes once that is gone.
	gone["a"] = true
	s.draw()
	s.send(nil)
	s.send(tea.FocusMsg{})
	s.wantAt("a row before it gone", "c", "item-c1")
	gone["c"] = true
	s.draw()
	s.send(tea.FocusMsg{})
	s.want("its row gone", false, "b")
	s.wantClosed(Moved, Escape, AnchorGone)
	if want := []string{"a", "b", "a", "c", "c"}; !slices.Equal(opened, want) {
		t.Errorf("OnOpen ran for %q, want %q", opened, want)
	}
}

// A popover that OnDismiss keeps open isn't taken by another trigger.
func TestPopoverForKept(t *testing.T) {
	t.Parallel()

	var asked []Reason
	keep := true
	s, _ := newRows(t, NewPopover().Side(bloom.Right, bloom.Start).OnDismiss(func(r Reason) bool {
		asked = append(asked, r)
		return !keep
	}))
	s.click(8, 4)
	s.click(8, 6)
	s.wantAt("a click on b", "a", "b")
	if want := []Reason{ClickOutside, Moved}; !slices.Equal(asked, want) {
		t.Errorf("asked for %v, want %v", asked, want)
	}
	keep = false
	s.click(8, 6)
	s.wantAt("a click on b, once let go", "b", "item-b1")
}

func TestHoverCardFor(t *testing.T) {
	t.Parallel()

	s, _ := newRows(t, NewHoverCard().Side(bloom.Right, bloom.Start))
	s.move(8, 4)
	s.rest()
	s.wantAt("the pointer on a", "a", "")
	s.move(8, 6)
	s.wantAt("the pointer just on b", "a", "")
	s.rest()
	s.wantAt("the pointer on b", "b", "")
	s.wantClosed(Moved)

	// It crosses c, and comes back.
	s.move(8, 8)
	s.move(8, 6)
	s.rest()
	s.wantAt("the pointer back on b", "b", "")
	// It crosses c, and goes on.
	s.move(8, 8)
	s.move(8, 11)
	s.rest()
	s.wantAt("the pointer gone", "", "")
	s.wantClosed(Moved, PointerLeft)
	for _, d := range s.delays[1:] {
		if d != hoverClose {
			t.Errorf("waited %v once the card was open, want %v each time", s.delays[1:], hoverClose)
			break
		}
	}

	// Once pressed, it stays where it is.
	s.click(8, 4)
	s.wantAt("a click on a", "a", "item-a1")
	s.move(8, 6)
	s.rest()
	s.wantAt("the pointer on b, with a pressed", "a", "item-a1")
	s.click(8, 6)
	s.wantAt("a click on b", "b", "item-b1")
}

func TestHoverCardForKeys(t *testing.T) {
	t.Parallel()

	s, _ := newRows(t, NewHoverCard().Side(bloom.Right, bloom.Start))
	s.focus.Set("other")
	s.press("tab")
	s.rest()
	s.wantAt("tab onto a", "a", "a")
	// Tab goes from row to row, and enter goes into the card.
	s.press("tab")
	s.wantAt("tab onto b", "", "b")
	s.rest()
	s.wantAt("the focus resting on b", "b", "b")
	s.press("enter")
	s.wantAt("enter on b", "b", "item-b1")
	s.press("esc")
	s.rest()
	s.wantAt("esc", "", "b")

	// The pointer takes the card from a focused trigger, but not from the focus
	// inside it.
	s.press("shift+tab")
	s.rest()
	s.wantAt("shift+tab onto a", "a", "a")
	s.move(8, 8)
	s.rest()
	s.wantAt("the pointer on c", "c", "a")
	s.move(8, 11)
	s.rest()
	s.wantAt("the pointer gone", "", "a")
	s.press("tab", "shift+tab")
	s.rest()
	s.wantAt("back onto a", "a", "a")
	s.focus.Set("item-a1")
	s.move(8, 8)
	s.rest()
	s.wantAt("the pointer on c, with the focus in the card", "a", "item-a1")
}

func TestHoverCardForDelay(t *testing.T) {
	t.Parallel()

	s, _ := newRows(t, NewHoverCard().Side(bloom.Right, bloom.Start).Delay(0, 0))
	s.move(8, 4)
	s.wantAt("the pointer on a", "a", "")
	s.move(8, 6)
	s.wantAt("the pointer on b", "b", "")
	s.move(8, 11)
	s.wantAt("the pointer gone", "", "")
}

func TestPopoverGap(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		pop  *Popover
		want int
	}{
		{"bordered", NewPopover(), 0},
		{"borderless", NewPopover().Look(Borderless), 1},
		{"borderless without an arrow", NewPopover().Look(Borderless).Arrow(false), 0},
		{"set", NewPopover().Gap(2).Look(Borderless), 2},
		{"borderless from its styles", NewPopover().StylesFunc(func(sc style.Scope) PopoverStyles {
			return PopoverStylesFor(sc, Borderless)
		}), 1},
	} {
		tt.pop.Open()
		ui := bloom.New()
		ui.Render(40, 10, bloom.Row(bloom.Auto(tt.pop.Attach(bloom.Text("Filter"), bloom.Text("fields")))))
		if r, _ := ui.Frame().Rect(tt.pop.ID()); r.Min.Y != 1+tt.want {
			t.Errorf("%s: on row %d, want a gap of %d", tt.name, r.Min.Y, tt.want)
		}
	}
}

// Once a card has closed, a wait from before doesn't open it again.
func TestHoverCardClosedForGood(t *testing.T) {
	t.Parallel()

	s, _ := newRows(t, NewHoverCard().Side(bloom.Right, bloom.Start))
	s.move(8, 4)
	s.rest()
	s.move(8, 6)
	s.press("esc")
	s.rest()
	s.wantAt("esc on the way to b", "", "")

	s.focus.Set("other")
	s.press("tab")
	s.rest()
	s.move(8, 4)
	s.move(8, 11)
	s.press("esc")
	s.rest()
	s.wantAt("esc after the pointer left", "", "a")

	// The pointer crossing the trigger, which has the focus, doesn't count.
	s.move(8, 4)
	s.move(8, 11)
	s.rest()
	s.wantAt("the pointer crossing a focused trigger", "", "a")

	// A close at once doesn't end the wait for the next row.
	s.p.Delay(time.Second, 0)
	s.focus.Clear()
	s.move(8, 4)
	s.rest()
	s.move(8, 6)
	s.wantAt("the pointer just on b", "", "")
	s.rest()
	s.wantAt("the pointer resting on b", "b", "")
}

// A card that the pointer has left closes once the focus has too, even if the
// focus goes back to where it was when the card opened.
func TestHoverCardFocusBack(t *testing.T) {
	t.Parallel()

	s := newStage(t, NewHoverCard().Side(bloom.Bottom, bloom.Start))
	s.focus.Set("other")
	s.move(8, 4)
	s.rest()
	s.focus.Set("item-one")
	s.move(20, 11)
	s.rest()
	s.want("the pointer gone, with the focus in the card", true, "item-one")
	s.focus.Set("other")
	s.send(tea.FocusMsg{})
	s.rest()
	s.want("the focus gone too", false, "other")

	// It stays with a trigger that the focus goes back to, whatever trigger the
	// pointer is still on.
	s, _ = newRows(t, NewHoverCard().Side(bloom.Right, bloom.Start))
	s.move(8, 4)
	s.rest()
	s.press("esc")
	s.focus.Set("a")
	s.press("tab")
	s.rest()
	s.wantAt("tab onto b", "b", "b")
	s.focus.Set("item-b1")
	s.send(tea.FocusMsg{})
	s.focus.Set("b")
	s.send(tea.FocusMsg{})
	s.rest()
	s.wantAt("the focus back on b", "b", "b")
}
