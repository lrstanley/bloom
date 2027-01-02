// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"fmt"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/internal/unfold"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// GoMsg says that the user went to another page. The sidebar sends it when
// [Sidebar.OnGo] isn't set.
type GoMsg[T comparable] struct {
	// ID is the ID of the [Sidebar].
	ID bloom.ID
	// Value is the value of the page's item.
	Value T
}

// Sidebar lists the pages of a program down its side. Make one with [New].
type Sidebar[T comparable] struct {
	id       bloom.ID
	sections []Section[T]
	title    struct{ icon, text string }
	look     Look
	box      Frame
	tone     style.Tone
	styles   styled.Styles[Styles]
	keys     key.Keys[KeyMap]
	lookup   key.Lookup // the user's keys, for those of the items, or nil
	onGo     func(GoMsg[T]) tea.Cmd

	value         T     // the current page
	cursor        at[T] // the row that the keys are on
	chosen, moved bool  // whether there is a current page, and a cursor apart from it
	folds         map[T]*unfold.Fold
	parts         map[string]*fold // by the key of the section
	single, loose bool
	filter        filter[T]

	header, footer Draw
	onContext      func(ContextMsg[T]) tea.Cmd

	focus    *bloom.Focus
	focused  bool
	hover    bloom.ID
	scrolled bool // the wheel moved the items, so the cursor can be out of sight
	offset   int  // the first item shown, if scrolled

	menu   *menu.Model // what's under a branch of the rail
	menuAt at[T]       // the row that opened it last

	size size
	peek peek

	scope  style.Scope         // what the items were last drawn on
	frame  func() *bloom.Frame // the frame on screen, as of the last layout
	ctx    bloom.Context       // of the last layout, to measure with
	method ansi.Method         // how the terminal measures text, as of then
	now    func() time.Time
}

// New returns a sidebar of sections, in the [Bar] look with a [Divided] frame. No page is the current one until
// [Sidebar.SetValue] or the user picks it.
func New[T comparable](sections ...Section[T]) *Sidebar[T] {
	s := &Sidebar[T]{
		tone:  style.Primary,
		keys:  key.NewKeys(DefaultKeyMap()),
		folds: map[T]*unfold.Fold{},
		parts: map[string]*fold{},
		menu:  menu.New().Side(bloom.Right, bloom.Start),
		size:  size{start: 26, least: 16, page: 48},
		scope: style.Default().Scope,
		now:   time.Now,
	}
	s.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, s.look, s.box, s.tone) })
	s.initFilter()
	return s.SetID(bloom.NewID("sidebar")).SetSections(sections...)
}

// ID returns the sidebar's ID. It's the ID of its node in the frame, which takes focus.
func (s *Sidebar[T]) ID() bloom.ID { return s.id }

// SetID replaces the ID that [New] made.
func (s *Sidebar[T]) SetID(id bloom.ID) *Sidebar[T] {
	s.id = id
	s.menu.SetID(id.Sub("menu"))
	s.filter.in.SetID(id.Sub("filter"))
	return s
}

// ItemID returns the ID of the node of the item with value v, for example to point a tour
// at it.
func (s *Sidebar[T]) ItemID(v T) bloom.ID { return s.id.Sub("item").Sub(fmt.Sprint(v)) }

// SetSections replaces the sections. The current page stays as it is, and so do the
// branches that are in both, and the sections with the same title. To change a single item, such as its badge, use
// [Sidebar.Item].
func (s *Sidebar[T]) SetSections(sections ...Section[T]) *Sidebar[T] {
	s.sections = slices.Clone(sections)
	folds := map[T]*unfold.Fold{}
	parts := map[string]*fold{}
	for i := range s.sections {
		sec := &s.sections[i]
		sec.Items, sec.key = cloneItems(sec.Items), sectionKey(sec.Title, i)
		sec.Foldable = sec.Foldable && sec.Title != "" // there's nothing to click
		p, ok := s.parts[sec.key]
		if !ok {
			p = &fold{fold: unfold.Rest(!sec.Closed)}
		}
		parts[sec.key] = p
	}
	s.parts = parts
	s.each(func(it *Item[T], _ []*Item[T]) bool {
		if it.branch() {
			fold, ok := s.folds[it.Value]
			if !ok {
				rest := unfold.Rest(it.Open)
				fold = &rest
			}
			folds[it.Value] = fold
		}
		return true
	})
	s.folds = folds
	s.match()
	if s.menu.IsOpen() {
		s.menu.SetItems(s.listed(s.menuAt)...) // without any, it closes
	}
	return s
}

// Sections returns the sections, from the top. Don't change them: use [Sidebar.Item] or
// [Sidebar.SetSections].
func (s *Sidebar[T]) Sections() []Section[T] { return slices.Clone(s.sections) }

// Item returns the item with value v, or nil if there is none. Change it in place, for
// example to set its badge. To change what's under it, or its value, use
// [Sidebar.SetSections].
func (s *Sidebar[T]) Item(v T) *Item[T] { it, _ := s.find(v); return it }

// each calls fn with every item, and with the branches it's in, until fn returns false.
func (s *Sidebar[T]) each(fn func(it *Item[T], in []*Item[T]) bool) {
	for i := range s.sections {
		if !walk(s.sections[i].Items, nil, fn) {
			return
		}
	}
}

// find returns the item with value v, and the branches it's in from the top.
func (s *Sidebar[T]) find(v T) (found *Item[T], in []*Item[T]) {
	s.each(func(it *Item[T], over []*Item[T]) bool {
		if it.Value == v {
			found, in = it, over
		}
		return found == nil
	})
	return found, in
}

// Title sets what's at the top of the sidebar, such as the name of the program. The rail
// shows icon, or the first letter of text. A sidebar that's very short leaves it out.
func (s *Sidebar[T]) Title(icon, text string) *Sidebar[T] {
	s.title.icon, s.title.text = icon, text
	return s
}

// Look sets how the current page is marked. The default is [Bar].
func (s *Sidebar[T]) Look(l Look) *Sidebar[T] { s.look = l; return s.restyle() }

// Frame sets what sets the sidebar apart from the page. The default is [Divided].
func (s *Sidebar[T]) Frame(f Frame) *Sidebar[T] { s.box = f; return s.restyle() }

// Tone sets the tone of the current page and the title. The default is [style.Primary].
func (s *Sidebar[T]) Tone(t style.Tone) *Sidebar[T] { s.tone = t; return s.restyle() }

func (s *Sidebar[T]) restyle() *Sidebar[T] { s.styles.Reset(); return s }

// Styles sets how the sidebar looks, whatever the theme. It replaces the styles that
// [Sidebar.Look], [Sidebar.Frame] and [Sidebar.Tone] give.
func (s *Sidebar[T]) Styles(st Styles) *Sidebar[T] { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles for the theme and layer the sidebar is drawn on
// (see [bloom.Context.Theme]). It replaces the styles that [Sidebar.Look],
// [Sidebar.Frame] and [Sidebar.Tone] give. fn runs each time the sidebar is drawn, so cache styles that are
// slow to make until what they're made from changes (see [style.Memo]).
func (s *Sidebar[T]) StylesFunc(fn func(sc style.Scope) Styles) *Sidebar[T] {
	s.styles.Func(fn)
	return s
}

// Menu returns the menu that lists what's under a branch of the rail. Use it to set how
// the menu looks. The sidebar sets its items.
func (s *Sidebar[T]) Menu() *menu.Model { return s.menu }

// KeyMap sets the keys the sidebar handles.
func (s *Sidebar[T]) KeyMap(km KeyMap) *Sidebar[T] { s.keys.Set(km); return s }

// Rebind makes the sidebar take its keys, and those of its menu, from lk, such as the
// user's keymap, by the IDs of its [KeyMap] and of each [Item.Key].
func (s *Sidebar[T]) Rebind(lk key.Lookup) *Sidebar[T] {
	s.lookup = lk
	s.keys.Use(lk)
	s.menu.Rebind(lk)
	s.filter.in.Rebind(lk)
	return s
}

// OnGo sets fn to run when the user goes to another page. Without it, the sidebar sends a
// [GoMsg]. The page is the current one by then. To stay on the old one, for example while
// it has changes that aren't saved, call [Sidebar.SetValue] with it.
func (s *Sidebar[T]) OnGo(fn func(GoMsg[T]) tea.Cmd) *Sidebar[T] { s.onGo = fn; return s }

// OnResize sets fn to run when the sidebar's size changes. Without it, the sidebar sends a
// [ResizeMsg].
func (s *Sidebar[T]) OnResize(fn func(ResizeMsg) tea.Cmd) *Sidebar[T] { s.size.changed = fn; return s }

// FocusFrom makes the sidebar take focus from f, the model's focus. It's one stop for the
// tab key, and the arrows move between its items.
//
// Without FocusFrom, the sidebar keeps its own focus, which only [Sidebar.Focus] and
// [Sidebar.Blur] change.
func (s *Sidebar[T]) FocusFrom(f *bloom.Focus) *Sidebar[T] {
	s.focus = f
	s.menu.FocusFrom(f)
	return s
}

// Focus focuses the sidebar, on the item that had the focus last, or the current page.
func (s *Sidebar[T]) Focus() tea.Cmd {
	if s.focus != nil {
		s.focus.Set(s.id)
	}
	s.focused = true
	if s.filter.typed {
		return s.filter.in.Focus()
	}
	return nil
}

// Blur removes the focus from the sidebar.
func (s *Sidebar[T]) Blur() {
	if s.focus != nil && s.focus.Is(s.id) {
		s.focus.Clear()
	}
	s.focused = false
	if s.focus == nil {
		s.filter.in.Blur()
	}
}

// Focused reports whether the sidebar has focus.
func (s *Sidebar[T]) Focused() bool {
	if s.focus != nil {
		return s.focus.Is(s.id)
	}
	return s.focused
}

// Value returns the current page, or the zero value before there is one.
func (s *Sidebar[T]) Value() T { return s.value }

// SetValue makes v the current page, and opens the branches it's in. It doesn't run
// [Sidebar.OnGo]. It reports whether the sidebar has an item for v. Without one, no item
// is marked.
func (s *Sidebar[T]) SetValue(v T) bool {
	it, in := s.find(v)
	if s.chosen && v == s.value {
		return it != nil // a branch that the user closed stays closed
	}
	s.choose(v)
	if it == nil {
		return false
	}
	s.reveal(it, in, style.Transition{})
	return true
}

// reveal opens what an item is in: the branches in, and the section.
func (s *Sidebar[T]) reveal(it *Item[T], in []*Item[T], tr style.Transition) tea.Cmd {
	var cmds []tea.Cmd
	for _, b := range in {
		cmds = append(cmds, s.fold(b.Value, true, tr))
	}
	if len(in) > 0 {
		it = in[0]
	}
	for i := range s.sections {
		sec := &s.sections[i]
		if !slices.Contains(refs(sec.Items), it) {
			continue
		}
		if _, hidden, _ := s.cut(sec, false); slices.Contains(hidden, it) {
			s.parts[sec.key].all = true
		}
		cmds = append(cmds, s.openSection(sec, true, tr))
		break
	}
	return tea.Batch(cmds...)
}

// choose makes v the current page, with the cursor on it.
func (s *Sidebar[T]) choose(v T) {
	s.value, s.chosen = v, true
	s.moved, s.scrolled = false, false
}

// Go goes to page v, as a click on it does, and runs [Sidebar.OnGo]. For an action, it runs
// [Item.Run]. It does nothing if v is the current page, or an item that's neither or is
// disabled.
func (s *Sidebar[T]) Go(v T) tea.Cmd {
	it, in := s.find(v)
	if it == nil || it.Disabled || !it.page() && !it.runs() {
		return nil
	}
	cmds := []tea.Cmd{s.ClearFilter(), s.closePeek(), s.menu.Close()}
	if it.runs() {
		return tea.Batch(append(cmds, it.Run())...)
	}
	if s.chosen && v == s.value {
		return tea.Batch(cmds...)
	}
	s.choose(v)
	cmds = append(cmds, s.reveal(it, in, s.styles.Get().Fold))
	msg := GoMsg[T]{ID: s.id, Value: v}
	if s.onGo != nil {
		return tea.Batch(append(cmds, s.onGo(msg))...)
	}
	return tea.Batch(append(cmds, func() tea.Msg { return msg })...)
}

// Next goes to the page after the current one, and around at the end. It skips the
// disabled ones, and opens the branch that the page is in.
func (s *Sidebar[T]) Next() tea.Cmd { return s.around(1) }

// Prev goes to the page before the current one, and around at the start.
func (s *Sidebar[T]) Prev() tea.Cmd { return s.around(-1) }

func (s *Sidebar[T]) around(by int) tea.Cmd {
	var pages []T
	s.each(func(it *Item[T], _ []*Item[T]) bool {
		if it.page() && (!it.Disabled || it.Value == s.value) {
			pages = append(pages, it.Value)
		}
		return true
	})
	if len(pages) == 0 {
		return nil
	}
	i := -1
	if s.chosen {
		i = slices.Index(pages, s.value)
	}
	if i < 0 && by < 0 {
		i = 0
	}
	return s.Go(pages[(i+by+len(pages))%len(pages)])
}

// IsOpen reports whether branch v is open.
func (s *Sidebar[T]) IsOpen(v T) bool { f := s.folds[v]; return f != nil && f.Shown() }

// Expand opens branch v, and returns the command that draws its animation.
func (s *Sidebar[T]) Expand(v T) tea.Cmd { return s.fold(v, true, s.styles.Get().Fold) }

// Collapse closes branch v. If the current page is in it, the branch is marked in its
// place.
func (s *Sidebar[T]) Collapse(v T) tea.Cmd { return s.fold(v, false, s.styles.Get().Fold) }

// Toggle opens branch v, or closes it if it's open.
func (s *Sidebar[T]) Toggle(v T) tea.Cmd { return s.fold(v, !s.IsOpen(v), s.styles.Get().Fold) }

func (s *Sidebar[T]) fold(v T, open bool, tr style.Transition) tea.Cmd {
	f := s.folds[v]
	if f == nil {
		return nil
	}
	now := s.now()
	cmds := []tea.Cmd{f.Set(open, tr, now)}
	if open && s.single {
		for _, other := range s.siblings(v) {
			cmds = append(cmds, s.folds[other].Set(false, tr, now))
		}
	}
	return tea.Batch(cmds...)
}

// Update closes the menu of the rail when its branch leaves the screen, or when the focus
// moves (see [Sidebar.FocusFrom]). f is the frame on screen. It reports whether it used
// msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. Update ignores key
// presses, which reach the sidebar through the Root, or through [Sidebar.HandleKey].
func (s *Sidebar[T]) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	cmd, used := s.menu.Update(msg, f)
	if s.filter.typed && s.Focused() && !used {
		cmd, used = s.filter.in.Update(msg, f) // what the terminal pastes
	}
	if _, ok := msg.(tea.WindowSizeMsg); ok && s.menu.IsOpen() {
		// f is still the frame before the resize, which the branch can have left.
		cmd = tea.Batch(cmd, redraw.After(0))
	}
	return cmd, used
}

// HandleKey gives k to the open menu, or to the sidebar, and reports whether one of them
// used it. Some keys work wherever the focus is. f is the frame on screen.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], the Root gives
// keys to the bindings on the sidebar's nodes.
func (s *Sidebar[T]) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if f != nil {
		s.frame = func() *bloom.Frame { return f }
	}
	if cmd, used := s.menu.HandleKey(k, f); used {
		return cmd, true
	}
	if s.Focused() {
		if s.filter.typed {
			if cmd, used := s.filter.in.HandleKey(k, f); used {
				return cmd, true
			}
		}
		r, ok := s.current()
		if cmd, used := key.Run(k, s.focusedKeys(&r, ok)...); used {
			return cmd, true
		}
	}
	return key.Run(k, s.anywhereKeys()...)
}

// hold is a drag of the edge.
type hold struct {
	on, sent bool
	was      extent // before it began
}

// size is how wide a [Sidebar] is, and what limits that.
type size struct {
	start       int  // the width until something changes it
	least, most int  // most is 0 for no limit
	page        int  // the fewest cells for the page before the sidebar folds
	narrow      bool // it was last given less than least, without [Sidebar.Beside]

	at      extent
	handle  handle.Handle
	dragged hold

	glide redraw.Glide // of how many cells are drawn

	changed func(ResizeMsg) tea.Cmd
}
