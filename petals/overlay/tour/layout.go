// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"image"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Attach returns page with the tour over it while the tour is on. Wrap the
// app's whole layout, including its own layers, so that the tour can point at
// anything in it.
//
// Always attach the tour, whether it's on or not. It adds nothing to page while
// it's off.
func (t *Tour) Attach(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		if !t.on {
			return bloom.Overlay(page)
		}
		st := t.styles.In(ctx)
		var layers []bloom.LayerNode
		if t.beacons {
			layers = t.beaconLayers(ctx, &st)
		}
		if t.at >= 0 {
			layers = append(layers, t.callout(ctx, &st)...)
		}
		return bloom.Overlay(page, layers...)
	})
}

// target returns the part of the target of the step that was on screen in the
// last frame, or an empty rectangle if none was. late is set if that can still
// change, because the step has only just come.
func (t *Tour) target(ctx bloom.Context) (r image.Rectangle, late bool) {
	id := t.steps[t.at].Target
	if id.IsZero() {
		return r, false
	}
	r, ok := ctx.Frame().Visible(id)
	return r, !ok && time.Since(t.moved) < wait
}

// callout returns the callout of the step, and what's between it and the page.
func (t *Tour) callout(ctx bloom.Context, st *Styles) []bloom.LayerNode {
	target, late := t.target(ctx)
	glide := light{
		from: t.from, to: target, at: redraw.Progress(st.Move, t.moved, time.Now()),
		dim: st.Dim, soft: st.Soft, faint: st.Faint, ring: st.Ring,
	}
	if c := st.RingStyle.GetForeground(); style.HasColor(c) {
		glide.line = c
	}
	if late { // the light waits where it was
		glide.to, glide.at = t.from, 1
	}
	if !st.Move.Move {
		glide.at = 1
	}
	t.lit = glide.target()

	handlers := t.handlers()
	// This is apart from the callout because the page stays dimmed while that
	// isn't there.
	shade := bloom.Layer(bloom.Text(" ")).ID(t.id.Sub("shade")).Size(1, 1).Transparent().Inert().Backdrop(glide)
	card := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return t.card(ctx, st) })
	w := min(t.width, ctx.Width())
	box := bloom.Layer(card).ID(t.id).Modal().Size(w, 0).Keys(handlers...)
	step := &t.steps[t.at]
	screen := bloom.Size{W: ctx.Width(), H: ctx.Height()}
	size := fit.Size(ctx.Theme(), w, 0, card)
	box = box.Size(w, size.H) // so that it isn't measured again
	switch side, ok := place(target, screen, size, step.Side); {
	case late:
		// Stay put until the target shows.
		if last, open := ctx.Frame().Rect(t.id); open {
			box = box.Place(image.Rectangle{Min: last.Min, Max: last.Min.Add(image.Pt(w, 0))})
		}
	case target.Empty():
	case ok:
		dx, dy := side.Vector()
		box = box.AnchorTo(step.Target, side).AnchorAlign(bloom.Center).Offset(-dx, -dy).Arrow(st.Arrow)
		if whole, _ := ctx.Frame().Rect(step.Target); whole != target { // partly out of sight
			box = box.AnchorIn(target.Sub(whole.Min))
		}
	case target.Dx() >= size.W+4 && target.Dy() >= size.H+4:
		// It fills most of the screen, so the callout goes in it, near the bottom,
		// where there tends to be less.
		at := image.Pt((target.Min.X+target.Max.X-size.W)/2, target.Max.Y-2-size.H)
		box = box.Place(image.Rectangle{Min: at, Max: at.Add(image.Pt(size.W, size.H))})
	case target.Min.Y > screen.H-target.Max.Y:
		box = box.Anchor(bloom.Center, bloom.Start)
	default:
		box = box.Anchor(bloom.Center, bloom.End)
	}
	layers := []bloom.LayerNode{shade, box}
	for i := range layers {
		if st.Open.Enabled() {
			layers[i] = layers[i].Enter(st.Open.Options(), fx.Fade{})
		}
		if st.Close.Enabled() {
			layers[i] = layers[i].Exit(st.Close.Options(), fx.Fade{})
		}
	}
	if st.Move.Move && t.stepped {
		layers[1] = layers[1].Animate(st.Move.Options()...)
	}
	return layers
}

// place returns the side of target for a callout of the given size, on a screen
// that also has room for the arrow. It's prefer if the callout fits there. ok is
// false if it doesn't fit on any side.
func place(target image.Rectangle, screen, size bloom.Size, prefer bloom.Direction) (side bloom.Direction, ok bool) {
	sides := [...]bloom.Direction{bloom.Bottom, bloom.Top, bloom.Right, bloom.Left}
	room := func(d bloom.Direction) bool {
		switch d { //nolint:exhaustive // the others are corners.
		case bloom.Bottom:
			return screen.H-target.Max.Y > size.H
		case bloom.Top:
			return target.Min.Y > size.H
		case bloom.Right:
			return screen.W-target.Max.X > size.W && size.H <= screen.H
		case bloom.Left:
			return target.Min.X > size.W && size.H <= screen.H
		}
		return false
	}
	if room(prefer) {
		return prefer, true
	}
	if prefer == bloom.Right || prefer == bloom.Left { // the other of the two goes first
		sides = [...]bloom.Direction{bloom.Right, bloom.Left, bloom.Bottom, bloom.Top}
	}
	for _, d := range sides {
		if room(d) {
			return d, true
		}
	}
	return 0, false
}

// card returns the callout's box.
func (t *Tour) card(ctx bloom.Context, st *Styles) bloom.Child {
	edge := lipgloss.NewStyle()
	if bg := st.Box.GetBorderTopBackground(); style.HasColor(bg) {
		edge = edge.Background(bg)
	}
	// rows adds the right padding itself.
	content := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return t.rows(ctx, st) })
	box := bloom.Box(st.Box.PaddingRight(0), content).
		Theme(ctx.Theme().On(style.Raised)).
		On(on.Scroll(func(_, dy int) tea.Cmd { return t.scroll.By(dy * ctx.WheelStep()) }))
	skip, room := "", ctx.Width()-4 // the corners, and a cell beside each
	switch {
	case t.beacons:
		skip = st.Later
	case t.remaining():
		skip = st.Skip
	}
	if skip != "" {
		room -= fit.Size(ctx.Theme(), 0, 1, t.skip.Label(skip)).W + 1
		box = box.Edge(bloom.Top, bloom.End, t.skip)
	}
	title, look := t.title, st.Title
	if title == "" && !t.beacons {
		title, look = t.count(st), st.Count
	}
	if title = " " + title + " "; title != "  " && room > 2 {
		// The title is cut before the button is.
		text := bloom.Text(title).Style(style.Onto(look, edge)).Truncate()
		box = box.Edge(bloom.Top, bloom.Start, bloom.Row(bloom.Fixed(min(ctx.WidthMethod().StringWidth(title), room), text)))
	}
	return box
}

// count returns the number of the step, such as "2 / 5", or "" if there's only
// one.
func (t *Tour) count(st *Styles) string {
	i, n := t.position()
	if n < 2 {
		return ""
	}
	return strconv.Itoa(i+1) + st.CountSep + strconv.Itoa(n)
}

// rows returns what's in the callout's box. If it doesn't all fit, the step
// scrolls, and the blank line goes if only a few rows of it would show. The
// buttons stay in sight.
func (t *Tour) rows(ctx bloom.Context, st *Styles) bloom.Child {
	padR := max(st.Box.GetPaddingRight(), 1) // for the scrollbar
	w := max(ctx.Width()-padR, 1)
	sc := ctx.Theme()
	bottom := bloom.Fixed(1, bloom.Row(bloom.Fill(t.footer(ctx, st, w)), bloom.Fixed(padR, nil)))
	t.scroll.Clear()
	body := t.body(st, ctx.WidthMethod())
	if body == nil {
		return bloom.Column(bottom)
	}
	h := fit.Size(sc, w, 0, body).H
	return bloom.Column(
		t.scroll.Layout(t.id.Sub("body"), body, h, ctx.Height()-1, padR, st.Scrollbar, st.ScrollbarHover),
		bloom.Fixed(1, nil).Collapsible(1),
		bottom,
	)
}

// body returns what the step says, or nil if that's nothing.
func (t *Tour) body(st *Styles, method ansi.Method) bloom.Child {
	step := &t.steps[t.at]
	var rows []bloom.Child
	if step.Title != "" {
		rows = append(rows, bloom.Auto(bloom.Text(step.Title).Style(st.Heading)))
	}
	if step.Text != "" {
		rows = append(rows, bloom.Auto(bloom.Text(step.Text).Style(st.Text)))
	}
	for _, item := range step.Items {
		lead, _ := fit.Lead(st.Bullet, st.BulletStyle, method)
		rows = append(rows, bloom.Auto(bloom.Row(append(lead, bloom.Fill(bloom.Text(item).Style(st.Text)))...)))
	}
	if step.Body != nil {
		rows = append(rows, bloom.Auto(step.Body))
	}
	if len(rows) == 0 {
		return nil
	}
	return bloom.Column(rows...)
}

// footer returns the row of buttons, w cells wide, with the steps between them
// if there's room.
func (t *Tour) footer(ctx bloom.Context, st *Styles, w int) bloom.Child {
	label := st.Done
	switch {
	case t.beacons:
		label = st.Seen
	case t.remaining():
		label = st.Next
	}
	t.next.Label(label)
	t.back.Label(st.Back)
	i, n := t.position()
	if t.beacons || n < 2 {
		return bloom.Row(bloom.Fill(nil), bloom.Auto(t.next))
	}

	// Back leaves its room at the first step, so that nothing moves.
	sc := ctx.Theme()
	backW, nextW := fit.Size(sc, 0, 1, t.back).W, fit.Size(sc, 0, 1, t.next).W
	var back bloom.Child
	if t.hasBack() {
		back = t.back
	}
	var middle bloom.Child
	var middleW int
	if t.title != "" {
		count := t.count(st)
		middle, middleW = bloom.Text(count).Style(st.Count), ctx.WidthMethod().StringWidth(count)
	} else {
		t.dots.SetTotal(n).Select(i)
		middle, middleW = t.dots, 2*n
	}
	if backW+middleW+nextW+2 > w {
		middle, middleW = nil, 0
	}
	return bloom.Row(
		bloom.Fixed(backW, back),
		bloom.Fill(nil), bloom.Fixed(middleW, middle), bloom.Fill(nil),
		bloom.Auto(t.next),
	)
}

// beaconID returns the ID of the dot of step i.
func (t *Tour) beaconID(i int) bloom.ID { return t.id.Sub("beacon").Sub(i) }

// beaconW is how wide a beacon is, with a cell on either side of the dot that
// also counts as a click on it.
const beaconW = 3

// beaconLayers returns the dots of the steps that haven't been seen.
func (t *Tour) beaconLayers(ctx bloom.Context, st *Styles) []bloom.LayerNode {
	var out []bloom.LayerNode
	for i := range t.steps {
		if t.seen[i] || i == t.at || !t.includes(i) {
			continue
		}
		var dot bloom.Child = t.dot
		if t.focus != nil && t.focus.Is(t.beaconID(i)) && t.focus.Visible() {
			dot = bloom.Text(st.BeaconFocus).Style(st.BeaconFocusStyle)
		}
		b := bloom.Auto(bloom.Row(bloom.Fixed(1, nil), bloom.Fixed(1, dot), bloom.Fixed(1, nil))).
			ID(t.beaconID(i)).
			Tooltip(ansi.Strip(t.steps[i].Title)).
			On(on.Press(func() tea.Cmd { return t.Go(i) }))
		if t.focus != nil {
			b = b.Focusable()
		}
		id := t.steps[i].Target
		l := bloom.Layer(b).AnchorTo(id, bloom.Right).Transparent()
		// On something large, the dot goes at its top right, and otherwise after it.
		if r, _ := ctx.Frame().Rect(id); r.Dy() > 2 && r.Dx() > beaconW+1 {
			at := image.Pt(r.Dx()-beaconW-1, 0)
			if in, ok := ctx.Frame().Visible(id); ok { // its top can be out of sight
				at.Y = in.Min.Y - r.Min.Y
			}
			l = l.AnchorTo(id, bloom.BottomRight).AnchorIn(image.Rectangle{Min: at, Max: at})
		}
		out = append(out, l)
	}
	return out
}
