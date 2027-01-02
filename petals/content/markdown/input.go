// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys that a [View] handles while it has focus.
type KeyMap struct {
	// Up and Down scroll by a line, and the others by a screen, half of one, or to the ends.
	Up, Down, PageUp, PageDown, HalfUp, HalfDown, Top, Bottom key.Binding
	// NextSection and PrevSection go to the next heading and the one before.
	NextSection, PrevSection key.Binding
	// NextLink and PrevLink go from link to link, and to the blocks of code between them.
	// Follow follows the link that they went to.
	NextLink, PrevLink, Follow key.Binding
	// Find opens the find bar. Next and Prev go to the next match and the one before.
	Find, Next, Prev key.Binding
	// Copy does what [View.Copy] does. CopyAll always copies the document.
	Copy, CopyAll key.Binding
	// Contents opens the sidebar and goes there, or closes it.
	Contents key.Binding
	// Clear ends the search, and leaves the link that the keys went to.
	Clear key.Binding
	// Leave goes from the contents back to the text.
	Leave key.Binding
}

// DefaultKeyMap returns the default keys, which are those of a pager.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:          key.New("markdown.up", "up", "up", "k").WithHelp("↑").WithGroup("scroll"),
		Down:        key.New("markdown.down", "down", "down", "j").WithHelp("↓").WithGroup("scroll"),
		PageUp:      key.New("markdown.page-up", "page up", "pgup", "b").WithSecondary(),
		PageDown:    key.New("markdown.page-down", "page down", "pgdown", "f", "space").WithSecondary(),
		HalfUp:      key.New("markdown.half-up", "half a page up", "ctrl+u", "u").WithSecondary(),
		HalfDown:    key.New("markdown.half-down", "half a page down", "ctrl+d", "d").WithSecondary(),
		Top:         key.New("markdown.top", "start", "home", "g").WithSecondary(),
		Bottom:      key.New("markdown.bottom", "end", "end", "G").WithSecondary(),
		NextSection: key.New("markdown.next-section", "next section", "}").WithGroup("sections"),
		PrevSection: key.New("markdown.prev-section", "previous section", "{").WithGroup("sections"),
		NextLink:    key.New("markdown.next-link", "next link", "]").WithGroup("links"),
		PrevLink:    key.New("markdown.prev-link", "previous link", "[").WithGroup("links"),
		Follow:      key.New("markdown.follow", "follow", "enter"),
		Find:        key.New("markdown.find", "find", "/", "ctrl+f"),
		Next:        key.New("markdown.next", "next match", "n").WithGroup("matches"),
		Prev:        key.New("markdown.prev", "previous match", "N").WithGroup("matches"),
		Copy:        key.New("markdown.copy", "copy", "y"),
		CopyAll:     key.New("markdown.copy-all", "copy all", "Y").WithSecondary(),
		Contents:    key.New("markdown.contents", "contents", "t"),
		Clear:       key.New("markdown.clear", "clear", "esc").WithSecondary(),
		Leave:       key.New("markdown.leave", "back to the text", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the view's IDs.
var _ = key.Register(DefaultKeyMap())

// copiedFor is how long the button of a block of code says that it was copied.
const copiedFor = 1500 * time.Millisecond

// handlers returns the view's bindings.
func (v *View) handlers() []key.Handler {
	km := v.keys.Get()
	page := func() int { return max(v.laid.h-1, 1) }
	half := func() int { return max(v.laid.h/2, 1) }
	scroll := func(b key.Binding, by func() int) key.Handler {
		return key.Do(b, func() tea.Cmd { v.scrollTo(v.top() + by()); return nil })
	}
	found := func() bool { return len(v.search.found) > 0 }
	sections := func() bool { return len(v.heads) > 0 }
	link := func(next bool) func() tea.Cmd { return func() tea.Cmd { v.stepTarget(next); return nil } }
	hs := []key.Handler{
		scroll(km.Up, func() int { return -1 }),
		scroll(km.Down, func() int { return 1 }),
		scroll(km.PageUp, func() int { return -page() }),
		scroll(km.PageDown, page),
		scroll(km.HalfUp, func() int { return -half() }),
		scroll(km.HalfDown, half),
		key.Do(km.Top, func() tea.Cmd { v.ScrollToTop(); return nil }),
		key.Do(km.Bottom, func() tea.Cmd { v.ScrollToEnd(); return nil }),
		key.Do(km.NextSection, func() tea.Cmd { v.stepSection(true); return nil }).When(sections),
		key.Do(km.PrevSection, func() tea.Cmd { v.stepSection(false); return nil }).When(sections),
		key.Do(km.NextLink, link(true)).When(v.hasTargets),
		key.Do(km.PrevLink, link(false)).When(v.hasTargets),
		key.Do(km.Follow, func() tea.Cmd { return v.followLink(v.target) }).When(func() bool { return v.target.on && v.target.link > 0 }),
		key.Do(km.Find, func() tea.Cmd { v.OpenFind(); return nil }),
		key.Do(km.Next, func() tea.Cmd { v.Next(); return nil }).When(found),
		key.Do(km.Prev, func() tea.Cmd { v.Prev(); return nil }).When(found),
		key.Do(km.Copy, v.Copy),
		key.Do(km.CopyAll, v.copyAll),
		key.Do(km.Contents, v.toContents).When(v.hasContents),
		key.Do(km.Clear, func() tea.Cmd {
			v.CloseFind()
			v.target, v.drawer = target{}, false
			return nil
		}).When(func() bool { return v.search.re != nil || v.find.shown || v.target.on || v.drawer }),
	}
	return append(hs, v.extra...)
}

func (v *View) hasContents() bool {
	return v.onContents != nil || v.hasSidebar()
}

// hasSidebar reports whether the contents have a place in the view, shown or not.
func (v *View) hasSidebar() bool { return v.side != NoSidebar && len(v.contents.shown) > 0 }

// overlaid reports whether the contents are over the text, where there's no room beside it.
// They stay while they have the focus, such as when the window gets narrow.
func (v *View) overlaid() bool {
	return v.hasSidebar() && !v.laid.wide && (v.drawer || v.contents.Focused())
}

// toContents opens the sidebar and goes there, or closes it.
func (v *View) toContents() tea.Cmd {
	if v.onContents != nil {
		return v.onContents()
	}
	if v.SidebarOpen() {
		v.OpenSidebar(false)
		return nil
	}
	v.OpenSidebar(true)
	return v.contents.Focus()
}

// stepSection goes to the next heading, or to the one before. In the middle of a section,
// that's its own.
func (v *View) stepSection(next bool) {
	at := -1
	if h, ok := v.Section(); ok {
		at = v.headingAt(h.block)
	}
	to := at + 1
	if !next {
		to = at - 1
		if at >= 0 && v.pinned == "" && v.laid.n > 0 && v.top() > v.laid.start[v.heads[at].block] {
			to = at
		}
	}
	if to < 0 {
		v.ScrollToTop()
	} else if to < len(v.heads) {
		v.GoTo(v.heads[to].ID)
	}
}

// hasTargets reports whether there's a link or a block of code.
func (v *View) hasTargets() bool {
	for _, b := range v.blocks {
		if b.targets() > 0 {
			return true
		}
	}
	return false
}

// targets returns how many places in the block the keys for links go to.
func (b *block) targets() int {
	if b.Kind == Code {
		return 1
	}
	return len(b.links)
}

// targetAt returns target n of block i, from 0.
func (v *View) targetAt(i, n int) target {
	t := target{block: i, link: n + 1, on: true}
	if v.blocks[i].Kind == Code {
		t.link = 0
	}
	return t
}

// inSight reports whether some of block i is in sight.
func (v *View) inSight(i int) bool {
	l := &v.laid
	if l.n == 0 || l.h == 0 {
		return true
	}
	top := v.top()
	return l.start[i+1]-v.blocks[i].gap > top && l.start[i] < top+l.h
}

// stepTarget goes to the next link or block of code, or to the one before. Once the last
// one was scrolled out of sight, it starts from what's in sight.
func (v *View) stepTarget(next bool) {
	n := len(v.blocks)
	d := 1
	if !next {
		d = -1
	}
	i, k := v.target.block, max(v.target.link-1, 0)+d
	if !v.target.on || !v.inSight(v.target.block) {
		// Before it's laid out, the end is past the last block.
		i, k = min(v.here().block, n-1), 0
		if !next {
			i = min(v.posAt(v.top()+max(v.laid.h-1, 0)).block, n-1)
			k = v.blocks[i].targets() - 1
		}
	}
	for range n + 1 {
		if k >= 0 && k < v.blocks[i].targets() {
			v.target = v.targetAt(i, k)
			row := 0
			if v.target.link > 0 {
				row = v.rowOfLink(v.target)
			}
			v.reveal(i, row)
			return
		}
		i = (i + d + n) % n
		k = 0
		if !next {
			k = v.blocks[i].targets() - 1
		}
	}
}

// reveal scrolls so that line row of block i is in sight. If it isn't yet, it gets a third
// down the view.
func (v *View) reveal(i, row int) {
	l := &v.laid
	if l.n == 0 || l.h == 0 {
		v.pos, v.pinned = pos{block: i, row: row}, ""
		return
	}
	line := l.start[i] + row
	if top := v.top(); line < top || line >= top+l.h {
		v.scrollTo(line - l.h/3)
	}
}

// followLink goes to the heading that link t is to, or tells the program about it.
func (v *View) followLink(t target) tea.Cmd {
	l := v.blocks[t.block].links[t.link-1]
	v.target = t
	if l.url[0] == '#' && v.GoTo(l.url) {
		return nil
	}
	msg := LinkMsg{ID: v.id, URL: l.url, Text: oneLine(v.blocks[t.block].Text[l.from:l.to])}
	if v.onLink != nil {
		return v.onLink(msg)
	}
	return func() tea.Msg { return msg }
}

// copyCode copies the code of block i, whose button then says so for a moment.
func (v *View) copyCode(i int) tea.Cmd {
	v.copied = copied{block: i, until: time.Now().Add(copiedFor)}
	return tea.Batch(v.onCopy(v.blocks[i].Text), redraw.After(copiedFor))
}

// probe returns block i laid out at width w, with the index of each link in the place of
// where it goes.
func (v *View) probe(i, w int) *canvas.Canvas {
	c := v.blocks[i].cache
	if c.probe == nil || c.probeW != w || c.probeMethod != v.method || c.probeLooks != v.looks {
		c.probe, c.probeW, c.probeMethod, c.probeLooks = v.probing(i, w, nil), w, v.method, v.looks
	}
	return c.probe
}

func (v *View) probing(i, w int, marks []mark) *canvas.Canvas {
	p := v.painter(i, w)
	p.probing, p.marks = true, marks
	return canvas.Parse(p.render(w, p.content()), v.method)
}

// linkAt returns the link in block i that's at x, y in it, from 1, or 0.
func (v *View) linkAt(i, w, x, y int) int {
	cell := v.probe(i, w).CellAt(x, y)
	if cell == nil || len(cell.Link.URL) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(cell.Link.URL[1:])
	return n
}

// rowOfLink returns the line of its block that link t starts on.
func (v *View) rowOfLink(t target) int {
	if v.laid.n == 0 || v.laid.own[t.block] {
		return 0
	}
	return rowOf(v.probe(t.block, v.widthOf(v.blocks[t.block], v.laid.w)), "#"+strconv.Itoa(t.link))
}

// rowOf returns the line of its block that m starts on.
func (v *View) rowOf(m match) int {
	if v.laid.n == 0 || v.laid.own[m.block] {
		return 0
	}
	w := v.widthOf(v.blocks[m.block], v.laid.w)
	if v.blocks[m.block].Kind == Code {
		p := painter{st: v.laid.st, b: v.blocks[m.block], w: w, method: v.method}
		return p.codeRow(m)
	}
	return rowOf(v.probing(m.block, w, []mark{{from: m.from, to: m.to}}), probeMatch)
}

// rowOf returns the first line of c with a link to url, or 0.
func rowOf(c *canvas.Canvas, url string) int {
	for y := range c.Height() {
		for x := range c.Width() {
			if cell := c.CellAt(x, y); cell != nil && cell.Link.URL == url {
				return y
			}
		}
	}
	return 0
}

// Update handles a message, and reports whether it was for the view. Give it every message
// but keys, which reach the view's node through [bloom.Root.Update]. It takes text that's
// pasted into the find bar, or into the filter of the contents.
func (v *View) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if v.contents.Focused() {
		return v.contents.list.Update(msg, f)
	}
	if v.find.typed && v.Focused() {
		return v.find.text.Update(msg, f)
	}
	return nil, false
}

// HandleKey handles key press k while the view or its contents have focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a program that routes
// keys itself instead of with [bloom.Root.Update].
func (v *View) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if v.contents.Focused() {
		if cmd, used := v.contents.list.HandleKey(k, f); used {
			return cmd, true
		}
		return key.Run(k, v.contents.handlers()...)
	}
	if !v.Focused() {
		return nil, false
	}
	if v.find.typed {
		v.find.text.Intercept(v.findHandlers()...)
		if cmd, used := v.find.text.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return key.Run(k, v.handlers()...)
}
