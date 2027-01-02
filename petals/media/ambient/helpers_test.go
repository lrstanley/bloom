// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"image/color"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// themed returns a theme with colors of its own on a page of bg, so that all of them can be
// mixed.
func themed(bg, fg string, d style.Depth) *style.Theme {
	var ansi [16]color.Color
	for i, hex := range []string{
		"#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
		"#414868", "#ff899d", "#9fe044", "#faba4a", "#8db0ff", "#c7a9ff", "#a4daff", "#c0caf5",
	} {
		ansi[i] = lipgloss.Color(hex)
	}
	return style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), ANSI: ansi, Paint: true,
	}, d))
}

func truecolor() *style.Theme { return themed("#1a1b26", "#c0caf5", style.DepthTrue) }
