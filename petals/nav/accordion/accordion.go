// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// ToggleMsg says that the user opened or closed a section. The accordion sends it
// when [Accordion.OnToggle] isn't set. The sections that close because another opened
// (see [Accordion.Single]) have no message.
type ToggleMsg struct {
	// ID is the ID of the [Accordion].
	ID bloom.ID
	// Section is the section, and Open is whether it's open now.
	Section *Section
	Open    bool
}

// Accordion is a column of sections that fold open and shut. Make one with [New].
type Accordion struct {
	id       bloom.ID
	sections []*Section
	single   bool
	look     Look
	boxes    Boxes
	tone     style.Tone
	styles   styled.Styles[Styles]
	keys     key.Keys[KeyMap]
	onToggle func(ToggleMsg) tea.Cmd

	focus *bloom.Focus
	frame func() *bloom.Frame // the frame on screen, as of the last layout
	// Without the model's focus, focused is whether the accordion has focus, and at is
	// the section whose header does.
	focused bool
	at      *Section

	now func() time.Time
}

// New returns an accordion of sections, in the [Ruled] look. Any number of them can
// be open.
func New(sections ...*Section) *Accordion {
	a := &Accordion{
		id:   bloom.NewID("accordion"),
		tone: style.Primary,
		keys: key.NewKeys(DefaultKeyMap()),
		now:  time.Now,
	}
	a.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, a.look, a.tone) })
	return a.SetSections(sections...)
}

// ID returns the accordion's ID, which is the ID of the node around its sections. The
// headers take the focus, each by the ID of its section.
func (a *Accordion) ID() bloom.ID { return a.id }

// SetID replaces the ID that [New] made.
func (a *Accordion) SetID(id bloom.ID) *Accordion { a.id = id; return a }

// SetSections replaces the sections. Those that stay are as open as they were.
func (a *Accordion) SetSections(sections ...*Section) *Accordion {
	for _, s := range a.sections {
		s.of = nil
	}
	a.sections = slices.Clone(sections)
	for _, s := range a.sections {
		s.of = a
	}
	if a.at != nil && a.at.of != a {
		a.at = nil
	}
	return a.Single(a.single)
}

// Sections returns the sections, from the top.
func (a *Accordion) Sections() []*Section { return slices.Clone(a.sections) }

// Single sets whether only one section can be open at a time. Opening one then closes
// the others. The one that's open can be closed. If several are open, all but the
// first of them close at once. The default is false.
func (a *Accordion) Single(on bool) *Accordion {
	a.single = on
	if on {
		if i := slices.IndexFunc(a.sections, (*Section).IsOpen); i >= 0 {
			a.sections[i].Opened(true) // which closes the others
		}
	}
	return a
}

// Look sets how the sections are drawn. The default is [Ruled].
func (a *Accordion) Look(l Look) *Accordion { a.look = l; return a.restyle() }

// Boxes sets whether the sections of a [Boxed] or [Titled] accordion share one box, or
// have one each. The other looks have no boxes. The default is [Joined].
func (a *Accordion) Boxes(b Boxes) *Accordion { a.boxes = b; return a }

// Tone sets the tone of the header with the focus. The default is [style.Primary].
func (a *Accordion) Tone(t style.Tone) *Accordion { a.tone = t; return a.restyle() }

func (a *Accordion) restyle() *Accordion { a.styles.Reset(); return a }

// Styles sets how the accordion looks, whatever the theme. It replaces the styles
// that [Accordion.Look] and [Accordion.Tone] give.
func (a *Accordion) Styles(s Styles) *Accordion { a.styles.Set(s); return a }

// StylesFunc sets fn to return the styles for the theme and layer the accordion is
// drawn on (see [bloom.Context.Theme]). It replaces the styles that [Accordion.Look]
// and [Accordion.Tone] give. fn runs each time the accordion is drawn, so cache
// styles that are slow to make until what they're made from changes (see
// [style.Memo]).
func (a *Accordion) StylesFunc(fn func(sc style.Scope) Styles) *Accordion {
	a.styles.Func(fn)
	return a
}

// KeyMap sets the keys the accordion handles.
func (a *Accordion) KeyMap(km KeyMap) *Accordion { a.keys.Set(km); return a }

// Rebind makes the accordion take its keys from lk, such as the user's keymap, by the
// IDs of its [KeyMap].
func (a *Accordion) Rebind(lk key.Lookup) *Accordion { a.keys.Use(lk); return a }

// OnToggle sets fn to run when the user opens or closes a section, for example to
// read what's in it the first time. Without it, the accordion sends a [ToggleMsg].
func (a *Accordion) OnToggle(fn func(ToggleMsg) tea.Cmd) *Accordion { a.onToggle = fn; return a }

// OpenAll opens every section but the disabled ones, unless the accordion is
// [Accordion.Single]. It doesn't run [Accordion.OnToggle].
func (a *Accordion) OpenAll() tea.Cmd {
	if a.single {
		return nil
	}
	return a.each((*Section).Open)
}

// CloseAll closes every section but the disabled ones. It doesn't run
// [Accordion.OnToggle].
func (a *Accordion) CloseAll() tea.Cmd { return a.each((*Section).Close) }

func (a *Accordion) each(fn func(*Section) tea.Cmd) tea.Cmd {
	var cmds []tea.Cmd
	for _, s := range a.sections {
		if !s.disabled {
			cmds = append(cmds, fn(s))
		}
	}
	return tea.Batch(cmds...)
}

// FocusFrom makes the headers take focus from f, the model's focus. Each is a stop for
// the tab key.
//
// Without FocusFrom, the accordion keeps its own focus, which only [Accordion.Focus]
// and [Accordion.Blur] change, and which never goes into a body.
func (a *Accordion) FocusFrom(f *bloom.Focus) *Accordion { a.focus = f; return a }

// Focus focuses the first header that isn't disabled, unless one has focus.
func (a *Accordion) Focus() tea.Cmd {
	if a.Focused() {
		return nil
	}
	i := slices.IndexFunc(a.sections, func(s *Section) bool { return !s.disabled })
	if i < 0 {
		return nil
	}
	a.focused = true
	if a.focus != nil || a.at == nil || a.at.disabled {
		a.goTo(a.sections[i])
	}
	return nil
}

// Blur removes the focus from the headers.
func (a *Accordion) Blur() {
	if a.focus != nil && a.Focused() {
		a.focus.Clear()
	}
	a.focused = false
}

// Focused reports whether one of the headers has focus.
func (a *Accordion) Focused() bool { return a.current() != nil }

// current returns the section whose header has focus, or nil.
func (a *Accordion) current() *Section {
	if a.focus == nil {
		if a.focused {
			return a.at
		}
		return nil
	}
	if i := slices.IndexFunc(a.sections, func(s *Section) bool { return a.focus.Is(s.id) }); i >= 0 {
		return a.sections[i]
	}
	return nil
}

// within reports whether something in the body of s has the focus.
func (a *Accordion) within(s *Section) bool {
	if a.focus == nil || a.focus.Current() == "" || a.frame == nil {
		return false
	}
	f := a.frame()
	return f != nil && slices.Contains(f.FocusPath(a.focus.Current()), s.bodyID())
}

func (a *Accordion) index(s *Section) int { return slices.Index(a.sections, s) }

// HandleKey handles the keys of the header with the focus, or of the body that has it,
// and reports whether it used k. It's for a program that routes keys itself. With
// [bloom.Root.Update], the Root gives the accordion its keys. Give the key first to
// what's in the body.
func (a *Accordion) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if s := a.current(); s != nil {
		return key.Run(k, a.headerKeys(s)...)
	}
	for _, s := range a.sections {
		if a.within(s) {
			return key.Run(k, a.bodyKeys(s)...)
		}
	}
	return nil, false
}
