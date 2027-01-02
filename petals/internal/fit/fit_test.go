// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fit

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLine(t *testing.T) {
	t.Parallel()

	full := Line{
		Lead:  []bloom.Child{Sep("! ", lipgloss.NewStyle(), ansi.GraphemeWidth)},
		End:   []bloom.Child{Sep(" ok", lipgloss.NewStyle(), ansi.GraphemeWidth)},
		Title: "Disk full", Text: "Only 2 MB are left", Sep: ": ",
	}
	title, text := full, full
	title.Text, text.Title = "", ""
	for _, tt := range []struct {
		name string
		line Line
		w    int
		want string
	}{
		{"all", full, 40, "! Disk full: Only 2 MB are left ok"},
		{"cut text", full, 24, "! Disk full: Only 2 … ok"},
		{"no text", full, 23, "! Disk full ok"},
		{"cut title", full, 12, "! Disk f… ok"},
		{"title only", title, 40, "! Disk full ok"},
		{"text only", text, 16, "! Only 2 MB … ok"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := strings.TrimRight(ansi.Strip(bloom.Render(tt.w, 1, tt.line)), " "); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClip(t *testing.T) {
	t.Parallel()
	const family = "👨‍👩‍👧‍👦" // eight cells to WcWidth, two to GraphemeWidth
	for _, tt := range []struct {
		in     string
		w      int
		method ansi.Method
		want   string
	}{
		{"ab❤️", 3, ansi.WcWidth, "ab❤️"},
		{"ab❤️", 3, ansi.GraphemeWidth, "ab…"},
		{"a" + family, 4, ansi.WcWidth, "a…"},
		{"a" + family, 4, ansi.GraphemeWidth, "a" + family},
		{"ab", 0, ansi.WcWidth, ""},
	} {
		if got := Clip(tt.in, tt.w, "…", tt.method); got != tt.want {
			t.Errorf("Clip(%q, %d) with method %d = %q, want %q", tt.in, tt.w, tt.method, got, tt.want)
		}
	}
}

// TestRows checks that the rows counted for a text are those that bloom draws it in.
func TestRows(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"a", "one two three", "one\ntwo  three four", "a\tb\tc", "❤️❤️❤️ ❤️❤️ and more", "well-known long-winded words"} {
		for _, st := range []lipgloss.Style{lipgloss.NewStyle(), lipgloss.NewStyle().Padding(1, 2)} {
			for w := range 20 {
				if w > 0 && w <= st.GetHorizontalFrameSize() {
					continue
				}
				want := bloom.Measure(w, 0, bloom.Text(text).Style(st)).H
				if got := Rows(text, st, w, ansi.GraphemeWidth); got != want {
					t.Errorf("%q takes %d rows in %d cells, want %d", text, got, w, want)
				}
			}
		}
	}
}

// TestRowsByMethod checks that a text that fits only as the terminal measures it isn't wrapped.
func TestRowsByMethod(t *testing.T) {
	t.Parallel()
	for method, want := range map[ansi.Method]int{ansi.WcWidth: 1, ansi.GraphemeWidth: 2} {
		if got := Rows("gone ❤️", lipgloss.NewStyle(), 6, method); got != want {
			t.Errorf("by %v, it takes %d rows, want %d", method, got, want)
		}
	}
}
