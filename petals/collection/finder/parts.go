// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/drawfocus"
	"charm.land/lipgloss/v2"
)

// Parts are the pieces of a finder, for a program that draws the finder its own way. The
// finder still loads, matches, marks, previews, and handles its keys and the mouse, while the
// program decides what to draw and where. Call [Model.Parts] for them in each layout.
type Parts struct {
	// Matches is how many items the query matches, of the Items there are so far.
	Matches, Items int
	// Loading is set while a [Model.Load] is still sending items. Err is why the last one
	// failed.
	Loading bool
	Err     error
	// Focused is set when the finder should be drawn as focused.
	Focused bool

	m   *Model
	ctx bloom.Context
}

// Parts returns the finder's parts, for the program to lay out in place of [Model.Layout].
// ctx is the context of the program's layout. In any one frame, lay the finder out either
// with Parts or with its own Layout, not both.
//
// Of the finder's [Styles], the parts only use those for what they draw: Rows, Input,
// Scanning, and those of the preview.
func (m *Model) Parts(ctx bloom.Context) *Parts {
	m.drawn, m.frame, m.part, m.method = m.styles.In(ctx), ctx.Frame, nil, ctx.WidthMethod()
	return &Parts{
		Matches: m.Matches(), Items: m.Len(), Loading: m.Loading(), Err: m.err,
		Focused: m.detached || drawfocus.Shown(ctx, m.Focused(), m.focus),
		m:       m, ctx: ctx,
	}
}

// Box returns the finder's node: a box in st around child, which is what the program drew
// from the parts. Put everything that belongs to the finder inside it. The node has the
// finder's ID, and handles its keys while it has the focus.
func (p *Parts) Box(st lipgloss.Style, child bloom.Child) bloom.BoxNode {
	return p.m.node(bloom.Box(st, child).ID(p.m.id), p.m.handlers())
}

// Query returns the field that the query is typed in, one line tall. A finder that's
// [Model.Detached] has none, and then it's nil.
func (p *Parts) Query() bloom.Child {
	if p.m.detached {
		return nil
	}
	return p.m.in
}

// Rows returns the results in sight, scrolled to keep the cursor in sight. The function row
// draws each one, and can be nil for what the finder draws itself. What the program draws has
// no mark unless it draws one, with [Row.MarkHandlers] on it. The wheel, clicks and drags work
// as they do in the finder's own look.
//
// It returns nil when there are no results.
func (p *Parts) Rows(row func(r Row) bloom.Child) bloom.Child {
	if p.m.rows.Len() == 0 {
		return nil
	}
	p.m.part = row
	return p.m.rows
}

// Scrollbar returns the scrollbar of the rows, to put in a column one cell wide. It draws
// nothing while all rows are in sight.
func (p *Parts) Scrollbar() bloom.ScrollbarNode { return p.m.rows.Scrollbar(p.ctx) }

// Scanning returns the spinner that shows while items load, or nil if none do.
func (p *Parts) Scanning() bloom.Child {
	if !p.m.Loading() {
		return nil
	}
	return p.m.spinner
}

// Preview returns the preview of the item under the cursor, with its title above it. It's nil
// without a [Model.Preview], and while the user has hidden it.
func (p *Parts) Preview() bloom.Child {
	if !p.m.PreviewShown() {
		return nil
	}
	return bloom.LayoutFunc(p.m.previewPane)
}
