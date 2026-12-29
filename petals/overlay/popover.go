// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// hoverOpen is how long the pointer rests on what a hover card is
	// attached to before the card opens, the same as for a tooltip.
	hoverOpen = 500 * time.Millisecond
	// hoverClose is how long a hover card stays open once the pointer has
	// left, which is enough to cross a gap on the way into it.
	hoverClose = 300 * time.Millisecond
)

// Popover is a card beside what opens it, its trigger, with a notch that
// points at it. It can hold anything, such as a few fields or the details of
// something. Make one with [NewPopover], and lay it out around its trigger
// with [Popover.Attach]:
//
//	m.filter = overlay.NewPopover().Focus(&m.focus)
//	m.button = control.NewButton("Filter").FocusFrom(&m.focus).OnPress(m.filter.Toggle)
//	...
//	m.filter.Attach(m.button, fields)
//
// When it opens, the focus moves to the first node in it that can take the
// focus. It closes, and gives the focus back, as a [Float] does.
//
// A popover from [NewHoverCard] also opens while the pointer rests on its
// trigger, or once a key moves the focus there. It closes when they leave,
// unless something in it has the focus. The pointer can move into the card,
// for example to click a link. [Popover.Toggle] or [Popover.Open] makes the
// card stay as a popover does, and moves the focus into it. Give a trigger
// that has no action of its own Toggle, so that a click or enter does that.
//
// One popover can serve many triggers, such as a name on each row of a table.
// See [Popover.For].
//
// Give the popover each message with [Popover.Update]. Hover cards don't
// open without it.
type Popover struct {
	float *Float
	look  PopoverLook
	key   string // the trigger it is open for, or was last

	hover                 bool // it's a hover card
	openAfter, closeAfter time.Duration
	over                  bool   // the pointer is on the trigger at, or on the card opened from it
	at                    string // the last trigger that the pointer was on
	brief                 bool   // it closes when the pointer and the focus leave
	seq                   int    // counts the waits, so that one that was replaced does nothing

	enter bool               // the focus is to move into the card, once it's drawn
	from  bloom.FocusSession // the focus when enter was set
	seen  bloom.FocusSession // the focus as of the last Update, or as a close left it

	onOpen func() tea.Cmd
	styles styled.Styles[PopoverStyles]
	after  func(time.Duration, tea.Msg) tea.Cmd
}

// restMsg ends a wait of the popover with the given ID: the pointer or the
// focus has been on the trigger with the given key for long enough, or away from
// it.
type restMsg struct {
	id  bloom.ID
	seq int
	key string
}

// drawnMsg follows the first frame that shows an opened popover.
type drawnMsg struct{ id bloom.ID }

// NewPopover returns a closed popover that goes below its trigger, from its
// left edge, with an arrow. It has the [DefaultKeyMap] and the
// [DefaultPopoverStyles], and is at most 60 cells wide.
func NewPopover() *Popover {
	p := &Popover{
		float:     New(nil, "").Arrow(true).Max(60, 0),
		openAfter: hoverOpen, closeAfter: hoverClose,
		after: func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		},
	}
	p.float.closed = p.onClosed
	p.styles = styled.New(func(sc style.Scope) PopoverStyles { return PopoverStylesFor(sc, p.look) })
	p.float.StylesFunc(func(sc style.Scope) Styles { return Styles(p.styles.On(sc)) })
	return p.SetID(bloom.NewID("overlay.popover"))
}

// NewHoverCard returns a closed popover that also opens while the pointer
// rests on its trigger. It goes above the trigger, from its left edge.
func NewHoverCard() *Popover {
	p := NewPopover().Side(bloom.Top, bloom.Start)
	p.hover = true
	return p
}

// ID returns the popover's ID. Its layer has this ID, and so does each
// [ClosedMsg] it sends.
func (p *Popover) ID() bloom.ID { return p.float.ID() }

// SetID replaces the ID that [NewPopover] made. Set it before the popover
// opens.
func (p *Popover) SetID(id bloom.ID) *Popover {
	p.float.SetID(id)
	p.aim(p.key)
	return p
}

// aim has the popover open for the trigger with the given key from now on.
func (p *Popover) aim(k string) {
	id := p.triggerID(k)
	p.key, p.float.around = k, id
	p.float.Anchor(id)
}

// triggerID returns the ID of the scope around the trigger with the given key.
func (p *Popover) triggerID(k string) bloom.ID { return keyed(p.ID().Sub("trigger"), k) }

// keyed returns id for the empty key, and the part of id for any other.
func keyed(id bloom.ID, k string) bloom.ID {
	if k == "" {
		return id
	}
	return id.Sub(k)
}

// Look sets how the popover is set apart from what's under it. The default is
// [Bordered].
func (p *Popover) Look(l PopoverLook) *Popover {
	p.look = l
	p.styles.Reset()
	return p
}

// Side sets the side of the trigger that the popover goes on, and how it
// lines up along that side. It goes on the other side if it only fits there,
// and moves along the side to stay on screen. See [Float.Side].
func (p *Popover) Side(side bloom.Direction, align bloom.Align) *Popover {
	p.float.Side(side, align)
	return p
}

// Gap sets how many cells are kept between the popover and its trigger. By
// default there are none. There's always one for the arrow of a [Borderless]
// popover.
func (p *Popover) Gap(cells int) *Popover { p.float.Gap(cells); return p }

// Arrow sets whether an arrow on the popover's edge points at its trigger. It
// does by default. Without it, the popover has a line around it only where
// its shade can't set it apart.
func (p *Popover) Arrow(show bool) *Popover { p.float.Arrow(show); return p }

// Max sets the largest size of the popover, including its box. If w or h is
// zero, only the room beside the trigger limits that axis. The default is
// 60×0. See [Float.Max].
func (p *Popover) Max(w, h int) *Popover { p.float.Max(w, h); return p }

// Delay sets how long the pointer, or the focus, has to be on the trigger of a
// hover card before the card opens, and how long the card stays once they
// have left. The defaults are 500ms and 300ms. With zero, the card opens or
// closes at once. The pointer then can't cross a [Popover.Gap] to the card.
func (p *Popover) Delay(open, closed time.Duration) *Popover {
	p.openAfter, p.closeAfter = open, closed
	return p
}

// OnOpen sets fn to run each time the popover opens, for example to load what
// it shows. [Popover.Key] tells which of its triggers it opened for.
func (p *Popover) OnOpen(fn func() tea.Cmd) *Popover { p.onOpen = fn; return p }

// OnDismiss sets fn to decide whether the popover closes when the user asks it
// to, or leaves a hover card. fn returns false to keep it open, for example
// while it has input that isn't saved. See [Float.OnDismiss].
func (p *Popover) OnDismiss(fn func(Reason) bool) *Popover { p.float.OnDismiss(fn); return p }

// Decorate sets fn to change the popover's layer each time it is built, for
// example to add a shadow. See [Float.Decorate].
func (p *Popover) Decorate(fn func(bloom.LayerNode) bloom.LayerNode) *Popover {
	p.float.Decorate(fn)
	return p
}

// Focus sets the model's focus, which moves into the popover when it opens,
// and back when it closes. When it moves elsewhere, the popover closes.
// Without it, the popover doesn't read or change the focus, and a hover card
// opens only for the pointer.
func (p *Popover) Focus(fc *bloom.Focus) *Popover {
	p.float.Focus(fc)
	return p
}

// Styles sets how the popover looks, whatever the theme. It replaces the
// styles of [Popover.Look].
func (p *Popover) Styles(st PopoverStyles) *Popover { p.styles.Set(st); return p }

// StylesFunc sets fn to return the popover's styles for the theme and the
// layer that its trigger is drawn on. It replaces the styles of
// [Popover.Look]. fn runs each time the popover is drawn, so keep styles that
// are slow to make until what they're made from changes.
func (p *Popover) StylesFunc(fn func(sc style.Scope) PopoverStyles) *Popover {
	p.styles.Func(fn)
	return p
}

// KeyMap sets the popover's bindings.
func (p *Popover) KeyMap(km KeyMap) *Popover { p.float.KeyMap(km); return p }

// Rebind makes the popover take its keys from lk, such as an app's [key.Map],
// by the IDs of its bindings.
func (p *Popover) Rebind(lk key.Lookup) *Popover { p.float.Rebind(lk); return p }

// IsOpen reports whether the popover is open.
func (p *Popover) IsOpen() bool { return p.float.IsOpen() }

// Key returns the key of the trigger that the popover is open for, or was last
// open for. It is empty for the trigger given to [Popover.Attach]. See
// [Popover.For].
func (p *Popover) Key() string { return p.key }

// Open opens the popover, and moves the focus into it. If it is a hover card
// that the pointer or the focus opened, it now stays open when they leave. A
// popover with several triggers opens for the one that it was last open for.
// To open it for another, use [PopoverTrigger.Open].
func (p *Popover) Open() tea.Cmd { return p.openFor(p.key) }

// Toggle opens the popover, or closes it with [Closed] if it is open. If it is
// a hover card that the pointer or the focus opened, Toggle keeps it open, as
// [Popover.Open] does.
func (p *Popover) Toggle() tea.Cmd { return p.toggle(p.key) }

func (p *Popover) toggle(k string) tea.Cmd {
	if p.isOpen(k) && !p.brief {
		return p.Close()
	}
	return p.openFor(k)
}

func (p *Popover) isOpen(k string) bool { return p.IsOpen() && p.key == k }

// openFor opens the popover for the trigger with the given key, to stay.
func (p *Popover) openFor(k string) tea.Cmd {
	p.seq++
	if p.isOpen(k) {
		if p.brief {
			p.brief = false
			p.float.retrigger()
			p.enterCard()
		}
		return nil
	}
	return p.show(k, false, p.float.frame())
}

// Close closes the popover, and returns a command that sends a [ClosedMsg]
// with [Closed]. It gives the focus back as [Float.Close] does.
func (p *Popover) Close() tea.Cmd {
	p.seq++
	return p.float.Close()
}

// show opens the popover for the trigger with the given key. If it is open for
// another, it closes there first, unless OnDismiss keeps it. With brief set, it
// closes when the pointer and the focus leave. Otherwise the focus moves into it.
func (p *Popover) show(k string, brief bool, frame *bloom.Frame) tea.Cmd {
	left := p.float.dismiss(Moved, frame)
	if p.IsOpen() {
		return nil
	}
	p.aim(k)
	p.brief, p.enter = brief, false
	if !brief {
		p.enterCard()
	}
	cmds := []tea.Cmd{left, p.float.Open()}
	if p.enter {
		// The focus can't move into the card until a frame has it.
		msg := drawnMsg{p.ID()}
		cmds = append(cmds, func() tea.Msg { return msg })
	}
	if p.onOpen != nil {
		cmds = append(cmds, p.onOpen())
	}
	return tea.Batch(cmds...)
}

// onClosed ends any wait when the popover closes, so that it can't open again
// right after. The same goes for a focus that the close gave back to a trigger.
func (p *Popover) onClosed(reason Reason) {
	p.seq++
	if p.float.focus != nil && reason != FocusLeft {
		p.seen = p.float.focus.Session()
	}
}

// enterCard has the focus move into the card once it is drawn, unless
// something else moves it before then.
func (p *Popover) enterCard() {
	if p.float.focus != nil {
		p.enter, p.from = true, p.float.focus.Session()
	}
}

// focusCard focuses the first node in the card, if enterCard asked for it and
// the card has been drawn.
func (p *Popover) focusCard(frame *bloom.Frame) {
	if !p.enter || p.IsOpen() && !p.float.seen {
		return
	}
	p.enter = false
	if !p.IsOpen() || !p.float.focus.Holds(p.from) || p.float.focus.Within(frame, p.float.scope()) {
		return
	}
	// Look for the node with a copy, because Push and Next also change
	// the focus's scopes, and whether it is visible.
	probe := *p.float.focus
	probe.Push(p.float.scope())
	if probe.Next(frame) {
		p.float.focus.Set(probe.Current())
	}
}

// onHover handles the pointer moving onto the trigger with the given key or the
// card opened from it, or off both.
func (p *Popover) onHover(k string, over bool) tea.Cmd {
	if !over && p.at != k {
		return nil // it is on another trigger already
	}
	p.over, p.at = over, k
	switch {
	case p.IsOpen() && !p.brief, over && p.isOpen(k):
		p.seq++ // it stays, or the pointer came back
	case over || p.IsOpen():
		return p.rest(k, p.float.frame())
	default:
		p.seq++ // it left too soon
	}
	return nil
}

// rest waits for the pointer or the focus to stay where it has moved, which is
// onto the trigger with the given key or off it. Then it opens, moves or closes
// the card.
func (p *Popover) rest(k string, frame *bloom.Frame) tea.Cmd {
	p.seq++
	d := p.openAfter
	if p.IsOpen() {
		d = p.closeAfter
	}
	if d <= 0 {
		return p.rested(k, frame)
	}
	return p.after(d, restMsg{p.ID(), p.seq, k})
}

// rested opens the card if the pointer or the focus is on the trigger with the
// given key. It closes a card that is open for another trigger, or that both
// have left.
func (p *Popover) rested(k string, frame *bloom.Frame) tea.Cmd {
	if p.IsOpen() && (!p.brief || p.float.focus != nil && p.float.focus.Within(frame, p.float.scope())) {
		return nil
	}
	switch {
	case p.on(k, frame):
		if p.isOpen(k) {
			return nil
		}
		return p.show(k, true, frame)
	case p.IsOpen() && !p.on(p.key, frame):
		return p.float.dismiss(PointerLeft, frame)
	}
	return nil
}

// on reports whether the pointer or the focus is on the trigger with the given
// key. The pointer can also be on the card opened from it. A focus that a click
// put there doesn't count.
func (p *Popover) on(k string, frame *bloom.Frame) bool {
	if p.over && p.at == k {
		return true
	}
	at, ok := p.focused(frame)
	return ok && at == k
}

// focused returns the key of the trigger that has the focus, unless a click put
// it there.
func (p *Popover) focused(frame *bloom.Frame) (k string, ok bool) {
	if p.float.focus == nil || frame == nil || !p.float.focus.Visible() {
		return "", false
	}
	trigger := p.triggerID("")
	for _, id := range frame.FocusPath(p.float.focus.Current()) {
		if id == trigger {
			return "", true
		}
		if part, found := strings.CutPrefix(string(id), string(trigger)+"/"); found {
			return part, true
		}
	}
	return "", false
}

// HandleKey closes the popover if k is its close key, and reports whether it
// is. It's for a program that routes keys itself instead of with
// [bloom.Root.Update].
func (p *Popover) HandleKey(k tea.KeyPressMsg, frame *bloom.Frame) (tea.Cmd, bool) {
	return p.float.HandleKey(k, frame)
}

// Update opens and closes a hover card, moves the focus into a popover that
// opened, and closes the popover as [Float.Update] does. frame is the frame on
// screen. It reports whether msg was the popover's own.
//
// Pass it every message, after [bloom.Root.Update] and the rest of the app's
// Update have handled it.
func (p *Popover) Update(msg tea.Msg, frame *bloom.Frame) (tea.Cmd, bool) {
	if frame == nil {
		return nil, false
	}
	var cmds [3]tea.Cmd
	used := false
	switch msg := msg.(type) {
	case restMsg:
		if used = msg.id == p.ID(); used && msg.seq == p.seq {
			cmds[0] = p.rested(msg.key, frame)
		}
	case drawnMsg:
		used = msg.id == p.ID()
	}
	cmds[1], _ = p.float.Update(msg, frame)
	p.focusCard(frame)
	cmds[2] = p.followFocus(msg, frame)
	return tea.Batch(cmds[:]...), used
}

// followFocus has a hover card open once the key press msg has moved the focus
// onto a trigger of it, and close once the focus has left a card that the
// pointer has left too.
func (p *Popover) followFocus(msg tea.Msg, frame *bloom.Frame) tea.Cmd {
	if !p.hover || p.float.focus == nil || p.float.focus.Holds(p.seen) {
		return nil
	}
	p.seen = p.float.focus.Session()
	k, ok := p.focused(frame)
	if p.IsOpen() {
		if !p.brief {
			return nil
		}
		if !ok {
			k = p.at
		}
		return p.rest(k, frame)
	}
	if _, pressed := msg.(tea.KeyPressMsg); !pressed || !ok {
		return nil
	}
	return p.rest(k, frame)
}

// Attach returns trigger with the popover over it, which shows content while
// it is open. The trigger is laid out at its own size, at the top left of the
// slot it's given, so that the popover points at it and not at the room around
// it.
//
// Always lay the popover out, open or not. It draws nothing while it's closed.
// To build content only while it shows, use a [bloom.LayoutFunc].
//
// A popover has one such trigger. For more, use [Popover.For].
func (p *Popover) Attach(trigger, content bloom.Child) bloom.Child {
	return p.For("").Attach(trigger, content)
}

// PopoverTrigger is one of the triggers of a [Popover] that has several. Get
// one with [Popover.For]. It holds no state of its own, so there's no need to
// keep it.
type PopoverTrigger struct {
	p   *Popover
	key string
}

// For returns the trigger of the popover with the given key, for a popover that
// opens from many places, such as the rows of a table that come and go. There
// is nothing to make or to clean up for each of them:
//
//	m.card = overlay.NewHoverCard().Focus(&m.focus)
//	...
//	for _, it := range m.issues {
//		owner := m.card.For(it.ID)
//		link := bloom.Text(it.Owner).ID(bloom.ID(it.ID)).Focusable().On(on.Press(owner.Toggle))
//		rows = append(rows, owner.Attach(link, bloom.LayoutFunc(func(bloom.Context) bloom.Child {
//			return m.profile(it) // runs only for the row that the card is open for
//		})))
//	}
//
// The popover is open for one trigger at a time. To open for another, it closes
// first, with [Moved]. A hover card does that once the pointer has rested on the
// other trigger for as long as the card takes to close.
//
// The key is what tells the triggers apart, so no two on screen can have the
// same one. Use what identifies the row, and not its position, for the popover
// to stay with the row when the rows are sorted or filtered. When the row it is
// open for is no longer on screen, it closes with [AnchorGone].
func (p *Popover) For(k string) PopoverTrigger { return PopoverTrigger{p, k} }

// IsOpen reports whether the popover is open for this trigger.
func (t PopoverTrigger) IsOpen() bool { return t.p.isOpen(t.key) }

// Open opens the popover for this trigger, as [Popover.Open] does. If it is open
// for another, it closes there first, unless [Popover.OnDismiss] keeps it open.
func (t PopoverTrigger) Open() tea.Cmd { return t.p.openFor(t.key) }

// Toggle opens the popover for this trigger, as [PopoverTrigger.Open] does, or
// closes it if it is open for this one. See [Popover.Toggle].
func (t PopoverTrigger) Toggle() tea.Cmd { return t.p.toggle(t.key) }

// Attach returns trigger with the popover over it, which shows content while it
// is open for this trigger. See [Popover.Attach].
func (t PopoverTrigger) Attach(trigger, content bloom.Child) bloom.Child {
	p, k := t.p, t.key
	base := bloom.Fill(trigger).ID(p.triggerID(k)).Scope()
	var hover []on.Handler
	if p.hover {
		hover = []on.Handler{on.Hover(func(over bool) tea.Cmd { return p.onHover(k, over) })}
		// A press on the trigger does something else, so the card doesn't
		// open after it.
		base = base.On(on.Down(func() tea.Cmd {
			if !p.isOpen(k) {
				p.seq++
			}
			return nil
		}))
	}
	body := p.float.attach(base, content, k == p.key)
	area := bloom.Box(lipgloss.NewStyle(), body).ID(keyed(p.ID().Sub("area"), k)).On(hover...)
	return bloom.Row(bloom.Auto(area)).Align(bloom.Start)
}
