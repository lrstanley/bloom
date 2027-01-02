// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toast

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Attach returns page with the toasts over it. It also adds the stack's keys
// that work wherever the focus is in page: [KeyMap] Focus and the keys of
// the toasts' actions. Wrap the app's whole layout, including its own
// layers, so that the toasts are drawn over them:
//
//	return m.toasts.Attach(bloom.Overlay(page, dialogs...))
func (s *Stack) Attach(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		s.ctx, s.method = ctx, ctx.WidthMethod() // the layer is sized before it's laid out
		var layers []bloom.LayerNode
		if s.Visible() {
			layers = append(layers, s.Layer())
		}
		return bloom.Overlay(page, layers...).Keys(s.Handlers()...)
	})
}

// Handlers returns the stack's keys that work wherever the focus is. Use
// it where [Stack.Attach] doesn't fit, and add the keys to the app's
// outermost node.
//
// They're [KeyMap] Focus, while a toast shows, and the keys of the shown
// toasts' actions. The newest toast's come first, so its action runs if two
// have the same key.
func (s *Stack) Handlers() []key.Handler {
	km := s.km()
	hs := []key.Handler{
		key.Do(km.Focus, s.toggle).When(func() bool { return s.focus != nil && (s.entered || s.Len() > 0) }),
	}
	seen := map[string]bool{}
	for _, it := range slices.Backward(s.shown()) {
		for _, a := range it.t.actions {
			if !a.Key.Enabled() || seen[a.Key.ID] {
				continue
			}
			seen[a.Key.ID] = true
			hs = append(hs, key.Do(a.Key, func() tea.Cmd { return s.act(it, a) }))
		}
	}
	return hs
}

// Layer returns the stack's layer, for an app that places it itself because
// [Stack.Attach] doesn't fit. Add it while the stack has toasts, along with
// the keys from [Stack.Handlers]:
//
//	var layers []bloom.LayerNode
//	if m.toasts.Visible() {
//		layers = append(layers, m.toasts.Layer())
//	}
//	return bloom.Overlay(page, layers...).Keys(m.toasts.Handlers()...)
func (s *Stack) Layer() bloom.LayerNode {
	st := s.st()
	s.drawn = &st
	l := bloom.Layer(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		s.ctx, s.method = ctx, ctx.WidthMethod()
		return s.layout(&st)
	})).
		ID(s.id).
		Anchor(s.x, s.y).
		Margin(s.margin).
		// Let the page show between the toasts, and beside a short pill. The
		// toasts themselves are opaque.
		Transparent().
		On(on.ClickOutside(s.Leave))
	if w := s.width(&st); w > 0 {
		l = l.Size(w, 0)
	}
	return l
}

// Visible reports whether any toast is on screen, including one on its way
// in or out.
func (s *Stack) Visible() bool { return len(s.items) > 0 }

// width returns the width of the stack: that of its widest toast, within the
// limits of the styles. For pills it returns 0, which gives each toast its
// own width.
func (s *Stack) width(st *Styles) int {
	if st.Variant == Pill {
		return 0
	}
	w := 0
	for _, it := range s.items {
		w = max(w, s.natural(it, st))
	}
	w = max(w, st.MinWidth)
	if st.MaxWidth > 0 {
		w = min(w, st.MaxWidth)
	}
	return w
}

// natural returns the width that the toast it needs to show each of its
// lines without wrapping, including its box. That's the widest of its first
// line, its detail and its buttons. The first line is the glyph, the title,
// the count and the ×.
func (s *Stack) natural(it *item, st *Styles) int {
	lk := st.look(it.t.tone)
	frame := lk.Box.GetHorizontalFrameSize()
	indent := s.indent(it, st, lk)
	head := indent + s.method.StringWidth(it.t.title) + s.method.StringWidth(count(it.count)) + s.closeWidth(st)
	w := max(head, indent+s.method.StringWidth(it.t.detail))
	if n := len(it.buttons); n > 0 {
		bw := 0
		for _, b := range it.buttons {
			bw += s.ctx.Measure(0, 1, b).W
		}
		w = max(w, indent+bw+2*(n-1))
	}
	return w + frame
}

// closeWidth returns the width of the close glyph and the space before it,
// or 0 without a glyph.
func (s *Stack) closeWidth(st *Styles) int {
	if st.Close == "" {
		return 0
	}
	return s.method.StringWidth(st.Close) + 1
}

// count returns how many times a toast was shown, such as " ×3", or ""
// for once.
func count(n int) string {
	if n <= 1 {
		return ""
	}
	return " ×" + strconv.Itoa(n)
}

// glyph returns the glyph of the toast it: its own, or else that of its
// look. A toast with a spinner shows the spinner instead.
func glyph(it *item, lk *Look) string {
	if it.t.glyph != "" {
		return it.t.glyph
	}
	return lk.Glyph
}

// indent returns how far to indent the lines under the first, so they line
// up with the title. That's the width of the glyph or spinner and a space,
// or 0 without a glyph.
func (s *Stack) indent(it *item, st *Styles, lk *Look) int {
	if it.spin != nil {
		return max(spinWidth(&st.Spinner.Spin, s.method), s.method.StringWidth(st.Spinner.Still)) + 1
	}
	g := glyph(it, lk)
	if g == "" {
		return 0
	}
	return s.method.StringWidth(g) + 1
}

// spinWidth returns the width of the widest frame of sp.
func spinWidth(sp *feedback.Spin, method ansi.Method) int {
	w := 0
	for _, frame := range sp.Frames {
		n := 0
		for i := range frame {
			n += method.StringWidth(frame[i].Glyph)
		}
		w = max(w, n)
	}
	return w
}

// enterFrom returns the direction toasts come in from. That's the left or
// right side the stack sits on. For a stack centered horizontally, it's the
// top if the stack is at the top, or else the bottom.
func (s *Stack) enterFrom() bloom.Direction {
	switch {
	case s.x == bloom.End:
		return bloom.Right
	case s.x == bloom.Start:
		return bloom.Left
	case s.y == bloom.Start:
		return bloom.Top
	}
	return bloom.Bottom
}

// layout lays out the toasts in a column, with the newest nearest the edge
// the stack sits on. Each toast comes and goes with its presence. The others
// glide out of its way or into its place.
func (s *Stack) layout(st *Styles) bloom.Child {
	items := s.items
	if s.y == bloom.Start {
		items = slices.Clone(items)
		slices.Reverse(items)
	}
	effects := []fx.Effect{fx.Fade{}}
	if st.Enter.Move {
		effects = []fx.Effect{fx.Slide{From: s.enterFrom(), Cells: 8}, fx.Fade{}}
	}
	now := s.now()
	rows := make([]bloom.Child, 0, len(items))
	for i, it := range items {
		card := s.card(it, st, now)
		if i > 0 && st.Gap > 0 {
			// Put the gap above the toast in its slot, so the gap comes and
			// goes with it.
			card = bloom.Column(bloom.Fixed(st.Gap, nil), card)
		}
		eff := effects
		if !it.presence.Shown() {
			eff = []fx.Effect{fx.Fade{}}
		}
		slot := bloom.Auto(bloom.Present(it.presence, card, eff...)).ID(s.id.Sub("slot/" + strconv.Itoa(it.seq)))
		if st.Enter.Enabled() {
			slot = slot.Animate(st.Enter.Options()...)
		}
		rows = append(rows, slot)
	}
	if n := len(s.waiting); n > 0 {
		// Put the count on the side away from the edge, where it doesn't move
		// the toasts as it comes and goes.
		text := bloom.Box(lipgloss.NewStyle(), bloom.Text("+"+strconv.Itoa(n)+" more").Style(st.More).NoWrap()).Opaque()
		more := bloom.Auto(bloom.Column(bloom.Auto(text)).Align(s.x)).ID(s.id.Sub("more"))
		if st.Enter.Enabled() {
			more = more.Animate(st.Enter.Options()...)
		}
		if s.y == bloom.Start {
			rows = append(rows, more)
		} else {
			rows = slices.Insert(rows, 0, bloom.Child(more))
		}
	}
	col := bloom.Column(rows...)
	if st.Variant == Pill {
		col = col.Align(s.x)
	}
	keys := s.km()
	stack := bloom.Fill(col).ID(s.scope()).Scope().On(on.Hover(s.setHover))
	if s.entered {
		stack = stack.Keys(
			key.Do(keys.Up, func() tea.Cmd { return s.move(-1) }),
			key.Do(keys.Down, func() tea.Cmd { return s.move(1) }),
			key.Do(keys.Act, s.actFocused),
			key.Do(keys.Dismiss, s.dismissFocused),
			key.Do(keys.Leave, s.Leave),
		)
	}
	return bloom.Column(stack)
}

// card lays out one toast in the variant of st.
func (s *Stack) card(it *item, st *Styles, now time.Time) bloom.Child {
	lk := st.look(it.t.tone)
	focused := s.hasFocus(it)
	box := lk.Box
	if focused {
		box = lk.Focused
	}
	left := 1.0
	if it.total > 0 {
		// Round up to a thousandth, so a toast that was just shown is full.
		left = math.Ceil(float64(it.remaining(now))/float64(it.total)*1000) / 1000
		left = min(max(left, 0), 1)
	}

	var node bloom.BoxNode
	if st.Variant == Pill {
		node = bloom.Box(box, s.pill(it, st, lk, focused))
	} else {
		node = bloom.Box(box, s.lines(it, st, lk, focused, left))
	}
	node = node.Opaque().ID(s.cardID(it)).On(on.Hover(func(over bool) tea.Cmd {
		it.hovered = over
		return nil
	}))
	if s.entered {
		// Make it focusable only while the focus is in the stack, so that
		// toasts never join the app's own focus order.
		node = node.Focusable()
	}
	var out bloom.Child = node
	if st.Variant == Pill && st.Countdown && it.total > 0 && left < 1 {
		if d, ok := drainOf(box, lk.Drained); ok {
			out = bloom.Transition(left, node, d)
		}
	}
	return out
}

// head returns the parts of a toast's first line: its glyph or spinner, its
// title, and its count. When there isn't enough room, the title is cut and
// the count keeps its width. In a [Pill], the title also keeps up to
// pillTitle cells, because the detail is cut first.
func (s *Stack) head(it *item, lk *Look, pill bool) []bloom.Child {
	parts := make([]bloom.Child, 0, 4)
	switch g := glyph(it, lk); {
	case it.spin != nil:
		parts = append(parts, bloom.Auto(it.spin), bloom.Fixed(1, nil))
	case g != "":
		parts = append(parts, bloom.Auto(bloom.Text(lk.Mark.Render(g)+" ").NoWrap()).Min(s.method.StringWidth(g)+1))
	}
	title := bloom.Auto(bloom.Text(lk.Title.Render(it.t.title)).Truncate())
	if pill {
		title = title.Min(min(s.method.StringWidth(it.t.title), pillTitle))
	}
	parts = append(parts, title)
	if n := count(it.count); n != "" {
		parts = append(parts, bloom.Auto(bloom.Text(lk.Count.Render(n)).NoWrap()).Min(s.method.StringWidth(n)))
	}
	if !pill {
		parts = append(parts, bloom.Space())
	}
	return parts
}

// pillTitle is the most cells of a [Pill]'s title that are kept while its
// detail is cut.
const pillTitle = 16

// closer returns the × that dismisses the toast, or nil if the styles have
// none. It shows while the toast is under the pointer or has the focus.
// Otherwise its space is left blank.
func (s *Stack) closer(it *item, st *Styles, lk *Look, focused bool) bloom.Child {
	if st.Close == "" {
		return nil
	}
	w := s.method.StringWidth(st.Close)
	if !it.hovered && !focused {
		return bloom.Fixed(w+1, nil)
	}
	x := bloom.Text(lk.Close.Render(st.Close)).NoWrap().Tooltip("Dismiss").
		On(on.Click(func() tea.Cmd { return s.hide(it, Dismissed) }))
	return bloom.Fixed(w+1, bloom.Row(bloom.Fixed(1, nil), bloom.Fixed(w, x)))
}

// lines lays out a [Card] or [Bar] toast: its first line, detail, buttons
// and countdown. Everything under the first line is lined up with the title.
func (s *Stack) lines(it *item, st *Styles, lk *Look, focused bool, left float64) bloom.Child {
	head := s.head(it, lk, false)
	if c := s.closer(it, st, lk, focused); c != nil {
		head = append(head, c)
	}
	rows := []bloom.Child{bloom.Fixed(1, bloom.Row(head...))}
	indent := s.indent(it, st, lk)
	under := func(c bloom.Child) bloom.Child {
		return bloom.Auto(bloom.Row(bloom.Fixed(indent, nil), bloom.Fill(c)))
	}
	if it.t.detail != "" {
		rows = append(rows, under(bloom.Text(lk.Detail.Render(it.t.detail))))
	}
	if len(it.buttons) > 0 {
		bs := make([]bloom.Child, 0, len(it.buttons))
		for _, b := range it.buttons {
			b.Styles(lk.Action)
			bs = append(bs, bloom.Auto(b))
		}
		rows = append(rows, under(bloom.Row(bs...).Gap(2)))
	}
	if st.Countdown && it.bar != nil && it.total > 0 {
		it.bar.Styles(lk.Countdown).Set(left)
		rows = append(rows, bloom.Fixed(1, bloom.Row(bloom.Fixed(indent, nil), bloom.Fill(it.bar))))
	}
	return bloom.Column(rows...)
}

// pill lays out a [Pill] toast on one line: its glyph, title and count, then
// its detail, its buttons and its ×.
func (s *Stack) pill(it *item, st *Styles, lk *Look, focused bool) bloom.Child {
	parts := s.head(it, lk, true)
	if it.t.detail != "" {
		// The detail is cut before anything else, and dropped once less than
		// 8 cells of it would show.
		d := " · " + it.t.detail
		parts = append(parts, bloom.Auto(bloom.Text(lk.Detail.Render(d)).Truncate()).
			Min(min(s.method.StringWidth(d), 8)).Collapsible(1))
	}
	for _, b := range it.buttons {
		b.Styles(lk.Action)
		// It's opaque, because on a pill in reverse video, it stands out only by
		// not being reversed.
		parts = append(parts, bloom.Fixed(1, nil), bloom.Auto(bloom.Box(lipgloss.NewStyle(), b).Opaque()))
	}
	if c := s.closer(it, st, lk, focused); c != nil {
		parts = append(parts, c)
	}
	return bloom.Row(parts...)
}

// drain is an effect that shows a [Pill]'s time running out. It recolors the
// cells at the end of the pill, past the share of time that's left, from the
// pill's fill and text to the drained ones.
type drain struct {
	fillBg, fillFg   color.Color
	drainBg, drainFg color.Color
}

// drainOf returns the drain from a pill drawn in box to drained. It
// returns false if the two fills can't be told apart, and the pill then
// doesn't drain.
func drainOf(box, drained lipgloss.Style) (drain, bool) {
	d := drain{
		fillBg: box.GetBackground(), fillFg: box.GetForeground(),
		drainBg: drained.GetBackground(), drainFg: drained.GetForeground(),
	}
	ok := blend.Apart(d.fillBg, d.drainBg) && !box.GetReverse() && !drained.GetReverse()
	return d, ok
}

// Apply implements [fx.Effect]. t is the share of the pill's time
// that's left.
func (d drain) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	cut := int(math.Round(float64(s.Width()) * t))
	for y := range s.Height() {
		for x := cut; x < s.Width(); x++ {
			c := s.Cell(x, y)
			if c == nil {
				continue
			}
			if blend.Same(c.Style.Bg, d.fillBg) {
				c.Style.Bg = d.drainBg
				if blend.Same(c.Style.Fg, d.fillFg) && style.HasColor(d.drainFg) {
					c.Style.Fg = d.drainFg
				}
			}
		}
	}
}

// Rowwise implements [fx.RowwiseEffect].
func (drain) Rowwise() bool { return true }
