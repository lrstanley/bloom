// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/match"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// widths holds the width of the widest of each of the options' texts. It's
// used to size a field and its menu, and to line the details up in a column.
// It's kept for both methods, because a field in a form is measured with
// [bloom.Measure] and then drawn in each frame, and they can differ.
type widths struct {
	by    [2]textWidths // by the [ansi.Method] they're measured with
	hints bool          // whether any option has a hint
}

// textWidths holds the widths that one [ansi.Method] finds.
type textWidths struct{ label, detail, why, group int }

// add widens w to fit an option with these texts.
func (w *widths) add(label, detail, why, group string, disabled, hint bool) {
	w.hints = w.hints || hint
	labels, groups := widthsOf(label), widthsOf(group)
	var details, whys [2]int
	if disabled && why != "" {
		// The reason it can't be picked shows in place of its detail.
		whys = widthsOf(why)
	} else {
		details = widthsOf(detail)
	}
	for i := range w.by {
		b := &w.by[i]
		b.label, b.group = max(b.label, labels[i]), max(b.group, groups[i])
		b.detail, b.why = max(b.detail, details[i]), max(b.why, whys[i])
	}
}

// widthsOf returns the width of s by each [ansi.Method].
func widthsOf(s string) [2]int {
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' {
			return [2]int{ansi.WcWidth: ansi.WcWidth.StringWidth(s), ansi.GraphemeWidth: ansi.GraphemeWidth.StringWidth(s)}
		}
	}
	return [2]int{len(s), len(s)}
}

// columns returns the widths of the widest label and the widest detail, for
// lining the details up in a column. A reason an option can't be picked
// counts as a detail, with locked before it.
func (w *widths) columns(locked string, method ansi.Method) (label, detail int) {
	b := &w.by[method]
	detail = b.detail
	if b.why > 0 {
		detail = max(detail, method.StringWidth(locked)+b.why)
	}
	return b.label, detail
}

// rowWidth returns the width of a row of the options as rs draws it. That
// is the label, the gap between the columns and the detail, plus the row's
// padding and what goes before the label: the cursor's lead, and the marks,
// which are marks cells wide. If a group's heading is wider, it returns the
// heading's width.
func (w *widths) rowWidth(rs *list.Styles, marks int, method ansi.Method) int {
	label, detail := w.columns(rs.Rows.Locked, method)
	n := label
	if detail > 0 {
		n += 2 + detail
	}
	n += method.StringWidth(rs.Rows.Lead) + 2*rs.Rows.Pad + marks
	if group := w.by[method].group; group > 0 {
		n = max(n, method.StringWidth(rs.Rows.Lead)+rs.Rows.Pad+group)
	}
	return n
}

// markWidth returns how many cells a row's mark takes up, with the space after
// it. glyphs are those that can be drawn there.
func markWidth(method ansi.Method, glyphs ...string) int {
	n := 0
	for _, g := range glyphs {
		n = max(n, method.StringWidth(g))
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
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		labelW, detailW := w.columns(locked, ctx.WidthMethod())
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
func hintLine(text string, rs *list.Styles, hs lipgloss.Style, n int, method ansi.Method) bloom.Child {
	if text == "" {
		return nil
	}
	pad := method.StringWidth(rs.Rows.Lead) + rs.Rows.Pad
	return bloom.Row(bloom.Fixed(pad, nil), bloom.Fill(fit.Lines(text, hs, n)), bloom.Fixed(rs.Rows.Pad, nil))
}

// hintLines returns how many lines a menu of st keeps for the hint of the
// option under the cursor: its HintLines, or zero if no option has a hint.
func (w *widths) hintLines(st *MenuStyles) int {
	if st.HintLines > 0 && w.hints {
		return st.HintLines
	}
	return 0
}
