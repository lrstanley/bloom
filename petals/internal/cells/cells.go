// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package cells turns a Lip Gloss style into that of a cell, for petals that draw
// their own cells.
package cells

import (
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Style returns the colors and the attributes of st. A color that st doesn't have is
// nil.
func Style(st lipgloss.Style) uv.Style {
	var out uv.Style
	if c := st.GetForeground(); style.HasColor(c) {
		out.Fg = c
	}
	if c := st.GetBackground(); style.HasColor(c) {
		out.Bg = c
	}
	for _, a := range []struct {
		on   bool
		attr uint8
	}{
		{st.GetBold(), uv.AttrBold},
		{st.GetFaint(), uv.AttrFaint},
		{st.GetItalic(), uv.AttrItalic},
		{st.GetReverse(), uv.AttrReverse},
		{st.GetStrikethrough(), uv.AttrStrikethrough},
	} {
		if a.on {
			out.Attrs |= a.attr
		}
	}
	if st.GetUnderline() {
		out.Underline = uv.UnderlineSingle
	}
	return out
}
