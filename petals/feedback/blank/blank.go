// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

import (
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/capital"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Kind is why there's nothing to show.
type Kind uint8

const (
	// Empty is for a place that has nothing in it yet. Invite the user to make
	// the first one.
	Empty Kind = iota
	// NoResults is for a search or a filter that matches nothing. Offer to
	// clear it.
	NoResults
	// Failed is for what couldn't be loaded. Offer to try again, and give the
	// whole error as the [Slate.Details].
	Failed
	// Denied is for what the user may not see. Say who can let them, and give
	// the rule behind it as the [Slate.Details].
	Denied
	// Offline is for what needs a connection that isn't there. Say what still
	// works without it.
	Offline
)

var kindNames = [...]string{"empty", "no results", "failed", "denied", "offline"}

// String returns the kind's name, such as "no results".
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Kinds returns every kind, from [Empty] to [Offline].
func Kinds() []Kind { return []Kind{Empty, NoResults, Failed, Denied, Offline} }

// Tone returns the tone that a slate of the kind has, unless [Slate.Tone] sets
// another. [Empty] and [Offline] are neutral, because nothing is wrong with the
// program.
func (k Kind) Tone() style.Tone {
	switch k {
	case NoResults:
		return style.Info
	case Failed:
		return style.Danger
	case Denied:
		return style.Warning
	case Empty, Offline:
	}
	return style.Neutral
}

// ActionMsg is sent when an action that was added without a function is
// pressed (see [Slate.Action]).
type ActionMsg struct {
	// ID is the ID of the [Slate].
	ID bloom.ID
	// Action is the label of the action.
	Action string
}

// Slate goes where something would be if there were anything to show. Make one
// with [New].
type Slate struct {
	id     bloom.ID
	kind   Kind
	title  string
	text   string
	art    string // "" for the styles' own
	glyph  string // "" for the styles' own
	tone   style.Tone
	toned  bool // tone is the program's, rather than the kind's
	look   Look
	styles styled.Styles[Styles]
	drawn  *Styles // the styles of the last layout, which its buttons are drawn with
	keys   key.Keys[KeyMap]
	lookup key.Lookup

	actions []*control.Button
	toggle  *control.Button // shows and hides the details

	details string
	buf     *bloom.Buffer // the details, or nil without any
	open    bool
	pos     bloom.ViewportPos // how far the details are scrolled

	focus *bloom.Focus
	frame func() *bloom.Frame // the frame on screen, as of the last layout
}

// New returns a slate of the given kind with a title, such as "No pipelines
// yet", in the [Centered] look.
func New(kind Kind, title string) *Slate {
	s := &Slate{
		kind:   kind,
		title:  title,
		keys:   key.NewKeys(DefaultKeyMap()),
		toggle: control.NewButton(""),
	}
	s.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, s.kind, s.look, s.toneNow()) })
	st := s.styles.Get()
	s.drawn = &st
	s.toggle.
		StylesFunc(func(style.Scope) control.ButtonStyles { return s.drawn.Other }).
		OnPress(func() tea.Cmd { s.SetOpen(!s.open); return nil })
	return s.SetID(bloom.NewID("blank"))
}

func (s *Slate) toneNow() style.Tone {
	if s.toned {
		return s.tone
	}
	return s.kind.Tone()
}

// ID returns the slate's ID, which is the ID of its node in the frame.
func (s *Slate) ID() bloom.ID { return s.id }

// SetID replaces the ID that [New] made. The IDs of the slate's buttons are
// made from it.
func (s *Slate) SetID(id bloom.ID) *Slate {
	s.id = id
	s.toggle.SetID(id.Sub("toggle"))
	for i, b := range s.actions {
		b.SetID(id.Sub("action").Sub(i))
	}
	return s
}

// Kind sets why there's nothing to show, for a slate that is there for more
// than one reason.
func (s *Slate) Kind(k Kind) *Slate { s.kind = k; return s.restyle() }

// Title sets the slate's first line, which says what is missing.
func (s *Slate) Title(title string) *Slate { s.title = title; return s }

// Text sets what the slate says under its title, such as why nothing is there
// or what will be. A [Compact] slate has it after the title, on the same row.
func (s *Slate) Text(text string) *Slate { s.text = text; return s }

// Art sets the picture above the title, of one or more lines of glyphs. If it's
// "", the slate has the art of its kind. A [Compact] slate has none.
func (s *Slate) Art(art string) *Slate { s.art = art; return s }

// Glyph sets what goes before the title of a slate without art, where the text is
// on the same row. If it's "", the slate has the glyph of its kind.
func (s *Slate) Glyph(glyph string) *Slate { s.glyph = glyph; return s }

// Tone sets the slate's tone in place of the [Kind.Tone] of its kind, for
// example [style.Success] for a list that is empty because all of it is done.
func (s *Slate) Tone(t style.Tone) *Slate { s.tone, s.toned = t, true; return s.restyle() }

// Look sets how the slate is laid out. The default is [Centered].
func (s *Slate) Look(l Look) *Slate { s.look = l; return s.restyle() }

func (s *Slate) restyle() *Slate { s.styles.Reset(); return s }

// Action adds a button labeled label. The first one added is the main action,
// and stands out more than the others.
//
// When the button is pressed, run runs. If run is nil, the slate sends an
// [ActionMsg] instead.
//
// The key of kb presses the button wherever the focus is, as with
// [control.Button.Key], and is shown on it. For a button without a key, kb is
// the zero Binding.
func (s *Slate) Action(label string, kb key.Binding, run func() tea.Cmd) *Slate {
	if run == nil {
		run = func() tea.Cmd {
			msg := ActionMsg{ID: s.id, Action: label}
			return func() tea.Msg { return msg }
		}
	}
	first := len(s.actions) == 0
	b := control.NewButton(label).
		StylesFunc(func(style.Scope) control.ButtonStyles {
			if first {
				return s.drawn.Action
			}
			return s.drawn.Other
		}).
		Key(kb).
		OnPress(run).
		FocusFrom(s.focus)
	if s.lookup != nil {
		b.Rebind(s.lookup)
	}
	s.actions = append(s.actions, b)
	return s.SetID(s.id)
}

// Buttons returns the buttons of the slate's actions, in the order they were
// added. Use it for what the slate has no option for, such as
// [control.Button.SetLoading] while it tries again.
func (s *Slate) Buttons() []*control.Button { return slices.Clone(s.actions) }

// Details sets the rest of what there is to say, such as the whole of an error
// or the rule that denies something. It stays hidden until the user asks for
// it, with a button after the actions. The user can scroll it, and select it to
// copy it. If text is "", there is no button.
func (s *Slate) Details(text string) *Slate {
	if text == s.details {
		return s
	}
	s.details, s.buf, s.pos = text, nil, bloom.ViewportPos{}
	if text != "" {
		s.buf = bloom.NewBuffer(text)
	}
	return s
}

// SetOpen sets whether the [Slate.Details] show.
func (s *Slate) SetOpen(open bool) *Slate { s.open, s.pos = open, bloom.ViewportPos{}; return s }

// IsOpen reports whether the details show.
func (s *Slate) IsOpen() bool { return s.open && s.buf != nil }

// Styles sets how the slate looks, whatever the theme. It replaces the styles
// that [Slate.Kind], [Slate.Look] and [Slate.Tone] give.
func (s *Slate) Styles(st Styles) *Slate { s.styles.Set(st); s.drawn = &st; return s }

// StylesFunc sets fn to return the styles for the theme and layer the slate is
// drawn on (see [bloom.Context.Theme]). It replaces the styles that
// [Slate.Kind], [Slate.Look] and [Slate.Tone] give. fn can run several times
// each time the slate is drawn, so cache styles that are slow to make until
// what they're made from changes (see [style.Memo]).
func (s *Slate) StylesFunc(fn func(sc style.Scope) Styles) *Slate { s.styles.Func(fn); return s }

// KeyMap sets the keys that show and scroll the details.
func (s *Slate) KeyMap(km KeyMap) *Slate { s.keys.Set(km); return s }

// Rebind makes the slate and its buttons take their keys from lk, such as the
// user's keymap, by the IDs of their bindings.
func (s *Slate) Rebind(lk key.Lookup) *Slate {
	s.keys.Use(lk)
	s.lookup = lk
	s.toggle.Rebind(lk)
	for _, b := range s.actions {
		b.Rebind(lk)
	}
	return s
}

// FocusFrom makes the slate's buttons take focus from f, the model's focus.
// Each of them is a stop for the tab key. A slate without buttons takes no
// focus.
//
// Without FocusFrom, the slate keeps its own focus, which only [Slate.Focus]
// and [Slate.Blur] change.
func (s *Slate) FocusFrom(f *bloom.Focus) *Slate {
	s.focus = f
	s.toggle.FocusFrom(f)
	for _, b := range s.actions {
		b.FocusFrom(f)
	}
	return s
}

// buttons returns every button the slate shows, with the one for the details
// last.
func (s *Slate) buttons() []*control.Button {
	bs := s.Buttons()
	if s.buf != nil {
		bs = append(bs, s.disclose())
	}
	return bs
}

// disclose returns the button that shows the details, as it is now. It has the
// key and the label of the binding for the slate's kind.
func (s *Slate) disclose() *control.Button {
	km, glyph := s.keys.Get(), s.drawn.Closed
	kb := km.Details
	if s.kind == Denied {
		kb = km.Explain
	}
	if s.open {
		glyph = s.drawn.Opened
	}
	return s.toggle.Label(capital.First(kb.Label)).Glyph(glyph).Key(kb)
}

// Focus focuses the first of the slate's buttons that isn't disabled.
func (s *Slate) Focus() tea.Cmd {
	for _, b := range s.buttons() {
		if !b.IsDisabled() {
			return b.Focus()
		}
	}
	return nil
}

// Blur removes the focus from the slate's buttons.
func (s *Slate) Blur() {
	for _, b := range s.buttons() {
		b.Blur()
	}
}

// Focused reports whether one of the slate's buttons has focus.
func (s *Slate) Focused() bool { return slices.ContainsFunc(s.buttons(), (*control.Button).Focused) }

// Update handles the timers of the slate's buttons, and reports whether it used
// msg. Only a slate with a button that loads or has to be held needs it. Pass
// it every message (see [control.Button.Update]).
func (s *Slate) Update(msg tea.Msg) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	for _, b := range s.actions {
		cmd, ok := b.Update(msg)
		cmds, used = append(cmds, cmd), used || ok
	}
	return tea.Batch(cmds...), used
}

// HandleKey handles the keys of the slate's buttons, and those that scroll its
// details, and reports whether it used k. It's for a program that routes keys
// itself, and only while the slate shows. With [bloom.Root.Update], the Root
// gives the slate its keys.
func (s *Slate) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	for _, b := range s.buttons() {
		if cmd, used := b.HandleKey(k); used {
			return cmd, true
		}
	}
	return key.Run(k, s.handlers()...)
}
