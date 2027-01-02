// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image/color"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

var (
	nearBlack = color.RGBA{R: 0x1a, G: 0x1b, B: 0x26, A: 0xff}
	nearWhite = color.RGBA{R: 0xef, G: 0xf1, B: 0xf5, A: 0xff}
)

// themeIn returns a theme that paints the screen in bg, with text in fg.
func themeIn(bg, fg color.Color, opts ...style.Option) *style.Theme {
	return style.New(style.Derive(style.Colors{Bg: bg, Fg: fg, Paint: true}, style.DepthTrue), opts...)
}

func TestThemeFunc(t *testing.T) {
	t.Parallel()
	dark, light := themeIn(nearBlack, nearWhite), themeIn(nearWhite, nearBlack)
	var last TerminalColors
	r := New(WithThemeFunc(func(c TerminalColors) *style.Theme {
		last = c
		if c.Dark() {
			return dark
		}
		return light
	}))
	if r.Theme() != dark {
		t.Error("before the terminal reports its colors, it isn't taken as dark")
	}
	if r.Init() == nil {
		t.Error("the terminal isn't asked for its colors, because the theme paints over them")
	}

	r.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
	r.Update(tea.ForegroundColorMsg{Color: color.Black})
	r.Update(tea.BackgroundColorMsg{Color: color.White})
	if want := (TerminalColors{Bg: color.White, Fg: color.Black, Profile: colorprofile.ANSI256}); last != want {
		t.Errorf("got %v, want %v", last, want)
	}
	if r.Theme() != light {
		t.Error("a light terminal doesn't get the light theme")
	}

	// The terminal now reports what the theme painted.
	r.Update(tea.BackgroundColorMsg{Color: nearWhite})
	r.Update(tea.ForegroundColorMsg{Color: light.Palette().Background.Text.Color})
	if last.Bg != color.Color(color.White) || last.Fg != color.Color(color.Black) {
		t.Errorf("painted colors were taken as the terminal's: %v", last)
	}

	r.SetTheme(light)
	r.Update(tea.BackgroundColorMsg{Color: color.Black})
	if r.Theme() != light {
		t.Error("a theme that was set still follows the terminal")
	}
	r.SetThemeFunc(nil)
	if r.Theme() != style.Default() {
		t.Error("with no function, it isn't the default theme")
	}
}

// A program that starts with a theme of its own can follow the terminal later.
func TestSetThemeFuncLater(t *testing.T) {
	t.Parallel()
	light := themeIn(nearWhite, nearBlack)
	r := New(WithTheme(light))
	if r.Init() == nil {
		t.Fatal("the terminal isn't asked for its colors")
	}
	// The terminal's own color can be the one that the theme paints.
	r.Update(tea.BackgroundColorMsg{Color: nearWhite})
	r.SetTheme(themeIn(nearBlack, nearWhite))
	r.Update(tea.BackgroundColorMsg{Color: nearBlack})
	r.SetThemeFunc(func(c TerminalColors) *style.Theme {
		if c.Dark() {
			t.Error("a light terminal is taken as dark")
		}
		return light
	})
}

// The theme only ever moves towards the new one, with the messages that its command
// sends, and then no more of them come.
func TestFadeTheme(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	dark, light := themeIn(nearBlack, nearWhite), themeIn(nearWhite, nearBlack)
	r := New(WithTheme(dark), WithClock(func() time.Time { return now }))
	page := func() float64 { return style.Distance(r.View(Text("a")).BackgroundColor, nearBlack) }

	if r.FadeTheme(light) == nil {
		t.Fatal("no frame is scheduled")
	}
	if r.Theme() != dark {
		t.Error("it changed before the first frame")
	}
	frames, was := 0, page()
	for ; r.Theme() != light; frames++ {
		if frames > 100 {
			t.Fatal("it never ends")
		}
		now = now.Add(r.interval)
		cmd := r.Update(layoutFrameMsg{root: r})
		if got := page(); got < was {
			t.Errorf("frame %d: the page is %.3f from where it started, after %.3f", frames, got, was)
		} else {
			was = got
		}
		if r.Theme() != light && cmd == nil {
			t.Fatalf("no frame is scheduled after frame %d", frames)
		}
	}
	if frames < 5 {
		t.Errorf("it took %d frames", frames)
	}
	if r.Update(layoutFrameMsg{root: r}) != nil {
		t.Error("frames are still scheduled after the end")
	}
	if r.FadeTheme(light) != nil {
		t.Error("it fades to the theme on screen")
	}

	// A fade during another one starts from what is on screen.
	r.FadeTheme(dark)
	now = now.Add(60 * time.Millisecond)
	r.Update(nil)
	if r.Theme() != light {
		t.Error("it steps for a message that isn't a frame")
	}
	r.Update(layoutFrameMsg{root: r})
	mid := r.Theme()
	r.FadeTheme(light)
	if r.Theme() != mid || mid == dark || mid == light {
		t.Error("it jumps when another fade starts")
	}
	r.SetTheme(dark)
	now = now.Add(60 * time.Millisecond)
	r.Update(layoutFrameMsg{root: r})
	if r.Theme() != dark {
		t.Error("the fade goes on after a theme was set")
	}
}

// A theme that can't fade is set at once.
func TestFadeThemeAtOnce(t *testing.T) {
	t.Parallel()
	dark := themeIn(nearBlack, nearWhite)
	for name, to := range map[string]*style.Theme{
		"motion off": themeIn(nearWhite, nearBlack, style.WithMotion(anim.Off)),
		"16 colors":  nil,
		"unpainted":  style.New(style.Derive(style.Colors{Bg: nearWhite, Fg: nearBlack}, style.DepthTrue)),
	} {
		r := New(WithTheme(dark))
		cmd := r.FadeTheme(to)
		if to == nil {
			to = style.Default()
		}
		if cmd != nil || r.Theme() != to {
			t.Errorf("%s: it fades", name)
		}
	}
}
