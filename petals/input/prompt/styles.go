// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles holds how a [Model] looks. Make them from a theme with [DefaultStyles] or
// [StylesFor], and change what should be different.
type Styles struct {
	// MenuStyles is the menu of suggestions. A box with a border has the title and
	// the keys on it. Otherwise, each has a line in it. It has no hint for each item, so
	// HintLines and the Hint of the MenuStyles do nothing.
	dropdown.MenuStyles

	// Title is the style of the menu's title, and Status of the line that says it's
	// searching, or in StatusErr, why it can't.
	Title, Status, StatusErr lipgloss.Style
	// Keys is the style of the keys named at the bottom of the menu, and KeysFor
	// of what they do.
	Keys, KeysFor lipgloss.Style

	// Icon returns the style of an item's icon in the menu by its tone, and CursorIcon
	// that of the one under the cursor.
	Icon, CursorIcon func(tone style.Tone) lipgloss.Style

	// Input is the composer's frame, its text, the placeholder, the chips, and the
	// error under it. A frame without a top or a bottom border has what would be
	// on it in a line inside.
	Input input.Styles
	// Places is where the modes, the badge and the rest go. Gap is how many rows go
	// between the text and a line under it in the frame, and Under the style of the
	// line under the frame. Space is how many cells go between the parts in a line.
	Places     Places
	Gap, Space int
	Under      lipgloss.Style
	// Marker goes before the first row of the text, and MarkerRest before the others.
	// They're as wide as each other, and drawn in MarkerStyle, by the tone of the mode
	// that's on.
	Marker, MarkerRest string
	MarkerStyle        func(tone style.Tone) lipgloss.Style
	// Tint returns the frame in the tone of the mode that's on, while the composer has
	// focus and there's nothing wrong. Nil leaves it as it is.
	Tint func(frame lipgloss.Style, tone style.Tone) lipgloss.Style
	// OneMode shows only the mode that's on, and a click on it goes to the next.
	OneMode bool

	// Known is the style of a command in the text, and of what's being completed.
	Known lipgloss.Style

	// Mode returns the style of the mode that's on, by its tone. ModeMark goes
	// before its name. ModeOff is the style of the others, and ModeHover of the one
	// under the pointer.
	Mode               func(tone style.Tone) lipgloss.Style
	ModeMark           string
	ModeOff, ModeHover lipgloss.Style
	// Badge is the style of the badge, and BadgeHover of one that can be clicked,
	// under the pointer.
	Badge, BadgeHover lipgloss.Style

	// Attachment is the style of an attachment, or in a disabled composer,
	// AttachmentOff, with AttachmentMark before its name.
	// Remove is the button that removes it, or a message from the queue, in
	// RemoveStyle, or under the pointer in RemoveHover.
	Attachment, AttachmentOff lipgloss.Style
	AttachmentMark            string
	Remove                    string
	RemoveStyle, RemoveHover  lipgloss.Style

	// Hint is the style of the keys at the bottom, and HintFor of what they do. Note
	// takes their place, for [Model.SetNote], and to say that a paste had hidden
	// characters in it.
	Hint, HintFor, Note lipgloss.Style
	Counter             lipgloss.Style
	// Send is the button that sends the message or queues it, and SendOff the same
	// while there's nothing to send. Stop is the button that stops the program.
	Send, SendHover, SendOff lipgloss.Style
	Stop, StopHover          lipgloss.Style

	// Queue is the box of the messages that wait, with QueueTitle on its top edge. It
	// shows QueueRows of them at most, and QueueMore says how many more there are.
	// QueueNumber is the style of their numbers, and QueueText of their text, or under
	// the pointer, QueueHover.
	Queue, QueueTitle, QueuePaused, QueueMore lipgloss.Style
	QueueNumber, QueueText, QueueHover        lipgloss.Style
	QueueRows                                 int
}

// text returns the styles of the text area, which has no frame of its own.
func (s *Styles) text() input.Styles {
	in := s.Input
	_, in.Field, _ = s.Input.State(false, false, false)
	_, in.Focused, _ = s.Input.State(true, false, false)
	_, in.Disabled, _ = s.Input.State(false, false, true)
	return in
}

// iconStyles returns the styles of icons on sc.
func iconStyles(sc style.Scope) func(style.Tone) lipgloss.Style {
	return func(t style.Tone) lipgloss.Style {
		if t == style.Neutral {
			return sc.Muted()
		}
		return sc.ToneText(t)
	}
}

// DefaultStyles returns the styles for drawing on sc, in the [Boxed] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Boxed) }

// StylesFor returns the styles of a composer in look, for drawing on sc. The menu is on
// the [style.Overlay] layer, as that of a [dropdown.Combo] is.
func StylesFor(sc style.Scope, look Look) Styles {
	on, soft := sc, style.Idle
	if look == Inset {
		on = sc.Theme().On(style.Inset)
		// A focused well can be as strong as a soft fill at rest, and too strong for
		// subtle text.
		soft = style.Active
	}
	muted, subtle := on.Muted(), on.Subtle()
	if look == Inset {
		muted, subtle = on.Text(), on.Muted()
	}
	menu := sc.Theme().On(style.Overlay)
	button := func(t style.Tone, v style.Variant, st style.State) lipgloss.Style {
		return on.Tone(t, v, st).Padding(0, 1)
	}
	field := input.Look(look)
	if look > Inline {
		field = input.Inline
	}
	s := Styles{
		MenuStyles: dropdown.ComboStylesFor(sc, field).MenuStyles,
		Title:      menu.Muted().Bold(true),
		Status:     menu.Subtle().Italic(true),
		StatusErr:  menu.ToneText(style.Danger),
		Keys:       menu.Muted(),
		KeysFor:    menu.Subtle(),
		Icon:       iconStyles(menu),
		CursorIcon: iconStyles(sc.Theme().On(style.SelectedRow)),

		Input:  input.StylesFor(sc, field),
		Places: Places{Note: Bottom, Hints: Bottom, Counter: Bottom, Buttons: Bottom},
		Space:  1,
		Known:  on.ToneText(style.Primary).Bold(true),

		Mode:       func(t style.Tone) lipgloss.Style { return button(t, style.Solid, style.Idle).Bold(true) },
		ModeMark:   "▸ ",
		ModeOff:    muted.Padding(0, 1),
		ModeHover:  on.Text().Bold(true).Padding(0, 1),
		Badge:      muted.Padding(0, 1),
		BadgeHover: on.Text().Bold(true).Padding(0, 1),

		Attachment:     on.Tone(style.Neutral, style.Soft, soft).Bold(false).Foreground(on.Text().GetForeground()),
		AttachmentOff:  on.Tone(style.Neutral, style.Soft, style.Disabled),
		AttachmentMark: "▣",
		Remove:         "×",
		RemoveStyle:    muted,
		RemoveHover:    on.ToneText(style.Danger).Bold(true),

		Hint:    muted,
		HintFor: subtle,
		Note:    on.ToneText(style.Warning),
		Counter: subtle,

		Send:      button(style.Success, style.Solid, style.Idle),
		SendHover: button(style.Success, style.Solid, style.Hover),
		SendOff:   subtle.Padding(0, 1),
		Stop:      button(style.Danger, style.Soft, style.Idle),
		StopHover: button(style.Danger, style.Soft, style.Hover),

		Queue:       sc.Frame(style.Neutral, style.Idle).Padding(0, 1),
		QueueTitle:  sc.Muted(),
		QueuePaused: sc.ToneText(style.Warning),
		QueueMore:   sc.Subtle(),
		QueueNumber: sc.Subtle(),
		QueueText:   sc.Muted(),
		QueueHover:  sc.Text(),
		QueueRows:   3,
	}
	s.restyle(sc, look)
	return s
}
