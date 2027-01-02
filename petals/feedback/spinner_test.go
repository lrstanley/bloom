// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"math/bits"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// onEveryPace is a time at which every spin of the package starts a step,
// because steps follow the clock. A spinner started then changes at whole
// multiples of its pace from its start.
var onEveryPace = time.UnixMilli(7_207_200 * 400)

// clocked returns a spinner of label in st whose clock starts at onEveryPace
// and stands still. The returned func moves the clock on.
func clocked(label string, st SpinnerStyles) (s *Spinner, tick func(time.Duration)) {
	at := onEveryPace
	s = NewSpinner(label).Styles(st)
	s.now = func() time.Time { return at }
	return s, func(d time.Duration) { at = at.Add(d) }
}

// line draws n on one line, w cells wide, without styles or the spaces at
// its end.
func line(n bloom.Child, w int) string {
	return strings.TrimRight(ansi.Strip(bloom.Render(w, 1, n)), " ")
}

func TestNewSpin(t *testing.T) {
	t.Parallel()

	sp := NewSpin(100*time.Millisecond, "a", "bcd", "")
	if got := sp.Width(); got != 3 {
		t.Fatalf("Width() = %d, want 3", got)
	}
	for i, want := range []string{"a  ", "bcd", "   "} {
		if got := sp.Text(i); got != want {
			t.Errorf("Text(%d) = %q, want %q", i, got, want)
		}
	}
	if got := sp.Text(-1); got != "   " {
		t.Errorf("Text(-1) = %q, want the last frame", got)
	}
	if got := sp.Period(); got != 300*time.Millisecond {
		t.Errorf("Period() = %s", got)
	}
	for _, tc := range []struct {
		d    time.Duration
		want int
	}{{0, 0}, {99 * time.Millisecond, 0}, {100 * time.Millisecond, 1}, {350 * time.Millisecond, 0}, {-time.Second, 0}} {
		if got := sp.Index(tc.d); got != tc.want {
			t.Errorf("Index(%s) = %d, want %d", tc.d, got, tc.want)
		}
	}
	if got := (Spin{}).Index(time.Second); got != 0 {
		t.Errorf("an empty spin's Index = %d", got)
	}
	if (Spin{}).Frame(3) != nil {
		t.Error("an empty spin has a frame")
	}
}

// Every frame of a spin has the same width, so what follows it doesn't move,
// and its cells are lit from 0 to 1.
func TestSpinsHoldStill(t *testing.T) {
	t.Parallel()

	for name, sp := range allSpins() {
		w := sp.Width()
		if w == 0 || sp.Len() == 0 || sp.Every <= 0 {
			t.Errorf("%s: width %d, %d frames, every %s", name, w, sp.Len(), sp.Every)
		}
		for i := range sp.Len() {
			if got := ansi.StringWidth(sp.Text(i)); got != w {
				t.Errorf("%s: frame %d is %d wide, want %d", name, i, got, w)
			}
			for _, c := range sp.Frame(i) {
				if c.Lit < 0 || c.Lit > 1 {
					t.Errorf("%s: frame %d has a cell lit %v", name, i, c.Lit)
				}
			}
		}
	}
	if got := Scanner(0).Width(); got != 2 {
		t.Errorf("Scanner(0) is %d wide, want 2", got)
	}
	if a, b := Scramble(4), Scramble(4); a.Text(5) != b.Text(5) {
		t.Error("Scramble differs from one call to the next")
	}
}

// allSpins returns every spin of the package, by name.
func allSpins() map[string]Spin {
	return map[string]Spin{
		"quad gap": QuadGap, "quad pair": QuadPair, "quad dot": QuadDot, "quad fill": QuadFill,
		"dots": Dots, "snake": Snake, "full gap": FullGap,
		"line": Line, "arc": Arc, "bounce": Bounce,
		"pulse": Pulse, "clock": Clock, "grow": Grow, "meter": Meter, "points": Points,
		"ring": Ring, "orbit": Orbit, "scanner": Scanner(6), "wave": Wave(6), "scramble": Scramble(4),
	}
}

// The quads stay on the middle two rows of the braille cell, which keeps them
// centered, and all but the fill light as many dots in every frame.
func TestQuadsCentered(t *testing.T) {
	t.Parallel()

	const middle = 0b0011_0110 // dots 2, 3, 5 and 6
	for name, tt := range map[string]struct {
		spin Spin
		dots int
	}{"gap": {QuadGap, 3}, "pair": {QuadPair, 2}, "dot": {QuadDot, 1}, "fill": {QuadFill, -1}} {
		for i := range tt.spin.Len() {
			r, _ := utf8.DecodeRuneInString(tt.spin.Text(i))
			r -= 0x2800
			if r&^middle != 0 {
				t.Errorf("%s: frame %d, %q, leaves the middle rows", name, i, tt.spin.Text(i))
			}
			if n := bits.OnesCount32(uint32(r)); tt.dots >= 0 && n != tt.dots {
				t.Errorf("%s: frame %d lights %d dots, want %d", name, i, n, tt.dots)
			}
		}
	}
}

func TestSpinnerLifecycle(t *testing.T) {
	t.Parallel()

	s, tick := clocked("Building", DefaultSpinnerStyles(style.Default().Scope))
	if s.Spinning() || s.Elapsed() != 0 || s.Outcome() != Running {
		t.Fatal("a new spinner has started")
	}
	if got := line(s, 20); got != "… Building" {
		t.Errorf("before it starts: %q", got)
	}

	if s.Start() == nil {
		t.Fatal("Start returned no command")
	}
	if !s.Spinning() {
		t.Fatal("not spinning once started")
	}
	tick(QuadGap.Every)
	if got := line(s, 20); got != "⠦ Building" {
		t.Errorf("one frame in: %q", got)
	}

	tick(2 * time.Second)
	s.Finish(Failed)
	if s.Spinning() || s.Outcome() != Failed {
		t.Fatalf("finished: spinning %v, outcome %s", s.Spinning(), s.Outcome())
	}
	tick(time.Minute)
	if got := s.Elapsed(); got != QuadGap.Every+2*time.Second {
		t.Errorf("Elapsed() = %s once finished, want it kept", got)
	}
	if got := line(s, 20); got != "✗ Building" {
		t.Errorf("finished: %q", got)
	}
	// Finishing again changes nothing.
	s.Finish(Succeeded)
	if s.Outcome() != Failed {
		t.Errorf("finished twice: %s", s.Outcome())
	}

	// Starting again resets the outcome and the time.
	s.Start()
	if s.Outcome() != Running || s.Elapsed() != 0 {
		t.Errorf("started again: %s, %s", s.Outcome(), s.Elapsed())
	}
	s.Finish(Running)
	if got := line(s, 20); got != "… Building" {
		t.Errorf("stopped without a mark: %q", got)
	}
}

func TestSpinnerOutcomes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		o    Outcome
		want string
	}{{Succeeded, "✓"}, {Failed, "✗"}, {Warned, "!"}, {Canceled, "–"}} {
		o, want := tc.o, tc.want
		s, _ := clocked("", SpinnerStylesFor(style.Default().Scope, Scanner(4)))
		s.Start()
		s.Finish(o)
		// The mark takes the same width as the spin, so the label
		// doesn't move.
		if got := ansi.Strip(bloom.Render(4, 1, s)); got != want+"   " {
			t.Errorf("%s: %q", o, got)
		}
	}
	if got := Outcome(9).String(); got != "outcome(9)" {
		t.Errorf("String() = %q", got)
	}
}

func TestSpinnerElapsed(t *testing.T) {
	t.Parallel()

	s, tick := clocked("Deploying", DefaultSpinnerStyles(style.Default().Scope))
	s.ShowElapsed(2 * time.Second).SlowAfter(time.Minute)
	s.Start()
	if got := line(s, 30); got != "⠴ Deploying" {
		t.Errorf("before it's shown: %q", got)
	}
	tick(2 * time.Second)
	if got := line(s, 30); got != "⠴ Deploying 2s" {
		t.Errorf("once shown: %q", got)
	}
	tick(time.Minute + 2*time.Second + QuadGap.Every)
	if got := line(s, 30); got != "⠖ Deploying 1m04s" {
		t.Errorf("a minute in: %q", got)
	}

	// Once it's slow, the time is in the warning tone.
	slow := s.st().Slow.Render("1m04s")
	if !strings.Contains(bloom.Render(30, 1, s), slow) {
		t.Errorf("the time isn't drawn slow: %q", bloom.Render(30, 1, s))
	}

	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "0s"},
		{999 * time.Millisecond, "0s"},
		{59 * time.Second, "59s"},
		{time.Minute, "1m00s"},
		{61*time.Minute + 5*time.Second, "1h01m"},
		{-time.Second, "0s"},
	} {
		if got := formatElapsed(tc.d); got != tc.want {
			t.Errorf("formatElapsed(%s) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestSpinnerDelay(t *testing.T) {
	t.Parallel()

	s, tick := clocked("Saving", DefaultSpinnerStyles(style.Default().Scope))
	s.Delay(300 * time.Millisecond).Start()
	if got := line(s, 20); got != "" {
		t.Errorf("shown during its delay: %q", got)
	}
	tick(300 * time.Millisecond)
	if got := line(s, 20); got == "" {
		t.Error("hidden once its delay is up")
	}

	// A spinner that finishes before its delay has passed shows its mark.
	s.Start()
	tick(100 * time.Millisecond)
	s.Finish(Succeeded)
	if got := line(s, 20); got != "✓ Saving" {
		t.Errorf("finished during its delay: %q", got)
	}
}

// With motion off, or reduced for a spin wider than a cell, the spin is
// replaced by "…" and doesn't move.
func TestSpinnerStill(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		level anim.MotionLevel
		spin  Spin
	}{{anim.Reduced, Scanner(3)}, {anim.Off, Scanner(3)}, {anim.Off, Dots}} {
		st := SpinnerStylesFor(style.Default().Scope, tt.spin)
		st.Motion, st.Ellipsis, st.Shimmer = tt.level, true, time.Second
		s, tick := clocked("Thinking", st)
		s.Start()
		tick(450 * time.Millisecond)
		if got, want := line(s, 20), "…"+strings.Repeat(" ", tt.spin.Width())+"Thinking…"; got != want {
			t.Errorf("motion %d: %q", tt.level, got)
		}
		if d := s.metronome().dueIn(); d < parkFor-time.Second {
			t.Errorf("motion %d: beats in %s, where nothing moves", tt.level, d)
		}
	}

	// Where colors can be mixed, "…" fades in and out while motion
	// is reduced.
	st := SpinnerStylesFor(truecolor(), Scanner(2))
	st.Motion = anim.Reduced
	s, tick := clocked("", st)
	s.Start()
	a := bloom.Render(1, 1, s)
	if d := s.metronome().dueIn(); d > time.Second/15 {
		t.Fatalf("it doesn't breathe: the next beat in %s", d)
	}
	tick(breathe / 2)
	if b := bloom.Render(1, 1, s); a == b || ansi.Strip(b) != "…" {
		t.Errorf("a breath doesn't change its color: %q, then %q", a, b)
	}
}

// With motion reduced, a spin one cell wide turns as it does with full motion.
// The ellipsis and shimmer of its label stay still.
func TestSpinnerReducedTurns(t *testing.T) {
	t.Parallel()

	for name, sp := range allSpins() {
		if sp.Width() != 1 {
			continue
		}
		st := SpinnerStylesFor(truecolor(), sp)
		st.Motion, st.Ellipsis, st.Shimmer = anim.Reduced, true, time.Second
		s, tick := clocked("Thinking", st)
		s.Start()
		for i := range sp.Len() {
			if got, want := line(s, 20), sp.Text(i)+" Thinking…"; got != want {
				t.Errorf("%s: frame %d is %q, want %q", name, i, got, want)
			}
			if d := s.metronome().dueIn(); d > sp.Every {
				t.Errorf("%s: the next beat is in %s, want at most %s", name, d, sp.Every)
			}
			tick(sp.Every)
		}
	}
}

// The ellipsis counts up and always takes the same width.
func TestSpinnerEllipsis(t *testing.T) {
	t.Parallel()

	// The dots change with a frame of the spin, so use one that has a frame
	// at each of their steps.
	st := SpinnerStylesFor(style.Default().Scope, Dots)
	st.Ellipsis = true
	s, tick := clocked("Thinking", st)
	s.ShowElapsed(0).Start()
	for _, want := range []string{"Thinking    0s", "Thinking.   0s", "Thinking..  0s", "Thinking... 1s"} {
		if got := line(s, 30); !strings.HasSuffix(got, want) {
			t.Errorf("%q, want it to end %q", got, want)
		}
		tick(400 * time.Millisecond)
	}
}

// The band of the shimmer brightens the part of the label it's on. The rest
// of the label stays dull, and the text doesn't change.
func TestShimmer(t *testing.T) {
	t.Parallel()

	for name, sc := range map[string]style.Scope{"truecolor": truecolor(), "16": style.Default().Scope} {
		st := DefaultSpinnerStyles(sc)
		st.Shimmer = time.Second
		label := "Thinking about it"
		// Halfway through, the band is in the middle of the label.
		got := shimmer(&st, label, st.Shimmer/2, ansi.GraphemeWidth)
		if ansi.Strip(got) != label {
			t.Errorf("%s: the text changed: %q", name, ansi.Strip(got))
		}
		if !strings.HasPrefix(got, strings.TrimSuffix(st.Dull.Render("Thinki"), "\x1b[m")) {
			t.Errorf("%s: the start isn't dull: %q", name, got)
		}
		if !strings.Contains(got, "\x1b[1") {
			t.Errorf("%s: no bright band in the middle: %q", name, got)
		}
		// At the start, the band hasn't reached the label.
		if start := shimmer(&st, label, 0, ansi.GraphemeWidth); start != st.Dull.Render(label) {
			t.Errorf("%s: a band at the start: %q", name, start)
		}
	}
}

// With a gradient that flows, the same cell changes color over time. Where
// colors can't be mixed, each cell takes the color of one of the tones.
func TestGradient(t *testing.T) {
	t.Parallel()

	st := SpinnerStylesFor(truecolor(), Line, style.Primary, style.Secondary)
	if len(st.Gradient) != 2 || st.Flow <= 0 {
		t.Fatalf("gradient %v, flow %s", st.Gradient, st.Flow)
	}
	if a, b := st.color(0, 1, 0), st.color(0, 1, st.Flow/2); a == b {
		t.Error("the gradient doesn't flow")
	}
	if got := st.color(0, 1, st.Flow/2); !blend.Same(got, st.Gradient[1]) {
		t.Errorf("halfway through the flow, %v, want the last stop %v", got, st.Gradient[1])
	}

	st16 := SpinnerStylesFor(style.Default().Scope, Line, style.Primary, style.Secondary)
	for _, d := range []time.Duration{0, st16.Flow / 5, st16.Flow / 3, st16.Flow / 2} {
		c := st16.color(0, 1, d)
		if !blend.Same(c, st16.Gradient[0]) && !blend.Same(c, st16.Gradient[1]) {
			t.Errorf("with 16 colors, a mixed color %v", c)
		}
	}
}

func TestSpinnerUpdate(t *testing.T) {
	t.Parallel()

	st := DefaultSpinnerStyles(style.Default().Scope)
	st.Motion = anim.Off
	s, _ := clocked("", st)
	other, _ := clocked("", st)
	s.ShowElapsed(0).Start()
	other.Metronome(NewMetronome()).Start()
	if cmd, used := s.Update(beatMsg{m: other.metronome(), gen: other.metronome().gen}); used || cmd != nil {
		t.Error("used the beat of a metronome given to another spinner")
	}
	m := s.metronome()
	if cmd, used := s.Update(beatMsg{m: m, gen: m.gen}); !used || cmd == nil {
		t.Error("its own beat asked for no other")
	}
	s.Finish(Succeeded)
	if cmd, used := s.Update(beatMsg{m: m, gen: m.gen}); used || cmd != nil {
		t.Errorf("a finished spinner: used its beat %v, asked for another %v", used, cmd != nil)
	}
	if cmd, used := s.Update(tea.KeyPressMsg{Code: 'a'}); used || cmd != nil {
		t.Error("a finished spinner used a key")
	}
}

// Reversed, the frames run last to first, the gradient flows the other way,
// and the shimmer sweeps from the right.
func TestSpinnerReverse(t *testing.T) {
	t.Parallel()

	st := SpinnerStylesFor(style.Default().Scope, Dots)
	st.Reverse = true
	s, tick := clocked("", st)
	s.Start()
	var got []string
	for range 4 {
		got = append(got, line(s, 1))
		tick(Dots.Every)
	}
	if want := []string{"⠏", "⠇", "⠧", "⠦"}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("reversed dots: %v, want %v", got, want)
	}

	fwd := SpinnerStylesFor(truecolor(), Wave(6), style.Primary, style.Secondary)
	rev := fwd
	rev.Reverse = true
	for _, d := range []time.Duration{fwd.Flow / 7, fwd.Flow / 3} {
		if a, b := fwd.color(0, 6, d), rev.color(0, 6, fwd.Flow-d); !blend.Same(a, b) {
			t.Errorf("at %s, reversed isn't the forward flow run back: %v, %v", d, a, b)
		}
	}

	fwd.Shimmer, rev.Shimmer = time.Second, time.Second
	label := "Thinking about it"
	// A quarter of the way through, the band is near the start of the label,
	// or near its end if reversed.
	early := fwd.Shimmer / 4
	if at := bandAt(shimmer(&fwd, label, early, ansi.GraphemeWidth)); at < 0 || at > 4 {
		t.Errorf("forward, the band is at %d, want it near the start", at)
	}
	if at := bandAt(shimmer(&rev, label, early, ansi.GraphemeWidth)); at < 10 {
		t.Errorf("reversed, the band is at %d, want it near the end", at)
	}
}

// bandAt returns the first cell of the shimmer's band in s, which is the
// first bold cell, or -1 if there's no band.
func bandAt(s string) int {
	before, _, found := strings.Cut(s, "\x1b[1")
	if !found {
		return -1
	}
	return ansi.StringWidth(before)
}

// During an entrance, each part of the spinner is a dim "·" of the same
// width until its turn comes. All of them are in by the end of the entrance,
// which is counted from when the spinner shows.
func TestSpinnerEntrance(t *testing.T) {
	t.Parallel()

	st := DefaultSpinnerStyles(style.Default().Scope)
	st.Entrance = time.Second
	s, tick := clocked("Tuning in", st)
	s.Delay(200 * time.Millisecond).Start()
	tick(200 * time.Millisecond) // the spinner shows, and its entrance starts
	partly := false
	for range 10 {
		got := line(s, 30)
		if w := ansi.StringWidth(got); w != len("⠋ Tuning in")-2 {
			t.Errorf("%q is %d cells wide", got, w)
		}
		in := strings.ContainsAny(got, "Tuning")
		if in && strings.Contains(got, "·") {
			partly = true
		}
		tick(100 * time.Millisecond)
	}
	if !partly {
		t.Error("never part of the way in")
	}
	if got := line(s, 30); !strings.HasSuffix(got, " Tuning in") || strings.Contains(got, "·") {
		t.Errorf("once in: %q", got)
	}

	// Without full motion, everything shows at once.
	st.Motion = anim.Reduced
	s, _ = clocked("Tuning in", st)
	s.Start()
	if got := line(s, 30); got != "⠴ Tuning in" {
		t.Errorf("reduced motion: %q", got)
	}
}

func TestScrambleOf(t *testing.T) {
	t.Parallel()

	sp := ScrambleOf(5, "01あ")
	for i := range sp.Len() {
		for _, c := range sp.Frame(i) {
			if c.Glyph != "0" && c.Glyph != "1" {
				t.Fatalf("frame %d has %q, which isn't one of its glyphs, one cell wide", i, c.Glyph)
			}
		}
	}
	if sp.Width() != 5 {
		t.Errorf("width %d", sp.Width())
	}
	if got, want := ScrambleOf(3, "あ").Text(0), Scramble(3).Text(0); got != want {
		t.Errorf("without glyphs one cell wide: %q, want Scramble's %q", got, want)
	}
}

// The mix halfway between two bright colors is still bright, because it
// doesn't pass through gray.
func TestMixKeepsColor(t *testing.T) {
	t.Parallel()

	r, g, b, _ := blend.Mix(lipgloss.Color("#0000ff"), lipgloss.Color("#ffff00"), 0.5).RGBA()
	hi, lo := max(r, g, b)>>8, min(r, g, b)>>8
	if hi-lo < 40 {
		t.Errorf("blue to yellow, halfway: %d, %d, %d is gray", r>>8, g>>8, b>>8)
	}
}
