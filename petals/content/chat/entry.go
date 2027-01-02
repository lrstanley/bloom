// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"slices"
	"strings"
	"time"

	"bloomfx.dev/petals/content/diff"
)

// Entry is a message in a [Model]. Use it to add to the message while it's being written.
type Entry struct {
	m     *Model
	role  Role
	name  string
	time  time.Time
	parts []*part

	open    bool      // it's still being written
	started time.Time // when it was opened
	born    time.Time // when it came in, for its effect, or zero

	index int // in the model, or -1 once it's removed
	first int // the unit of its name. Those of its parts come after it, and then that of its end.
}

// Role returns who the message is from.
func (e *Entry) Role() Role { return e.role }

// Index returns which of the messages it is, or -1 if it was removed.
func (e *Entry) Index() int { return e.index }

// Message returns the message as it is now, for example to keep it in a file. Give it to
// [Model.SetMessages] to show it again.
func (e *Entry) Message() Message {
	msg := Message{Role: e.role, Name: e.name, Time: e.time, Parts: make([]Part, len(e.parts))}
	for i, p := range e.parts {
		msg.Parts[i] = p.public()
	}
	return msg
}

// Text returns what the message says, as it was written: its texts, and those of its widgets.
// That's what the button and the key to copy it copy.
func (e *Entry) Text() string {
	var texts []string
	for _, p := range e.parts {
		switch {
		case p.kind == textPart:
			texts = append(texts, strings.Trim(p.text, "\n"))
		case p.kind == widgetPart && p.own.Text != "":
			texts = append(texts, p.own.Text)
		}
	}
	return strings.Join(texts, "\n\n")
}

// Open reports whether the message is still being written.
func (e *Entry) Open() bool { return e.open }

// Write adds to the text of the message. If its last part isn't a text, or if something else
// was added since, this starts another one. After [Entry.Done], the message isn't being written
// again, and it takes another Done to end what's added.
func (e *Entry) Write(text string) { e.write(textPart, text) }

// Think adds to what the agent thinks. Anything else that's added to the message ends that
// thought, as does [Entry.Done].
func (e *Entry) Think(text string) { e.write(reasoningPart, text) }

func (e *Entry) write(kind partKind, text string) {
	if text == "" {
		return
	}
	p := e.last()
	if p == nil || p.kind != kind || !p.tail {
		p = &part{kind: kind, tail: true}
		if kind == reasoningPart {
			p.tool = &Tool{Started: e.m.now()}
		}
		e.push(p)
	}
	p.write(text)
	if e.index >= 0 {
		e.m.wrote(p, text)
	}
	e.m.unseen(e.unit(len(e.parts) - 1))
}

// last returns the last part, or nil.
func (e *Entry) last() *part {
	if len(e.parts) == 0 {
		return nil
	}
	return e.parts[len(e.parts)-1]
}

// settle ends the part that's being written.
func (e *Entry) settle() {
	if p := e.last(); p != nil && p.tail && p.kind != toolPart {
		p.tail = false
		p.rev++
		e.m.unseen(e.unit(len(e.parts) - 1)) // Markdown can read in another way once it's whole
		if p.kind == reasoningPart {
			p.tool.Took = e.m.now().Sub(p.tool.Started)
			e.m.glideFrom(e.unit(len(e.parts) - 1))
		}
	}
}

func (e *Entry) push(p *part) {
	e.settle()
	e.parts = append(e.parts, p)
	e.m.pushed(e)
}

// Add adds a part, which is complete. For one that isn't, see [Entry.Write], [Entry.Think] and
// [Entry.Call].
func (e *Entry) Add(p Part) { e.push(newPart(p)) }

// Call adds the call of a tool, and returns it for what comes of it.
func (e *Entry) Call(t Tool) *Call {
	if t.Status == Running && t.Started.IsZero() {
		t.Started = e.m.now()
	}
	p := newPart(t)
	p.tail = !t.Status.Ended()
	e.push(p)
	c := &Call{e: e, p: p, at: len(e.parts) - 1}
	e.track(c.p)
	return c
}

// Done says that the message is complete. Calls that are still going on are canceled.
func (e *Entry) Done() {
	e.settle()
	for i, p := range e.parts {
		if p.kind == toolPart && !p.tool.Status.Ended() {
			(&Call{e: e, p: p, at: i}).end(Canceled, "")
		}
	}
	if !e.open {
		return
	}
	e.open = false
	e.m.open--
	e.m.changed(e.end())
}

// unit returns the unit of part i, or -1 if the message was removed. An agent can still be
// writing it then.
func (e *Entry) unit(i int) int {
	if e.index < 0 {
		return -1
	}
	return e.first + 1 + i
}

// track notes whether a call is going on.
func (e *Entry) track(p *part) {
	if e.index < 0 || p.tool.Status.Ended() {
		delete(e.m.live, p)
	} else {
		e.m.live[p] = true
	}
}

// leave ends the message and has it know that it's no longer in the conversation.
func (e *Entry) leave() {
	e.index = -1
	for _, p := range e.parts {
		delete(e.m.live, p)
	}
	e.Done()
}

// end returns the unit after the last part.
func (e *Entry) end() int { return e.first + 1 + len(e.parts) }

// Remove takes the message out of the conversation.
func (e *Entry) Remove() {
	if e.index < 0 {
		return
	}
	m := e.m
	m.entries = slices.Delete(m.entries, e.index, e.index+1)
	e.leave()
	m.rebuild()
}

// Call is the call of a tool in a message.
type Call struct {
	e  *Entry
	p  *part
	at int
}

// Tool returns the call as it is now.
func (c *Call) Tool() Tool {
	t, _ := c.p.public().(Tool)
	return t
}

// Write adds to what came back.
func (c *Call) Write(output string) {
	if output == "" {
		return
	}
	c.p.write(output)
	c.e.m.unseen(c.e.unit(c.at))
}

// Set changes the call. fn gets it without its output, and can set that to replace it. If fn
// leaves it empty, the output stays as it was.
//
//	call.Set(func(t *chat.Tool) { t.Status, t.Note = chat.Waiting, "allow this?" })
func (c *Call) Set(fn func(t *Tool)) {
	p, t := c.p, c.p.tool
	was, file, changes := t.Status, t.File, t.Diff
	fn(t)
	if v := p.view; v != nil {
		if t.File != file {
			v.text, v.cut = nil, nil // it's highlighted in another way
		}
		if len(t.Diff) != len(changes) || len(t.Diff) > 0 && &t.Diff[0] != &changes[0] {
			v.diff = nil
		}
	}
	if t.Output != "" {
		p.text, p.added, p.size, t.Output = t.Output, nil, sizeOf(t.Output), ""
	}
	if t.Status == Running && was != Running && t.Started.IsZero() {
		t.Started = c.e.m.now()
	}
	if t.Status.Ended() && !was.Ended() && t.Took == 0 && !t.Started.IsZero() {
		t.Took = c.e.m.now().Sub(t.Started)
	}
	p.tail = !t.Status.Ended()
	p.rev++
	c.e.track(p)
	c.e.m.unseen(c.e.unit(c.at))
	if t.Status.Ended() != was.Ended() {
		c.e.m.glideFrom(c.e.unit(c.at))
	}
	// It can also leave a group because it has a diff or pictures now.
	if c.e.index >= 0 && (t.Status.Ended() || was.Ended()) {
		c.e.regroup(c.at)
	}
}

// Diff sets what the call changed.
func (c *Call) Diff(files ...diff.File) { c.Set(func(t *Tool) { t.Diff = files }) }

// Done says that the call went well. note says how, such as "12 files", or is "".
func (c *Call) Done(note string) { c.end(Done, note) }

// Fail says that it didn't. note says why.
func (c *Call) Fail(note string) { c.end(Failed, note) }

// Cancel says that it was stopped.
func (c *Call) Cancel() { c.end(Canceled, "") }

func (c *Call) end(s Status, note string) {
	c.Set(func(t *Tool) {
		if t.Status = s; note != "" {
			t.Note = note
		}
	})
}

// regroup finds the group that part i is in now.
func (e *Entry) regroup(i int) {
	if i < 0 || i >= len(e.parts) {
		return
	}
	in := func(i int) bool {
		p := e.parts[i]
		return p.kind == toolPart && e.m.opts.Group.has(p.tool) && e.m.opts.detail(p.tool) != Hidden
	}
	from, to := i, i
	for from > 0 && in(from-1) {
		from--
	}
	for to < len(e.parts)-1 && in(to+1) {
		to++
	}
	if in(i) {
		e.join(from, to)
		return
	}
	e.parts[i].run = 0
	e.m.changed(e.unit(i))
	if from < i {
		e.join(from, i-1)
	}
	if to > i {
		e.join(i+1, to)
	}
}

// join makes one group of the parts from one to another.
func (e *Entry) join(from, to int) {
	for i := from; i <= to; i++ {
		e.parts[i].run = int32(from - i) //nolint:gosec // There are far fewer.
		e.m.changed(e.unit(i))
	}
	if to > from {
		e.parts[from].run = int32(to - from) //nolint:gosec // There are far fewer.
	}
}

// group returns the first part of the group that part i is in, and how many parts it has. A
// part that's on its own is in a group of 1.
func (e *Entry) group(i int) (first, n int) {
	if r := int(e.parts[i].run); r < 0 {
		i += r
	}
	return i, int(e.parts[i].run) + 1
}
