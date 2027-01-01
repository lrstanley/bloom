// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	ctrlS = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
)

// buttonHarness draws buttons in a row with a root that has the model's
// focus. As a program does, it gives every message to the root, which routes
// the keys, and to each button's Update.
type buttonHarness struct {
	t       *testing.T
	r       *bloom.Root
	focus   bloom.Focus
	buttons []*Button
	now     time.Time
	presses []bloom.ID
	out     string
}

func newButtonHarness(t *testing.T, bs ...*Button) *buttonHarness {
	t.Helper()
	h := &buttonHarness{t: t, buttons: bs, now: time.Unix(0, 0)}
	h.r = bloom.New(bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	h.r.SetTheme(sc.Theme())
	for _, b := range bs {
		b.FocusFrom(&h.focus).now = func() time.Time { return h.now }
		if b.onPress == nil {
			id := b.ID()
			b.OnPress(func() tea.Cmd { h.presses = append(h.presses, id); return nil })
		}
	}
	h.draw()
	return h
}

func (h *buttonHarness) layout() bloom.Child {
	cs := make([]bloom.Child, len(h.buttons))
	for i, b := range h.buttons {
		cs[i] = b
	}
	return bloom.Row(cs...).Gap(1)
}

func (h *buttonHarness) draw() { h.out = screen(h.r.Render(60, 3, h.layout())) }

// send gives each message to the root and to every button's Update, as a
// program does, and draws after each one. It doesn't run the commands that
// come back, so tests send the timers' messages themselves.
func (h *buttonHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		h.r.Update(msg)
		for _, b := range h.buttons {
			b.Update(msg)
		}
		h.draw()
	}
}

func (h *buttonHarness) advance(d time.Duration) { h.now = h.now.Add(d) }

func (h *buttonHarness) pressed(want ...bloom.ID) {
	h.t.Helper()
	if strings.Join(ids(h.presses), ",") != strings.Join(ids(want), ",") {
		h.t.Fatalf("pressed %v, want %v", h.presses, want)
	}
}

func ids(xs []bloom.ID) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}

func TestButtonPress(t *testing.T) {
	t.Parallel()

	save := NewButton("Save").SetID("save")
	other := NewButton("Other").SetID("other")
	h := newButtonHarness(t, save, other)
	if h.out != " Save   Other" {
		t.Fatalf("drew %q", h.out)
	}

	// A click presses the button when the mouse button comes up over it, and
	// focuses it.
	h.send(down(2, 0))
	h.pressed()
	if !save.pressing() || !save.Focused() {
		t.Fatalf("down: pressing %v, focused %v", save.pressing(), save.Focused())
	}
	h.send(up(3, 0))
	h.pressed("save")

	// Letting go away from the button presses nothing.
	h.advance(time.Second) // past the flash
	h.send(down(2, 0), tea.MouseMotionMsg{X: 30, Y: 0, Button: tea.MouseLeft}, up(30, 0))
	h.pressed("save")
	if save.pressing() {
		t.Fatal("still pressed once the mouse let go")
	}

	// Enter and space press the focused button.
	h.send(enter, space)
	h.pressed("save", "save", "save")
	h.focus.Set(other.ID())
	h.send(h.r.Frame(), enter)
	h.pressed("save", "save", "save", "other")
}

func TestButtonFocusVisible(t *testing.T) {
	t.Parallel()

	b := NewButton("Save")
	other := NewButton("Other")
	h := newButtonHarness(t, b, other)
	st := ButtonStylesFor(style.Default().Scope, style.Primary, style.Solid)
	b.Styles(st)
	// In 16 colors, a reversed fill shows the focus as italic text.
	italic := func() bool {
		out := h.r.Render(30, 1, h.layout())
		return strings.Contains(out, "\x1b[94;1;3;7m Save")
	}

	// A click focuses the button without showing the focus.
	h.send(down(2, 0), up(2, 0))
	h.advance(time.Second) // past the flash
	if !b.Focused() || italic() {
		t.Fatalf("a click: focused %v, shows it %v", b.Focused(), italic())
	}

	// A key press shows the focus.
	h.send(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !italic() {
		t.Fatal("a key didn't show the focus")
	}
}

func TestButtonFlash(t *testing.T) {
	t.Parallel()

	b := NewButton("Go")
	h := newButtonHarness(t, b)
	b.Styles(ButtonStylesFor(style.Default().Scope, style.Primary, style.Solid))
	b.Focus()
	h.send(enter)
	if !b.pressing() {
		t.Fatal("a key doesn't flash it pressed")
	}
	h.advance(flash)
	if b.pressing() {
		t.Fatal("the flash didn't end")
	}

	// With motion off, there's no flash.
	off := style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off))
	if st := ButtonStylesFor(off.Scope, style.Primary, style.Solid); st.Flash != 0 {
		t.Fatalf("flash %v with motion off", st.Flash)
	}
}

func TestButtonPressMsg(t *testing.T) {
	t.Parallel()

	b := NewButton("Save").SetID("save")
	msg := b.Press()().(tea.BatchMsg)
	var got []tea.Msg
	for _, c := range msg {
		if c != nil {
			if m, ok := c().(PressMsg); ok {
				got = append(got, m)
			}
		}
	}
	if len(got) != 1 || got[0].(PressMsg).ID != "save" {
		t.Fatalf("sent %v", got)
	}
}

func TestButtonKey(t *testing.T) {
	t.Parallel()

	save := NewButton("Save").SetID("save").Key(key.New("app.save", "save", "ctrl+s"))
	other := NewButton("Other").SetID("other")
	h := newButtonHarness(t, save, other)
	if h.out != " Save ctrl+s   Other" {
		t.Fatalf("drew %q", h.out)
	}

	// The button's key presses it wherever the focus is.
	h.send(ctrlS)
	h.focus.Set(other.ID())
	h.send(h.r.Frame(), ctrlS)
	h.pressed("save", "save")

	var listed bool
	for _, sc := range h.r.Bindings() {
		for _, kb := range sc.Bindings {
			if kb.ID == "app.save" {
				listed = true
				if !kb.Secondary {
					t.Error("the button's key, which it shows, isn't secondary")
				}
			}
		}
	}
	if !listed {
		t.Fatal("help doesn't list the button's key")
	}

	// ShowKey only shows the key, which is bound elsewhere.
	save.ShowKey(key.New("app.save", "save", "ctrl+s"))
	h.draw()
	h.send(ctrlS)
	h.pressed("save", "save")
	if !strings.Contains(h.out, "Save ctrl+s") {
		t.Fatalf("a key only shown doesn't show: %q", h.out)
	}

	// The key shows as a letter of the label.
	save.Mnemonic(true).Key(key.New("app.save", "save", "alt+s"))
	h.draw()
	if h.out != " Save   Other" {
		t.Fatalf("mnemonic drew %q", h.out)
	}
	if got := save.mnemonicAt(save.shortcut.Get()); !got.ok || got.at != 0 {
		t.Fatalf("mnemonic at %+v", got)
	}
	// A key that isn't in the label still shows after it.
	save.Key(key.New("app.save", "save", "ctrl+w"))
	h.draw()
	if h.out != " Save ctrl+w   Other" {
		t.Fatalf("drew %q", h.out)
	}
}

func TestButtonRebind(t *testing.T) {
	t.Parallel()

	m, err := key.NewMap(map[string][]string{"app.save": {"ctrl+w"}, "button.press": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	b := NewButton("Save").Key(key.New("app.save", "save", "ctrl+s")).Rebind(m)
	h := newButtonHarness(t, b)
	if h.out != " Save ctrl+w" {
		t.Fatalf("drew %q", h.out)
	}
	b.Focus()
	h.send(enter, tea.KeyPressMsg{Code: 'x', Text: "x"})
	h.pressed(b.ID())
}

// This is the tests' own key, registered so that a key.Map can rebind it.
var _ = key.Register(struct{ Save key.Binding }{key.New("app.save", "save", "ctrl+s")})

func TestButtonHandleKey(t *testing.T) {
	t.Parallel()

	var n int
	b := NewButton("Save").Key(key.New("app.save", "save", "ctrl+s")).
		OnPress(func() tea.Cmd { n++; return nil })
	if _, used := b.HandleKey(enter); used {
		t.Fatal("a button without focus took enter")
	}
	if _, used := b.HandleKey(ctrlS); !used || n != 1 {
		t.Fatalf("its key: used %v, pressed %d", used, n)
	}
	b.Focus()
	b.HandleKey(space)
	b.Disabled(true)
	b.HandleKey(space)
	b.HandleKey(ctrlS)
	if n != 2 {
		t.Fatalf("pressed %d times, want 2", n)
	}
}

func TestButtonWhen(t *testing.T) {
	t.Parallel()

	ok := false
	b := NewButton("Save").SetID("save").Key(key.New("app.save", "save", "ctrl+s")).
		When(func() bool { return ok })
	h := newButtonHarness(t, b)
	before := h.out
	h.send(down(2, 0), up(2, 0), ctrlS, enter)
	h.pressed()
	if !b.Focused() || h.out != before {
		t.Fatalf("When dimmed it or kept it from focus: focused %v, drew %q", b.Focused(), h.out)
	}
	var inactive bool
	for _, sc := range h.r.Bindings() {
		for _, kb := range sc.Bindings {
			inactive = inactive || kb.ID == "app.save" && !kb.Active
		}
	}
	if !inactive {
		t.Fatal("help doesn't list its key as inactive")
	}

	ok = true
	h.send(ctrlS, enter)
	h.pressed("save", "save")
}

func TestButtonDisabled(t *testing.T) {
	t.Parallel()

	b := NewButton("Save").Key(key.New("app.save", "save", "ctrl+s")).Disabled(true)
	h := newButtonHarness(t, b)
	h.send(down(2, 0), up(2, 0), ctrlS)
	h.pressed()
	if b.Focused() || h.focus.Current() != "" {
		t.Fatal("a disabled button took focus")
	}
}

func TestButtonStatus(t *testing.T) {
	t.Parallel()

	b := NewButton("Deploy").Status(feedback.Denied, "needs a green build")
	h := newButtonHarness(t, b)
	if h.out != " ⊘ Deploy" {
		t.Fatalf("drew %q", h.out)
	}

	// The button takes focus. A press shows why it can't run, and
	// runs nothing.
	h.send(down(3, 0), up(3, 0))
	h.pressed()
	if !b.Focused() || !b.pinned() {
		t.Fatalf("focused %v, showing why %v", b.Focused(), b.pinned())
	}
	h.advance(redraw.TipFor)
	if b.pinned() {
		t.Fatal("why still shows")
	}

	// A status that runs lets the button run.
	b.Status(feedback.Pending, "")
	h.send(enter)
	h.pressed(b.ID())
}

func TestButtonTooltip(t *testing.T) {
	t.Parallel()

	b := NewButton("Deploy").Status(feedback.Denied, "needs a green build")
	var f bloom.Focus
	b.FocusFrom(&f)
	r := bloom.New(bloom.WithFocus(&f), bloom.WithTooltips(bloom.Tooltips{}))
	r.Render(40, 3, b)
	b.Press()
	out := screen(r.Render(40, 3, b))
	if !strings.Contains(out, "needs a green build") {
		t.Fatalf("a press of a button that can't run doesn't say why:\n%s", out)
	}
}

func TestButtonGlyph(t *testing.T) {
	t.Parallel()

	h := newButtonHarness(t, NewButton("").Glyph("⟳"), NewButton("Run").Glyph("▶"))
	if h.out != " ⟳   ▶ Run" {
		t.Fatalf("drew %q", h.out)
	}
}

func TestButtonLoading(t *testing.T) {
	t.Parallel()

	b := NewButton("Save")
	g := NewButton("Deploy").Glyph("▶")
	h := newButtonHarness(t, b, g)
	before := h.out
	b.SetLoading(true)
	g.SetLoading(true)
	h.draw()
	if h.out != "  ⠴     ⠴ Deploy" || ansi.StringWidth(h.out) != ansi.StringWidth(before) {
		t.Fatalf("loading drew %q, from %q", h.out, before)
	}
	b.Focus()
	h.send(enter)
	h.pressed()
	b.SetLoading(false)
	h.send(enter)
	h.pressed(b.ID())
}

func TestButtonHoldMouse(t *testing.T) {
	t.Parallel()

	b := NewButton("Delete").Hold(time.Second)
	h := newButtonHarness(t, b)

	// Letting go too soon presses nothing.
	h.send(down(2, 0))
	h.advance(400 * time.Millisecond)
	if got := b.Holding(); got < 0.39 || got > 0.41 {
		t.Fatalf("held %v", got)
	}
	h.send(up(2, 0))
	h.pressed()
	if b.Holding() != 0 {
		t.Fatal("still held")
	}

	// Holding long enough presses the button, without waiting for the mouse
	// button to come up.
	h.send(down(2, 0))
	h.advance(time.Second)
	h.send(holdDoneMsg{b: b, seq: b.holdSeq})
	h.pressed(b.ID())

	// While the mouse button is still down after the press, another hold
	// doesn't start.
	h.send(tea.MouseMotionMsg{X: 3, Y: 0, Button: tea.MouseLeft})
	if b.held() {
		t.Fatal("still down after the hold, it held it again")
	}
	h.send(up(3, 0))
	h.pressed(b.ID())

	// Dragging off the button ends the hold.
	h.send(down(2, 0), tea.MouseMotionMsg{X: 30, Y: 0, Button: tea.MouseLeft})
	if b.Holding() != 0 {
		t.Fatal("still held off the button")
	}
	h.send(up(30, 0))

	// If When turns false during the hold, the hold presses nothing.
	ok := true
	b.When(func() bool { return ok })
	h.send(down(2, 0))
	ok = false
	h.advance(time.Second)
	h.send(holdDoneMsg{b: b, seq: b.holdSeq})
	h.pressed(b.ID())
}

// A press whose release is never seen, or that esc cancels, doesn't press the button.
func TestButtonCanceled(t *testing.T) {
	t.Parallel()

	b := NewButton("Delete")
	h := newButtonHarness(t, b)
	for name, msg := range map[string]tea.Msg{
		"esc":  tea.KeyPressMsg{Code: tea.KeyEscape},
		"blur": tea.BlurMsg{},
		"move": tea.MouseMotionMsg{X: 3},
	} {
		h.send(down(2, 0), msg)
		if b.down {
			t.Errorf("%s: it's still drawn pressed", name)
		}
		h.send(up(2, 0))
		h.pressed()
	}
}

func TestButtonHoldKey(t *testing.T) {
	t.Parallel()

	b := NewButton("Delete").Hold(time.Second)
	h := newButtonHarness(t, b)
	b.Focus()

	// After a tap, no repeats of the key come, so the hold ends once the
	// wait for the first repeat is over.
	h.send(enter)
	if !b.held() {
		t.Fatal("a key didn't hold it")
	}
	h.send(holdCheckMsg{b: b, seq: b.checkSeq})
	if b.held() {
		t.Fatal("a tap still holds it")
	}

	// While the key is held, the terminal repeats it.
	h.send(enter)
	h.advance(500 * time.Millisecond)
	h.send(enter, enter)
	h.advance(500 * time.Millisecond)
	h.send(holdDoneMsg{b: b, seq: b.holdSeq})
	h.pressed(b.ID())

	// After the hold presses the button, repeats of the key don't start
	// another hold until the key comes up.
	h.send(enter, enter)
	if b.held() {
		t.Fatal("a key still down after the hold held it again")
	}
	h.send(holdCheckMsg{b: b, seq: b.checkSeq})

	// If the hold lasts long enough before the first repeat, it waits for
	// that repeat.
	h.send(enter)
	h.advance(time.Second)
	h.send(holdDoneMsg{b: b, seq: b.holdSeq})
	h.pressed(b.ID())
	h.send(enter)
	h.pressed(b.ID(), b.ID())
	h.send(holdCheckMsg{b: b, seq: b.checkSeq})

	// In a terminal that reports keys coming up, a key holds the button
	// until it comes up.
	h.send(tea.KeyboardEnhancementsMsg{Flags: 0b10}) // event types
	h.send(enter)
	h.send(tea.KeyReleaseMsg{Code: tea.KeyEnter})
	if b.held() {
		t.Fatal("still held once the key came up")
	}
	h.send(enter)
	h.advance(time.Second)
	h.send(holdDoneMsg{b: b, seq: b.holdSeq})
	h.pressed(b.ID(), b.ID(), b.ID())
	h.send(enter)
	if b.held() {
		t.Fatal("a key still down after the hold held it again")
	}
	h.send(tea.KeyReleaseMsg{Code: tea.KeyEnter}, enter)
	if !b.held() {
		t.Fatal("a key down again doesn't hold it")
	}
}

// A click on a button isn't one on what's around it, even if it does nothing.
func TestButtonTakesClick(t *testing.T) {
	t.Parallel()

	pressed, row := 0, 0
	b := NewButton("Go").OnPress(func() tea.Cmd { pressed++; return nil })
	ui := bloom.New()
	click := func(x int) {
		hit := func() tea.Cmd { row++; return nil }
		ui.Render(20, 1, bloom.Row(b, bloom.Space()).On(on.Click(hit), on.DoubleClick(hit)))
		ui.Update(down(x, 0))
		ui.Update(up(x, 0))
	}
	click(1)
	click(1) // in time for a double click
	b.Disabled(true)
	click(1)
	click(1)
	if pressed != 2 || row != 0 {
		t.Errorf("the button was pressed %d times, want 2, and the row clicked %d times, want 0", pressed, row)
	}
	click(15)
	if row != 1 {
		t.Error("a click beside the button didn't reach the row")
	}
}
