// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package palette

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
)

// The keys of the rows that aren't commands. A command's row has the key "c"
// followed by the command's index in the page's commands.
const (
	keyFailed = "failed"
	keyRecent = "h:\x00recent"
)

// section is a group of commands as the palette lists them. rows holds their
// indexes in the page's commands, in the order they're listed.
type section struct {
	name string
	best int // the score of its best match
	rows []int
}

// rebuild compiles the query, and fills the list with the rows of the top
// page that match it.
//
// With nothing typed, the rows are the recent commands, then every other
// command in its group. Otherwise they are the page's own commands that
// match, best first, in groups ordered by their best match. Loaded commands
// follow, in the order given. If the load failed, a last row says why.
func (m *Model) rebuild() {
	lv := m.top()
	if lv == nil {
		m.list.SetSource(nil)
		return
	}
	var items list.Items
	m.f = nil
	if q := m.in.Value(); q == "" {
		items = m.everything(lv)
	} else {
		m.f = m.matcher(q)
		items = m.matches(lv)
	}
	if m.loadErr != nil {
		items = append(items, list.Item{Key: keyFailed, Title: m.loadErr.Error(), Disabled: true})
	}
	// A page of choices checks the one in effect.
	cur := slices.IndexFunc(lv.cmds, func(c Command) bool { return c.Current })
	if cur >= 0 {
		m.list.Selection(list.SelectSingle).SetSource(items).SetSelected(cmdKey(cur))
		return
	}
	m.list.Selection(list.SelectNone).SetSource(items)
}

// cmdKey returns the key of command i's row.
func cmdKey(i int) string { return "c" + strconv.Itoa(i) }

// item returns the row of command c, with key k.
func item(k string, c *Command) list.Item {
	return list.Item{Key: k, Title: c.Title, Detail: c.Detail, Disabled: !c.runs(), Reason: c.Why}
}

// heading returns the heading row of the group name.
func heading(name string) list.Item {
	h := list.Heading(name)
	h.Key = "h:" + name
	return h
}

// listed returns items followed by the rows of sections. Each section is
// under its heading, or for commands with no group, after a line.
func listed(lv *level, sections []*section, items list.Items) list.Items {
	for _, s := range sections {
		switch {
		case s.name != "":
			items = append(items, heading(s.name))
		case len(items) > 0:
			line := list.Separator()
			line.Key = "h:"
			items = append(items, line)
		}
		for _, i := range s.rows {
			items = append(items, item(cmdKey(i), &lv.cmds[i]))
		}
	}
	return items
}

// sections holds groups of commands, in order and by name.
type sections struct {
	list []*section
	by   map[string]*section
}

// add adds command i of lv, with its match score, to the section of
// its group.
func (s *sections) add(lv *level, i, score int) {
	name := lv.cmds[i].Group
	sec := s.by[name]
	if sec == nil {
		if s.by == nil {
			s.by = map[string]*section{}
		}
		sec = &section{name: name}
		s.by[name] = sec
		s.list = append(s.list, sec)
	}
	sec.best = max(sec.best, score)
	sec.rows = append(sec.rows, i)
}

// everything returns the rows of lv for an empty query: the recent commands
// under their heading, then every other command in its group.
func (m *Model) everything(lv *level) list.Items {
	recent := make(map[int]bool, len(lv.recent))
	for _, i := range lv.recent {
		recent[i] = true
	}
	var groups sections
	for i := range lv.cmds {
		if !recent[i] {
			groups.add(lv, i, 0)
		}
	}
	items := make(list.Items, 0, len(lv.cmds)+len(groups.list)+2)
	if len(lv.recent) > 0 {
		h := list.Heading(m.st().RecentTitle)
		h.Key = keyRecent
		items = append(items, h)
		for _, i := range lv.recent {
			items = append(items, item(cmdKey(i), &lv.cmds[i]))
		}
	}
	return listed(lv, groups.list, items)
}

// matches returns the rows of lv that match the query. The page's own
// commands are best first, in groups ordered by their best match. The
// commands it loaded follow, in the order given.
func (m *Model) matches(lv *level) list.Items {
	type hit struct{ i, score int }
	own := len(lv.page.Commands)
	hits := make([]hit, 0, own)
	buf := make([]int, 0, 64)
	for i := range lv.cmds[:own] {
		if score, ok := m.score(&lv.cmds[i], buf); ok {
			hits = append(hits, hit{i, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	var groups sections
	for _, h := range hits {
		groups.add(lv, h.i, h.score)
	}
	// Order the groups by their best match. The commands in them are already
	// in order.
	slices.SortStableFunc(groups.list, func(a, b *section) int { return b.best - a.best })
	for i := own; i < len(lv.cmds); i++ {
		groups.add(lv, i, 0)
	}
	return listed(lv, groups.list, make(list.Items, 0, len(hits)+len(lv.cmds)-own+len(groups.list)+1))
}

// score reports whether the query matches c, and how well. It matches the
// title, and only if that fails, the detail and the keywords, for half the
// score. buf is scratch space for the match.
func (m *Model) score(c *Command, buf []int) (int, bool) {
	if score, _, ok := m.f(c.Title, buf); ok {
		return score, true
	}
	best, found := 0, false
	for _, s := range append([]string{c.Detail}, c.Keywords...) {
		if s == "" {
			continue
		}
		if score, _, ok := m.f(s, buf); ok && (!found || score > best) {
			best, found = score, true
		}
	}
	return best / 2, found
}

// lit returns where title matches the query, as byte offsets to highlight.
// It's called only for the rows in sight.
func (m *Model) lit(title string) []int {
	if m.f == nil {
		return nil
	}
	_, pos, _ := m.f(title, nil)
	return pos
}

// home puts the cursor on the command in effect if nothing is typed and
// there is one, and otherwise on the first command. It also clears moved, so
// commands that load later can move the cursor again.
//
// This isn't a move by the user, so it doesn't run the list's OnMove. When a
// page has just opened, with nothing typed or previewed yet, the command
// under the cursor isn't previewed.
func (m *Model) home() {
	lv, empty := m.top(), m.in.Value() == ""
	m.moved = false
	cur := -1
	if empty {
		cur = slices.IndexFunc(lv.cmds, func(c Command) bool { return c.Current })
	}
	if cur < 0 || !m.list.SetCursor(cmdKey(cur)) {
		for i := range m.list.Len() {
			if k := m.list.Source().Item(i).Key; m.command(k) != nil {
				m.list.SetCursor(k)
				break
			}
		}
	}
	if empty && !lv.tried {
		m.previewed = m.cursor()
	}
}

// cursor returns the key of the row under the cursor, or "".
func (m *Model) cursor() string {
	if _, k, ok := m.list.Cursor(); ok {
		return k
	}
	return ""
}

// index returns the index, in the top page's commands, of the command whose
// row has key k, or -1 if there is none.
func (m *Model) index(k string) int {
	n, ok := strings.CutPrefix(k, "c")
	i, err := strconv.Atoi(n)
	if lv := m.top(); lv == nil || !ok || err != nil || i < 0 || i >= len(lv.cmds) {
		return -1
	}
	return i
}

// command returns the command on the top page whose row has key k, or nil if
// there is none.
func (m *Model) command(k string) *Command {
	i := m.index(k)
	if i < 0 {
		return nil
	}
	return &m.top().cmds[i]
}

// row draws a row of the list. It is a command, with the letters of its
// title that matched the query highlighted, or the row that says why
// loading failed.
func (m *Model) row(r list.Row) bloom.Child {
	st := &m.drawn
	switch r.Item.Key {
	case keyFailed:
		return bloom.Text(r.Item.Title).Style(style.Onto(st.Failed, r.TextStyle())).Truncate()
	}
	c := m.command(r.Item.Key)
	if c == nil {
		return nil
	}
	base := r.TextStyle()
	// Everything drawn on the row must carry the row's fill.
	fill := lipgloss.NewStyle().Background(base.GetBackground()).Reverse(base.GetReverse())

	mk := st.Marks.Mark(c.Status)
	title := collection.Highlight(c.Title, m.lit(c.Title), base, r.Ink.Match)
	if mk.Prefix != "" {
		title = style.Onto(mk.PrefixStyle, fill).Render(mk.Prefix) + title
	}
	line := make([]bloom.Child, 0, 4)
	line = append(line, bloom.Auto(bloom.Text(title).Style(base).Truncate()).Min(min(m.method.StringWidth(c.Title), 12)))

	detail, ds := c.Detail, r.Ink.Muted
	if !c.runs() {
		ds = r.Ink.Disabled
		if why := feedback.Tip(c.Status, c.Why); why != "" {
			// Show why in place of the detail. Put a lock before it, unless
			// the status has a mark of its own on the title.
			detail = why
			if mk.Prefix == "" {
				detail = st.List.Rows.Locked + why
			}
		}
	}
	if detail != "" {
		line = append(line, bloom.Auto(bloom.Text("  "+detail).Style(ds).Truncate()))
	}
	line = append(line, bloom.Space())

	end := ""
	if k := onto(pick(mk.Dim, st.Marks.KbdDim, st.Marks.Kbd), fill).Binding(c.Binding); k != "" {
		end = "  " + k
	}
	if c.Page != nil {
		end += style.Onto(st.PageMarkStyle, fill).Render(" " + st.PageMark)
	}
	if end != "" {
		line = append(line, bloom.Fixed(m.method.StringWidth(end), bloom.Text(end).Style(fill)))
	}
	row := bloom.Row(line...)
	if tip := feedback.Tip(c.Status, c.Why); tip != "" {
		return bloom.Box(lipgloss.NewStyle(), row).Tooltip(tip)
	}
	return row
}

// onto returns k drawn on the row's fill.
func onto(k key.Kbd, fill lipgloss.Style) key.Kbd {
	k.Key = style.Onto(k.Key, fill)
	k.Bracket = style.Onto(k.Bracket, fill)
	k.Sep = style.Onto(k.Sep, fill)
	return k
}

func pick[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
