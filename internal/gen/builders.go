// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

// nodes are the exported node types of package bloom, in the order their
// builders are written. Each embeds meta, which the builders set.
//
// Noun is the noun used for the node in generated docs. Own marks a node
// with a Layout of its own, which bloom calls to lay it out. Every other
// node is given a Layout that returns the node itself, which bloom never
// calls.
//
//nolint:goconst // a type's name is written out where it is used.
var nodes = []node{
	{Type: "TextNode", Noun: "node"},
	{Type: "SlotNode", Noun: "slot"},
	{Type: "FlexNode", Noun: "row or column"},
	{Type: "GridNode", Noun: "grid"},
	{Type: "WrapNode", Noun: "flow"},
	{Type: "BoxNode", Noun: "box"},
	{Type: "RuleNode", Noun: "rule"},
	{Type: "CenterNode", Noun: "node"},
	{Type: "ScrollNode", Noun: "scroll"},
	{Type: "TransitionNode", Noun: "transition"},
	{Type: "DrawableNode", Noun: "node"},
	{Type: "OverlayNode", Noun: "overlay"},
	{Type: "LayerNode", Noun: "layer"},
	{Type: "ListNode", Noun: "list"},
	{Type: "ViewportNode", Noun: "viewport"},
	{Type: "MarqueeNode", Own: true, Noun: "marquee"},
	{Type: "SkeletonNode", Own: true, Noun: "skeleton"},
	{Type: "MinSizeNode", Own: true, Noun: "node"},
	{Type: "ScrollbarNode", Noun: "scrollbar"},
	{Type: "TooltipSinkNode", Noun: "sink"},
}

// builders are the builder methods the node types share, in the order they
// are written for each type. Every type has a builder, unless Only is set
// and does not name the type, or Except names it.
//
// Doc is the documentation of the builder. Its paragraphs are separated by
// blank lines, and are wrapped when written. It is a text/template executed
// with the node, so {{.Noun}} is the node's noun. Docs replaces Doc for the
// types it names, where something holds only for them.
var builders = []builder{
	{
		Name:   "ID",
		Params: "(id ID)",
		Body:   "n.id = id",
		Doc:    "ID sets the ID that focus and [Frame.Rect] use to find the {{.Noun}}.",
		Docs: map[string]string{
			"SlotNode":     "ID sets the ID that focus, layout animation, and [Frame.Rect] use to find the slot.",
			"LayerNode":    "ID sets the ID that focus, layout animation, anchoring, and [Frame.Rect] use to find the layer.",
			"ListNode":     "ID sets the ID that focus, [Frame.Rect], [Frame.List], and [ScrollbarOf] use to find the list.",
			"ViewportNode": "ID sets the ID that focus, [Frame.Rect], [Frame.Viewport], and [ScrollbarOf] use to find the viewport.",
			"ScrollbarNode": "ID sets the ID that focus and [Frame.Rect] use to find the scrollbar. The scrollbar is in the frame only " +
				"while it is drawn.",
		},
	},
	{
		Name:    "On",
		Params:  "(handlers ...on.Handler)",
		Body:    "n.handlers = with(n.handlers, handlers)",
		Imports: []string{"bloomfx.dev/bloom/on"},
		Doc:     "On adds mouse handlers to the {{.Noun}}. Make them with package [on].",
		Docs: map[string]string{
			"FlexNode": "On adds mouse handlers to the node. Make them with package [on]. They also take events on the gaps between " +
				"children.",
			"BoxNode": "On adds mouse handlers to the box. Make them with package [on]. The box takes events on its frame as well " +
				"as inside it. The positions given to handlers are relative to its outer corner.",
			"ListNode": "On adds mouse handlers to the list. Make them with package [on]. They also take events on the gaps between " +
				"items, for example from the wheel.",
			"ScrollbarNode": "On adds mouse handlers to the scrollbar. Make them with package [on]. They run alongside the handler of " +
				"[ScrollbarNode.OnScroll], and take events only while the scrollbar is drawn.",
		},
	},
	{
		Name:    "Keys",
		Params:  "(handlers ...key.Handler)",
		Body:    "n.keys = with(n.keys, handlers)",
		Imports: []string{"bloomfx.dev/bloom/key"},
		Doc: "Keys adds key handlers to the {{.Noun}}. Make them with package [key]. [Root.Key] gives them keys while the " +
			"{{.Noun}} or a node inside it has focus, starting with the innermost node. [Root.Bindings] lists their " +
			"bindings.\n\n" +
			"If the {{.Noun}} can't take focus, and isn't inside a node that can, its handlers take keys wherever the focus " +
			"is.",
		Docs: map[string]string{
			"ScrollbarNode": "Keys adds key handlers to the scrollbar. Make them with package [key]. They work only while the scrollbar " +
				"is drawn. See [Root.Key].",
		},
	},
	{
		Name: "Focusable",
		Body: "n.focusable = true",
		Doc:  "Focusable lets [Focus] move to the {{.Noun}}.",
		Docs: map[string]string{
			"ScrollbarNode": "Focusable lets [Focus] move to the scrollbar while it is drawn.",
		},
	},
	{
		Name: "Selectable",
		Body: "n.selectable, n.unselectable = true, false",
		// A drawable and a scrollbar have no text to select. A sink's text
		// is not known until the frame is drawn.
		Except: []string{"DrawableNode", "ScrollbarNode", "TooltipSinkNode"},
		Doc: "Selectable lets the user select text in the {{.Noun}} by dragging over it with the left button. It works as in " +
			"a terminal, but the selection is kept inside the {{.Noun}}. Holding alt as the drag starts selects a rectangle " +
			"of cells instead. See [Root.Selection] for the text selected.\n\n" +
			"The innermost selectable node under the pointer takes the drag, unless a node inside it has an [on.Drag] " +
			"handler.",
		Docs: map[string]string{
			"TextNode": "Selectable lets the user select text in the node by dragging over it with the left button. It works as in " +
				"a terminal, but the selection is kept inside the node. Holding alt as the drag starts selects a rectangle " +
				"of cells instead. See [Root.Selection] for the text selected. Text scrolled out of sight is selected as " +
				"well.\n\n" +
				"The innermost selectable node under the pointer takes the drag, unless a node inside it has an [on.Drag] " +
				"handler.",
			"BoxNode": "Selectable lets the user select text in the box by dragging over it with the left button. It works as in a " +
				"terminal, but the selection is kept inside the box. Holding alt as the drag starts selects a rectangle of " +
				"cells instead. See [Root.Selection] for the text selected. Only what is inside the box's frame is " +
				"selected.\n\n" +
				"The innermost selectable node under the pointer takes the drag, unless a node inside it has an [on.Drag] " +
				"handler.",
			"RuleNode": "Selectable lets the user select the text placed on the rule by dragging over it with the left button. " +
				"The line itself is never selected. See [Root.Selection] for the text selected.",
			"ListNode": "Selectable lets the user select text in the list by dragging over it with the left button. It works as in " +
				"a terminal, but the selection is kept inside the list. Holding alt as the drag starts selects a rectangle " +
				"of cells instead. See [Root.Selection] for the text selected.\n\n" +
				"The innermost selectable node under the pointer takes the drag, unless a node inside it has an [on.Drag] " +
				"handler.\n\n" +
				"A selection is kept by the indexes of the items it starts and ends in. It stays on those items as they " +
				"scroll out of sight and back, and includes the items between them, even ones the list does not build. " +
				"Dragging past the list's edge also selects the items that scroll into sight, when the list's [on.Scroll] " +
				"handler moves its offset. The text selected is that of every item covered, built or not.\n\n" +
				"When the list's items change, the selection keeps to the same indexes. It ends when one of its indexes is " +
				"past the count, or when the list leaves the frame.\n\n" +
				"A rectangle selected with alt held covers only cells in sight. Nothing is selected while a corner of it is " +
				"scrolled away.",
			"ViewportNode": "Selectable lets the user select text in the viewport by dragging over it with the left button. It works as " +
				"in a terminal, but the selection is kept inside the viewport. Holding alt as the drag starts selects a " +
				"rectangle of cells instead. A triple click selects the whole line, on all the rows it wraps to.\n\n" +
				"See [Root.Selection] for the text selected. It includes the lines scrolled out of sight, joins the rows of " +
				"a wrapped line again, and leaves out the gutters.\n\n" +
				"The selection is kept on the buffer's text, rather than on the rows drawn. It stays on the same text as " +
				"the viewport scrolls or wraps its lines differently, as lines are appended, and as the buffer is edited, " +
				"for example to remove the first lines of a capped log. Setting the buffer's content again, for example " +
				"with [Buffer.SetContent], clears it.",
		},
	},
	{
		Name:   "Unselectable",
		Body:   "n.selectable, n.unselectable = false, true",
		Except: []string{"DrawableNode", "ScrollbarNode", "TooltipSinkNode"},
		Doc: "Unselectable leaves the {{.Noun}} out of a selection around it. What is in it is neither highlighted nor " +
			"copied, for example a line number, a button, or a time beside the text. It takes the mouse and the focus as " +
			"before. A drag that starts on it selects the text around it, as one that starts on an empty cell does.\n\n" +
			"A node inside it that is selectable itself can still be selected in, on its own. Unselectable undoes an " +
			"earlier Selectable, and the other way around.",
	},
	{
		Name:   "Tooltip",
		Params: "(text string, opts ...TipOption)",
		Body:   "n.tip = newTooltip(text, opts)",
		Doc: "Tooltip gives the {{.Noun}} a tooltip showing text. A [Root] with tooltips on (see [WithTooltips]) draws it " +
			"beside the {{.Noun}} once the pointer has rested on the {{.Noun}}, or once a key press has moved the focus " +
			"onto it. With tooltips off, it does nothing. Empty text gives the {{.Noun}} no tooltip.\n\n" +
			"A node without a tooltip of its own shows that of the nearest node it is inside that has one. On a " +
			"[TextNode.Truncate] node, the tooltip shows in place of the full text the node was cut from. The text is drawn " +
			"without the escape sequences that [TextNode.Trusted] keeps.",
	},
	{
		Name: "NoTooltip",
		Body: "n.noTip = true",
		Doc: "NoTooltip stops the [TextNode.Truncate] nodes inside the {{.Noun}} from showing their full text as a tooltip " +
			"when they are cut to fit. Use it, for example, where the app shows the full text some other way.\n\n" +
			"A tooltip given with Tooltip still shows, on the {{.Noun}} or on a node inside it. So does the full text of a " +
			"node pinned open with TooltipOpen.",
		Docs: map[string]string{
			"TextNode": "NoTooltip stops the node from showing its full text as a tooltip when it is cut to fit with " +
				"[TextNode.Truncate]. Use it, for example, where the app shows the full text some other way.\n\n" +
				"A tooltip given with Tooltip still shows. So does the full text while the node is pinned open with " +
				"TooltipOpen.",
		},
	},
	{
		Name:   "TooltipOpen",
		Params: "(open bool)",
		Body:   "n.tipOpen = open",
		Doc: "TooltipOpen pins the {{.Noun}}'s tooltip open while open is true. Use it, for example, to show the full text " +
			"of a row the app has selected, which bloom does not know about.\n\n" +
			"A [Root] with tooltips on (see [WithTooltips]) shows the tooltip at once, without the pointer or the focus. " +
			"Keys and the pointer do not close it. It is the tooltip given with Tooltip, or without one, the full text of a " +
			"[TextNode.Truncate] node that was cut to fit. The full text shows even inside a node with NoTooltip, because " +
			"the app asked for it. Text that fits, and a {{.Noun}} without a tooltip, show nothing.\n\n" +
			"Several tooltips can be pinned at once. Each is placed where it covers none of the others or their nodes, and " +
			"one that fits nowhere is left out of the frame.",
	},
	{
		Name:    "HoverStyle",
		Params:  "(style lipgloss.Style)",
		Body:    "n.hover = &style",
		Imports: []string{"charm.land/lipgloss/v2"},
		// Only these types draw themselves with a style of their own.
		Only: []string{"TextNode", "BoxNode", "RuleNode"},
		Docs: map[string]string{
			"TextNode": "HoverStyle draws the text with style instead of its own while the pointer is over it. It needs no state in " +
				"the model. style should take the same space as the node's own style, and change only how the text looks. " +
				"See [on.Hover] for when the pointer is followed.",
			"BoxNode": "HoverStyle draws the box's frame with style instead of its own while the pointer is over the box. style " +
				"should take the same space as the box's own style, and change only how the frame looks. See [on.Hover] for " +
				"when the pointer is followed.",
			"RuleNode": "HoverStyle draws the line with style instead of its own while the pointer is over it, for example on one " +
				"that is dragged to resize what is beside it. See [on.Hover] for when the pointer is followed.",
		},
	},
	{
		Name:    "Cursor",
		Params:  "(c *tea.Cursor)",
		Body:    "n.cursor = c",
		Imports: []string{"charm.land/bubbletea/v2"},
		Only:    []string{"TextNode", "DrawableNode"},
		Doc: "Cursor shows the terminal cursor at c, relative to the {{.Noun}}'s top-left cell, while that cell is on screen " +
			"and not covered by a later layer.\n\n" +
			"A terminal has one cursor. With [WithFocus], a cursor inside a focusable node with an ID is shown only while " +
			"the nearest such node, which may be the {{.Noun}} itself, is focused. It is then shown over a cursor that is " +
			"in no such node. Otherwise, the cursor drawn last is shown.",
	},
	{
		Name: "Scope",
		Body: "n.scope = true",
		// A modal layer is a scope too; see LayerNode.Modal.
		Only: []string{"SlotNode"},
		Doc: "Scope makes the {{.Noun}} a focus scope. [Focus.Within] reports whether focus is inside it, and [Focus.Push] " +
			"confines focus to it. A {{.Noun}} needs an ID to be a scope.",
	},
}
