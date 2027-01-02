// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package help

import (
	"cmp"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Overlay lists every key in effect, over the screen, with a column for
// each scope. A filter finds a binding by its label or its key, and can
// run it. Make one with [NewOverlay], and put it over the app's layout
// with [Overlay.Attach]:
//
//	m.keys = help.NewOverlay(m.ui)
//	...
//	return m.keys.Attach(page) // ? opens it, wherever the focus is
//
// It reads the bindings from the [bloom.Root] once, when it opens, because
// it's modal: the bindings under it don't get keys while it's open. A click
// on a row, or [KeyMap] Run, runs a binding after the overlay has closed, in
// the next frame drawn without it, with [bloom.Root.RunNext].
type Overlay struct {
	id       bloom.ID
	root     *bloom.Root
	styles   styled.Styles[OverlayStyles]
	keys     key.Keys[KeyMap]
	annotate func(*Hint)
	name     func(bloom.KeyScope) string

	open   bool
	snap   []bloom.KeyScope // the bindings in effect when the overlay opened
	filter *input.Text
	offset int // how far the overlay is scrolled
	wheel  int // rows scrolled per step of the wheel, or 0 to use the Root's
}

// NewOverlay returns a closed overlay of the bindings of root, the program's
// Root, with the default styles and keys.
func NewOverlay(root *bloom.Root) *Overlay {
	m := &Overlay{
		id:   bloom.NewID("help"),
		root: root,
		keys: key.NewKeys(DefaultKeyMap()),
	}
	m.styles = styled.New(DefaultOverlayStyles)
	m.filter = input.NewText().SetID(m.id.Sub("filter")).Clearable(true).
		StylesFunc(func(style.Scope) input.Styles { return m.st().Filter }).
		OnChange(func(input.ChangeMsg) tea.Cmd { m.offset = 0; return nil })
	m.syncFilter()
	return m
}

// ID returns the ID of the overlay's layer.
func (m *Overlay) ID() bloom.ID { return m.id }

// SetID replaces the ID that [NewOverlay] made for the overlay's layer. The
// IDs of the overlay's parts are made from it.
func (m *Overlay) SetID(id bloom.ID) *Overlay {
	m.id = id
	m.filter.SetID(id.Sub("filter"))
	return m
}

// Styles sets how the overlay looks, whatever the theme. It replaces
// [DefaultOverlayStyles].
func (m *Overlay) Styles(s OverlayStyles) *Overlay { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles for the theme the overlay is
// drawn with. It replaces [DefaultOverlayStyles]. fn runs each time the
// overlay is drawn, so cache styles that are slow to make until what
// they're made from changes.
func (m *Overlay) StylesFunc(fn func(sc style.Scope) OverlayStyles) *Overlay {
	m.styles.Func(fn)
	return m
}

func (m *Overlay) st() OverlayStyles { return m.styles.On(m.root.Theme().Scope) }

// KeyMap sets the overlay's keys.
func (m *Overlay) KeyMap(km KeyMap) *Overlay {
	m.keys.Set(km)
	m.syncFilter()
	return m
}

// Rebind makes the overlay and its filter take their keys from lk, such as
// the user's keymap, by the IDs of their bindings.
func (m *Overlay) Rebind(lk key.Lookup) *Overlay {
	m.keys.Use(lk)
	m.filter.Rebind(lk)
	m.syncFilter()
	return m
}

// km returns the overlay's keys in effect. It updates the filter's keys
// first if they changed.
func (m *Overlay) km() *KeyMap {
	if m.keys.Sync() {
		m.syncFilter()
	}
	return m.keys.Get()
}

// syncFilter gives the filter the overlay's keys that it must handle. Run
// runs the first match instead of submitting the filter, and Toggle closes
// the overlay while the filter is empty. The filter's editing keys are
// hidden from a [Bar], because users expect them anyway.
func (m *Overlay) syncFilter() {
	km := m.keys.Get()
	fk := input.DefaultTextKeyMap()
	fk.Submit = fk.Submit.WithDisabled(true)
	keep := fk.Clear.ID
	key.Each(&fk, func(b *key.Binding) {
		if b.ID != keep {
			*b = b.WithHidden()
		}
	})
	empty := func() bool { return strings.TrimSpace(m.filter.Value()) == "" }
	m.filter.KeyMap(fk).
		Intercept(key.Do(km.Toggle, m.Close).When(empty)).
		Keys(key.Do(km.Run, m.runFirst).When(func() bool { return !empty() }))
}

// Annotate sets fn to fill in what a binding doesn't say itself, such as
// whether its action can run (see [Bar.Annotate]). fn is called for each
// hint as it's listed. Give a [Bar] the same function, so that the two
// agree. The overlay shows [key.Binding.Secondary] hints too.
func (m *Overlay) Annotate(fn func(h *Hint)) *Overlay { m.annotate = fn; return m }

// WheelStep sets how many rows a step of the mouse wheel scrolls the overlay
// when its keys don't fit. Zero or less, the default, uses the Root's
// [bloom.WithWheelStep], which is 3 unless set.
func (m *Overlay) WheelStep(rows int) *Overlay { m.wheel = max(rows, 0); return m }

// ScopeName sets fn to name each scope, which is shown above the scope's
// keys. fn is given the scope without the overlay's own bindings. If fn
// isn't set or returns "", the name is the ID of the scope's first binding
// up to the first dot, such as "Files" for "files.up".
func (m *Overlay) ScopeName(fn func(s bloom.KeyScope) string) *Overlay { m.name = fn; return m }

// scopeName returns the name the overlay shows for s.
func (m *Overlay) scopeName(s bloom.KeyScope) string {
	if m.name != nil {
		if name := m.name(s); name != "" {
			return name
		}
	}
	return scopeName(s)
}

// group is a scope's hints, as the overlay lists them.
type group struct {
	name  string
	hints []Hint
}

// groups returns the hints of scopes, grouped by scope. The overlay's own
// keys, such as its toggle on the node that Attach wraps, don't get a scope
// of their own. They join the scope listed before theirs, or the next one if
// there is none before, so they read as the app's own help.
func (m *Overlay) groups(scopes []bloom.KeyScope) []group {
	own := map[string]bool{}
	for _, b := range key.All(m.km()) {
		own[b.ID] = true
	}
	var out []group
	var carry []Hint // own keys that have no scope before them yet
	for _, s := range scopes {
		var hs, mine []Hint
		rest := make([]bloom.KeyBinding, 0, len(s.Bindings))
		for _, b := range s.Bindings {
			h, ok := HintOf(b, s.ID, m.annotate)
			switch {
			case !ok:
			case own[b.ID]:
				mine = append(mine, h)
			default:
				hs = append(hs, h)
				rest = append(rest, b)
			}
		}
		if n := len(out); n > 0 {
			out[n-1].hints = append(out[n-1].hints, mine...)
		} else {
			carry = append(carry, mine...)
		}
		if len(hs) > 0 {
			s.Bindings = rest
			out = append(out, group{name: m.scopeName(s), hints: append(hs, carry...)})
			carry = nil
		}
	}
	if len(carry) > 0 {
		out = append(out, group{name: m.scopeName(bloom.KeyScope{Bindings: []bloom.KeyBinding{carry[0].KeyBinding}}), hints: carry})
	}
	for i := range out {
		byOrder(out[i].hints)
	}
	return out
}

// IsOpen reports whether the overlay is open.
func (m *Overlay) IsOpen() bool { return m.open }

// Open opens the overlay with the filter empty. It lists the bindings in
// effect in the frame on screen when it opens. Open does nothing if the
// overlay is already open.
func (m *Overlay) Open() tea.Cmd {
	if m.open {
		return nil
	}
	m.open, m.offset = true, 0
	m.snap = m.root.Bindings()
	m.filter.SetValue("").Placeholder(m.st().Placeholder)
	return m.filter.Focus()
}

// Close closes the overlay.
func (m *Overlay) Close() tea.Cmd {
	m.open, m.snap = false, nil
	return nil
}

// Toggle opens the overlay, or closes it if it's open.
func (m *Overlay) Toggle() tea.Cmd {
	if m.open {
		return m.Close()
	}
	return m.Open()
}

// Handlers returns the handler for [KeyMap] Toggle, which opens the overlay.
// Use it when [Overlay.Attach] doesn't fit, on a node of the app's own. Put
// it on the app's outermost node, so that it works wherever the focus is.
func (m *Overlay) Handlers() []key.Handler {
	return []key.Handler{key.Do(m.km().Toggle, m.Toggle)}
}

// Attach returns page with the overlay over it while the overlay is open,
// and with [KeyMap] Toggle bound to open it from anywhere in page. Wrap
// the app's whole layout, including its own layers, so the overlay goes
// over them:
//
//	return m.keys.Attach(bloom.Overlay(page, dialogs...))
func (m *Overlay) Attach(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(bloom.Context) bloom.Child {
		var layers []bloom.LayerNode
		if m.open {
			layers = append(layers, m.Layer())
		}
		return bloom.Overlay(page, layers...).Keys(m.Handlers()...)
	})
}

// Update adds text that the terminal pastes to the overlay's filter, while
// the overlay is open. f is the frame on screen. It reports whether it used
// msg. Pass it every message if pasting should work. Nothing else needs it.
func (m *Overlay) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if m.open {
		return m.filter.Update(msg, f)
	}
	return nil, false
}

// runLater closes the overlay, and runs the binding with the given id from
// the next frame, which is drawn without the overlay.
func (m *Overlay) runLater(id string) tea.Cmd {
	m.Close()
	return m.root.RunNext(id)
}

// runFirst runs the hint that matches the filter's text (see first).
func (m *Overlay) runFirst() tea.Cmd {
	if !m.open {
		return on.Pass
	}
	if id := m.first(m.groups(m.snap), strings.TrimSpace(m.filter.Value())); id != "" {
		return m.runLater(id)
	}
	return nil
}

// first returns the ID of the hint that [KeyMap] Run runs for the query q.
// That is the first hint whose key is q, or else the first whose label
// matches q. Only hints that work now count. It returns "" if there is none,
// or if q is empty.
func (m *Overlay) first(groups []group, q string) string {
	if q == "" {
		return ""
	}
	var byLabel string
	for _, g := range groups {
		for _, h := range g.hints {
			if !h.Active {
				continue
			}
			if keyIs(h, q) {
				return h.ID
			}
			if _, _, ok := match.Contains(q)(h.Label, nil); ok && byLabel == "" {
				byLabel = h.ID
			}
		}
	}
	return byLabel
}

// keyIs reports whether q is one of h's keys, either as written in the
// keymap or as help shows it.
func keyIs(h Hint, q string) bool {
	for _, k := range h.Keys {
		if k == q || key.Format(k) == q {
			return true
		}
	}
	return h.Help != "" && h.Help == q
}

// matches reports whether h matches the query q by its label or by one of
// its keys. For a match in the label, it appends the byte offsets of the
// matched letters to pos.
func matches(h Hint, q string, pos []int) ([]int, bool) {
	if q == "" {
		return pos, true
	}
	if _, out, ok := match.Contains(q)(h.Label, pos); ok {
		return out, true
	}
	return pos, keyIs(h, q)
}

// Layer returns the overlay's layer, for an app that places the layer itself
// because [Overlay.Attach] doesn't fit. Use it only while the overlay is
// open, and bind the toggle with [Overlay.Handlers].
//
// A click on a row runs it, and [KeyMap] Run runs the first match. The
// layer is modal: it stops keys and clicks from reaching what's under it,
// except for [key.Binding.Priority] bindings. A click outside it closes
// the overlay.
//
//	var layers []bloom.LayerNode
//	if m.keys.IsOpen() {
//		layers = append(layers, m.keys.Layer())
//	}
//	return bloom.Overlay(page, layers...).Keys(m.keys.Handlers()...)
func (m *Overlay) Layer() bloom.LayerNode {
	st := m.st()
	km := m.km()
	// The toggle closes the layer too, if it's a key that the filter doesn't
	// type, such as f1. The filter types "?".
	l := bloom.Layer(bloom.LayoutFunc(m.overlay)).ID(m.id).Modal().Margin(2).
		On(on.ClickOutside(m.Close)).
		Keys(key.Do(km.Close, m.Close), key.Do(km.Toggle, m.Close))
	if len(st.Backdrop) > 0 {
		l = l.Backdrop(st.Backdrop...)
	}
	if st.Open.Enabled() {
		l = l.Enter(st.Open.Options(), fx.Fade{})
	}
	if st.Close.Enabled() {
		l = l.Exit(st.Close.Options(), fx.Fade{})
	}
	return l
}

// overlayCol is one scope's column in the overlay.
type overlayCol struct {
	node bloom.Child
	w, h int
}

// colGap is the number of cells between the overlay's columns.
const colGap = 3

// overlay lays out the overlay's box in the space ctx gives it.
func (m *Overlay) overlay(ctx bloom.Context) bloom.Child {
	all := m.st()
	st := &all
	km := m.km()
	q := strings.TrimSpace(m.filter.Value())

	box := st.Box
	inner := max(ctx.Width()-box.GetHorizontalFrameSize(), 1)

	groups := m.groups(m.snap)
	target := m.first(groups, q)
	columns := func(q string) []overlayCol {
		var cols []overlayCol
		for _, g := range groups {
			if c, ok := m.column(st, g, q, target, inner, ctx.WidthMethod()); ok {
				cols = append(cols, c)
			}
		}
		return cols
	}
	cols := columns(q)
	bands, w, total := pack(cols, inner)
	if len(cols) == 0 {
		bands = append(bands, bloom.Fixed(1, bloom.Text("No keys match").Style(st.Empty)))
		w, total = len("No keys match"), 1
	}
	// Keep the box as large as when every key is listed, so that it doesn't
	// change size as the filter narrows the keys.
	if q != "" {
		_, aw, atotal := pack(columns(""), inner)
		w, total = max(w, aw), max(total, atotal)
	}
	w = min(w, inner)

	view := min(total, max(ctx.Height()-box.GetVerticalFrameSize(), 1))
	maxOff := max(total-view, 0)
	off := min(m.offset, maxOff)
	scroll := func(by int) func() tea.Cmd {
		return func() tea.Cmd {
			m.offset = max(min(off+by, maxOff), 0)
			return nil
		}
	}
	page := max(view-1, 1)
	step := cmp.Or(m.wheel, ctx.WheelStep())

	edge := lipgloss.NewStyle()
	if bg := box.GetBorderTopBackground(); style.HasColor(bg) {
		edge = edge.Background(bg)
	}
	title := bloom.Text(" " + st.Title + " ").Style(st.TitleStyle.Inherit(edge)).NoWrap()
	filter := bloom.Row(bloom.Text(" ").Style(edge), bloom.Fixed(min(24, max(w/2, 8)), m.filter), bloom.Text(" ").Style(edge))
	scrollID := m.id.Sub("scroll")

	content := bloom.Column(bloom.Fixed(view, bloom.Row(bloom.Fixed(w, bloom.Scroll(bloom.Column(bands...), off).ID(scrollID)))))
	return bloom.Box(box, content).
		Edge(bloom.Top, bloom.Start, title).
		Edge(bloom.Top, bloom.End, filter).
		Edge(bloom.Right, bloom.Stretch, bloom.ScrollbarOf(scrollID).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover).OnScroll(func(o int) tea.Cmd {
			m.offset = max(min(o, maxOff), 0)
			return nil
		})).
		On(on.Scroll(func(_, dy int) tea.Cmd { return scroll(dy * step)() })).
		Keys(
			// Hide the scrolling keys from a bar, because users expect
			// them anyway.
			key.Do(km.Up.WithHidden(), scroll(-1)),
			key.Do(km.Down.WithHidden(), scroll(1)),
			key.Do(km.PageUp.WithHidden(), scroll(-page)),
			key.Do(km.PageDown.WithHidden(), scroll(page)),
		)
}

// pack places cols side by side in bands. A new band starts below when the
// next column doesn't fit in width. It returns the bands, and their total
// width and height.
func pack(cols []overlayCol, width int) (bands []bloom.Child, w, total int) {
	for i := 0; i < len(cols); {
		j, bw, h := i, 0, 0
		for j < len(cols) && (j == i || bw+colGap+cols[j].w <= width) {
			if j > i {
				bw += colGap
			}
			bw += cols[j].w
			h = max(h, cols[j].h)
			j++
		}
		row := make([]bloom.Child, 0, j-i)
		for _, c := range cols[i:j] {
			row = append(row, bloom.Fixed(min(c.w, width), c.node))
		}
		if len(bands) > 0 {
			bands = append(bands, bloom.Fixed(1, nil))
			total++
		}
		bands = append(bands, bloom.Fixed(h, bloom.Row(row...).Gap(colGap)))
		total += h
		w = max(w, min(bw, width))
		i = j
	}
	return bands, w, total
}

// column returns the overlay's column for g, at most width cells wide, with
// only the hints that match q. The hint with ID target is marked as the one
// [KeyMap] Run runs. It reports whether any hint matched.
func (m *Overlay) column(st *OverlayStyles, g group, q, target string, width int, method ansi.Method) (overlayCol, bool) {
	fs := &st.Hints
	type row struct {
		h        Hint
		key      string
		pos      []int
		keyW, lw int
	}
	rows := make([]row, 0, len(g.hints))
	keyW, labelW := 0, method.StringWidth(g.name)
	for _, h := range g.hints {
		pos, ok := matches(h, q, nil)
		if !ok {
			continue
		}
		r := row{h: h, pos: pos}
		mk := fs.Mark(h.Status)
		if mk.Prefix != "" {
			r.key = mk.PrefixStyle.Render(mk.Prefix)
		}
		r.key += fs.Key(h.Binding, h.Status)
		r.keyW, r.lw = method.StringWidth(r.key), method.StringWidth(h.Label)
		keyW, labelW = max(keyW, r.keyW), max(labelW, r.lw)
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return overlayCol{}, false
	}

	const gap = 2
	w := min(max(keyW+gap+labelW, method.StringWidth(g.name)), width)
	nodes := make([]bloom.Child, 0, len(rows)+1)
	nodes = append(nodes, bloom.Fixed(1, bloom.Text(g.name).Style(st.Header).Truncate()))
	for _, r := range rows {
		label := fs.Label
		if fs.Mark(r.h.Status).Dim {
			label = fs.LabelDim
		}
		text := match.Highlight(r.h.Label, r.pos, label, label.Inherit(st.Match))
		line := bloom.Row(
			bloom.Fixed(keyW+gap, bloom.Text(r.key).NoWrap()),
			bloom.Fill(bloom.Text(text).Truncate()),
		)
		box := lipgloss.NewStyle()
		if r.h.ID == target {
			box = st.Target
		}
		node := bloom.Box(box, line).Tooltip(feedback.Tip(r.h.Status, r.h.Why))
		if r.h.Active {
			node = node.HoverStyle(st.Hover).On(on.Click(func() tea.Cmd { return m.runLater(r.h.ID) }))
		}
		nodes = append(nodes, bloom.Fixed(1, node))
	}
	return overlayCol{node: bloom.Column(nodes...), w: w, h: len(nodes)}, true
}
