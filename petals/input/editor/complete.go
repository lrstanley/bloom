// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/match"
	tea "charm.land/bubbletea/v2"
)

// completion is the menu at the caret.
type completion struct {
	items []Completion
	shown []int   // which of them match what's typed, the best first
	hits  [][]int // and which bytes of each matched
	open  bool
	at    int // of shown
	from  bloom.Pos
	asked bloom.Pos // where the caret was when they were asked for
	head  bloom.Pos // and at last
	fresh string    // what was just typed
	auto  bool      // typing a word opened it, so it closes without one
	moved bool      // the user chose another one than the first
}

// menuRows is how many rows the menu has at most.
const menuRows = 10

// MenuKeyMap holds the keys of the menu of completions while it's open.
type MenuKeyMap struct {
	Next, Prev, PageDown, PageUp key.Binding
	Accept, Close                key.Binding
}

// DefaultMenuKeyMap returns the default keys of the menu.
func DefaultMenuKeyMap() MenuKeyMap {
	return MenuKeyMap{
		Next:     key.New("complete.next", "next", "down", "ctrl+n").WithHelp("↓").WithGroup("completions"),
		Prev:     key.New("complete.prev", "previous", "up", "ctrl+p").WithHelp("↑").WithGroup("completions"),
		PageDown: key.New("complete.page-down", "page down", "pgdown").WithHidden(),
		PageUp:   key.New("complete.page-up", "page up", "pgup").WithHidden(),
		Accept:   key.New("complete.accept", "accept", "tab", "enter"),
		Close:    key.New("complete.close", "close", "esc"),
	}
}

var _ = key.Register(DefaultMenuKeyMap())

func (e *Editor) menuOpen() bool { return e.complete.open && len(e.complete.shown) > 0 }

// Completing reports whether the menu of completions is open.
func (e *Editor) Completing() bool { return e.menuOpen() }

func (e *Editor) menuHandlers() []key.Handler {
	km := e.menu.Get()
	move := func(n int) func() tea.Cmd {
		return func() tea.Cmd {
			c := &e.complete
			c.moved = true
			if k := c.at + n; n == 1 || n == -1 {
				c.at = (k + len(c.shown)) % len(c.shown)
			} else {
				c.at = min(max(k, 0), len(c.shown)-1)
			}
			return nil
		}
	}
	return []key.Handler{
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if k.String() == "enter" && e.menuOpen() && e.idle(e.complete.at) {
				e.closeMenu() // it was typed in full, so this only starts a line
			}
			return nil, false
		}),
		key.Do(km.Next, move(1)).When(e.menuOpen),
		key.Do(km.Prev, move(-1)).When(e.menuOpen),
		key.Do(km.PageDown, move(menuRows)).When(e.menuOpen),
		key.Do(km.PageUp, move(-menuRows)).When(e.menuOpen),
		key.Do(km.Accept, func() tea.Cmd { return e.accept(e.complete.at) }).When(e.menuOpen),
		key.Do(km.Close, func() tea.Cmd {
			if e.menuOpen() {
				e.closeMenu() // what's around it stays until the next one
			} else {
				e.dismiss()
			}
			return nil
		}).When(func() bool { return e.menuOpen() || e.hover.open || e.call.open && e.call.mode == "" }),
	}
}

// dismiss closes the menu and what's said about the text.
func (e *Editor) dismiss() {
	e.closeMenu()
	e.closeHover()
	e.closeCall()
}

func (e *Editor) closeMenu() {
	e.asking.cancel()
	e.complete = completion{}
}

// word returns where the word before p starts.
func (e *Editor) word(p bloom.Pos) bloom.Pos {
	s := e.buf.Text(p.Line)[:p.Col]
	for p.Col > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:p.Col])
		if !wordy(r) {
			break
		}
		p.Col -= n
	}
	return p
}

// Complete asks for what could go at the caret, and opens a menu with it.
func (e *Editor) Complete() tea.Cmd { return e.completeAfter("", false) }

func (e *Editor) completeAfter(trigger string, silent bool) tea.Cmd {
	fn := e.assist.Complete
	if fn == nil || e.readOnly {
		return nil
	}
	d, auto := e.doc(), silent && trigger == ""
	return e.request(&e.asking, d, silent, func(ctx context.Context) (func() tea.Cmd, error) {
		items, err := fn(ctx, d, trigger)
		return func() tea.Cmd { e.offer(items, d.At, silent, auto); return nil }, err
	})
}

// inOrder returns items in the order that the assistant wants.
func inOrder(items []Completion) []Completion {
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b Completion) int {
		return cmp.Or(cmp.Compare(a.order, b.order), strings.Compare(a.Sort, b.Sort))
	})
	return items
}

// offer opens the menu with items, that go at p. If it's open already, they're what fits
// what was typed since.
func (e *Editor) offer(items []Completion, p bloom.Pos, silent, auto bool) {
	c := &e.complete
	kept := ""
	if c.open {
		auto = auto && c.auto
		if c.moved && e.menuOpen() {
			kept = c.items[c.shown[c.at]].Label
		}
	}
	*c = completion{items: inOrder(items), from: e.word(p), asked: p, open: true, head: e.sel.Head, auto: auto}
	e.narrow()
	if !e.menuOpen() {
		e.complete = completion{}
		if !silent {
			e.Note("no completions", style.Neutral)
		}
		return
	}
	if at := slices.IndexFunc(c.shown, func(i int) bool { return c.items[i].Label == kept }); kept != "" && at >= 0 {
		c.at, c.moved = at, true
	}
}

// These are how well an item fits what's typed. Within the first ones, the order is that
// of the assistant, which knows more than the letters say.
const (
	whole = iota
	starts
	startsFold
	scattered
)

// fit returns how well text fits what's typed, and the bytes of it that were typed. For
// scattered letters, the score says more.
func fit(text, typed string) (how, score int, hits []int, ok bool) {
	how = scattered
	n, fold := match.PrefixFold(text, typed)
	switch {
	case text == typed:
		how = whole
	case strings.HasPrefix(text, typed):
		how = starts
	case fold:
		how = startsFold
	}
	if how != scattered {
		for i := range text[:n] {
			hits = append(hits, i)
		}
		return how, 0, hits, true
	}
	// In lowercase, it matches both.
	score, hits, ok = match.Fuzzy(strings.ToLower(typed))(text, nil)
	if !ok || len(hits) == 0 {
		return how, 0, nil, false
	}
	// The first letter has to start a word, or most of them would have it somewhere.
	r, _ := utf8.DecodeRuneInString(text[hits[0]:])
	before, _ := utf8.DecodeLastRuneInString(text[:hits[0]])
	start := hits[0] == 0 || !wordy(before) || before == '_' || unicode.IsUpper(r) && !unicode.IsUpper(before)
	return how, score, hits, start
}

// narrow keeps the items that fit what's typed.
func (e *Editor) narrow() {
	c := &e.complete
	c.shown, c.hits, c.at, c.moved = c.shown[:0], c.hits[:0], 0, false
	p := e.sel.Head
	if p.Line != c.from.Line || p.Before(c.from) || e.word(p) != c.from || c.auto && p == c.from {
		c.open = false
		return
	}
	type hit struct {
		i, how, score int
		pos           []int
	}
	var hits []hit
	sure := false
	for i := range c.items {
		it := &c.items[i]
		from := c.from
		if it.To != (bloom.Pos{}) && it.From.Line == p.Line && !p.Before(it.From) {
			from = it.From
		}
		how, score, pos, ok := fit(cmp.Or(it.Filter, it.Label), e.buf.TextIn(from, p))
		if !ok {
			continue
		}
		if it.Filter != "" && it.Filter != it.Label {
			_, _, pos, _ = fit(it.Label, e.buf.TextIn(c.from, p))
		}
		sure = sure || !it.Fallback
		hits = append(hits, hit{i, how, score, pos})
	}
	if sure {
		hits = slices.DeleteFunc(hits, func(h hit) bool { return c.items[h.i].Fallback })
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Or(a.how-b.how, b.score-a.score) })
	for _, h := range hits {
		c.shown, c.hits = append(c.shown, h.i), append(c.hits, h.pos)
	}
	c.at = max(slices.IndexFunc(hits, func(h hit) bool {
		return c.items[h.i].Preselect && h.how == hits[0].how && h.score == hits[0].score
	}), 0)
	if len(c.shown) == 1 && e.idle(0) {
		c.shown = c.shown[:0]
	}
}

// text returns what the item puts in.
func (c *Completion) text() string { return cmp.Or(c.Insert, c.Label) }

// idle reports whether the item of the menu's row i would change nothing.
func (e *Editor) idle(i int) bool {
	c := &e.complete
	it := &c.items[c.shown[i]]
	from, to := e.replaces(it)
	return len(it.Also) == 0 && e.buf.TextIn(from, to) == it.text()
}

// replaces returns what an item takes the place of.
func (e *Editor) replaces(it *Completion) (from, to bloom.Pos) {
	c := &e.complete
	from, to = c.from, e.sel.Head
	if it.To != (bloom.Pos{}) {
		// The text after the caret when it was asked for, which it also replaces, is
		// still there.
		from = it.From
		if it.To.Line == to.Line && c.asked.Before(it.To) {
			to.Col += it.To.Col - c.asked.Col
		}
	}
	return from, to
}

// accept puts in the item of the menu's row i.
func (e *Editor) accept(i int) tea.Cmd {
	item := e.complete.items[e.complete.shown[i]]
	from, to := e.replaces(&item)
	text := item.text()
	e.closeMenu()
	e.closeHover()
	e.Group(func() {
		rev := e.buf.Rev()
		if e.Edit(bloom.Edit{From: from, To: to, Text: text}) {
			e.settle(after(from, text))
		}
		// What else it changes is of the text from before. The caret moves with that.
		cs, _ := e.buf.Changes(rev)
		also := slices.Clone(item.Also)
		for i := range also {
			for _, c := range cs {
				r := c.MapRange(bloom.Range{Anchor: also[i].From, Head: also[i].To})
				also[i].From, also[i].To = r.Anchor, r.Head
			}
		}
		for _, d := range slices.Backward(e.ordered(also)) {
			e.Edit(d) // one at a time, so that what's between them wasn't changed
		}
	})
	e.show(false)
	return tea.Batch(e.changed(), e.recall(""))
}

// typed keeps the menu up with what was typed, and opens it. It runs after each key.
func (e *Editor) typed() tea.Cmd {
	fresh := e.complete.fresh
	e.complete.fresh = ""
	if e.hover.open && (e.hover.mouse || e.hover.at != e.sel.Head) {
		e.closeHover()
	}
	e.pointer.rest = false
	return tea.Batch(e.menuAfter(fresh), e.recall(fresh))
}

func (e *Editor) menuAfter(fresh string) tea.Cmd {
	c := &e.complete
	if e.asking.stop != nil && e.asking.at != e.sel.Head && e.asking.at.Line >= 0 {
		e.asking.cancel() // the answer would be about where the caret was
	}
	if fresh != "" && strings.Contains(e.assist.Triggers, fresh) {
		e.closeMenu()
		return e.completeAfter(fresh, true)
	}
	if c.open {
		if e.sel.Head == c.head {
			return nil
		}
		c.head = e.sel.Head
		e.narrow()
		if e.menuOpen() && e.sel.Empty() {
			// A server leaves out most of what there is until more is typed, and orders the
			// rest by that. So it's asked again, while what's there already stays.
			return e.completeAfter("", true)
		}
		e.closeMenu()
	}
	r, _ := utf8.DecodeRuneInString(fresh)
	if fresh == "" || !wordy(r) {
		if fresh != "" {
			e.asking.cancel()
		}
		return nil
	}
	return e.completeAfter("", true)
}

// CompleteWords is an [Assist.Complete] that offers the words of the text. It needs no
// server. With others (see [Join]), they're only offered where nothing else fits.
func CompleteWords(ctx context.Context, d Doc, _ string) ([]Completion, error) {
	const enough = 5000
	before, _ := d.Line()
	at := len(before)
	seen := map[string]int{}
	var out []Completion
	for i, line := range d.Text.Lines() {
		if ctx.Err() != nil || len(out) >= enough {
			break
		}
		for from := 0; from < len(line); {
			r, n := utf8.DecodeRuneInString(line[from:])
			if !wordy(r) {
				from += n
				continue
			}
			to := from
			for to < len(line) {
				if r, n = utf8.DecodeRuneInString(line[to:]); !wordy(r) {
					break
				}
				to += n
			}
			w := line[from:to]
			here := i == d.At.Line && from <= at && at <= to
			if _, ok := seen[w]; !ok && !here && len(w) > 2 {
				seen[w] = i
				out = append(out, Completion{Label: w, Fallback: true})
			}
			from = to
		}
	}
	// Those near the caret first.
	far := func(w string) int { return max(seen[w]-d.At.Line, d.At.Line-seen[w]) }
	slices.SortStableFunc(out, func(a, b Completion) int { return far(a.Label) - far(b.Label) })
	return out, ctx.Err()
}
