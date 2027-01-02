// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package palette

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/capital"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// mode is a page that opens when the first page's query starts with prefix.
type mode struct {
	prefix, name string
	page         func() Page
}

// level is a page open in the palette.
type level struct {
	page Page
	// prefix is the mode's prefix if a mode opened the page, or "".
	prefix string
	// first is set for the palette's first page, which lists the app's
	// commands and the keymap's actions, and whose query opens modes.
	first bool
	// cmds are the page's own commands, followed by those it loaded.
	cmds []Command
	// recent holds the indexes in cmds of the commands run recently, latest
	// first. Only the first page has any.
	recent []int
	// query is what was typed on the page when another page opened over it.
	// It is restored on going back.
	query string
	// tried is set once a command of the page has previewed, so that leaving
	// the page reverts the preview.
	tried bool
}

// Model is a command palette. It lists every action of the app, searchable
// from one box, in a layer over the screen. Make one with [New], and put it
// over the app's layout with [Model.Attach]:
//
//	m.palette = palette.New(m.ui).Commands(goTo...).Recent(5)
//	...
//	return m.palette.Attach(page) // : opens it, wherever the focus is
//
// The first page lists the commands run recently, the program's own
// commands, and the actions of the keymap in effect. The actions are those
// that [bloom.Root.Bindings] returns when the palette opens, because the
// palette is modal and the bindings under it don't get keys while it's open.
// It runs an action only after it has closed, in the next frame drawn
// without it, with [bloom.Root.RunNext].
type Model struct {
	id     bloom.ID
	root   *bloom.Root
	styles styled.Styles[Styles]
	shape  Shape
	drawn  Styles      // the styles of the last layout
	method ansi.Method // how the terminal measures text, as of the last layout
	keys   key.Keys[KeyMap]
	own    map[string]bool // the IDs of the bindings in keys

	cmds     []Command // the program's own, for the first page
	acts     []Command // the keymap's actions when the palette opened
	keymap   bool      // the first page lists the keymap's actions
	annotate func(*help.Hint)
	modes    []mode
	matcher  collection.Matcher
	keep     int      // how many recent commands to keep
	recent   []string // the IDs of the commands run recently, latest first

	stack []*level // the open pages, the first at the bottom, or none while closed
	in    *input.Text
	list  *list.Model
	bar   *help.Bar
	f     match.Func // the query, compiled when the rows were last rebuilt
	// moved is set once the user moves the cursor, by key or mouse, after
	// the last change of the query. Commands that load later then don't
	// move it.
	moved bool
	// previewed is the key of the top page's row that was previewed last.
	previewed string

	loadDelay time.Duration
	seq       int                // the number of the last load asked for
	stop      context.CancelFunc // cancels the load in progress, or nil
	loading   bool               // a load is in progress
	loadErr   error              // why the last load failed
	spinner   *feedback.Spinner
	spin      func() tea.Cmd // the spinner's Start, which tests replace to drop its frames

	onRun func(Command) tea.Cmd
}

// New returns a closed palette for root, the program's Root, with the
// default styles and keys. It lists the actions of the keymap in effect.
func New(root *bloom.Root) *Model {
	m := &Model{
		root:    root,
		keys:    key.NewKeys(DefaultKeyMap()),
		keymap:  true,
		matcher: collection.Fuzzy,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.shape) })
	m.drawn = m.st()
	m.in = input.NewText().Clearable(true).
		StylesFunc(func(style.Scope) input.Styles { return m.drawn.Input }).
		OnChange(m.edited)
	m.list = list.New(nil).Filterable(false).HideScrollbar(true).
		Selection(list.SelectNone).
		Render(m.row).
		StylesFunc(func(style.Scope) list.Styles { return m.drawn.List }).
		OnMove(func(list.Event) tea.Cmd { m.moved = true; return m.syncPreview() }).
		OnActivate(func(e list.Event) tea.Cmd { return m.activate(e.Key) }).
		Empty("", "")
	// The query takes the keys, and the list takes the mouse.
	m.list.RowKeyMap(collection.KeyMap{})
	m.bar = help.NewBar(root).More("").
		StylesFunc(func(style.Scope) help.BarStyles { return m.drawn.Bar }).
		Annotate(m.barHint)
	m.loadDelay = loadDelayDefault
	m.spinner = feedback.NewSpinner("Searching…").
		StylesFunc(func(style.Scope) feedback.SpinnerStyles { return m.drawn.Loading })
	m.spin = m.spinner.Start
	m.syncInput()
	return m.SetID(bloom.NewID("palette"))
}

// ID returns the ID of the palette's layer.
func (m *Model) ID() bloom.ID { return m.id }

// SetID replaces the ID that [New] made for the palette's layer. The IDs of
// the palette's parts are made from it.
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.in.SetID(id.Sub("query"))
	m.list.SetID(id.Sub("list"))
	m.bar.SetID(id.Sub("keys"))
	return m
}

// Shape sets where the palette goes. The default is [Dialog].
func (m *Model) Shape(s Shape) *Model {
	m.shape = s
	m.styles.Reset()
	return m
}

// Styles sets how the palette looks, whatever the theme. It replaces the
// styles that [Model.Shape] gives.
func (m *Model) Styles(s Styles) *Model {
	m.styles.Set(s)
	return m
}

// StylesFunc sets fn to return the styles for the theme the palette is drawn
// with. It replaces the styles that [Model.Shape] gives. fn runs each time
// the palette is drawn, so cache styles that are slow to make until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

func (m *Model) st() Styles { return m.styles.On(m.root.Theme().Scope) }

// KeyMap sets the palette's keys.
func (m *Model) KeyMap(km KeyMap) *Model {
	m.keys.Set(km)
	m.syncInput()
	return m
}

// Rebind makes the palette and its query take their keys from lk, such as
// the user's keymap, by the IDs of their bindings.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.in.Rebind(lk)
	m.syncInput()
	return m
}

// km returns the palette's keys in effect. It updates the query's keys first
// if they changed.
func (m *Model) km() *KeyMap {
	if m.keys.Sync() {
		m.syncInput()
	}
	return m.keys.Get()
}

// syncInput gives the query the palette's keys that it must handle before
// its own: those that move the cursor, run, complete, and go back. The
// query's editing keys are hidden from the palette's bar, because users
// expect them anyway.
func (m *Model) syncInput() {
	km := m.keys.Get()
	m.own = map[string]bool{}
	for _, b := range key.All(km) {
		m.own[b.ID] = true
	}
	ik := input.DefaultTextKeyMap()
	ik.Submit = ik.Submit.WithDisabled(true)
	// The palette's Complete accepts the ghost text, and does more.
	ik.Accept = ik.Accept.WithDisabled(true)
	keep := ik.Clear.ID
	key.Each(&ik, func(b *key.Binding) {
		if b.ID != keep {
			*b = b.WithHidden()
		}
	})
	empty := func() bool { return m.in.Value() == "" }
	m.in.KeyMap(ik).Intercept(
		key.Do(km.Back, m.Back).When(func() bool { return empty() && len(m.stack) > 1 }),
		key.Do(km.Up, func() tea.Cmd { return m.step(-1) }),
		key.Do(km.Down, func() tea.Cmd { return m.step(1) }),
		key.Do(km.PageDown, func() tea.Cmd { return m.step(m.list.Collection().Page()) }),
		key.Do(km.PageUp, func() tea.Cmd { return m.step(-m.list.Collection().Page()) }),
		key.Do(km.Run, m.runCursor).When(m.runnable),
		key.Do(km.Complete, m.complete).When(m.completable),
		// With nothing to complete, take the key so that it doesn't move
		// the focus.
		key.Do(km.Complete.WithHidden(), func() tea.Cmd { return nil }).When(func() bool { return !m.completable() }),
	)
}

// barHint keeps the bar to the palette's own keys and the key that clears
// the query. The other keys go in the bar's tooltip.
func (m *Model) barHint(h *help.Hint) {
	closes := m.km().Close.ID
	h.Secondary = h.Secondary || (!m.own[h.ID] && h.ID != clearID)
	if h.ID == closes && len(m.stack) > 1 {
		h.Label = "back"
	}
}

// clearID is the ID of the binding that clears the query.
var clearID = input.DefaultTextKeyMap().Clear.ID

// Commands sets the program's own commands. The first page lists them before
// the keymap's actions.
func (m *Model) Commands(cmds ...Command) *Model {
	m.cmds = slices.Clone(cmds)
	return m
}

// Keymap sets whether the first page lists the actions of the keymap in
// effect, which are what [bloom.Root.Bindings] returns when the palette
// opens. The default is true.
//
// Each action is a command in the "Actions" group, with its binding's ID,
// label and key. Its detail is where the binding is from, which is its ID up
// to the first dot, such as "File" for "file.delete".
func (m *Model) Keymap(show bool) *Model { m.keymap = show; return m }

// Annotate sets fn to fill in what a binding doesn't say itself, such as
// whether it can run (see [help.Bar.Annotate]). fn is called for each
// binding the palette lists as an action. Give the help petal's bar and
// overlay the same function, so they agree.
//
// Setting [key.Binding.Hidden] leaves a binding out of everything that fn is
// given to. To leave one out of the palette alone, give the palette its own
// function. An example is the keys that move through a list, which users
// expect anyway.
func (m *Model) Annotate(fn func(h *help.Hint)) *Model { m.annotate = fn; return m }

// Mode adds a mode to the first page: a page that opens when prefix is typed
// at the start of the query. For example, ":" could go to a line, and "@"
// could find a symbol. page is called when the mode opens, and the page's
// commands are matched to what's typed after the prefix. name is what the
// palette calls the mode when it lists the modes, such as "go to". Backspace
// with nothing typed after the prefix leaves the mode.
//
// A second mode with the same prefix replaces the first. An empty prefix or
// a nil page is ignored.
func (m *Model) Mode(prefix, name string, page func() Page) *Model {
	if prefix == "" || page == nil {
		return m
	}
	m.modes = slices.DeleteFunc(m.modes, func(md mode) bool { return md.prefix == prefix })
	m.modes = append(m.modes, mode{prefix: prefix, name: name, page: page})
	return m
}

// Matcher sets how the query matches the commands' titles. The default is
// [collection.Fuzzy]. Use [collection.Contains], or a matcher of the
// program's own, to match another way. The commands with the best matches
// are listed first.
func (m *Model) Matcher(fn collection.Matcher) *Model {
	if fn == nil {
		fn = collection.Fuzzy
	}
	m.matcher = fn
	return m
}

// Recent sets how many recent commands the palette keeps. Those are the
// commands last run from the first page, and it lists them first, under a
// heading, while nothing is typed. Zero, the default, keeps none.
func (m *Model) Recent(n int) *Model {
	m.keep = max(n, 0)
	m.recent = m.recent[:min(len(m.recent), m.keep)]
	return m
}

// SetRecent sets the IDs of the recent commands, latest first, for example
// those saved the last time the program ran. Call [Model.Recent] first,
// because it keeps only as many as that allows. An ID that no command has
// when the first page opens isn't listed.
func (m *Model) SetRecent(ids ...string) *Model {
	m.recent = slices.Clone(ids[:min(len(ids), m.keep)])
	return m
}

// RecentIDs returns the IDs of the recent commands, latest first.
func (m *Model) RecentIDs() []string { return slices.Clone(m.recent) }

// OnRun sets fn to run when the palette runs a command, after the command's
// own Run. Use it, for example, to record what the user did.
func (m *Model) OnRun(fn func(Command) tea.Cmd) *Model { m.onRun = fn; return m }

// IsOpen reports whether the palette is open.
func (m *Model) IsOpen() bool { return len(m.stack) > 0 }

// Query returns what's typed on the top page, without a mode's prefix.
func (m *Model) Query() string { return m.in.Value() }

// Page returns the title of the top page, or "" for the first page.
func (m *Model) Page() string {
	if lv := m.top(); lv != nil {
		return lv.page.Title
	}
	return ""
}

// top returns the top page, or nil while the palette is closed.
func (m *Model) top() *level {
	if len(m.stack) == 0 {
		return nil
	}
	return m.stack[len(m.stack)-1]
}

// Open opens the palette on its first page, with the query empty. The page
// lists the commands, and the bindings in effect in the frame on screen when
// it opens. Open does nothing if the palette is already open.
func (m *Model) Open() tea.Cmd {
	if m.IsOpen() {
		return nil
	}
	m.start()
	m.stack = []*level{m.firstPage()}
	return m.show()
}

// OpenMode opens the palette in the mode with the given prefix (see
// [Model.Mode]), over its first page, with query typed after the prefix. It
// does nothing if the palette is already open, or if no mode has the prefix.
func (m *Model) OpenMode(prefix, query string) tea.Cmd {
	if m.IsOpen() {
		return nil
	}
	i := slices.IndexFunc(m.modes, func(md mode) bool { return md.prefix == prefix })
	if i < 0 {
		return nil
	}
	m.start()
	m.stack = []*level{m.firstPage()}
	return m.openMode(m.modes[i], query)
}

// OpenPage opens the palette on p alone, without the first page under it.
// Use it, for example, for a list of themes that has its own key. Going
// back from p closes the palette. OpenPage does nothing if the palette is
// already open.
func (m *Model) OpenPage(p Page) tea.Cmd {
	if m.IsOpen() {
		return nil
	}
	m.start()
	return m.push(p, "", "")
}

// start prepares the palette to open. It reads the bindings in effect, and
// empties and focuses the query.
func (m *Model) start() {
	m.acts = m.actions()
	m.in.SetValue("")
	m.in.Focus()
}

// show fills the palette with the rows of the top page for the query, puts
// the cursor on its starting row, and starts the page's load.
func (m *Model) show() tea.Cmd {
	lv := m.top()
	m.in.Placeholder(m.placeholder(lv))
	load := m.request(true)
	m.rebuild()
	m.previewed = ""
	m.home()
	return tea.Batch(load, m.syncPreview())
}

// placeholder returns what the query shows on the page lv while it's empty.
func (m *Model) placeholder(lv *level) string {
	switch {
	case lv.page.Placeholder != "":
		return lv.page.Placeholder
	case lv.first:
		return m.st().Placeholder
	}
	return m.st().PagePlaceholder
}

// firstPage returns the first page. It has the program's commands, then the
// keymap's actions, and the recent commands among them.
func (m *Model) firstPage() *level {
	cmds := slices.Clone(m.cmds)
	if m.keymap {
		cmds = append(cmds, m.acts...)
	}
	lv := &level{first: true, cmds: cmds, page: Page{Commands: cmds}}
	for _, id := range m.recent {
		if i := slices.IndexFunc(cmds, func(c Command) bool { return c.ID == id }); i >= 0 {
			lv.recent = append(lv.recent, i)
		}
	}
	return lv
}

// Actions returns the actions of the keymap in effect in the frame on
// screen, as the first page lists them (see [Model.Keymap]). It leaves out
// an action if one of the program's own commands has its ID. Use it, for
// example, for a mode that lists only the actions:
//
//	m.palette.Mode(">", "actions", func() palette.Page {
//		return palette.Page{Title: "Actions", Commands: m.palette.Actions()}
//	})
//
// While the palette is open, the actions are those that were in effect in
// the frame under it when it opened.
func (m *Model) Actions() []Command {
	if m.IsOpen() {
		return slices.Clone(m.acts)
	}
	return m.actions()
}

// actions returns the bindings in effect as commands. It leaves out the
// palette's own bindings, those that help leaves out, and those with the ID
// of one of the program's commands.
func (m *Model) actions() []Command {
	m.km()
	seen := maps.Clone(m.own)
	for _, c := range m.cmds {
		seen[c.ID] = true
	}
	group := m.st().Actions
	var out []Command
	for _, s := range m.root.Bindings() {
		for _, b := range s.Bindings {
			if seen[b.ID] {
				continue
			}
			h, ok := help.HintOf(b, s.ID, m.annotate)
			if !ok {
				continue
			}
			id := b.ID
			seen[id] = true
			out = append(out, Command{
				ID:      id,
				Title:   capital.First(h.Label),
				Detail:  category(id),
				Group:   group,
				Binding: h.Binding,
				Status:  h.Status,
				Why:     h.Why,
				Run:     func() tea.Cmd { return m.root.RunNext(id) },
			})
		}
	}
	return out
}

// category returns where the binding with the given id is from, which is the
// ID up to its first dot, such as "File" for "file.delete".
func category(id string) string {
	name, _, ok := strings.Cut(id, ".")
	if !ok {
		return ""
	}
	return capital.First(name)
}

// Close closes the palette, and reverts what its pages previewed.
func (m *Model) Close() tea.Cmd {
	if !m.IsOpen() {
		return nil
	}
	revert := m.unwind(0)
	m.close()
	return revert
}

// close closes the palette and stops what's loading. It doesn't
// revert previews.
func (m *Model) close() {
	m.cancelLoad()
	m.stack, m.acts, m.previewed = nil, nil, ""
	m.in.Blur()
}

// unwind closes the pages above the first n, from the top down, and reverts
// what each previewed.
func (m *Model) unwind(n int) tea.Cmd {
	var cmds []tea.Cmd
	for len(m.stack) > n {
		lv := m.top()
		m.stack = m.stack[:len(m.stack)-1]
		if lv.tried && lv.page.Revert != nil {
			cmds = append(cmds, lv.page.Revert())
		}
	}
	return tea.Sequence(cmds...)
}

// Toggle opens the palette, or closes it if it's open.
func (m *Model) Toggle() tea.Cmd {
	if m.IsOpen() {
		return m.Close()
	}
	return m.Open()
}

// Back goes back to the page under the top one. It reverts what the top page
// previewed, and restores what was typed on the page under it. If there is
// only one page, it closes the palette.
func (m *Model) Back() tea.Cmd {
	if len(m.stack) <= 1 {
		return m.Close()
	}
	return m.backTo(len(m.stack) - 1)
}

// backTo goes back to page n, counted from 1 at the bottom. It does nothing
// if that page is already on top.
func (m *Model) backTo(n int) tea.Cmd {
	if n >= len(m.stack) {
		return nil
	}
	revert := m.unwind(n)
	m.in.SetValue(m.top().query)
	return tea.Sequence(revert, m.show())
}

// push opens p on top with query typed. prefix is the mode's prefix, or ""
// for a command's page.
func (m *Model) push(p Page, prefix, query string) tea.Cmd {
	if under := m.top(); under != nil {
		under.query = m.in.Value()
	}
	m.stack = append(m.stack, &level{page: p, prefix: prefix, cmds: slices.Clone(p.Commands)})
	m.in.SetValue(query)
	return m.show()
}

// openMode opens md over the first page, with query typed after its
// prefix. It empties the first page's query, so going back finds nothing
// typed there.
func (m *Model) openMode(md mode, query string) tea.Cmd {
	m.in.SetValue("")
	return m.push(md.page(), md.prefix, query)
}

// edited runs when the user changes the query. On the first page, a query
// that starts with a mode's prefix opens the mode. Otherwise the commands
// are matched to the query, and the page's load is asked for.
func (m *Model) edited(input.ChangeMsg) tea.Cmd {
	lv := m.top()
	if lv == nil {
		return nil
	}
	if lv.first {
		for _, md := range m.modes {
			if rest, ok := strings.CutPrefix(m.in.Value(), md.prefix); ok {
				return m.openMode(md, rest)
			}
		}
	}
	return m.match("")
}

// match matches the commands of the top page to the query, and asks for the
// page's load. The cursor goes to the row with key keep, or to the page's
// starting row if there is no such row.
func (m *Model) match(keep string) tea.Cmd {
	load := m.request(false)
	m.rebuild()
	if keep != "" && m.list.SetCursor(keep) {
		m.moved = true
	} else {
		m.home()
	}
	return tea.Batch(load, m.syncPreview())
}

// completed reports whether the query is all of the title of c.
func (m *Model) completed(c *Command) bool { return strings.EqualFold(m.in.Value(), c.Title) }

// completion returns the title that [KeyMap] Complete would type, which is
// the title of the command under the cursor. It returns "" if the whole
// title is typed already. It also returns "" for a command loaded for the
// query, because typing its title would load other commands in its place.
func (m *Model) completion() string {
	i := m.index(m.cursor())
	if i < 0 || i >= len(m.top().page.Commands) || m.completed(&m.top().cmds[i]) {
		return ""
	}
	return m.top().cmds[i].Title
}

// completable reports whether [KeyMap] Complete has something to do: a title
// to type, or a page to open once the whole title is typed.
func (m *Model) completable() bool {
	c := m.command(m.cursor())
	return m.completion() != "" || c != nil && m.completed(c) && c.Page != nil && c.runs()
}

// complete types the title of the command under the cursor, and keeps the
// cursor on that command. If the whole title is typed already, it opens the
// command's page. Call it only when completable reports true.
func (m *Model) complete() tea.Cmd {
	k := m.cursor()
	if title := m.completion(); title != "" {
		m.in.SetValue(title)
		return m.match(k)
	}
	return m.activate(k)
}

// ghost returns the query followed by the rest of the completion, for the
// query's ghost text. It returns "" unless the completion starts with the
// query, ignoring case.
func (m *Model) ghost() string {
	q, title := m.in.Value(), m.completion()
	if q == "" || len(title) <= len(q) || !strings.EqualFold(title[:len(q)], q) {
		return ""
	}
	return q + title[len(q):]
}

// switchMode goes to the mode with the given prefix, or to the first page
// for "", and keeps what's typed. It works from the first page and from
// another mode.
func (m *Model) switchMode(prefix string) tea.Cmd {
	lv, q := m.top(), m.in.Value()
	if lv == nil || lv.prefix == prefix {
		return nil
	}
	revert := m.unwind(1)
	if i := slices.IndexFunc(m.modes, func(md mode) bool { return md.prefix == prefix }); i >= 0 {
		return tea.Sequence(revert, m.openMode(m.modes[i], q))
	}
	m.in.SetValue(q)
	return tea.Sequence(revert, m.show())
}

// Update handles the palette's own messages, and reports whether it used
// msg. They are the commands its pages load, and while it's open, text
// the terminal pastes into the query. f is the frame on screen. Pass it
// every message.
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if cmd, ok := m.updateLoad(msg); ok {
		return cmd, true
	}
	if m.IsOpen() {
		return m.in.Update(msg, f)
	}
	return nil, false
}

// step moves the cursor by n rows.
func (m *Model) step(n int) tea.Cmd {
	return m.list.Collection().Step(n)
}

// runnable reports whether there's a command under the cursor for [KeyMap]
// Run to take.
func (m *Model) runnable() bool { return m.command(m.cursor()) != nil }

// runCursor runs the command under the cursor, or opens its page.
func (m *Model) runCursor() tea.Cmd { return m.activate(m.cursor()) }

// activate runs the command whose row has key k, or opens its page. It does
// nothing for a command that can't run, whose row says why.
//
// What the command's own page previewed isn't reverted, because the command
// decides what happens to it. Previews of the pages under it are reverted
// before the command's messages arrive.
func (m *Model) activate(k string) tea.Cmd {
	c := m.command(k)
	if c == nil || !c.runs() {
		return nil
	}
	if c.Page != nil {
		return m.push(c.Page(), "", "")
	}
	if m.top().first {
		m.remember(c.ID)
	}
	cmd := *c
	m.stack = m.stack[:len(m.stack)-1]
	revert := m.unwind(0)
	m.close()
	var cmds []tea.Cmd
	if cmd.Run != nil {
		cmds = append(cmds, cmd.Run())
	}
	if m.onRun != nil {
		cmds = append(cmds, m.onRun(cmd))
	}
	return tea.Sequence(revert, tea.Batch(cmds...))
}

// remember puts id first in the recent commands.
func (m *Model) remember(id string) {
	if m.keep == 0 || id == "" {
		return
	}
	m.recent = slices.DeleteFunc(m.recent, func(r string) bool { return r == id })
	m.recent = slices.Insert(m.recent, 0, id)
	m.recent = m.recent[:min(len(m.recent), m.keep)]
}

// syncPreview previews the command under the cursor, if the cursor has moved
// to another command since the last preview and the command has one.
func (m *Model) syncPreview() tea.Cmd {
	lv := m.top()
	k := m.cursor()
	if lv == nil || k == m.previewed {
		return nil
	}
	c := m.command(k)
	if c == nil || c.Preview == nil || !c.runs() {
		return nil
	}
	m.previewed = k
	lv.tried = true
	return c.Preview()
}

// Handlers returns the handler for [KeyMap] Open, which opens the palette.
// Use it when [Model.Attach] doesn't fit, on a node of the app's own. Put it
// on the app's outermost node, so that it works wherever the focus is.
func (m *Model) Handlers() []key.Handler {
	return []key.Handler{key.Do(m.km().Open, m.Open).When(func() bool { return !m.IsOpen() })}
}

// Attach returns page with the palette over it while the palette is
// open, and with [KeyMap] Open bound to open it from anywhere in page.
// Wrap the app's whole layout, including its own layers, so the palette
// goes over them:
//
//	return m.palette.Attach(bloom.Overlay(page, dialogs...))
func (m *Model) Attach(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(bloom.Context) bloom.Child {
		var layers []bloom.LayerNode
		if m.IsOpen() {
			layers = append(layers, m.Layer())
		}
		return bloom.Overlay(page, layers...).Keys(m.Handlers()...)
	})
}

// clickOutside closes the palette for a click outside it.
func (m *Model) clickOutside() tea.Cmd {
	if !m.IsOpen() {
		return on.Pass
	}
	return m.Close()
}

// loadDelayDefault is how long typing pauses before a page loads,
// by default.
const loadDelayDefault = 120 * time.Millisecond
