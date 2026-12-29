// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

var (
	ctrlR = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	ctrlW = tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}
	ctrlV = tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}
	altC  = tea.KeyPressMsg{Code: 'c', Mod: tea.ModAlt}
	altA  = tea.KeyPressMsg{Code: 'a', Mod: tea.ModAlt}
)

const dots = SecretDots

// secretHarness draws a Secret with a root, on a clock the test moves, and
// passes it messages the way a program does.
type secretHarness struct {
	t      *testing.T
	r      *bloom.Root
	in     *Secret
	w      int
	at     time.Time
	view   tea.View
	out    string
	sent   []tea.Msg // what the input sent while the value was hidden and no note showed
	copied []string
}

func newSecretHarness(t *testing.T, in *Secret, opts ...bloom.Option) *secretHarness {
	t.Helper()
	st := SecretStylesFor(style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope, Inline)
	st.Edited = style.Transition{}
	hs := &secretHarness{
		t: t, r: bloom.New(append(opts, bloom.WithClickDelay(false))...),
		in: in.Styles(st), w: 44, at: time.Unix(0, 0),
	}
	in.now = func() time.Time { return hs.at }
	in.OnCopy(func(v string) tea.Cmd { hs.copied = append(hs.copied, v); return nil })
	hs.draw()
	return hs
}

func (hs *secretHarness) draw() {
	hs.view = hs.r.ViewSize(hs.w, 4, hs.in)
	hs.out = screen(hs.view)
}

// pass moves the clock on by d, and draws.
func (hs *secretHarness) pass(d time.Duration) { hs.at = hs.at.Add(d); hs.draw() }

// send gives each message to the root and then to the input, and draws after
// each.
func (hs *secretHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		cmds := []tea.Cmd{hs.r.Update(msg)}
		cmd, _ := hs.in.Update(msg, hs.r.Frame())
		cmds = append(cmds, cmd)
		// Requests to draw a frame wait for their time, so don't run those.
		if !hs.in.Revealed() && !hs.at.Before(hs.in.noteUntil) {
			hs.sent = append(hs.sent, run(tea.Batch(cmds...))...)
		}
		hs.draw()
	}
}

func (hs *secretHarness) typed(s string) {
	for _, r := range s {
		hs.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// click clicks the first cell of the text s on screen.
func (hs *secretHarness) click(s string) {
	hs.t.Helper()
	plain := screen(tea.View{Content: hs.view.Content})
	before, _, ok := strings.Cut(strings.Split(plain, "\n")[0], s)
	if !ok {
		hs.t.Fatalf("%q isn't in\n%s", s, plain)
	}
	x := len([]rune(before))
	hs.send(tea.MouseClickMsg{X: x, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Button: tea.MouseLeft})
}

func (hs *secretHarness) want(want string) {
	hs.t.Helper()
	if hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

func (hs *secretHarness) wantValue(want string) {
	hs.t.Helper()
	if got := hs.in.Value(); got != want {
		hs.t.Fatalf("value is %q, want %q", got, want)
	}
}

// row is how a hidden value is drawn as mask, with the cursor after it.
func row(mask string) string {
	const show = "○ show"
	return mask + "_" + strings.Repeat(" ", 44-len([]rune(mask))-1-len([]rune(show))) + show
}

var hiddenRow = row(dots)

// A value shows a dot for each character only while it's typed.
func TestSecretMaskWhileTyping(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().Placeholder("password"))
	hs.want("_assword" + strings.Repeat(" ", 30) + "○ show")
	for i, r := range []rune("a b世!") {
		hs.typed(string(r))
		hs.want(row(strings.Repeat("●", i+1)))
	}
	hs.send(backspace)
	hs.want(row("●●●●"))
	hs.send(tea.PasteMsg{Content: strings.Repeat("x", 12)})
	hs.want(row(strings.Repeat("●", 16)))
	hs.send(tea.PasteMsg{Content: strings.Repeat("x", 100)}) // more than fits
	hs.want(row(strings.Repeat("●", 35)))

	hs.in.Blur()
	hs.draw()
	hs.want(dots + strings.Repeat(" ", 26) + "○ show")
	hs.in.Focus()
	hs.draw()
	hs.want(hiddenRow)
}

// A value from before the input got the focus doesn't tell its length, and an
// edit replaces it, because nobody can see what they'd be changing.
func TestSecretReplacesOldValue(t *testing.T) {
	for _, value := range []string{"x", "some words here", strings.Repeat("x", 40)} {
		for name, tt := range map[string]struct {
			msg  tea.Msg
			want string
		}{
			"typing":    {tea.KeyPressMsg{Code: 'n', Text: "n"}, "n"},
			"paste":     {tea.PasteMsg{Content: "new"}, "new"},
			"backspace": {backspace, ""},
		} {
			t.Run(fmt.Sprintf("%s-%d", name, len(value)), func(t *testing.T) {
				hs := newSecretHarness(t, NewSecret().SetValue(value))
				for _, k := range []tea.Msg{left, home, shiftLeft, altA, left, tea.PasteMsg{}} {
					hs.send(k)
					hs.want(hiddenRow)
				}
				hs.send(tt.msg)
				hs.wantValue(tt.want)
				hs.typed("!")
				hs.wantValue(tt.want + "!")
				hs.want(row(strings.Repeat("●", len(tt.want)+1)))
			})
		}
	}
}

// Once it was revealed, a value can be edited after it's hidden again, until
// the focus leaves.
func TestSecretEditsSeenValue(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().SetValue("hunter2"))
	hs.send(ctrlR)
	hs.pass(time.Minute)
	hs.want(hiddenRow)
	hs.typed("!")
	hs.wantValue("hunter2!")
	hs.want(row("●●●●●●●●"))
	hs.send(backspace, backspace)
	hs.wantValue("hunter")

	hs.in.Blur()
	hs.in.Focus()
	hs.typed("n")
	hs.wantValue("n")
}

// Submitting and setting a value end the typing, and so does moving the
// model's focus, even if it comes back before a frame is drawn.
func TestSecretMaskAfterTyping(t *testing.T) {
	var focus bloom.Focus
	focus.Set("pw")
	hs := newSecretHarness(t, NewSecret().SetID("pw").FocusFrom(&focus), bloom.WithFocus(&focus))
	for name, end := range map[string]func(){
		"submit":   func() { hs.send(enter) },
		"SetValue": func() { hs.in.SetValue("y") },
		"focus":    func() { focus.Set("other"); focus.Set("pw") },
	} {
		hs.in.SetValue("")
		hs.typed("abc")
		hs.want(row("●●●"))
		end()
		hs.draw()
		if hs.out != hiddenRow {
			t.Errorf("%s: drew %q", name, hs.out)
		}
	}
}

func TestSecretMaskKinds(t *testing.T) {
	for _, tt := range []struct {
		name, mask string
		fixed      bool
		typed, old string // after typing "ab", and once it's an old value
	}{
		{"bullets", SecretBullets, false, "••", SecretBullets},
		{"label", SecretLabel, false, "●●", "(hidden)"},
		{"wide", "世世", false, "世世", "世世"},
		{"fixed", SecretDots, true, dots, dots},
		{"fixed label", SecretLabel, true, "(hidden)", "(hidden)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hs := newSecretHarness(t, NewSecret().Mask(tt.mask).FixedMask(tt.fixed))
			hs.typed("ab")
			if got, _, _ := strings.Cut(hs.out, "_"); got != tt.typed {
				t.Errorf("typed: drew %q, want %q", got, tt.typed)
			}
			hs.in.SetValue("ab")
			hs.draw()
			if got, _, _ := strings.Cut(hs.out, "_"); got != tt.old {
				t.Errorf("old: drew %q, want %q", got, tt.old)
			}
		})
	}
}

func TestSecretEditingHidden(t *testing.T) {
	hs := newSecretHarness(t, NewSecret())
	hs.typed("abc")
	hs.send(backspace)
	hs.wantValue("ab")
	hs.send(tea.PasteMsg{Content: "cd ef\n"})
	hs.wantValue("abcd ef")

	// What was typed can't be brought back, and a word can't be seen, so
	// deleting one deletes everything.
	hs.send(ctrlZ)
	hs.wantValue("abcd ef")
	hs.send(ctrlW)
	hs.wantValue("")
	hs.send(ctrlZ)
	hs.wantValue("")
}

func TestSecretReveal(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().SetValue("hunter2"))
	shown := func(text, left string) string {
		return text + strings.Repeat(" ", 44-len(text)-len([]rune("  ◔ 5s  ◉ hide"))) + "  ◔ " + left + "  ◉ hide"
	}
	hs.send(ctrlR)
	hs.want(shown("hunter2_", "5s"))
	hs.pass(1100 * time.Millisecond)
	hs.want(shown("hunter2_", "4s"))

	// Revealed, it's edited like any text. Each key starts the time over.
	hs.send(home)
	hs.typed("X")
	hs.want(shown("X_unter2", "5s"))
	hs.wantValue("Xhunter2")
	hs.send(ctrlZ)
	hs.wantValue("hunter2")
	hs.typed("X")
	hs.pass(4800 * time.Millisecond)
	hs.want(shown("X_unter2", "1s"))
	hs.pass(200 * time.Millisecond)
	hs.want(row("●●●●●●●●")) // it's being edited

	// The caret was inside the text, but typing goes on at the end.
	hs.typed("!")
	hs.wantValue("Xhunter2!")
	hs.send(ctrlZ)
	hs.wantValue("Xhunter2!")

	hs.send(ctrlR, ctrlR)
	hs.want(row("●●●●●●●●●"))
	hs.click("○ show")
	if !hs.in.Revealed() {
		t.Fatal("a click on show doesn't reveal the value")
	}
	hs.click("◉ hide")
	hs.want(row("●●●●●●●●●"))
}

// A value that was selected while revealed isn't replaced unseen after it's
// hidden by the time.
func TestSecretSelectionEndsWithReveal(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().SetValue("hunter2"))
	hs.send(ctrlR, altA)
	if got := hs.in.Editor().SelectedText(); got != "hunter2" {
		t.Fatalf("selected %q", got)
	}
	hs.at = hs.at.Add(time.Minute) // without a frame in between
	hs.typed("!")
	hs.wantValue("hunter2!")
}

func TestSecretRevealFor(t *testing.T) {
	// Without a time, it shows until it's hidden.
	hs := newSecretHarness(t, NewSecret().RevealFor(0).SetValue("hunter2"))
	hs.send(ctrlR)
	hs.pass(time.Hour)
	hs.want("hunter2_" + strings.Repeat(" ", 30) + "◉ hide")

	// A long time counts down only at its end, and asks for few frames.
	hs = newSecretHarness(t, NewSecret().RevealFor(time.Minute).SetValue("hunter2"))
	count := func(cmd tea.Cmd) int {
		if cmd == nil {
			return 0
		}
		return len(cmd().(tea.BatchMsg))
	}
	if n := count(hs.in.Reveal()); n != 11 {
		t.Fatalf("asked for %d frames", n)
	}
	hs.pass(49 * time.Second)
	hs.want("hunter2_" + strings.Repeat(" ", 30) + "◉ hide")
	hs.pass(time.Second)
	if !strings.Contains(hs.out, "◔ 10s") {
		t.Fatalf("no countdown in %q", hs.out)
	}
	if n := count(hs.in.extend()); n != 11 { // 50 seconds later, all of them are new
		t.Fatalf("asked for %d frames", n)
	}
	if cmd := hs.in.extend(); cmd != nil {
		t.Fatal("asked for the same frames again")
	}
}

// Leaving the field hides the value, however the focus moves, and coming back
// doesn't show it again.
func TestSecretHidesWithoutFocus(t *testing.T) {
	var focus bloom.Focus
	in := NewSecret().SetID("pw").FocusFrom(&focus).SetValue("hunter2")
	in.Reveal()
	if in.Revealed() {
		t.Fatal("revealed without the focus")
	}
	hs := newSecretHarness(t, in, bloom.WithFocus(&focus))
	hs.click("○ show")
	if !hs.in.Revealed() {
		t.Fatal("a click on show doesn't focus and reveal")
	}
	focus.Set("other")
	focus.Set("pw")
	hs.draw()
	hs.want(hiddenRow)

	own := newSecretHarness(t, NewSecret().SetValue("hunter2"))
	own.send(ctrlR)
	own.in.Blur()
	own.in.Focus()
	own.draw()
	own.want(hiddenRow)

	own.send(ctrlR)
	own.in.Disabled(true)
	own.draw()
	own.want(dots)
	own.in.Disabled(false).Focus()
	own.draw()
	own.want(hiddenRow)
}

func TestSecretNotRevealable(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().Revealable(false).SetValue("hunter2"))
	hs.send(ctrlR)
	hs.want(dots + "_")
}

func TestSecretCopy(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().SetValue("hunter2"))
	hs.send(altC)
	if len(hs.copied) != 0 {
		t.Fatalf("copied %q without Copyable", hs.copied)
	}
	hs.in.Copyable(true)
	hs.draw()
	hs.send(altC)
	hs.want(dots + "_" + strings.Repeat(" ", 9) + "✓ copied  copy  ○ show")
	hs.pass(redraw.TipFor)
	hs.click("copy")
	if !slices.Equal(hs.copied, []string{"hunter2", "hunter2"}) {
		t.Fatalf("copied %q", hs.copied)
	}
	if hs.in.Revealed() {
		t.Fatal("copying revealed the value")
	}
}

func TestSecretPasteOnly(t *testing.T) {
	in := NewSecret().PasteOnly(true)
	hs := newSecretHarness(t, in)
	hs.want("_" + strings.Repeat(" ", 21) + "[ctrl+v] paste  ○ show")
	hs.typed("q")
	hs.wantValue("")
	if !strings.Contains(hs.out, "paste only") {
		t.Fatalf("doesn't say why typing did nothing: %q", hs.out)
	}
	hs.send(tea.PasteMsg{Content: "  tok_1 \n"})
	hs.wantValue("tok_1")
	hs.want(dots + "_" + strings.Repeat(" ", 15) + "✓ pasted  ○ show")

	// Another paste replaces it, unless there's nothing in it.
	hs.send(tea.PasteMsg{Content: "tok_2"}, tea.PasteMsg{Content: " \n"})
	hs.wantValue("tok_2")
	// A clipboard that something else read isn't for the input.
	hs.send(tea.ClipboardMsg{Content: "other"})
	hs.wantValue("tok_2")
	hs.send(ctrlV, tea.ClipboardMsg{Content: " tok_3 "})
	hs.wantValue("tok_3")

	for _, k := range []tea.KeyPressMsg{backspace, ctrlW, {Code: 'u', Mod: tea.ModCtrl}, {Code: tea.KeyDelete}} {
		in.SetValue("tok_4")
		hs.send(k)
		hs.wantValue("")
	}

	// It can't be cut to pieces while it's revealed either.
	in.SetValue("tok_5")
	hs.send(ctrlR, shiftLeft, tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	hs.wantValue("tok_5")
	hs.send(backspace)
	hs.wantValue("")
}

// A click on the hint pastes, as its key does.
func TestSecretPasteHint(t *testing.T) {
	asked := 0
	in := NewSecret().PasteOnly(true)
	in.Editor().OnPaste(func() tea.Cmd { asked++; return nil })
	hs := newSecretHarness(t, in)
	hs.click("[ctrl+v]")
	hs.send(tea.ClipboardMsg{Content: "tok"})
	hs.wantValue("tok")
	if asked != 1 {
		t.Fatalf("asked for the clipboard %d times", asked)
	}
}

func TestSecretMessages(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().SetID("pw").Required(true))
	hs.send(enter)
	if len(hs.sent) != 0 || !strings.Contains(hs.out, "required") {
		t.Fatalf("sent %v and drew\n%s", hs.sent, hs.out)
	}
	hs.typed("s3")
	hs.send(enter)
	want := []tea.Msg{SecretChangeMsg{"pw"}, SecretChangeMsg{"pw"}, SecretSubmitMsg{"pw"}}
	if !slices.Equal(hs.sent, want) {
		t.Fatalf("sent %v, want %v", hs.sent, want)
	}

	var changed, submitted string
	hs.in.OnChange(func(msg ChangeMsg) tea.Cmd { changed = msg.Value; return nil }).
		OnSubmit(func(msg SubmitMsg) tea.Cmd { submitted = msg.Value; return nil })
	hs.send(ctrlR)
	hs.typed("!")
	hs.send(enter)
	if changed != "s3!" || submitted != "s3!" {
		t.Fatalf("changed to %q and submitted %q", changed, submitted)
	}
	if hs.in.Revealed() {
		t.Fatal("still revealed after it was submitted")
	}
}

func TestSecretErr(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().SetValue("hunter2"))
	hs.in.SetErr(errors.New("wrong password"))
	hs.draw()
	if !strings.Contains(hs.out, "✗\nwrong password") {
		t.Fatalf("drew\n%s", hs.out)
	}
	hs.send(ctrlW)
	if strings.Contains(hs.out, "wrong password") {
		t.Fatalf("still an error after a change:\n%s", hs.out)
	}
}

func TestSecretClearable(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().Clearable(true).SetValue("hunter2"))
	hs.click("×")
	hs.wantValue("")
	hs.in.SetValue("hunter2")
	hs.send(esc)
	hs.wantValue("")
}

// The hidden value isn't in anything that a program may write out: the view,
// the layout tree, or the input itself.
func TestSecretNeverPrinted(t *testing.T) {
	const value = "hunter2"
	hs := newSecretHarness(t, NewSecret().Copyable(true).Strength(EstimateStrength))
	hs.typed(value)
	model := struct{ Password *Secret }{hs.in}
	for name, out := range map[string]string{
		"the view":  hs.view.Content,
		"Debug":     bloom.Debug(44, 4, hs.in),
		"the input": fmt.Sprintf("%v %+v %#v", hs.in, hs.in, hs.in),
		"the model": fmt.Sprintf("%v %+v %#v", model, model, model),
		"messages":  fmt.Sprintf("%#v", hs.sent),
	} {
		if strings.Contains(out, value) {
			t.Errorf("%s has the value in it: %s", name, out)
		}
	}
}

// An edit that leaves the mask as it was draws it in another style for a
// moment.
func TestSecretShowsEdits(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().FixedMask(true).SetValue("a"))
	st := hs.in.styles.Get()
	st.Edited = style.Transition{Duration: 200 * time.Millisecond, Ease: anim.Linear}
	hs.in.Styles(st)
	hs.draw()
	rest := hs.view.Content
	hs.in.HandleKey(tea.KeyPressMsg{Code: 'b', Text: "b"}, hs.r.Frame())
	hs.draw()
	if hs.view.Content == rest {
		t.Fatal("an edit doesn't show")
	}
	hs.pass(200 * time.Millisecond)
	if hs.view.Content != rest {
		t.Fatal("an edit still shows once its time is up")
	}
}

func TestSecretRebind(t *testing.T) {
	km, err := key.NewMap(map[string][]string{"input.reveal": {"f2"}, "input.submit": {"f3"}})
	if err != nil {
		t.Fatal(err)
	}
	hs := newSecretHarness(t, NewSecret().Rebind(km).SetID("pw").SetValue("hunter2"))
	hs.send(tea.KeyPressMsg{Code: tea.KeyF3})
	if !slices.Equal(hs.sent, []tea.Msg{SecretSubmitMsg{"pw"}}) {
		t.Fatalf("sent %v", hs.sent)
	}
	hs.send(tea.KeyPressMsg{Code: tea.KeyF2})
	if !hs.in.Revealed() {
		t.Fatal("the rebound key doesn't reveal")
	}
}

func TestEstimateStrength(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]Strength{
		"":                             VeryWeak,
		"password":                     VeryWeak,
		"P@ssw0rd1":                    VeryWeak,
		"aaaaaaaaaaaaaaaa":             VeryWeak,
		"1234567890":                   VeryWeak,
		"abcdefghijkl":                 VeryWeak,
		"kwmzpqtb":                     Weak,
		"kX9$mq2v":                     Fair,
		"Tr0ub4dor&3xk":                Strong,
		"correct horse battery staple": VeryStrong,
		"\xff\xfe":                     VeryWeak,
	} {
		if got := EstimateStrength(value); got != want {
			t.Errorf("%q is %v (%.0f bits), want %v", value, got, entropy(value), want)
		}
	}
}

func TestSecretStrength(t *testing.T) {
	hs := newSecretHarness(t, NewSecret().Strength(func(v string) Strength { return Strength(len(v) - 1) }))
	meter := func() string { return strings.Split(hs.out, "\n")[1] }
	if got := meter(); got != "▱▱▱▱▱" {
		t.Fatalf("empty: %q", got)
	}
	for _, want := range []string{"▰▱▱▱▱ very weak", "▰▰▱▱▱ weak", "▰▰▰▱▱ fair", "▰▰▰▰▱ strong", "▰▰▰▰▰ very strong", "▰▰▰▰▰ very strong"} {
		hs.typed("x")
		if got := meter(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

// TestSecretHandlersDontConflict checks that no two of the input's bindings
// take the same key while both work.
func TestSecretHandlersDontConflict(t *testing.T) {
	in := NewSecret().Clearable(true).Copyable(true).RevealFor(0).SetValue("hunter2")
	for _, revealed := range []bool{false, true} {
		if revealed {
			in.Reveal()
		}
		taken := map[string]string{}
		for _, h := range in.handlers(func() *bloom.Frame { return nil }) {
			b, ok := h.Binding()
			if !ok || !h.Active() {
				continue
			}
			for _, k := range b.Keys {
				if id, dup := taken[k]; dup {
					t.Errorf("%s and %s both take %s (revealed: %v)", id, b.ID, k, revealed)
				}
				taken[k] = b.ID
			}
		}
	}
}

// Help runs bindings by their ID, without a key press. They mustn't work with
// a caret, a selection or a history from while the value was revealed.
func TestSecretRunHidden(t *testing.T) {
	for id, want := range map[string]string{
		"textedit.delete-to-line-start": "",
		"textedit.delete-to-line-end":   "Xhunter2",
		"textedit.cut":                  "Xhunter2",
		"textedit.undo":                 "Xhunter2",
		"textedit.backspace":            "Xhunter",
		"textedit.delete-word-back":     "",
	} {
		t.Run(id, func(t *testing.T) {
			hs := newSecretHarness(t, NewSecret().SetValue("hunter2"))
			hs.send(ctrlR, home)
			hs.typed("X")
			hs.send(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})
			hs.pass(time.Minute)
			hs.r.Run(id)
			hs.wantValue(want)
			if len(hs.copied) != 0 {
				t.Fatalf("copied %q", hs.copied)
			}
		})
	}
}
