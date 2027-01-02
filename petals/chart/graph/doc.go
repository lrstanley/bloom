// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package graph shows nodes and the edges between them, such as the jobs of a pipeline, the
// tasks that wait for each other, or services that call each other.
//
//	m.jobs = graph.New(
//		[]graph.Node{
//			{Text: "lint", Detail: "12s", Status: graph.OK},
//			{Text: "build", Detail: "38s", Status: graph.Running},
//			{Text: "deploy", Status: graph.Queued},
//		},
//		[]graph.Edge{{From: "lint", To: "deploy"}, {From: "build", To: "deploy"}},
//	).FocusFrom(&m.focus)
//
// The [Model] finds a place for all of them. What's first is on the left, and each edge goes to
// the right. If there's more than fits, a drag moves it. The arrows go from node to node, and a
// click opens one.
//
// # Nodes
//
// A [Node] has a name, a detail under it, and a [Status], which gives it a glyph and a color. An
// [Edge] goes from the [Node.Key] of one to that of another. Without a key, that's the name.
// Edges can go in circles: one that closes a circle goes back.
//
// [Model.SetNodes] replaces them, for example when a job is done. What's selected stays where it
// is on screen.
//
// The selected node has its edges lit. [Model.Reach] lights more: all that comes after it,
// directly or not, such as the jobs that it holds up, or all that comes before it. The rest is
// then dim. The user can change that with a key.
//
// # Groups
//
// Nodes with the same [Node.Group] have a line around them. A click on its name folds the group
// to a single node, with how many there are and the status that matters the most of them, and a
// click on that unfolds it. [Model.SetGroups] gives groups a name and a detail, and
// [Model.SetFolded] folds them from code:
//
//	m.jobs.SetGroups(graph.Group{Key: "tests", Text: "Tests", Detail: "4 jobs · 41s"}).
//		SetFolded("tests", true)
//
// An edge to or from the key of a group is for all of it. A graph that's [Free] has no lines
// around its groups, but they can be folded.
//
// # Flows and looks
//
// [Model.Flow] sets which way the graph goes: to the [Right], or [Down]. [Free] is for one that
// doesn't go one way. Its nodes push each other apart, and its edges pull them together. They
// always end up in the same places. A drag of a node moves its neighbors along, and it stays
// where it's dropped. Nodes are there at once unless the program runs [Model.Settle], which
// shows them on their way:
//
//	case sceneMsg: // in Update
//		return m, m.services.Settle()
//
// [Model.Look] draws nodes as boxes, or [Compact], with a single line for each.
//
// Without colors, a status has its glyph, the edges of the selected node are thicker, and it's
// in a thicker box.
//
// # Messages
//
// The graph sends a [MoveMsg], an [ActivateMsg] and a [FoldMsg], or runs [Model.OnMove],
// [Model.OnActivate] and [Model.OnFold]. [Model.SetCursor] selects a node from code, and sends
// nothing.
//
// # Keys
//
// While it has focus, the graph handles these keys (see [KeyMap]):
//
//	graph.left       left         go to the nearest node that way (also h)
//	graph.right      right        (also l)
//	graph.up         up           (also k)
//	graph.down       down         (also j)
//	graph.first      home         go to the first node
//	graph.last       end          go to the last one
//	graph.next       .            go to the next one, in the order that the graph goes
//	graph.prev       ,            go to the one before
//	graph.open       enter        activate the node, or unfold the group
//	graph.fold       space        fold the group that the node is in, or unfold it
//	graph.reach      t            change what lights up with the node
//	graph.pan-left   shift+left   move the graph (also H)
//	graph.pan-right  shift+right  (also L)
//	graph.pan-up     shift+up     (also K)
//	graph.pan-down   shift+down   (also J)
//	graph.reset      0            go back to the start
//	graph.clear      esc          select nothing
//
// The wheel moves the graph too, and hands on what's past its end.
package graph
