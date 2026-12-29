// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package match

import (
	"slices"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestContains(t *testing.T) {
	t.Parallel()

	tests := []struct {
		query, text string
		ok          bool
		pos         []int
	}{
		{"", "anything", true, nil},
		{"fig", "config/fig.go", true, []int{3, 4, 5}}, // the first place it appears
		{"FIG", "config/fig.go", false, nil},           // smart case
		{"fig", "CONFIG/FIG.GO", true, []int{3, 4, 5}},
		{"go con", "config/fig.go", true, []int{0, 1, 2, 11, 12}},
		{"go zz", "config/fig.go", false, nil},
		// Positions are only where runes start in the text.
		{"é", "café", true, []int{3}},
		{"ⱥx", "Ⱥx", true, []int{0, 2}},      // ⱥ is 3 bytes, Ⱥ 2
		{"ka", "\u212Aa", true, []int{0, 3}}, // the Kelvin sign is 3 bytes
	}
	for _, tt := range tests {
		_, pos, ok := Contains(tt.query)(tt.text, nil)
		if ok != tt.ok || !slices.Equal(pos, tt.pos) {
			t.Errorf("Contains(%q)(%q) = %v %v, want %v %v", tt.query, tt.text, pos, ok, tt.pos, tt.ok)
		}
	}

	if _, pos, ok := Phrase("ⱥ x")("aȺ xb", nil); !ok || !slices.Equal(pos, []int{1, 3, 4}) {
		t.Errorf("a phrase matches at %v, %v", pos, ok)
	}
	if _, _, ok := Phrase("a b")("b a", nil); ok {
		t.Error("a phrase matches words in another order")
	}

	// A text with an earlier match scores higher.
	m := Contains("fig")
	a, _, _ := m("fig.go", nil)
	b, _, _ := m("config/fig.go", nil)
	if a <= b {
		t.Errorf("an earlier match scored %d, not above %d", a, b)
	}
}

func TestHighlight(t *testing.T) {
	t.Parallel()

	plain, bold := lipgloss.NewStyle(), lipgloss.NewStyle().Bold(true)
	// "é" and "ll" are adjacent, so they are drawn as one run.
	got := Highlight("héllo", []int{1, 3, 4}, plain, bold)
	want := "h" + bold.Render("éll") + "o"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got = Highlight("abc", nil, plain, bold); got != "abc" {
		t.Fatalf("no matches gave %q", got)
	}
}
