// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cells

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func TestBrush(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		x, w int
		s    string
		want string
	}{
		"fits":       {1, 6, "abc", " abc"},
		"cut":        {0, 3, "abcdef", "ab…"},
		"no room":    {0, 0, "abc", ""},
		"wide":       {0, 6, "日本", "日本"},
		"from left":  {-1, 4, "abc", "bc"},
		"past right": {4, 6, "abcd", "    ab"},
	}
	for name, tt := range tests {
		scr := uv.NewScreenBuffer(8, 1)
		b := Brush{Method: ansi.GraphemeWidth}
		b.Text(scr, uv.Rect(0, 0, 6, 1), tt.x, 0, tt.w, tt.s, uv.Style{})
		if got := strings.TrimRight(ansi.Strip(scr.Render()), " "); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

func TestOnto(t *testing.T) {
	t.Parallel()
	red, blue := lipgloss.Color("#ff0000"), lipgloss.Color("#0000ff")
	if got := Onto(uv.Style{Fg: red}, uv.Style{Bg: blue}); got.Fg != red || got.Bg != blue {
		t.Errorf("on a fill, it's %+v", got)
	}
	if got := Onto(uv.Style{Fg: red, Bg: red}, uv.Style{Bg: blue}); got.Bg != red {
		t.Errorf("with its own, it's %+v", got)
	}
	if got := Onto(uv.Style{Fg: red}, uv.Style{Attrs: uv.AttrReverse}); got.Bg != red || got.Fg != nil || got.Attrs&uv.AttrReverse == 0 {
		t.Errorf("in reverse, it's %+v", got)
	}
}
