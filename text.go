// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"math"
	"strings"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/internal/linebuf"
	"bloomfx.dev/bloom/internal/same"
	"bloomfx.dev/bloom/internal/textfit"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// TextNode is a string, optionally styled. Build one with [Text].
type TextNode struct {
	meta

	s        string
	style    lipgloss.Style
	styled   bool
	truncate bool
	nowrap   bool
	trusted  bool
}

// Text returns a node showing s, a string that may hold ANSI styles and
// hyperlinks.
//
// A line wider than the node wraps onto the lines after it. It wraps at a
// space where it can, and mid-word where a word is too long. The node's
// height is measured with the wrapped lines. To cut lines off at the edge
// instead, use [TextNode.NoWrap]. To keep the text to one line, cut with
// "…", use [TextNode.Truncate].
//
// Some escape sequences are meant for the terminal and don't draw text, for
// example images. They are dropped unless the text is [TextNode.Trusted].
func Text(s string) TextNode { return TextNode{s: s} }

// String returns the text as it was given to [Text], with any ANSI styles in
// it. The text is on one line if the node is [TextNode.Truncate]d. The
// node's own style is not applied. Nothing is wrapped or cut, because that
// depends on the size the node is drawn at.
func (n TextNode) String() string { return n.s }

// Trusted keeps escape sequences that are written to the terminal unchanged
// instead of drawn. These are APC, DCS, SOS, and PM commands, for example
// images drawn with the Kitty graphics protocol or sixel.
//
// Without Trusted, they are dropped. Text from outside the program, for
// example a log or a file, could hold any of them, and use them to delete
// images or query the terminal. Mark text trusted only when the program made
// all of it.
func (n TextNode) Trusted() TextNode { n.trusted = true; return n }

// Style renders the text with style at the size the node is given. A
// background therefore fills the node, and long lines wrap to its width less
// the style's padding and borders. A width or height set on style itself is
// kept.
func (n TextNode) Style(style lipgloss.Style) TextNode {
	n.style, n.styled = style, true
	return n
}

// Truncate shows the text on one line. It replaces newlines with spaces, and
// cuts text that does not fit, ending it with "…". The style's padding and
// borders count against the node's width.
//
// [Frame.Truncated] reports whether the text was cut. With tooltips on (see
// [WithTooltips]), cut text shows its full text as its tooltip, unless the
// node has NoTooltip.
func (n TextNode) Truncate() TextNode {
	n.s, n.truncate, n.nowrap = textfit.OneLine(n.s), true, false
	return n
}

// NoWrap keeps each line whole instead of wrapping it. Whatever does not fit
// is cut off at the edge of the node, less a style's padding and borders.
// Use it for text with its own column layout, for example a table or ASCII
// art.
//
// The node's natural size is the width of its widest line and its number of
// lines. NoWrap does nothing to text that is [TextNode.Truncate]d, which is
// already kept to one line.
func (n TextNode) NoWrap() TextNode { n.nowrap = !n.truncate; return n }

// MarqueeNode is a line of text that scrolls when it does not fit. Build one
// with [Marquee].
type MarqueeNode struct {
	meta

	s, gap string
	phase  float64
	style  lipgloss.Style
	styled bool
}

// Marquee returns a single line showing s, a string that may hold ANSI
// styles. Newlines in s are shown as spaces.
//
// Text that fits its width is shown unchanged, at its natural width. In a
// [Fill] slot, the node takes the slot's width, so long text does not push
// out the children beside it. Text that does not fit is cut off with "…"
// while phase is 0, and scrolls for any other phase. A phase from 0 to 1
// moves the text one full loop: the text and the gap after it, joined end to
// start. A phase outside that range wraps around.
//
// Show a marquee at phase 0 until it should scroll, for example until it has
// the focus. A looping Sequence from package anim can drive the phase:
//
//	anim.NewSequence(0, anim.Jump(0), anim.To(1, anim.Duration(8*time.Second), anim.Ease(anim.Linear)))
func Marquee(s string, phase float64) MarqueeNode {
	if math.IsNaN(phase) || math.IsInf(phase, 0) {
		phase = 0
	}
	if strings.ContainsAny(s, "\r\n") {
		s = textfit.OneLine(s)
	}
	return MarqueeNode{s: s, gap: "   ", phase: phase}
}

// String returns the text as it was given to [Marquee], with any ANSI styles
// in it and its newlines as spaces, wherever it is scrolled to.
func (n MarqueeNode) String() string { return n.s }

// Style renders the text with style at the size the node is given, like
// [TextNode.Style], so a background fills the node. The style's padding and
// borders count against the width the text has to scroll in.
func (n MarqueeNode) Style(style lipgloss.Style) MarqueeNode {
	n.style, n.styled = style, true
	return n
}

// Gap sets the text shown between the end of the text and its next start
// while it scrolls. The default is three spaces.
func (n MarqueeNode) Gap(s string) MarqueeNode {
	n.gap = s
	return n
}

// Layout implements [Child].
func (n MarqueeNode) Layout(ctx Context) Child {
	inner := textfit.LineWidth(n.style, ctx.Width())
	if inner <= 0 {
		return nil
	}
	m := ctx.WidthMethod()
	w := m.StringWidth(n.s)
	if w <= inner {
		return n.text(n.s)
	}
	if n.phase == 0 {
		return n.text(textfit.Truncate(n.s, inner, m))
	}

	period := w + m.StringWidth(n.gap)
	off := int((n.phase - math.Floor(n.phase)) * float64(period))
	off = min(off, period-1)
	loop := n.s + n.gap + n.s + n.gap // two loops, so a window starting anywhere in the first fits

	// Cut keeps a wide glyph that starts before its left edge, which would
	// shift everything after it. A glyph cut in half at the left edge is
	// therefore replaced by a space.
	lead := ""
	if m.StringWidth(textfit.Cut(m, loop, 0, off)) < off {
		lead, off = " ", off+1
	}
	return n.text(textfit.Pad(lead+textfit.Cut(m, loop, off, off+inner-len(lead)), inner, m))
}

func (n MarqueeNode) text(s string) TextNode {
	if n.styled {
		return Text(s).Style(n.style)
	}
	return Text(s)
}

// SkeletonNode is a placeholder for content that is still loading. Build one
// with [Skeleton].
type SkeletonNode struct {
	meta

	lines  []int
	style  lipgloss.Style
	styled bool
	phase  float64
}

// Skeleton returns a placeholder for content that is still loading. It draws
// one bar of blocks for each of lines, which are widths in cells. A width of
// 0 is a blank line.
//
// Pass one width for each line of the content the skeleton stands in for, so
// that nothing moves when the content arrives:
//
//	if !m.loaded {
//		return bloom.Box(card, bloom.Skeleton(8, 0, 5, 11).Shimmer(m.shimmer.Float()))
//	}
//	return bloom.Box(card, bloom.Column(title, bloom.Fixed(1, nil), value, unit))
//
// Bars are cut to the width the skeleton is given. Without a
// [SkeletonNode.Style], they are drawn in the terminal's foreground, faded
// most of the way into its background.
func Skeleton(lines ...int) SkeletonNode {
	return SkeletonNode{lines: lines}
}

// Style draws the bars with style, whose foreground sets their color.
func (n SkeletonNode) Style(style lipgloss.Style) SkeletonNode {
	n.style, n.styled = style, true
	return n
}

// Shimmer sweeps a band of light across the skeleton, like [fx.Shimmer],
// with phase from 0 to 1. A looping sequence from package anim can drive the
// phase. Start it in Init, and stop it once the content arrives:
//
//	shimmer: anim.NewLoop(1400 * time.Millisecond),
//
// For a band of another color or width, draw the skeleton in a [Transition]
// with an [fx.Shimmer] instead.
func (n SkeletonNode) Shimmer(phase float64) SkeletonNode {
	n.phase = phase
	return n
}

// Layout implements [Child].
func (n SkeletonNode) Layout(ctx Context) Child {
	width := textfit.LineWidth(n.style, ctx.Width())
	bar := func(w int) int { return min(max(w, 0), width) }

	size := max(len(n.lines)-1, 0) // the line breaks
	for _, w := range n.lines {
		size += bar(w) * len("█")
	}
	var b strings.Builder
	b.Grow(size)
	for i, w := range n.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		for range bar(w) {
			b.WriteString("█")
		}
	}

	// The shimmer's band is off the skeleton at phase 0, so the effect is
	// needed only for other phases.
	text := Text(b.String())
	switch {
	case !n.styled:
		return Transition(n.phase, text, skeletonBars{})
	case n.phase != 0:
		return Transition(n.phase, text.Style(n.style), fx.Shimmer{})
	default:
		return text.Style(n.style)
	}
}

// skeletonBars is the effect that draws an unstyled skeleton. It fades the
// bars from the terminal's foreground most of the way into its background,
// and draws the shimmer's band at t over them. Both steps are in one effect
// so that they are drawn on one surface.
type skeletonBars struct{}

// Apply implements [fx.Effect].
func (skeletonBars) Apply(s *canvas.Surface, t float64) {
	fx.Dim{Amount: 0.8}.Apply(s, 1)
	fx.Shimmer{}.Apply(s, t)
}

// wraps reports whether text node n, box i, wraps when drawn w cells wide.
// That is the case when n is unstyled, is set to wrap, and has a line wider
// than w.
//
// A cell takes at least one byte, so text of at most w bytes fits without
// being measured. Most labels are that short.
func (e *engine) wraps(i int, n TextNode, w int) bool {
	if n.styled || n.truncate || n.nowrap || w <= 0 || len(n.s) <= w {
		return false
	}
	b := &e.boxes[i]
	if b.textW == 0 {
		b.textW, _ = e.cache.Size(n.s) // the node was laid out without being measured
	}
	return b.textW > w
}

// clipLines returns styled node n with each line cut to the room it has
// inside w cells, so that Lip Gloss has nothing to wrap. For a w of zero,
// the lines are cut to the style's own width. The text is first changed the
// way the style changes it before wrapping, with [textfit.StyleText].
//
// Lines are measured with method. An inline style does not wrap, so its
// lines are not cut.
func clipLines(n TextNode, w int, method ansi.Method) TextNode {
	n.s, n.style = textfit.StyleText(n.s, n.style)
	if w <= 0 {
		w = unbounded
	}
	room := textfit.LineWidth(n.style, w)
	if len(n.s) <= room || n.style.GetInline() {
		return n // a cell takes at least a byte, so every line fits
	}
	var b strings.Builder
	for i, line := range strings.Split(n.s, "\n") {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(textfit.Clip(line, room, "", method))
	}
	n.s = b.String()
	return n
}

// textOf returns what text node n shows at w×h, measured with method. A w or
// h of zero means the node's natural size on that axis. Lines wider than w
// wrap, unless the node is truncated or does not wrap. A width or height set
// by the style itself is kept.
//
// For a truncated node that was cut to fit, full is the line it was cut
// from, after the style's transform. Otherwise full is empty.
func textOf(n TextNode, w, h int, method ansi.Method) (out, full string) {
	if n.truncate {
		var inner int
		n, inner = truncLine(n, w)
		if method.StringWidth(n.s) > inner {
			full, n.s = n.s, textfit.Truncate(n.s, inner, method)
		}
	}
	if !n.styled {
		if w > 0 && !n.truncate && !n.nowrap {
			// Unstyled text has no style to fill its box. It is only
			// wrapped, and not padded to w×h.
			return linebuf.Wrap(n.s, method, w), full
		}
		return n.s, full // cut off at the edge of its box if too wide
	}
	if n.nowrap {
		n = clipLines(n, w, method)
	}
	st := n.style
	if w > 0 && st.GetWidth() == 0 {
		st = st.Width(max(w-st.GetHorizontalMargins(), 0))
	}
	if h > 0 && st.GetHeight() == 0 {
		st = st.Height(max(h-st.GetVerticalMargins(), 0))
	}
	return textfit.Render(st, n.s, method), full
}

// truncLine returns truncated node n with its text ready to cut to one line,
// and the room that line has in w cells. For a w of zero, only the style
// limits the room.
//
// The text of a styled node is first changed the way its style changes it,
// with [textfit.StyleText], so that text the style adds is kept to the one
// line too.
func truncLine(n TextNode, w int) (_ TextNode, room int) {
	if n.styled {
		s, style := textfit.StyleText(n.s, n.style)
		if s != n.s {
			s = textfit.OneLine(s) // what the style added
		}
		n.s, n.style = s, style
	}
	if w <= 0 {
		w = unbounded
	}
	return n, textfit.LineWidth(n.style, w)
}

// cutFrom returns the line that truncated node n is cut from when it is w
// cells wide, or "" when it fits. It gives the same answer as [textOf]
// without rendering the node.
func cutFrom(n TextNode, w int, method ansi.Method) string {
	n, room := truncLine(n, w)
	if method.StringWidth(n.s) > room {
		return n.s
	}
	return ""
}

// measureText returns the natural size of text node n, box i, within avail.
// Text too wide for avail is measured wrapped, unless the node is truncated
// or does not wrap.
//
// A styled node is measured from its style's frame, which is faster than
// rendering it. It is rendered only when it wraps, or when its style changes
// the text in ways that only rendering can show.
func (e *engine) measureText(i int, n TextNode, avail Size) Size {
	w, h, tab := e.cache.SizeTab(n.s)
	e.boxes[i].textW = w
	if !n.styled {
		if w > avail.W && avail.W > 0 && !n.truncate && !n.nowrap {
			// Too wide: measured wrapped to the available width.
			return e.rendered(i, n, avail.W).size
		}
		return Size{W: w, H: h}
	}
	// Lip Gloss's Width and Height include padding and borders, not margins.
	st, f := n.style, e.frameOf(i, n.style)
	if sw := st.GetWidth(); sw > 0 {
		w = sw + f.mx
	} else {
		w += f.l + f.r
	}
	h = max(h+f.t+f.b-f.my, st.GetHeight()) + f.my
	// Some styles change the text in ways that only rendering can show: they
	// draw tabs as spaces, hold a string, have a transform, or are inline.
	// An inline style joins the lines of the text, which matters only if the
	// text was not already truncated to one line.
	changed := tab && textfit.TabWidth(st) >= 0 || st.GetTransform() != nil || st.Value() != "" || st.GetInline() && !n.truncate
	if (n.truncate || n.nowrap) && !changed {
		// Truncated and unwrapped lines are cut to fit and never wrapped.
		// The size follows from the style alone, without rendering a long
		// text.
		if mw := st.GetMaxWidth(); mw > 0 {
			w = min(w, mw)
		}
		if mh := st.GetMaxHeight(); mh > 0 {
			h = min(h, mh)
		}
		if st.GetWidth() == 0 {
			w = min(w, avail.W)
		}
		return Size{W: w, H: h}
	}
	if changed || st.GetWidth() > 0 || st.GetMaxWidth() > 0 || st.GetMaxHeight() > 0 {
		// The style changes the text, or wraps it to its own width.
		natural := e.rendered(i, n, 0).size
		w, h = natural.W, natural.H
	}
	if w > avail.W {
		// Too wide, so it is rendered at the available width, where it
		// wraps.
		return e.rendered(i, n, avail.W).size
	}
	return Size{W: w, H: h}
}

// textWidth is the key of a [textMemo]: a text node's box, and the width the
// node was rendered at, or 0 for its natural size.
type textWidth struct{ box, w int }

// textMemo is the size of a text node when rendered at some width in the
// last frame. For an unstyled node, wrapped is its text wrapped to that
// width.
type textMemo struct {
	style            lipgloss.Style
	s                string
	styled, truncate bool
	nowrap           bool
	size             Size
	wrapped          string
}

// rendered returns the memo of text node n, box i, rendered w cells wide, or
// at its natural size for a w of 0.
//
// Rendering with Lip Gloss and wrapping a long text are both slow enough to
// take up most of a frame. The result is therefore kept from frame to frame
// while the box shows the same text in the same style. It is kept for each
// width used in the last frame, because a row can measure a child at more
// than one width.
func (e *engine) rendered(i int, n TextNode, w int) *textMemo {
	m := e.textMemos.At(textWidth{box: i, w: w})
	e.scratch = n.style
	if v := &m.V; m.OK && v.styled == n.styled && v.truncate == n.truncate && v.nowrap == n.nowrap && v.s == n.s && same.Style(&v.style, &e.scratch) {
		return v
	}
	out, _ := textOf(n, w, 0, e.method)
	sw, sh := e.cache.Size(out)
	m.OK, m.V = true, textMemo{style: n.style, s: n.s, styled: n.styled, truncate: n.truncate, nowrap: n.nowrap, size: Size{W: sw, H: sh}}
	if !n.styled {
		// Kept for drawing the text. A styled node is also drawn at a set
		// height, so its measured text can't be reused for drawing.
		m.V.wrapped = out
	}
	return &m.V
}

// WidthMethod returns the method the renderer measures text with. It is the
// one that the terminal uses, or the one set with [WithWidthMethod]. Use it
// in a component that measures or cuts strings itself, for example with
// [ansi.Method.StringWidth] or [ansi.Method.Truncate].
//
// The method can change after the first frame, once the terminal reports how
// it measures text. A component that keeps what it measured from frame to
// frame must measure again when it does.
func (ctx Context) WidthMethod() ansi.Method {
	if ctx.wc {
		return ansi.WcWidth
	}
	return ansi.GraphemeWidth
}
