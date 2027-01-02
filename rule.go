// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"strings"

	"bloomfx.dev/bloom/internal/same"
	"bloomfx.dev/bloom/internal/textfit"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// RuleNode is a line across the space it is given, or down it when vertical.
// Other nodes can be placed on it, such as a title. Build one with [Rule].
type RuleNode struct {
	meta

	border     lipgloss.Border
	style      lipgloss.Style
	start, end string
	vertical   bool
	inset      int
	placed     []boxEdge
}

// Rule returns a line one row tall, drawn with the top of border, such as
// [lipgloss.NormalBorder]. [RuleNode.Vertical] makes it one column wide,
// drawn with the left of border:
//
//	bloom.Rule(lipgloss.NormalBorder()).
//		Style(theme.Line()).
//		Place(bloom.Start, bloom.Text(" jobs ")).
//		Place(bloom.End, bloom.Text(" 3/12 "))
//
//	─ jobs ───────────── 3/12 ─
//
// For a line that no border has, set its glyph, as in
// lipgloss.Border{Top: "╌"}. Several characters repeat in turn.
//
// A rule is as long as its space, and its natural length is zero. A [Column]
// stretches it to full width by itself, and a [Row] a vertical one to full
// height. In a Row, put a horizontal rule in [Fill].
func Rule(border lipgloss.Border) RuleNode { return RuleNode{border: border, inset: 1} }

// Vertical makes the rule run down, one column wide.
func (n RuleNode) Vertical() RuleNode { n.vertical = true; return n }

// Style sets the colors and attributes of the line. What is placed on it
// keeps its own.
func (n RuleNode) Style(style lipgloss.Style) RuleNode { n.style = style; return n }

// Ends sets the glyphs at the first and last cell of the line, for example to
// join it to the lines it runs between. An empty one leaves the line as it
// is:
//
//	bloom.Rule(b).Ends(b.MiddleLeft, b.MiddleRight) // ├────┤
func (n RuleNode) Ends(start, end string) RuleNode { n.start, n.end = start, end; return n }

// Inset sets how many cells of line the children placed with [RuleNode.Place]
// leave free at each end, before the glyphs of [RuleNode.Ends]. The default is
// 1. With 0, they go right up to the ends:
//
//	bloom.Rule(b).Inset(0).
//		Place(bloom.Start, bloom.Text("jobs ")).
//		Place(bloom.End, bloom.Text(" 3/12")) // jobs ──────── 3/12
func (n RuleNode) Inset(cells int) RuleNode { n.inset = max(cells, 0); return n }

// Place draws child over the line. It places children as [BoxNode.Edge] does
// on the top of a box, and keeps them a cell away from both ends of the line,
// or from the glyphs of [RuleNode.Ends]. [RuleNode.Inset] changes that.
//
// align sets where the child goes:
//
//   - Children at [Start] and [End] are placed from that end inward, in the
//     order given.
//   - Children at [Center] share the middle of the space left by the others.
//   - A [Stretch] child takes all of the space left.
//
// Children are kept one cell apart, where the line shows. A child is given no
// more room than is left, and is not shown when there is none. On a vertical
// rule, a [Text] runs down the line, one character to a row.
func (n RuleNode) Place(align Align, child Child) RuleNode {
	return n.place(boxEdge{align: align, child: child})
}

// PlaceAt draws child over the line from cell at, counted from the top or
// left end of the line. A negative at is counted back from the other end,
// where -1 is the last cell. A cell outside the line shows nothing.
//
// The child is given the room from at to the end of the line. It takes no
// room from the children placed with [RuleNode.Place]. All of them are drawn
// in the order given, so a later child is drawn over an earlier one.
//
// Use it to join lines that meet the rule:
//
//	bloom.Rule(b).PlaceAt(x, bloom.Text(b.MiddleTop)) // ─────┬──────
func (n RuleNode) PlaceAt(at int, child Child) RuleNode {
	return n.place(boxEdge{child: child, at: at, exact: true})
}

func (n RuleNode) place(c boxEdge) RuleNode {
	n.placed = withEdge(n.placed, c)
	return n
}

// onLine returns placed child c as it is drawn on the rule.
func (n RuleNode) onLine(c Child) Child {
	if n.vertical {
		return stacked(c)
	}
	return c
}

// trim returns the cells of r that the rule is drawn in: the first row, or
// the first column. A row or column may give the rule more room than that.
func (n RuleNode) trim(r image.Rectangle) image.Rectangle {
	if n.vertical {
		r.Max.X = min(r.Max.X, r.Min.X+1)
	} else {
		r.Max.Y = min(r.Max.Y, r.Min.Y+1)
	}
	return r
}

// lead returns how many cells the children placed on the rule leave free at
// an end that has glyph end: the inset, after the glyph. The glyph is
// measured with method.
func (n RuleNode) lead(end string, method ansi.Method) int {
	if n.vertical {
		return n.inset + min(method.StringWidth(end), 1)
	}
	return n.inset + method.StringWidth(end)
}

// arrangePlaced places the children of rule node n, box i, which is laid out
// in r.
func (e *engine) arrangePlaced(i int, n RuleNode, r image.Rectangle) {
	if len(n.placed) == 0 {
		return
	}
	l := edgeLine{at: r.Min.Y, start: r.Min.X, end: r.Max.X}
	if n.vertical {
		l = edgeLine{vertical: true, at: r.Min.X, start: r.Min.Y, end: r.Max.Y}
	}
	l.lo, l.hi, l.mid = l.start+n.lead(n.start, e.method), l.end-n.lead(n.end, e.method), (l.start+l.end)/2
	e.arrangeEdge(n.placed, e.kidsOf(i), 0, l)
}

// ruleMemo caches the line of a rule, as last rendered for a box.
type ruleMemo struct {
	glyph, start, end string
	style             lipgloss.Style
	length            int
	vertical          bool
	out               string
}

// paintRule draws rule n, box i, clipped to clip, and then what is placed on
// it, under entry parent.
func (r *renderer) paintRule(i int, n RuleNode, clip image.Rectangle, parent int) {
	style := n.style
	if n.hover != nil && r.isHovered(&r.boxes[i]) {
		style = *n.hover
	}
	r.paintLine(i, n, style, clip)
	for _, k := range r.kidsOf(i) {
		r.paint(k, clip, parent)
	}
}

// paintLine adds the op that draws the line of rule n, box i, in style. The
// result is cached from frame to frame.
func (r *renderer) paintLine(i int, n RuleNode, style lipgloss.Style, clip image.Rectangle) {
	rect := r.boxes[i].rect
	if rect.Empty() {
		return
	}
	if !r.parse {
		r.blit("", rect, clip)
		return
	}
	glyph, length := n.border.Top, rect.Dx()
	if n.vertical {
		glyph, length = n.border.Left, rect.Dy()
	}
	m := r.rules.At(i)
	r.style = style
	v := &m.V
	if !m.OK || v.glyph != glyph || v.start != n.start || v.end != n.end || v.length != length ||
		v.vertical != n.vertical || !same.Style(&v.style, &r.style) {
		m.OK, m.V = true, ruleMemo{
			glyph: glyph, start: n.start, end: n.end, style: style, length: length, vertical: n.vertical,
			out: style.Render(ruleLine(glyph, n.start, n.end, length, n.vertical, r.method)),
		}
	}
	r.blit(m.V.out, rect, clip)
}

// ruleLine returns a line of glyph, length cells long as measured with
// method, that starts with start and ends with end. When vertical, each cell is on a line of its own. An
// empty glyph leaves the line blank, as Lip Gloss does.
func ruleLine(glyph, start, end string, length int, vertical bool, method ansi.Method) string {
	w := method.StringWidth(glyph)
	if w == 0 {
		glyph, w = " ", 1
	}
	room := max(length-method.StringWidth(start)-method.StringWidth(end), 0)
	line := textfit.Clip(strings.Repeat(glyph, (room+w-1)/w), room, "", method)
	line += strings.Repeat(" ", room-method.StringWidth(line)) // where a wide glyph doesn't fit
	line = textfit.Clip(start+line+end, length, "", method)
	if vertical {
		line = textfit.Stack(line)
	}
	return line
}
