// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// TitleMsg is sent when the program changes its title. It's as the program sent it.
type TitleMsg struct {
	ID    bloom.ID
	Title string
}

// DirMsg is sent when the program goes to another directory. Shells tell, if they're set up to.
type DirMsg struct {
	ID bloom.ID
	// Dir is a file URL or a path, as the program sent it.
	Dir string
}

// ProgressMsg is sent when the program says how far it is.
type ProgressMsg struct {
	ID       bloom.ID
	Progress Progress
}

// BellMsg is sent when the program rings the bell.
type BellMsg struct{ ID bloom.ID }

// NotifyMsg is sent when the program wants the user to know something. The texts are as the
// program sent them.
type NotifyMsg struct {
	Notification

	ID bloom.ID
}

// ClipboardMsg is sent when the program wants to copy a text, unless [View.ShareClipboard]
// has done that.
type ClipboardMsg struct {
	ID   bloom.ID
	Text string
}

// CommandMsg is sent when a command starts in a shell, and when it ends. Shells tell, if
// they're set up to.
type CommandMsg struct {
	Command

	ID bloom.ID
}

// ExitMsg is sent when the program has ended.
type ExitMsg struct {
	Exit

	ID bloom.ID
}

// LinkMsg is sent when the user clicks a link with the ctrl key held.
type LinkMsg struct {
	ID bloom.ID
	// URL is one with http, https or mailto.
	URL string
}

// CaptureMsg is sent when the user gives the keyboard to the program, or takes it back.
type CaptureMsg struct {
	ID       bloom.ID
	Captured bool
}

// copyMsg has a text that was selected.
type copyMsg struct {
	id   bloom.ID
	text string
}

// busyMsg moves the progress of unknown length.
type busyMsg struct{ id bloom.ID }

const (
	// bellFor is how long the bell is shown.
	bellFor = 200 * time.Millisecond
	// busyEvery is how often the progress of unknown length moves.
	busyEvery = 80 * time.Millisecond
)

// send returns a command that sends msg.
func (v *View) send(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

// Update handles a message, and reports whether it was for the view. Give it every message. It
// takes what comes from the program, what's pasted, the release of keys, and the focus of the
// window. It ignores keys that are pressed, which reach the view's node through
// [bloom.Root.Update].
func (v *View) Update(msg tea.Msg, _ *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case wokeMsg:
		if msg.r != v.run {
			return nil, false
		}
		return v.woke(), true
	case copyMsg:
		if msg.id != v.id || msg.text == "" {
			return nil, msg.id == v.id
		}
		return v.onCopy(msg.text), true
	case busyMsg:
		if msg.id != v.id {
			return nil, false
		}
		v.drawn.busy = false
		return v.busy(), true
	case tea.PasteMsg:
		if !v.Captured() {
			return nil, false
		}
		v.ClearSelection()
		v.run.paste(msg.Content)
		return nil, true
	case tea.KeyReleaseMsg:
		if !v.Captured() {
			return nil, false
		}
		v.run.key(msg)
		return nil, true
	case tea.FocusMsg:
		v.unfocused = false
	case tea.BlurMsg:
		v.unfocused = true
	}
	return nil, false
}

// woke takes what's new from the program, and waits for more.
func (v *View) woke() tea.Cmd {
	v.frame = v.run.take()
	events, exit := v.run.happened()
	cmds := []tea.Cmd{} // one after the other
	for _, e := range events {
		switch e := e.(type) {
		case Bell:
			v.rang = v.rang || !v.Focused() || v.unfocused
			v.bellUntil = time.Now().Add(bellFor)
			cmds = append(cmds, v.send(BellMsg{v.id}))
		case Notification:
			cmds = append(cmds, v.send(NotifyMsg{e, v.id}))
		case Clipboard:
			if v.noShare || !v.Captured() || v.unfocused {
				cmds = append(cmds, v.send(ClipboardMsg{v.id, e.Text}))
			} else {
				cmds = append(cmds, v.onCopy(e.Text))
			}
		case Command:
			cmds = append(cmds, v.send(CommandMsg{e, v.id}))
		}
	}
	was, now := v.state, v.frame.state
	if was.Title != now.Title {
		cmds = append(cmds, v.send(TitleMsg{v.id, now.Title}))
	}
	if was.Dir != now.Dir {
		cmds = append(cmds, v.send(DirMsg{v.id, now.Dir}))
	}
	if was.Progress != now.Progress {
		cmds = append(cmds, v.send(ProgressMsg{v.id, now.Progress}))
	}
	v.state = now
	if v.selection != 0 && v.frame.unselect == v.selection {
		v.selection = 0
	}
	if exit != nil && v.exit == nil {
		v.exit = exit
		cmds = append(cmds, v.send(ExitMsg{*exit, v.id}))
		if panicked(exit.Err) {
			cmds = append(cmds, tea.ClearScreen) // it was written to the terminal
		}
	}
	out := []tea.Cmd{v.run.listen, v.busy()}
	if time.Now().Before(v.bellUntil) {
		out = append(out, redraw.After(bellFor))
	}
	if len(cmds) > 0 {
		out = append(out, tea.Sequence(cmds...))
	}
	return tea.Batch(out...)
}
