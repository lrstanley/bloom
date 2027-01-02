// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"errors"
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
	arrowUp    = tea.KeyPressMsg{Code: tea.KeyUp}
	arrowDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	arrowLeft  = tea.KeyPressMsg{Code: tea.KeyLeft}
	arrowRight = tea.KeyPressMsg{Code: tea.KeyRight}
	home       = tea.KeyPressMsg{Code: tea.KeyHome}
	end        = tea.KeyPressMsg{Code: tea.KeyEnd}
)

// strategies returns the options the tests choose from.
func strategies() []Option[string] {
	return []Option[string]{
		{Value: "rolling", Label: "Rolling", Detail: "one pod at a time", Key: "r"},
		{Value: "bluegreen", Label: "Blue/green", Detail: "swap all at once", Key: "b"},
		{Value: "canary", Label: "Canary", Detail: "send 5% first", Disabled: true, Why: "needs a mesh"},
		{Value: "recreate", Label: "Recreate", Key: "alt+e"},
	}
}

// choiceHarness draws a choice with a root that has the model's focus. As a
// program does, it gives every message to the root, which routes the keys,
// and to the choice's Update.
type choiceHarness struct {
	t      *testing.T
	r      *bloom.Root
	focus  bloom.Focus
	c      *Choice[string]
	now    time.Time
	chosen []string
	w, h   int
	out    string
}

func newChoiceHarness(t *testing.T, c *Choice[string], look ChoiceLook) *choiceHarness {
	t.Helper()
	h := &choiceHarness{t: t, c: c, now: time.Unix(0, 0), w: 60, h: 10}
	h.r = bloom.New(bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	c.FocusFrom(&h.focus).Styles(ChoiceStylesFor(sc, look, style.Primary)).OnChange(func(m ChoiceMsg[string]) tea.Cmd {
		h.chosen = append(h.chosen, m.Value)
		return nil
	})
	c.now = func() time.Time { return h.now }
	h.draw()
	return h
}

func (h *choiceHarness) draw() { h.out = screen(h.r.Render(h.w, h.h, h.c)) }

func (h *choiceHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		h.r.Update(msg)
		h.c.Update(msg)
		h.draw()
	}
}

func (h *choiceHarness) want(values ...string) {
	h.t.Helper()
	if strings.Join(h.chosen, ",") != strings.Join(values, ",") {
		h.t.Fatalf("chose %v, want %v", h.chosen, values)
	}
}

func (h *choiceHarness) value() string {
	v, _ := h.c.Value()
	return v
}

func TestChoiceKeys(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Radios)
	if h.value() != "rolling" {
		t.Fatalf("starts on %q, want the first", h.value())
	}
	c.Focus()

	// Moving with the arrows also chooses, and passes over options that
	// can't be chosen.
	h.send(arrowDown)
	h.want("bluegreen")
	h.send(arrowDown)
	h.want("bluegreen", "recreate")
	h.send(arrowUp, arrowLeft)
	h.want("bluegreen", "recreate", "bluegreen", "rolling")

	// At the first or last option, the key goes on to the nodes around
	// the choice.
	if _, used := h.r.Key(arrowUp); used {
		t.Fatal("up at the first option was used")
	}
	h.send(end, home)
	h.want("bluegreen", "recreate", "bluegreen", "rolling", "recreate", "rolling")

	// An option's key chooses it, including a key with modifiers.
	h.send(letter('b'), tea.KeyPressMsg{Code: 'e', Mod: tea.ModAlt})
	h.want("bluegreen", "recreate", "bluegreen", "rolling", "recreate", "rolling", "bluegreen", "recreate")
}

func TestChoiceHandleKey(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself passes them to HandleKey.
	c := NewChoice(strategies()...)
	var got []string
	c.OnChange(func(m ChoiceMsg[string]) tea.Cmd { got = append(got, m.Value); return nil })
	if _, used := c.HandleKey(arrowDown); used {
		t.Fatal("used a key without focus")
	}
	c.Focus()
	if _, used := c.HandleKey(arrowRight); !used {
		t.Fatal("didn't use right")
	}
	if _, used := c.HandleKey(letter('x')); used {
		t.Fatal("used a key it has no binding for")
	}
	c.HandleKey(letter('r'))
	if strings.Join(got, ",") != "bluegreen,rolling" {
		t.Fatalf("chose %v", got)
	}

	// Without OnChange, it sends a ChoiceMsg.
	c.OnChange(nil)
	cmd, _ := c.HandleKey(arrowDown)
	if msg, ok := cmd().(ChoiceMsg[string]); !ok || msg.Value != "bluegreen" || msg.Index != 1 || msg.ID != c.ID() {
		t.Fatalf("sent %#v", cmd())
	}
}

func TestChoiceDisabledWhy(t *testing.T) {
	t.Parallel()

	opts := strategies()
	opts[2].Key = "c"
	c := NewChoice(opts...)
	h := newChoiceHarness(t, c, Radios)
	c.Focus()

	// The key of an option that can't be chosen shows why, and
	// chooses nothing.
	h.send(letter('c'))
	h.want()
	if !c.pinnedAt(2) {
		t.Fatal("why didn't show")
	}
	h.now = h.now.Add(redraw.TipFor)
	if c.pinnedAt(2) {
		t.Fatal("why still shows")
	}

	// A disabled choice takes no keys, clicks or focus.
	c.Disabled(true)
	if c.Focused() {
		t.Fatal("focused while disabled")
	}
	h.send(down(5, 0), up(5, 0))
	h.want()
}

func TestChoiceClick(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Radios)

	// A click on an option, including its detail, chooses the option and
	// focuses the choice.
	h.send(down(6, 3), up(6, 3))
	h.want("bluegreen")
	if !c.Focused() {
		t.Fatal("a click didn't focus it")
	}
	h.send(down(2, 4), up(2, 4))
	h.want("bluegreen")
	if !c.pinnedAt(2) {
		t.Fatal("a click on a disabled option didn't show why")
	}
	h.send(down(2, 6), up(2, 6))
	h.want("bluegreen", "recreate")
}

func TestChoiceSegmentsClick(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Segments)
	if h.out != "│ Rolling  Blue/green  Canary  Recreate │" {
		t.Fatalf("drew %q", h.out)
	}
	h.send(down(14, 0), up(14, 0))
	h.want("bluegreen")
	h.send(down(34, 0), up(34, 0))
	h.want("bluegreen", "recreate")
}

func TestChoiceSlide(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Segments)
	st := ChoiceStylesFor(style.Default().Scope, Segments, style.Primary)
	if !st.Slide.Enabled() {
		t.Skip("motion is off")
	}
	st.Slide.Ease = nil // linear, to measure
	c.Styles(st)
	at := func() (x, w float64) {
		x, w, _ = c.thumb(&st)
		return x, w
	}
	if x, w := at(); x != 1 || w != 9 {
		t.Fatalf("thumb at %v+%v, want on Rolling", x, w)
	}

	// The thumb slides to the chosen option, across the options between.
	c.Focus()
	h.send(end)
	h.want("recreate")
	if x, w := at(); x != 1 || w != 9 {
		t.Fatalf("thumb at %v+%v as the slide starts", x, w)
	}
	if !c.frames.Animating() {
		t.Fatal("no frames for the slide")
	}
	h.now = h.now.Add(st.Slide.Duration / 2)
	if x, w := at(); x != 15.5 || w != 9.5 {
		t.Fatalf("thumb at %v+%v halfway", x, w)
	}

	// If another option is chosen during the slide, the thumb turns from
	// where it is.
	h.send(home)
	if x, w := at(); x != 15.5 || w != 9.5 {
		t.Fatalf("thumb at %v+%v as it turns", x, w)
	}
	h.now = h.now.Add(st.Slide.Duration)
	if x, w := at(); x != 1 || w != 9 {
		t.Fatalf("thumb at %v+%v at the end", x, w)
	}
	// Once the slide is over, the next message to the choice stops
	// its frames.
	h.c.Update(tea.FocusMsg{})
	if c.frames.Animating() {
		t.Fatal("frames still run once the slide is over")
	}

	// With motion reduced or off, the thumb moves at once.
	for _, l := range []anim.MotionLevel{anim.Reduced, anim.Off} {
		th := style.New(style.Derive(style.Colors{}, style.DepthNone), style.WithMotion(l))
		if ChoiceStylesFor(th.Scope, Segments, style.Primary).Slide.Enabled() {
			t.Fatalf("motion %v still slides", l)
		}
	}
}

func TestChoiceSlideOff(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Segments)
	st := c.st()
	st.Slide = style.Transition{}
	c.Styles(st).Focus()
	h.send(arrowRight)
	if x, _, _ := c.thumb(&st); x != 10 {
		t.Fatalf("thumb at %v, want on Blue/green at once", x)
	}
	if c.frames.Animating() {
		t.Fatal("frames without a slide")
	}
}

func TestChoiceSetOptions(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	c.SetValue("recreate")
	if c.Index() != 3 {
		t.Fatalf("SetValue chose %d", c.Index())
	}
	// The value chosen stays chosen if it's still an option.
	c.SetOptions(strategies()[2:]...)
	if v, _ := c.Value(); v != "recreate" || c.Index() != 1 {
		t.Fatalf("kept %q at %d", v, c.Index())
	}
	// Otherwise, the first option that can be chosen is chosen.
	c.SetOptions(strategies()[:2]...)
	if v, _ := c.Value(); v != "rolling" {
		t.Fatalf("chose %q", v)
	}
	c.Clear()
	if _, ok := c.Value(); ok || c.Index() != -1 {
		t.Fatal("Clear left one chosen")
	}
	// If none was chosen, none is chosen after SetOptions.
	c.SetOptions(strategies()[:2]...)
	if c.Index() != -1 {
		t.Fatalf("SetOptions chose %d after Clear", c.Index())
	}
	// With none chosen, down chooses the first option and up the last.
	c.Focus()
	c.HandleKey(arrowUp)
	if c.Index() != 1 {
		t.Fatalf("up from none chose %d", c.Index())
	}
	if c.SetValue("nope") {
		t.Fatal("SetValue found a value that isn't there")
	}
}

func TestChoiceHelp(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Radios)
	c.Focus()
	h.draw()
	help := func() map[string]string {
		out := map[string]string{}
		for _, s := range h.r.Bindings() {
			for _, b := range s.Bindings {
				if !b.Hidden {
					out[b.Label] = b.Glyph()
				}
			}
		}
		return out
	}
	if got := help(); got["previous option"] != key.Format("up") {
		t.Fatalf("down, help shows previous as %q", got["previous option"])
	}
	c.Across(true)
	h.draw()
	got := help()
	if got["previous option"] != key.Format("left") || got["next option"] != key.Format("right") {
		t.Fatalf("across, help shows %q and %q", got["previous option"], got["next option"])
	}
	for _, label := range []string{"Rolling", "Blue/green", "Recreate"} {
		if _, ok := got[label]; !ok {
			t.Fatalf("help doesn't list %s's key: %v", label, got)
		}
	}

	// Help can run an option's key by the ID of its binding.
	if _, ok := h.r.Run(string(c.ID().Sub(1))); !ok {
		t.Fatal("Root.Run didn't run Blue/green's key")
	}
	h.want("bluegreen")
}

// A choice shows the keyboard's focus only after a key is pressed, as a
// button does.
func TestChoiceFocusVisible(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Radios)
	c.Styles(ChoiceStylesFor(style.Default().Scope, Radios, style.Primary))
	underlined := func() bool {
		return strings.Contains(h.r.Render(h.w, h.h, c), "\x1b[4mBlue/green")
	}
	h.send(down(6, 2), up(6, 2))
	if !c.Focused() || underlined() {
		t.Fatalf("a click: focused %v, shows it %v", c.Focused(), underlined())
	}
	h.send(letter('x'))
	if !underlined() {
		t.Fatal("a key didn't show the focus")
	}
}

func TestChoiceCycle(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...)
	h := newChoiceHarness(t, c, Cycle)
	// The cycle is as wide as the widest option, so that the arrows
	// don't move.
	if h.out != "‹  Rolling   ›" {
		t.Fatalf("drew %q", h.out)
	}
	c.Focus()

	// Left and right wrap around, and pass over options that can't
	// be chosen.
	h.send(arrowLeft)
	h.want("recreate")
	h.send(arrowRight, arrowRight)
	h.want("recreate", "rolling", "bluegreen")
	h.send(arrowRight)
	h.want("recreate", "rolling", "bluegreen", "recreate")

	// Up and down go to the nodes around the cycle, for example a list
	// of settings.
	for _, k := range []tea.KeyPressMsg{arrowUp, arrowDown} {
		if _, used := h.r.Key(k); used {
			t.Fatalf("%s was used", k)
		}
	}

	// A click on an arrow steps in its direction.
	h.send(down(0, 0), up(0, 0))
	h.want("recreate", "rolling", "bluegreen", "recreate", "bluegreen")
	h.send(down(13, 0), up(13, 0))
	h.want("recreate", "rolling", "bluegreen", "recreate", "bluegreen", "recreate")
	if h.out != "‹  Recreate  ›" {
		t.Fatalf("drew %q", h.out)
	}
}

func TestChoiceRequired(t *testing.T) {
	t.Parallel()

	c := NewChoice(strategies()...).Required(true)
	h := newChoiceHarness(t, c, Radios)
	if c.Index() != -1 {
		t.Fatalf("a required choice starts on %d", c.Index())
	}
	if !errors.Is(c.Err(), ErrRequired) || c.ShowsErr() || strings.Contains(h.out, "required") {
		t.Fatalf("error %v, shows it %v, before Check", c.Err(), c.ShowsErr())
	}
	if err := c.Check(); !errors.Is(err, ErrRequired) {
		t.Fatalf("Check returned %v", err)
	}
	h.draw()
	if !strings.Contains(h.out, "✗ required") {
		t.Fatalf("Check didn't show the error:\n%s", h.out)
	}

	// Choosing an option clears the error.
	c.Focus()
	h.send(arrowDown)
	h.want("rolling")
	if c.Err() != nil || strings.Contains(h.out, "required") {
		t.Fatalf("error %v after choosing:\n%s", c.Err(), h.out)
	}

	// Required doesn't clear an option that was already set. Turning
	// Required off, on a choice nobody has touched, chooses the
	// first option.
	if v, _ := NewChoice(strategies()...).Select(1).Required(true).Value(); v != "bluegreen" {
		t.Fatalf("Required cleared %q", v)
	}
	if v, _ := NewChoice(strategies()...).Required(true).Required(false).Value(); v != "rolling" {
		t.Fatalf("Required(false) chose %q", v)
	}
	// SetOptions leaves a required choice that nobody has touched with
	// none chosen.
	r := NewChoice(strategies()...).Required(true)
	r.SetOptions(strategies()[1:]...)
	if r.Index() != -1 {
		t.Fatalf("SetOptions chose %d", r.Index())
	}
}

// An option's key wins over the keys that move, for example "l".
func TestChoiceKeyOverMove(t *testing.T) {
	t.Parallel()

	c := NewChoice(
		Option[string]{Value: "metrics", Label: "Metrics", Key: "m"},
		Option[string]{Value: "traces", Label: "Traces"},
		Option[string]{Value: "logs", Label: "Logs", Key: "l"},
	)
	h := newChoiceHarness(t, c, Segments)
	c.Focus()
	h.send(letter('l'))
	h.want("logs")
}

// StepBy passes over what can't be chosen, and stops at the ends unless the choice cycles.
func TestChoiceStepBy(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		from, n int
		look    ChoiceLook
		want    int
	}{
		{0, 1, Radios, 2},
		{2, -1, Radios, 0},
		{0, 2, Segments, 3},
		{0, 9, Segments, 3},
		{3, 1, Segments, 3},
		{0, -1, Segments, 0},
		{0, 0, Segments, 0},
		{3, 1, Cycle, 0},
		{0, -1, Cycle, 3},
		{0, 4, Cycle, 2},
		{2, -6, Cycle, 2},
		{-1, 1, Radios, 0},
		{-1, -1, Radios, 3},
		{-1, 2, Cycle, 2},
	} {
		sent := 0
		c := NewChoice(Option[string]{Value: "a"}, Option[string]{Value: "b", Disabled: true}, Option[string]{Value: "c"}, Option[string]{Value: "d"}).
			Look(tt.look).Select(tt.from).OnChange(func(ChoiceMsg[string]) tea.Cmd { sent++; return nil })
		c.StepBy(tt.n)
		want := 0
		if tt.want != tt.from {
			want = 1
		}
		if c.Index() != tt.want || sent != want {
			t.Errorf("%v: %d from %d is %d, sent %d times, want %d", tt.look, tt.n, tt.from, c.Index(), sent, tt.want)
		}
	}
	c := NewChoice(Option[int]{Value: 1}, Option[int]{Value: 2}).Disabled(true)
	c.StepBy(1)
	if c.Index() != 0 {
		t.Error("it stepped while disabled")
	}
}
