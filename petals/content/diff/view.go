// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"hash/maphash"
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/lexed"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// View shows what changed in files. Make one with [New].
type View struct {
	id     bloom.ID
	files  []file
	digits int // of the highest line number
	keys   key.Keys[KeyMap]
	lookup key.Lookup
	styles *styled.Styles[Styles]
	shared *styled.Shared[Styles] // in place of styles, for the view of a [Flow]
	hits   hits                   // what a [Flow] marks
	extra  []key.Handler

	// What's shown.
	title, info string
	look        Look
	mode        Mode
	splitFrom   int
	boxed       bool
	noNumbers   bool
	noHeaders   bool
	noSticky    bool
	noScrollbar bool
	noTitle     bool
	wrap        bool
	tab         int
	empty       bloom.Child
	badge       func(At) bloom.Child
	actions     []Action
	buttons     map[pressed]*control.Button
	language    func(name string) syntax.Highlighter

	// What's folded and open. It's by what the parts are, and not by where, so that they
	// stay as they are when the files are replaced.
	foldedFiles map[string]struct{}
	foldedHunks map[uint64]struct{}
	open        map[gap]struct{}
	rev         int // counts the changes of what's shown

	at  At
	top place
	x   int

	reading *lexed.Text // what a [syntax.Whole] reads now
	unread  bool        // whether there can be more to read

	onMove func(At) tea.Cmd
	onCopy func(string) tea.Cmd

	focused bool
	focus   *bloom.Focus

	drawn drawn
}

// At is a hunk of a view: the index of its file, and its index in the file. Hunk is -1 for
// the file itself, if it's folded, or has no hunks.
type At struct{ File, Hunk int }

// MoveMsg is sent when the user goes to another hunk, unless [View.OnMove] is set.
type MoveMsg struct {
	// ID is the view's ID, and At the hunk.
	ID bloom.ID
	At At
}

// Mode is how the texts before and after are laid out.
type Mode uint8

const (
	// Auto is [Split] where there's room for it (see [View.SplitFrom]), and [Unified]
	// otherwise.
	Auto Mode = iota
	// Unified has the lines that were removed above those that were added.
	Unified
	// Split has the text before on the left, and the one after on the right.
	Split
)

// Look is how the changed lines stand out.
type Look uint8

const (
	// Fills has a color behind the lines, and a stronger one behind the words that differ.
	Fills Look = iota
	// Bars has a bar beside the lines. Only the words that differ have a color behind them.
	Bars
)

// splitFrom is how wide a view is at least to show the texts side by side.
const splitFrom = 120

// file is a file with what's worked out about it.
type file struct {
	File

	// crlf is whether every line ends in "\r\n".
	crlf    bool
	keys    []uint64 // what tells the hunks apart
	details []*detail
	// sizes are those of the hunks, and added and removed how many lines all of them do.
	sizes          []size
	added, removed int
	// sources are what's highlighted: the texts before and after, or if they're not
	// known, those of each hunk.
	sources [][2]*lexed.Text
}

// size is where a hunk is in both texts, by the index of its first line, how many lines of
// each it has, and how many it adds and removes.
type size struct {
	start, lines   [2]int
	added, removed int
}

// gap is what's before a hunk, by the file and the lines.
type gap struct {
	name string
	from int
}

// New returns a view of files, with the default styles and keys. It starts focused.
func New(files ...File) *View {
	v := &View{
		keys: key.NewKeys(DefaultKeyMap()), splitFrom: splitFrom, tab: 4, onCopy: tea.SetClipboard, focused: true,
		foldedFiles: map[string]struct{}{}, foldedHunks: map[uint64]struct{}{}, open: map[gap]struct{}{},
	}
	styles := styled.New(func(sc style.Scope) Styles { return StylesFor(sc, v.look) }).Finish(func(s Styles, sc style.Scope) Styles {
		v.drawn.sc = style.Scope{} // the styles were made again
		if v.boxed {
			s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
			s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground()
		}
		return s
	})
	v.styles = &styles
	return v.SetID(bloom.NewID("diff")).SetFiles(files...)
}

// ID returns the view's ID, which is the ID of its node in the frame.
func (v *View) ID() bloom.ID { return v.id }

// SetID sets the view's ID, in place of the one [New] made. Use it to give the view an ID
// the program knows, for example to focus it with [bloom.Focus].
func (v *View) SetID(id bloom.ID) *View { v.id, v.buttons = id, nil; return v }

// TextID returns the ID of the viewport that the lines are drawn in, or the one on the
// right if there are two. Use it, for example, for a [bloom.ScrollbarOf] drawn outside the
// view.
func (v *View) TextID() bloom.ID { return v.sideID(after) }

func (v *View) sideID(side int) bloom.ID {
	if side == before {
		return v.id + "/before"
	}
	return v.id + "/text"
}

// SetFiles replaces the files, for example after a hunk was reverted. What's folded stays
// folded, and the view stays at the same hunk. If that's gone, it's at the one that took
// its place.
func (v *View) SetFiles(files ...File) *View {
	was := v.file(v.at.File)
	var name string // of the current file
	var hunk uint64 // the current one, or 0
	if was != nil {
		name = was.Name()
		if v.at.Hunk >= 0 {
			hunk = was.keys[v.at.Hunk]
		}
	}
	var top uint64
	if f := v.file(v.top.file); f != nil && v.top.part > 0 && v.top.part/2 < len(f.keys) {
		top = f.keys[v.top.part/2]
	}
	old := v.files
	v.files, v.digits, v.buttons, v.reading = make([]file, len(files)), 2, nil, nil
	for i := range files {
		v.files[i] = newFile(files[i])
		v.digits = max(v.digits, len(strconv.Itoa(v.files[i].last())))
	}
	v.unread = v.language != nil
	v.changed()
	// moved returns where file i is now.
	moved := func(i int) int {
		if i >= len(old) {
			return 0
		}
		called := old[i].Name()
		if i < len(v.files) && v.files[i].Name() == called {
			return i
		}
		if j := slices.IndexFunc(v.files, func(f file) bool { return f.Name() == called }); j >= 0 {
			return j
		}
		return min(i, max(len(v.files)-1, 0))
	}
	if was == nil {
		v.at, v.top = v.start(), place{part: -1, line: -1}
		return v
	}
	v.top.file = moved(v.top.file)
	if f := v.file(v.top.file); f != nil && top != 0 {
		if i := slices.Index(f.keys, top); i >= 0 {
			v.top.part = 2*i + v.top.part%2
		}
	}
	at := v.at.File
	v.at.File = moved(at)
	f := v.file(v.at.File)
	if f == nil || hunk == 0 {
		v.at = v.near(v.at)
		return v
	}
	if i := slices.Index(f.keys, hunk); i >= 0 {
		v.at = v.near(At{File: v.at.File, Hunk: i})
		return v
	}
	// The hunk is gone, so go on with what's in its place.
	switch {
	case f.Name() != name && v.at.File < at:
		v.at.Hunk = len(f.Hunks) - 1 // it was the last file
	case f.Name() != name:
		v.at.Hunk = 0
	case v.at.Hunk >= len(f.Hunks) && v.at.File+1 < len(v.files):
		v.at = At{File: v.at.File + 1}
	}
	v.at = v.near(v.at)
	t := v.rows()
	if from, _ := t.spanOf(v.at); from < v.row(t) || from >= v.row(t)+t.size.H {
		v.reveal(v.at)
	}
	return v
}

// Files returns the files. They must not be changed.
func (v *View) Files() []File {
	out := make([]File, len(v.files))
	for i := range v.files {
		out[i] = v.files[i].File
	}
	return out
}

// Hunk returns the file and the hunk at a place. The hunk is nil for the file itself. ok is
// false if there's no such place.
func (v *View) Hunk(at At) (f *File, h *Hunk, ok bool) {
	of := v.file(at.File)
	switch {
	case of == nil || at.Hunk < -1 || at.Hunk >= len(of.Hunks):
		return nil, nil, false
	case at.Hunk < 0:
		return &of.File, nil, true
	}
	return &of.File, &of.Hunks[at.Hunk], true
}

func (v *View) file(i int) *file {
	if i < 0 || i >= len(v.files) {
		return nil
	}
	return &v.files[i]
}

func newFile(of File) file {
	f := file{
		File: of, crlf: of.crlf(),
		details: make([]*detail, len(of.Hunks)), keys: make([]uint64, len(of.Hunks)), sizes: make([]size, len(of.Hunks)),
	}
	same := make(map[uint64]uint64, len(of.Hunks)) // how many hunks have the same lines
	var hash maphash.Hash
	hash.SetSeed(seed)
	for i := range of.Hunks {
		hash.Reset()
		maphash.WriteComparable(&hash, of.Name())
		for _, l := range of.Hunks[i].Lines {
			maphash.WriteComparable(&hash, l)
		}
		k := hash.Sum64()
		f.keys[i] = k + same[k]
		same[k]++
		s, h := &f.sizes[i], &of.Hunks[i]
		s.start[before], s.start[after] = h.start()
		s.lines[before], s.lines[after] = h.Counts()
		s.added, s.removed = h.Stat()
		f.added, f.removed = f.added+s.added, f.removed+s.removed
	}
	n := len(of.Hunks)
	if of.text != nil {
		n = 1
	}
	f.sources = make([][2]*lexed.Text, n)
	return f
}

// last returns the highest number of a line.
func (f *file) last() int {
	if f.text != nil {
		return max(len(f.text.before), len(f.text.after))
	}
	if len(f.Hunks) == 0 {
		return 0
	}
	s := &f.sizes[len(f.sizes)-1]
	return max(s.start[before]+s.lines[before], s.start[after]+s.lines[after])
}

// detail returns what's worked out about hunk i.
func (f *file) detail(i int) *detail {
	if f.details[i] == nil {
		f.details[i] = f.Hunks[i].detail()
	}
	return f.details[i]
}

// source returns what an item's line on a side is highlighted in, and the index of the line
// in it.
func (v *View) source(it *item, side int) (text *lexed.Text, at int) {
	f := &v.files[it.file]
	i, line := 0, it.cells[side].number-1
	if f.text == nil {
		i = it.hunk()
		line -= f.sizes[i].start[side]
	}
	return v.sourceOf(f, i, side), line
}

// sourceOf returns source i of a file, which it makes the first time.
func (v *View) sourceOf(f *file, i, side int) *lexed.Text {
	at := &f.sources[i][side]
	if *at != nil {
		return *at
	}
	var lines []string
	if f.text != nil {
		for _, l := range [2][]Line{f.text.before, f.text.after}[side] {
			lines = append(lines, f.clean(l.Text))
		}
	} else {
		for _, l := range f.Hunks[i].Lines {
			if l.Op == Same || (l.Op == Removed) == (side == before) {
				lines = append(lines, f.clean(l.Text))
			}
		}
	}
	buf := &bloom.Buffer{}
	buf.SetLiteral(true)
	buf.SetLines(lines...)
	*at = &lexed.Text{Buf: buf}
	name := f.Name()
	if side == before && f.Old != "" {
		name = f.Old
	}
	(*at).Use(v.language(name))
	return *at
}

// Highlighter sets fn to return what finds the keywords, strings and so on in the file with
// a name, such as [bloomfx.dev/petals/content/code/lang.For]. Without one, the text is in
// one color.
//
// A [syntax.Whole] runs in the background, so return [View.Init] from the model's Init, and
// give [View.Update] every message.
func (v *View) Highlighter[H syntax.Highlighter](fn func(name string) H) *View {
	v.language, v.reading = nil, nil
	if fn != nil {
		v.language = func(name string) syntax.Highlighter { return fn(name) }
	}
	for i := range v.files {
		clear(v.files[i].sources)
	}
	v.unread = v.language != nil
	return v
}

// Title sets the view's title. It goes on the top border of a view in a box, and otherwise
// on a line above the text. The default is the name of the file, or how many there are.
func (v *View) Title(s string) *View { v.title = s; return v }

// Info sets the text at the other end of the title's line. The default is how many lines
// were added and removed.
func (v *View) Info(s string) *View { v.info = s; return v }

// HideTitle sets whether the title and the info are left out, for example since the program
// shows the name of the file somewhere else.
func (v *View) HideTitle(hide bool) *View { v.noTitle = hide; return v }

// Look sets how the changed lines stand out. The default is [Fills].
func (v *View) Look(l Look) *View { v.look = l; v.styles.Reset(); return v }

// Mode sets how the texts before and after are laid out. The default is [Auto]. The v key
// switches between [Split] and [Unified].
func (v *View) Mode(m Mode) *View { v.mode = m; return v }

// SplitFrom sets how many columns the view needs for [Auto] to show the texts side by side.
// The default is 120.
func (v *View) SplitFrom(columns int) *View { v.splitFrom = columns; return v }

// IsSplit reports whether the texts were last drawn side by side.
func (v *View) IsSplit() bool {
	if v.mode == Auto {
		return v.drawn.split
	}
	return v.mode == Split
}

// Boxed sets whether the view is in a box, with its title and scrollbar on the border.
func (v *View) Boxed(on bool) *View { v.boxed = on; v.styles.Refresh(); return v }

// Numbers sets whether the lines have numbers. They do by default, unless there's no room.
func (v *View) Numbers(on bool) *View { v.noNumbers = !on; return v }

// Headers sets whether the hunks have a header, which says which lines it has, and holds
// the actions. They do by default. Without them, hunks can't be folded.
func (v *View) Headers(on bool) *View { v.noHeaders = !on; v.changed(); return v }

// Sticky sets whether the headers of the file and the hunk at the top stay in sight above
// their lines. They do by default.
func (v *View) Sticky(on bool) *View { v.noSticky = !on; return v }

// Wrap sets whether lines wider than the view wrap. Otherwise, they scroll sideways, on both
// sides at once. The w key switches it.
func (v *View) Wrap(on bool) *View { v.wrap, v.x = on, 0; return v }

// Wraps reports whether the lines wrap.
func (v *View) Wraps() bool { return v.wrap }

// TabWidth sets how many columns wide a tab is, from 1 to 16. The default is 4.
func (v *View) TabWidth(columns int) *View { v.tab = columns; v.changed(); return v }

// Empty sets what's shown if there are no files. The default is a text that says so.
func (v *View) Empty(c bloom.Child) *View { v.empty = c; return v }

// HideScrollbar sets whether the scrollbar is left out, for example to place a
// [bloom.ScrollbarOf] [View.TextID] somewhere else.
func (v *View) HideScrollbar(hide bool) *View { v.noScrollbar = hide; return v }

// Badge sets fn to return what's shown in the header of a hunk, such as a badge that says
// that it's staged, or nil for nothing. It's also called for each file, with Hunk -1.
func (v *View) Badge(fn func(at At) bloom.Child) *View { v.badge = fn; return v }

// Styles sets how the view looks, whatever the theme. It replaces the styles of its
// [View.Look].
func (v *View) Styles(s Styles) *View { v.styles.Set(s); return v }

// StylesFunc sets fn to return the view's styles for the theme and the layer it's drawn on
// (see [bloom.Context.Theme]). fn runs each time the view is drawn. If the styles are slow
// to make, keep them until what they're made from changes.
func (v *View) StylesFunc(fn func(sc style.Scope) Styles) *View { v.styles.Func(fn); return v }

// KeyMap sets the keys the view handles while it has focus.
func (v *View) KeyMap(km KeyMap) *View { v.keys.Set(km); return v }

// Rebind has the view look its keys up in lk by their IDs, for example in the user's keymap.
// It also does so for those of its [Action]s.
func (v *View) Rebind(lk key.Lookup) *View {
	v.keys.Use(lk)
	v.lookup, v.buttons = lk, nil
	return v
}

// Keys sets the program's own handlers on the view's node, after the view's own.
func (v *View) Keys(hs ...key.Handler) *View { v.extra = hs; return v }

// OnMove sets fn to run when the user goes to another hunk, in place of a [MoveMsg].
func (v *View) OnMove(fn func(at At) tea.Cmd) *View { v.onMove = fn; return v }

// OnCopy sets fn to copy text, in place of [tea.SetClipboard].
func (v *View) OnCopy(fn func(text string) tea.Cmd) *View { v.onCopy = fn; return v }

// Focus gives the view focus, so that it handles keys.
func (v *View) Focus() tea.Cmd { v.focused = true; return nil }

// Blur takes the focus from the view.
func (v *View) Blur() { v.focused = false }

// Focused reports whether the view has focus.
func (v *View) Focused() bool {
	if v.focus != nil {
		return v.focus.Is(v.id)
	}
	return v.focused
}

// FocusFrom makes the view take its focus from f, the model's focus. It's then focused while
// f has its ID, and with [bloom.WithFocus], tab and a click can focus it. Without it, the
// view keeps its own focus.
func (v *View) FocusFrom(f *bloom.Focus) *View { v.focus = f; return v }

// changed says that other rows are shown than before.
func (v *View) changed() { v.rev++ }

// headed reports whether the files have a header. The title is enough for one.
func (v *View) headed() bool { return len(v.files) > 1 }

// drawn is what's kept to draw the next frame faster.
type drawn struct {
	// tables are what's shown in one column and in two, and split is which was last. Both
	// are kept, since a view can be measured in one and drawn in the other.
	tables [2]*table
	split  bool

	marks marker
	st    *Styles
	sc    style.Scope
}

// table returns what's shown, wrapped to columns if that isn't 0. method is how characters
// are measured, and is [ansi.WcWidth] until a layout knows.
func (v *View) table(split bool, columns int, method ansi.Method) *table {
	kept := &v.drawn.tables[0]
	if split {
		kept = &v.drawn.tables[1]
	}
	v.drawn.split = split
	t := *kept
	if was := t; was == nil || was.rev != v.rev || was.method != method {
		t = v.build(split, method)
		t.flow(columns)
		if was != nil {
			t.size, t.columns = was.size, was.columns
			if was.rev == v.rev {
				t.sel = was.sel // it has the same lines
			}
		}
		*kept = t
	}
	if t.wrap != columns {
		t.flow(columns)
	}
	return t
}

// rows returns what's shown as it was last laid out, with the changes since.
func (v *View) rows() *table {
	for _, t := range v.drawn.tables {
		if t != nil && t.split == v.drawn.split {
			return v.table(t.split, t.wrap, t.method)
		}
	}
	return v.table(false, 0, ansi.WcWidth)
}
