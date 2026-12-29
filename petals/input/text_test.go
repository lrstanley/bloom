// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// textHarness draws a text input w cells wide with a root, and passes it
// messages the way a program does.
type textHarness struct {
	t   *testing.T
	r   *bloom.Root
	in  *Text
	w   int
	out string // the last frame drawn, without styles
}

func newTextHarness(t *testing.T, in *Text, w int) *textHarness {
	t.Helper()
	hs := &textHarness{t: t, r: bloom.New(bloom.WithClickDelay(false)), in: in.Styles(plain()), w: w}
	hs.draw()
	return hs
}

func (hs *textHarness) draw() {
	hs.out = screen(hs.r.ViewSize(hs.w, 3, hs.in))
}

// send gives each message to the root and then to the input's Update, as a
// program does, and draws after each. The root routes the key presses, which
// Update ignores.
func (hs *textHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		hs.r.Update(msg)
		hs.in.Update(msg, hs.r.Frame())
		hs.draw()
	}
}

func (hs *textHarness) typed(s string) {
	for _, r := range s {
		hs.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (hs *textHarness) want(want string) {
	hs.t.Helper()
	if hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

func TestTextTypingAndCursor(t *testing.T) {
	in := NewText().Placeholder("path")
	in.Blur()
	hs := newTextHarness(t, in, 20)
	hs.want(" path")
	in.Focus()
	hs.draw()
	hs.want(" _ath") // the cursor is on the placeholder's first cell
	hs.typed("kv/app")
	hs.want(" kv/app_")
	hs.send(left, left, shiftLeft, shiftLeft)
	hs.want(" kv_app")
	if got, ok := hs.r.Selection(); !ok || got != "/a" {
		t.Fatalf("the root sees the input's selection: %q, %v", got, ok)
	}
}

func TestTextUnfocusedIgnoresKeys(t *testing.T) {
	in := NewText()
	in.Blur()
	hs := newTextHarness(t, in, 20)
	if _, used := in.HandleKey(tea.KeyPressMsg{Code: 'a', Text: "a"}, hs.r.Frame()); used {
		t.Fatal("a blurred input took a key")
	}
	if _, used := in.Update(tea.PasteMsg{Content: "a"}, hs.r.Frame()); used {
		t.Fatal("a blurred input took a paste")
	}
	if _, used := hs.r.Key(tea.KeyPressMsg{Code: 'a', Text: "a"}); used || in.Value() != "" {
		t.Fatal("a blurred input took a key through Root.Key")
	}
}

func TestTextScrolling(t *testing.T) {
	in := NewText()
	hs := newTextHarness(t, in, 10) // 8 cells inside the padding, with the last kept for the caret
	hs.typed("abcdefghijkl")
	hs.want(" fghijkl_")
	hs.send(home)
	hs.want(" _bcdefg")
	// Moving right doesn't scroll while the caret stays in sight.
	hs.send(right, right)
	hs.want(" ab_defg")
	// When the program sets the value, its end is in sight in the next frame.
	in.SetValue("0123456789")
	hs.draw()
	hs.want(" 3456789_")
}

func TestTextPaste(t *testing.T) {
	in := NewText().Limit(12)
	hs := newTextHarness(t, in, 30)
	hs.send(tea.PasteMsg{Content: "\x1b[1mone\x1b[0m\r\ntwo\tthree\n"})
	if got, want := in.Value(), "one two thre"; got != want {
		t.Fatalf("pasted %q, want %q", got, want)
	}
	hs.want(" one two thre_")
}

func TestTextGhost(t *testing.T) {
	in := NewText().Suggest(Complete("kv/payments/api", "kv/payments/db"))
	hs := newTextHarness(t, in, 30)
	hs.typed("kv/pay")
	hs.want(" kv/pay_~~~~~~~~")
	hs.send(tab)
	hs.want(" kv/payments/api_")

	// Right accepts the ghost text only at the end of the value. Elsewhere, it
	// moves the caret.
	in.SetValue("")
	hs.typed("kv/payments/d")
	hs.want(" kv/payments/d_")
	hs.send(left)
	hs.want(" kv/payments/_") // no ghost text away from the end
	hs.send(right)
	hs.want(" kv/payments/d_")
	hs.send(right)
	hs.want(" kv/payments/db_")

	// Tab without ghost text is left to the program, for example to move the
	// focus.
	if _, used := in.HandleKey(tab, hs.r.Frame()); used {
		t.Fatal("tab without ghost text must reach the owner")
	}
}

// TestTextClickGhost checks that a click on the ghost text accepts it.
func TestTextClickGhost(t *testing.T) {
	in := NewText().Suggest(Complete("deploy/api"))
	hs := newTextHarness(t, in, 30)
	hs.typed("dep")
	hs.r.ClickAt(8, 0)
	hs.draw()
	if got := in.Value(); got != "deploy/api" {
		t.Fatalf("got %q", got)
	}
}

func TestTextChangeAndSubmit(t *testing.T) {
	in := NewText().SetID("name")
	hs := newTextHarness(t, in, 20)
	cmd, _ := hs.r.Key(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := run(cmd); len(got) != 1 || got[0] != (ChangeMsg{ID: "name", Value: "a"}) {
		t.Fatalf("typing sent %v", got)
	}
	hs.r.Key(left)
	cmd, _ = hs.r.Key(left)
	if got := run(cmd); len(got) != 0 {
		t.Fatalf("moving the caret sent %v", got)
	}
	cmd, _ = hs.r.Key(enter)
	if got := run(cmd); len(got) != 1 || got[0] != (SubmitMsg{ID: "name", Value: "a"}) {
		t.Fatalf("enter sent %v", got)
	}

	var changed []string
	in.OnChange(func(msg ChangeMsg) tea.Cmd { changed = append(changed, msg.Value); return nil })
	hs.typed("b")
	if strings.Join(changed, ",") != "ba" {
		t.Fatalf("OnChange saw %v", changed)
	}
}

func TestTextValidation(t *testing.T) {
	var submitted []string
	var focus bloom.Focus
	in := NewText().SetID("port").FocusFrom(&focus).Required(true).
		Validate(func(v string) error {
			if len(v) > 3 {
				return errors.New("too long")
			}
			return nil
		}).
		OnSubmit(func(msg SubmitMsg) tea.Cmd { submitted = append(submitted, msg.Value); return nil })
	focus.Set("port")
	hs := newTextHarness(t, in, 20)
	hs.r = bloom.New(bloom.WithFocus(&focus))
	hs.draw()

	hs.typed("1234")
	if in.Err() == nil || in.ShowsErr() {
		t.Fatalf("the error is known but not shown while typing: %v, shown %v", in.Err(), in.ShowsErr())
	}
	hs.want(" 1234_")

	// The error shows once the focus leaves, with the mark at the end of the
	// field and the text under it.
	focus.Set("elsewhere")
	hs.draw()
	hs.want(" 1234             ✗\ntoo long")

	// Once the focus is back, the error stays until the value is valid.
	focus.Set("port")
	hs.typed("5")
	hs.want(" 12345_           ✗\ntoo long")
	hs.send(enter)
	if len(submitted) != 0 {
		t.Fatalf("submitted an invalid value: %v", submitted)
	}
	hs.send(home, tea.KeyPressMsg{Code: tea.KeyDelete}, tea.KeyPressMsg{Code: tea.KeyDelete})
	hs.want(" _45")
	hs.send(enter)
	if strings.Join(submitted, ",") != "345" {
		t.Fatalf("submitted %v", submitted)
	}

	// A blank value is an error in a required input, and enter shows it.
	in.SetValue("")
	if !errors.Is(in.Err(), ErrRequired) {
		t.Fatalf("got %v", in.Err())
	}
	hs.send(enter)
	hs.want(" _                ✗\nrequired")
}

func TestTextSetErrSurvivesSubmit(t *testing.T) {
	var submitted int
	in := NewText().SetValue("taken").
		OnSubmit(func(SubmitMsg) tea.Cmd { submitted++; return nil })
	hs := newTextHarness(t, in, 20)
	in.SetErr(errors.New("name taken"))
	in.Required(true) // validating again keeps the error, because the value didn't change
	in.Editor().SelectAll()
	hs.send(tea.PasteMsg{Content: "taken"}) // pasting the same value keeps the error too
	hs.send(enter)
	if submitted != 0 || in.Err() == nil {
		t.Fatalf("a value SetErr turned away was submitted: %d, err %v", submitted, in.Err())
	}
	hs.typed("x")
	hs.send(enter)
	if submitted != 1 {
		t.Fatal("an edit must clear SetErr's error")
	}
	in.SetErr(errors.New("name taken"))
	in.SetValue(in.Value())
	if in.Err() != nil {
		t.Fatal("SetValue must clear SetErr's error, even with the same value")
	}
}

func TestTextRestrictAndPattern(t *testing.T) {
	in := NewText().Restrict(unicode.IsDigit).Limit(4).Counter(true)
	hs := newTextHarness(t, in, 20)
	hs.typed("1a2b3c4d5")
	hs.want(" 1234_          4/4")

	in = NewText().Pattern(regexp.MustCompile(`^[a-z-]*$`))
	hs = newTextHarness(t, in, 20)
	hs.typed("Api Gw")
	hs.want(" piw_")
}

func TestTextClear(t *testing.T) {
	in := NewText().Clearable(true).SetValue("feat/petals")
	hs := newTextHarness(t, in, 20)
	hs.want(" feat/petals_     ×")
	hs.r.ClickAt(18, 0)
	hs.draw()
	hs.want(" _")
	hs.send(ctrlZ)
	hs.want(" feat/petals_     ×")
	hs.send(esc)
	hs.want(" _")
	// With nothing to clear, esc is left to the program, for example to close a
	// dialog.
	if _, used := in.HandleKey(esc, hs.r.Frame()); used {
		t.Fatal("esc in an empty input must reach the owner")
	}
}

func TestTextKeys(t *testing.T) {
	var done []string
	b := func(id string, keys ...string) key.Binding { return key.New(id, id, keys...) }
	km := DefaultTextKeyMap()
	km.Submit = km.Submit.WithDisabled(true)
	in := NewText().Clearable(true).KeyMap(km).Keys(
		key.Do(b("test.done", "esc", "enter"), func() tea.Cmd { done = append(done, "done"); return nil }),
		key.Do(b("test.q", "q"), func() tea.Cmd { done = append(done, "q"); return nil }),
	)
	hs := newTextHarness(t, in, 20)
	// The input types a letter before the added handlers get it, and esc clears
	// the value before it reaches them.
	hs.typed("q")
	hs.send(esc)
	hs.want(" _")
	hs.send(esc, enter)
	if !slices.Equal(done, []string{"done", "done"}) {
		t.Fatalf("the input's own keys must come first, got %q", done)
	}
	// HandleKey, for a program that routes keys itself, runs them too.
	if _, used := in.HandleKey(esc, hs.r.Frame()); !used || len(done) != 3 {
		t.Fatal("HandleKey must give keys to the added handlers")
	}
	// They run only while the input has focus.
	in.Blur()
	hs.draw()
	hs.send(esc)
	if len(done) != 3 {
		t.Fatal("the added handlers must not take keys without focus")
	}
}

// TestTextIntercept checks that handlers from Intercept come before the
// input's own. One takes a letter the input would type, but only while its
// When holds.
func TestTextIntercept(t *testing.T) {
	closed := 0
	in := NewText()
	in.Intercept(key.Do(key.New("test.close", "close", "?"), func() tea.Cmd { closed++; return nil }).
		When(func() bool { return in.Value() == "" }))
	hs := newTextHarness(t, in, 20)
	hs.typed("?")
	if closed != 1 || in.Value() != "" {
		t.Fatalf("? on an empty input: closed %d, value %q", closed, in.Value())
	}
	hs.typed("a?")
	if closed != 1 || in.Value() != "a?" {
		t.Fatalf("? after text: closed %d, value %q", closed, in.Value())
	}
}

func TestTextMouse(t *testing.T) {
	var focus bloom.Focus
	in := NewText().SetID("path").FocusFrom(&focus).SetValue("secret/team-a")
	hs := newTextHarness(t, in, 20)
	hs.r = bloom.New(bloom.WithClickDelay(false), bloom.WithFocus(&focus))
	hs.draw()
	hs.r.ClickAt(4, 0) // over the "r" of secret, after one cell of padding and "sec"
	hs.draw()
	if !in.Focused() {
		t.Fatal("a click must focus the input")
	}
	hs.want(" sec_et/team-a")

	// Drag from the first "t" of "team" to the end.
	hs.send(
		tea.MouseClickMsg{X: 8, Y: 0, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 14, Y: 0, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 14, Y: 0, Button: tea.MouseLeft},
	)
	if got := in.Editor().SelectedText(); got != "team-a" {
		t.Fatalf("dragged over %q", got)
	}
}

// TestTextClickPlaceholder checks that a click on the placeholder reaches
// the text under it.
func TestTextClickPlaceholder(t *testing.T) {
	in := NewText().Placeholder("e.g. team-a/app")
	in.Blur()
	hs := newTextHarness(t, in, 20)
	hs.r.ClickAt(5, 0)
	hs.draw()
	if !in.Focused() {
		t.Fatal("a click on the placeholder didn't focus the input")
	}
	hs.want(" _.g. team-a/app")
}

func TestTextWideGraphemes(t *testing.T) {
	in := NewText().SetValue("日本語")
	hs := newTextHarness(t, in, 20)
	hs.r.ClickAt(4, 0) // the right half of 本
	hs.draw()
	if got := in.Editor().Cursor().Col; got != len("日") {
		t.Fatalf("a click goes before the character under it: %d", got)
	}
}

func TestTextDisabled(t *testing.T) {
	in := NewText().SetValue("fixed").Disabled(true)
	in.Focus()
	if in.Focused() {
		t.Fatal("a disabled input took focus")
	}
	hs := newTextHarness(t, in, 20)
	hs.r.ClickAt(3, 0)
	hs.send(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if in.Focused() || in.Value() != "fixed" {
		t.Fatalf("a disabled input was focused or edited: %q", in.Value())
	}
}

// TestTextCapturesText checks that a letter bound around the input is typed
// and doesn't run its binding, while a chord still runs its own.
func TestTextCapturesText(t *testing.T) {
	in := NewText()
	quit := key.New("app.quit", "quit", "q", "ctrl+q").WithPriority()
	quits := 0
	layout := bloom.Column(in).Keys(key.Do(quit, func() tea.Cmd { quits++; return nil }))
	r := bloom.New()
	r.Render(20, 1, layout)
	r.Key(tea.KeyPressMsg{Code: 'q', Text: "q"})
	r.Key(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl})
	if in.Value() != "q" || quits != 1 {
		t.Fatalf("typed %q, quit %d times", in.Value(), quits)
	}
}

func TestTextRebind(t *testing.T) {
	km, err := key.NewMap(map[string][]string{"input.accept": {"ctrl+space"}, "textedit.undo": {"ctrl+t"}})
	if err != nil {
		t.Fatal(err)
	}
	in := NewText().Rebind(km).Suggest(Complete("hello"))
	hs := newTextHarness(t, in, 20)
	hs.typed("he")
	hs.send(tab)
	hs.want(" he_~~")
	hs.send(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl})
	hs.want(" hello_")
	hs.send(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	hs.want(" he_~~")
}

// TestTextHandlersDontConflict checks that no two bindings on the input's
// node take the same key.
func TestTextHandlersDontConflict(t *testing.T) {
	in := NewText().Clearable(true)
	if cs := key.HandlerConflicts(in.handlers(func() *bloom.Frame { return nil })...); len(cs) > 0 {
		t.Fatal(cs)
	}
}
