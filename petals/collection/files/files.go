// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"cmp"
	"context"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/nav/menu"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
)

// Look is how a browser lays out the filesystem.
type Look uint8

const (
	// Miller shows three columns: the parent of the current directory, the
	// current directory, and a preview of what's under the cursor. Where
	// there's no room for them all, the parent goes first, and then the
	// preview.
	Miller Look = iota
	// Tree shows the current directory as a tree, whose directories expand in
	// place, and a preview.
	Tree
	// Single shows only the current directory, for example to pick a file in
	// a dialog. Nothing is previewed.
	Single
)

var lookNames = [...]string{"miller", "tree", "single"}

// String returns the look's name, such as "miller".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Picks is what can be picked and marked in a browser.
type Picks uint8

const (
	// Files can be picked, and directories only opened.
	Files Picks = iota
	// Dirs can be picked. Files show, dimmed.
	Dirs
	// Any file or directory can be picked.
	Any
)

var picksNames = [...]string{"files", "dirs", "any"}

// String returns the name of what can be picked, such as "files".
func (p Picks) String() string {
	if int(p) < len(picksNames) {
		return picksNames[p]
	}
	return "picks(" + strconv.Itoa(int(p)) + ")"
}

// Bookmark is a directory to go back to.
type Bookmark struct {
	// Path is where the directory is, as an [Entry] names it. Label names the
	// bookmark. If it's empty, the path does.
	Path, Label string
}

// Model is a file browser. Make one with [New].
type Model struct {
	id     bloom.ID
	fsys   fs.FS
	root   string // the name of the root, in the breadcrumbs
	look   Look
	boxed  bool
	styles styled.Styles[Styles]
	drawn  *Styles // the styles of the last layout, which its parts are drawn with
	keys   key.Keys[KeyMap]
	lookup key.Lookup
	extra  []key.Handler

	focus   *bloom.Focus
	focused bool

	// dir is the current directory, and dirs what was read of it and of those
	// around it. at is the path the cursor was on in each directory. want is
	// the path to put the cursor on, once it's read.
	dir  string
	dirs map[string]*listing
	seq  int
	at   map[string]string
	want string
	// fresh is set until the cursor has been placed in the current directory.
	fresh bool
	// shown are the entries of the rows, by path.
	shown map[string]Entry
	// on is the path under the cursor, as of the last [MoveMsg].
	on string

	skip   walk.Skip
	reveal string // a path to stop leaving out the likes of, once it has been read
	globs  globs
	reject func(e Entry) string
	icons  func(e Entry) (string, style.Tone)
	order  func(a, b Entry) int
	orders int // how many times order was set

	picks    Picks
	multiple bool
	marks    map[string]Entry
	// inside is how many marks are inside each directory, at any depth, and size
	// how large the marked files are together.
	inside map[string]int
	size   int64

	limits    Limits
	previewer func(ctx context.Context, e Entry) (Preview, error)
	highlight func(name, text string) string
	conceal   func(e Entry) bool
	noPreview bool
	slots     chan struct{}
	pv        preview

	rows, parent, child *tree.Model
	crumbs              *nav.Breadcrumbs[string]
	menu                *menu.Model
	bookmarks           []Bookmark
	jump                *finder.Model // while it's open
	most                int           // how many paths it finds

	onPick     func(PickMsg) tea.Cmd
	onGo       func(GoMsg) tea.Cmd
	onMove     func(MoveMsg) tea.Cmd
	onMark     func(MarkMsg) tea.Cmd
	onBookmark func(BookmarkMsg) tea.Cmd

	frame func() *bloom.Frame // the frame on screen, as of the last layout
	panes panes               // what the last Update laid out
}

// panes is what decides which panes there are, besides their size.
type panes struct {
	look            Look
	noPreview, jump bool
}

// New returns a browser of fsys, at its root. It starts focused. Run
// [Model.Init] to read the first directory.
//
// Commands read fsys, several at once, so it must be safe for concurrent use,
// as those of the os, embed and archive/zip packages are.
func New(fsys fs.FS) *Model {
	m := &Model{
		fsys: fsys, root: "/", dir: ".",
		keys:    key.NewKeys(DefaultKeyMap()),
		focused: true,
		dirs:    map[string]*listing{},
		at:      map[string]string{},
		shown:   map[string]Entry{},
		marks:   map[string]Entry{},
		inside:  map[string]int{},
		order:   ByName,
		skip:    usual,
		most:    jumpMost,
		conceal: Sensitive,
		limits:  DefaultLimits(),
		slots:   make(chan struct{}, previewsAtOnce),
		menu:    menu.New(),
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
			}
			return s
		})
	m.drawn = new(m.styles.Get())

	open := func(dir string) tea.Cmd {
		cmd := m.read(dir)
		m.dirs[dir].opened = true
		return cmd
	}
	quiet := func(tree.Event) tea.Cmd { return nil }
	m.rows = tree.New(nil).
		StylesFunc(func(style.Scope) tree.Styles { return m.drawn.Rows }).
		Render(m.row).
		Cascade(false).HideCount(true).ActivateOnDoubleClick(true).
		Matcher(matcher).NoMatch("No name matches").
		OnMove(func(tree.Event) tea.Cmd { m.want = ""; return nil }).
		OnActivate(func(tree.Event) tea.Cmd { return m.activate() }).
		OnExpand(func(msg tree.ExpandMsg) tea.Cmd {
			if !msg.Expanded {
				return nil
			}
			return open(msg.Key)
		}).
		OnLoad(func(e tree.Event) tea.Cmd { return open(e.Key) }).
		OnSelect(m.selected)
	// The panes beside the rows have a cursor to show what the current
	// directory is, but no focus.
	side := func(st func() *tree.Styles) *tree.Model {
		t := tree.New(nil).
			StylesFunc(func(style.Scope) tree.Styles { return *st() }).
			Free(true).Drag(false).Filterable(false).HideScrollbar(true).
			OnMove(quiet).
			OnActivate(func(e tree.Event) tea.Cmd { return m.open(e.Key, strings.HasSuffix(e.Item.Text, "/")) })
		t.Blur()
		return t
	}
	m.parent = side(func() *tree.Styles { return &m.drawn.Parent })
	m.parent.Empty("", "")
	m.child = side(func() *tree.Styles { return &m.drawn.Child })
	m.crumbs = nav.NewBreadcrumbs[string]().
		StylesFunc(func(style.Scope) nav.BreadcrumbsStyles { return m.drawn.Crumbs }).
		OnGo(func(msg nav.CrumbMsg[string]) tea.Cmd { return m.Go(msg.Value) })
	m.crumbs.Blur()
	m.RowKeyMap(collection.DefaultKeyMap())
	m.show()
	return m.SetID(bloom.NewID("files"))
}

// ID returns the browser's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the browser's ID, in place of the one [New] made.
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.rows.SetID(id.Sub("rows"))
	m.parent.SetID(id.Sub("parent"))
	m.child.SetID(id.Sub("child"))
	m.crumbs.SetID(id.Sub("crumbs"))
	m.menu.SetID(id.Sub("bookmarks"))
	return m
}

func (m *Model) paneID() bloom.ID { return m.id.Sub("preview") }
func (m *Model) textID() bloom.ID { return m.id.Sub("text") }

// At sets the directory that the browser starts in, as an [Entry] names it. It
// can't be outside the root. Use [Model.Go] once the browser is on screen.
func (m *Model) At(dir string) *Model {
	m.dir = rooted(dir)
	m.show()
	return m
}

// Init returns the command that reads the first directory. Run it when the
// browser comes on screen, for example from the program's Init, or with the
// command that opens a dialog around the browser.
func (m *Model) Init() tea.Cmd { return m.readAround() }

// Root sets the name of the filesystem's root, which is the first of the
// breadcrumbs. The default is "/". An example is the name of the archive that
// the filesystem is.
func (m *Model) Root(name string) *Model { m.root = Clean(name); m.show(); return m }

// Look sets how the browser lays out the filesystem. The default is [Miller].
func (m *Model) Look(l Look) *Model {
	if l != m.look {
		m.look = l
		m.styles.Reset()
		m.show()
	}
	return m
}

// Boxed sets whether the browser is in a box. The box's border is brighter
// while the browser has the focus.
func (m *Model) Boxed(enabled bool) *Model { m.boxed = enabled; m.styles.Refresh(); return m }

// Skip sets which files and directories are left out, also of a jump. By default,
// they're [walk.Hidden] and [walk.Ignored]: those whose names start with a dot,
// and what a .gitignore file ignores. The user can change it with the keys. A directory that they go into shows what's in it,
// even if the directory itself would be left out.
func (m *Model) Skip(s walk.Skip) *Model { m.skip = s; m.show(); return m }

// Skips returns which files are left out.
func (m *Model) Skips() walk.Skip { return m.skip }

// usual is what a browser leaves out by default.
const usual = walk.Hidden | walk.Ignored

// generated is what the key for generated files leaves out.
const generated = walk.Attributes | walk.Generated

// toggle leaves out what s says, or if it does already, shows it.
func (m *Model) toggle(s walk.Skip) tea.Cmd {
	if m.skip.Has(s) {
		m.Skip(m.skip &^ s)
	} else {
		m.Skip(m.skip | s)
	}
	return nil
}

// Glob shows only the files whose names match one of patterns, such as "*.go",
// ignoring case. [path.Match] has the syntax. All directories show. No patterns
// show every file. The user can't change them, and uses the filter to narrow
// down what they show.
func (m *Model) Glob(patterns ...string) *Model { m.globs = newGlobs(patterns); m.show(); return m }

// Reject sets fn to say why an entry can't be used, for example "not a photo".
// The entry then shows dimmed, with the reason, and can't be opened, marked or
// picked. fn returns "" for an entry that can be. It runs in the program's
// Update, for each entry on screen, so it must not read the filesystem.
func (m *Model) Reject(fn func(e Entry) string) *Model { m.reject = fn; m.show(); return m }

// Icons sets fn to return the glyph before an entry, and its tone. The default
// is [PlainIcons], which needs no special font. For the glyphs of a Nerd Font,
// fn can look up the name of the entry in a package such as
// github.com/lrstanley/go-nf.
func (m *Model) Icons(fn func(e Entry) (glyph string, tone style.Tone)) *Model {
	m.icons = fn
	m.show()
	return m
}

// Sort sets the order of the entries of a directory: [ByName], which is the
// default, [BySize], [ByTime], or the program's own. Directories go first
// whatever the order is. order can run in a command, so it must not depend on what
// the program changes.
func (m *Model) Sort(order func(a, b Entry) int) *Model {
	if m.order = order; order == nil {
		m.order = ByName
	}
	m.orders++
	for _, l := range m.dirs {
		sorted(l.entries, m.order)
	}
	m.show()
	return m
}

// Picks sets what can be picked and marked. The default is [Files].
func (m *Model) Picks(p Picks) *Model { m.picks = p; m.show(); return m }

// Multiple sets whether several entries can be marked, to pick them all.
// Marks stay when the browser goes to another directory. Turning it off takes
// off the marks there are.
func (m *Model) Multiple(on bool) *Model {
	m.multiple = on
	mode := tree.SelectNone
	if on {
		mode = tree.SelectMultiple
	} else {
		clear(m.marks)
	}
	m.rows.Selection(mode)
	m.show()
	return m
}

// Limits sets how much of a file is read to preview it. The default is
// [DefaultLimits].
func (m *Model) Limits(l Limits) *Model { m.limits = l; m.refollow(); return m }

// Previewer sets fn to preview files that the browser doesn't know, for example
// to list what's in an archive. If it returns an empty [Preview] and no error,
// the browser previews the file itself. fn runs in a command, and should return
// when ctx ends.
//
// What fn reads can come from anywhere, so it should limit how much it reads.
// It is not called for a file that [Model.Conceal] conceals.
func (m *Model) Previewer(fn func(ctx context.Context, e Entry) (Preview, error)) *Model {
	m.previewer = fn
	m.refollow()
	return m
}

// Highlight sets fn to style the text of a file for its preview, usually by its
// syntax. name is the name of the file. The text has no escape sequences, and
// fn must return the same text with styles added. It runs in a command.
func (m *Model) Highlight(fn func(name, text string) string) *Model {
	m.highlight = fn
	m.refollow()
	return m
}

// Conceal sets fn to say which files show no preview until the user asks for
// it, so that moving past a file with a password in it doesn't put it on
// screen. The default is [Sensitive]. A nil fn conceals nothing.
func (m *Model) Conceal(fn func(e Entry) bool) *Model { m.conceal = fn; m.dropPreview(); return m }

// HidePreview sets whether the preview is left out, as p does. Files are then
// not read.
func (m *Model) HidePreview(hide bool) *Model { m.noPreview = hide; return m }

// Styles sets how the browser looks, in place of the styles of its
// [Model.Look]. The styles stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the browser's styles, in place of those of its
// [Model.Look]. It is called each time the browser is drawn, with the theme and
// the layer it's drawn on. If the styles are slow to build, fn should keep them
// until what they're built from changes (see [style.Memo]).
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the browser's own keys.
func (m *Model) KeyMap(km KeyMap) *Model {
	m.keys.Set(km)
	if m.jump != nil {
		m.jump.KeyMap(m.jumpKeys())
	}
	return m
}

// RowKeyMap sets the keys of the collection under the rows, which move the
// cursor, mark entries, and expand the directories of a [Tree]. The one that
// clears the selection is left out, because [KeyMap] ClearMarks does more.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model {
	km.ClearSelection = km.ClearSelection.WithDisabled(true)
	m.rows.RowKeyMap(km)
	return m
}

// Rebind has the browser look its keys up in lk by their IDs. That covers its
// own keys, the rows', the filter's and the menu's. Use it to apply the user's
// keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.lookup = lk
	m.keys.Use(lk)
	m.rows.Rebind(lk)
	m.crumbs.Rebind(lk)
	m.menu.Rebind(lk)
	if m.jump != nil {
		m.jump.Rebind(lk)
	}
	return m
}

// Keys adds the program's own bindings to the browser's node, after the
// browser's own. An example is a key that deletes the entry under the cursor.
// While a filter is open, the letters they're bound to are typed into it
// instead.
func (m *Model) Keys(hs ...key.Handler) *Model { m.extra = append(m.extra, hs...); return m }

// FocusFrom has the browser take its focus from f, the model's focus. The
// browser is focused while f has its ID, and [bloom.Root] routes keys to it
// only then. Without it, the browser keeps its own focus, which only
// [Model.Focus] and [Model.Blur] change.
func (m *Model) FocusFrom(f *bloom.Focus) *Model {
	m.focus = f
	m.menu.FocusFrom(f)
	m.focusRows()
	return m
}

// Focus focuses the browser.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	m.focusRows()
	return nil
}

// Blur takes the focus from the browser.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
	m.focusRows()
}

// Focused reports whether the browser has the focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// focusRows focuses the rows, or blurs them with the browser. With the model's
// focus they stay focused, and are drawn so while the browser's node has it.
func (m *Model) focusRows() {
	focus := func(t interface {
		Focus() tea.Cmd
		Blur()
	},
	) {
		if m.focus != nil || m.focused {
			t.Focus()
		} else {
			t.Blur()
		}
	}
	focus(m.rows)
	if m.jump != nil {
		focus(m.jump)
	}
}

// Dir returns the current directory, as an [Entry] names it.
func (m *Model) Dir() string { return m.dir }

// Cursor returns the entry under the cursor, and whether there is one.
func (m *Model) Cursor() (Entry, bool) {
	_, p, ok := m.rows.Cursor()
	if !ok {
		return Entry{}, false
	}
	e, ok := m.shown[p]
	return e, ok
}

// Go goes to the directory dir, which can't be outside the root. The cursor
// goes back to where it last was there. In a directory above the current one,
// it goes to the directory that leads back.
func (m *Model) Go(dir string) tea.Cmd { return m.goTo(rooted(dir), "") }

// Reveal goes to the directory that p is in, and puts the cursor on p. If p would
// be left out, for example because it's hidden, such files show from then on.
func (m *Model) Reveal(p string) tea.Cmd {
	p = rooted(p)
	if p == "." {
		return m.Go(p)
	}
	return m.goTo(path.Dir(p), p)
}

// Up goes to the directory that the current one is in.
func (m *Model) Up() tea.Cmd {
	if m.dir == "." {
		return nil
	}
	return m.Go(path.Dir(m.dir))
}

// goTo goes to dir, with the cursor on the path want if there is one.
func (m *Model) goTo(dir, want string) tea.Cmd {
	if e, ok := m.Cursor(); ok {
		m.at[m.dir] = e.Path
	}
	m.closeJump()
	m.rows.ClearFilter()
	if dir != m.dir && within(dir, m.dir) {
		// The child of dir that the current directory is in.
		rest := m.dir
		if dir != "." {
			rest = m.dir[len(dir)+1:]
		}
		rest, _, _ = strings.Cut(rest, "/")
		m.at[dir] = join(dir, rest)
	}
	moved, from := dir != m.dir, m.dir
	if moved {
		m.dropPreview()
	}
	m.dir = dir
	m.reveal = want
	m.want, m.fresh = cmp.Or(want, m.at[dir]), moved || want != ""
	m.prune(from)
	m.show()
	cmd := m.readAround()
	if !moved {
		return cmd
	}
	return tea.Batch(cmd, emit(GoMsg{ID: m.id, Dir: dir}, m.onGo))
}

// open goes into the directory p, or puts the cursor on the file p.
func (m *Model) open(p string, dir bool) tea.Cmd {
	if dir {
		return m.Go(p)
	}
	return m.Reveal(p)
}

// enter goes into the directory under the cursor.
func (m *Model) enter() tea.Cmd {
	e, ok := m.Cursor()
	if !ok || !e.IsDir() || m.why(&e) != "" {
		return nil
	}
	return m.Go(e.Path)
}

// activate opens the directory under the cursor, or picks the file.
func (m *Model) activate() tea.Cmd {
	if e, ok := m.Cursor(); ok && e.IsDir() {
		return m.enter()
	}
	return m.Pick()
}

// Marked returns the marked entries of every directory, by path.
func (m *Model) Marked() []Entry {
	out := make([]Entry, 0, len(m.marks))
	for _, e := range m.marks {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Entry) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

// ClearMarks takes off every mark, in every directory.
func (m *Model) ClearMarks() tea.Cmd {
	if len(m.marks) == 0 {
		return nil
	}
	clear(m.marks)
	m.selectMarks()
	return m.marked()
}

func (m *Model) marked() tea.Cmd { return emit(MarkMsg{ID: m.id, Entries: m.Marked()}, m.onMark) }

// selected marks what's selected in the rows. The marks of the directories that
// aren't shown stay.
func (m *Model) selected(msg tree.SelectMsg) tea.Cmd {
	for p := range m.marks {
		if _, ok := m.shown[p]; ok {
			delete(m.marks, p)
		}
	}
	for _, p := range msg.Keys {
		if e, ok := m.shown[p]; ok && m.pickable(&e) {
			m.marks[p] = e
		}
	}
	m.selectMarks()
	return m.marked()
}

// selectMarks selects the rows that are marked, and adds up the marks. It runs
// whenever they change.
func (m *Model) selectMarks() {
	clear(m.inside)
	m.size = 0
	for p, e := range m.marks {
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			m.inside[d]++
		}
		if e.Mode.IsRegular() {
			m.size += e.Size
		}
	}
	if !m.multiple {
		return
	}
	ks := make([]string, 0, len(m.marks))
	for p := range m.marks {
		if _, ok := m.shown[p]; ok {
			ks = append(ks, p)
		}
	}
	m.rows.SetSelected(ks...)
}

// why returns why e can't be used, or "".
func (m *Model) why(e *Entry) string {
	if e.Err != "" || m.reject == nil {
		return e.Err
	}
	return m.reject(*e)
}

func (m *Model) pickable(e *Entry) bool {
	return (m.picks == Any || e.IsDir() == (m.picks == Dirs)) && m.why(e) == ""
}

// picked returns what [Model.Pick] picks.
func (m *Model) picked() []Entry {
	if len(m.marks) > 0 {
		return m.Marked()
	}
	if e, ok := m.Cursor(); ok && m.pickable(&e) {
		return []Entry{e}
	}
	return nil
}

// Pick picks the marked entries, or the entry under the cursor if none are. It
// does nothing if that can't be picked.
func (m *Model) Pick() tea.Cmd {
	es := m.picked()
	if len(es) == 0 {
		return nil
	}
	return emit(PickMsg{ID: m.id, Dir: m.dir, Entries: es}, m.onPick)
}

// here returns the entry of the current directory.
func (m *Model) here() Entry {
	if l := m.dirs[path.Dir(m.dir)]; l != nil && m.dir != "." {
		for _, e := range l.entries {
			if e.Path == m.dir {
				return e
			}
		}
	}
	return Entry{Path: m.dir, Name: path.Base(m.dir), Mode: fs.ModeDir}
}

// pickHere picks the current directory.
func (m *Model) pickHere() tea.Cmd {
	e := m.here()
	if m.why(&e) != "" {
		return nil
	}
	return emit(PickMsg{ID: m.id, Dir: m.dir, Entries: []Entry{e}}, m.onPick)
}

// PickMsg is sent when entries are picked, unless [Model.OnPick] is set.
//
// Open what's picked through the same filesystem that the browser reads. The
// file at a path can have changed since it was shown, for example into a link
// to somewhere else.
type PickMsg struct {
	ID bloom.ID
	// Dir is the current directory, and Entries what's picked, in the order of
	// their paths. There is at least one.
	Dir     string
	Entries []Entry
}

// GoMsg is sent when the browser goes to another directory, unless
// [Model.OnGo] is set.
type GoMsg struct {
	ID  bloom.ID
	Dir string
}

// MoveMsg is sent when the cursor comes onto another entry, unless
// [Model.OnMove] is set.
type MoveMsg struct {
	ID    bloom.ID
	Entry Entry
}

// MarkMsg is sent when entries are marked, or their marks are taken off, unless
// [Model.OnMark] is set. A mark also goes when its file does.
type MarkMsg struct {
	ID bloom.ID
	// Entries are all the marked ones, in the order of their paths.
	Entries []Entry
}

// OnPick sets fn to run when entries are picked. Without it, the browser sends
// a [PickMsg].
func (m *Model) OnPick(fn func(PickMsg) tea.Cmd) *Model { m.onPick = fn; return m }

// OnGo sets fn to run when the browser goes to another directory. Without it,
// the browser sends a [GoMsg].
func (m *Model) OnGo(fn func(GoMsg) tea.Cmd) *Model { m.onGo = fn; return m }

// OnMove sets fn to run when the cursor comes onto another entry. Without it,
// the browser sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnMark sets fn to run when the marks change. Without it, the browser sends a
// [MarkMsg].
func (m *Model) OnMark(fn func(MarkMsg) tea.Cmd) *Model { m.onMark = fn; return m }

// emit runs fn with msg, or sends msg if there is no fn.
func emit[M any](msg M, fn func(M) tea.Cmd) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// Update handles a message, and reports whether it used it. f is the frame on
// screen. Pass it every message, after [bloom.Root.Update], because it also
// notices what the keys and the mouse changed, to preview what's under the
// cursor. It ignores key presses, which reach the browser's node through
// [bloom.Root.Update], or [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	cmd, used := m.update(msg, f)
	after := m.settle(f)
	now := panes{m.look, m.noPreview, m.jump != nil}
	if _, resized := msg.(tea.WindowSizeMsg); resized || now != m.panes {
		// f doesn't show yet whether there's a preview. Look again once the
		// next frame does.
		m.panes = now
		after = tea.Batch(after, redraw.After(0))
	}
	return tea.Batch(cmd, after), used
}

func (m *Model) update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case dirMsg:
		if msg.id != m.id {
			return nil, false
		}
		return m.received(msg), true
	case slowMsg:
		if msg.id != m.id {
			return nil, false
		}
		if l := m.dirs[msg.dir]; l != nil && l.loading && l.seq == msg.seq {
			l.slow = true
			m.label()
		}
		return nil, true
	case previewTickMsg:
		if msg.id != m.id {
			return nil, false
		}
		if m.pv.on && m.pv.seq == msg.seq {
			return m.preview(), true
		}
		return nil, true
	case previewSlowMsg:
		if msg.id != m.id {
			return nil, false
		}
		if m.pv.seq == msg.seq {
			m.pv.slow = m.pv.stop != nil
		}
		return nil, true
	case previewMsg:
		if msg.id != m.id {
			return nil, false
		}
		if m.pv.on && m.pv.seq == msg.seq {
			m.previewed(msg)
		}
		return nil, true
	}
	if cmd, used := m.menu.Update(msg, f); used {
		return cmd, true
	}
	if cmd, used := m.crumbs.Update(msg, f); used {
		return cmd, true
	}
	if m.jump != nil {
		return m.jump.Update(msg, f)
	}
	return m.rows.Update(msg, f)
}

// settle catches up with a cursor that moved. It says so, and has what's under
// the cursor previewed.
func (m *Model) settle(f *bloom.Frame) tea.Cmd {
	var cmd tea.Cmd
	if e, ok := m.Cursor(); ok && e.Path != m.on {
		m.on = e.Path
		cmd = emit(MoveMsg{ID: m.id, Entry: e}, m.onMove)
	}
	if l := m.dirs[m.dir]; l != nil && l.read && !l.loading && !l.check.Has(m.skip) {
		cmd = tea.Batch(cmd, m.Refresh()) // it isn't known yet what to leave out
	}
	if above := path.Dir(m.dir); m.look == Miller && m.dir != "." && m.dirs[m.dir] != nil && m.dirs[above] == nil {
		cmd = tea.Batch(cmd, m.read(above)) // the look wasn't Miller before
	}
	return tea.Batch(cmd, m.follow(f))
}

// HandleKey handles key press k with the browser's keys, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program that
// routes keys itself rather than with [bloom.Root.Update]. It should pass k to
// [Model.Update] as well.
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if f != nil {
		m.frame = func() *bloom.Frame { return f }
	}
	if m.menu.IsOpen() {
		return m.menu.HandleKey(k, f)
	}
	part := m.rows.HandleKey
	if m.jump != nil {
		part = m.jump.HandleKey
	}
	if cmd, used := part(k, f); used {
		return cmd, true
	}
	return key.Run(k, m.handlers()...)
}
