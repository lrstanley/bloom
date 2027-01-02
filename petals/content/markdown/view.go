// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"net/url"
	"slices"
	"sort"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Side is where in a [View] its contents are.
type Side uint8

const (
	// NoSidebar leaves the contents out of the view.
	NoSidebar Side = iota
	// Left puts them left of the text.
	Left
	// Right puts them right of the text.
	Right
)

// Heading is a heading of the document.
type Heading struct {
	// Level is from 1 to 6.
	Level int
	// Text is what the heading says, without markup.
	Text string
	// ID is what a link goes to the heading by, without the "#". Each is different. They
	// are the ones that GitHub makes, so "Getting started" has "getting-started".
	ID string

	block int
}

// LinkMsg is sent when the user follows a link, unless [View.OnLink] is set.
type LinkMsg struct {
	// ID is the view's ID.
	ID bloom.ID
	// URL is what the link goes to, as it is in the document. It can be relative, such as
	// "docs/setup.md#linux", and of any scheme, such as "file:". Check it before opening it
	// if the document can come from anyone.
	URL string
	// Text is what the link says.
	Text string
}

// View shows a document. Make one with [New].
type View struct {
	id     bloom.ID
	src    string
	blocks []*block
	heads  []Heading
	ids    map[string]int // the blocks that have an ID

	keys   key.Keys[KeyMap]
	styles *styled.Styles[Styles]
	look   Look
	looks  int // how many times the styles were made
	extra  []key.Handler

	title, info func() string // nil without one
	boxed       bool
	maxWidth    int
	noScrollbar bool
	noSelect    bool
	follow      bool
	foot        [2]bloom.Child
	lang        func(name string) syntax.Highlighter
	render      func(b Block) bloom.Child

	pos     pos
	pinned  string // the section that was gone to, until the text is scrolled
	target  target
	hover   target
	pressed press
	copied  copied
	search  search
	find    finder

	contents *Contents
	side     Side
	shut     bool // the sidebar is closed
	drawer   bool // the contents are over the text, where there's no room beside it

	onLink     func(LinkMsg) tea.Cmd
	onCopy     func(string) tea.Cmd
	onContents func() tea.Cmd

	focus   *bloom.Focus
	focused bool

	laid   laid
	ctx    bloom.Context // of the last layout, to measure with
	method ansi.Method   // how the terminal measures text, as of then
}

// pos is what's at the top of the view: line row of the block, when that was of lines tall.
type pos struct{ block, row, of int }

// target is a link in a block, from 1, or with 0 the block itself, which has code.
type target struct {
	block, link int
	on          bool
}

// press is where the mouse button went down in a block, and on which link.
type press struct {
	target

	x, y int
}

// copied is the block of code that was just copied.
type copied struct {
	block int
	until time.Time
}

// laid is how the document was laid out last.
type laid struct {
	st    *Styles
	size  size
	w, h  int    // of the text in sight
	n     int    // how many of the blocks were measured
	tall  []int  // how tall each block is, with the gap under it
	start []int  // the line that each starts on, and at the end, how many there are
	own   []bool // whether the program draws it
	wide  bool   // there's room for the sidebar
}

// New returns a view of text, which is Markdown, with the default styles and keys. It
// starts focused.
func New(text string) *View {
	v := &View{
		keys: key.NewKeys(DefaultKeyMap()), onCopy: tea.SetClipboard, focused: true,
		lang: func(name string) syntax.Highlighter {
			if l := lang.Find(name); l != nil {
				return l
			}
			return nil
		},
	}
	v.find = newFinder(v)
	v.contents = newContents(v)
	styles := styled.New(func(sc style.Scope) Styles { return StylesFor(sc, v.look) }).Finish(func(s Styles, sc style.Scope) Styles {
		v.looks++
		if v.boxed {
			s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
			s.Frame, s.FrameFocused = s.Frame.Padding(0, 1), s.FrameFocused.Padding(0, 1)
			s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground()
		}
		return s
	})
	v.styles = &styles
	return v.SetID(bloom.NewID("markdown")).SetText(text)
}

// ID returns the view's ID, which is the ID of its node in the frame.
func (v *View) ID() bloom.ID { return v.id }

// SetID sets the view's ID, in place of the one [New] made. Use it to give the view an ID
// the program knows, for example to focus it with [bloom.Focus]. The ID of its
// [View.Contents] is made from it.
func (v *View) SetID(id bloom.ID) *View {
	v.id = id
	v.find.text.SetID(id + "/find")
	v.contents.list.SetID(id + "/contents")
	return v
}

// SetText shows another document, from its top. It ends the search.
//
// Data at the start between lines of "---", which some programs keep there, isn't shown.
func (v *View) SetText(text string) *View {
	v.set(text)
	v.pos, v.pinned, v.target, v.hover, v.copied = pos{}, "", target{}, target{}, copied{}
	v.Search(nil)
	return v
}

// Refresh shows another version of the document, for example after the file has changed or
// while it's edited. The text stays where it is, and the search goes on. The parts that
// didn't change aren't worked out again.
func (v *View) Refresh(text string) *View {
	if text == v.src {
		return v
	}
	end := v.follow && v.AtEnd()
	at := v.here()
	var section Heading
	if i := v.headingAt(at.block); i >= 0 {
		section = v.heads[i]
	}
	old := v.blocks
	v.set(text)

	// Text can have been added above what's in sight, so go by what's there itself, or else
	// by the section it's in.
	if at.block < len(old) {
		if i := nearest(v.blocks, old[at.block].sum, at.block); i >= 0 {
			at.block = i
		} else if to, ok := v.ids[section.ID]; ok {
			at.block += to - section.block
		}
	}
	v.pos = at
	v.pos.block = min(at.block, max(len(v.blocks)-1, 0))
	v.target, v.hover = target{}, target{}
	if _, ok := v.ids[v.pinned]; !ok {
		v.pinned = ""
	}
	v.search.again(v.blocks)
	if end {
		v.ScrollToEnd()
	}
	return v
}

// nearest returns the block with sum that's the nearest to i, or -1.
func nearest(bs []*block, sum uint64, i int) int {
	for d := range len(bs) + i + 1 {
		for _, j := range [2]int{i - d, i + d} {
			if j >= 0 && j < len(bs) && bs[j].sum == sum {
				return j
			}
		}
	}
	return -1
}

// Append adds text to the end of the document, for example as a program that writes it
// goes on. See [View.Follow]. It reads all of the document again, so if that's long, add
// more than a word at a time.
func (v *View) Append(text string) *View { return v.Refresh(v.src + text) }

// Follow sets whether the end of the document stays in sight when [View.Append] or
// [View.Refresh] adds to it. It does so only while the end is in sight, so the user can
// scroll up to read.
func (v *View) Follow(on bool) *View { v.follow = on; return v }

// Text returns the document, as it was given.
func (v *View) Text() string { return v.src }

// set parses text. Blocks that are in the last version too keep what was worked out.
func (v *View) set(text string) {
	v.take(text, parse(text))
	v.contents.fill()
}

// take shows blocks, which are those of text.
func (v *View) take(text string, blocks []*block) {
	// Two blocks that say the same can look different, so each has a cache of its own.
	was := make(map[uint64][]*cache, len(v.blocks))
	for _, b := range v.blocks {
		was[b.sum] = append(was[b.sum], b.cache)
	}
	v.src, v.blocks = text, blocks
	v.heads, v.ids = v.heads[:0:0], make(map[string]int)
	for i, b := range v.blocks {
		if same := was[b.sum]; len(same) > 0 {
			b.cache, was[b.sum] = same[0], same[1:]
		} else {
			b.cache = &cache{}
		}
		if b.ID != "" {
			v.ids[b.ID] = i
		}
		if b.Kind == Title {
			v.heads = append(v.heads, Heading{Level: b.Level, Text: oneLine(b.Text), ID: b.ID, block: i})
		}
	}
	v.laid.n = 0
}

// Title sets the view's title, such as the name of the file. It goes on the top border of a
// view in a box, and otherwise on a line above the text.
func (v *View) Title(s string) *View { return v.TitleFunc(fixed(s)) }

// TitleFunc is [View.Title] for one that changes, such as the name of the section that's
// being read (see [View.Section]). fn runs each time the view is drawn, once it's known what
// is in sight.
func (v *View) TitleFunc(fn func() string) *View { v.title = fn; return v }

// Info sets the text at the other end of the title's line. By default, that's how far the
// text is scrolled, as in "38%", if it doesn't all fit.
func (v *View) Info(s string) *View { return v.InfoFunc(fixed(s)) }

// InfoFunc is [View.Info] for one that changes. fn runs as that of [View.TitleFunc] does.
func (v *View) InfoFunc(fn func() string) *View { v.info = fn; return v }

// fixed returns a function that returns s, or nil if it's empty.
func fixed(s string) func() string {
	if s == "" {
		return nil
	}
	return func() string { return s }
}

// Boxed sets whether the view is in a box, with its title and scrollbar on the border.
func (v *View) Boxed(on bool) *View { v.boxed = on; v.styles.Refresh(); return v }

// Foot sets what goes at the ends of the view's bottom border, or on a line under the text
// if there is none, such as hints for the keys. Either can be nil.
func (v *View) Foot(left, right bloom.Child) *View { v.foot = [2]bloom.Child{left, right}; return v }

// MaxWidth sets how wide the text is at most, since long lines are hard to read. The
// default is 0, for as wide as the view.
func (v *View) MaxWidth(columns int) *View { v.maxWidth = max(columns, 0); return v }

// Look sets how much color the text has. The default is [Rich].
func (v *View) Look(l Look) *View { v.look = l; v.styles.Reset(); return v }

// HideScrollbar sets whether the scrollbar is left out.
func (v *View) HideScrollbar(hide bool) *View { v.noScrollbar = hide; return v }

// Selectable sets whether the text can be selected with the mouse. It's on by default. Turn
// it off for a view inside of something whose text can be selected, such as the list of
// messages in a chat, so that a selection can go from one to the next.
func (v *View) Selectable(on bool) *View { v.noSelect = !on; return v }

// Highlighter sets what colors a block of code. fn gets the language that the block says
// it's in, such as "go", and returns nil to leave it in one color. If the block doesn't say,
// that's the one that its code seems to be in, as [lang.Guess] finds it, or "". The default
// is [lang.Find].
func (v *View) Highlighter(fn func(lang string) syntax.Highlighter) *View {
	v.lang = fn
	for _, b := range v.blocks {
		b.cache.read = false
	}
	v.looks++
	return v
}

// Render sets fn to draw some of the blocks in place of the view, such as an image, or the
// code of a diagram. It returns nil for those that the view should draw. The view gives
// each the width of the text and the height it asks for, with what's around it, such as
// the bar of a quote.
//
// fn runs when the document is laid out, and then for each frame that a block it drew is
// a part of.
func (v *View) Render(fn func(b Block) bloom.Child) *View {
	v.render = fn
	v.laid.n = 0
	return v
}

// Styles sets how the view looks, whatever the theme.
func (v *View) Styles(s Styles) *View { v.styles.Set(s); return v }

// StylesFunc sets fn to return the view's styles for the theme and the layer it's drawn on
// (see [bloom.Context.Theme]). fn runs each time the view is drawn. If the styles are slow
// to make, keep them until what they're made from changes.
func (v *View) StylesFunc(fn func(sc style.Scope) Styles) *View { v.styles.Func(fn); return v }

// KeyMap sets the keys the view handles while it has focus.
func (v *View) KeyMap(km KeyMap) *View { v.keys.Set(km); return v }

// Rebind has the view and its contents look their keys up in lk by their IDs, for example
// in the user's keymap.
func (v *View) Rebind(lk key.Lookup) *View {
	v.keys.Use(lk)
	v.find.keys.Use(lk)
	v.find.text.Rebind(lk)
	v.contents.list.Rebind(lk)
	return v
}

// Keys sets the program's own handlers on the view's node, after the view's own. They get
// keys only while the view has focus.
func (v *View) Keys(hs ...key.Handler) *View { v.extra = hs; return v }

// FocusFrom has the view and its [View.Contents] take their focus from f, the model's
// focus. Each is focused while f has its ID.
//
// Without it, they keep their own focus, which only [View.Focus], [View.Blur] and the
// keys change.
func (v *View) FocusFrom(f *bloom.Focus) *View {
	v.focus = f
	v.find.text.Blur()
	v.contents.list.FocusFrom(f)
	return v
}

// Focus focuses the text.
func (v *View) Focus() tea.Cmd {
	v.focused = true
	if v.focus != nil {
		v.focus.Set(v.id)
	}
	v.contents.list.Blur()
	v.focusFind()
	return nil
}

// Blur takes the focus from the text and from the contents.
func (v *View) Blur() {
	if v.focus != nil && (v.focus.Is(v.id) || v.focus.Is(v.contents.ID())) {
		v.focus.Clear()
	}
	v.focused = false
	v.contents.list.Blur()
	v.find.text.Blur()
}

// Focused reports whether the text has focus. It doesn't while [View.Contents] has.
func (v *View) Focused() bool {
	if v.focus != nil {
		return v.focus.Is(v.id)
	}
	return v.focused
}

// OnLink sets fn to run when the user follows a link, in place of sending a [LinkMsg]. A
// link to a heading of the document goes there without running it.
func (v *View) OnLink(fn func(l LinkMsg) tea.Cmd) *View { v.onLink = fn; return v }

// OnCopy sets fn to run with what the user copies, in place of [tea.SetClipboard]. With
// nil, that's what runs.
func (v *View) OnCopy(fn func(text string) tea.Cmd) *View {
	if fn == nil {
		fn = tea.SetClipboard
	}
	v.onCopy = fn
	return v
}

// Contents returns the document's headings as a list to go to them with. See [Contents].
func (v *View) Contents() *Contents { return v.contents }

// Sidebar sets where in the view its [View.Contents] are. The default is [NoSidebar], and
// a program can then put them somewhere else.
//
// The t key closes the sidebar and opens it. Where there's no room for it beside the text,
// it starts closed, and opens over the text.
func (v *View) Sidebar(s Side) *View { v.side = s; return v }

// SidebarOpen reports whether the sidebar is shown.
func (v *View) SidebarOpen() bool {
	return v.hasSidebar() && v.laid.wide && !v.shut || v.overlaid()
}

// OpenSidebar opens the sidebar or closes it. If it had the focus, that goes to the text.
func (v *View) OpenSidebar(open bool) *View {
	v.shut, v.drawer = !open, open && !v.laid.wide
	if !open && v.contents.Focused() {
		v.Focus()
	}
	return v
}

// OnContents sets fn to run when the user presses the key for the contents, for a program
// that has them somewhere else than in the view, for example to open them in a dialog.
func (v *View) OnContents(fn func() tea.Cmd) *View { v.onContents = fn; return v }

// Headings returns the headings of the document, in order.
func (v *View) Headings() []Heading { return v.heads }

// Section returns the heading of what's being read, and whether there is one. It's the last
// one above the top of the view. Near the end of the document, where the last headings
// can't get to the top, it's one further down. After [View.GoTo], it's the one that was
// gone to until the text is scrolled.
//
// Ask for it whenever something is drawn that shows it, such as a status bar. To have it on
// the view's own border, see [View.TitleFunc].
func (v *View) Section() (Heading, bool) {
	if i, ok := v.ids[v.pinned]; ok {
		if h := v.headingAt(i); h >= 0 {
			return v.heads[h], true
		}
	}
	l := &v.laid
	top, most := v.top(), v.most()
	if l.n == 0 {
		if h := v.headingAt(v.pos.block); h >= 0 {
			return v.heads[h], true
		}
		return Heading{}, false
	}
	line := top
	if span := min(l.h, most); span > 0 && top > most-span {
		line += (top - (most - span)) * (l.h - 1) / span
	}
	at := sort.Search(len(v.heads), func(i int) bool { return l.start[v.heads[i].block] > line }) - 1
	if at < 0 {
		return Heading{}, false
	}
	return v.heads[at], true
}

// Path returns the headings that what's being read is under, from the outermost to the one
// that [View.Section] returns, such as "Install" and "From source". It's empty where there's
// no section. It can be shown as breadcrumbs, whose items go to a heading with [View.GoTo].
func (v *View) Path() []Heading {
	at, ok := v.Section()
	if !ok {
		return nil
	}
	path := []Heading{at}
	for i := v.headingAt(at.block) - 1; i >= 0 && path[0].Level > 1; i-- {
		if v.heads[i].Level < path[0].Level {
			path = slices.Insert(path, 0, v.heads[i])
		}
	}
	return path
}

// headingAt returns the index of the heading that block i is under, or -1.
func (v *View) headingAt(i int) int {
	return sort.Search(len(v.heads), func(h int) bool { return v.heads[h].block > i }) - 1
}

// GoTo scrolls to the heading with ID id, which can have a "#" before it, and reports
// whether there is one.
func (v *View) GoTo(id string) bool {
	if id != "" && id[0] == '#' {
		id = id[1:]
	}
	i, ok := v.ids[id]
	if !ok {
		// A link can have it as in "%C3%BCbung".
		if plain, err := url.PathUnescape(id); err == nil {
			id = plain
			i, ok = v.ids[id]
		}
	}
	if !ok {
		return false
	}
	v.pos, v.pinned = pos{block: i}, id
	return true
}

// ScrollToTop scrolls to the start of the document.
func (v *View) ScrollToTop() *View { v.pos, v.pinned = pos{}, ""; return v }

// ScrollToEnd scrolls to the end of the document.
func (v *View) ScrollToEnd() *View {
	v.pos, v.pinned = pos{block: len(v.blocks)}, ""
	return v
}

// AtEnd reports whether the end of the document is in sight.
func (v *View) AtEnd() bool {
	if v.laid.n == 0 && v.laid.h > 0 { // it changed since it was drawn
		return v.pos.block >= len(v.blocks)
	}
	return v.top() >= v.most()
}

// Percent returns how far the text is scrolled, from 0 to 100. It's 100 if all of it is in
// sight.
func (v *View) Percent() int {
	most := v.most()
	if most == 0 {
		return 100
	}
	return v.top() * 100 / most
}

// Copy copies the block of code that the keys went to, or the address of the link, and
// otherwise all of the document.
func (v *View) Copy() tea.Cmd {
	t := v.target
	if !t.on {
		return v.copyAll()
	}
	if t.link > 0 {
		return v.onCopy(v.blocks[t.block].links[t.link-1].url)
	}
	return v.copyCode(t.block)
}

// copyAll copies the document. What it's pasted into can be a terminal, so a control
// character in it is copied as the view shows it.
func (v *View) copyAll() tea.Cmd { return v.onCopy(safe.Lines(v.src)) }
