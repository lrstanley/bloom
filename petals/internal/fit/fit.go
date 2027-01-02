// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package fit measures the parts of a petal, and fits a message in the room it
// has.
package fit

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Size returns the size c takes in a w×h space when it's drawn on sc. Zero is
// for a side without a limit.
//
// Pass the theme of the layout that measures. Another can have other padding,
// and makes a petal's styles again for every frame.
func Size(sc style.Scope, w, h int, c bloom.Child) bloom.Size {
	return bloom.Measure(w, h, bloom.Box(lipgloss.NewStyle(), c).Theme(sc))
}

// Rows returns how many rows text takes in st, wrapped at words to w cells, or not
// wrapped if w is 0. Unlike [Size], it measures text with method.
func Rows(text string, st lipgloss.Style, w int, method ansi.Method) int {
	text = strings.ReplaceAll(text, "\t", "    ") // as Lip Gloss draws them
	frame := st.GetVerticalFrameSize()
	if w > 0 {
		w = max(w-st.GetHorizontalFrameSize(), 1)
	}
	if w <= 0 || len(text) <= w { // a cell takes at least a byte
		return strings.Count(text, "\n") + 1 + frame
	}
	var buf bloom.Buffer
	buf.SetLines(strings.Split(text, "\n")...)
	rows := frame
	for i := range buf.Len() {
		rows += buf.RowsOf(i, w, bloom.WrapWords, method)
	}
	return rows
}

// Lead returns the first parts of a row, which are glyph in st and a space, and
// the cells they take. It returns none if glyph is "".
func Lead(glyph string, st lipgloss.Style, method ansi.Method) (parts []bloom.Child, width int) {
	if glyph == "" {
		return nil, 0
	}
	return []bloom.Child{Sep(glyph, st, method), bloom.Fixed(1, nil)}, method.StringWidth(glyph) + 1
}

// Lines is text in st, wrapped at words to at most n lines. If it doesn't fit,
// the last line is cut with "…", and the whole text shows as its tooltip.
func Lines(text string, st lipgloss.Style, n int) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w, method := max(ctx.Width(), 1), ctx.WidthMethod()
		lines := strings.Split(method.Wrap(text, w, ""), "\n")
		if len(lines) <= n {
			return bloom.Text(strings.Join(lines, "\n")).Style(st).NoWrap()
		}
		lines[n-1] = Clip(strings.Join(lines[n-1:], " "), w, "…", method)
		return bloom.Text(strings.Join(lines[:n], "\n")).Style(st).NoWrap().Tooltip(text)
	})
}

// minText is the fewest cells of a [Line]'s text that show.
const minText = 8

// Line is a message on one row, as wide as it needs. If it doesn't fit, the
// text is cut. Once less than minText cells of it would show, it's in the
// title's tooltip instead, and the title is cut.
type Line struct {
	// Lead goes before the title, and End after the text. Neither is cut.
	Lead, End []bloom.Child
	// Title is what the message says first, and Text the rest. Either can be
	// "". Sep goes between them.
	Title, Text, Sep string

	TitleStyle, TextStyle, SepStyle lipgloss.Style
}

// Layout implements [bloom.Child].
func (l Line) Layout(ctx bloom.Context) bloom.Child {
	method := ctx.WidthMethod()
	titleW, least := method.StringWidth(l.Title), min(method.StringWidth(l.Text), minText)
	taken := Size(ctx.Theme(), 0, 1, bloom.Row(slices.Concat(l.Lead, l.End)...)).W
	fits := ctx.Width() <= 0 || taken+titleW+method.StringWidth(l.Sep)+least <= ctx.Width()
	title := bloom.Text(l.Title).Style(l.TitleStyle).Truncate()
	text := bloom.Text(l.Text).Style(l.TextStyle).Truncate()
	parts := slices.Clone(l.Lead)
	switch {
	case l.Title == "":
		parts = append(parts, bloom.Auto(text))
	case l.Text == "":
		parts = append(parts, bloom.Auto(title))
	case fits:
		parts = append(parts, bloom.Fixed(titleW, title), Sep(l.Sep, l.SepStyle, method), bloom.Auto(text))
	default:
		parts = append(parts, bloom.Auto(title.Tooltip(l.Title+l.Sep+l.Text)))
	}
	return bloom.Row(append(parts, l.End...)...)
}

// Sep returns s in st, in a slot that keeps its width.
func Sep(s string, st lipgloss.Style, method ansi.Method) bloom.SlotNode {
	return bloom.Fixed(method.StringWidth(s), bloom.Text(s).Style(st).NoWrap())
}
