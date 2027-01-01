// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"slices"
	"strings"

	"bloomfx.dev/bloom/internal/same"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ScrollbarNode is a scrollbar that shows which part of some content is in
// view. It is one column wide, or one row tall when horizontal. Build one
// with [Scrollbar] or [ScrollbarOf].
//
// It is drawn only while the content is bigger than its view. Given to
// [BoxNode.Edge] on a border, it is drawn over the border while there is
// more to scroll to, and takes no space. Its natural length is zero, so
// place it there with [Stretch]. A [Row] stretches it to full length by
// itself, and so does a [Column] when it is horizontal.
type ScrollbarNode struct {
	meta

	total, visible, offset int
	of                     ID
	horizontal             bool
	onScroll               func(offset int) tea.Cmd

	style     ScrollbarStyle
	hoverLook *ScrollbarStyle
}

// ScrollbarStyle is how a scrollbar looks. The thumb is the part that marks
// what is in view, and the track is the rest of the scrollbar. The zero
// value is the default look.
type ScrollbarStyle struct {
	// Thumb is the glyph of the thumb, repeated along its length. When
	// empty, it is "┃", or "━" for a horizontal scrollbar.
	//
	// A hover style with "█" makes a vertical thumb grow under the pointer.
	// No glyph grows a horizontal thumb as evenly from the middle of a cell.
	Thumb      string
	ThumbStyle lipgloss.Style

	// Track is the glyph of the track. When empty, the track is not drawn,
	// so a border beneath it stays visible.
	Track      string
	TrackStyle lipgloss.Style
}

// Scrollbar returns a scrollbar for content of total rows, of which visible
// rows are in view, starting at row offset. A Bubbles viewport reports these
// as TotalLineCount, VisibleLineCount, and YOffset. For a horizontal
// scrollbar, they are columns.
func Scrollbar(total, visible, offset int) ScrollbarNode {
	return ScrollbarNode{total: total, visible: visible, offset: offset}
}

// ScrollbarOf returns a scrollbar that follows the node with ID id. It reads
// the node's layout, so it needs no state of its own. The ID is that of a
// [List], of a [Viewport], or of a [Scroll] or any node inside one. For a
// List, the scrollbar counts items rather than rows. It is not drawn while no
// such node is on screen.
func ScrollbarOf(id ID) ScrollbarNode {
	return ScrollbarNode{of: id}
}

// Horizontal makes the scrollbar one row tall. Use it for content scrolled
// sideways, for example with [ScrollNode.X], and on the top or bottom of a
// border.
func (n ScrollbarNode) Horizontal() ScrollbarNode { n.horizontal = true; return n }

// OnScroll runs fn with the offset to scroll to when the mouse is used on
// the scrollbar. The model needs no state beyond the offset itself.
//
// Pressing on the thumb and moving drags it. Pressing anywhere else on the
// scrollbar jumps so that the thumb is centered on the pointer, and moving
// with the button held drags it from there.
func (n ScrollbarNode) OnScroll(fn func(offset int) tea.Cmd) ScrollbarNode {
	n.onScroll = fn
	return n
}

// Style sets how the scrollbar looks. See [ScrollbarStyle] for the
// defaults.
func (n ScrollbarNode) Style(style ScrollbarStyle) ScrollbarNode {
	n.style = style
	return n
}

// HoverStyle sets how the scrollbar looks while the pointer is over it, or
// while it is being dragged. It replaces all of [ScrollbarNode.Style],
// including the fields it leaves empty. Without a hover style, the scrollbar
// looks the same under the pointer. To grow a vertical thumb, set its glyph
// to "█":
//
//	sb.Style(bloom.ScrollbarStyle{ThumbStyle: thumb}).
//		HoverStyle(bloom.ScrollbarStyle{Thumb: "█", ThumbStyle: thumb})
//
// A scrollbar is hovered only if it takes the mouse, either with
// [ScrollbarNode.OnScroll] or through the viewport it follows. Hovering
// needs mouse motion to be reported with no button down, which [Root.View]
// then asks for.
func (n ScrollbarNode) HoverStyle(style ScrollbarStyle) ScrollbarNode {
	n.hoverLook = &style
	return n
}

// look returns the style to draw the scrollbar with, hovered or not, with
// its thumb glyph filled in.
func (n ScrollbarNode) look(hovered bool) ScrollbarStyle {
	s := n.style
	if hovered && n.hoverLook != nil {
		s = *n.hoverLook
	}
	switch {
	case s.Thumb != "":
	case n.horizontal:
		s.Thumb = "━"
	default:
		s.Thumb = "┃"
	}
	return s
}

// thumbSpan returns the cells of a track length cells long that the thumb
// covers, or an empty span when all of the content is in view.
func (n ScrollbarNode) thumbSpan(length int) (start, end int) {
	scrollable := n.total - n.visible
	if length <= 0 || n.visible <= 0 || scrollable <= 0 {
		return 0, 0
	}
	// The thumb leaves at least one cell to move into, unless the track is
	// only one cell long.
	size := min(max((length*n.visible+n.total/2)/n.total, 1), max(length-1, 1))
	offset := min(max(n.offset, 0), scrollable)
	start = ((length-size)*offset + scrollable/2) / scrollable
	return start, start + size
}

// offsetAt returns the offset that puts the start of the thumb at cell at.
// The thumb is size cells long, on a track length cells long. It is the
// inverse of thumbSpan.
func (n ScrollbarNode) offsetAt(at, size, length int) int {
	room, scrollable := length-size, n.total-n.visible
	if room <= 0 || scrollable <= 0 {
		return n.offset
	}
	return (min(max(at, 0), room)*scrollable + room/2) / room
}

// moved returns the offset after the thumb moves by cells from offset from.
// The thumb is size cells long, on a track length cells long.
//
// The move is measured from where the drag started. A drag that comes back
// to its start therefore gives back the exact offset it started from, even
// if no thumb position shows that offset exactly.
func (n ScrollbarNode) moved(from, cells, size, length int) int {
	room, scrollable := length-size, n.total-n.visible
	if room <= 0 || scrollable <= 0 {
		return from
	}
	step := cells * scrollable
	if step < 0 {
		step -= room / 2
	} else {
		step += room / 2
	}
	return min(max(from+step/room, 0), scrollable)
}

// scrollbarDrag is the state of a scrollbar drag in progress. at is where
// the pointer pressed, and offset is what the drag moves from, after any
// jump.
type scrollbarDrag struct {
	at, offset int
}

// scrollbarOf fills in n's total, visible, and offset from the layout of the
// node with ID n.of. For a list or a viewport, it reads that node. For any
// other node, it reads the nearest [Scroll], which can be the node itself. It
// reports false if there is none on screen.
func (e *engine) scrollbarOf(n ScrollbarNode) (ScrollbarNode, bool) {
	i, _ := e.shown(n.of)
	if i < 0 {
		return n, false
	}
	if _, ok := e.boxes[i].child.(ListNode); ok {
		v := e.boxes[i].list
		n.total, n.visible, n.offset = v.Count, v.Visible, v.First
		return n, true
	}
	if vp, ok := e.boxes[i].child.(ViewportNode); ok {
		if l := e.viewportOf(i); l != nil {
			return viewportScrollbar(n, vp, l.view), true
		}
		return n, false
	}
	// When p is a scroll, k is its child, which is laid out at its full
	// size. If the ID is a scroll's own, start from its child.
	if _, ok := e.boxes[i].child.(ScrollNode); ok {
		if i = e.firstKid(i); i < 0 {
			return n, false
		}
	}
	for k, p := i, e.boxes[i].parent; p >= 0; k, p = p, e.boxes[p].parent {
		if _, ok := e.boxes[p].child.(ScrollNode); ok {
			view, content := e.boxes[p].rect, e.boxes[k].rect
			if n.horizontal {
				n.total, n.visible, n.offset = content.Dx(), view.Dx(), view.Min.X-content.Min.X
			} else {
				n.total, n.visible, n.offset = content.Dy(), view.Dy(), view.Min.Y-content.Min.Y
			}
			return n, true
		}
	}
	return n, false
}

// viewportScrollbar fills in scrollbar n for viewport vp, shown as v, in
// rows, or in columns when horizontal. If n has no OnScroll of its own, it
// scrolls the viewport with the viewport's OnScroll.
func viewportScrollbar(n ScrollbarNode, vp ViewportNode, v ViewportView) ScrollbarNode {
	if n.horizontal {
		n.total, n.visible, n.offset = v.Widest, v.Width, v.Pos.X
	} else {
		n.total, n.visible, n.offset = v.TotalRows, v.Rows, v.Row
	}
	if n.onScroll == nil && vp.onScroll != nil {
		fn, horizontal := vp.onScroll, n.horizontal
		n.onScroll = func(offset int) tea.Cmd {
			p := v.AtRow(offset)
			if horizontal {
				p = v.Right(offset - v.Pos.X)
			}
			if p == v.Pos {
				return nil
			}
			return fn(p)
		}
	}
	return n
}

// paintScrollbar adds the ops that draw scrollbar n, which is box b at index
// i, clipped to clip. It also adds the entry that the scrollbar's mouse
// handler needs, under entry parent.
func (r *renderer) paintScrollbar(i int, b *box, n ScrollbarNode, clip image.Rectangle, parent int) {
	if !n.of.IsZero() {
		var ok bool
		if n, ok = r.scrollbarOf(n); !ok {
			return
		}
	}
	// The scrollbar is one column at the left of its box, or one row at its
	// top. A row or column may give the box more room than that.
	rect, length := b.rect, b.rect.Dy()
	if n.horizontal {
		rect.Max.Y, length = min(rect.Max.Y, rect.Min.Y+1), rect.Dx()
	} else {
		rect.Max.X = min(rect.Max.X, rect.Min.X+1)
	}
	start, end := n.thumbSpan(length)
	if start == end {
		return
	}
	// Only a scrollbar that takes the mouse is hovered, because the hover
	// look is what shows the user that it does.
	hovered := false
	if n.onScroll != nil {
		b.meta.handlers = append(slices.Clip(b.meta.handlers), r.scrollbarDrag(n, length, start, end))
	}
	if n.onScroll != nil || r.hasEntry(b) {
		// The entry covers only the cells the scrollbar draws, which
		// paintBox does not know.
		e := r.addEntry(i, rect.Intersect(clip), clip, parent)
		if n.onScroll != nil && n.hoverLook != nil && !b.inert {
			r.entries[e].hoverable = true
			hovered = r.isHovered(b) || r.isDragged(b)
		}
	}

	thumb := image.Rect(rect.Min.X, rect.Min.Y+start, rect.Max.X, rect.Min.Y+end)
	if n.horizontal {
		thumb = image.Rect(rect.Min.X+start, rect.Min.Y, rect.Min.X+end, rect.Max.Y)
	}
	look := n.look(hovered)
	if look.Track != "" {
		r.blit(r.column(2*i, look.Track, look.TrackStyle, length, n.horizontal), rect, clip)
	}
	r.blit(r.column(2*i+1, look.Thumb, look.ThumbStyle, end-start, n.horizontal), thumb, clip)
}

// scrollbarDrag returns the drag handler of scrollbar n, whose track is
// length cells long with the thumb over cells start to end.
func (r *renderer) scrollbarDrag(n ScrollbarNode, length, start, end int) on.Handler {
	// Capture only what the handler needs, not n. A handler is made for each
	// frame, and the styles in n would make it many times bigger.
	fn, horizontal, size := n.onScroll, n.horizontal, end-start
	total, visible, offset := n.total, n.visible, n.offset
	return on.Drag(func(e on.Event) tea.Cmd {
		if e.Canceled {
			return nil // the scroll stays where it got to
		}
		at := e.Y
		if horizontal {
			at = e.X
		}
		sb := ScrollbarNode{total: total, visible: visible, offset: offset}
		next := offset
		switch e.Msg.(type) {
		case tea.MouseClickMsg:
			// Keep where the drag started in the renderer, because this
			// handler is made again with each frame. A press beside the
			// thumb jumps there first.
			if at < start || at >= end {
				next = sb.offsetAt(at-size/2, size, length)
			}
			r.drag = scrollbarDrag{at: at, offset: next}
		default:
			next = sb.moved(r.drag.offset, at-r.drag.at, size, length)
		}
		if next == offset {
			return nil
		}
		return fn(next)
	})
}

// columnMemo caches a scrollbar's track or thumb, as last rendered for a
// box.
type columnMemo struct {
	glyph      string
	style      lipgloss.Style
	n          int
	horizontal bool
	out        string
}

// column returns glyph drawn in style and repeated n times, downward, or
// across when horizontal. The result is cached from frame to frame, at index
// i of the renderer's columns.
func (r *renderer) column(i int, glyph string, style lipgloss.Style, n int, horizontal bool) string {
	if !r.parse {
		return ""
	}
	m := r.columns.At(i)
	r.style = style
	if v := &m.V; m.OK && v.glyph == glyph && v.n == n && v.horizontal == horizontal && same.Style(&v.style, &r.style) {
		return v.out
	}
	var out string
	if horizontal {
		out = style.Render(strings.Repeat(glyph, n))
	} else {
		out = strings.TrimSuffix(strings.Repeat(style.Render(glyph)+"\n", n), "\n")
	}
	m.OK, m.V = true, columnMemo{glyph: glyph, style: style, n: n, horizontal: horizontal, out: out}
	return out
}
