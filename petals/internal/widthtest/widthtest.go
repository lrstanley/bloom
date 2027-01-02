// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package widthtest checks that a petal measures text as the terminal does, for
// tests. Terminals disagree on emoji: most draw [Emoji] two cells wide, and
// others one. A petal that always measures it at two leaves a gap after it, or
// cuts a text that fits.
package widthtest

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// Emoji is one cell wide to [ansi.WcWidth], and two to
	// [ansi.GraphemeWidth].
	Emoji = Plain + variant
	// Plain is the same character without what makes it an emoji. It's one cell
	// wide to both.
	Plain = "❤"

	variant = "\ufe0f"
	// wide is two cells wide to both.
	wide = "日"
)

// Check draws a petal at w×h in both kinds of terminals, and as the report of
// one comes after it was on screen.
//
// build makes the petal, and returns what to draw in each frame, and what
// handles messages, which can be nil. It puts heart, which is [Emoji],
// [Plain], or another character of two cells, in the texts of the petal: its labels, its values, its title, and
// whatever else the program gives it. It also puts it in the glyphs of its
// styles, if they can be set. Everything else has to be the same each time.
func Check(t *testing.T, w, h int, build func(heart string) (view func() bloom.Child, update func(tea.Msg) tea.Cmd)) {
	t.Helper()
	draw := func(heart string, report bool, opts ...bloom.Option) string {
		r := bloom.New(opts...)
		view, update := build(heart)
		send := func(msg tea.Msg) {
			r.Update(msg)
			if update != nil {
				update(msg)
			}
		}
		out := r.Render(w, h, view())
		if report {
			send(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
			r.Render(w, h, view())
		}
		// What measures before it's laid out knows the method from the last frame.
		for range 2 {
			send(nil)
			out = r.Render(w, h, view())
		}
		return out
	}

	// Where both are one cell wide, they're drawn in the same places.
	wc := draw(Emoji, false)
	if !strings.Contains(wc, Emoji) {
		t.Errorf("at %d×%d, the emoji isn't drawn, so nothing is checked:\n%s", w, h, ansi.Strip(wc))
	}
	if got, want := strings.ReplaceAll(wc, variant, ""), draw(Plain, false); got != want {
		t.Errorf("at %d×%d, an emoji of one cell isn't measured as one:\n%s\nwant\n%s", w, h, ansi.Strip(wc), ansi.Strip(want))
	}
	// So they are where both are two cells wide. Only the text is compared, as a
	// petal can style a letter differently from a symbol.
	method := bloom.WithWidthMethod(ansi.GraphemeWidth)
	gr := draw(Emoji, false, method)
	if got, want := strings.ReplaceAll(ansi.Strip(gr), Emoji, wide), ansi.Strip(draw(wide, false, method)); got != want {
		t.Errorf("at %d×%d, an emoji of two cells isn't measured as two:\n%s\nwant\n%s", w, h, got, want)
	}
	// After the report, it's as if the terminal had been like that from the start.
	if got, want := draw(Emoji, true), gr; got != want {
		t.Errorf("at %d×%d, something is still measured as it was before the terminal's report:\n%s\nwant\n%s", w, h, ansi.Strip(got), ansi.Strip(want))
	}
}
