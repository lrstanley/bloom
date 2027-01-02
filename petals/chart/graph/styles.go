// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	"charm.land/lipgloss/v2"
)

// Look is how the nodes of a [Model] are drawn.
type Look uint8

const (
	// Boxed draws a box around each node, with its detail under its name.
	Boxed Look = iota
	// Compact has a single line for each. The details are in the box that shows when the pointer
	// is on a node.
	Compact
)

var lookNames = [...]string{"boxed", "compact"}

// String returns the look's name, such as "boxed".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Boxed, Compact} }

// Ink is the styles of the parts of a node. In those for a state, such as [Styles.Hover], what a
// style doesn't set stays as it was.
type Ink struct {
	// Line draws the box, and Fill is what's behind the texts.
	Line, Fill lipgloss.Style
	// Mark draws the glyph of the status, Title the name, and Detail what's under it.
	Mark, Title, Detail lipgloss.Style
}

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is how the nodes are drawn.
	Look Look

	// Glyphs are what's before the name of a node, by its status. One that isn't there has none.
	Glyphs map[Status]string
	// Folded is before the name of a folded group, and Unfolded before that of one that isn't.
	Folded, Unfolded string
	// Border is the box of a node, and BorderFolded that of a folded group. BorderOn and
	// BorderFoldedOn are for the selected one.
	Border, BorderOn, BorderFolded, BorderFoldedOn lipgloss.Border

	// Nodes is how a node looks by its tone. That of [style.Neutral] is for tones that aren't
	// there.
	Nodes map[style.Tone]Ink
	// Hover is for the node under the pointer. Selected is for the selected one while the graph
	// has focus, and Blurred while it doesn't.
	Hover, Selected, Blurred Ink
	// Dim is for nodes that don't have to do with the selected one (see [Model.Reach]), in place
	// of the styles of their tone.
	Dim Ink

	// Edge draws the edges. EdgeOn draws those that are lit, and EdgeDim the others while nodes
	// are in Dim.
	Edge, EdgeOn, EdgeDim lipgloss.Style
	// Heavy draws lit edges thicker, or with [Free], without gaps, to tell them without colors.
	Heavy bool

	// Frame draws the line around a group, FrameTitle its name, and FrameHover that while it's
	// under the pointer.
	Frame, FrameTitle, FrameHover lipgloss.Style
	// Legend draws what the glyphs mean, and Empty the text of a graph without nodes.
	Legend, Empty lipgloss.Style
	// Tip is the box beside a node (see [Model.Tip]). TipTitle draws the name in it, and TipText
	// the detail.
	Tip, TipTitle, TipText lipgloss.Style

	// Pan is how what's in sight moves.
	Pan style.Transition
	// Coast has it go on for a while when a drag lets go of it.
	Coast bool
	// Settle has the nodes move to their places with [Free]. Otherwise, they're there at once.
	Settle bool
}

// DefaultStyles returns the styles of a graph that's [Boxed], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Boxed, style.Primary) }

// StylesFor returns the styles of a graph in look, for drawing on sc. The selected node and its
// edges are in tone.
func StylesFor(sc style.Scope, look Look, tone style.Tone) Styles {
	over := sc.On(style.Overlay)
	lined := func(b lipgloss.Border, across, down string) lipgloss.Border {
		b.Top, b.Bottom, b.Left, b.Right = across, across, down, down
		return b
	}
	st := Styles{
		Look:   look,
		Glyphs: map[Status]string{None: "", OK: "✓", Warning: "!", Running: "●", Failed: "✗", Queued: "○", Skipped: "⊘"},
		Folded: "▸", Unfolded: "▾",
		Border:         lipgloss.RoundedBorder(),
		BorderOn:       lipgloss.ThickBorder(),
		BorderFolded:   lined(lipgloss.RoundedBorder(), "┄", "┆"),
		BorderFoldedOn: lined(lipgloss.ThickBorder(), "┅", "┇"),
		Nodes:          make(map[style.Tone]Ink, len(style.Tones())),
		Edge:           sc.LineStrong(),
		EdgeOn:         sc.ToneText(tone),
		EdgeDim:        sc.Line(),
		Heavy:          sc.Theme().Depth() == style.DepthNone,
		Frame:          sc.Line(),
		FrameTitle:     sc.Muted(),
		FrameHover:     sc.Text().Underline(true),
		Legend:         sc.Muted(),
		Empty:          sc.Muted(),
		Tip:            over.Box(style.Idle).Padding(0, 1),
		TipTitle:       over.Heading(),
		TipText:        over.Muted(),
	}
	st.Pan, _, st.Coast = camera.Motions(sc.Theme())
	st.Settle = st.Coast
	for _, t := range style.Tones() {
		ink := Ink{Mark: sc.ToneText(t), Title: sc.ToneText(t), Detail: sc.Muted(), Line: sc.ToneText(t)}
		if t == style.Neutral {
			ink = Ink{Mark: sc.Muted(), Title: sc.Text(), Detail: sc.Muted(), Line: sc.LineStrong()}
		}
		st.Nodes[t] = ink
	}
	st.Dim = Ink{Mark: sc.Subtle(), Title: sc.Subtle(), Detail: sc.Subtle(), Line: sc.Line()}
	st.Hover = Ink{Title: lipgloss.NewStyle().Underline(true)}
	st.Selected = Ink{Line: sc.ToneText(tone), Title: lipgloss.NewStyle().Bold(true)}
	st.Blurred = Ink{Line: sc.Text(), Title: lipgloss.NewStyle().Bold(true)}
	if look != Compact {
		return st
	}

	// Without a box, it's the fill that sets a node apart.
	filled := func(s lipgloss.Style) Ink {
		return Ink{Fill: s, Mark: s, Title: s, Detail: s}
	}
	for _, t := range style.Tones() {
		if sc.SoftShaded(t, style.Idle) {
			st.Nodes[t] = filled(sc.Tone(t, style.Soft, style.Idle))
		}
	}
	if sc.SoftShaded(style.Neutral, style.Idle) {
		ink := st.Nodes[style.Neutral]
		ink.Title = ink.Title.Foreground(sc.Text().GetForeground())
		st.Nodes[style.Neutral] = ink
		st.Dim.Fill = lipgloss.NewStyle().Background(sc.Tone(style.Neutral, style.Soft, style.Idle).GetBackground())
	}
	st.Selected = filled(sc.Tone(tone, style.Solid, style.Idle).Bold(true))
	st.Blurred = filled(sc.Tone(style.Neutral, style.Solid, style.Idle).Bold(true))
	return st
}

// ink returns the styles of a node in tone.
func (st *Styles) ink(tone style.Tone) Ink {
	if in, ok := st.Nodes[tone]; ok {
		return in
	}
	return st.Nodes[style.Neutral]
}
