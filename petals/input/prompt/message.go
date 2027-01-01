// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/input/textedit"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Message is what the user sends.
type Message struct {
	// Text is all of the text, with what its chips stand for, and without the
	// space around it.
	Text string
	// Commands are the commands in the text, in order, wherever they are. To get
	// the one that the message starts with, use [Message.Command].
	Commands []Command
	// Chips are the chips in the text, in order, such as mentions and long
	// pastes. The Data of a mention is that of its [Item].
	Chips []textedit.Chip
	// Attachments are the files and whatever else goes along with the text.
	Attachments []Attachment
	// Mode is the name of the mode it was sent in, if there are any.
	Mode string

	shown string            // the text with the labels of its chips
	draft textedit.Snapshot // what was in the field, if shown is set
}

// Shown returns the text as the user saw it, with the labels of its chips. It suits
// a transcript, where a long paste would take a lot of room.
func (m Message) Shown() string {
	if m.shown == "" {
		return m.Text
	}
	return m.shown
}

// Attachment is something that goes along with a message, such as a file.
type Attachment struct {
	Name string
	// Mark goes before the name, in place of that of the [Styles].
	Mark string
	// Data is the program's own, such as the file.
	Data any
}

// trim returns s without the space around it, apart from that at the start of its first line.
func trim(s string) string {
	s = strings.TrimRight(s, " \t\n")
	for {
		line, rest, ok := strings.Cut(s, "\n")
		if !ok || strings.TrimSpace(line) != "" {
			return s
		}
		s = rest
	}
}

// Message returns what's in the composer, as it would be sent.
func (m *Model) Message() Message {
	ed := m.area.Editor()
	value := strings.TrimRight(ed.Value(), " \t\n")
	text := trim(value)
	msg := Message{
		Text:        text,
		Commands:    m.commands(text, len(value)-len(text)),
		Attachments: slices.Clone(m.attached),
		Mode:        m.Mode(),
		shown:       trim(ed.Shown()),
		draft:       ed.Snapshot(),
	}
	for _, c := range ed.Chips() {
		msg.Chips = append(msg.Chips, c.Chip)
	}
	return msg
}

// SetMessage replaces what's in the composer with msg, for example to have the user
// try again after it couldn't be sent. It doesn't send a [ChangeMsg].
func (m *Model) SetMessage(msg Message) *Model {
	if msg.shown != "" {
		m.area.Editor().Restore(msg.draft)
	} else {
		m.area.SetValue(msg.Text)
	}
	m.attached = slices.Clone(msg.Attachments)
	m.SetMode(msg.Mode)
	m.settled()
	return m
}

// SetText replaces the text, and puts the caret at its end. The attachments stay. It
// doesn't send a [ChangeMsg].
func (m *Model) SetText(s string) *Model {
	m.area.SetValue(s)
	m.settled()
	return m
}

// Text returns the text, with what its chips stand for.
func (m *Model) Text() string { return m.area.Value() }

// Attach adds attachments, which are drawn above the text.
func (m *Model) Attach(as ...Attachment) *Model {
	m.attached = append(m.attached, as...)
	return m
}

// Detach removes the attachment at i of [Model.Attachments].
func (m *Model) Detach(i int) *Model {
	if i >= 0 && i < len(m.attached) {
		m.attached = slices.Delete(slices.Clone(m.attached), i, i+1)
	}
	return m
}

// Attachments returns the attachments of the message being written.
func (m *Model) Attachments() []Attachment { return slices.Clone(m.attached) }

// blank reports whether there's nothing to send.
func (m *Model) blank() bool {
	ed := m.area.Editor()
	return len(m.attached) == 0 && len(ed.Chips()) == 0 && m.lead().Line == ed.Len()
}

// bare reports whether there's nothing at all in the composer.
func (m *Model) bare() bool { return len(m.attached) == 0 && m.area.Editor().Empty() }

// reset empties the composer.
func (m *Model) reset() {
	m.area.SetValue("")
	m.attached = nil
	m.settled()
}

// Submit sends what's in the composer, as the user would: if the program is busy, it
// goes in the queue instead.
func (m *Model) Submit() tea.Cmd {
	closed := m.closeMenu()
	if m.blank() {
		if m.busy || len(m.queue) == 0 {
			return closed
		}
		return tea.Batch(closed, m.sendNext())
	}
	msg := m.Message()
	if m.history != nil {
		m.history.Add(msg.Text)
	}
	m.reset()
	m.paused = false
	if m.busy {
		m.queue = append(m.queue, msg)
		return closed
	}
	return tea.Batch(closed, m.send(msg))
}

func (m *Model) send(msg Message) tea.Cmd {
	out := SubmitMsg{ID: m.ID(), Message: msg}
	if m.onSubmit != nil {
		return m.onSubmit(out)
	}
	return func() tea.Msg { return out }
}

func (m *Model) sendNext() tea.Cmd {
	msg := m.queue[0]
	m.queue, m.paused = slices.Clone(m.queue[1:]), false
	return m.send(msg)
}

// SetBusy sets whether the program is working on a message. While it is, messages
// are queued, and the user can stop it.
//
// Once it's done with a message, it calls SetBusy(false), which sends the next one of
// the queue, if there is one. Do so even for a message that took no time, such as a
// command, so that the queue goes on:
//
//	case prompt.SubmitMsg:
//		if msg.Command().Name == "clear" {
//			m.clear()
//			return m, m.prompt.SetBusy(false)
//		}
//		return m, tea.Batch(m.prompt.SetBusy(true), m.ask(msg.Message))
//	case answeredMsg:
//		return m, m.prompt.SetBusy(false)
//
// After the user stopped the program, the queue waits until they send something, since
// what's in it may no longer make sense.
func (m *Model) SetBusy(busy bool) tea.Cmd {
	m.busy = busy
	if busy || m.paused || len(m.queue) == 0 {
		return nil
	}
	return m.sendNext()
}

// IsBusy reports whether the program is working on a message.
func (m *Model) IsBusy() bool { return m.busy }

// Stop asks the program to stop, as the user would, and pauses the queue.
func (m *Model) Stop() tea.Cmd {
	if !m.busy {
		return nil
	}
	m.paused = len(m.queue) > 0
	msg := StopMsg{ID: m.ID()}
	if m.onStop != nil {
		return m.onStop(msg)
	}
	return func() tea.Msg { return msg }
}

// Queue returns the messages that wait for the program to be done, the next one first.
func (m *Model) Queue() []Message { return slices.Clone(m.queue) }

// SetQueue replaces the messages that wait.
func (m *Model) SetQueue(msgs ...Message) *Model {
	m.queue = slices.Clone(msgs)
	m.paused = m.paused && len(msgs) > 0
	return m
}

// unqueue drops the message at i of the queue.
func (m *Model) unqueue(i int) {
	if i >= 0 && i < len(m.queue) {
		m.SetQueue(slices.Delete(slices.Clone(m.queue), i, i+1)...)
	}
}

// editQueued puts the message at i of the queue back in the composer. What's in there
// takes its place in the queue. The command is for the mode, which is the one it was sent in.
func (m *Model) editQueued(i int) tea.Cmd {
	if i < 0 || i >= len(m.queue) {
		return nil
	}
	msg, q := m.queue[i], slices.Clone(m.queue)
	if m.blank() {
		q = slices.Delete(q, i, i+1)
	} else {
		q[i] = m.Message()
	}
	was := m.mode
	m.SetQueue(q...).SetMessage(msg)
	if m.mode == was {
		return nil
	}
	return m.modeChanged()
}

// Tokens is a [Model.Counter] of about how many tokens the text has for a language
// model. The exact number depends on the model, and only its tokenizer knows it.
func Tokens(text string) string {
	if text == "" {
		return ""
	}
	// English has about four letters for each. Other scripts have fewer, often just one.
	ascii, other := 0, 0
	for _, r := range text {
		if r < 0x80 {
			ascii++
		} else {
			other++
		}
	}
	return "~" + counted((ascii+3)/4+other, "token")
}

// Characters is a [Model.Counter] of how many characters the text has.
func Characters(text string) string {
	if text == "" {
		return ""
	}
	n := 0
	for text != "" {
		g, _ := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		text = text[max(len(g), 1):]
		n++
	}
	return counted(n, "character")
}

func counted(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}
