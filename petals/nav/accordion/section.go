// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/unfold"
	tea "charm.land/bubbletea/v2"
)

// Section is a part of an [Accordion] that folds open and shut under its header.
// Make one with [NewSection]. It can be in one accordion at a time.
type Section struct {
	id       bloom.ID
	title    string
	badge    *feedback.Badge
	end      []bloom.Child
	body     bloom.Child
	disabled bool
	why      string

	of      *Accordion // the accordion it's in, or nil
	fold    unfold.Fold
	hovered bool
}

// NewSection returns a closed section with title on its header.
func NewSection(title string) *Section {
	return &Section{id: bloom.NewID("section"), title: title, fold: unfold.Rest(false)}
}

// ID returns the section's ID, which is the ID of its header's node in the frame.
// Focus it to focus the header.
func (s *Section) ID() bloom.ID { return s.id }

// SetID replaces the ID that [NewSection] made.
func (s *Section) SetID(id bloom.ID) *Section { s.id = id; return s }

// Title sets what's on the header. A title that doesn't fit is cut, and is whole in
// its tooltip.
func (s *Section) Title(title string) *Section { s.title = title; return s }

// Badge puts a badge at the end of the header, such as a status or a count, in tone
// t. If text is "", there's none. For one that looks different, give [Section.End] a
// [feedback.Badge].
func (s *Section) Badge(text string, t style.Tone) *Section {
	s.badge = nil
	if text != "" {
		s.badge = feedback.NewBadge(text).Tone(t)
	}
	return s
}

// End sets what else is at the end of the header, after the badge. Each child has
// one row. A click on one that handles clicks, such as a button, doesn't open or
// close the section, and it takes focus after the header if it's given the same
// focus.
func (s *Section) End(children ...bloom.Child) *Section { s.end = children; return s }

// Body sets what shows under the header while the section is open.
func (s *Section) Body(body bloom.Child) *Section { s.body = body; return s }

// Disabled sets whether the user can open and close the section. The keys skip the
// header of one they can't, and why is its tooltip, such as "needs admin". The
// program still can.
func (s *Section) Disabled(on bool, why string) *Section { s.disabled, s.why = on, why; return s }

// Opened sets whether the section is open, at once. Use it for how the section
// starts. For one that's on screen, use [Section.Open] and [Section.Close], which
// unfold and fold it.
func (s *Section) Opened(open bool) *Section {
	if !open {
		s.leave()
	}
	s.fold = unfold.Rest(open)
	if open && s.of != nil && s.of.single {
		for _, o := range s.of.sections {
			if o != s {
				o.Opened(false)
			}
		}
	}
	return s
}

// IsOpen reports whether the section is open. It isn't while it folds.
func (s *Section) IsOpen() bool { return s.fold.Shown() }

// Open opens the section, and closes the others in an accordion that's
// [Accordion.Single]. It doesn't run [Accordion.OnToggle].
func (s *Section) Open() tea.Cmd {
	cmds := []tea.Cmd{s.set(true)}
	if s.of != nil && s.of.single {
		for _, o := range s.of.sections {
			if o != s {
				cmds = append(cmds, o.Close())
			}
		}
	}
	return tea.Batch(cmds...)
}

// Close closes the section. If something in its body has the focus, the header takes
// it. It doesn't run [Accordion.OnToggle].
func (s *Section) Close() tea.Cmd {
	s.leave()
	return s.set(false)
}

// leave moves the focus from the body, which is about to close, to the header.
func (s *Section) leave() {
	switch {
	case !s.IsOpen() || s.of == nil || !s.of.within(s):
	case s.disabled:
		s.of.focus.Clear()
	default:
		s.of.focus.Set(s.id)
	}
}

func (s *Section) set(open bool) tea.Cmd {
	if s.of == nil {
		s.Opened(open) // it isn't on screen
		return nil
	}
	return s.fold.Set(open, s.of.styles.Get().Motion, s.of.now())
}

// Toggle opens the section, or closes it, as a click on its header does, which runs
// [Accordion.OnToggle]. It does nothing if the section is disabled.
func (s *Section) Toggle() tea.Cmd {
	if s.disabled {
		return nil
	}
	open := !s.IsOpen()
	cmd := s.Close
	if open {
		cmd = s.Open
	}
	move := cmd()
	if s.of == nil {
		return move
	}
	msg := ToggleMsg{ID: s.of.id, Section: s, Open: open}
	if s.of.onToggle != nil {
		return tea.Batch(move, s.of.onToggle(msg))
	}
	return tea.Batch(move, func() tea.Msg { return msg })
}

// bodyID is the ID of the body's node.
func (s *Section) bodyID() bloom.ID { return s.id.Sub("body") }

// nested returns the accordion that's the body of s, while the arrows can go into
// it: s is open, and both take focus from the same place. Otherwise it returns nil.
func (s *Section) nested() *Accordion {
	in, ok := s.body.(*Accordion)
	if !ok || in == nil || !s.IsOpen() || s.of == nil || s.of.focus == nil || in.focus != s.of.focus {
		return nil
	}
	return in
}
