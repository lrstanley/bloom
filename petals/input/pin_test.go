// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	backspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	errWrong  = errors.New("wrong code")
)

// pinHarness draws a PIN with a root, on a clock the test moves, and passes
// it messages the way a program does.
type pinHarness struct {
	t    *testing.T
	r    *bloom.Root
	in   *PIN
	w    int
	at   time.Time
	out  string
	sent []tea.Msg // what the input sent, except by what made it shake
}

func newPINHarness(t *testing.T, in *PIN, w int) *pinHarness {
	t.Helper()
	hs := &pinHarness{t: t, r: bloom.New(bloom.WithClickDelay(false)), in: in, w: w, at: time.Unix(0, 0)}
	in.now = func() time.Time { return hs.at }
	hs.draw()
	return hs
}

func (hs *pinHarness) draw() { hs.out = screen(hs.r.ViewSize(hs.w, 5, hs.in)) }

// send gives each message to the root and then to the input, and draws after
// each.
func (hs *pinHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		var cmd tea.Cmd
		if k, ok := msg.(tea.KeyPressMsg); ok {
			cmd, _ = hs.r.Key(k)
		} else {
			cmd, _ = hs.in.Update(msg)
		}
		hs.record(cmd)
		hs.draw()
	}
}

// record keeps the messages of cmd. A shake's requests to draw a frame wait for
// their time, so it leaves out the batch they come in.
func (hs *pinHarness) record(cmd tea.Cmd) {
	if _, shaking := hs.in.shaken(); !shaking {
		hs.sent = append(hs.sent, run(cmd)...)
	}
}

func (hs *pinHarness) typed(s string) {
	for _, r := range s {
		hs.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (hs *pinHarness) want(want string) {
	hs.t.Helper()
	if hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

func (hs *pinHarness) wantValue(want string) {
	hs.t.Helper()
	if got := hs.in.Value(); got != want {
		hs.t.Fatalf("value is %q, want %q", got, want)
	}
}

// submitted returns the codes the input sent as submitted.
func (hs *pinHarness) submitted() string {
	var out []string
	for _, msg := range hs.sent {
		if s, ok := msg.(SubmitMsg); ok {
			out = append(out, s.Value)
		}
	}
	return strings.Join(out, ",")
}

func TestPINTyping(t *testing.T) {
	hs := newPINHarness(t, NewPIN(4).Placeholder("."), 40)
	hs.want(" _   .   .   .")
	hs.typed("4x8")
	hs.want(" 4   8   _   .")
	hs.send(backspace)
	hs.want(" 4   _   .   .")
	hs.typed("82")
	if got := hs.submitted(); got != "" {
		t.Fatalf("submitted %q before the last cell was filled", got)
	}
	hs.typed("9")
	hs.want(" 4   8   2   9_")
	if got := hs.submitted(); got != "4829" {
		t.Fatalf("filling the last cell submitted %q", got)
	}
	// There's no room for more. Enter submits the same code again.
	hs.typed("5")
	hs.wantValue("4829")
	hs.send(enter)
	if got := hs.submitted(); got != "4829,4829" {
		t.Fatalf("enter submitted %q", got)
	}
}

// TestPINReplace checks that typing over a filled cell replaces it, and
// submits only from the last cell.
func TestPINReplace(t *testing.T) {
	hs := newPINHarness(t, NewPIN(4).SetValue("4829"), 40)
	hs.send(left) // from the last cell, to the one before it
	hs.want(" 4   8   _   9")
	hs.send(left)
	hs.typed("1")
	hs.wantValue("4129")
	if got := hs.submitted(); got != "" {
		t.Fatalf("replacing a cell in the middle submitted %q", got)
	}
	hs.typed("37")
	hs.wantValue("4137")
	if got := hs.submitted(); got != "4137" {
		t.Fatalf("submitted %q", got)
	}
	hs.send(ctrlZ)
	hs.wantValue("4139")
	if got := hs.submitted(); got != "4137" {
		t.Fatalf("undo submitted, for %q in all", got)
	}
}

func TestPINPaste(t *testing.T) {
	for name, tt := range map[string]struct {
		have, paste, want string
		moves             []tea.Msg
	}{
		"whole":                {"", "482917", "482917", nil},
		"with other text":      {"", "Your code: 482-917\n", "482917", nil},
		"styled":               {"", "\x1b[1m482\x1b[0m917", "482917", nil},
		"too long":             {"", "48291755", "482917", nil},
		"whole over a part":    {"12", "482917", "482917", nil},
		"whole over a whole":   {"123456", "482917", "482917", nil},
		"part at the end":      {"12", "48", "1248", nil},
		"part over the middle": {"123456", "99", "123996", []tea.Msg{left, left}},
		"nothing let in":       {"12", "abc", "12", nil},
	} {
		t.Run(name, func(t *testing.T) {
			hs := newPINHarness(t, NewPIN(6).SetValue(tt.have), 40)
			hs.send(tt.moves...)
			hs.send(tea.PasteMsg{Content: tt.paste})
			hs.wantValue(tt.want)
			if _, _, ok := hs.in.Editor().Selection(); ok {
				t.Error("a paste left a selection")
			}
			want := ""
			if len(tt.want) == 6 && len(tt.moves) == 0 {
				want = tt.want
			}
			if got := hs.submitted(); got != want {
				t.Errorf("submitted %q, want %q", got, want)
			}
		})
	}
}

// TestPINClipboard checks that the clipboard's text goes in only if the paste
// key asked for it.
func TestPINClipboard(t *testing.T) {
	hs := newPINHarness(t, NewPIN(4).SetValue("12"), 40)
	if _, used := hs.in.Update(tea.ClipboardMsg{Content: "4829"}); used {
		t.Fatal("used a clipboard message that it didn't ask for")
	}
	if !hs.in.Editor().AtEnd() {
		t.Fatal("the message moved the caret")
	}
	hs.r.Key(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	hs.send(tea.ClipboardMsg{Content: "4829"})
	hs.wantValue("4829")
}

func TestPINRestrict(t *testing.T) {
	hs := newPINHarness(t, NewPIN(4).Restrict(IsAlphanumeric), 40)
	hs.typed("a-7é K")
	hs.wantValue("a7K")
	hs = newPINHarness(t, NewPIN(4).Restrict(nil), 40)
	hs.typed("- 漢é")
	hs.wantValue("-é")
	if got := NewPIN(6).SetValue("123-456").Value(); got != "123456" {
		t.Fatalf("set %q", got)
	}
}

func TestPINMaskAndGroup(t *testing.T) {
	in := NewPIN(6).Group(3).Mask(true).SetValue("4829")
	hs := newPINHarness(t, in, 40)
	hs.want(" •   •   •  –  •   _")
	in.Reject(errWrong) // a code turned away stays hidden too
	hs.draw()
	hs.want(" •   •   •  –  •          ✗\nwrong code")
}

// TestPINReject checks that a code turned away shows while the cells shake,
// and that typing doesn't have to wait for them to clear.
func TestPINReject(t *testing.T) {
	in := NewPIN(4).Required(true).SetValue("4829")
	hs := newPINHarness(t, in, 40)
	if in.Reject(errWrong) == nil {
		t.Fatal("no frames were asked for")
	}
	hs.draw()
	hs.want(" 4   8   2   9  ✗\nwrong code")
	hs.wantValue("")
	hs.at = hs.at.Add(time.Second)
	hs.draw()
	hs.want(" _              ✗\nwrong code")

	// The error goes away with the first character of the next code, which
	// isn't called incomplete while it's typed.
	hs.typed("1")
	hs.want(" 1   _")
	if !errors.Is(in.Err(), ErrIncomplete) {
		t.Fatalf("got %v", in.Err())
	}

	in.SetValue("4829").Reject(errWrong)
	hs.typed("7")
	hs.want(" 7   _")

	// Without an error, there's only the shake.
	in.SetValue("4829").Reject(nil)
	hs.draw()
	hs.want(" 4   8   2   9  ✗")
	hs.at = hs.at.Add(time.Second)
	hs.draw()
	hs.want(" _")
}

// TestPINRejectAgain checks that a shake that takes over from another doesn't
// ask for the same frames twice, for example while enter is held.
func TestPINRejectAgain(t *testing.T) {
	in := NewPIN(4).SetValue("4829")
	newPINHarness(t, in, 40)
	in.Reject(errWrong)
	if in.Reject(errWrong) != nil {
		t.Fatal("asked again for frames that are on their way")
	}
}

func TestPINRejectWithoutMotion(t *testing.T) {
	sc := style.Default().Scope
	st := PINStylesFor(sc, Inset)
	st.Shake = style.Transition{}
	in := NewPIN(4).Styles(st).SetValue("4829")
	hs := newPINHarness(t, in, 40)
	if in.Reject(errWrong) != nil {
		t.Fatal("asked for frames with nothing to animate")
	}
	hs.draw()
	hs.want(" _              ✗\nwrong code")
}

// TestPINShakes checks that the cells move while they shake, unless the
// transition may only fade.
func TestPINShakes(t *testing.T) {
	for _, move := range []bool{true, false} {
		st := PINStylesFor(style.Default().Scope, Boxed)
		st.Shake.Move = move
		in := NewPIN(4).Styles(st).SetValue("4829")
		hs := newPINHarness(t, in, 40)
		in.Reject(errWrong)
		hs.draw()
		still, moved := hs.out, false
		for range 30 {
			hs.at = hs.at.Add(st.Shake.Duration / 32)
			hs.draw()
			moved = moved || hs.out != still
		}
		if moved != move {
			t.Errorf("move %v: moved %v", move, moved)
		}
	}
}

func TestPINValidate(t *testing.T) {
	var seen []string
	in := NewPIN(4).Validate(func(code string) error {
		seen = append(seen, code)
		if code == "0000" {
			return errors.New("too easy to guess")
		}
		return nil
	})
	hs := newPINHarness(t, in, 40)
	hs.typed("00")
	if in.ShowsErr() {
		t.Fatal("an error showed while typing")
	}
	hs.send(enter) // says what's missing, and keeps what was typed
	hs.wantValue("00")
	hs.want(" 0   0          ✗\nincomplete")
	hs.typed("0")
	hs.want(" 0   0   0   _")
	hs.typed("0")
	hs.wantValue("")
	hs.want(" 0   0   0   0  ✗\ntoo easy to guess")
	hs.typed("4829")
	if got := hs.submitted(); got != "4829" {
		t.Fatalf("submitted %q", got)
	}
	for _, code := range seen {
		if len(code) != 4 {
			t.Fatalf("checked %q, which isn't whole", code)
		}
	}
}

// TestPINLeave checks that a code left half typed is called incomplete once
// the focus leaves, and that an empty one is turned away only if it's
// required.
func TestPINLeave(t *testing.T) {
	var focus bloom.Focus
	in := NewPIN(4).SetID("code").FocusFrom(&focus)
	focus.Set("code")
	hs := newPINHarness(t, in, 40)
	hs.r = bloom.New(bloom.WithFocus(&focus))
	hs.draw()
	hs.typed("48")
	focus.Set("elsewhere")
	hs.draw()
	hs.want(" 4   8          ✗\nincomplete")

	in.SetValue("")
	if err := in.Check(); err != nil {
		t.Fatalf("got %v", err)
	}
	if err := in.Required(true).Check(); !errors.Is(err, ErrRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestPINClick(t *testing.T) {
	in := NewPIN(4).SetValue("482")
	in.Blur()
	hs := newPINHarness(t, in, 40)
	hs.want(" 4   8   2")
	hs.r.ClickAt(5, 0)
	hs.draw()
	hs.want(" 4   _   2")
	hs.r.ClickAt(13, 0)
	hs.draw()
	hs.want(" 4   8   2   _")
	in.SetValue("4").Disabled(true)
	hs.draw()
	hs.r.ClickAt(1, 0)
	if in.Focused() {
		t.Fatal("a click focused a disabled input")
	}
}

// TestPINNarrow checks what gives way as the room gets smaller: the gaps, the
// separators, and then the cells before the current one.
func TestPINNarrow(t *testing.T) {
	in := NewPIN(6).Group(3).SetValue("4829")
	for _, tt := range []struct {
		w    int
		want string
	}{
		{25, " 4   8   2  –  9   _"},
		{24, " 4  8  2 – 9  _"},
		{18, " 4  8  2  9  _"},
		{17, " 4  8  2  9  _"},
		{9, " 2  9  _"},
		{3, " _"},
	} {
		hs := newPINHarness(t, in, tt.w)
		hs.want(tt.want)
	}
}

func TestPINKeys(t *testing.T) {
	backs := 0
	in := NewPIN(4).Keys(key.Do(key.New("test.back", "back", "esc"), func() tea.Cmd { backs++; return nil }))
	hs := newPINHarness(t, in, 40)
	hs.typed("48")
	hs.send(esc)
	if backs != 1 {
		t.Fatal("esc didn't reach the program's handler")
	}
	if _, used := in.HandleKey(tab); used {
		t.Fatal("tab must be left to the program")
	}
	in.HandleKey(tea.KeyPressMsg{Code: '2', Text: "2"})
	hs.wantValue("482")
	in.Blur()
	if _, used := in.HandleKey(esc); used {
		t.Fatal("a blurred input took a key")
	}
	if _, used := in.Update(tea.PasteMsg{Content: "1"}); used {
		t.Fatal("a blurred input took a paste")
	}
}

// TestPINShare checks that the input fits what it's in, beside other parts.
func TestPINShare(t *testing.T) {
	in := NewPIN(4).Look(Boxed).Label("Code").SetValue("48")
	in.Blur()
	box := bloom.Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), bloom.Column(in, bloom.Text("resend")))
	got := screen(bloom.New().ViewSize(20, 8, box))
	want := strings.TrimPrefix(`
┌──────────────────┐
│Code              │
│╭─╮ ╭─╮ ╭─╮ ╭─╮   │
││4│ │8│ │ │ │ │   │
│╰─╯ ╰─╯ ╰─╯ ╰─╯   │
│resend            │
│                  │
└──────────────────┘`, "\n")
	if got != want {
		t.Fatalf("drew\n%s\nwant\n%s", got, want)
	}
}
