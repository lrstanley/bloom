// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/scope"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/internal/tall"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
)

// Sheet is a panel that slides in from an edge of the screen, over the page. Make one with
// [New], and lay it out with [Sheet.Attach].
//
// It closes on esc, with the button in its header, and if the user drags its edge off the
// screen. A modal one also closes on a click on the page. Each close sends an
// [overlay.ClosedMsg], which says why.
type Sheet struct {
	id      bloom.ID
	title   string
	actions []bloom.Child
	side    bloom.Direction
	live    bool // the page stays live, so the sheet isn't modal
	scrolls bool
	look    Look
	tone    style.Tone

	styles styled.Styles[Styles]
	drawn  *Styles // what it was last drawn in, for the button
	keys   key.Keys[KeyMap]
	closer *control.Button

	below *Sheet   // the sheet that this one goes over, or nil
	above []*Sheet // those that go over this one

	open   bool
	focus  *bloom.Focus
	before bloom.ID           // what had the focus when a sheet that isn't modal opened
	enter  bool               // the focus is to move into the sheet, once it's drawn
	from   bloom.FocusSession // the focus when enter was set

	start, least, most int
	started            bool // start was set
	fixed              bool // the user can't resize it
	at                 int  // the size that was chosen, or 0 for the one it starts with
	natural            int  // the size its content needed at the last layout
	handle             handle.Handle
	pull               pull
	glide              redraw.Glide
	now                func() time.Time
	frame              func() *bloom.Frame // the frame on screen, as of the last layout

	scroll tall.Body

	onResize  func(ResizeMsg) tea.Cmd
	onDismiss func(overlay.Reason) bool
	decorate  func(bloom.LayerNode) bloom.LayerNode
}

// drawnMsg follows the first frame that shows an opened sheet.
type drawnMsg struct{}

// New returns a closed modal sheet with the given title, at the right edge.
func New(title string) *Sheet {
	s := &Sheet{
		title:  title,
		side:   bloom.Right,
		tone:   style.Primary,
		keys:   key.NewKeys(DefaultKeyMap()),
		closer: control.NewButton(""),
		now:    time.Now,
	}
	s.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, s.look, s.tone) })
	s.closer.
		StylesFunc(func(style.Scope) control.ButtonStyles { return s.drawn.Close }).
		OnPress(func() tea.Cmd { return s.dismiss(overlay.CloseButton) })
	return s.SetID(bloom.NewID("sheet"))
}

// ID returns the sheet's ID. Its layer has this ID, and so does each [overlay.ClosedMsg]
// it sends.
func (s *Sheet) ID() bloom.ID { return s.id }

// SetID replaces the ID that [New] made. Set it before the sheet opens.
func (s *Sheet) SetID(id bloom.ID) *Sheet {
	s.id = id
	s.closer.SetID(id.Sub("close"))
	return s
}

// Title sets the title in the header.
func (s *Sheet) Title(title string) *Sheet { s.title = title; return s }

// Actions sets what goes in the header before the button that closes the sheet, such as a
// badge or a button. Each is one row tall. Update a petal in it yourself.
func (s *Sheet) Actions(c ...bloom.Child) *Sheet { s.actions = c; return s }

// Side sets the edge of the screen that the sheet is at: [bloom.Right], which is the
// default, [bloom.Left], [bloom.Bottom] or [bloom.Top]. A corner stands for the right.
func (s *Sheet) Side(side bloom.Direction) *Sheet {
	switch side { //nolint:exhaustive // The default has the rest.
	case bloom.Left, bloom.Top, bloom.Bottom:
		s.side = side
	default:
		s.side = bloom.Right
	}
	return s
}

// Modal sets whether the sheet keeps keys and clicks from the page, and dims it. It does by
// default. Without it, the page stays live, and the focus stays where it is when the sheet
// opens. Set it before the sheet opens.
func (s *Sheet) Modal(on bool) *Sheet { s.live = !on; return s }

// modal reports whether the sheet is modal. One over a modal sheet is, as it would otherwise
// be out of reach like the page is.
func (s *Sheet) modal() bool {
	o := s.below
	for o != nil && !o.open {
		o = o.below
	}
	return !s.live || o != nil && o.modal()
}

// Scroll sets whether the sheet scrolls its content if that's too tall. Leave it off, as it
// is by default, for content that scrolls by itself, such as a list or a viewport.
func (s *Sheet) Scroll(on bool) *Sheet { s.scrolls = on; return s }

// Over sets the sheet that this one goes over when both are open. See the package's docs
// on stacks. The program lays both out, with this one's [Sheet.Attach] around the other's.
// Over an open modal sheet, this one is modal too, whatever [Sheet.Modal] says.
func (s *Sheet) Over(below *Sheet) *Sheet {
	if s.below != nil {
		s.below.above = slices.DeleteFunc(s.below.above, func(o *Sheet) bool { return o == s })
	}
	s.below = below
	if below != nil {
		below.above = append(below.above, s)
	}
	return s
}

// Look sets what sets the sheet apart from the page. The default is [Panel].
func (s *Sheet) Look(l Look) *Sheet { s.look = l; s.styles.Reset(); return s }

// Tone sets the tone of the title, and of the edge while it's held, or until then with
// [Accent]. The default is [style.Primary].
func (s *Sheet) Tone(t style.Tone) *Sheet { s.tone = t; s.styles.Reset(); return s }

// Styles sets how the sheet looks, whatever the theme. It replaces the styles that
// [Sheet.Look] and [Sheet.Tone] give.
func (s *Sheet) Styles(st Styles) *Sheet { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles for the theme and layer the sheet is drawn over.
// It replaces the styles that [Sheet.Look] and [Sheet.Tone] give. fn runs each time the
// sheet is drawn, so cache styles that are slow to make until what they're made from
// changes.
func (s *Sheet) StylesFunc(fn func(sc style.Scope) Styles) *Sheet { s.styles.Func(fn); return s }

// KeyMap sets the sheet's bindings.
func (s *Sheet) KeyMap(km KeyMap) *Sheet { s.keys.Set(km); return s }

// Rebind makes the sheet take its keys from lk, such as an app's [key.Map], by the IDs of
// its bindings.
func (s *Sheet) Rebind(lk key.Lookup) *Sheet { s.keys.Use(lk); return s }

// km returns the bindings in effect.
func (s *Sheet) km() *KeyMap {
	s.keys.Sync()
	return s.keys.Get()
}

// OnDismiss sets fn to decide whether the sheet closes when the user asks it to, with its
// close key ([overlay.Escape]), its button ([overlay.CloseButton]), a click on the page
// ([overlay.ClickOutside]), or by dragging it off the screen ([overlay.DraggedShut]). fn
// returns false to keep it open, for example while it has input that isn't saved.
//
// [Sheet.Close] always closes the sheet.
func (s *Sheet) OnDismiss(fn func(overlay.Reason) bool) *Sheet { s.onDismiss = fn; return s }

// Decorate sets fn to change the sheet's layer each time it is built. Use it for what Sheet
// has no option for, such as a shadow:
//
//	s.Decorate(func(l bloom.LayerNode) bloom.LayerNode { return l.Shadow(-1, 0, fx.Dim{Amount: 0.6}) })
func (s *Sheet) Decorate(fn func(bloom.LayerNode) bloom.LayerNode) *Sheet { s.decorate = fn; return s }

// Focus sets the model's focus. While a modal sheet is open, it keeps the focus inside. It
// starts on the first node of the content that can take it, unless the program sets it
// after [Sheet.Open]. When the sheet closes, the focus goes back to what had it before.
//
// Without Focus, nothing in the sheet can be reached with tab. Its keys still work.
func (s *Sheet) Focus(f *bloom.Focus) *Sheet { s.focus = f; return s }

// inside returns the ID of the focus scope that all of the sheet is in, and main of the one
// that only its content is.
func (s *Sheet) inside() bloom.ID { return s.id.Sub("content") }
func (s *Sheet) main() bloom.ID   { return s.id.Sub("main") }

// IsOpen reports whether the sheet is open.
func (s *Sheet) IsOpen() bool { return s.open }

// Open opens the sheet, and closes those over it, as [Sheet.Close] does. To show several,
// open the lowest first. It does nothing if the sheet is already open.
func (s *Sheet) Open() tea.Cmd {
	if s.open {
		return nil
	}
	cmd, _ := s.uncover(overlay.Closed)
	s.open, s.pull, s.scroll, s.enter = true, pull{}, tall.Body{}, false
	s.glide.Stop()
	if s.focus == nil {
		return cmd
	}
	if !s.modal() {
		s.before = s.focus.Current()
		return cmd
	}
	s.focus.Push(s.inside())
	// The focus can't move to a node until a frame has it.
	s.enter, s.from = true, s.focus.Session()
	return tea.Batch(cmd, func() tea.Msg { return drawnMsg{} })
}

// Toggle opens the sheet, or closes it as [Sheet.Close] does if it's open.
func (s *Sheet) Toggle() tea.Cmd {
	if s.open {
		return s.Close()
	}
	return s.Open()
}

// Close closes the sheet and those over it, and returns a command that sends an
// [overlay.ClosedMsg] with [overlay.Closed]. It gives the focus back, and does nothing if
// the sheet is already closed.
func (s *Sheet) Close() tea.Cmd { return s.dismiss(overlay.Closed) }

// dismiss closes the sheet for reason, after those over it. If the user asked for it,
// OnDismiss can keep one of them open, and those below it then stay too.
func (s *Sheet) dismiss(reason overlay.Reason) tea.Cmd {
	if !s.open {
		return nil
	}
	cmd, closed := s.uncover(reason)
	if !closed || reason != overlay.Closed && s.onDismiss != nil && !s.onDismiss(reason) {
		return cmd
	}
	s.open, s.enter = false, false
	switch {
	case s.focus == nil:
	case s.modal():
		scope.Leave(s.focus, s.inside())
	case s.frame != nil && s.focus.Within(s.frame(), s.inside()):
		s.focus.Set(s.before)
	}
	msg := overlay.ClosedMsg{ID: s.id, Reason: reason}
	return tea.Batch(cmd, func() tea.Msg { return msg })
}

// uncover closes the sheets over this one, and reports whether they all did.
func (s *Sheet) uncover(reason overlay.Reason) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	closed := true
	for _, o := range s.above {
		if !o.open { // others can still be open over it
			cmd, all := o.uncover(reason)
			cmds, closed = append(cmds, cmd), closed && all
			continue
		}
		cmds = append(cmds, o.dismiss(reason))
		closed = closed && !o.open
	}
	return tea.Batch(cmds...), closed
}

// enterContent focuses the first node of the content, if [Sheet.Open] asked for it, once
// the sheet is in frame.
func (s *Sheet) enterContent(frame *bloom.Frame) {
	if !s.enter {
		return
	}
	if _, drawn := frame.Rect(s.id); !drawn {
		return
	}
	s.enter = false
	// Something else can have moved it, another can have opened over this one, or there's
	// nothing that can take it.
	if !s.focus.Holds(s.from) || s.focus.Scope() != s.inside() || !s.focus.Next(frame) {
		return
	}
	// The header's actions come before the content.
	for first := s.focus.Current(); !s.focus.Within(frame, s.main()); {
		s.focus.Next(frame)
		if s.focus.Is(first) {
			return
		}
	}
}

// handlers returns the sheet's bindings.
func (s *Sheet) handlers() []key.Handler {
	km := s.km()
	// The header shows this key, so short help doesn't repeat it.
	hs := []key.Handler{key.Do(km.Close.WithSecondary(), func() tea.Cmd { return s.dismiss(overlay.Escape) })}
	if !s.fixed {
		ks := handle.Keys{Up: km.Up, Down: km.Down, Reset: km.Reset}
		if !s.stacked() { // a cell at a time is right for rows, and slow across
			ks.Back, ks.Forward = km.Left, km.Right
		}
		hs = append(hs, s.edge().Keys(ks)...)
	}
	if s.scrolls {
		hs = append(hs, s.scroll.Handlers(km.ScrollUp, km.ScrollDown, km.PageUp, km.PageDown)...)
	}
	return hs
}

// HandleKey handles key press k while the sheet is open, and reports whether it used it.
// frame is the frame on screen. It's for a program that routes keys itself. With
// [bloom.Root.Update], the Root gives keys to the sheet's nodes.
//
// While a modal sheet is open, don't give keys that it doesn't use to what's under it.
func (s *Sheet) HandleKey(k tea.KeyPressMsg, frame *bloom.Frame) (tea.Cmd, bool) {
	if !s.open {
		return nil, false
	}
	if s.focus != nil && s.modal() { // a node of the content goes before the sheet's keys
		if cmd, used := s.focus.HandleKey(k, frame); used {
			return cmd, true
		}
	}
	return key.Run(k, s.handlers()...)
}

// Update moves the focus into the sheet once it's drawn, and scrolls to what has the focus.
// frame is the frame on screen. It uses no messages that the program needs, so it always
// reports false.
//
// Pass it every message, after [bloom.Root.Update].
func (s *Sheet) Update(msg tea.Msg, frame *bloom.Frame) (tea.Cmd, bool) {
	cmd, _ := s.closer.Update(msg)
	if s.open && frame != nil {
		s.enterContent(frame)
		if s.scrolls {
			s.scroll.Follow(s.focus, frame, s.bodyID())
		}
	}
	return cmd, false
}
