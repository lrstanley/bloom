// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package textfit fits text to the cells it is drawn in. It cuts and pads
// text to a width measured with a given [ansi.Method], and stacks text one
// grapheme to a row. It also lays out and renders text with a Lip Gloss
// style, measured as Lip Gloss measures it.
package textfit

import (
	"strings"

	"bloomfx.dev/bloom/internal/linebuf"
	"bloomfx.dev/bloom/internal/same"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// lineBreaks replaces line breaks with spaces, for text shown on one line.
var lineBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// OneLine returns s with each line break replaced by a space, for text shown
// on one line.
func OneLine(s string) string { return lineBreaks.Replace(s) }

// Stack returns s with each of its graphemes on a line of its own, for text
// running down a side. Escape sequences are kept, and the line breaks of s
// are dropped.
func Stack(s string) string {
	if seq, _, n, _ := ansi.DecodeSequence(s, 0, nil); n == len(s) && seq != "\n" && seq != "\r" {
		return s // one glyph, as in most buttons
	}
	var b strings.Builder
	b.Grow(2 * len(s))
	var state byte
	for glyphs := 0; s != ""; {
		seq, width, n, next := ansi.DecodeSequence(s, state, nil)
		switch {
		case width > 0:
			if glyphs > 0 {
				b.WriteByte('\n')
			}
			glyphs++
			b.WriteString(seq)
		case seq != "\n" && seq != "\r":
			b.WriteString(seq)
		}
		s, state = s[n:], next
	}
	return b.String()
}

// Pad pads s with spaces to w cells measured with method. Truncated text may
// need padding, because it is left short when a wide glyph does not fit.
func Pad(s string, w int, method ansi.Method) string {
	if d := w - method.StringWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// Truncate cuts s to width cells measured with method, keeping whole
// graphemes. When s is cut, the result ends with "…". The result is padded
// to width when it is short, for example because a wide glyph did not fit.
func Truncate(s string, width int, method ansi.Method) string {
	if width <= 0 {
		return ""
	}
	return Pad(Clip(s, width, "…", method), width, method)
}

// Clip cuts s to width cells, with tail at the end if it was cut, as
// [ansi.Method.Truncate] is meant to. To see whether s fits, that measures it
// with [ansi.GraphemeWidth] whatever the method, as of x/ansi v0.12.3.
func Clip(s string, width int, tail string, method ansi.Method) string {
	if method == ansi.GraphemeWidth {
		return method.Truncate(s, width, tail)
	}
	if method.StringWidth(s) <= width {
		return s
	}
	if width > 0 && ansi.StringWidth(s) <= width {
		s += strings.Repeat(" ", width) // too wide to any method
	}
	return method.Truncate(s, width, tail)
}

// Render renders s with style st, as [lipgloss.Style.Render] does, but wraps
// the lines with [linebuf.Wrap] first. They are wrapped to the width that
// the style wraps to, so Lip Gloss has nothing left to wrap. Lip Gloss's own
// wrapping leaves a row too wide when a run of hyphens comes at the end of
// it, and a box as wide as the style then cuts that row.
//
// Lines are measured with method. Lip Gloss itself only measures with
// [ansi.GraphemeWidth], so for another method it is given stand-ins for the
// glyphs that the two disagree on (see [standIns]).
func Render(st lipgloss.Style, s string, method ansi.Method) string {
	w := st.GetWidth() - st.GetHorizontalBorderSize() - st.GetHorizontalPadding()
	wraps := w > 0 && !st.GetInline()
	if !wraps && method == ansi.GraphemeWidth {
		return st.Render(s)
	}
	s, st = StyleText(s, st)
	if wraps {
		if strings.Contains(s, "\r\n") {
			s = strings.ReplaceAll(s, "\r\n", "\n") // as Lip Gloss does before wrapping
		}
		s = linebuf.Wrap(s, method, w)
	}
	if method == ansi.GraphemeWidth {
		return st.Render(s)
	}
	s, glyphs := standIns(s, method)
	return restore(st.Render(s), glyphs)
}

// StyleText applies the steps of style that Lip Gloss takes before it wraps
// text. It returns the resulting text, and style without those steps. The
// steps put the string that the style holds before s, apply its transform,
// and replace tabs with spaces.
func StyleText(s string, style lipgloss.Style) (string, lipgloss.Style) {
	if v := style.Value(); v != "" {
		s, style = v+" "+s, style.SetString()
	}
	if tf := style.GetTransform(); tf != nil {
		s, style = tf(s), style.UnsetTransform()
	}
	if strings.Contains(s, "\t") {
		if tw := TabWidth(style); tw >= 0 {
			s = strings.ReplaceAll(s, "\t", strings.Repeat(" ", tw))
		}
	}
	return s, style
}

// TabWidth returns how many spaces style draws a tab as, or -1 when it keeps
// tabs. The default is 4. A width of 0 drops tabs.
//
// [lipgloss.Style.GetTabWidth] returns 0 both for an unset width and for a
// width set to 0, so TabWidth tells the two apart.
func TabWidth(style lipgloss.Style) int {
	if tw := style.GetTabWidth(); tw != 0 {
		return tw
	}
	if zero := style.TabWidth(0); same.Style(&style, &zero) {
		return 0
	}
	return 4
}

// Cut returns the cells of s from left up to right, as [ansi.Method.Cut] is
// meant to. For [ansi.WcWidth], that method trims the left with TruncateWc
// rather than TruncateLeftWc, as of x/ansi v0.12.3.
func Cut(m ansi.Method, s string, left, right int) string {
	if right <= left {
		return ""
	}
	return m.TruncateLeft(Clip(s, right, "", m), left, "")
}

// LineWidth returns the room for a line of text inside width. The room is
// kept within the style's own width and MaxWidth, less its padding, borders,
// and margins.
func LineWidth(style lipgloss.Style, width int) int {
	if w := style.GetWidth(); w > 0 {
		width = min(width, w+style.GetHorizontalMargins())
	}
	if w := style.GetMaxWidth(); w > 0 {
		// Lip Gloss cuts the rendered lines, margins included, to MaxWidth.
		width = min(width, w)
	}
	return max(width-style.GetHorizontalFrameSize(), 0)
}
