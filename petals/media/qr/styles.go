// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr

import (
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles is how a [Code] looks.
type Styles struct {
	// Code is the code itself. Its dark modules have the foreground color, and the
	// light ones and the quiet zone have the background color.
	//
	// Without a background, what's behind the code shows through it, and only the
	// foreground is drawn: the light modules on a dark theme, and the dark ones on a
	// light theme. The foreground has to stand out from the page. A background
	// without a foreground is ignored.
	Code lipgloss.Style
	// Message is what shows where there's too little room for the code, and Error
	// what shows if the text is too long for one.
	Message, Error lipgloss.Style
}

// blackOnWhite is what every scanner reads. It isn't from the theme, because a theme
// can make any of its colors too close to each other for that, including the
// terminal's own black and white.
var blackOnWhite = lipgloss.NewStyle().
	Foreground(lipgloss.Color("#000000")).
	Background(lipgloss.Color("#ffffff"))

// DefaultStyles returns the styles of a [Code], for drawing on sc. The code is black
// on white, whatever the theme, unless the theme has no colors at all.
func DefaultStyles(sc style.Scope) Styles {
	st := Styles{
		Code:    blackOnWhite,
		Message: sc.Muted(),
		Error:   sc.ToneText(style.Danger),
	}
	if sc.Theme().Depth() == style.DepthNone {
		st.Code = lipgloss.NewStyle()
	}
	return st
}
