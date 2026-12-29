// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/internal/match"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// widths holds the width of the widest of each of the options' texts. It's
// used to size a field and its menu, and to line the details up in a column.
type widths struct {
	label, detail, why, group int
	hints                     bool // whether any option has a hint
}

// add widens w to fit an option with these texts.
func (w *widths) add(label, detail, why, group string, disabled, hint bool) {
	w.label = max(w.label, ansi.StringWidth(label))
	w.group = max(w.group, ansi.StringWidth(group))
	w.hints = w.hints || hint
	if disabled && why != "" {
		// The reason it can't be picked shows in place of its detail.
		w.why = max(w.why, ansi.StringWidth(why))
	} else {
		w.detail = max(w.detail, ansi.StringWidth(detail))
	}
}

// columns returns the widths of the widest label and the widest detail, for
// lining the details up in a column. A reason an option can't be picked
// counts as a detail, with locked before it.
func (w *widths) columns(locked string) (label, detail int) {
	detail = w.detail
	if w.why > 0 {
		detail = max(detail, ansi.StringWidth(locked)+w.why)
	}
	return w.label, detail
}

// rowWidth returns the width of a row of the options as rs draws it. That
// is the label, the gap between the columns and the detail, plus the row's
// padding and what goes before the label: the cursor's lead, and the marks,
// which are marks cells wide. If a group's heading is wider, it returns the
// heading's width.
func (w *widths) rowWidth(rs *list.Styles, marks int) int {
	label, detail := w.columns(rs.Rows.Locked)
	n := label
	if detail > 0 {
		n += 2 + detail
	}
	n += ansi.StringWidth(rs.Rows.Lead) + 2*rs.Rows.Pad + marks
	if w.group > 0 {
		n = max(n, ansi.StringWidth(rs.Rows.Lead)+rs.Rows.Pad+w.group)
	}
	return n
}

// markWidth returns how many cells a row's mark takes up, with the space after
// it. glyphs are those that can be drawn there.
func markWidth(glyphs ...string) int {
	n := 0
	for _, g := range glyphs {
		n = max(n, ansi.StringWidth(g))
	}
	if n == 0 {
		return 0
	}
	return n + 1
}

// optionRow returns an option's row in a menu. The letters of its label at
// pos are highlighted. Beside the label is its detail, or the reason it
// can't be picked. The details line up in a column across the options, using
// the widths in w.
//
// A row can be disabled for a reason that has nothing to do with its option, for
// example because no more can be picked. Its label isn't struck through then.
func optionRow[T comparable](o *Option[T], r collection.Row, pos []int, w *widths, locked string) bloom.Child {
	base := r.TextStyle()
	if o.Disabled {
		base = base.Strikethrough(true)
	}
	detail, ds := o.Detail, r.Ink.Muted
	if r.Item.Disabled {
		ds = r.Ink.Disabled
		if r.Item.Reason != "" {
			detail = locked + r.Item.Reason
		}
	}
	label := o.Label
	if len(pos) > 0 {
		label = match.Highlight(o.Label, pos, base, r.Ink.Match)
	}
	title := bloom.Text(label).Style(base).Truncate()
	if detail == "" {
		return title
	}
	labelW, detailW := w.columns(locked)
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		// The labels keep the full width of their column while the details
		// fit beside it. When there's less room, the label column shrinks,
		// but not below half the width.
		cw := min(labelW, max(ctx.Width()-2-detailW, ctx.Width()/2))
		return bloom.Row(
			bloom.Fixed(cw, title),
			bloom.Fill(bloom.Text("  "+detail).Style(ds).Truncate()),
		)
	})
}

// hintLine returns text, the hint of the option under a menu's cursor,
// aligned with the options' labels as rs draws them. It wraps at words to at
// most n lines. If it doesn't fit, the last line is cut with "…", and the
// hint's tooltip shows the whole text.
func hintLine(text string, rs *list.Styles, hs lipgloss.Style, n int) bloom.Child {
	if text == "" {
		return nil
	}
	pad := ansi.StringWidth(rs.Rows.Lead) + rs.Rows.Pad
	return bloom.Row(bloom.Fixed(pad, nil), bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w := max(ctx.Width()-rs.Rows.Pad, 1)
		lines := strings.Split(ansi.Wrap(text, w, ""), "\n")
		if len(lines) <= n {
			return bloom.Text(strings.Join(lines, "\n")).Style(hs).NoWrap()
		}
		lines[n-1] = ansi.Truncate(strings.Join(lines[n-1:], " "), w, "…")
		return bloom.Text(strings.Join(lines[:n], "\n")).Style(hs).NoWrap().Tooltip(text)
	})))
}

// scrollable is what has the scrollbar of a menu: its list, or the collection
// of its rows.
type scrollable interface {
	Scrollbar(ctx bloom.Context) bloom.ScrollbarNode
}

// menuScrollbar puts the scrollbar of l on the right border of node, the
// menu's box. If the scrollbar's thumb has no color of its own, it takes the
// border's color.
func menuScrollbar(node bloom.BoxNode, ctx bloom.Context, l scrollable, st *MenuStyles) bloom.BoxNode {
	bars := st.List.Rows.Scrollbar
	if _, unset := bars.ThumbStyle.GetForeground().(lipgloss.NoColor); unset {
		bars.ThumbStyle = bars.ThumbStyle.Foreground(st.Menu.GetBorderRightForeground())
	}
	return node.Edge(bloom.Right, bloom.Stretch, l.Scrollbar(ctx).Style(bars))
}

// hintLines returns how many lines a menu of st keeps for the hint of the
// option under the cursor: its HintLines, or zero if no option has a hint.
func (w *widths) hintLines(st *MenuStyles) int {
	if st.HintLines > 0 && w.hints {
		return st.HintLines
	}
	return 0
}

// rowsTall returns how tall n rows are, with gap lines between them.
func rowsTall(n, gap int) int {
	if n <= 0 {
		return 0
	}
	return n + (n-1)*gap
}

// barBeside reports whether the scrollbar goes in a column beside the n rows
// of a menu of st, which is h rows tall and has foot lines under the rows.
// It does if the menu has no right border and its rows don't all fit.
func barBeside(st *MenuStyles, n, h, foot int) bool {
	if st.Menu.GetBorderRightSize() > 0 {
		return false
	}
	return rowsTall(n, st.List.Rows.Gap) > h-st.Menu.GetVerticalFrameSize()-foot
}
