// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"cmp"
	"strconv"

	"bloomfx.dev/bloom/style"
)

// Status is how what a node stands for is doing. Each has a glyph and a color.
type Status uint8

const (
	// None is for a node without a status, which has no glyph.
	None Status = iota
	// OK is done, and fine: ✓.
	OK
	// Warning is done, but something isn't right: !.
	Warning
	// Running is under way: ●.
	Running
	// Failed is ✗.
	Failed
	// Queued waits for something: ○.
	Queued
	// Skipped won't run: ⊘.
	Skipped
)

var statusNames = [...]string{"none", "ok", "warning", "running", "failed", "queued", "skipped"}

// String returns the name of the status, such as "ok".
func (s Status) String() string {
	if int(s) < len(statusNames) {
		return statusNames[s]
	}
	return "status(" + strconv.Itoa(int(s)) + ")"
}

// Statuses returns every status but [None].
func Statuses() []Status { return []Status{OK, Warning, Running, Failed, Queued, Skipped} }

// Tone returns the tone of what has the status.
func (s Status) Tone() style.Tone {
	switch s {
	case OK:
		return style.Success
	case Warning:
		return style.Warning
	case Running:
		return style.Info
	case Failed:
		return style.Danger
	case None, Queued, Skipped:
	}
	return style.Neutral
}

// Node is a box of a [Model].
type Node struct {
	// Key tells the node from the others, in an [Edge] and when the nodes are replaced. If it's
	// empty, that's Text. No two nodes should have the same one.
	Key string
	// Text is the name of the node, and Detail what's under it, such as how long it took.
	Text, Detail string
	// Status is how it's doing.
	Status Status
	// Tone is the color of the node, in place of that of its status.
	Tone style.Tone
	// Group is the key of the group it's in, if any (see [Model.SetGroups]).
	Group string
}

func (n *Node) key() string { return cmp.Or(n.Key, n.Text) }

// tone returns the tone that the node is drawn in.
func (n *Node) tone() style.Tone { return cmp.Or(n.Tone, n.Status.Tone()) }

// Edge is a line from one node to another, such as to one that waits for it. Either can be a
// group too.
type Edge struct{ From, To string }

// Group is some of the nodes, which can be folded to a single one.
type Group struct {
	// Key is what nodes have as their [Node.Group]. It should differ from those of all nodes.
	Key string
	// Text is the name of the group. If it's empty, that's Key. Detail is what's under it while
	// it's folded.
	Text, Detail string
	// Status is how all of it is doing. [None] has that follow from its nodes: it's the one
	// that matters the most of them.
	Status Status
}

// sum returns the status of a group from that of its nodes.
func sum(nodes []Node, members []int) Status {
	var has [len(statusNames)]int
	for _, i := range members {
		if s := nodes[i].Status; int(s) < len(has) {
			has[s]++
		}
	}
	done := has[OK] + has[Warning] + has[Skipped]
	switch {
	case has[Failed] > 0:
		return Failed
	case has[Running] > 0, done > 0 && has[Queued] > 0:
		return Running
	case has[Queued] > 0:
		return Queued
	case has[Warning] > 0:
		return Warning
	case has[OK] > 0:
		return OK
	case has[Skipped] > 0:
		return Skipped
	}
	return None
}
