// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"image"
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// run draws b as a program does for d, unless hidden, and returns how many frames came.
func run(b *Backdrop, cmd tea.Cmd, d time.Duration, hidden bool) (frames int, next tea.Cmd) {
	ui := bloom.New(bloom.WithTheme(truecolor()))
	for end := time.Now().Add(d); cmd != nil && time.Now().Before(end); frames++ {
		if !hidden {
			ui.ViewSize(20, 6, b)
		}
		cmd, _ = b.Update(cmd())
	}
	return frames, cmd
}

func TestClockRuns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := New(Plasma).FPS(20).Speed(2)
		frames, _ := run(b, b.Start(), 2*time.Second, false)
		if frames < 38 || frames > 41 {
			t.Errorf("drew %d frames in 2s, want about 40", frames)
		}
		if at := b.clock.at.Seconds(); math.Abs(at-4) > 0.2 {
			t.Errorf("the scene is %.2fs in, want 4s at twice the speed", at)
		}
		if b.Start() != nil {
			t.Error("a second Start asks for frames of its own")
		}
	})
}

// Out of sight, a scene stands still and asks for hardly any frames. It goes on from where it
// was.
func TestClockHidden(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := New(Plasma)
		_, cmd := run(b, b.Start(), time.Second, false)
		at := b.clock.at
		frames, cmd := run(b, cmd, time.Minute, true)
		if frames > 13 {
			t.Errorf("drew %d frames in a minute out of sight", frames)
		}
		if moved := b.clock.at - at; moved > b.clock.every {
			t.Errorf("moved on by %v out of sight", moved)
		}
		at = b.clock.at
		if frames, _ = run(b, cmd, time.Second, false); frames < 20 {
			t.Errorf("drew %d frames in the second after", frames)
		}
		if moved := (b.clock.at - at).Seconds(); moved < 0.9 || moved > 1.3 {
			t.Errorf("moved on by %.2fs in the second after", moved)
		}
	})
}

// A frame that waits for the scene to be in sight comes as soon as it is.
func TestClockShown(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b, start := New(Plasma), time.Now()
		cmd, done := b.Start(), make(chan tea.Msg)
		go func() { done <- cmd() }()
		time.Sleep(time.Second)
		bloom.New().Render(20, 6, b)
		<-done
		if took := time.Since(start); took != time.Second {
			t.Errorf("the frame came after %v, want it when it was laid out", took)
		}
	})
}

func TestClockUnfocused(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		after  time.Duration
		paused bool
	}{
		"pauses": {10 * time.Second, true},
		"never":  {-1, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				b := New(Plasma).PauseAfter(tt.after)
				cmd := b.Start()
				if _, used := b.Update(tea.BlurMsg{}); used {
					t.Error("it kept the blur from others")
				}
				frames, cmd := run(b, cmd, 20*time.Second, false)
				if paused := cmd == nil; paused != tt.paused {
					t.Fatalf("paused is %v, want %v", paused, tt.paused)
				}
				if most := 210; frames > most {
					t.Errorf("drew %d frames without focus, want at most %d", frames, most)
				}
				if !b.Started() {
					t.Error("a pause isn't a stop")
				}
				cmd, _ = b.Update(tea.FocusMsg{})
				if (cmd != nil) != tt.paused {
					t.Errorf("focus returned a command: %v", cmd != nil)
				}
			})
		})
	}
}

// Stop and Start in quick succession don't leave two loops of frames.
func TestClockRestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := New(Plasma)
		old := b.Start()
		b.Stop()
		if b.Start() == nil {
			t.Fatal("it didn't start again")
		}
		bloom.New().Render(20, 6, b)
		if cmd, used := b.Update(old()); cmd != nil || !used {
			t.Errorf("a frame from before it stopped goes on: %v, used: %v", cmd != nil, used)
		}
		if _, used := New(Plasma).Update(old()); used {
			t.Error("another backdrop used the frame")
		}
	})
}

// With less motion there's one still frame, which doesn't depend on how long the scene ran.
func TestStill(t *testing.T) {
	t.Parallel()
	still := style.New(truecolor().Palette(), style.WithMotion(anim.Reduced))
	for _, s := range Scenes() {
		ui := bloom.New(bloom.WithTheme(still))
		b := New(s)
		want := ui.Render(60, 20, b)
		if ansi.Strip(want) == strings.Repeat(" ", 60) {
			t.Errorf("%v: the still frame is empty", s)
		}
		if b.Start() != nil {
			t.Errorf("%v: it starts", s)
		}
		b.clock.at = 3 * time.Second
		if ui.Render(60, 20, b) != want {
			t.Errorf("%v: it moved", s)
		}
	}
}

// What's drawn again has to look like what's drawn from nothing, and only a scene that changed
// is drawn again.
func TestChanged(t *testing.T) {
	t.Parallel()
	area := image.Rect(0, 0, 40, 12)
	var b *Backdrop
	at := func(hole image.Rectangle) view {
		var v view
		bloom.New(bloom.WithTheme(truecolor())).Render(40, 12, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			v = b.layout(ctx, hole)
			return nil
		}))
		return v
	}
	for name, tt := range map[string]struct {
		change func()
		hole   image.Rectangle
		same   bool
	}{
		"nothing":  {change: func() {}, same: true},
		"the time": {change: func() { b.clock.at += time.Second }},
		"seed":     {change: func() { b.Seed(4) }},
		"scene":    {change: func() { b.Show(Aurora) }},
		"tone":     {change: func() { b.Tone(style.Danger) }},
		"strength": {change: func() { b.Strength(0.2) }},
		"content":  {change: func() {}, hole: image.Rect(3, 3, 9, 5)},
	} {
		b = New(Plasma)
		prev := at(image.Rectangle{})
		tt.change()
		if got := at(tt.hole).Changed(prev, area).Empty(); got != tt.same {
			t.Errorf("%s: same is %v, want %v", name, got, tt.same)
		}
	}
}

func TestBehind(t *testing.T) {
	t.Parallel()
	const text = "Sign in to go on"
	for _, s := range Scenes() {
		for name, th := range depths() {
			b := New(s)
			lines := strings.Split(ansi.Strip(bloom.New(bloom.WithTheme(th)).Render(60, 15, b.Behind(bloom.Text(text)))), "\n")
			// The blanks of the text stay blank, and so does what's right beside it.
			if got := lines[7]; !strings.Contains(got, " "+text+" ") {
				t.Errorf("%v, %s: got %q", s, name, got)
			}
		}
	}
}

// Content in a slot has the size of the slot.
func TestBehindSlot(t *testing.T) {
	t.Parallel()
	id := bloom.NewID("content")
	f := bloom.Solve(60, 15, New(Fire).Behind(bloom.Fixed(20, bloom.Box(style.Default().Text(), bloom.Text("hi")).ID(id))))
	if got, _ := f.Rect(id); got != image.Rect(20, 7, 40, 8) {
		t.Errorf("it's at %v", got)
	}
}

// A backdrop in two places at once is drawn at both of their sizes.
func TestTwice(t *testing.T) {
	t.Parallel()
	b := New(Aurora)
	render := func(w int, c bloom.Child) string { return bloom.New(bloom.WithTheme(truecolor())).Render(w, 8, c) }
	both := strings.Split(ansi.Strip(render(50, bloom.Row(bloom.Fixed(20, b), bloom.Fixed(30, b)))), "\n")
	left, right := strings.Split(ansi.Strip(render(20, b)), "\n"), strings.Split(ansi.Strip(render(30, b)), "\n")
	for y := range both {
		if both[y] != left[y]+right[y] {
			t.Errorf("row %d: got %q, want %q", y, both[y], left[y]+right[y])
		}
	}
}

// A scene draws at any size and time without a panic, also where there are no cells.
func TestSizes(t *testing.T) {
	t.Parallel()
	for _, s := range Scenes() {
		for _, th := range depths() {
			ui := bloom.New(bloom.WithTheme(th))
			for _, size := range []bloom.Size{{}, {W: 1, H: 1}, {W: 200, H: 1}, {W: 1, H: 60}, {W: 7, H: 3}, {W: 300, H: 90}} {
				for _, at := range []time.Duration{0, time.Millisecond, 5 * time.Second, 100 * time.Hour} {
					b := New(s).Seed(7)
					b.clock.at = at
					ui.ViewSize(size.W, size.H, b.Behind(bloom.Text("hi")))
				}
			}
		}
	}
}

// What a field returns is kept within its limits.
func TestField(t *testing.T) {
	t.Parallel()
	for name, th := range depths() {
		for _, v := range []float64{-5, 0, 0.5, 1, 7, math.Inf(1), math.NaN()} {
			b := New(Rain).Field(func(_, _, _, _ int, _ float64) (amount, hue float64) { return v, v })
			out := ansi.Strip(bloom.New(bloom.WithTheme(th)).Render(8, 4, b))
			if blank := strings.TrimSpace(out) == ""; blank != (v <= 0 || v != v) {
				t.Errorf("%s: with %v, blank is %v", name, v, blank)
			}
		}
	}
}

// Styles without colors still draw something.
func TestNoColors(t *testing.T) {
	t.Parallel()
	for _, s := range Scenes() {
		b := New(s).Styles(Styles{Strength: 1})
		if strings.TrimSpace(ansi.Strip(bloom.New(bloom.WithTheme(truecolor())).Render(60, 20, b))) == "" {
			t.Errorf("%v: nothing is drawn", s)
		}
	}
}

func TestSceneNames(t *testing.T) {
	t.Parallel()
	for _, s := range Scenes() {
		if s.String() == "" || strings.HasPrefix(s.String(), "scene(") {
			t.Errorf("scene %d has no name", s)
		}
	}
	if got := Scene(99).String(); got != "scene(99)" {
		t.Errorf("got %q", got)
	}
	bloom.Render(10, 4, New(Scene(99))) // shows something, and doesn't panic
}

// Once it runs, a frame allocates nothing for each of its cells.
func TestAllocates(t *testing.T) {
	for _, s := range Scenes() {
		ui, b := bloom.New(bloom.WithTheme(truecolor())), New(s)
		b.clock.at = grown * time.Second
		frame := func() {
			b.clock.at += b.clock.every
			ui.ViewSize(100, 40, b)
		}
		for range 5 {
			frame()
		}
		if got := testing.AllocsPerRun(20, frame); got > 20 {
			t.Errorf("%v: %v allocations for a frame", s, got)
		}
	}
}

// Body text has no color of its own with 16 colors, which isn't black.
func TestRainInText(t *testing.T) {
	t.Parallel()
	out := bloom.New(bloom.WithTheme(depths()["16"])).Render(60, 20, New(Rain))
	if strings.Contains(out, "38;2;0;0;0") {
		t.Errorf("there are black glyphs in %q", out)
	}
}

// A scene shown in place of another has its own colors and strength.
func TestShow(t *testing.T) {
	t.Parallel()
	ui, b := bloom.New(bloom.WithTheme(truecolor())), New(Plasma)
	ui.Render(30, 8, b)
	if ui.Render(30, 8, b.Show(Aurora)) != ui.Render(30, 8, New(Aurora)) {
		t.Error("it looks different from a new one")
	}
}

// Styles that the program set stay as the scene changes.
func TestShowKeepsStyles(t *testing.T) {
	t.Parallel()
	mine := Styles{Strength: 0.3}
	b := New(Plasma).Styles(mine)
	if got := b.Show(Aurora).styles.Get(); got.Strength != mine.Strength || got.Colors != nil {
		t.Errorf("after Show, it has %+v", got)
	}
}

// A scene of the program's own looks the same whatever was shown before it.
func TestFieldAfterScene(t *testing.T) {
	t.Parallel()
	render := func(s Scene) string {
		b := New(s).Tone(style.Danger, style.Info).Field(func(x, _, w, _ int, t float64) (amount, hue float64) {
			return 1, float64(x)/float64(w) + t/1000
		})
		return bloom.New(bloom.WithTheme(truecolor())).Render(30, 4, b)
	}
	want := render(Plasma)
	for _, s := range Scenes() {
		if render(s) != want {
			t.Errorf("after %v, it looks different", s)
		}
	}
}

// Styles without colors are drawn once, too.
func TestNoColorsUnchanged(t *testing.T) {
	t.Parallel()
	b, ui := New(Plasma).Styles(Styles{Strength: 1}), bloom.New(bloom.WithTheme(truecolor()))
	ui.Render(20, 5, b)
	was := b.inks
	ui.Render(20, 5, b)
	if b.inks != was {
		t.Error("its colors were made again")
	}
}
