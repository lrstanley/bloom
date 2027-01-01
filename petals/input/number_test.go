// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	shiftUp    = tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}
	shiftRight = tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}
)

// numberHarness draws a number with a root, and passes it messages the way
// a program does. It records the changes and the submissions.
type numberHarness struct {
	t         *testing.T
	r         *bloom.Root
	in        *Number
	w         int
	out       string
	changes   []float64
	submitted []float64
}

func newNumberHarness(t *testing.T, in *Number, w int, opts ...bloom.Option) *numberHarness {
	t.Helper()
	hs := &numberHarness{t: t, r: bloom.New(append(opts, bloom.WithClickDelay(false))...), in: in, w: w}
	in.OnChange(func(msg NumberChangeMsg) tea.Cmd { hs.changes = append(hs.changes, msg.Value); return nil })
	in.OnSubmit(func(msg NumberSubmitMsg) tea.Cmd { hs.submitted = append(hs.submitted, msg.Value); return nil })
	hs.draw()
	return hs
}

func (hs *numberHarness) draw() { hs.out = screen(hs.r.ViewSize(hs.w, 5, hs.in)) }

func (hs *numberHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		hs.r.Update(msg)
		hs.in.Update(msg, hs.r.Frame())
		hs.draw()
	}
}

func (hs *numberHarness) typed(s string) {
	for _, r := range s {
		hs.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// drag presses the left button at x, moves it to each of xs, and lets go at
// the last.
func (hs *numberHarness) drag(y int, mod tea.KeyMod, x int, xs ...int) {
	hs.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod})
	for _, x = range xs {
		hs.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod})
	}
	hs.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod})
}

func (hs *numberHarness) want(want string) {
	hs.t.Helper()
	if want = strings.Trim(want, "\n"); hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

func (hs *numberHarness) wantValue(want float64) {
	hs.t.Helper()
	if got := hs.in.Value(); got != want {
		hs.t.Fatalf("value is %v, want %v", got, want)
	}
}

func (hs *numberHarness) wantChanges(want ...float64) {
	hs.t.Helper()
	if !slices.Equal(hs.changes, want) {
		hs.t.Fatalf("changes are %v, want %v", hs.changes, want)
	}
	hs.changes = nil
}

func TestNumberDragCanceled(t *testing.T) {
	hs := newNumberHarness(t, NewNumber().Min(0).Max(25).SetValue(3), 40)
	hs.send(tea.MouseClickMsg{X: 4, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 9, Button: tea.MouseLeft})
	hs.wantChanges(8)
	hs.send(esc, tea.MouseReleaseMsg{X: 9, Button: tea.MouseLeft})
	hs.wantChanges(3)
	hs.want(" −  3   +") // it's no click either, which would edit

	hs = newNumberHarness(t, NewNumber().Min(0).Max(20).Track(21).SetValue(3), 60)
	r, ok := hs.r.Frame().Rect(hs.in.id.Sub("track"))
	if !ok {
		t.Fatalf("no track:\n%s", hs.out)
	}
	hs.send(tea.MouseClickMsg{X: r.Min.X + 10, Y: r.Min.Y, Button: tea.MouseLeft})
	hs.wantChanges(10)
	hs.send(tea.BlurMsg{})
	hs.wantChanges(3)
}

func TestNumberSteps(t *testing.T) {
	hs := newNumberHarness(t, NewNumber().Min(0).Max(25).SetValue(3), 40)
	hs.want(" −  3   +")
	hs.send(up, up, down)
	hs.wantValue(4)
	hs.wantChanges(4, 5, 4)
	hs.send(shiftUp, shiftUp, shiftUp, up) // the last ones stop at the bound
	hs.wantValue(25)
	hs.wantChanges(14, 24, 25)
	hs.in.BigStep(20)
	hs.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	hs.wantValue(5)
	hs.in.StepBy(-2)
	hs.wantValue(3)
}

// TestNumberFit checks that the value is fitted to the bounds and the
// precision, in whatever order they are set.
func TestNumberFit(t *testing.T) {
	for name, tt := range map[string]struct {
		in   *Number
		want float64
		text string
	}{
		"whole":                  {NewNumber().SetValue(2.5), 3, "3"},
		"step sets precision":    {NewNumber().SetValue(0.754).Step(0.05), 0.75, "0.75"},
		"precision over step":    {NewNumber().Step(5).Precision(1).SetValue(1.26), 1.3, "1.3"},
		"bounds after the value": {NewNumber().SetValue(50).Max(10), 10, "10"},
		"below":                  {NewNumber().Min(-2).SetValue(-50), -2, "-2"},
		"no negative zero":       {NewNumber().Precision(1).SetValue(-0.01), 0, "0.0"},
		"infinite":               {NewNumber().SetValue(math.Inf(1)), maxWhole, "9007199254740991"},
		"not a number":           {NewNumber().SetValue(4).SetValue(math.NaN()), 4, "4"},
		"no step of zero":        {NewNumber().Step(0).SetValue(4), 4, "4"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tt.in.Value(); got != tt.want || math.Signbit(got) != math.Signbit(tt.want) {
				t.Errorf("value is %v, want %v", got, tt.want)
			}
			if got := tt.in.shown(); got != tt.text {
				t.Errorf("shows %q, want %q", got, tt.text)
			}
		})
	}
	// Steps don't add up errors.
	in := NewNumber().Step(0.1)
	for range 30 {
		in.StepBy(1)
	}
	if got := in.Value(); got != 3 {
		t.Errorf("30 steps of 0.1 make %v", got)
	}
}

// TestNumberTyping checks that typing replaces the number, that the value is
// always one the input takes, and what ends an edit.
func TestNumberTyping(t *testing.T) {
	hs := newNumberHarness(t, NewNumber().Min(10).Max(5000).Thousands(",").SetValue(1250), 40)
	hs.want(" −  1,250  +")
	hs.typed("4x0")
	hs.want(" −   40_   +")
	hs.wantChanges(10, 40) // 4 is too small
	hs.typed("000")
	hs.wantValue(5000)
	hs.want(" −  40000_ +") // what's typed stays until the edit ends
	hs.send(enter)
	hs.want(" −  5,000  +")
	if !slices.Equal(hs.submitted, []float64{5000}) {
		t.Fatalf("submitted %v", hs.submitted)
	}

	hs.changes = nil
	hs.typed("77")
	hs.send(esc)
	hs.wantValue(5000)
	hs.wantChanges(10, 77, 5000)
	hs.typed("70")
	hs.send(up) // a step goes on from what's typed
	hs.want(" −   71    +")

	hs.send(backspace) // deletes all of it, as it's selected
	hs.want(" −    _    +")
	hs.wantValue(71)
	hs.typed("9")
	hs.send(backspace, enter) // left empty, it goes back
	hs.wantValue(71)
	hs.want(" −   71    +")

	hs.send(left)
	hs.want(" −   _1    +")
	hs.typed("2")
	hs.wantValue(271)
	hs.send(ctrlZ)
	hs.wantValue(71)
}

// TestNumberTypedFit checks that digits typed past the precision, and a sign
// that the bounds don't take, change the number to the nearest one, rather
// than being dropped from it.
func TestNumberTypedFit(t *testing.T) {
	for _, tt := range []struct {
		in    *Number
		typed string
		want  float64
	}{
		{NewNumber(), "2.6", 3},
		{NewNumber().Precision(2), "0.756", 0.76},
		{NewNumber().Precision(1), ".5", 0.5},
		{NewNumber(), "-12", -12},
		{NewNumber().Min(0), "-12", 0},
		{NewNumber(), "1.2.3", 1},
		{NewNumber().SetValue(7), "-", 7},
	} {
		hs := newNumberHarness(t, tt.in, 40)
		hs.typed(tt.typed)
		hs.wantValue(tt.want)
	}
}

func TestNumberPaste(t *testing.T) {
	for name, tt := range map[string]struct {
		paste string
		want  float64
	}{
		"plain":           {"42", 42},
		"an amount":       {"$1,250.75 per month", 1250.75},
		"a real minus":    {"−8", -8},
		"scientific":      {"1.5e3", 1500},
		"styled":          {"\x1b[1m42\x1b[0m", 42},
		"with a line end": {"42\n", 42},
		"no number":       {"abc", 7},
		"too big":         {"1e400", 7},
	} {
		t.Run(name, func(t *testing.T) {
			hs := newNumberHarness(t, NewNumber().Precision(2).SetValue(7), 40)
			hs.send(tea.PasteMsg{Content: tt.paste})
			hs.wantValue(tt.want)
		})
	}

	hs := newNumberHarness(t, NewNumber().Thousands(".").SetValue(7), 40)
	hs.send(tea.PasteMsg{Content: "1.250"})
	hs.wantValue(1250)
	hs.send(tea.PasteMsg{Content: "5"}) // at the caret, now that it's being edited
	hs.wantValue(12505)
	if _, used := hs.in.Update(tea.ClipboardMsg{Content: "9"}, nil); used {
		t.Fatal("used a clipboard message that it didn't ask for")
	}
	hs.in.Blur()
	if _, used := hs.in.Update(tea.PasteMsg{Content: "9"}, nil); used {
		t.Fatal("a blurred input took a paste")
	}
}

// TestNumberLeave checks that moving the focus away ends an edit, and that
// coming back starts afresh.
func TestNumberLeave(t *testing.T) {
	var focus bloom.Focus
	in := NewNumber().SetID("n").FocusFrom(&focus).Max(100)
	focus.Set("n")
	hs := newNumberHarness(t, in, 40, bloom.WithFocus(&focus))
	hs.typed("250")
	hs.want(" −    250_    +")
	focus.Set("elsewhere")
	hs.draw()
	hs.want(" −    100     +")
	focus.Set("n")
	hs.draw()
	hs.want(" −    100     +")
	hs.typed("5")
	hs.wantValue(5)

	// Undo belongs to the edit, so it doesn't start one here.
	hs.typed("0")
	focus.Set("elsewhere")
	hs.draw()
	focus.Set("n")
	hs.draw()
	hs.send(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	hs.want(" −     50     +")

	// A key that help runs by its ID doesn't edit what was left behind either.
	hs.typed("500")
	focus.Set("elsewhere")
	hs.draw()
	focus.Set("n")
	hs.draw()
	hs.want(" −    100     +")
	if _, ok := hs.r.Run(DefaultNumberKeyMap().Edit.Backspace.ID); !ok {
		t.Fatal("backspace didn't run")
	}
	hs.wantValue(100) // clearing the whole number leaves it as it was
}

func TestNumberSetValue(t *testing.T) {
	in := NewNumber().Max(100)
	hs := newNumberHarness(t, in, 40)
	hs.typed("250")
	in.SetValue(in.Value()) // as a program that owns the value does
	hs.draw()
	hs.want(" −    250_    +")
	in.SetValue(8)
	hs.draw()
	hs.want(" −     8      +")
	hs.changes = nil
	in.SetValue(9)
	hs.wantChanges()
}

func TestNumberArrows(t *testing.T) {
	outer := 0
	in := NewNumber().Look(Inline).Stepper(Arrows).Min(0).Max(100).Suffix("px").SetValue(24).
		Keys(key.Do(key.New("test.list", "list", "up", "down", "j"), func() tea.Cmd { outer++; return nil }))
	hs := newNumberHarness(t, in, 40)
	hs.want("‹ 24 px  ›")
	hs.send(right, right, left, shiftRight)
	hs.wantValue(35)
	hs.send(up, down)
	hs.typed("j")
	hs.wantValue(35)
	if outer != 3 {
		t.Fatalf("%d keys were left to the list, want 3", outer)
	}
	// While a number is typed, left and right move the caret, and letters
	// aren't keys.
	hs.typed("50j")
	hs.send(left)
	hs.want("‹ 5_ px  ›")
	hs.typed("1")
	hs.wantValue(100) // 510
	if outer != 3 {
		t.Fatal("a letter typed into the number went to the list")
	}
	hs.send(enter)
	hs.want("‹ 100 px ›")
}

func TestNumberButtons(t *testing.T) {
	in := NewNumber().Min(0).Max(20).SetValue(5)
	in.Blur()
	hs := newNumberHarness(t, in, 40)
	hs.want(" −  5   +")
	hs.r.ClickAt(8, 0)
	hs.r.ClickAt(8, 0)
	hs.r.ClickAt(1, 0)
	hs.wantValue(6)
	if !in.Focused() {
		t.Fatal("a click on a button didn't focus the input")
	}
	hs.drag(0, tea.ModCtrl, 8)
	hs.wantValue(16)
	in.Disabled(true)
	hs.draw()
	hs.r.ClickAt(8, 0)
	hs.wantValue(16)
}

// TestNumberHold checks that a held button steps with each tick of its timer,
// while the pointer is on it and until it's let go or reaches the bound.
func TestNumberHold(t *testing.T) {
	in := NewNumber().Min(0).Max(5)
	hs := newNumberHarness(t, in, 40)
	tick := func() bool {
		cmd, used := in.Update(holdMsg{n: in, seq: in.holdSeq}, nil)
		if !used {
			t.Fatal("the timer wasn't used")
		}
		hs.draw()
		return cmd != nil
	}
	hs.send(tea.MouseClickMsg{X: 7, Y: 0, Button: tea.MouseLeft})
	hs.wantValue(1)
	tick()
	hs.wantValue(2)
	hs.send(tea.MouseMotionMsg{X: 20, Y: 0, Button: tea.MouseLeft})
	if !tick() {
		t.Fatal("the timer stopped while the pointer was off the button")
	}
	hs.wantValue(2)
	hs.send(tea.MouseMotionMsg{X: 7, Y: 0, Button: tea.MouseLeft})
	hs.wantValue(2)
	for tick() {
	}
	hs.wantValue(5)
	hs.send(tea.MouseReleaseMsg{X: 7, Y: 0, Button: tea.MouseLeft})
	in.SetValue(0)
	if tick() {
		t.Fatal("the timer went on after the button came up")
	}
	hs.wantValue(0)
	if _, used := in.Update(holdMsg{n: NewNumber()}, nil); used {
		t.Fatal("used another input's timer")
	}
}

func TestNumberScrub(t *testing.T) {
	hs := newNumberHarness(t, NewNumber().Min(0).Max(50).SetValue(10), 40)
	hs.want(" −  10  +")
	hs.drag(0, 0, 4, 6, 9)
	hs.wantChanges(12, 15)
	hs.want(" −  15  +")
	hs.drag(0, tea.ModAlt, 4, 6)
	hs.wantValue(35)
	// Past the bound and back, the number follows the pointer.
	hs.drag(0, 0, 4, 24, 14)
	hs.wantValue(45)
	hs.drag(0, 0, 4, 4)
	hs.want(" −  _5  +") // no drag is a click, which edits

	// Typing during a drag ends it, and the next one starts from the number.
	hs = newNumberHarness(t, NewNumber().Min(0).Max(50).SetValue(10), 40)
	hs.send(tea.MouseClickMsg{X: 4, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 14, Button: tea.MouseLeft})
	hs.wantValue(20)
	hs.typed("3")
	hs.send(tea.MouseReleaseMsg{X: 14, Button: tea.MouseLeft}, enter)
	hs.drag(0, 0, 4, 4)
	hs.wantValue(3)
}

// TestNumberClick checks that a click on the number starts an edit there,
// past its separators.
func TestNumberClick(t *testing.T) {
	for _, tt := range []struct {
		x    int
		want string
	}{
		{3, " −  _250   +"},
		{4, " −  _250   +"},
		{5, " −  1_50   +"},
		{6, " −  1_50   +"},
		{7, " −  12_0   +"},
		{8, " −  125_   +"},
		{9, " −  1250_  +"},
	} {
		in := NewNumber().Max(9999).Min(0).Thousands(",").SetValue(1250)
		in.Blur()
		hs := newNumberHarness(t, in, 40)
		hs.want(" −  1,250  +")
		hs.r.ClickAt(tt.x, 0)
		hs.draw()
		if hs.out != tt.want {
			t.Errorf("a click at %d drew %q, want %q", tt.x, hs.out, tt.want)
		}
	}
}

func TestNumberWheel(t *testing.T) {
	passed := 0
	in := NewNumber().Max(2)
	wheel := func(b tea.MouseButton) tea.Msg { return tea.MouseWheelMsg{X: 4, Y: 0, Button: b} }
	hs := newNumberHarness(t, in, 40)
	page := func() bloom.Child {
		return bloom.Column(in).On(on.Scroll(func(_, _ int) tea.Cmd { passed++; return nil }))
	}
	send := func(b tea.MouseButton) {
		hs.r.ViewSize(40, 3, page())
		hs.r.Update(wheel(b))
	}
	send(tea.MouseWheelUp)
	send(tea.MouseWheelRight)
	hs.wantValue(2)
	send(tea.MouseWheelUp)
	if passed != 1 {
		t.Fatal("a step past the bound wasn't left to the page")
	}
	send(tea.MouseWheelDown)
	hs.wantValue(1)
	in.Blur()
	send(tea.MouseWheelDown)
	if passed != 2 {
		t.Fatal("the wheel over a blurred input wasn't left to the page")
	}
	hs.wantValue(1)
}

func TestNumberTrack(t *testing.T) {
	in := NewNumber().Look(Inline).Stepper(Arrows).Min(0).Max(100).Step(5).Track(11).SetValue(50)
	hs := newNumberHarness(t, in, 40)
	hs.want("‹ 50  ›  ━━━━━●─────")
	hs.drag(0, 0, 11, 12, 3)
	hs.wantChanges(20, 30, 0)
	hs.drag(0, 0, 11, 39)
	hs.wantValue(100)
	hs.want("‹ 100 ›  ━━━━━━━━━━●")

	in.Track(1)
	hs.draw()
	hs.want("‹ 100 ›  ●")
	in.Track(11).Max(math.Inf(1)) // without both bounds, there's nothing to show
	hs.draw()
	hs.want("‹ 100 ›")
}

func TestNumberValidate(t *testing.T) {
	odd, busy := errors.New("must be even"), errors.New("in use")
	in := NewNumber().Validate(func(v float64) error {
		if math.Mod(v, 2) != 0 {
			return odd
		}
		return nil
	})
	hs := newNumberHarness(t, in, 40)
	hs.send(up)
	if !errors.Is(in.Err(), odd) || in.ShowsErr() {
		t.Fatalf("the error is %v, and shows: %v", in.Err(), in.ShowsErr())
	}
	hs.send(enter)
	hs.want(" −     1      +  ✗\nmust be even")
	if len(hs.submitted) > 0 {
		t.Fatal("submitted a number that isn't valid")
	}
	hs.send(up)
	hs.want(" −     2      +")
	in.SetErr(busy)
	hs.send(enter)
	if !errors.Is(in.Err(), busy) {
		t.Fatalf("submitting dropped the error: %v", in.Err())
	}
	hs.send(up, up)
	if in.Err() != nil {
		t.Fatalf("got %v after a change", in.Err())
	}
	// The end of an edit rewrites what's typed, but the number is the same.
	in.Precision(2)
	hs.typed("6")
	in.SetErr(busy)
	hs.send(enter)
	if !errors.Is(in.Err(), busy) || len(hs.submitted) > 0 {
		t.Fatalf("the error is %v after an edit, and %v was submitted", in.Err(), hs.submitted)
	}
}

func TestNumberMessages(t *testing.T) {
	in := NewNumber().SetID("n")
	cmd, _ := in.HandleKey(up, nil)
	if got := run(cmd); !slices.Equal(got, []tea.Msg{NumberChangeMsg{ID: "n", Value: 1}}) {
		t.Errorf("a step sent %v", got)
	}
	cmd, _ = in.HandleKey(enter, nil)
	if got := run(cmd); !slices.Equal(got, []tea.Msg{NumberSubmitMsg{ID: "n", Value: 1}}) {
		t.Errorf("enter sent %v", got)
	}
	for _, k := range []tea.KeyPressMsg{tab, esc} {
		if _, used := in.HandleKey(k, nil); used {
			t.Errorf("%v must be left to the program", k)
		}
	}
	in.Blur()
	if _, used := in.HandleKey(up, nil); used {
		t.Error("a blurred input took a key")
	}
}

// TestNumberNarrow checks what gives way as the room gets smaller: the track,
// the suffix, the buttons, and then the end of the number.
func TestNumberNarrow(t *testing.T) {
	in := NewNumber().Min(0).Max(5000).Suffix("ms").Track(5).SetValue(1250)
	in.Blur()
	for _, tt := range []struct {
		w    int
		want string
	}{
		{22, " −  1250 ms  +   ━●───"},
		{21, " −  1250 ms  +"},
		{14, " −  1250  +"},
		{11, "1250"},
		{6, "1250"},
		{5, "12…"},
	} {
		hs := newNumberHarness(t, in, tt.w)
		if got := strings.TrimSpace(hs.out); got != strings.TrimSpace(tt.want) {
			t.Errorf("in %d cells it drew %q, want %q", tt.w, got, tt.want)
		}
	}
	hs := newNumberHarness(t, NewNumber().Width(6).Look(Boxed).Label("Port").SetValue(8080), 40)
	hs.want(`
╭─ Port ───────╮
│ −   8080   + │
╰──────────────╯`)
	hs = newNumberHarness(t, NewNumber().Min(0).Max(9).Look(Boxed).Stepper(Stacked).Label("Replicas"), 40)
	hs.want(`
╭─ Replicas ─ ▲ ╮
│ 0             │
╰──────────── ▼ ╯`)
}

// TestNumberAlign checks that a wider field keeps the suffix next to the
// number, and puts the two of them where the styles say.
func TestNumberAlign(t *testing.T) {
	for _, tt := range []struct {
		stepper Stepper
		align   lipgloss.Position
		want    string
	}{
		{Sides, lipgloss.Center, " −     1000 ms     +"},
		{Sides, lipgloss.Left, " −  1000 ms        +"},
		{Sides, lipgloss.Right, " −        1000 ms  +"},
		{Arrows, lipgloss.Center, " ‹    1000 ms    ›"},
		{Bare, lipgloss.Left, " 1000 ms       ↕"},
	} {
		in := NewNumber().Stepper(tt.stepper).Width(10).Suffix("ms").SetValue(1000).
			StylesFunc(func(sc style.Scope) NumberStyles {
				st := NumberStylesFor(sc, Inset, tt.stepper)
				st.Align = tt.align
				return st
			})
		in.Blur()
		newNumberHarness(t, in, 40).want(tt.want)
	}
}

// A click on a button or on the track isn't one on what's around the number.
func TestNumberTakesClick(t *testing.T) {
	in := NewNumber().Min(0).Max(20).SetValue(5).Track(5)
	r, row := bloom.New(), 0
	for i, part := range []string{"less", "more", "track", "less", "more", "track", "value"} {
		in.Disabled(i >= 3)
		hit := func() tea.Cmd { row++; return nil }
		r.ViewSize(40, 1, bloom.Row(in).On(on.Click(hit), on.DoubleClick(hit)))
		at, ok := r.Frame().Rect(in.ID().Sub(part))
		if !ok {
			t.Fatalf("the %s isn't drawn", part)
		}
		r.ClickAt(at.Min.X, at.Min.Y)
		r.ClickAt(at.Min.X, at.Min.Y) // in time for a double click
		if row != 0 {
			t.Errorf("a click on the %s clicked the row", part)
		}
		row = 0
	}
}
