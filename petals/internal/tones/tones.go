// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package tones holds what petals draw the same way for each tone.
package tones

import "bloomfx.dev/bloom/style"

// Glyph returns the glyph that marks a message in tone t, such as a toast or
// an alert. Each tone has its own, so a message can be read without color.
func Glyph(t style.Tone) string {
	switch t {
	case style.Primary:
		return "◆"
	case style.Secondary:
		return "◇"
	case style.Info:
		return "i"
	case style.Success:
		return "✓"
	case style.Warning:
		return "!"
	case style.Danger:
		return "✗"
	case style.Neutral:
	}
	return "•"
}
