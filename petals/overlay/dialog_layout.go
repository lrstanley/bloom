// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minInput is the fewest cells a dialog gives its input, where the screen has
// room.
const minInput = 32

// minBody is the fewest rows of a longer body that show before a dialog gives
// up its blank lines for more.
const minBody = 3

// scrollExtent is how much of a dialog's body the last layout showed.
type scrollExtent struct {
	body int // how many rows the body has
	// view is the context of the space the body shows in. Once the layout is
	// done, it holds the final size.
	view *bloom.Context
}

// rows returns how many rows of the body show.
func (e *scrollExtent) rows() int {
	if e.view == nil {
		return 0
	}
	return e.view.Height()
}

// most returns how far the body can scroll.
func (e *scrollExtent) most() int { return max(e.body-e.rows(), 0) }

// page returns how far a page key scrolls.
func (e *scrollExtent) page() int { return max(e.rows()-1, 1) }

// scrolls reports whether the body is taller than the space it shows in.
func (e *scrollExtent) scrolls() bool { return e.most() > 0 }

// bodyID returns the ID of the scroll that the dialog's body is in.
func (d *Dialog) bodyID() bloom.ID { return d.id.Sub("body") }

// scrollTo scrolls the body to row y, or as near as it can.
func (d *Dialog) scrollTo(y int) tea.Cmd {
	d.offset = max(min(y, d.extent.most()), 0)
	return nil
}

// scrollBy scrolls the body by n rows.
func (d *Dialog) scrollBy(n int) tea.Cmd { return d.scrollTo(min(d.offset, d.extent.most()) + n) }

// Attach returns page with the dialog over it while the dialog is open. Wrap
// the app's whole layout, including its own layers, so that the dialog goes
// over them. With several dialogs, the outermost goes over the others:
//
//	return m.overwrite.Attach(m.save.Attach(page))
//
// Always attach the dialog, open or not. It adds nothing to page while it's
// closed.
func (d *Dialog) Attach(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		var layers []bloom.LayerNode
		if d.open {
			layers = append(layers, d.layer(d.styles.In(ctx)))
		}
		return bloom.Overlay(page, layers...)
	})
}

// Layer returns the dialog's layer, for an app that places the layer itself
// because [Dialog.Attach] doesn't fit. Use it only while the dialog is open:
//
//	var layers []bloom.LayerNode
//	if m.confirm.IsOpen() {
//		layers = append(layers, m.confirm.Layer())
//	}
//	return bloom.Overlay(page, layers...)
func (d *Dialog) Layer() bloom.LayerNode {
	if d.root == nil {
		return d.layer(d.styles.Get())
	}
	return d.layer(d.styles.On(d.root.Theme().Scope))
}

func (d *Dialog) layer(st DialogStyles) bloom.LayerNode {
	l := bloom.Layer(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return d.layout(ctx, &st) })).
		ID(d.id).
		Modal().
		Margin(1).
		Max(d.maxW, d.maxH).
		On(on.ClickOutside(func() tea.Cmd { return d.dismiss(ClickOutside) })).
		Keys(d.handlers()...)
	if len(st.Backdrop) > 0 {
		l = l.Backdrop(st.Backdrop...)
	}
	if st.Open.Enabled() {
		l = l.Enter(st.Open.Options(), dialogMotion(st.Open))
	}
	if st.Close.Enabled() {
		l = l.Exit(st.Close.Options(), dialogMotion(st.Close))
	}
	if d.decorate != nil {
		l = d.decorate(l)
	}
	return l
}

// dialogMotion returns the effect of a dialog that appears or goes with tr.
// If tr can move cells, they fly out of the dialog's middle.
func dialogMotion(tr style.Transition) fx.Effect {
	if tr.Move {
		return fx.Fly{From: fx.Middle, Plain: true}
	}
	return fx.Fade{}
}

// layout returns the dialog's box, with the title on its top border.
func (d *Dialog) layout(ctx bloom.Context, st *DialogStyles) bloom.Child {
	edge := lipgloss.NewStyle()
	if bg := st.Box.GetBorderTopBackground(); style.HasColor(bg) {
		edge = edge.Background(bg)
	}
	// rows adds all of the padding but the left itself.
	content := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return d.rows(ctx, st) })
	box := bloom.Box(st.Box.PaddingTop(0).PaddingRight(0).PaddingBottom(0), content).
		Theme(ctx.Theme().On(style.Raised)).
		On(on.Scroll(func(_, dy int) tea.Cmd { return d.scrollBy(dy * ctx.WheelStep()) }))
	if d.title != "" {
		box = box.Edge(bloom.Top, bloom.Start, bloom.Text(" "+d.title+" ").Style(style.Onto(st.Title, edge)).Truncate())
	}
	return box
}

// The blank lines and the hint are dropped from a dialog without room for all
// of it, in this order.
const (
	dropPadding = iota + 1
	dropGap
	dropHint
)

// rows returns what's in the dialog's box. If it doesn't all fit, the blank
// lines go first, and then the text and the body scroll. The input and the
// buttons stay in sight.
func (d *Dialog) rows(ctx bloom.Context, st *DialogStyles) bloom.Child {
	// The rows leave the right padding free, so that the scrollbar can go in
	// its last column. The scrollbar needs one even if the box has no padding.
	padR := max(st.Box.GetPaddingRight(), 1)
	w := max(ctx.Width()-padR, 1)
	measure := func(w, h int, c bloom.Child) bloom.Size {
		// What a node measures can depend on its theme.
		return bloom.Measure(w, h, bloom.Box(lipgloss.NewStyle(), c).Theme(ctx.Theme()))
	}
	var rows []bloom.Child
	fixed := 0 // the rows that always show
	inset := func(c bloom.Child) bloom.Child { return bloom.Row(bloom.Fill(c), bloom.Fixed(padR, nil)) }
	keep := func(c bloom.Child) {
		h := measure(w, 0, c).H
		fixed += h
		rows = append(rows, bloom.Auto(inset(c)).Min(h))
	}
	blank := func(n, drop int) { rows = append(rows, bloom.Fixed(n, nil).Collapsible(drop)) }

	// The title is on the box's edge, which gives it no room of its own. This
	// row of no height makes the box wide enough for it and for the input.
	least := ansi.StringWidth(d.title) + 2
	if d.input != nil {
		least = max(least, minInput)
	}
	rows = append(rows, bloom.Fixed(0, bloom.Text(strings.Repeat(" ", least+padR)).NoWrap()))
	blank(st.Box.GetPaddingTop(), dropPadding)

	d.extent = scrollExtent{}
	body := d.content(st)
	bodyAt := len(rows)
	if body != nil {
		rows = append(rows, nil) // once it's known how much room the rest needs
	}
	if d.input != nil {
		if body != nil {
			blank(1, dropGap)
		}
		if d.require != "" {
			keep(bloom.Text(d.ask(st)))
		}
		keep(d.input)
		if d.require != "" {
			rows = append(rows, bloom.Fixed(1, inset(d.mismatch(st))).Collapsible(dropHint))
		}
	}
	if body != nil || d.input != nil {
		blank(1, dropGap)
	}
	keep(d.buttonRow(w, measure))
	blank(st.Box.GetPaddingBottom(), dropPadding)

	if body != nil {
		h := d.contentHeight(st, w, measure)
		rows[bodyAt] = bloom.Fill(d.scrolled(st, body, h, padR)).Min(max(min(h, minBody, ctx.Height()-fixed), 0))
	}
	return bloom.Column(rows...)
}

// buttonRow returns the buttons at the right of a row w cells wide, or one
// under the other if they don't fit in it.
func (d *Dialog) buttonRow(w int, measure func(w, h int, c bloom.Child) bloom.Size) bloom.Child {
	bs := d.Buttons()
	buttons := make([]bloom.Child, len(bs))
	for i, b := range bs {
		buttons[i] = b
	}
	if row := bloom.Row(buttons...).Gap(2); len(bs) == 1 || measure(0, 1, row).W <= w {
		return bloom.Column(bloom.Auto(row).Align(bloom.End))
	}
	for i, b := range buttons {
		buttons[i] = bloom.Auto(b).Align(bloom.End)
	}
	return bloom.Column(buttons...).Gap(1)
}

// content returns the text and the body, which scroll together, or nil if
// there's neither.
func (d *Dialog) content(st *DialogStyles) bloom.Child {
	parts := d.textRows(st)
	if d.body != nil {
		if len(parts) > 0 {
			parts = append(parts, bloom.Fixed(1, nil))
		}
		parts = append(parts, bloom.Auto(d.body))
	}
	if len(parts) == 0 {
		return nil
	}
	return bloom.Column(parts...)
}

func (d *Dialog) textRows(st *DialogStyles) []bloom.Child {
	var rows []bloom.Child
	if d.text != "" {
		rows = append(rows, bloom.Auto(bloom.Text(d.text).Style(st.Text)))
	}
	if d.detail != "" {
		rows = append(rows, bloom.Auto(bloom.Text(d.detail).Style(st.Detail)))
	}
	return rows
}

// textHeight is how many rows a dialog's text took when it was last measured,
// and what that depends on. Wrapping a long text for every frame is slow.
type textHeight struct {
	text, detail string
	w            int
	pad          [4]int // the frame sizes of both styles
	rows         int
}

// contentHeight returns how many rows content takes in w cells.
func (d *Dialog) contentHeight(st *DialogStyles, w int, measure func(w, h int, c bloom.Child) bloom.Size) int {
	now := textHeight{text: d.text, detail: d.detail, w: w}
	now.pad[0], now.pad[1] = st.Text.GetFrameSize()
	now.pad[2], now.pad[3] = st.Detail.GetFrameSize()
	now.rows = d.texts.rows
	if now != d.texts {
		now.rows = measure(w, 0, bloom.Column(d.textRows(st)...)).H
		d.texts = now
	}
	h := now.rows
	if d.body != nil {
		if h > 0 {
			h++ // the blank row between them
		}
		h += measure(w, 0, d.body).H
	}
	return h
}

// scrolled returns body, which is h rows tall, in a scroll. The scrollbar is
// at the end of the box's right padding, which is padR cells wide.
func (d *Dialog) scrolled(st *DialogStyles, body bloom.Child, h, padR int) bloom.Child {
	return bloom.LayoutFunc(func(view bloom.Context) bloom.Child {
		d.extent = scrollExtent{body: h, view: &view}
		// The offset can be past the end, because the screen has grown or the
		// text has changed since.
		off := min(d.offset, d.extent.most())
		bar := bloom.ScrollbarOf(d.bodyID()).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover).OnScroll(d.scrollTo)
		return bloom.Row(
			bloom.Fill(bloom.Scroll(body, off).ID(d.bodyID())),
			bloom.Fixed(padR-1, nil),
			bloom.Fixed(1, bar),
		)
	})
}

// ask returns the line that says what to type, for [Dialog.Require].
func (d *Dialog) ask(st *DialogStyles) string {
	before, after, _ := strings.Cut(st.Ask, "%s")
	return st.Text.Render(before) + st.Name.Render(d.require) + st.Text.Render(after)
}

// mismatch returns what's shown under the input of [Dialog.Require] while its
// text doesn't match. It's quiet as long as the text can still become the
// right one.
func (d *Dialog) mismatch(st *DialogStyles) bloom.Child {
	switch v := d.input.Value(); {
	case v == "" || d.matches():
		return nil
	case strings.HasPrefix(d.require, v):
		return bloom.Text(st.Partial).Style(st.Detail).Truncate()
	}
	return bloom.Text(st.Mismatch).Style(st.MismatchStyle).Truncate()
}
