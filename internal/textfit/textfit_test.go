// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textfit

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestStack(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"✕":                  "✕", // one glyph, returned unchanged
		"a\x1b[1mb\nc\x1b[m": "a\x1b[1m\nb\nc\x1b[m",
	} {
		if got := Stack(in); got != want {
			t.Fatalf("textfit.Stack(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRenderWidthMethod checks that text is laid out as wide as the method
// measures it, although Lip Gloss measures it another way.
func TestRenderWidthMethod(t *testing.T) {
	t.Parallel()

	const (
		heart  = "❤️"      // one cell to WcWidth, two to GraphemeWidth
		family = "👨‍👩‍👧‍👦" // eight to WcWidth, two to GraphemeWidth
	)
	st := lipgloss.NewStyle()
	box := lipgloss.NewStyle().Border(lipgloss.NormalBorder())
	tests := []struct {
		name  string
		style lipgloss.Style
		in    string
		want  string
	}{
		{"padded", st.Width(4), heart, heart + "   "},
		{"wider", st.Width(10), family, family + "  "},
		{"wrapped", st.Width(7), "ab " + heart + " cd ef", "ab " + heart + " cd\nef     "},
		{"right", st.Width(4).Align(lipgloss.Right), heart + "a", "  " + heart + "a"},
		{"center", st.Width(5).Align(lipgloss.Center), heart, "  " + heart + "  "},
		{"lines", st.Align(lipgloss.Left), heart + "\nab", heart + " \nab"},
		{"border", box, heart, "┌─┐\n│" + heart + "│\n└─┘"},
		{"keycap", st.Width(3), "1️⃣", "1️⃣  "},
		{"cut", st.MaxWidth(3), "a" + family, "a  "},
		{"two", st.Width(12), heart + family + heart, heart + family + heart + "  "},
		{"string", st.Width(4).SetString(heart), "a", heart + " a "},
		{"inline", st.Inline(true), heart + "\na", heart + " a"},
		{"stand-ins of its own", st.Width(3), "\U00100000\U0010fffd", "\U00100000\U0010fffd "},
		{"ascii", st.Width(3), "a", "a  "},
	}
	for _, tt := range tests {
		// A style for spaces has Lip Gloss style each glyph on its own.
		for _, style := range []lipgloss.Style{tt.style, tt.style.Bold(true), tt.style.Underline(true).UnderlineSpaces(false)} {
			if got := ansi.Strip(Render(style, tt.in, ansi.WcWidth)); got != tt.want {
				t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
			}
		}
	}

	link := "\x1b]8;;https://x.y/" + heart + "\x07" + heart + "\x1b]8;;\x07"
	if got := Render(st.Width(3), link, ansi.WcWidth); got != link+"  " {
		t.Errorf("a link changed: %q", got)
	}
}

func TestClip(t *testing.T) {
	t.Parallel()

	const family = "👨‍👩‍👧‍👦"
	wc, grapheme := ansi.WcWidth, ansi.GraphemeWidth
	for _, tt := range []struct {
		in     string
		w      int
		method ansi.Method
		want   string
	}{
		{"ab❤️", 3, wc, "ab❤️"}, // fits, though not to Lip Gloss
		{"ab❤️", 3, grapheme, "ab…"},
		{"ab❤️❤️", 3, wc, "ab…"},
		{"a" + family, 4, wc, "a…"}, // doesn't fit, though it does to Lip Gloss
		{"a" + family, 4, grapheme, "a" + family},
		{"\x1b[1m" + family + "\x1b[m", 4, wc, "…"},
		{"abcd", 3, wc, "ab…"},
		{"ab", 0, wc, ""},
	} {
		if got := ansi.Strip(Clip(tt.in, tt.w, "…", tt.method)); got != tt.want {
			t.Errorf("Clip(%q, %d) with method %d = %q, want %q", tt.in, tt.w, tt.method, got, tt.want)
		}
	}
}
