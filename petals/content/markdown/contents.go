// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"sort"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Contents are the headings of a [View], in a list to go to them with. The one that's
// being read is marked, and moving to another scrolls the text there.
//
// It's a widget of its own, with an ID and a focus, that can be placed anywhere: in a
// sidebar of the program, in a dialog, or with [View.Sidebar] in the view itself. In any
// one frame, place it once. Get it from [View.Contents].
type Contents struct {
	v        *View
	list     *list.Model
	from, to int       // the levels shown
	shown    []Heading // those of the levels shown
	min      int       // the first level of those
	wide     int       // how wide the widest of them is
	synced   string
	onPick   func(h Heading) tea.Cmd
}

func newContents(v *View) *Contents {
	c := &Contents{v: v, from: 1, to: 6}
	c.list = list.New(list.Items{}).Title("Contents").Empty("No headings", "").NoMatch("No headings match").
		Free(true).Render(c.row)
	c.list.Blur()
	c.list.OnMove(func(e list.Event) tea.Cmd {
		v.GoTo(e.Key)
		c.synced = e.Key
		return nil
	})
	c.list.OnActivate(func(e list.Event) tea.Cmd {
		v.GoTo(e.Key)
		c.synced = e.Key
		if v.hasSidebar() && !v.laid.wide { // it's over the text
			v.drawer = false
			v.Focus()
		}
		if c.onPick != nil {
			h, _ := v.Section()
			return c.onPick(h)
		}
		return v.Focus()
	})
	return c
}

// ID returns the contents' ID, which is the ID of their node in the frame. It's made from
// that of the view (see [View.SetID]).
func (c *Contents) ID() bloom.ID { return c.list.ID() }

// List returns the list that shows the headings, to set how it looks and what its keys are.
// Its items, how they're drawn, and what happens when the cursor moves are up to the
// contents.
func (c *Contents) List() *list.Model { return c.list }

// Title sets the title above the headings. The default is "Contents", and "" leaves it out.
func (c *Contents) Title(s string) *Contents { c.list.Title(s); return c }

// Boxed sets whether the contents are in a box, with the title and scrollbar on the border.
func (c *Contents) Boxed(on bool) *Contents { c.list.Boxed(on); return c }

// Levels sets which headings are shown, by their level, from 1 to 6. The default is all of
// them. For a document whose only heading of level 1 is its title, 2 and 3 are often
// enough. [View.Section] can be a heading that isn't shown. The one above it is marked then.
func (c *Contents) Levels(from, to int) *Contents {
	c.from, c.to = from, to
	c.fill()
	return c
}

// OnPick sets fn to run when the user picks a heading with enter or a click, for example to
// close the dialog that the contents are in. By default, the text takes the focus.
func (c *Contents) OnPick(fn func(h Heading) tea.Cmd) *Contents { c.onPick = fn; return c }

// Focus focuses the contents.
func (c *Contents) Focus() tea.Cmd {
	c.v.focused = false
	if c.v.focus != nil {
		c.v.focus.Set(c.ID())
	}
	return c.list.Focus()
}

// Blur takes the focus from the contents.
func (c *Contents) Blur() { c.list.Blur() }

// Focused reports whether the contents have focus.
func (c *Contents) Focused() bool { return c.list.Focused() }

// fill makes the items from the document's headings.
func (c *Contents) fill() {
	c.shown, c.min = c.shown[:0:0], 6
	items := list.Items{}
	for _, h := range c.v.heads {
		if h.Level < c.from || h.Level > c.to {
			continue
		}
		c.shown, c.min = append(c.shown, h), min(c.min, h.Level)
		items = append(items, list.Item{Key: h.ID, Title: h.Text})
	}
	c.measure()
	c.list.SetSource(items)
	c.synced = ""
	if c.v.side != NoSidebar && len(c.shown) == 0 && c.Focused() {
		c.v.Focus() // the sidebar goes
	}
}

// measure works out how wide the headings are.
func (c *Contents) measure() {
	c.wide = 0
	for i := range c.shown {
		c.wide = max(c.wide, c.indent(i)+c.v.method.StringWidth(c.shown[i].Text))
	}
}

// current returns the heading to mark, or "" if there are none. That's the section that's
// being read, or the one above it that's shown. Before the first, it's the first.
func (c *Contents) current() string {
	at, _ := c.v.Section()
	i := sort.Search(len(c.shown), func(i int) bool { return c.shown[i].block > at.block })
	if len(c.shown) == 0 {
		return ""
	}
	return c.shown[max(i-1, 0)].ID
}

// indent returns how far the heading in the list at index i is indented.
func (c *Contents) indent(i int) int { return 2 * (c.shown[i].Level - c.min) }

func (c *Contents) row(r list.Row) bloom.Child {
	n := 0
	if r.Index < len(c.shown) {
		n = c.indent(r.Index)
	}
	if n == 0 {
		return c.list.Content(r)
	}
	return bloom.Row(bloom.Fixed(n, bloom.Text(strings.Repeat(" ", n))), bloom.Fill(c.list.Content(r)))
}

// width returns how wide the contents are in a view that's w wide: beside the text, or over
// it.
func (c *Contents) width(w int, over bool) int {
	most := max(w/3, sideMin)
	if over {
		most = max(w-6, sideMin) // some of the text shows, for a click to close them
	}
	return min(max(c.wide+5, sideMin), sideMax, most)
}

// Layout implements [bloom.Child].
func (c *Contents) Layout(bloom.Context) bloom.Child {
	id := c.current()
	_, at, _ := c.list.Cursor()
	// A filter puts the cursor on the best match, and it stays there until the text moves.
	if id != "" && (id != c.synced || id != at && c.list.Query() == "") {
		c.synced = id
		c.list.SetCursor(id)
	}
	return bloom.Box(lipgloss.NewStyle(), c.list).Keys(c.handlers()...)
}

// handlers returns the keys that the contents have besides those of the list. They're on
// the node around it, which gets what the list doesn't use.
func (c *Contents) handlers() []key.Handler {
	km := c.v.keys.Get()
	return []key.Handler{
		key.Do(km.Contents, c.v.toContents).When(func() bool { return c.Focused() && c.v.hasContents() }),
		key.Do(km.Leave, func() tea.Cmd {
			c.v.drawer = false
			return c.v.Focus()
		}).When(c.Focused),
	}
}
