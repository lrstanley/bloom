// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// keyPress returns the key press for s, which is written as in a binding.
func keyPress(s string) tea.KeyPressMsg {
	var k tea.KeyPressMsg
	for {
		switch {
		case strings.HasPrefix(s, "ctrl+"):
			k.Mod |= tea.ModCtrl
			s = s[len("ctrl+"):]
			continue
		case strings.HasPrefix(s, "alt+"):
			k.Mod |= tea.ModAlt
			s = s[len("alt+"):]
			continue
		case strings.HasPrefix(s, "shift+"):
			k.Mod |= tea.ModShift
			s = s[len("shift+"):]
			continue
		}
		break
	}
	switch s {
	case "esc":
		k.Code = tea.KeyEscape
	case "enter":
		k.Code = tea.KeyEnter
	case "tab":
		k.Code = tea.KeyTab
	case "space":
		k.Code = tea.KeySpace
		if k.Mod == 0 {
			k.Text = " "
		}
	case "down":
		k.Code = tea.KeyDown
	case "backspace":
		k.Code = tea.KeyBackspace
	default:
		k.Code, _ = utf8.DecodeRuneInString(s)
		if k.Mod&^tea.ModShift == 0 {
			k.Text = s
		}
	}
	return k
}

// keyLog records what the handlers of a test's layout ran.
type keyLog []string

func (l *keyLog) do(b key.Binding, name string) key.Handler {
	return key.Do(b, func() tea.Cmd { *l = append(*l, name); return nil })
}

// typed returns the handler of a text input, which takes every key press
// as text.
func (l *keyLog) typed(name string) key.Handler {
	return key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
		*l = append(*l, name+":"+msg.String())
		return nil, true
	})
}

func (l *keyLog) take() []string {
	out := slices.Clone(*l)
	*l = nil
	return out
}

// keyHarness is a root with a focus that draws a layout the tests change.
type keyHarness struct {
	t      *testing.T
	focus  Focus
	r      *Root
	layout func() Child
	log    keyLog
	cmds   []tea.Cmd // the commands of sequence waits, which tests run
}

func newKeyHarness(t *testing.T, opts ...Option) *keyHarness {
	h := &keyHarness{t: t}
	h.r = New(append([]Option{WithFocus(&h.focus)}, opts...)...)
	h.r.after = func(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(time.Time{}) }
	}
	return h
}

func (h *keyHarness) draw() {
	h.r.Render(40, 10, h.layout())
}

// key presses each of keys, which are written as in bindings. It draws the
// layout before each one, and reports whether the last key was used.
func (h *keyHarness) key(keys ...string) bool {
	h.t.Helper()
	used := false
	for _, k := range keys {
		h.draw()
		var cmd tea.Cmd
		cmd, used = h.r.Key(keyPress(k))
		if cmd != nil {
			h.cmds = append(h.cmds, cmd)
		}
	}
	return used
}

// timeout ends the wait for the next key of a sequence, as its tick would.
func (h *keyHarness) timeout() {
	h.fire(func(m tea.Msg) bool { _, ok := m.(keyTimeoutMsg); return ok })
}

// hint ends the delay before hints show.
func (h *keyHarness) hint() { h.fire(func(m tea.Msg) bool { _, ok := m.(keyHintMsg); return ok }) }

// fire runs the kept commands and gives the root those of their messages for
// which is returns true. It keeps the other messages for later.
func (h *keyHarness) fire(is func(tea.Msg) bool) {
	var msgs []tea.Msg
	var flat func(c tea.Cmd)
	flat = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch m := c().(type) {
		case tea.BatchMsg:
			for _, c := range m {
				flat(c)
			}
		case nil:
		default:
			msgs = append(msgs, m)
		}
	}
	for _, c := range h.cmds {
		flat(c)
	}
	h.cmds = nil
	for _, m := range msgs {
		if is(m) {
			h.r.Update(m)
		} else {
			h.cmds = append(h.cmds, func() tea.Msg { return m })
		}
	}
}

func (h *keyHarness) want(want ...string) {
	h.t.Helper()
	if got := h.log.take(); !slices.Equal(got, want) {
		h.t.Errorf("ran %q, want %q", got, want)
	}
}

var (
	kbQuit  = key.New("test.quit", "quit", "q")
	kbSave  = key.New("test.save", "save", "ctrl+s").WithPriority()
	kbHelp  = key.New("test.help", "help", "?").WithPriority()
	kbKill  = key.New("test.kill", "kill", "ctrl+c").WithPriority()
	kbDown  = key.New("test.down", "down", "j", "down")
	kbClose = key.New("test.close", "close", "esc")
	kbTop   = key.New("test.top", "first", "g g")
	kbGo    = key.New("test.go", "go", "g")
	kbFind  = key.New("test.find", "find", "space f")
	kbBuf   = key.New("test.buffers", "buffers", "space b")
	kbDel   = key.New("test.delete", "delete", "d")
	kbShow  = key.New("test.show", "shown", "s")
)

var _ = key.Register([]key.Binding{kbQuit, kbSave, kbHelp, kbKill, kbDown, kbClose, kbTop, kbGo, kbFind, kbBuf, kbDel, kbShow})

// TestKeyBubbles checks that a key goes to the focused node, then to the
// nodes around it. The innermost binding of a key wins, and a handler can
// pass a key on.
func TestKeyBubbles(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	pass := false
	h.layout = func() Child {
		return Column(
			Text("list").ID("list").Focusable().Keys(
				h.log.do(kbDown, "list.down"),
				key.Do(kbQuit, func() tea.Cmd {
					if pass {
						return on.Pass
					}
					h.log = append(h.log, "list.quit")
					return nil
				}),
			),
			Text("other").ID("other").Focusable(),
		).ID("app").Keys(h.log.do(kbQuit, "app.quit"), h.log.do(kbDown, "app.down"))
	}

	// With nothing focused, the outermost node takes keys.
	if !h.key("q") {
		t.Fatal("q wasn't used")
	}
	h.want("app.quit")

	h.focus.Set("list")
	h.key("q", "j", "down")
	h.want("list.quit", "list.down", "list.down")

	pass = true
	h.key("q")
	h.want("app.quit")

	h.focus.Set("other")
	h.key("j")
	h.want("app.down")

	if h.key("x") {
		t.Error("a key nothing is bound to was used")
	}
}

// TestKeyCapture checks priority bindings against text inputs and popups.
func TestKeyCapture(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	capture := key.CaptureNone
	h.layout = func() Child {
		return Column(
			Text("input").ID("input").Focusable().Keys(key.Captures(capture), h.log.typed("input")),
		).ID("app").Keys(
			h.log.do(kbQuit, "quit"), h.log.do(kbSave, "save"), h.log.do(kbHelp, "help"),
		)
	}
	h.focus.Set("input")

	// Without a capture, priority bindings come before the input, even
	// for text.
	h.key("q", "?", "ctrl+s")
	h.want("input:q", "help", "save")

	// When it captures text, the input types "?", but ctrl+s still saves.
	capture = key.CaptureText
	h.key("q", "?", "ctrl+s")
	h.want("input:q", "input:?", "save")

	// When it captures everything, the input takes ctrl+s too.
	capture = key.CaptureAll
	h.key("?", "ctrl+s")
	h.want("input:?", "input:ctrl+s")
}

// TestKeyCaptureAllPasses checks that a key goes on when the capturing node
// doesn't use it, to priority bindings first.
func TestKeyCaptureAllPasses(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Text("popup").ID("popup").Focusable().Keys(key.Captures(key.CaptureAll), h.log.do(kbClose, "popup.close")),
		).ID("app").Keys(h.log.do(kbClose, "app.close"), h.log.do(kbKill, "kill"), h.log.do(kbQuit, "quit"))
	}
	h.focus.Set("popup")
	h.key("esc", "ctrl+c", "q")
	h.want("popup.close", "kill", "quit")
}

// TestKeyModal checks that ordinary keys stop at a modal layer, and priority
// bindings reach past it.
func TestKeyModal(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := true
	h.layout = func() Child {
		page := Column(Text("page").ID("page").Focusable().Keys(h.log.do(kbDown, "page.down")))
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("ok").ID("ok").Focusable()).ID("dialog").Modal().Keys(h.log.do(kbClose, "dialog.close")))
		}
		return Overlay(page, layers...).ID("app").Keys(h.log.do(kbQuit, "quit"), h.log.do(kbKill, "kill"))
	}

	// The focus is left on the page while the dialog is open. Keys go to
	// the dialog.
	h.focus.Set("page")
	h.key("j", "q", "esc", "ctrl+c")
	h.want("dialog.close", "kill")

	h.focus.Push("dialog")
	h.focus.Set("ok")
	h.key("q", "esc")
	h.want("dialog.close")

	open = false
	h.focus.Pop()
	h.key("j", "q")
	h.want("page.down", "quit")
}

// TestKeySequence checks sequences, their fallbacks and timeouts.
func TestKeySequence(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Text("list").ID("list").Focusable().Keys(h.log.do(kbTop, "top"), h.log.do(kbGo, "go")),
		).ID("app").Keys(h.log.do(kbFind, "find"), h.log.do(kbBuf, "buffers"), h.log.do(kbDown, "down"))
	}

	if !h.key("space") || h.r.Pending() != "space" {
		t.Fatalf("space didn't start a sequence: pending %q", h.r.Pending())
	}
	h.want()
	h.key("f")
	h.want("find")
	if h.r.Pending() != "" {
		t.Errorf("still pending %q", h.r.Pending())
	}

	// Esc drops the keys.
	h.key("space", "esc")
	h.want()

	// A key that doesn't continue the sequence is handled on its own.
	h.key("space", "j")
	h.want("down")

	// The timeout drops keys with no binding of their own.
	h.key("space")
	h.timeout()
	h.want()
	if h.r.Pending() != "" {
		t.Errorf("the timeout left %q pending", h.r.Pending())
	}

	h.focus.Set("list")
	h.key("g", "g")
	h.want("top")

	// "g" has a binding of its own. It waits, then runs when the wait ends.
	h.key("g")
	h.want()
	h.timeout()
	h.want("go")

	// It also runs when the next key doesn't continue the sequence, before
	// that key does.
	h.key("g", "j")
	h.want("go", "down")

	// The old tick of a finished wait doesn't end a new wait.
	h.key("g")
	old := h.cmds
	h.key("g")
	h.want("top")
	h.cmds = old
	h.timeout()
	h.want()
}

// TestKeySequenceKeys checks the keys that work while a sequence waits, back
// and hint. It also checks that the wait has no timeout while hints are on.
func TestKeySequenceKeys(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	deep := key.New("test.deep", "deep", "space g s")
	h.layout = func() Child {
		return Column(
			Text("list").ID("list").Focusable().Keys(h.log.do(kbTop, "top"), h.log.do(kbGo, "go")),
		).ID("app").Keys(h.log.do(kbFind, "find"), h.log.do(deep, "deep"), h.log.do(kbHelp, "help"))
	}

	// Back drops the last key. Dropping the only key ends the wait.
	h.key("space", "g", "backspace")
	if p := h.r.Pending(); p != "space" {
		t.Fatalf("back left %q pending, want space", p)
	}
	h.key("backspace")
	if p := h.r.Pending(); p != "" {
		t.Fatalf("back left %q pending", p)
	}
	h.want()

	// Hints are off, so ? doesn't continue the sequence and is handled on
	// its own.
	h.key("space", "?")
	h.want("help")
	if h.r.Hinting() {
		t.Error("hinting with hints off")
	}

	h.r.SetKeyHints(time.Second)
	h.cmds = nil
	h.key("space")
	if h.r.Hinting() {
		t.Fatal("hinting before the delay")
	}
	// With hints on, the timeout doesn't end the wait, whether or not the
	// hints show yet.
	h.timeout()
	if h.r.Pending() != "space" {
		t.Fatalf("the timeout ended a wait for hints: pending %q", h.r.Pending())
	}
	h.hint()
	if !h.r.Hinting() {
		t.Fatal("not hinting after the delay")
	}
	h.timeout()
	if h.r.Pending() != "space" {
		t.Fatalf("the timeout ended a hinted wait: pending %q", h.r.Pending())
	}
	// The hints keep showing as the sequence goes on, and when it goes back.
	h.key("g")
	if !h.r.Hinting() || h.r.Pending() != "space g" {
		t.Fatalf("pending %q, hinting %v", h.r.Pending(), h.r.Hinting())
	}
	h.key("backspace")
	if !h.r.Hinting() || h.r.Pending() != "space" {
		t.Fatalf("after back: pending %q, hinting %v", h.r.Pending(), h.r.Hinting())
	}
	h.key("f")
	h.want("find")
	if h.r.Hinting() {
		t.Error("hinting with nothing pending")
	}

	// ? shows the hints at once.
	h.cmds = nil
	h.key("space", "?")
	h.want()
	if !h.r.Hinting() || h.r.Pending() != "space" {
		t.Fatalf("? didn't hint: pending %q, hinting %v", h.r.Pending(), h.r.Hinting())
	}
	h.key("esc")
	if h.r.Hinting() || h.r.Pending() != "" {
		t.Fatal("esc didn't end the wait")
	}

	// A binding on the keys pressed so far still runs when the wait ends.
	h.focus.Set("list")
	h.cmds = nil
	h.key("g", "?")
	h.timeout()
	h.want("go")

	// SetPending acts as though the keys were pressed. A click in a popup
	// uses it.
	h.cmds = h.cmds[:0]
	h.draw()
	if h.r.SetPending("space g") == nil || h.r.Pending() != "space g" {
		t.Fatalf("SetPending: pending %q", h.r.Pending())
	}
	h.key("s")
	h.want("deep")
	h.r.SetPending("space")
	h.r.SetPending("")
	if h.r.Pending() != "" {
		t.Error("SetPending(\"\") left keys pending")
	}

	// With a delay of zero, hints show at once.
	h.r.SetKeyHints(0)
	h.key("space")
	if !h.r.Hinting() {
		t.Error("no hints with no delay")
	}
	h.key("esc")
}

// TestKeySequenceKeysRebind checks that the sequence keys follow the
// keymap.
func TestKeySequenceKeysRebind(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"keys.back": {"ctrl+h"}})
	if err != nil {
		t.Fatal(err)
	}
	h := newKeyHarness(t, WithKeymap(km))
	h.layout = func() Child { return Column().ID("app").Keys(h.log.do(kbFind, "find")) }
	if got := h.r.SequenceKeys().Back.Keys; !slices.Equal(got, []string{"ctrl+h"}) {
		t.Fatalf("back keys %q", got)
	}
	h.key("space", "ctrl+h")
	if h.r.Pending() != "" {
		t.Errorf("ctrl+h didn't go back: pending %q", h.r.Pending())
	}
}

// TestKeyWhenShow checks bindings that work only some of the time, and
// bindings that are only listed.
func TestKeyWhenShow(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	selected := false
	h.layout = func() Child {
		return Column().ID("app").Keys(
			h.log.do(kbDel, "delete").When(func() bool { return selected }),
			key.Show(kbShow),
			h.log.do(key.New("test.off", "off", "o").WithDisabled(true), "off"),
			h.log.do(key.New("test.unbound", "unbound"), "unbound"),
		)
	}
	if h.key("d") || h.key("s") || h.key("o") {
		t.Error("an inactive, shown or disabled binding took its key")
	}
	h.want()
	selected = true
	h.key("d")
	h.want("delete")

	selected = false
	h.draw()
	got := h.r.Bindings()
	if len(got) == 0 || got[0].ID != "app" {
		t.Fatalf("Bindings = %+v", got)
	}
	// The inactive binding is listed as inactive. The disabled and unbound
	// ones aren't listed.
	bs := got[0].Bindings
	if bs[0].ID != "test.delete" || bs[0].Active || bs[1].ID != "test.show" || !bs[1].Active {
		t.Errorf("Bindings = %+v", bs)
	}
	for _, b := range bs {
		if b.ID == "test.off" || b.ID == "test.unbound" {
			t.Errorf("Bindings lists %s", b.ID)
		}
	}
}

// TestKeyRebind checks that a keymap rebinds a binding by ID wherever it is
// used, and that it rebinds the focus keys too.
func TestKeyRebind(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"test.down": {"n"}, "focus.next": {"ctrl+n"}})
	if err != nil {
		t.Fatal(err)
	}
	h := newKeyHarness(t, WithKeymap(km))
	h.layout = func() Child {
		return Column(
			Text("a").ID("a").Focusable().Keys(h.log.do(kbDown, "a.down")),
			Text("b").ID("b").Focusable().Keys(h.log.do(kbDown, "b.down")),
		)
	}
	h.focus.Set("a")
	if h.key("j") {
		t.Error("the default key of a rebound binding was used")
	}
	h.key("n")
	h.want("a.down")
	h.key("ctrl+n", "n")
	h.want("b.down")
	if !h.focus.Is("b") {
		t.Errorf("focus.next rebound didn't move the focus: %v", h.focus.Current())
	}

	// A later change to the map takes effect.
	if err = km.Bind("test.down", "m"); err != nil {
		t.Fatal(err)
	}
	h.key("m")
	h.want("b.down")
}

// TestKeyFocusKeys checks that tab moves the focus and enter presses the
// focused node, but only after the layout's bindings had their turn.
func TestKeyFocusKeys(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Text("a").ID("a").Focusable().On(on.Press(func() tea.Cmd { h.log = append(h.log, "a.press"); return nil })),
			Text("b").ID("b").Focusable().Keys(key.Do(key.New("test.indent", "indent", "tab"), func() tea.Cmd {
				h.log = append(h.log, "b.indent")
				return nil
			})),
		)
	}
	h.key("tab")
	if !h.focus.Is("a") {
		t.Fatalf("tab focused %v", h.focus.Current())
	}
	h.key("enter", "space")
	h.want("a.press", "a.press")
	h.key("tab", "tab")
	h.want("b.indent")
	if !h.focus.Is("b") {
		t.Errorf("a binding on tab didn't keep the focus: %v", h.focus.Current())
	}
	if h.key("enter") {
		t.Error("enter on a node without a Press handler was used")
	}

	h2 := newKeyHarness(t, WithFocusKeys(FocusKeyMap{Next: key.New("focus.next", "next", "down")}))
	h2.layout = func() Child { return Column(Text("a").ID("a").Focusable()) }
	if h2.key("tab") || !h2.key("down") || !h2.focus.Is("a") {
		t.Error("WithFocusKeys didn't replace the focus keys")
	}
}

// TestKeyBindings checks the bindings listed for help, by scope.
func TestKeyBindings(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := false
	h.layout = func() Child {
		list := Text("list").ID("list").Focusable().Keys(h.log.do(kbDown, "list.down"), h.log.do(kbGo, "go"))
		page := Column(list).ID("page").Keys(h.log.do(kbGo, "page.go"))
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("ok").ID("ok").Focusable()).ID("dialog").Modal().Keys(h.log.do(kbClose, "close")))
		}
		return Overlay(page, layers...).ID("app").Keys(h.log.do(kbQuit, "quit"), h.log.do(kbKill, "kill"), h.log.do(kbDown, "app.down"))
	}
	h.focus.Set("list")
	h.draw()
	got := h.r.Bindings()
	type row struct {
		scope    ID
		id       string
		shadowed bool
	}
	var rows []row
	for _, s := range got {
		for _, b := range s.Bindings {
			rows = append(rows, row{s.ID, b.ID, b.Shadowed})
		}
	}
	want := []row{
		{"list", "test.down", false},
		{"list", "test.go", false},
		{"page", "test.go", true},
		{"app", "test.quit", false},
		{"app", "test.kill", false},
		{"app", "test.down", true},
		{"app", "focus.next", false},
		{"app", "focus.prev", false},
	}
	if !slices.Equal(rows, want) {
		t.Errorf("Bindings =\n%v\nwant\n%v", rows, want)
	}

	// Past a modal layer, only priority bindings are listed.
	open = true
	h.focus.Push("dialog")
	h.draw()
	got = h.r.Bindings()
	if len(got) != 2 || got[0].ID != "dialog" || !got[0].Modal || got[1].ID != "app" ||
		len(got[1].Bindings) != 1 || got[1].Bindings[0].ID != "test.kill" {
		t.Errorf("Bindings with a dialog open = %+v", got)
	}
	if ids := []string{got[0].Bindings[0].ID, got[0].Bindings[1].ID}; ids[0] != "test.close" || ids[1] != "focus.next" {
		t.Errorf("the dialog's bindings = %v", ids)
	}
}

// TestKeyBindingsUnnamed checks how a node without an ID is listed when it
// takes keys wherever the focus is, such as a button with its own key. It
// doesn't get a scope of its own. It is listed, in layout order, with the
// nearest node around it that has an ID or is on the focus path.
func TestKeyBindingsUnnamed(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		run := func() tea.Cmd { return nil }
		bar := Row(
			Auto(Text("x")).Keys(key.Do(kbGo, run)),
			Auto(Text("y")).Keys(key.Do(kbTop, run)),
		).ID("bar")
		loose := Row(
			Auto(Text("z")).Keys(key.Do(kbClose, run)),
			Auto(Text("w")).Keys(key.Do(kbKill, run)),
		)
		list := Text("list").ID("list").Focusable().Keys(key.Do(kbDown, run))
		return Column(list, bar, loose).ID("app").Keys(key.Do(kbQuit, run))
	}
	h.focus.Set("list")
	h.draw()
	var got []string
	for _, s := range h.r.Bindings() {
		var ids []string
		for _, b := range s.Bindings {
			ids = append(ids, b.ID)
		}
		got = append(got, string(s.ID)+": "+strings.Join(ids, " "))
	}
	want := []string{
		"list: test.down",
		"bar: test.go test.top",
		"app: test.quit test.close test.kill focus.next focus.prev",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Bindings =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestKeyRun checks that Run runs bindings by ID, as a command palette does.
func TestKeyRun(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Text("a").ID("a").Focusable().Keys(h.log.do(kbDown, "a.down")),
			Text("b").ID("b").Focusable(),
		).ID("app").Keys(h.log.do(kbQuit, "quit"), key.Show(kbShow))
	}
	h.focus.Set("a")
	h.draw()
	if _, ok := h.r.Run("test.down"); !ok {
		t.Error("Run didn't run test.down")
	}
	if _, ok := h.r.Run("test.quit"); !ok {
		t.Error("Run didn't run test.quit")
	}
	h.want("a.down", "quit")
	if _, ok := h.r.Run("test.show"); ok {
		t.Error("Run ran a shown binding")
	}
	if _, ok := h.r.Run("focus.next"); !ok || !h.focus.Is("b") {
		t.Error("Run didn't move the focus")
	}
}

func TestFocusPath(t *testing.T) {
	t.Parallel()
	f := Solve(40, 10, Overlay(
		Column(Fill(Text("x").ID("x"))).ID("page"),
		Layer(Column(Text("ok").ID("ok")).ID("body")).ID("dialog").Modal(),
	).ID("app"))
	if got := f.FocusPath("x"); !slices.Equal(got, []ID{"x", "page", "app"}) {
		t.Errorf("FocusPath(x) = %v", got)
	}
	if got := f.FocusPath("ok"); !slices.Equal(got, []ID{"ok", "body", "dialog"}) {
		t.Errorf("FocusPath(ok) = %v", got)
	}
	if f.FocusPath("nope") != nil {
		t.Error("FocusPath of a node not in the frame")
	}
}

// TestKeyBindingsRedraw checks a layout that lists the bindings while
// it is laid out. The list must match the frame drawn, whatever changed
// the bindings.
func TestKeyBindingsRedraw(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := false
	draws := 0
	listed := func() string {
		var ids []string
		for _, s := range h.r.Bindings() {
			ids = append(ids, string(s.ID))
		}
		return strings.Join(ids, ",")
	}
	h.layout = func() Child {
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("ok").ID("ok").Focusable()).ID("dialog").Modal().Keys(h.log.do(kbClose, "close")))
		}
		help := LayoutFunc(func(Context) Child { draws++; return Text(listed()).ID("help") })
		return Overlay(Column(help), layers...).ID("app").Keys(h.log.do(kbQuit, "quit"))
	}
	frame := func() string {
		draws = 0
		return h.r.Render(40, 3, h.layout())
	}
	if got := frame(); !strings.HasPrefix(got, "app") || draws != 2 {
		t.Errorf("first frame = %q, %d draws", got, draws)
	}
	if got := frame(); !strings.HasPrefix(got, "app") || draws != 1 {
		t.Errorf("a frame with the same bindings = %q, %d draws", got, draws)
	}

	// The dialog opens without a key press, as a timer would open it.
	open = true
	if got := frame(); !strings.HasPrefix(got, "dialog") || draws != 2 {
		t.Errorf("with the dialog open = %q, %d draws", got, draws)
	}
	open = false
	if got := frame(); !strings.HasPrefix(got, "app") {
		t.Errorf("with the dialog closed = %q", got)
	}
}

// TestKeySequenceRevalidates checks that a sequence's fallback runs only if
// it still works when the wait ends. It also checks that a key pressed after
// a sequence is reported as unused when nothing takes it.
func TestKeySequenceRevalidates(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	active := true
	h.layout = func() Child {
		return Column().ID("app").Keys(
			h.log.do(kbTop, "top"),
			h.log.do(kbGo, "go").When(func() bool { return active }),
		)
	}
	h.key("g")
	active = false
	h.timeout()
	h.want()

	active = true
	h.key("g")
	if h.key("x") {
		t.Error("a key nothing takes after a sequence was used")
	}
	h.want("go")
}

// TestKeyRunsOnce checks that a priority binding that passes a key on runs
// only once, and that a sequence passed on goes to the node's next binding.
func TestKeyRunsOnce(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column().ID("app").Keys(
			key.Do(kbSave, func() tea.Cmd { h.log = append(h.log, "save"); return on.Pass }),
			key.Do(kbTop, func() tea.Cmd { h.log = append(h.log, "top1"); return on.Pass }),
			h.log.do(kbTop, "top2"),
		)
	}
	h.key("ctrl+s")
	h.want("save")
	h.key("g", "g")
	h.want("top1", "top2")
}

// TestKeyFocusKeysRouted checks that the focus keys can be sequences, and
// that Run only runs bindings that keys reach.
func TestKeyFocusKeysRouted(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"focus.next": {"g n"}})
	if err != nil {
		t.Fatal(err)
	}
	h := newKeyHarness(t, WithKeymap(km))
	open := false
	h.layout = func() Child {
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("ok").ID("ok").Focusable()).ID("dialog").Modal())
		}
		page := Column(
			Text("a").ID("a").Focusable().On(on.Press(func() tea.Cmd { h.log = append(h.log, "a.press"); return nil })),
			Text("b").ID("b").Focusable(),
		)
		return Overlay(page, layers...)
	}
	h.key("g", "n")
	if !h.focus.Is("a") {
		t.Fatalf("focus.next on g n focused %v", h.focus.Current())
	}

	open = true
	h.draw()
	if _, ok := h.r.Run("focus.press"); ok {
		t.Error("Run pressed a node behind a modal layer")
	}
	h.want()

	if err = km.Bind("focus.next"); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.r.Run("focus.next"); ok {
		t.Error("Run ran a focus key turned off")
	}
}

// TestKeyBindingsShadow checks which bindings are marked shadowed. A binding
// behind one that is only shown isn't. A binding behind the press of the
// focused node is.
func TestKeyBindingsShadow(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Text("a").ID("a").Focusable().On(on.Press(func() tea.Cmd { return nil })).Keys(key.Show(kbQuit)),
		).ID("app").Keys(h.log.do(kbQuit, "quit"), h.log.do(key.New("test.enter", "enter", "enter"), "enter"))
	}
	h.focus.Set("a")
	h.draw()
	shadowed := map[string]bool{}
	for _, s := range h.r.Bindings() {
		for _, b := range s.Bindings {
			shadowed[string(s.ID)+":"+b.ID] = b.Shadowed
		}
	}
	if shadowed["app:test.quit"] {
		t.Error("a shown binding shadowed the one that takes its key")
	}
	if !shadowed["app:test.enter"] || shadowed["a:focus.press"] {
		t.Errorf("enter on the app isn't shadowed by the press of the focused node: %v", shadowed)
	}
}

// TestKeysOnlyPassesMouse checks that a node with only key handlers, such as
// a transparent layer, doesn't keep the mouse from what is under it.
func TestKeysOnlyPassesMouse(t *testing.T) {
	t.Parallel()
	clicked := 0
	r := New()
	r.after = immediate
	r.Render(10, 3, Overlay(
		Text("base").ID("base").On(on.Click(func() tea.Cmd { clicked++; return nil })),
		Layer(Text("    ")).Transparent().Anchor(Start, Start).Keys(key.Show(kbQuit)),
	))
	r.ClickAt(1, 0)
	if clicked != 1 {
		t.Errorf("clicked %d times through a layer with only keys", clicked)
	}
}

// TestKeyBindingsShadowPrefix checks that a sequence is listed as shadowed
// when an earlier node takes its first key, because the sequence then
// never starts.
func TestKeyBindingsShadowPrefix(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(Text("a").ID("a").Focusable().Keys(h.log.do(kbGo, "go"))).ID("app").Keys(h.log.do(kbTop, "top"))
	}
	h.focus.Set("a")
	h.draw()
	got := h.r.Bindings()
	if len(got) < 2 || got[1].ID != "app" || !got[1].Bindings[0].Shadowed {
		t.Errorf("g g on the app isn't shadowed by g on the focused node: %+v", got)
	}
	h.key("g", "g")
	h.want("go", "go")
}

// TestKeyPressFollowsFocus checks that the focused node isn't pressed when
// an earlier handler moved the focus away from it.
func TestKeyPressFollowsFocus(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Text("a").ID("a").Focusable().On(on.Press(func() tea.Cmd { h.log = append(h.log, "a.press"); return nil })).
				Keys(key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) { h.focus.Set("b"); return nil, false })),
			Text("b").ID("b").Focusable().On(on.Press(func() tea.Cmd { h.log = append(h.log, "b.press"); return nil })),
		)
	}
	h.focus.Set("a")
	h.key("enter")
	h.want()
}

// TestCheckKeys checks that drawing a frame fails the test when a node binds
// one key twice.
func TestCheckKeys(t *testing.T) {
	t.Parallel()
	defer func() {
		if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), `"list" binds "j"`) {
			t.Errorf("recovered %v", r)
		}
	}()
	run := func() tea.Cmd { return nil }
	New().Render(10, 2, Text("list").ID("list").Keys(key.Do(kbDown, run), key.Do(key.New("test.next", "next", "j"), run)))
}

// TestKeyUnfocusable checks a node that can't take focus and isn't inside
// one that can. It takes keys wherever the focus is, before the nodes
// around it do. While a modal layer is open, only such nodes inside the
// layer take keys.
func TestKeyUnfocusable(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := false
	h.layout = func() Child {
		table := Column(Text("table")).ID("table").Keys(h.log.do(kbDown, "table.down"))
		panel := Column(
			Text("input").ID("input").Focusable(),
			Column(Text("inner")).ID("inner").Keys(h.log.do(kbDel, "inner.delete")),
		).ID("panel").Focusable()
		page := Column(table, panel, Text("other").ID("other").Focusable()).ID("app").Keys(
			h.log.do(kbDown, "app.down"), h.log.do(kbQuit, "quit"),
		)
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("ok").ID("ok").Focusable()).ID("dialog").Modal().Keys(h.log.do(kbClose, "close")))
		}
		return Overlay(page, layers...)
	}

	// The table takes j before the app does, both with nothing focused and
	// with the focus elsewhere.
	h.key("j", "q")
	h.want("table.down", "quit")
	h.focus.Set("other")
	h.key("j")
	h.want("table.down")

	// A node inside a focusable node takes keys only while the focus is in
	// that focusable node.
	h.key("d")
	h.want()
	h.focus.Set("input")
	h.key("d")
	h.want("inner.delete")

	// Behind a modal layer, the table takes no keys.
	open = true
	h.focus.Push("dialog")
	h.key("j", "esc")
	h.want("close")

	open = false
	h.focus.Pop()
	h.draw()
	var ids []ID
	for _, s := range h.r.Bindings() {
		ids = append(ids, s.ID)
	}
	if !slices.Contains(ids, "table") || !slices.Contains(ids, "inner") {
		t.Errorf("Bindings scopes = %v", ids)
	}
}

// TestKeyMuted checks a box with [BoxNode.MuteKeys]. What is in it takes keys
// only while the focus is in it too, and takes the mouse either way.
func TestKeyMuted(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	cursor := 0
	clicked := ""
	h.layout = func() Child {
		var rows []Child
		for i, name := range []string{"a", "b"} {
			row := Row(
				Text("x").Keys(h.log.do(kbDel, name+".delete")).On(on.Click(func() tea.Cmd { clicked = name; return nil })),
				Text("in").ID(ID(name)).Focusable(),
			)
			rows = append(rows, Box(lipgloss.NewStyle(), row).MuteKeys(i != cursor).Keys(h.log.do(kbClose, name+".close")))
		}
		return Column(rows...).ID("list").Focusable()
	}

	h.focus.Set("list")
	h.key("d", "esc")
	h.want("a.delete", "a.close")
	cursor = 1
	h.draw()
	h.key("d", "esc")
	h.want("b.delete", "b.close")
	listed := 0
	for _, s := range h.r.Bindings() {
		for _, b := range s.Bindings {
			if b.ID == kbDel.ID {
				listed++
			}
		}
	}
	if listed != 1 {
		t.Errorf("Bindings lists the key %d times, want 1", listed)
	}

	// With the focus in a muted box, what is in it takes keys, before the row
	// under the cursor does.
	h.focus.Set("a")
	h.key("d", "esc")
	h.want("a.delete", "a.close")

	h.r.Update(tea.MouseClickMsg{Button: tea.MouseLeft})
	h.r.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft})
	if clicked != "a" {
		t.Errorf("clicked %q, want the muted a", clicked)
	}
}

// TestFrameKeysIn checks that [Frame.KeysIn] returns what [Root.Key] gives keys to
// inside a focused node, innermost first, without the node's own.
func TestFrameKeysIn(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	h.layout = func() Child {
		return Column(
			Column(
				Box(lipgloss.NewStyle(), Text("a").Keys(h.log.do(kbDel, "a"))).Keys(h.log.do(kbDel, "around a")),
				Box(lipgloss.NewStyle(), Text("b").Keys(h.log.do(kbDel, "muted"))).MuteKeys(true),
				Row(Text("c").Keys(h.log.do(kbDel, "in a focusable"))).ID("field").Focusable(),
			).ID("list").Focusable().Keys(h.log.do(kbDel, "own")),
			Text("d").Keys(h.log.do(kbDel, "outside")),
		)
	}
	h.draw()
	f := h.r.Frame()
	for _, k := range f.KeysIn("list") {
		k.Run()
	}
	h.want("a", "around a")
	if hs := f.KeysIn("nowhere"); hs != nil {
		t.Errorf("KeysIn of no node = %v", hs)
	}
}

// TestKeyFuncKeepsCommand checks that the command of a raw handler still
// runs when the handler didn't use the key and the key went on.
func TestKeyFuncKeepsCommand(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	blink := func() tea.Msg { return "blink" }
	h.layout = func() Child {
		return Column(
			Text("input").ID("input").Focusable().Keys(key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) { return blink, false })),
		).ID("app").Keys(h.log.do(kbQuit, "quit"))
	}
	h.focus.Set("input")
	h.draw()
	cmd, used := h.r.Key(keyPress("q"))
	h.want("quit")
	if !used || cmd == nil || cmd() != "blink" {
		t.Errorf("Key = %v, %v: the input's command was dropped", cmd, used)
	}
	cmd, used = h.r.Key(keyPress("x"))
	if used || cmd == nil || cmd() != "blink" {
		t.Errorf("Key of an unused key = %v, %v: the input's command was dropped", cmd, used)
	}
}

// TestKeyUnfocusableOrder checks that a node with keys inside the focused
// node doesn't stop enter from pressing the focused node. It also checks
// that a popup that captures every key takes keys before the focused node
// beside it.
func TestKeyUnfocusableOrder(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := false
	h.layout = func() Child {
		button := Column(Text("label").ID("label").Keys(h.log.do(kbShow, "label.show"))).
			ID("button").Focusable().On(on.Press(func() tea.Cmd { h.log = append(h.log, "press"); return nil }))
		input := Text("input").ID("input").Focusable().Keys(h.log.typed("input"))
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("menu")).ID("menu").Keys(key.Captures(key.CaptureAll), h.log.do(kbClose, "menu.close")))
		}
		return Overlay(Column(button, input), layers...)
	}
	h.focus.Set("button")
	h.key("enter")
	h.want("press")

	h.focus.Set("input")
	open = true
	h.key("esc")
	h.want("menu.close")
}

// TestKeyCaptureAllOverText checks that a popup that captures every key takes
// text before the text input with the focus, which is beside it. What the popup
// doesn't use is typed, rather than going to priority bindings.
func TestKeyCaptureAllOverText(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := false
	h.layout = func() Child {
		input := Text("input").ID("input").Focusable().Keys(key.Captures(key.CaptureText), h.log.typed("input"))
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("menu")).ID("menu").Keys(key.Captures(key.CaptureAll), h.log.do(kbQuit, "menu.quit")))
		}
		return Overlay(input, layers...).ID("app").Keys(h.log.do(kbHelp, "help"), h.log.do(kbSave, "save"))
	}
	h.focus.Set("input")
	h.key("q")
	h.want("input:q")

	open = true
	h.key("q", "?", "ctrl+s")
	h.want("menu.quit", "input:?", "save")

	// Help lists the same: q is the menu's, and ? is typed.
	shadowed := map[string]bool{}
	for _, s := range h.r.Bindings() {
		for _, b := range s.Bindings {
			shadowed[b.ID] = b.Shadowed
		}
	}
	if shadowed[kbQuit.ID] || !shadowed[kbHelp.ID] {
		t.Errorf("shadowed %v, want only help", shadowed)
	}
}

// TestKeyCaptureAllOnTop checks that of two nodes that capture every key, the
// one on top takes it first, also if the other has the focus. What it doesn't
// use goes on to the other.
func TestKeyCaptureAllOnTop(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := false
	h.layout = func() Child {
		terminal := Text("terminal").ID("terminal").Focusable().Keys(key.Captures(key.CaptureAll), h.log.typed("terminal"))
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("menu")).ID("menu").Keys(key.Captures(key.CaptureAll), h.log.do(kbQuit, "menu.quit")))
		}
		return Overlay(terminal, layers...).ID("app").Keys(h.log.do(kbQuit, "quit"))
	}
	h.focus.Set("terminal")
	h.key("q")
	h.want("terminal:q")

	open = true
	h.key("q", "x")
	h.want("menu.quit", "terminal:x")
}

// TestKeyRunMatchesRoot checks that key.Run gives a key to the handlers of
// one node as Root.Key does. It covers priority bindings with and without a
// capture, passed keys, inactive and shown bindings, and the commands of raw
// handlers that don't use the key.
func TestKeyRunMatchesRoot(t *testing.T) {
	t.Parallel()
	var log keyLog
	note := func(s string) tea.Cmd {
		return func() tea.Msg { log = append(log, s); return nil }
	}
	b := func(id string, keys ...string) key.Binding { return key.New(id, id, keys...) }
	// A node may bind a key twice only if one of the bindings has a When.
	always := func() bool { return true }
	sets := map[string]func() []key.Handler{
		"priority": func() []key.Handler {
			return []key.Handler{
				log.do(b("a", "x"), "a"),
				log.do(b("p", "x", "y").WithPriority(), "p").When(always),
				log.do(b("s", "g g", "z"), "s"),
				log.do(b("w", " q "), "w"), // a single key, because Root.Key splits it at the spaces
			}
		},
		"capture text": func() []key.Handler {
			return []key.Handler{
				key.Captures(key.CaptureText),
				log.typed("type"),
				log.do(b("p", "x", "ctrl+s").WithPriority(), "p"),
			}
		},
		"capture all": func() []key.Handler {
			return []key.Handler{
				key.Captures(key.CaptureAll),
				log.do(b("a", "ctrl+s"), "a"),
				log.do(b("p", "ctrl+s").WithPriority(), "p").When(always),
			}
		},
		"pass and when": func() []key.Handler {
			return []key.Handler{
				key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) { return note("blink"), false }),
				key.Show(b("show", "x")),
				log.do(b("off", "x"), "off").When(func() bool { return false }),
				key.Do(b("pass", "x"), func() tea.Cmd { log = append(log, "pass"); return on.Pass }).When(always),
				log.do(b("last", "x"), "last"),
			}
		},
	}
	run := func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		if batch, ok := cmd().(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					c()
				}
			}
		}
	}
	for name, hs := range sets {
		// "g" is left out, because it starts "g g". Root.Key keeps it for
		// the next key. key.Run keeps nothing, so it leaves the key unused.
		for _, k := range []string{"x", "y", "z", "ctrl+s", "q"} {
			r := New()
			r.Render(20, 2, Text("node").Keys(hs()...))
			cmd, rootUsed := r.Key(keyPress(k))
			run(cmd)
			want := log.take()

			cmd, used := key.Run(keyPress(k), hs()...)
			run(cmd)
			got := log.take()
			if used != rootUsed || !slices.Equal(got, want) {
				t.Errorf("%s, %q: key.Run ran %q (used %v), Root.Key %q (used %v)", name, k, got, used, want, rootUsed)
			}
		}
	}
	if _, used := key.Run(keyPress("g"), sets["priority"]()...); used {
		t.Error("key.Run took the first key of a sequence")
	}
}

// TestKeyBindingsShadowText checks bindings on plain text while the focused
// node captures text. Bindings outside that node are listed as shadowed,
// because their keys type instead. Bindings on chords and the node's own
// bindings aren't.
func TestKeyBindingsShadowText(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	field := key.New("test.field", "clear", "?")
	h.layout = func() Child {
		return Column(
			Text("input").ID("in").Focusable().Keys(
				h.log.do(field, "field"),
				key.Captures(key.CaptureText),
				h.log.typed("type"),
			),
		).ID("app").Keys(
			h.log.do(kbQuit, "quit"),
			h.log.do(key.New("test.space", "space", "space"), "space"),
			h.log.do(key.New("test.save", "save", "ctrl+s"), "save"),
			h.log.do(key.New("test.mixed", "mixed", "x", "f2"), "mixed"),
			h.log.do(key.New("test.leader", "leader", "space f"), "leader"),
			h.log.do(key.New("test.chord", "chord", "ctrl+x f"), "chord"),
			h.log.do(key.New("test.both", "both", "Q", "ctrl+q").WithHelp("Q"), "both"),
		)
	}
	shadowed := func() map[string]bool {
		h.draw()
		out := map[string]bool{}
		for _, s := range h.r.Bindings() {
			for _, b := range s.Bindings {
				out[b.ID] = b.Shadowed
			}
		}
		return out
	}

	h.focus.Set("in")
	got := shadowed()
	want := map[string]bool{"test.field": false, "test.quit": true, "test.space": true, "test.save": false, "test.mixed": false, "test.leader": true, "test.chord": false}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("focused on the input, %s shadowed %v, want %v", id, got[id], w)
		}
	}
	for _, s := range h.r.Bindings() {
		for _, b := range s.Bindings {
			if b.ID == "test.both" && (b.Shadowed || !slices.Equal(b.Keys, []string{"ctrl+q"}) || b.Help != "") {
				t.Errorf("a binding whose q types is listed by %v, help %q, shadowed %v, want ctrl+q alone", b.Keys, b.Help, b.Shadowed)
			}
		}
	}
	h.key("q")
	if log := h.log.take(); !slices.Equal(log, []string{"type:q"}) {
		t.Errorf("q, listed shadowed, ran %v rather than typing", log)
	}

	// When it isn't focused, the input captures nothing.
	h.focus.Set("")
	if shadowed()["test.quit"] {
		t.Error("q is shadowed with the input unfocused")
	}
}

// TestKeyTextBesideButton checks that a field that's typed into without having
// the focus itself, such as the open filter of a focused list, takes letters
// before the keys of a button drawn after it, and that the button's key is
// listed as shadowed. Chords still go to the button, and a button that has the
// focus is pressed by its own letter.
func TestKeyTextBesideButton(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := true
	h.layout = func() Child {
		return Column(
			Text("filter").Keys(key.Captures(key.CaptureText).When(func() bool { return open }), h.log.typed("type")),
			Text("focused").ID("focused").Focusable().Keys(h.log.do(key.New("test.press", "press", "space"), "press")),
			Text("clear").Keys(
				h.log.do(key.New("test.clear", "clear", "x"), "clear"),
				h.log.do(key.New("test.clear-all", "clear all", "ctrl+x"), "clear all"),
			),
		).ID("list").Focusable().Keys(h.log.do(kbQuit, "quit"))
	}
	listed := func(id string) bool {
		h.draw()
		for _, s := range h.r.Bindings() {
			for _, b := range s.Bindings {
				if b.ID == id {
					return !b.Shadowed
				}
			}
		}
		return false
	}

	h.focus.Set("list")
	if listed("test.clear") {
		t.Error("the button's letter is listed while it's typed")
	}
	h.key("x", "q", "ctrl+x")
	h.want("type:x", "type:q", "clear all")

	h.focus.Set("focused")
	if !listed("test.press") {
		t.Error("the focused button's key is listed as shadowed")
	}
	h.key("space", "x")
	h.want("press", "type:x")

	h.focus.Set("list")
	open = false
	if !listed("test.clear") {
		t.Error("the button's letter isn't listed with the filter closed")
	}
	h.key("x")
	h.want("clear")
}

// TestKeyBindingsTextOrder checks that a letter bound more than once is listed
// for the binding that runs, while a node captures text.
func TestKeyBindingsTextOrder(t *testing.T) {
	t.Parallel()
	bind := func(h *keyHarness, id string) key.Handler { return h.log.do(key.New(id, id, "x"), id) }
	typing := key.Captures(key.CaptureText)
	for name, tt := range map[string]struct {
		layout func(h *keyHarness) Child
		runs   string // what x does
		listed []string
	}{
		"the field's own": {
			func(h *keyHarness) Child {
				return Column(Text("field").Keys(typing, bind(h, "t.field")), Text("button").Keys(bind(h, "t.button"))).ID("in").Focusable()
			},
			"t.field",
			[]string{"t.field"},
		},
		"a menu with a field": {
			func(h *keyHarness) Child {
				return Column(
					Text("focused").ID("in").Focusable().Keys(bind(h, "t.focused")),
					Column(Text("field").Keys(typing, h.log.typed("type"))).Keys(key.Captures(key.CaptureAll)),
				)
			},
			"type:x", nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newKeyHarness(t)
			h.layout = func() Child { return tt.layout(h) }
			h.focus.Set("in")
			h.key("x")
			h.want(tt.runs)
			var listed []string
			for _, s := range h.r.Bindings() {
				for _, b := range s.Bindings {
					if slices.Equal(b.Keys, []string{"x"}) && !b.Shadowed {
						listed = append(listed, b.ID)
					}
				}
			}
			if !slices.Equal(listed, tt.listed) {
				t.Errorf("x is listed for %q, want %q", listed, tt.listed)
			}
		})
	}
}

// TestKeyBindingsSwallow checks that a key.Swallow takes the keys of the
// bindings after it, in the order keys go, and that those are listed as
// shadowed. Priority bindings come before it and still work.
func TestKeyBindingsSwallow(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	cancel := key.New("test.cancel", "cancel", "esc")
	swallowing := true
	h.layout = func() Child {
		return Column(
			Text("search").ID("in").Focusable().Keys(
				h.log.do(cancel, "cancel"),
				key.Swallow().When(func() bool { return swallowing }),
				h.log.do(key.New("test.after", "after", "f3"), "after"),
			),
		).ID("app").Keys(
			h.log.do(kbQuit, "quit"),
			h.log.do(key.New("test.save", "save", "ctrl+s").WithPriority(), "save"),
			h.log.do(key.New("test.off", "off", "f4"), "off").When(func() bool { return false }),
		)
	}
	shadowed := func() map[string]bool {
		h.draw()
		out := map[string]bool{}
		for _, s := range h.r.Bindings() {
			for _, b := range s.Bindings {
				out[b.ID] = b.Shadowed
			}
		}
		return out
	}

	h.focus.Set("in")
	got := shadowed()
	want := map[string]bool{"test.cancel": false, "test.after": true, "test.quit": true, "test.save": false, "focus.next": true, "test.off": false}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s shadowed %v, want %v", id, got[id], w)
		}
	}
	h.key("q")
	h.key("f3")
	h.key("ctrl+s")
	h.key("esc")
	if log := h.log.take(); !slices.Equal(log, []string{"save", "cancel"}) {
		t.Errorf("ran %v, want the priority binding and the one before the swallow", log)
	}

	// While the swallow is off, it takes nothing.
	swallowing = false
	if shadowed()["test.quit"] {
		t.Error("q is shadowed by a swallow that's off")
	}
	h.key("q")
	if log := h.log.take(); !slices.Equal(log, []string{"quit"}) {
		t.Errorf("with the swallow off, q ran %v", log)
	}
}

// TestRunNext checks that RunNext runs a binding when Root.Update gets its
// message, in the frame drawn by then.
func TestRunNext(t *testing.T) {
	t.Parallel()
	h := newKeyHarness(t)
	open := true
	h.layout = func() Child {
		var layers []LayerNode
		if open {
			layers = append(layers, Layer(Text("dialog")).Modal())
		}
		return Overlay(Text("page"), layers...).ID("app").Keys(h.log.do(kbQuit, "quit"))
	}
	h.draw()
	if _, ran := h.r.Run(kbQuit.ID); ran {
		t.Fatal("Run reached a binding under a modal layer")
	}
	msg := h.r.RunNext(kbQuit.ID)()
	open = false
	h.draw()
	h.r.Update(msg)
	if log := h.log.take(); !slices.Equal(log, []string{"quit"}) {
		t.Fatalf("RunNext ran %v, want quit", log)
	}
	// A root ignores the message of another root.
	New().Update(msg)
	if log := h.log.take(); len(log) > 0 {
		t.Fatalf("another root ran %v", log)
	}
}
