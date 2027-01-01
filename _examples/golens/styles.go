// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/lrstanley/bubbletint/chromatint/v2"
	tint "github.com/lrstanley/bubbletint/v2"
)

// styles holds the example's styles. newStyles makes them all from one
// bloom/style theme, so none of them is a package global.
//
// The model keeps the styles, and gives a copy to each component it keeps. A
// component that is built again for each frame takes a pointer to its
// builder's styles, which avoids copying them every frame.
type styles struct {
	theme *style.Theme

	text   lipgloss.Style
	muted  lipgloss.Style
	faint  lipgloss.Style
	bright lipgloss.Style
	accent lipgloss.Style

	item         lipgloss.Style
	itemPath     lipgloss.Style
	itemSel      lipgloss.Style
	itemSelHover lipgloss.Style
	itemPreview  lipgloss.Style
	itemHover    lipgloss.Style
	bar          lipgloss.Style
	name         lipgloss.Style
	nameSel      lipgloss.Style
	nameExternal lipgloss.Style
	meta         lipgloss.Style
	iconFunc     lipgloss.Style
	iconMethod   lipgloss.Style
	iconIface    lipgloss.Style
	iconExternal lipgloss.Style
	wire         lipgloss.Style
	wireHot      lipgloss.Style

	screen       lipgloss.Style
	panel        lipgloss.Style
	dialog       lipgloss.Style
	row          lipgloss.Style
	rowSel       lipgloss.Style
	rowSelBlur   lipgloss.Style
	code         map[chroma.TokenType]lipgloss.Style
	mark         lipgloss.Style
	lineNo       lipgloss.Style
	lineNoMarked lipgloss.Style

	// Styles for the code view's lists, and for rows under the pointer.
	// callsPanel has no padding because the rows in it have their own.
	callsPanel      lipgloss.Style
	rowHover        lipgloss.Style
	rowSelHover     lipgloss.Style
	rowSelBlurHover lipgloss.Style

	// codeStyle is the chroma style that chromatint makes from the tint. It
	// sets no backgrounds, so code takes the background of its pane.
	codeStyle *chroma.Style

	// painted caches highlighted lines of code, because they are drawn again
	// every frame while anything animates.
	painted map[paintKey]string
}

// paintKey is the cache key of a highlighted line: the function, the line in
// its code or -1 for its signature, and the callee whose call sites are
// marked on the line. marked is nil if none are.
type paintKey struct {
	f      *fn
	marked *fn
	line   int
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, for example muted text or the selected row, and never for
// a color. The example therefore reads well on any theme, dark or light.
//
// Code is the exception, because a theme has no roles for syntax. chromatint
// colors it from the palette of c, the tint that t was made from.
func newStyles(t *style.Theme, c *tint.Tint) styles {
	// The tree, the sidebar and the code view's lists sit on panels, and
	// search sits on a dialog. Each takes its styles from the layer it is on,
	// so that a row's highlight contrasts with that layer.
	panel, dialog := t.On(style.Surface), t.On(style.Raised)
	onSel := t.On(style.SelectedRow).Text() // text on the selected row
	// A list without focus marks its selection with a quieter style. The tree
	// marks the path to the selected function the same way. Both kinds of
	// selection have another shade for when the pointer is over them.
	const (
		sel     = style.Selected | style.Focus
		selBlur = style.Selected
	)

	// The callees of the selected function are drawn on a fill halfway
	// between the screen's background and a panel's. The theme has no layer
	// between those two, so this blends them.
	pal := t.Palette()
	preview := lipgloss.Blend1D(3, pal.Background.Fill.Color, pal.Surface.Fill.Color)[1]

	codeStyle, err := chroma.NewStyle("golens", chromatint.StyleEntry(c, false))
	if err != nil {
		panic(err)
	}

	item := panel.Fill().PaddingRight(1)
	pad := func(st lipgloss.Style) lipgloss.Style { return st.Padding(0, 1) }
	return styles{
		theme: t,

		text:   t.Text(),
		muted:  t.Muted(),
		faint:  t.Subtle(),
		bright: t.Heading(),
		accent: t.ToneText(style.Primary),

		item:         item,
		itemPath:     style.Onto(panel.Text(), panel.Row(selBlur)).PaddingRight(1),
		itemSel:      style.Onto(onSel, panel.Row(sel)).PaddingRight(1),
		itemSelHover: style.Onto(onSel, panel.Row(sel|style.Hover)).PaddingRight(1),
		itemPreview:  item.Background(preview),
		itemHover:    style.Onto(panel.Text(), panel.Row(style.Hover)).PaddingRight(1),
		bar:          panel.ToneText(style.Primary),
		name:         panel.Text(),
		nameSel:      onSel.Bold(true),
		nameExternal: panel.Muted().Italic(true),
		meta:         panel.Muted(),
		// Hue tells the kinds of function apart, and means nothing else. The
		// theme's status tones stand in for the tint's yellow, blue and cyan.
		iconFunc:     panel.ToneText(style.Warning),
		iconMethod:   panel.ToneText(style.Info),
		iconIface:    panel.ToneText(style.Secondary),
		iconExternal: panel.Muted(),
		wire:         t.Line(),
		wireHot:      t.ToneText(style.Primary),

		screen:     t.Fill(),
		panel:      pad(panel.Fill()),
		dialog:     pad(dialog.Frame(style.Neutral, style.Idle)),
		row:        pad(panel.Text()),
		rowSel:     pad(style.Onto(onSel, panel.Row(sel))),
		rowSelBlur: pad(style.Onto(panel.Text(), panel.Row(selBlur))),

		code:         make(map[chroma.TokenType]lipgloss.Style),
		mark:         panel.Tone(style.Primary, style.Soft, style.Idle).Bold(true),
		lineNo:       panel.Subtle(),
		lineNoMarked: panel.ToneText(style.Primary),

		callsPanel:      panel.Fill(),
		rowHover:        pad(style.Onto(panel.Text(), panel.Row(style.Hover))),
		rowSelHover:     pad(style.Onto(onSel, panel.Row(sel|style.Hover))),
		rowSelBlurHover: pad(style.Onto(panel.Text(), panel.Row(selBlur|style.Hover))),

		codeStyle: codeStyle,
		painted:   make(map[paintKey]string),
	}
}

// icon returns f's icon and its style.
func (st *styles) icon(f *fn) (string, lipgloss.Style) {
	switch f.kind {
	case kindMethod:
		return "ƒ", st.iconMethod
	case kindInterface:
		return "◇", st.iconIface
	case kindExternal:
		return "ƒ", st.iconExternal
	case kindFunc:
	}
	return "ƒ", st.iconFunc
}

// line returns line i of f's code, highlighted, with each call site of the
// callee marked drawn in the mark style.
func (st *styles) line(f *fn, i int, marked *fn) string {
	sites := f.sites[marked]
	var on []site
	for _, s := range sites {
		if s.line == i {
			on = append(on, s)
		}
	}
	if len(on) == 0 {
		marked = nil
	}
	key := paintKey{f: f, marked: marked, line: i}
	if s, ok := st.painted[key]; ok {
		return s
	}
	var mark func(int) bool
	if len(on) > 0 {
		mark = func(col int) bool {
			for _, s := range on {
				if s.col == col {
					return true
				}
			}
			return false
		}
	}
	s := st.paint(f.src[i], f.toks[i], mark)
	st.painted[key] = s
	return s
}

// signature returns f's signature, highlighted.
func (st *styles) signature(f *fn) string {
	key := paintKey{f: f, line: -1}
	if s, ok := st.painted[key]; ok {
		return s
	}
	lines := strings.Split(f.sig, "\n")
	toks := highlight(lines)
	for i := range lines {
		lines[i] = st.paint(lines[i], toks[i], nil)
	}
	s := strings.Join(lines, "\n")
	st.painted[key] = s
	return s
}
