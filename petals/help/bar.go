// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package help

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Bar is a line of hints for the bindings in effect, for a footer, a status
// bar or a dialog's border. A click on a hint runs its binding. Make one
// with [NewBar], and place it in the layout as a [bloom.Child].
//
// The bar reads the bindings from the [bloom.Root] each time it's laid out.
// It therefore follows the focus, every binding's [key.Handler.When], and
// keys rebound in the app's keymap.
//
// A bar is as wide as its hints, up to the width it's given. In a slot sized
// by its content, such as [bloom.Auto] or a box's edge, it takes only the
// width it needs. If the hints don't all fit, those with the lowest
// [key.Binding.Weight] are left out first. Among those, dimmed hints go
// before the others, and later hints before earlier ones.
//
// The bindings of a [key.Binding.Group] are shown as one hint with all their
// keys, such as "↑↓ move". [key.Binding.Secondary] bindings are left to the
// [Overlay]. Hints are listed by [key.Binding.Order], lowest first, and
// hints with the same order are in the order keys reach them.
//
// The bar ends with the binding whose ID is set by [Bar.More], which is
// help's toggle by default. That binding must be in effect, for example from
// an [Overlay], and Annotate must not make it [key.Binding.Secondary] or
// [key.Binding.Hidden]. While hints are left out, it reads "more", and its
// tooltip lists them. Without that binding, [BarStyles.MoreMark] is shown
// instead while hints are left out.
type Bar struct {
	id       bloom.ID
	root     *bloom.Root
	styles   styled.Styles[BarStyles]
	look     Look
	annotate func(*Hint)
	more     string
}

// NewBar returns a bar of the bindings of root, the program's Root, with the
// default styles.
func NewBar(root *bloom.Root) *Bar {
	m := &Bar{
		id:   bloom.NewID("hints"),
		root: root,
		more: DefaultKeyMap().Toggle.ID,
	}
	m.styles = styled.New(func(sc style.Scope) BarStyles { return BarStylesFor(sc, m.look) })
	return m
}

// ID returns the ID of the bar's node.
func (m *Bar) ID() bloom.ID { return m.id }

// SetID replaces the ID that [NewBar] made for the bar's node.
func (m *Bar) SetID(id bloom.ID) *Bar { m.id = id; return m }

// Look sets how the hints are set apart. The default is [Dots].
func (m *Bar) Look(l Look) *Bar { m.look = l; m.styles.Reset(); return m }

// Styles sets how the bar looks, whatever the theme. It replaces the styles
// that [Bar.Look] gives.
func (m *Bar) Styles(s BarStyles) *Bar { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles for the theme and layer the bar is
// drawn on (see [bloom.Context.Theme]). It replaces the styles that
// [Bar.Look] gives. fn runs each time the bar is drawn, so cache styles that
// are slow to make until what they're made from changes.
func (m *Bar) StylesFunc(fn func(sc style.Scope) BarStyles) *Bar {
	m.styles.Func(fn)
	return m
}

func (m *Bar) st() BarStyles { return m.styles.Get() }

// Annotate sets fn to fill in what a binding doesn't say itself, such as
// whether its action can run. fn is called for each hint as it's listed:
//
//	bar.Annotate(func(h *help.Hint) {
//		switch h.ID {
//		case "files.delete":
//			h.Status, h.Why = feedback.Denied, "needs write access"
//		case "files.rename":
//			h.Secondary = m.readOnly // in the overlay only, while read-only
//		}
//	})
//
// fn can also change what a hint shows: its [key.Binding.Help], which is the
// key as shown, its label, and the [key.Binding.Group], Secondary, Order and
// Weight from the keymap. Setting [key.Binding.Hidden] leaves the hint out.
//
// fn is called each time the bar is laid out, so it should be quick. Give an
// [Overlay] the same function, so that the two agree.
func (m *Bar) Annotate(fn func(h *Hint)) *Bar { m.annotate = fn; return m }

// More sets the ID of the binding the bar ends with. The default is help's
// toggle. Use it, for example, for an app's own binding that opens its help.
func (m *Bar) More(id string) *Bar { m.more = id; return m }

// Hints returns the annotated hints of the bindings in effect that the bar
// lists, before any are left out for lack of space. They are sorted by
// [key.Binding.Order], then by the order keys reach them. The binding the
// bar ends with isn't included. Use it, for example, to draw a footer of the
// app's own.
func (m *Bar) Hints() []Hint {
	out, _, _ := m.hints()
	return out
}

// hints returns the hints the bar lists, and more, the binding it ends with.
// ok is whether that binding is in effect.
func (m *Bar) hints() (hints []Hint, more key.Binding, ok bool) {
	st := m.st()
	for _, s := range m.root.Bindings() {
		groups := map[string]int{} // the index in hints of each group's hint
		for _, b := range s.Bindings {
			if !b.Active {
				continue
			}
			h, listed := HintOf(b, s.ID, m.annotate)
			if !listed || h.Secondary {
				continue
			}
			if b.ID == m.more {
				if !ok {
					more, ok = h.Binding, true
				}
				continue
			}
			switch i, in := groups[h.Group]; {
			case h.Group == "":
				hints = append(hints, h)
			case in:
				hints[i].join(h, st.KeyJoin)
			default:
				groups[h.Group] = len(hints)
				g := h
				g.Label, g.Members = h.Group, nil
				g.join(h, st.KeyJoin)
				hints = append(hints, g)
			}
		}
	}
	byOrder(hints)
	return hints, more, ok
}

// byOrder sorts hints by their [key.Binding.Order], lowest first. Hints with
// the same order stay in the order keys reach them.
func byOrder(hints []Hint) {
	slices.SortStableFunc(hints, func(a, b Hint) int { return a.Order - b.Order })
}

// join adds m to g, the hint of its group. g shows the keys of all its
// members, separated by sep, or by nothing if each is an arrow, as in "↑↓".
// It takes the highest weight and the lowest order of its members.
func (g *Hint) join(m Hint, sep string) {
	m.Members = nil
	g.Members = append(g.Members, m)
	g.Weight = max(g.Weight, m.Weight)
	if len(g.Members) > 1 {
		g.Order = min(g.Order, m.Order)
	}
	keys, sep := groupKeys(g.Members, sep)
	g.Help = strings.Join(keys, sep)
}

// groupKeys returns the keys that a group's hint shows for its members, and
// what goes between them. That is sep, or nothing if every key is an arrow,
// as in "↑↓", because arrows are easy to tell apart without one.
func groupKeys(members []Hint, sep string) (keys []string, between string) {
	keys = make([]string, len(members))
	arrows := true
	for i := range members {
		keys[i] = memberKey(members[i].Binding)
		switch keys[i] {
		case "←", "↑", "→", "↓":
		default:
			arrows = false
		}
	}
	if arrows {
		return keys, ""
	}
	return keys, sep
}

// memberKey returns b's key as a group's hint shows it. That is how help
// shows the key alone, but if [key.Binding.Help] names several keys, only
// the first. For example, "↑/k" gives "↑", because the "k" would look like
// another member of the group.
func memberKey(b key.Binding) string {
	if b.Help == "" {
		return b.Glyph()
	}
	if first, rest, ok := strings.Cut(b.Help, "/"); ok && first != "" && rest != "" {
		return first
	}
	return b.Help
}

// run returns a function for a hint's click, which runs the binding with the
// given id.
func (m *Bar) run(id string) func() tea.Cmd {
	return func() tea.Cmd {
		cmd, _ := m.root.Run(id)
		return cmd
	}
}

// barItem is a hint as the bar draws it.
type barItem struct {
	h    Hint
	text string // the key and label, with their styles
	w    int    // the width, including the segment's if it's drawn as one
	// keys splits the text of a group's hint into parts, so that a click on
	// each member's key runs that member. It's empty for other hints.
	keys []itemPart
}

// itemPart is a part of a group's hint. run is the ID of the binding that a
// click on it runs, or "" for none.
type itemPart struct {
	text, run string
}

// Layout implements [bloom.Child].
func (m *Bar) Layout(ctx bloom.Context) bloom.Child {
	st, method := m.styles.In(ctx), ctx.WidthMethod()
	hints, end, ok := m.hints()

	items := make([]barItem, len(hints))
	for i, h := range hints {
		items[i] = st.item(h, method)
	}
	var more barItem
	if ok {
		more = st.item(Hint{Binding: end, Active: true}, method)
	}
	var dropped []Hint
	if width := ctx.Width() - st.Bar.GetHorizontalFrameSize(); st.total(items, more, method) > width {
		more = st.moreItem(end, ok, method)
		items, dropped = st.drop(items, more, width, method)
	}

	parts := make([]bloom.Child, 0, 2*len(items)+1)
	for i, it := range items {
		if i > 0 && st.Sep != "" {
			parts = append(parts, bloom.Text(st.SepStyle.Render(st.Sep)))
		}
		parts = append(parts, st.node(it, m.run(it.h.ID), m.run))
	}
	if more.w > 0 {
		if len(items) > 0 && st.Sep != "" {
			parts = append(parts, bloom.Text(st.SepStyle.Render(st.Sep)))
		}
		var click func() tea.Cmd
		if ok {
			click = m.run(end.ID)
		}
		node := st.node(more, click, m.run)
		if len(dropped) > 0 {
			node = node.Tooltip(moreTip(dropped, end, ok))
		}
		parts = append(parts, node)
	}
	return bloom.Box(st.Bar, bloom.Row(parts...)).ID(m.id)
}

// total returns the width of items with separators between them, followed by
// more, unless more is empty.
func (st *BarStyles) total(items []barItem, more barItem, method ansi.Method) int {
	sep := method.StringWidth(st.Sep)
	w := 0
	for _, it := range items {
		w += it.w + sep
	}
	if more.w == 0 {
		return max(w-sep, 0)
	}
	return w + more.w
}

// drop leaves items out until the others fit in width with more after them.
// The lowest weight goes first. Among equal weights, dimmed hints go first,
// and then the last first. It returns the items kept, in order, and the
// hints left out.
func (st *BarStyles) drop(items []barItem, more barItem, width int, method ansi.Method) (kept []barItem, dropped []Hint) {
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		ha, hb := &items[a].h, &items[b].h
		if ha.Weight != hb.Weight {
			return ha.Weight - hb.Weight
		}
		if da, db := st.Hints.Mark(ha.Status).Dim, st.Hints.Mark(hb.Status).Dim; da != db {
			if da {
				return -1
			}
			return 1
		}
		return b - a
	})
	sep := method.StringWidth(st.Sep)
	total := st.total(items, more, method)
	gone := make([]bool, len(items))
	for _, i := range order {
		if total <= width {
			break
		}
		gone[i] = true
		total -= items[i].w + sep
	}
	kept = make([]barItem, 0, len(items))
	for i, it := range items {
		if gone[i] {
			dropped = append(dropped, it.h)
		} else {
			kept = append(kept, it)
		}
	}
	return kept, dropped
}

// item returns h drawn as a hint of the bar.
func (st *BarStyles) item(h Hint, method ansi.Method) barItem {
	fs := &st.Hints
	mk := fs.Mark(h.Status)
	it := barItem{h: h}
	add := func(text, run string) {
		it.text += text
		if len(h.Members) > 1 && text != "" {
			it.keys = append(it.keys, itemPart{text: text, run: run})
		}
	}
	if mk.Prefix != "" {
		add(mk.PrefixStyle.Render(mk.Prefix), "")
	}
	keyed := false
	if len(h.Members) > 1 {
		keys, sep := groupKeys(h.Members, st.KeyJoin)
		for i, m := range h.Members {
			if i > 0 && sep != "" {
				add(st.SepStyle.Render(sep), "")
			}
			b := m.Binding
			b.Help = keys[i]
			add(fs.Key(b, m.Status), m.ID)
		}
		keyed = true
	} else if k := fs.Key(h.Binding, h.Status); k != "" {
		add(k, "")
		keyed = true
	}
	if keyed && h.Label != "" {
		add(fs.Gap, "")
	}
	label := fs.Label
	if mk.Dim {
		label = fs.LabelDim
	}
	add(label.Render(h.Label), "")
	it.w = method.StringWidth(it.text)
	if st.segmented() {
		it.w += st.Segment.GetHorizontalFrameSize() + 2 + method.StringWidth(st.Arrow)
	}
	return it
}

// moreItem returns the last item of the bar while some hints are left out.
// With ok set, it's the hint of end, the binding the bar ends with.
// Otherwise it's the mark that says hints are missing.
func (st *BarStyles) moreItem(end key.Binding, ok bool, method ansi.Method) barItem {
	if !ok {
		return barItem{text: st.SepStyle.Render(st.MoreMark), w: method.StringWidth(st.MoreMark)}
	}
	end.Label = st.More
	return st.item(Hint{Binding: end, Active: true}, method)
}

// segmented reports whether hints are drawn as segments.
func (st *BarStyles) segmented() bool { return style.HasColor(st.Segment.GetBackground()) }

// node returns it as a node of the bar. If click isn't nil, a click on the
// node runs it. In a group's hint, a click on each key runs that key's
// binding instead. The tooltip says why the hint can't run, or might not.
func (st *BarStyles) node(it barItem, click func() tea.Cmd, run func(id string) func() tea.Cmd) bloom.BoxNode {
	var text bloom.Child = bloom.Text(it.text).NoWrap()
	if len(it.keys) > 0 {
		parts := make([]bloom.Child, len(it.keys))
		for i, p := range it.keys {
			part := bloom.Text(p.text).NoWrap()
			if p.run == "" {
				parts[i] = part
				continue
			}
			parts[i] = clickable(bloom.Box(lipgloss.NewStyle(), part).HoverStyle(st.Hover), run(p.run))
		}
		text, click = bloom.Row(parts...), nil
	}
	if st.segmented() {
		seg := bloom.Box(st.Segment.Padding(0, 1), text)
		if click != nil {
			seg = seg.HoverStyle(st.Hover.Padding(0, 1))
		}
		arrow := lipgloss.NewStyle().Foreground(st.Segment.GetBackground())
		node := bloom.Box(lipgloss.NewStyle(), bloom.Row(seg, bloom.Text(arrow.Render(st.Arrow))))
		return clickable(node.Tooltip(feedback.Tip(it.h.Status, it.h.Why)), click)
	}
	node := bloom.Box(lipgloss.NewStyle(), text).Tooltip(feedback.Tip(it.h.Status, it.h.Why))
	if click != nil {
		// The hover fill is on the box, and the hint's own styles are drawn
		// over it.
		node = node.HoverStyle(st.Hover)
	}
	return clickable(node, click)
}

// clickable returns node with click run when it's clicked, or node unchanged
// if click is nil.
func clickable(node bloom.BoxNode, click func() tea.Cmd) bloom.BoxNode {
	if click == nil {
		return node
	}
	return node.On(on.Click(click))
}

// moreTip returns the tooltip of the bar's last item, which lists the hints
// left out.
func moreTip(dropped []Hint, end key.Binding, ok bool) string {
	var sb strings.Builder
	sb.WriteString("Also ")
	for i, h := range dropped {
		if i > 0 {
			sb.WriteString(", ")
		}
		if k := h.Glyph(); k != "" {
			sb.WriteString(k + " ")
		}
		sb.WriteString(h.Label)
	}
	if ok {
		sb.WriteString(". " + end.Glyph() + " " + end.Label)
	}
	return sb.String()
}
