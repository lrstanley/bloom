// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package help

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// DefaultDelay is how long a sequence waits for its next key before a
// [WhichKey] shows the keys that can come next.
const DefaultDelay = 300 * time.Millisecond

// WhichKey is a popup of the keys that can come next in a key sequence, such
// as "g" and "f" after a leader key "space". With it, users can find
// sequences and modal keymaps without reading the docs. Make one with
// [NewWhichKey], and put it over the app's layout with [WhichKey.Attach]:
//
//	m.which = help.NewWhichKey(m.ui)
//	...
//	return m.which.Attach(page)
//
// It opens when a sequence has waited [WhichKey.Delay] for its next key, or
// at once on ? (see [bloom.SequenceKeyMap]). Once it shows, the sequence
// waits for its next key with no timeout.
//
// It lists the keys that can come next from [bloom.Root.Bindings], which are
// the bindings that keys reach in the frame on screen, so it always matches
// what the keys do. If more keys can follow a key, that key is shown as a
// group, such as "+git", and pressing it opens the group. Backspace goes
// back a level, and esc closes the which-key.
//
// The title is the keys pressed so far, and a click on one of them goes back
// to it. A click on an entry presses its key.
//
// The which-key has no keys of its own. The keys that work while a sequence
// waits are the [bloom.Root]'s (see [bloom.SequenceKeyMap]), and it reads
// them from there.
type WhichKey struct {
	id       bloom.ID
	root     *bloom.Root
	styles   styled.Styles[WhichKeyStyles]
	shape    Shape
	annotate func(*Hint)
	icon     func(Entry) string
	near     func() bloom.ID
	groups   map[string]string
}

// NewWhichKey returns a which-key for the sequences of root, the program's
// Root, with the default styles. It turns on root's key hints after
// [DefaultDelay] (see [bloom.Root.SetKeyHints]).
func NewWhichKey(root *bloom.Root) *WhichKey {
	root.SetKeyHints(DefaultDelay)
	m := &WhichKey{id: bloom.NewID("whichkey"), root: root}
	m.styles = styled.New(func(sc style.Scope) WhichKeyStyles { return WhichKeyStylesFor(sc, m.shape) })
	return m
}

// ID returns the ID of the which-key's layer.
func (m *WhichKey) ID() bloom.ID { return m.id }

// SetID replaces the ID that [NewWhichKey] made for the which-key's layer.
// The IDs of the which-key's parts are made from it.
func (m *WhichKey) SetID(id bloom.ID) *WhichKey { m.id = id; return m }

// Shape sets where the which-key goes and how it lays out its keys. The
// default is [Sheet].
func (m *WhichKey) Shape(s Shape) *WhichKey { m.shape = s; m.styles.Reset(); return m }

// Styles sets how the which-key looks, whatever the theme. It replaces the
// styles that [WhichKey.Shape] gives.
func (m *WhichKey) Styles(s WhichKeyStyles) *WhichKey { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles for the theme the which-key is
// drawn with. It replaces the styles that [WhichKey.Shape] gives. fn runs
// each time the which-key is drawn, so cache styles that are slow to make
// until what they're made from changes.
func (m *WhichKey) StylesFunc(fn func(sc style.Scope) WhichKeyStyles) *WhichKey {
	m.styles.Func(fn)
	return m
}

func (m *WhichKey) st() WhichKeyStyles { return m.styles.On(m.root.Theme().Scope) }

// Delay sets how long a sequence waits for its next key before the which-key
// opens. Once it's open, the sequence waits past the root's timeout (see
// [bloom.WithKeyTimeout]). Zero opens the which-key at once, as helix does.
// A negative d turns it off, and leaves ? to the bindings.
func (m *WhichKey) Delay(d time.Duration) *WhichKey {
	m.root.SetKeyHints(d)
	return m
}

// Group names the group of keys that can follow prefix. For example, "space
// g" could be named "git". prefix is a key sequence as [key.Valid] takes it.
//
// A group without a name gets one from its bindings:
//
//   - the part of their IDs before the first dot, if they share it, such as
//     "git" for "git.status" and "git.push"
//   - the label of its binding, if it has only one
//   - otherwise, the number of keys it has
//
// A name belongs to the prefix it's given for. If a keymap moves the group
// to other keys, the group gets its default name.
func (m *WhichKey) Group(prefix, name string) *WhichKey {
	if m.groups == nil {
		m.groups = map[string]string{}
	}
	m.groups[strings.Join(strings.Fields(prefix), " ")] = name
	return m
}

// Icon sets fn to give each entry an icon, drawn in a cell before its key,
// such as a Nerd Font glyph for each group. Use such glyphs only if the app
// knows that the font has them. If fn returns "", the entry has no icon, or
// for a group, [WhichKeyStyles.GroupIcon].
func (m *WhichKey) Icon(fn func(e Entry) string) *WhichKey { m.icon = fn; return m }

// Near sets fn to return the ID of the node that a [Popup] is placed by,
// such as the focused node, to put the popup close to the cursor. If fn
// isn't set, or the node isn't on screen, the popup goes in the bottom
// right corner.
func (m *WhichKey) Near(fn func() bloom.ID) *WhichKey { m.near = fn; return m }

// Annotate sets fn to fill in what a binding doesn't say itself, such as
// whether its action can run (see [Bar.Annotate]). fn is called for each
// hint as it's listed. Give the [Bar] and the [Overlay] the same function.
func (m *WhichKey) Annotate(fn func(h *Hint)) *WhichKey { m.annotate = fn; return m }

// IsOpen reports whether the which-key is shown. It is while a
// sequence waits for its next key and the root shows its hints
// (see [bloom.Root.Hinting]).
func (m *WhichKey) IsOpen() bool { return m.root.Hinting() }

// Attach returns page with the which-key over it while the which-key is
// open. Wrap the app's whole layout, including its own layers, so the
// which-key goes over them:
//
//	return m.which.Attach(bloom.Overlay(page, dialogs...))
func (m *WhichKey) Attach(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(bloom.Context) bloom.Child {
		var layers []bloom.LayerNode
		if m.IsOpen() {
			layers = append(layers, m.Layer())
		}
		return bloom.Overlay(page, layers...)
	})
}

// Layer returns the which-key's layer, for an app that places the layer
// itself because [WhichKey.Attach] doesn't fit. Use it only while the
// which-key is open:
//
//	if m.which.IsOpen() {
//		layers = append(layers, m.which.Layer())
//	}
//
// The layer isn't modal, because keys must go on to the root, whose sequence
// it shows. A click outside it ends the sequence.
func (m *WhichKey) Layer() bloom.LayerNode {
	st := m.st()
	l := bloom.Layer(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return m.layout(ctx, &st) })).ID(m.id)
	near := m.nearID()
	switch {
	case st.Shape == Sheet:
		// Fill the overlay's width. A larger size is clamped to it.
		l = l.Anchor(bloom.Start, bloom.End).Size(1<<15, 0)
	case st.Shape == Popup && near != "":
		l = l.AnchorTo(near, bloom.Bottom).Margin(1)
	default:
		l = l.Anchor(bloom.End, bloom.End).Margin(1)
	}
	if st.Open.Enabled() {
		l = l.Enter(st.Open.Options(), fx.Fade{})
	}
	if st.Close.Enabled() {
		l = l.Exit(st.Close.Options(), fx.Fade{})
	}
	return l
}

// nearID returns the ID of the node a popup is placed by, or "" if there is
// none or it isn't on screen.
func (m *WhichKey) nearID() bloom.ID {
	if m.near == nil {
		return ""
	}
	id := m.near()
	if f := m.root.Frame(); id.IsZero() || f == nil {
		return ""
	} else if _, ok := f.Rect(id); !ok {
		return ""
	}
	return id
}

// Entry is a key that can come next in a sequence, as a [WhichKey] lists it.
// The key runs a binding, or is a group that more keys can follow, or both.
type Entry struct {
	// Key is the next key, as [key.Valid] takes it, such as "g".
	Key string
	// Hint is the binding that Key completes. Its ID is "" for a group whose
	// key runs nothing by itself.
	Hint Hint
	// Group is the name of the group of keys that can follow Key, such as
	// "git", and Size is how many bindings they press. Both are zero if no
	// more keys can follow.
	Group string
	Size  int

	order int
}

// IsGroup reports whether more keys can follow e's key.
func (e Entry) IsGroup() bool { return e.Size > 0 }

// Entries returns the keys that can come next after pending, in the order
// the which-key lists them. Use it to draw them in an app's own way. pending
// is a key sequence as [key.Valid] takes it, such as "space", and scopes are
// the bindings from [bloom.Root.Bindings].
//
// If pending is itself a binding, self is its hint. That binding runs when
// the wait for the next key ends.
func (m *WhichKey) Entries(scopes []bloom.KeyScope, pending string) (entries []Entry, self *Hint) {
	return m.entries(m.st().GroupsFirst, scopes, pending)
}

// entries does the work of [WhichKey.Entries]. first puts groups before
// other entries.
func (m *WhichKey) entries(first bool, scopes []bloom.KeyScope, pending string) (entries []Entry, self *Hint) {
	prefix := strings.Fields(pending)
	if len(prefix) == 0 {
		return nil, nil
	}
	entries, self, members := m.collect(scopes, prefix)
	for i := range entries {
		e := &entries[i]
		if e.IsGroup() {
			e.Group = m.groupName(strings.Join(append(slices.Clone(prefix), e.Key), " "), members[e.Key])
		}
	}
	slices.SortStableFunc(entries, func(a, b Entry) int {
		if first && a.IsGroup() != b.IsGroup() {
			if a.IsGroup() {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.order, b.order), compareKeys(a.Key, b.Key))
	})
	return entries, self
}

// collect returns the entries of the keys that can follow prefix in the
// bindings of scopes, without names and unsorted. self is the hint of the
// binding on prefix itself, if there is one. members holds the bindings of
// each group, by the group's key.
func (m *WhichKey) collect(scopes []bloom.KeyScope, prefix []string) (entries []Entry, self *Hint, members map[string][]Hint) {
	n := len(prefix)
	at := map[string]int{} // the index in entries of each next key
	members = map[string][]Hint{}
	add := func(h Hint, strokes []string) {
		next := strokes[n]
		i, ok := at[next]
		if !ok {
			i = len(entries)
			at[next] = i
			entries = append(entries, Entry{Key: next, order: h.Order})
		}
		e := &entries[i]
		switch {
		case len(strokes) > n+1:
			if !slices.ContainsFunc(members[next], func(o Hint) bool { return o.ID == h.ID }) {
				members[next] = append(members[next], h)
				e.Size++
			}
			e.order = min(e.order, h.Order)
		case e.Hint.ID == "":
			// The first binding that keys reach takes the key.
			e.Hint = h
		}
	}
	for _, s := range scopes {
		for _, b := range s.Bindings {
			for _, k := range b.Keys {
				strokes := strings.Fields(k)
				if len(strokes) < n || !slices.Equal(strokes[:n], prefix) {
					continue
				}
				h, ok := HintOf(b, s.ID, m.annotate)
				switch {
				case !ok:
				case len(strokes) > n:
					add(h, strokes)
				case self == nil && h.Active:
					self = &h
				}
			}
		}
	}
	return entries, self, members
}

// groupName returns the name of the group of keys that can follow prefix.
// members are the group's bindings.
func (m *WhichKey) groupName(prefix string, members []Hint) string {
	if name, ok := m.groups[prefix]; ok {
		return name
	}
	if len(members) == 1 {
		return members[0].Label
	}
	common := ""
	for i, h := range members {
		p, _, ok := strings.Cut(h.ID, ".")
		if !ok || (i > 0 && p != common) {
			common = ""
			break
		}
		common = p
	}
	if common != "" {
		return common
	}
	return strconv.Itoa(len(members)) + " keys"
}

// compareKeys orders keys as the which-key lists them. Single characters
// come before named keys, such as "enter". Within each kind, keys are in
// alphabetical order, with a lowercase letter before its uppercase.
func compareKeys(a, b string) int {
	ca, cb := utf8.RuneCountInString(a) == 1, utf8.RuneCountInString(b) == 1
	if ca != cb {
		if ca {
			return -1
		}
		return 1
	}
	if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return -strings.Compare(a, b)
}

// cell is an entry as the which-key draws it, with the widths of its parts.
type cell struct {
	e                   Entry
	icon, key, label    string
	iconW, keyW, labelW int
	more                int // set only for the note about keys that don't fit: how many there are
}

// maxLabel is the most cells that an entry's label takes. A longer label
// is cut.
const maxLabel = 32

// layout lays out the which-key's box in the space ctx gives it.
func (m *WhichKey) layout(ctx bloom.Context, st *WhichKeyStyles) bloom.Child {
	pending, method := m.root.Pending(), ctx.WidthMethod()
	strokes := strings.Fields(pending)
	entries, self := m.entries(st.GroupsFirst, m.root.Bindings(), pending)

	cells := make([]cell, len(entries))
	icons := false
	for i, e := range entries {
		cells[i] = m.cell(st, e, method)
		icons = icons || cells[i].icon != ""
	}

	box := st.Box
	innerW := max(ctx.Width()-box.GetHorizontalFrameSize(), 1)
	innerH := max(ctx.Height()-box.GetVerticalFrameSize(), 1)
	grid, gridW := arrange(st, cells, icons, innerW, innerH, func(e Entry) tea.Cmd { return m.press(pending, e) }, method)

	edge := lipgloss.NewStyle()
	if bg := box.GetBorderTopBackground(); style.HasColor(bg) {
		edge = edge.Background(bg)
	}
	crumbs, crumbW := m.crumbs(st, strokes, edge, method)
	// Make the box wide enough for its edges. If the box has no bottom
	// border, the crumbs and the footer are both on the top edge, a
	// cell apart.
	bottom := box.GetBorderBottom()
	room := innerW
	if !bottom {
		room = innerW - crumbW - 1
	}
	footer, footerW := m.footer(st, strokes, self, edge, room, method)
	need := max(crumbW, footerW)
	if !bottom && footerW > 0 {
		need = crumbW + 1 + footerW
	}
	node := bloom.Box(box, bloom.Row(bloom.Fixed(min(max(gridW, need), innerW), grid))).
		Edge(bloom.Top, bloom.Start, crumbs).
		On(on.ClickOutside(func() tea.Cmd { return m.root.SetPending("") }))
	if bottom {
		node = node.Edge(bloom.Bottom, bloom.End, footer)
	} else {
		node = node.Edge(bloom.Top, bloom.End, footer)
	}
	return node
}

// cell returns e as the which-key draws it.
func (m *WhichKey) cell(st *WhichKeyStyles, e Entry, method ansi.Method) cell {
	fs := &st.Hints
	c := cell{e: e}
	if m.icon != nil {
		c.icon = m.icon(e)
	}
	if c.icon == "" && e.IsGroup() {
		c.icon = st.GroupIcon
	}
	status := e.Hint.Status
	if e.IsGroup() {
		status = feedback.Allowed
	}
	if mk := fs.Mark(status); mk.Prefix != "" {
		c.key = mk.PrefixStyle.Render(mk.Prefix)
	}
	b := key.Binding{Keys: []string{e.Key}}
	c.key += fs.Key(b, status)
	if e.IsGroup() {
		c.label = st.GroupMark + e.Group
	} else {
		c.label = e.Hint.Label
	}
	c.iconW, c.keyW = method.StringWidth(c.icon), method.StringWidth(c.key)
	c.labelW = min(method.StringWidth(c.label), maxLabel)
	return c
}

// columnRows is how many rows a column of [Columns] has at most. It has more
// only when there isn't room for enough columns.
const columnRows = 8

// arrange lays cells out in columns, top to bottom and then left to right,
// in at most w by h cells. icons adds a cell for an icon before each key. If
// some cells don't fit, a note at the end says how many. A click on an entry
// calls press with it. arrange returns the node and its width.
func arrange(st *WhichKeyStyles, cells []cell, icons bool, w, h int, press func(Entry) tea.Cmd, method ansi.Method) (node bloom.Child, width int) {
	if len(cells) == 0 {
		const none = "no keys go on from here"
		return bloom.Text(none).Style(st.More).NoWrap(), len(none)
	}
	arrowW := method.StringWidth(st.Arrow)
	iconGap := 0
	if icons {
		iconGap = 1
	}
	cellW := func(c *cell) int { return c.iconW + iconGap + c.keyW + arrowW + c.labelW }
	widest := 0
	for i := range cells {
		widest = max(widest, cellW(&cells[i]))
	}
	n := len(cells)
	fit := max(1, (w+st.Gap)/(min(widest, w)+st.Gap)) // the number of columns that fit
	var rows int
	switch st.Shape {
	case Sheet:
		rows = (n + fit - 1) / fit
	case Popup:
		rows = n
	case Columns:
		rows = min(n, columnRows)
	}
	rows = min(max(rows, (n+fit-1)/fit), h)
	if room := rows * fit; n > room {
		more := n - room + 1
		cells = append(cells[:room-1:room-1], cell{more: more})
	}
	cols := (len(cells) + rows - 1) / rows

	columns := make([]bloom.Child, 0, cols)
	total := 0
	for c := range cols {
		col := cells[c*rows : min((c+1)*rows, len(cells))]
		iconW, keyW, labelW := 0, 0, 0
		for i := range col {
			iconW, keyW, labelW = max(iconW, col[i].iconW), max(keyW, col[i].keyW), max(labelW, col[i].labelW)
		}
		colW := iconW + iconGap + keyW + arrowW + labelW
		if icons && iconW == 0 {
			colW -= iconGap
		}
		colW = min(colW, max(w-total, 1))
		rowsOf := make([]bloom.Child, 0, len(col))
		for i := range col {
			rowsOf = append(rowsOf, bloom.Fixed(1, entryRow(st, &col[i], iconW, iconGap, keyW, press)))
		}
		if c > 0 {
			total += st.Gap
		}
		total += colW
		columns = append(columns, bloom.Fixed(colW, bloom.Column(rowsOf...)))
		if total >= w {
			break
		}
	}
	return bloom.Fixed(rows, bloom.Row(columns...).Gap(st.Gap)), min(total, w)
}

// entryRow draws c as a row whose parts have the given widths. A click on it
// calls press with its entry.
func entryRow(st *WhichKeyStyles, c *cell, iconW, iconGap, keyW int, press func(Entry) tea.Cmd) bloom.Child {
	if c.more > 0 {
		return bloom.Text("+" + strconv.Itoa(c.more) + " more").Style(st.More).NoWrap()
	}
	var parts []bloom.Child
	if iconW > 0 {
		parts = append(parts, bloom.Fixed(iconW+iconGap, bloom.Text(st.IconStyle.Render(c.icon)).NoWrap()))
	}
	label := st.Hints.Label
	switch {
	case c.e.IsGroup():
		label = st.Group
	case st.Hints.Mark(c.e.Hint.Status).Dim:
		label = st.Hints.LabelDim
	}
	parts = append(parts,
		bloom.Fixed(keyW, bloom.Text(c.key).NoWrap()),
		bloom.Auto(bloom.Text(st.ArrowStyle.Render(st.Arrow)).NoWrap()),
		bloom.Fill(bloom.Text(label.Render(c.label)).Truncate()),
	)
	node := bloom.Box(lipgloss.NewStyle(), bloom.Row(parts...)).Tooltip(feedback.Tip(c.e.Hint.Status, c.e.Hint.Why))
	if c.e.IsGroup() || c.e.Hint.Active && c.e.Hint.ID != "" {
		e := c.e
		node = node.HoverStyle(st.Hover).On(on.Click(func() tea.Cmd { return press(e) }))
	}
	return node
}

// press does for a click what pressing e's key after pending does. A group
// opens. A binding runs, and ends the sequence.
func (m *WhichKey) press(pending string, e Entry) tea.Cmd {
	if e.IsGroup() {
		return m.root.SetPending(pending + " " + e.Key)
	}
	return m.run(e.Hint.ID)
}

// run ends the sequence, and runs the binding with id.
func (m *WhichKey) run(id string) tea.Cmd {
	m.root.SetPending("")
	cmd, _ := m.root.Run(id)
	return cmd
}

// crumbs returns the which-key's title, and its width. The title is the keys
// pressed so far, and a click on a key goes back to it. edge is the style of
// the border it's drawn on.
func (m *WhichKey) crumbs(st *WhichKeyStyles, strokes []string, edge lipgloss.Style, method ansi.Method) (node bloom.Child, width int) {
	pad := bloom.Text(" ").Style(edge)
	parts := []bloom.Child{pad}
	w := 2
	for i, k := range strokes {
		if i > 0 {
			parts = append(parts, bloom.Text(st.CrumbSep).Style(st.CrumbSepStyle.Inherit(edge)).NoWrap())
			w += method.StringWidth(st.CrumbSep)
		}
		back := strings.Join(strokes[:i+1], " ")
		k = key.Format(k)
		w += method.StringWidth(k)
		crumb := bloom.Text(k).Style(st.Crumb.Inherit(edge)).NoWrap()
		if i < len(strokes)-1 {
			crumb = crumb.HoverStyle(st.Crumb.Inherit(st.Hover)).On(on.Click(func() tea.Cmd { return m.root.SetPending(back) }))
		}
		parts = append(parts, crumb)
	}
	return bloom.Row(append(parts, pad)...), w
}

// footer returns the hints of what works while the sequence waits, and their
// width. A click on a hint does what it says. The hints are self, the
// binding on the keys pressed so far, which runs when the wait ends, then
// back, to the level before, and cancel.
//
// If they don't all fit in room cells, cancel is left out first, because
// users expect esc anyway, and then back.
func (m *WhichKey) footer(st *WhichKeyStyles, strokes []string, self *Hint, edge lipgloss.Style, room int, method ansi.Method) (node bloom.Child, width int) {
	fs := &st.Hints
	sk := m.root.SequenceKeys()
	type item struct {
		text string
		fn   func() tea.Cmd
	}
	var items []item // in the order they're shown, and dropped from the end
	add := func(k, label string, fn func() tea.Cmd) {
		items = append(items, item{text: k + fs.Gap + fs.Label.Inherit(edge).Render(label), fn: fn})
	}
	if self != nil {
		id := self.ID
		add(st.SepStyle.Inherit(edge).Render("…"), self.Label, func() tea.Cmd { return m.run(id) })
	}
	if len(strokes) > 1 && sk.Back.Enabled() {
		back := strings.Join(strokes[:len(strokes)-1], " ")
		add(fs.Kbd.Binding(sk.Back), sk.Back.Label, func() tea.Cmd { return m.root.SetPending(back) })
	}
	if sk.Cancel.Enabled() {
		add(fs.Kbd.Binding(sk.Cancel), sk.Cancel.Label, func() tea.Cmd { return m.root.SetPending("") })
	}
	sepW := method.StringWidth(st.Sep)
	for ; len(items) > 0; items = items[:len(items)-1] {
		width = 2 + sepW*(len(items)-1) // a cell of padding at each end
		for _, it := range items {
			width += method.StringWidth(it.text)
		}
		if width <= room {
			break
		}
	}
	if len(items) == 0 {
		return nil, 0
	}
	pad := bloom.Text(" ").Style(edge)
	parts := []bloom.Child{pad}
	for i, it := range items {
		if i > 0 {
			parts = append(parts, bloom.Text(st.Sep).Style(st.SepStyle.Inherit(edge)).NoWrap())
		}
		parts = append(parts, bloom.Text(it.text).Style(edge).NoWrap().HoverStyle(st.Hover).On(on.Click(it.fn)))
	}
	return bloom.Row(append(parts, pad)...), width
}
