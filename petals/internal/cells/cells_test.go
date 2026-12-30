// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cells

import (
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

func TestStyle(t *testing.T) {
	t.Parallel()
	red, blue := lipgloss.Color("#ff0000"), lipgloss.Color("#0000ff")
	tests := map[string]struct {
		in   lipgloss.Style
		want uv.Style
	}{
		"none":   {lipgloss.NewStyle(), uv.Style{}},
		"colors": {lipgloss.NewStyle().Foreground(red).Background(blue), uv.Style{Fg: red, Bg: blue}},
		"attrs": {
			lipgloss.NewStyle().Bold(true).Faint(true).Italic(true).Reverse(true).Strikethrough(true).Underline(true),
			uv.Style{
				Attrs:     uv.AttrBold | uv.AttrFaint | uv.AttrItalic | uv.AttrReverse | uv.AttrStrikethrough,
				Underline: uv.UnderlineSingle,
			},
		},
		"no color": {lipgloss.NewStyle().Foreground(lipgloss.NoColor{}), uv.Style{}},
	}
	for name, tt := range tests {
		if got := Style(tt.in); !got.Equal(&tt.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, tt.want)
		}
	}
}
