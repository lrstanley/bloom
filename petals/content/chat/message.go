// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/media/picture"
)

// Role is who a message is from.
type Role uint8

const (
	// User is the person who uses the program.
	User Role = iota
	// Assistant is the agent, or anyone else the user talks to.
	Assistant
	// System is the program itself.
	System
)

var roleNames = [...]string{"user", "assistant", "system"}

// String returns the role's name, such as "assistant".
func (r Role) String() string { return nameOf(roleNames[:], uint8(r), "role") }

// Message is one message of a conversation.
type Message struct {
	Role Role
	// Name is who it's from, such as "claude". If it's empty, that's "you", "assistant" or
	// "system", by the role.
	Name string
	// Time is when it was sent. A zero time isn't shown.
	Time time.Time
	// Parts are what's in it, in order.
	Parts []Part
}

// Part is a part of a message: a [Text], a [Reasoning], a [Tool], an [Image], a [Notice] or a
// [Widget].
type Part interface{ part() }

// Text is what the message says. See [Model.Format] to show it as Markdown.
type Text string

// Reasoning is what the agent thought before it went on.
type Reasoning struct {
	Text string
	// Took is how long that took. Zero leaves it out.
	Took time.Duration
}

// Image is a picture, such as one that the user attached. What it's called is its text, as
// set with [picture.Picture.Alt].
type Image struct{ Picture *picture.Picture }

// Notice is a line about the conversation, such as that it was made shorter.
type Notice struct {
	Text string
	Tone style.Tone
}

// Widget is anything else, such as a question with buttons. It's as tall as Child is in the
// width it gets. Text is what [Entry.Text] has for it.
type Widget struct {
	Child bloom.Child
	Text  string
}

// Kind is what a tool does. It decides what's shown of a call, and what a group of calls says.
type Kind uint8

const (
	// Other is for anything that isn't one of these.
	Other Kind = iota
	// Run runs a command, which is the call's Arg.
	Run
	// Read looks at a file, and List and Search at many.
	Read
	List
	Search
	// Edit changes files.
	Edit
	// Fetch gets something from the network.
	Fetch
	// Delegate has another agent do something.
	Delegate
)

var kindNames = [...]string{"other", "run", "read", "list", "search", "edit", "fetch", "delegate"}

// String returns the kind's name, such as "run".
func (k Kind) String() string { return nameOf(kindNames[:], uint8(k), "kind") }

// MarshalText implements [encoding.TextMarshaler], for the settings of a program.
func (k Kind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (k *Kind) UnmarshalText(text []byte) error { return parseName(k, kindNames[:], text, "kind") }

// Status is how far the call of a tool is.
type Status uint8

const (
	// Done is for a call that ended well.
	Done Status = iota
	// Queued is for one that hasn't started, and Waiting for one that the user has to allow.
	Queued
	Waiting
	// Running is for one that has started.
	Running
	// Failed is for one that ended with an error, and Canceled for one that was stopped.
	Failed
	Canceled
)

var statusNames = [...]string{"done", "queued", "waiting", "running", "failed", "canceled"}

// String returns the status's name, such as "running".
func (s Status) String() string { return nameOf(statusNames[:], uint8(s), "status") }

// Ended reports whether the call is over, whether it went well or not.
func (s Status) Ended() bool { return s == Done || s == Failed || s == Canceled }

// Tool is the call of a tool.
type Tool struct {
	Kind Kind
	// Name is what the tool is called, such as "Bash".
	Name string
	// Arg is what it was called with: the command, the path or what was searched for. It
	// can have several lines.
	Arg string

	Status Status
	// Note says how it went in a few words, such as "3 failed".
	Note string
	// Started is when a running call started, and Took how long an ended one took. Zero
	// leaves them out.
	Started time.Time
	Took    time.Duration

	// Output is what came back. It can have the colors of a terminal.
	Output string
	// File is the name of the file that Output is from, such as "main.go", which decides
	// how it's highlighted. Line is the number of its first line. 0 shows no numbers.
	File string
	Line int
	// Diff are the changes that the call made, and Images the pictures that came back.
	Diff   []diff.File
	Images []*picture.Picture
}

func (Text) part()      {}
func (Reasoning) part() {}
func (Tool) part()      {}
func (Image) part()     {}
func (Notice) part()    {}
func (Widget) part()    {}

// fold is what the user did with a part.
type fold uint8

const (
	unset  fold = iota // it's as the options say
	opened             // all of it shows
	closed             // only its first line does
)

// part is a part of a message, with what it takes to show it. A session can have a great many
// of them, so what's only for those in sight is in view.
type part struct {
	kind  partKind
	fold  fold
	tail  bool // the text or the output can still get longer
	group fold // whether all of the group that starts here shows

	// run is how many parts there are from this one to the last of its group, or behind the
	// first one, how many there are to that, as a negative number.
	run int32
	// rev counts the changes. size has what the height is estimated from.
	rev  uint32
	size textSize

	text  string // of a text, or the output of a tool
	added *strings.Builder
	late  int   // how many bytes at the end of it don't show yet
	tool  *Tool // also for Reasoning, which has only the times of it
	image *picture.Picture
	note  Notice
	own   Widget

	view *view
}

type partKind uint8

const (
	textPart partKind = iota
	reasoningPart
	toolPart
	imagePart
	noticePart
	widgetPart
)

// newPart returns p with its text measured.
func newPart(p Part) *part {
	out := &part{}
	switch p := p.(type) {
	case Text:
		out.kind, out.text = textPart, string(p)
	case Reasoning:
		out.kind, out.text, out.tool = reasoningPart, p.Text, &Tool{Took: p.Took}
	case Tool:
		out.kind, out.text, out.tool = toolPart, p.Output, &p
		p.Output = "" // it would otherwise keep the old one as more comes in
	case Image:
		out.kind, out.image = imagePart, p.Picture
	case Notice:
		out.kind, out.note = noticePart, p
	case Widget:
		out.kind, out.own = widgetPart, p
	}
	out.size = sizeOf(out.text)
	return out
}

// public returns the part as the program gave it.
func (p *part) public() Part {
	switch p.kind {
	case reasoningPart:
		return Reasoning{Text: p.text, Took: p.tool.Took}
	case toolPart:
		t := *p.tool
		t.Output = p.text
		return t
	case imagePart:
		return Image{p.image}
	case noticePart:
		return p.note
	case widgetPart:
		return p.own
	case textPart:
	}
	return Text(p.text)
}

// write adds s to the text.
func (p *part) write(s string) {
	if p.added == nil {
		p.added = &strings.Builder{}
		_, _ = p.added.WriteString(p.text)
	}
	_, _ = p.added.WriteString(s)
	p.text = p.added.String()
	p.size.add(s)
	p.rev++
}

func nameOf(names []string, i uint8, kind string) string {
	if int(i) < len(names) {
		return names[i]
	}
	return kind + "(" + strconv.Itoa(int(i)) + ")"
}
