// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/internal/linebuf"
	"bloomfx.dev/bloom/internal/textfit"
	"bloomfx.dev/bloom/internal/textsel"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// SelectionMsg is sent when the mouse has selected text in a selectable
// node. For a drag, it is sent when a drag that selected some text ends. For
// a double click, it is sent once the double click can no longer become a
// triple click. The selection stays until the next click,
// [Root.ClearSelection], or [Root.CopySelection].
type SelectionMsg struct {
	// ID is the ID of the node the text was selected in. If that node has
	// none, it is the ID of the nearest node around it that has one, such as
	// the slot a component is placed in.
	ID ID
	// Text is the text selected.
	Text string
}

// CopyMsg is sent once [Root.CopySelection] has copied the selected text.
type CopyMsg struct {
	// ID is the ID of the node the text was selected in, as in
	// [SelectionMsg].
	ID ID
	// Text is the text copied.
	Text string
	// Err is the error returned by the function given to [WithClipboard],
	// for example when the system clipboard did not take the text. The text
	// was sent to the terminal's clipboard with OSC 52 either way. Terminals
	// do not answer OSC 52, so a nil Err cannot promise that the text
	// arrived there.
	Err error
}

// TextSource is implemented by a component that knows its own text. When
// text in the component is selected with the mouse, the text is read from
// the TextSource instead of from the cells drawn. Implement it, for example,
// to copy a secret that is shown masked, or to leave out what the component
// draws around its text.
//
// A component that implements TextSource is selectable without
// [SlotNode.Selectable]. TextSource is looked for on a component laid out by
// its Layout, and on the [Viewer] of a [View].
type TextSource interface {
	// SelectedText returns the text of the component that span covers.
	SelectedText(span Span) string
}

// TextMap is implemented by a component that lays out its own text, to
// report which position in the text each cell shows. Implement it for a
// component that scrolls or wraps its own lines, or draws a gutter
// beside them.
//
// A selection in the component is kept as positions in its text rather than
// as cells. The selection therefore stays on the same text while the
// component scrolls, and can include text scrolled out of sight. The root
// keeps the selection. After the component draws, the root draws the
// selection over the cells that Cells reports, in the selection's style (see
// [WithSelectionStyle]). It reads the text to copy from Text.
//
// A component that implements TextMap is selectable without
// [SlotNode.Selectable]. It may also be inside a larger selectable node. A
// selection in that node then runs into and through the component, as it
// does through a [Text].
//
// Dragging selects the characters under the pointer, as a terminal does. A
// double click selects the word under the pointer, as drawn, and a triple
// click the whole line of the text. Holding alt when a drag starts makes no
// difference here, because the methods can't describe a rectangle of cells.
//
// Dragging past the component's edge scrolls it, for as long as the pointer
// is held there. The root runs the [on.Scroll] handler under the pointer, as
// the wheel would, because it cannot know how much text is out of sight.
//
// A selection in the component ends when the component leaves the frame.
// When the text changes under a selection, the program must clear the
// selection itself, with [Root.ClearSelection].
//
// TextMap is for a component that draws its own cells, with View, and is
// looked for on the [Viewer] of a [View]. A component laid out by its Layout
// is never used as a TextMap or an [Editable]. It is drawn by the nodes it
// lays out, and the root reads the text from those.
type TextMap interface {
	// PosAt returns the position in the text of the character drawn at cell.
	// cell is relative to the component's top-left, with the component laid
	// out at size.
	//
	// Cells without text map to the nearest end. A cell past the text of its
	// row, including one just past the component's right edge, is at the end
	// of the row. A cell before the text of its row, such as in a gutter, is
	// at the start of the row. A cell above the component is at the start of
	// the text, and one below it at the end.
	PosAt(cell image.Point, size Size) Pos
	// Cells calls row once for each row in sight that shows part of the text
	// between from and to, with the component laid out at size. The part
	// covers the cells from x0 up to x1 of row y, relative to the
	// component's top-left. Either position may be past the end of its line
	// or of the text, which is how the root asks for everything to the end.
	// The component must clamp them.
	Cells(from, to Pos, size Size, row func(y, x0, x1 int))
	// Text returns the text between from and to. As for Cells, either may be
	// past the end of its line or of the text.
	Text(from, to Pos) string
}

// Editable is a [TextMap] that keeps its own selection, such as an editor or
// an input. The caret is the selection's Head.
//
// The component keeps the range itself because the caret exists even without
// a selection. The component also needs the range while it handles a key,
// and keys may make or move the selection as often as the mouse does. The
// root does everything else. It sets the range from the mouse, draws it,
// copies it, and keeps one selection at a time across the screen.
//
// The mouse sets the range as follows:
//
//   - A press puts the caret under the pointer.
//   - A press with shift held moves the Head there and keeps the Anchor.
//   - A drag moves the Head, so the range runs from where the press put the
//     caret to the caret under the pointer.
//   - A double click selects the word, and a triple click the line.
//   - Holding alt when a drag starts makes no difference.
//
// The positions given to Select may be past the end of a line or of the
// text. The component must clamp them. The Root leaves [Range.EndOfRow]
// unset in these ranges, because the methods of a TextMap report positions
// in the text, not which side of a wrap the caret is drawn on.
//
// The root reads Selection every frame. When the range holds text, the root
// draws it over the cells that Cells reports, as it draws its own selection.
// The component must not draw a highlight itself. When a selection starts
// anywhere else, the root collapses the range to its Head.
//
// A range that the component makes itself, for example with shift and an
// arrow key, becomes the selection as soon as the root sees it, and any
// other selection is cleared. The root sees it in the next frame, or earlier
// when [Root.Selection] or [Root.CopySelection] is called in the same
// Update. [SelectionMsg] is sent for what the mouse selects in the
// component, but not for what the component selects.
//
// [Root.CopySelection] copies the Text of the range and leaves the range as
// it is. [Root.ClearSelection] collapses the range to its Head.
// [Root.SelectAll], given the ID of the node the component is in, selects
// all of its text.
//
// Place the component in the tree by pointer, for example with
// bloom.Fixed(1, &m.input), so that Select reaches the model's copy of it.
//
// To edit the lines of a [Buffer], don't implement Editable. Give a
// [Viewport] a caret with [ViewportNode.Caret] instead, which makes it
// behave like an Editable.
type Editable interface {
	TextMap
	// Selection returns the selected range, or an empty range at the caret
	// when nothing is selected.
	Selection() Range
	// Select sets the selected range. The root calls it for the mouse.
	Select(r Range)
}

// Span is the part of a node selected with the mouse. Its cells are relative
// to the node's top-left as laid out. Inside a [Scroll], that is the
// top-left of the whole node, not of the part in sight.
type Span struct {
	// Start and End are the first and last cells selected, inclusive. The
	// span is every cell from Start to End in reading order. With Block, it
	// is the rectangle with Start at its top-left corner and End at its
	// bottom-right. A selection that takes a row to its end ends at the
	// node's last column, which may be past the end of the row's text.
	Start, End image.Point
	Block      bool
	// Size is the size the node was laid out at. A component that wraps its
	// text to its width can use it to wrap the text the same way again.
	Size Size
}

// WithSelectionStyle sets how text selected with the mouse is drawn. It uses
// the style's foreground and background, and its bold, italic, faint,
// underline, strikethrough, and reverse.
//
// A color that the style leaves unset is kept from each cell. For example,
// setting only a background keeps the colors of highlighted code. A
// foreground that is kept but would be hard to read on the background, such
// as a dim one, is replaced with the terminal's default foreground or
// background, whichever reads better.
//
// Without WithSelectionStyle, selected cells get a background between the
// terminal's default background and foreground. They keep their own
// foregrounds where those can be read on it.
//
// Where there are no colors, because the terminal or the theme has none,
// selected cells are reversed, unless the style has attributes.
func WithSelectionStyle(st lipgloss.Style) Option {
	return func(c *config) { c.selStyle, c.selStyled = st, true }
}

// WithWordChars sets which characters, besides letters and digits, a double
// click treats as part of a word. Words are found by Unicode text
// segmentation (UAX #29), and are then joined across these characters. The
// default, "@-./_~?&=%+#", keeps a path, a URL, or an email address one
// word. With "", words are exactly those Unicode finds.
//
// A double click in a [Viewport] finds the word in the text of its buffer,
// so a word that wraps across rows is selected whole. It uses the characters
// set with [Buffer.SetWordChars], or these when the buffer was given none.
// Such a buffer also uses these for [Buffer.WordAt], [Buffer.NextWord], and
// [Buffer.PrevWord], once it is shown.
//
// Elsewhere, such as in a [Text] or a [TextMap], a double click finds the
// word in the cells drawn on the row, with these characters.
func WithWordChars(chars string) Option {
	return func(c *config) { c.wordChars = &chars }
}

// WithClipboard sets the function that [Root.CopySelection] calls to write
// text to the system clipboard, for example one that runs xclip or wl-copy.
// The function runs first. The text then goes to the terminal's clipboard
// with OSC 52, which also reaches a terminal over SSH. The error the
// function returns is sent in [CopyMsg]. A function that cannot reach a
// system clipboard at all, for example over SSH, should return nil and leave
// the copy to OSC 52.
func WithClipboard(write func(text string) error) Option {
	return func(c *config) { c.clipboard = write }
}

// WithCopyFlash sets whether [Root.CopySelection] sweeps a band of the
// selection's color across the copied text, to show what was copied. It is
// on by default. The band only sweeps while [anim.Motion] is on.
func WithCopyFlash(enabled bool) Option {
	return func(c *config) { c.noFlash = !enabled }
}

// WithClickDelay sets whether a click inside a selectable node waits before
// its click handlers run, until it can no longer become a double click.
// Double clicking to select a word then does not also click the node the
// word is in, because a double or triple click there selects instead of
// clicking. The delay is on by default. When it is off, clicks run at once,
// and a double click counts as two clicks.
func WithClickDelay(enabled bool) Option {
	return func(c *config) { c.noClickDelay = !enabled }
}

const (
	// defaultWordChars are the characters kitty uses. They keep a path
	// one word.
	defaultWordChars = "@-./_~?&=%+#"
	// clickSlop is how far a click may land from the last one, in columns on
	// the same row, and still be part of a double or triple click.
	clickSlop = 1
	// scrollEvery is how often the node being selected in scrolls while the
	// pointer is held past its edge.
	scrollEvery = 50 * time.Millisecond
	// flashFor is how long the band of [Root.CopySelection] takes to sweep
	// across the text.
	flashFor = 300 * time.Millisecond
)

// These are the ticks a Root sends itself while selecting.
type (
	// selScrollMsg scrolls the text being selected.
	selScrollMsg struct{ root *Root }
	// selDoneMsg ends the wait after a double click selected a word.
	selDoneMsg struct {
		root *Root
		seq  int
	}
	// clickMsg runs a click that was held back.
	clickMsg struct {
		root *Root
		seq  int
	}
	// flashMsg draws the next frame of the copy flash.
	flashMsg struct{ root *Root }
)

// selPos is where a selection starts or ends. It is found from the pointer
// once the frame is laid out, and then followed from frame to frame by the
// key of its text leaf. It therefore stays on the text as the leaf moves,
// for example inside a [Scroll].
//
// In most leaves it is a cell. In a leaf of text, which is a viewport or a
// [TextMap], it is a position in the text instead, which stays the same
// while the leaf scrolls or wraps differently. In an item of a [List], it
// also records the item, so that the end is kept while the list does not
// build the item.
type selPos struct {
	// Place holds the list items that the leaf is in. For a selection made
	// by [Root.SelectAll], it is instead the start or end of all the text of
	// the selected node, whatever leaves the node has.
	textsel.Place

	leaf nodeKey
	at   image.Point // the cell, in a leaf of cells
	// from and to are for a leaf of text. They bound the text that this
	// end takes whole: the character, word, or line. For a caret, they
	// are equal.
	from, to Pos
	// These are for a viewport. corner and col are a corner of a block:
	// corner is where the row of the cell starts in the text, and col is the
	// cell's column. buf is the buffer the positions are in, at revision
	// rev, so that they can be followed through its edits.
	corner Pos
	col    int
	buf    *Buffer
	rev    uint64
	ok     bool
}

// selection is what a Root keeps about the text being selected. The
// selection stays inside the node with key.
type selection struct {
	ok      bool
	key     nodeKey
	id      ID
	seq     int         // counts selections, so that a tick can tell whether its selection is still current
	press   image.Point // where the drag started, used until anchor is found there
	pointer image.Point // where the pointer is while dragging; head follows it
	anchor  selPos
	head    selPos
	// headFirst is whether head came before anchor when that was last known.
	// It is used when their order can't be told, for example when both are
	// in an item that is not built.
	headFirst bool
	unit      textsel.Unit
	block     bool // a rectangle of cells, rather than a run of text
	// held is set when the range of the selection is kept outside the Root,
	// by the [Editable] with key. anchor and head then only follow the range
	// while the mouse selects in it.
	held bool
	// active is set once something is selected. That is when the pointer
	// moves after the press, or when the press is a double or triple click.
	// A single click selects nothing.
	active    bool
	moved     bool // the pointer moved since the press, so the release is not a click
	dragging  bool
	scrolling bool // a selScrollMsg is due
}

// selLeaf is a node with text inside the selected node: a [Text], a
// component, or a [TextSource]. clip is the part of it that is drawn, which
// is empty when the leaf is out of sight.
type selLeaf struct {
	key        nodeKey
	rect, clip image.Rectangle
	box        int
	src        *canvas.Canvas // all of its cells; nil for a TextSource drawn by its layout
	lazy       bool           // src is parsed only when wanted, for a leaf out of sight
	view       string         // what a component out of sight showed this frame, to parse when wanted
	text       string         // the string of a text node that wraps, to find where it wrapped, or of one cut to fit
	truncated  bool           // text was cut to fit, with "…"
	source     TextSource
	inner      bool      // cells drawn by the layout of a TextSource, which are not text of their own
	vp         *vpLayout // the layout of a viewport, whose rows are drawn from its buffer when wanted
	tm         TextMap   // a component that reports which position in its text each cell shows
	rev        uint64    // the revision of the viewport's buffer when the leaf was noted
}

// selEnd is an end of a selection, and where that end is among the
// leaves noted.
type selEnd struct {
	pos  selPos
	stop textsel.Stop
}

// selRange is a selection as laid out in a frame. It runs from cell pa of
// leaf a to cell pb of leaf b, in the order the leaves were drawn. With
// block, those are the corners of a rectangle. When leaf a is a leaf of
// text, the selection starts at qa in it instead, and when leaf b is, it
// ends before qb.
//
// An end may be in a list item that the list did not build. The selection
// then starts at the first leaf after that item, or ends at the last leaf
// before it. a is past b when no leaf is between the ends.
//
// selRange is comparable, so that a frame whose selection did not change is
// not composited again.
type selRange struct {
	a, b   int
	pa, pb image.Point
	qa, qb Pos
	block  bool
	show   bool
}

// cellStyle returns the colors and attributes of a Lip Gloss style as a
// cell style.
func cellStyle(look lipgloss.Style) uv.Style {
	var s uv.Style
	s.Fg, s.Bg = colorOf(look.GetForeground()), colorOf(look.GetBackground())
	attr := func(on bool, a uint8) {
		if on {
			s.Attrs |= a
		}
	}
	attr(look.GetBold(), uv.AttrBold)
	attr(look.GetItalic(), uv.AttrItalic)
	attr(look.GetFaint(), uv.AttrFaint)
	attr(look.GetStrikethrough(), uv.AttrStrikethrough)
	attr(look.GetBlink(), uv.AttrBlink)
	attr(look.GetReverse(), uv.AttrReverse)
	if look.GetUnderline() {
		s.Underline = look.GetUnderlineStyle()
		s.UnderlineColor = colorOf(look.GetUnderlineColor())
	}
	return s
}

// colorOf returns c, or nil for a color that is not set.
func colorOf(c color.Color) color.Color {
	if _, none := c.(lipgloss.NoColor); none {
		return nil
	}
	return c
}

// selected reports whether box b is the node in which the Root is selecting.
// It is false for a selection kept outside the Root.
func (r *renderer) selected(b *box) bool {
	return r.sel.ok && !r.sel.held && b.meta.selectable && !b.inert && b.key() == r.sel.key
}

// noteLeaves records the text leaves of box i, the node selected in, and the
// lists among them. They replace those recorded before. path is the box's
// path, and clip is what it is clipped to.
func (r *renderer) noteLeaves(i int, clip image.Rectangle, path uint64) {
	r.leaves = r.leaves[:0]
	r.outline.Reset()
	r.collectLeaves(i, clip, path, false)
}

// collectLeaves records the text leaves of box i, which is the selected node
// or a box inside it. path is the box's path, and clip is what it is clipped
// to. The leaves are every [Text], component, and [TextSource] in the box.
// Those out of sight, for example scrolled away, are included, so that a
// selection takes them too.
//
// What a [BoxNode] draws on its edges is decoration and is left out, and so
// is the line of a [RuleNode], but not what is placed on it. So is a node
// made unselectable, with all that is in it. The
// layout of a TextSource draws cells that are not text of their own, which
// inner marks. A [List] has only the items it built, so it is recorded with
// marks around them that stand for the items it did not build.
func (r *renderer) collectLeaves(i int, clip image.Rectangle, path uint64, inner bool) {
	if i < 0 || r.boxes[i].hidden || r.boxes[i].meta.unselectable {
		return
	}
	b := &r.boxes[i]
	vis := b.rect.Intersect(clip)
	kid := func(k int, inner bool) {
		if k < 0 {
			return
		}
		in := vis
		if r.boxes[k].float {
			// A layer that floats is clipped to the screen, not to what it is in.
			in = r.area
		}
		r.collectLeaves(k, in, childPath(path, r.boxes[k].slot), inner)
	}
	leaf := func(cells bool) *selLeaf {
		// A leaf is identified by its place in the selected node, not in the
		// tree, so that the selection stays on it when the node moves.
		key := nodeKey{path: path}
		if !b.meta.id.IsZero() {
			key = nodeKey{id: b.meta.id}
		}
		l := selLeaf{key: key, box: i, rect: b.rect, clip: vis, inner: inner}
		switch {
		case cells && !vis.Empty():
			// The leaf was drawn this frame, so its cells are
			// already parsed.
			l.src = r.leafCanvas(i)
		case cells:
			l.lazy = true
			// A component may change before its cells are wanted. Take what
			// it shows now, as paint would, and parse it when wanted.
			if _, text := b.child.(TextNode); !text {
				l.view = r.viewOf(i)
			}
		}
		if !inner {
			l.tm, l.source = textOfLeaf(b.child)
		}
		r.leaves = append(r.leaves, l)
		r.outline.AddLeaf(textsel.Leaf{Rect: l.rect, Clip: l.clip, Inner: inner, Open: l.tm != nil})
		return &r.leaves[len(r.leaves)-1]
	}
	switch n := b.child.(type) {
	case TextNode:
		l := leaf(true)
		if n.truncate || n.styled && !n.nowrap || r.wraps(i, n, b.rect.Dx()) {
			l.text, l.truncated = n.s, n.truncate
		}
	case BoxNode:
		kid(r.boxContent(i, n), inner)
	case ListNode:
		// kid clips the items to vis, and the headings at the top cover some.
		vis.Min.Y = max(vis.Min.Y, b.rect.Min.Y+b.listAt.cover)
		r.noteList(i, n, vis, path, inner, kid)
	case SlotNode, FlexNode, GridNode, WrapNode, ScrollNode, OverlayNode, LayerNode, CenterNode, TransitionNode, RuleNode:
		for _, k := range r.kidsOf(i) {
			kid(k, inner)
		}
	case ViewportNode:
		if l := r.viewportOf(i); l != nil && !inner {
			key := nodeKey{path: path}
			if !b.meta.id.IsZero() {
				key = nodeKey{id: b.meta.id}
			}
			rect, shown := viewportLeaf(l, vis)
			leaf := selLeaf{key: key, box: i, rect: rect, clip: shown, vp: l}
			if l.view.buf != nil {
				leaf.rev = l.view.buf.Rev()
			}
			r.leaves = append(r.leaves, leaf)
			r.outline.AddLeaf(textsel.Leaf{Rect: rect, Clip: shown})
		}
	case DrawableNode, ScrollbarNode, TooltipSinkNode:
	case ViewNode:
		leaf(true)
	default:
		if !b.laid {
			break
		}
		_, src := b.child.(TextSource)
		if src && !inner {
			leaf(false)
		}
		kid(b.expanded, inner || src)
	}
}

// textOfLeaf returns the TextMap or the TextSource that reports the text of
// a leaf drawn by c. For a [View], that is its [Viewer]. A component laid
// out by its Layout is only used as a TextSource.
func textOfLeaf(c Child) (TextMap, TextSource) {
	if n, ok := c.(ViewNode); ok {
		switch v := n.v.(type) {
		case TextMap:
			return v, nil
		case TextSource:
			return nil, v
		}
		return nil, nil
	}
	src, _ := c.(TextSource)
	return nil, src
}

// noteList records list n, which is box i at path with vis in sight, and the
// leaves of the items it built, between the list's marks. kid records the leaves of one
// item. Inside the layout of a [TextSource], whose cells are not text of
// their own, noteList records only the leaves. The headings kept at the top
// are left out, because they are out of order there.
func (r *renderer) noteList(i int, n ListNode, vis image.Rectangle, path uint64, inner bool, kid func(k int, inner bool)) {
	kids := r.kidsOf(i)[r.boxes[i].listAt.stuck:]
	if inner {
		for _, k := range kids {
			kid(k, true)
		}
		return
	}
	b := &r.boxes[i]
	l := textsel.List{Path: path, Box: i, Rect: b.rect, Count: n.count, First: b.list.First}
	l.Last = l.First - 1
	if len(kids) > 0 {
		// Each item is built with its index as its slot.
		first, last := &r.boxes[kids[0]], &r.boxes[kids[len(kids)-1]]
		l.First, l.Last = first.slot, last.slot
		if !vis.Empty() {
			l.Above, l.Below = first.rect.Min.Y < vis.Min.Y, last.rect.Max.Y > vis.Max.Y
		}
	}
	k := r.outline.OpenList(l)
	for _, kd := range kids {
		r.outline.InItem(k, r.boxes[kd].slot)
		kid(kd, false)
	}
	r.outline.CloseList(k)
}

// leafCanvas returns the cells of box i, a text node or a component, as
// paint draws them.
func (r *renderer) leafCanvas(i int) *canvas.Canvas {
	b := &r.boxes[i]
	n, ok := b.child.(TextNode)
	if !ok {
		return r.cache.Get(r.viewOf(i))
	}
	if n.hover != nil && r.isHovered(b) {
		n.style, n.styled = *n.hover, true
	}
	text, _ := r.textAt(i, n, b.rect.Dx(), b.rect.Dy())
	if n.trusted {
		return r.cache.Get(text)
	}
	return r.cache.Sanitized(text)
}

// cells returns the cells of leaf l. The cells of a leaf out of sight are
// parsed the first time they are wanted, instead of every frame.
func (r *renderer) cells(l *selLeaf) *canvas.Canvas {
	if l.lazy {
		if _, text := r.boxes[l.box].child.(TextNode); text {
			l.src = r.leafCanvas(l.box)
		} else {
			l.src = r.cache.Get(l.view)
		}
		l.lazy = false
	}
	return l.src
}

// findLeaf returns the index of the leaf with key k, or -1.
func (r *renderer) findLeaf(k nodeKey) int {
	for i := range r.leaves {
		if !r.leaves[i].inner && r.leaves[i].key == k {
			return i
		}
	}
	return -1
}

// leafAt returns the place in a leaf that the pointer at p selects to. That
// is the cell under the pointer. Failing that, it is the end of the nearest
// leaf before the pointer in reading order, preferring one directly above
// it. Failing that, it is the start of the first leaf.
func (r *renderer) leafAt(p image.Point) selPos {
	i, at := r.outline.LeafAt(p)
	if i < 0 {
		return selPos{}
	}
	return r.posIn(i, at)
}

// posIn returns the cell of leaf i that is nearest to at. For a point above
// the leaf, that is its first cell, and for one below it, its last.
// Otherwise it is the nearest cell of the row. In a leaf of text, posIn
// returns the text there instead, in the selection's unit.
func (r *renderer) posIn(i int, at image.Point) selPos {
	l := &r.leaves[i]
	var e selPos
	if l.isText() {
		e = r.textEnd(l, at, r.sel.unit, false)
	} else {
		w, h := l.rect.Dx(), l.rect.Dy()
		switch {
		case at.Y < 0:
			at = image.Point{}
		case at.Y >= h:
			at = image.Pt(w-1, h-1)
		default:
			at.X = min(max(at.X, 0), w-1)
		}
		e = selPos{leaf: l.key, at: at, ok: true}
	}
	r.outline.PlaceOf(i, &e.Place)
	return e
}

// stopOf returns where end e is among the leaves noted, as found by
// [textsel.Outline.StopOf]. level is the first of the end's items to
// look at.
func (r *renderer) stopOf(e *selPos, level int) textsel.Stop {
	leaf := -1
	if e.Edge == 0 {
		leaf = r.findLeaf(e.leaf)
	}
	return r.outline.StopOf(&e.Place, leaf, level)
}

// before reports whether end p, at stop a, comes before end q, at stop b,
// and whether that can be told. It decides as [textsel.Outline.Before]
// does, except that two ends in the same leaf are compared by where they
// are in it.
func (r *renderer) before(p *selPos, a textsel.Stop, q *selPos, b textsel.Stop) (before, known bool) {
	if a.Kind == textsel.StopLeaf && b.Kind == textsel.StopLeaf && a.I == b.I {
		return r.endBefore(a.I, p, q), true
	}
	return r.outline.Before(&p.Place, a, &q.Place, b)
}

// clampAt returns at, moved inside leaf i if it is outside.
func (r *renderer) clampAt(i int, at image.Point) image.Point {
	l := &r.leaves[i]
	return image.Pt(min(max(at.X, 0), l.rect.Dx()-1), min(max(at.Y, 0), l.rect.Dy()-1))
}

// resolveSel finds the selection among the leaves noted for this frame, from
// where the pointer was pressed and where it is now. It widens the selection
// to the words or lines it takes whole. In a leaf of text, that was already
// done when the ends were found.
//
// Positions in a viewport follow the edits to its buffer. When they cannot,
// the selection is lost.
//
// An end may be in a list item that the list did not build. The end is then
// at the list's mark before or after the items it built. What is in sight
// between the ends is still drawn, and the text of the items not built is
// read at the mark.
func (r *renderer) resolveSel() (selRange, bool) {
	s := &r.sel
	if len(r.leaves) == 0 {
		return selRange{}, false
	}
	if !s.anchor.ok {
		s.anchor = r.leafAt(s.press)
	}
	if s.dragging || !s.head.ok {
		s.head = r.leafAt(s.pointer)
	}
	a, b := r.stopOf(&s.anchor, 0), r.stopOf(&s.head, 0)
	if a.Kind == textsel.StopLost || b.Kind == textsel.StopLost {
		r.selLost = true
		return selRange{}, false
	}
	if a.Kind == textsel.StopNone || b.Kind == textsel.StopNone {
		return selRange{}, false
	}
	if a.Kind == textsel.StopLeaf && !follow(&r.leaves[a.I], &s.anchor) || b.Kind == textsel.StopLeaf && !follow(&r.leaves[b.I], &s.head) {
		r.selLost = true
		return selRange{}, false
	}
	if s.block {
		// A rectangle can only be made of cells in sight.
		if a.Kind != textsel.StopLeaf || b.Kind != textsel.StopLeaf {
			return selRange{}, false
		}
		// A TextMap can't describe a rectangle of cells.
		if r.leaves[a.I].tm == nil && r.leaves[b.I].tm == nil {
			g := selRange{a: a.I, b: b.I, block: true, show: s.active}
			g.pa, g.pb = r.corner(a.I, &s.anchor), r.corner(b.I, &s.head)
			return g, true
		}
	}
	ea, eb := selEnd{pos: s.anchor, stop: a}, selEnd{pos: s.head, stop: b}
	if first, known := r.before(&s.head, b, &s.anchor, a); known {
		s.headFirst = first
	}
	if s.headFirst {
		ea, eb = eb, ea
	}
	g := r.rangeOf(&ea, &eb, s.unit)
	g.show = g.show && s.active
	r.ends = [2]selEnd{ea, eb}
	return g, true
}

// rangeOf returns the selection from end ea to end eb, as laid out in the
// leaves noted. eb must not come before ea. The selection runs from the
// first leaf at or after ea to the last leaf at or before eb. A leaf that
// holds an end is taken from or up to that end, in whole units of unit. The
// other leaves are taken whole. When no leaf is between the ends, a of the
// result is past b.
func (r *renderer) rangeOf(ea, eb *selEnd, unit textsel.Unit) selRange {
	g := selRange{a: r.outline.FirstAfter(ea.stop), b: r.outline.LastBefore(eb.stop), show: true}
	if g.a > g.b {
		return g
	}
	atA, atB := ea.stop.Kind == textsel.StopLeaf, eb.stop.Kind == textsel.StopLeaf
	la, lb := &r.leaves[g.a], &r.leaves[g.b]
	if atA {
		if la.isText() {
			g.qa = ea.pos.from
		} else {
			g.pa = r.clampAt(g.a, ea.pos.at)
		}
	}
	switch {
	case !atB && lb.isText():
		g.qb = textEndPos(lb)
	case !atB:
		g.pb = image.Pt(lb.rect.Dx()-1, lb.rect.Dy()-1)
	case lb.isText():
		g.qb = eb.pos.to
		if atA && g.a == g.b && eb.pos.to.Before(ea.pos.to) {
			g.qb = ea.pos.to
		}
	default:
		g.pb = r.clampAt(g.b, eb.pos.at)
	}
	switch unit {
	case textsel.UnitLine:
		if atA && !la.isText() {
			g.pa.X = 0
		}
		if atB && !lb.isText() {
			g.pb.X = lb.rect.Dx() - 1
		}
	case textsel.UnitWord:
		// In a leaf of text, the end already took its word when it
		// was found.
		okA := false
		if atA && !la.isText() {
			var x0 int
			if x0, _, okA = r.wordAt(g.a, g.pa); okA {
				g.pa.X = x0
			}
		}
		if atB && !lb.isText() {
			if _, x1, ok := r.wordAt(g.b, g.pb); ok {
				g.pb.X = x1
			}
		}
		if atA && atB && g.a == g.b && !la.isText() && g.pa == g.pb && !okA {
			// A double click on a blank selects nothing.
			g.show = false
		}
	case textsel.UnitCell:
	}
	if atA && atB && la.isText() && g.a == g.b && !g.qa.Before(g.qb) {
		// No text is taken, for example past the end of a row.
		g.show = false
	}
	return g
}

// endBefore reports whether end p of a selection comes before end q, when
// both are in leaf i.
func (r *renderer) endBefore(i int, p, q *selPos) bool {
	if r.leaves[i].isText() {
		return p.from.Before(q.from)
	}
	pa, pb := r.clampAt(i, q.at), r.clampAt(i, p.at)
	return pb.Y < pa.Y || pb.Y == pa.Y && pb.X < pa.X
}

// corner returns the cell of leaf i that end e of a block selection is at,
// as laid out now. In a viewport, that is e's column, on the row where the
// start of e's row is now shown.
func (r *renderer) corner(i int, e *selPos) image.Point {
	l := &r.leaves[i]
	if l.vp == nil {
		return r.clampAt(i, e.at)
	}
	row := 0
	if v := &l.vp.view; v.buf != nil {
		row, _ = v.index().CellOf(linebuf.Pos(e.corner), false, &r.vpScratch)
	}
	return image.Pt(max(e.col, 0), row)
}

// leafCell returns the cell at x, y of leaf i, or nil if the leaf has
// none there.
func (r *renderer) leafCell(i, x, y int) *uv.Cell { return r.leafCellOf(&r.leaves[i], x, y) }

// leafCellOf returns the cell at x, y of leaf l, or nil if the leaf has
// none there.
func (r *renderer) leafCellOf(l *selLeaf, x, y int) *uv.Cell {
	if l.vp != nil {
		return r.cache.Get(r.vpRowCells(l.vp, y)).CellAt(x, 0)
	}
	if src := r.cells(l); src != nil {
		return src.CellAt(x, y)
	}
	return r.cellAt(l.rect.Min.Add(image.Pt(x, y)))
}

// cellAt returns the cell that the leaves have at p, as laid out, or nil.
func (r *renderer) cellAt(p image.Point) *uv.Cell {
	for i := len(r.leaves) - 1; i >= 0; i-- {
		if l := &r.leaves[i]; p.In(l.rect) {
			if l.vp != nil {
				return r.leafCell(i, p.X-l.rect.Min.X, p.Y-l.rect.Min.Y)
			}
			if src := r.cells(l); src != nil {
				return src.CellAt(p.X-l.rect.Min.X, p.Y-l.rect.Min.Y)
			}
		}
	}
	return nil
}

// wordAt returns the first and last columns of the word at p in leaf i, and
// whether there is a word there.
func (r *renderer) wordAt(i int, p image.Point) (x0, x1 int, ok bool) {
	return r.wordIn(&r.leaves[i], p)
}

// paintSelection finds the selection in the leaves of box i, the selected
// node, clipped to clip. It adds the op that draws the selection over them.
func (r *renderer) paintSelection(i int, clip image.Rectangle) {
	if !r.parse {
		return
	}
	r.noteLeaves(i, clip, 0)
	g, ok := r.settle()
	if !ok {
		return
	}
	b := &r.boxes[i]
	vis := b.rect.Intersect(clip)
	if b.hidden || vis.Empty() || !g.show || g.a > g.b {
		// Nothing selected is in sight, for example because both ends are in
		// items of a list that were scrolled away on the same side.
		return
	}
	// An edit to a viewport's text may move the cells of a position without
	// changing anything drawn, for example when a tab becomes spaces. The
	// revisions of the buffers make the op differ in that case.
	var rev uint64
	for k := g.a; k <= g.b; k++ {
		rev += r.leaves[k].rev
		if vp := r.leaves[k].vp; vp != nil {
			rev += tabRev(vp.view.buf)
		}
	}
	r.ops = append(r.ops, op{kind: opSelect, rect: b.rect, clip: vis, sel: g, t: r.flashT, rev: rev})
}

// tabRev returns what the width of the tabs adds to the revision of an op. They
// move the cells of a position as an edit does.
func tabRev(b *Buffer) uint64 {
	if b == nil {
		return 0
	}
	return uint64(b.TabWidth()) << 48 //nolint:gosec // It's at most 16.
}

// settle finds the selection in the leaves noted. It keeps the range found,
// which is drawn and copied for the selection until the next frame.
func (r *renderer) settle() (selRange, bool) {
	r.selMemo.Reset()
	g, ok := r.resolveSel()
	r.rng, r.rngSeq = g, -1
	if ok {
		r.rngSeq = r.sel.seq
	}
	return g, ok
}

// selectAll makes s select all the text of its node, and reports whether the
// node has any. The node is selectable, and vis is where it was shown in the
// last frame.
//
// The selection runs from the start of the node's text to its end, not from
// its first leaf to its last. It therefore takes every item of a list in the
// node. It costs no more for a list of many items, because their text is
// read only when it is wanted.
func (r *renderer) selectAll(s *selection, vis image.Rectangle) bool {
	r.rngSeq = -1
	box := -1
	for k := range r.boxes {
		// A box that was never laid out is not the node on screen. An
		// example is a box built for a side that its layer did not go on.
		if b := &r.boxes[k]; b.meta.selectable && !b.hidden && !b.rect.Empty() && b.key() == s.key {
			box = k
			break
		}
	}
	if box < 0 {
		return false
	}
	r.noteLeaves(box, vis, 0)
	if !slices.ContainsFunc(r.leaves, func(l selLeaf) bool { return !l.inner }) {
		return false
	}
	s.anchor, s.head = selPos{Edge: -1, ok: true}, selPos{Edge: 1, ok: true}
	r.sel = *s
	_, ok := r.settle()
	return ok
}

// executeSelect draws the selection over the cells of t that it covers.
func (r *renderer) executeSelect(o *op, t target) {
	th := r.theme.Theme() // nil without a Root
	r.selPaint.NoColor = r.images.Depth == style.DepthNone || th != nil && th.Depth() == style.DepthNone
	if o.t < 0 {
		r.eachSelected(o, func(p image.Point) {
			if c := t.c.CellAt(p.X-t.origin.X, p.Y-t.origin.Y); c != nil {
				r.selPaint.Highlight(c, &r.env, &r.mixer)
			}
		})
		return
	}
	// The flash sweeps across the copied cells, so find their bounds first.
	var area image.Rectangle
	r.eachSelected(o, func(p image.Point) {
		area = area.Union(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))})
	})
	r.eachSelected(o, func(p image.Point) {
		if c := t.c.CellAt(p.X-t.origin.X, p.Y-t.origin.Y); c != nil {
			r.selPaint.Flash(c, p, o.t, area, &r.env, &r.mixer)
		}
	})
}

// eachSelected calls fn with each cell on screen that the selection of op
// o covers.
func (r *renderer) eachSelected(o *op, fn func(p image.Point)) {
	// Only cells in sight are visited, however much is selected.
	g := &o.sel
	if o.held > 0 {
		l := &r.helds[o.held-1].leaf
		r.textCells(l, g.qa, g.qb, l.clip.Intersect(o.clip), fn)
		return
	}
	if g.block {
		area := r.blockRect(g).Intersect(o.clip)
		for i := range r.leaves {
			if l := &r.leaves[i]; !l.inner {
				in := l.clip.Intersect(area)
				for y := in.Min.Y; y < in.Max.Y; y++ {
					for x := in.Min.X; x < in.Max.X; x++ {
						fn(image.Pt(x, y))
					}
				}
			}
		}
		return
	}
	for i := g.a; i <= g.b; i++ {
		l := &r.leaves[i]
		in := l.clip.Intersect(o.clip)
		if l.inner || in.Empty() {
			continue
		}
		if l.isText() {
			from, to := r.textSpan(g, i)
			r.textCells(l, from, to, in, fn)
			continue
		}
		in = in.Sub(l.rect.Min)
		from, to := r.leafSpan(g, i)
		for y := max(from.Y, in.Min.Y); y <= min(to.Y, in.Max.Y-1); y++ {
			x0, x1 := textsel.RowSpan(from, to, y, l.rect.Dx())
			for x := max(x0, in.Min.X); x <= min(x1, in.Max.X-1); x++ {
				fn(l.rect.Min.Add(image.Pt(x, y)))
			}
		}
	}
}

// leafSpan returns the first and last cells of leaf i that g selects.
func (r *renderer) leafSpan(g *selRange, i int) (from, to image.Point) {
	l := &r.leaves[i]
	to = image.Pt(l.rect.Dx()-1, l.rect.Dy()-1)
	if i == g.a {
		from = g.pa
	}
	if i == g.b {
		to = g.pb
	}
	return from, to
}

// textSpan returns the start and end of the text that g selects in leaf i,
// which is a leaf of text.
func (r *renderer) textSpan(g *selRange, i int) (from, to Pos) {
	l := &r.leaves[i]
	to = textEndPos(l)
	if i == g.a {
		from = g.qa
	}
	if i == g.b {
		to = g.qb
	}
	return from, to
}

// blockRect returns the rectangle of a block selection, as laid out.
func (r *renderer) blockRect(g *selRange) image.Rectangle {
	return textsel.Corners(r.leaves[g.a].rect.Min.Add(g.pa), r.leaves[g.b].rect.Min.Add(g.pb))
}

// selectedText returns the text of the selection found in the last frame,
// and whether the selection is still there. Positions in a viewport are
// followed through the edits made to its buffer since the frame, and those
// edits may have removed the text. List items that the frame did not build
// are built now for their text, separately from the frame.
//
// The text is cached for reading it again. The cache lasts until the next
// frame, until the selection is found again, or until a buffer the text was
// read from is edited.
func (r *renderer) selectedText() (string, bool) {
	m, key := &r.selMemo, textKey{seq: r.rngSeq}
	if text, ok := m.Get(key); ok {
		return text, true
	}
	g := &r.rng
	t := selText{unit: r.sel.unit, revs: m.Read()}
	var text string
	if g.block {
		var ok bool
		if text, ok = r.blockText(&t, g); !ok {
			m.Done(key, "", t.revs, false)
			return "", false
		}
	} else {
		ea, eb := r.ends[0], r.ends[1]
		// The edits since the frame may have left nothing selected.
		now, ok := r.rangeNow(&ea, &eb)
		ok = ok && now.show && r.writeSel(&t, &now, &ea, &eb)
		r.aside = nil
		if !ok {
			m.Done(key, "", t.revs, false)
			return "", false
		}
		text = t.String()
	}
	m.Done(key, text, t.revs, !t.live)
	return text, true
}

// textKey is the cache key for the text of a selection. seq identifies the
// selection. rg is its range, for a selection kept outside the Root.
type textKey struct {
	seq int
	rg  Range
}

// selText collects the text of a selection as it is read, leaf by leaf, in
// whole units of unit. It also records what the text was read from.
type selText struct {
	textsel.Joiner

	unit textsel.Unit
	// revs are the buffers of the viewports that were read. live is set once
	// a [TextMap] or [TextSource] is read, because its text may change
	// without the Root knowing.
	revs []textsel.StoreRev
	live bool
}

// from records that the text of leaf l is read.
func (t *selText) from(l *selLeaf) {
	switch {
	case l.vp != nil:
		if buf := l.vp.view.buf; buf != nil {
			t.revs = textsel.NoteStore(t.revs, &buf.s)
		}
	case l.tm != nil, l.source != nil:
		t.live = true
	}
}

// writeSel adds the text of the selection from end ea to end eb to t. The
// ends are in order, and g is the selection's range in the leaves noted. The
// text is that of the leaves between the ends and, at each mark between
// them, of the selected items that the list did not build. writeSel returns
// false when the text cannot be read, because an end is not found in the
// item that was built to find it in.
func (r *renderer) writeSel(t *selText, g *selRange, ea, eb *selEnd) bool {
	return r.outline.Walk(ea.stop, eb.stop,
		func(i int) { r.writeLeaf(t, g, i) },
		func(m int) bool { return r.writeItems(t, m, ea, eb) })
}

// writeLeaf adds the text that g selects in leaf i to t.
func (r *renderer) writeLeaf(t *selText, g *selRange, i int) {
	l := &r.leaves[i]
	if l.inner {
		return
	}
	t.from(l)
	if l.isText() {
		from, to := r.textSpan(g, i)
		t.Add(leafTextOf(l, from, to), l.rect.Min.Y, l.rect.Max.Y-1)
		return
	}
	from, to := r.leafSpan(g, i)
	t.Add(r.leafText(l, from, to), l.rect.Min.Y+from.Y, l.rect.Min.Y+to.Y)
}

// writeItems adds to t the text of the selected items that a list did not
// build at mark m. Those are the items before the first one it built, or
// after the last. They start with the item ea is in when ea is at m, and end
// with the item eb is in when eb is at m.
func (r *renderer) writeItems(t *selText, m int, ea, eb *selEnd) bool {
	l := &r.outline.Lists[r.outline.Marks[m].List]
	from, to, in, out := r.outline.Unbuilt(m, ea.stop, &ea.pos.Place, eb.stop, &eb.pos.Place)
	n, _ := r.boxes[l.Box].child.(ListNode)
	for j := from; j <= to; j++ {
		var a, b *selEnd
		if in && j == from {
			a = ea
		}
		if out && j == to {
			b = eb
		}
		if a == nil && b == nil && n.itemText != nil {
			t.Apart = true
			t.Add(itemApart(n.count, j, n.itemText), 0, 0)
			t.Apart = true
			continue
		}
		if !r.writeItem(t, l, n, j, a, b) {
			return false
		}
	}
	return true
}

// writeItem adds the text of item j of list n to t. l is the list as noted.
// The list did not build the item, so writeItem builds it now, as the list
// would. ea and eb may be nil. The text starts at ea when it is given, and
// ends at eb when it is given. Each item is on rows of its own.
func (r *renderer) writeItem(t *selText, l *textsel.List, n ListNode, j int, ea, eb *selEnd) bool {
	c := itemApart(n.count, j, n.item)
	if c == nil || absent(c) {
		return true
	}
	a := r.asideOf()
	root := a.buildAside(l.Rect.Dx(), c)
	defer a.cache.EndFrame(a.area.Dx() * a.area.Dy())
	a.noteLeaves(root, image.Rectangle{}, childPath(l.Path, j))
	start, finish := selEnd{stop: textsel.Stop{Kind: textsel.StopBegin}}, selEnd{stop: textsel.Stop{Kind: textsel.StopEnd}}
	if ea != nil && !a.endIn(ea, &start) || eb != nil && !a.endIn(eb, &finish) {
		return false
	}
	if ea != nil && eb != nil {
		if first, known := a.before(&finish.pos, finish.stop, &start.pos, start.stop); known && first {
			start, finish = finish, start
		}
	}
	g := a.rangeOf(&start, &finish, t.unit)
	t.Apart = true
	ok := a.writeSel(t, &g, &start, &finish)
	t.Apart = true
	return ok
}

// endIn finds end e in the leaves that r noted for an item it built
// separately from the frame. It stores the end in at, and reports whether
// the end is there.
func (r *renderer) endIn(e, at *selEnd) bool {
	at.pos = e.pos
	at.stop = r.stopOf(&at.pos, e.stop.Level+1)
	switch at.stop.Kind {
	case textsel.StopLeaf:
		return follow(&r.leaves[at.stop.I], &at.pos)
	case textsel.StopMark:
		return true
	case textsel.StopNone, textsel.StopBegin, textsel.StopEnd, textsel.StopLost:
	}
	return false
}

// asideOf returns the renderer that builds the list items that r did not
// build. It is made the first time it is wanted.
func (r *renderer) asideOf() *renderer {
	if r.aside == nil {
		a := newRenderer(r.method)
		a.screen, a.words.Chars, a.apart = r.screen, r.words.Chars, true
		r.aside = a
	}
	return r.aside
}

// buildAside lays out c, an item of a list w cells wide, and returns its
// box. The item is laid out as the list would do it: as wide as the list,
// and as tall as it wants. It replaces what r built before.
//
// buildAside is for reading the text of an item that a frame did not build.
// r is therefore not the frame's renderer. It keeps no state for the frame
// and animates nothing, and what it builds is not drawn.
func (r *renderer) buildAside(w int, c Child) int {
	clear(r.boxes)
	clear(r.memo)
	r.boxes, r.kids = r.boxes[:0], r.kids[:0]
	r.vps, r.vpRows = r.vps[:0], r.vpRows[:0]
	r.arrows = r.arrows[:0]
	defer r.frameMemos.Retire()
	defer r.textMemos.Retire()
	defer r.styled.Retire()
	root := r.build(c, -1, 0)
	r.area = image.Rect(0, 0, w, r.measure(root, Size{W: w, H: unbounded}).H)
	r.arrange(root, r.area)
	return root
}

// rangeNow returns the range of the selection from end ea to end eb as it is
// now, not as the last frame found it. An end in a viewport is followed
// through the edits made to its buffer since. The range is then found again
// from the ends, as the next frame would do it, so that the text read before
// that frame is the same as after it. rangeNow returns false when an end
// could not be followed.
func (r *renderer) rangeNow(ea, eb *selEnd) (selRange, bool) {
	for _, e := range [2]*selEnd{ea, eb} {
		if e.stop.Kind == textsel.StopLeaf && !follow(&r.leaves[e.stop.I], &e.pos) {
			return selRange{}, false
		}
	}
	return r.rangeOf(ea, eb, r.sel.unit), true
}

// leafText returns the text of leaf l, a leaf of cells, between the cells
// from and to, inclusive, in reading order.
func (r *renderer) leafText(l *selLeaf, from, to image.Point) string {
	if l.source != nil {
		return l.source.SelectedText(Span{Start: from, End: to, Size: Size{W: l.rect.Dx(), H: l.rect.Dy()}})
	}
	src := r.cells(l)
	if src == nil {
		return ""
	}
	if l.truncated && from.Y == to.Y {
		if s, ok := textsel.CutText(src, textfit.OneLine(ansi.Strip(l.text)), from.Y, from.X, to.X); ok {
			return s
		}
	}
	var joins []textsel.Join
	if l.text != "" && !l.truncated && to.Y > from.Y {
		joins = textsel.WrapJoins(src, l.text)
	}
	return textsel.SpanText(src.CellAt, l.rect.Dx(), from, to, joins)
}

// blockText returns the text of block selection g, one line for each row,
// and whether the selection is still there. It records in t what it reads
// the text from. In a viewport, the corners of the rectangle are followed
// through the edits made to its buffer since the frame. Those edits may have
// removed the text the corners were in.
func (r *renderer) blockText(t *selText, g *selRange) (string, bool) {
	a, b := r.sel.anchor, r.sel.head
	if !follow(&r.leaves[g.a], &a) || !follow(&r.leaves[g.b], &b) {
		return "", false
	}
	area := textsel.Corners(r.leaves[g.a].rect.Min.Add(r.corner(g.a, &a)), r.leaves[g.b].rect.Min.Add(r.corner(g.b, &b)))
	la, lb := &r.leaves[g.a], &r.leaves[g.b]
	t.from(la)
	t.from(lb)
	switch {
	case g.a == g.b && la.vp != nil:
		// The rows of a viewport on its own are read as they are now.
		return vpBlockText(la.vp, area.Min.Sub(la.rect.Min), area.Max.Sub(la.rect.Min).Sub(image.Pt(1, 1))), true
	case g.a == g.b && la.source != nil:
		return la.source.SelectedText(Span{
			Start: area.Min.Sub(la.rect.Min), End: area.Max.Sub(la.rect.Min).Sub(image.Pt(1, 1)), Block: true,
			Size: Size{W: la.rect.Dx(), H: la.rect.Dy()},
		}), true
	}
	// Otherwise the text is read from cells as the last frame laid them out.
	// Those cells are out of date when a viewport under the rectangle, or at
	// one of its corners, was edited since.
	edited := func(l *selLeaf) bool { return l.vp != nil && l.vp.view.buf != nil && l.vp.view.buf.Rev() != l.rev }
	if edited(la) || edited(lb) {
		return "", false
	}
	for i := range r.leaves {
		if l := &r.leaves[i]; !l.inner && l.rect.Overlaps(area) {
			t.from(l)
			if edited(l) {
				return "", false
			}
		}
	}
	return textsel.RectText(func(x, y int) *uv.Cell { return r.cellAt(image.Pt(x, y)) }, area), true
}

// heldLeaf is a selection whose range is kept outside the Root, for example
// by an [Editable]. The Root reads the range each frame with get, and sets
// it from the mouse with set, whose command it returns. leaf is the text the
// selection is in. The range is drawn over leaf, and the mouse finds
// positions in leaf.
type heldLeaf struct {
	leaf selLeaf
	get  func() Range
	set  func(Range) tea.Cmd
	// last is the range when the Root last saw it. When the range
	// has changed since, it was changed outside the Root, and
	// becomes the selection.
	last Range
}

// paintHeld records box i, an [Editable] drawn at vis that keeps its own
// selection. It adds the op that draws the selected range over the box.
func (r *renderer) paintHeld(i int, ed Editable, vis image.Rectangle) {
	b := &r.boxes[i]
	r.addHeld(heldLeaf{
		leaf: selLeaf{key: b.key(), box: i, rect: b.rect, clip: vis, tm: ed, lazy: true, view: r.viewOf(i)},
		get:  ed.Selection,
		set:  func(rg Range) tea.Cmd { ed.Select(rg); return nil },
	}, b.rect, vis)
}

// addHeld records h, a selection kept outside the Root. rect is where its
// node is laid out, and vis where it is drawn. When the range holds text,
// addHeld adds the op that draws it over the node. While the copy flash runs
// over the range, the op draws the flash instead.
func (r *renderer) addHeld(h heldLeaf, rect, vis image.Rectangle) {
	for k := range r.prevHelds {
		if r.prevHelds[k].leaf.key == h.leaf.key {
			h.last = r.prevHelds[k].last
			break
		}
	}
	r.helds = append(r.helds, h)
	rg := h.get()
	if rg.Empty() {
		return
	}
	t := -1.0
	if r.heldFlashT >= 0 && r.heldFlash == h.leaf.key {
		t = r.heldFlashT
	}
	var buf *Buffer
	rev := h.leaf.rev
	if h.leaf.vp != nil {
		buf = h.leaf.vp.view.buf
		rev += tabRev(buf)
	}
	r.ops = append(r.ops, op{
		kind: opSelect, rect: rect, clip: vis, held: len(r.helds), t: t, rev: rev, buf: buf,
		sel: selRange{qa: rg.From(), qb: rg.To(), show: true},
	})
}

// isText reports whether leaf l is a leaf of text, which is a viewport
// or a [TextMap]. A selection in it is kept as positions in its text,
// not as cells.
func (l *selLeaf) isText() bool { return l.vp != nil || l.tm != nil }

func (l *selLeaf) size() Size { return Size{W: l.rect.Dx(), H: l.rect.Dy()} }

// textPosAt returns the position in the text of leaf l, a leaf of text, of
// the character at cell at. The cell is relative to the leaf's top-left.
func (r *renderer) textPosAt(l *selLeaf, at image.Point) Pos {
	if l.vp != nil {
		if v := &l.vp.view; v.buf != nil {
			return Pos(v.index().PosAt(at.Y, at.X, &r.vpScratch))
		}
		return Pos{}
	}
	return l.tm.PosAt(at, l.size())
}

// textAfter returns the position after the character at cell at of leaf l.
// That is the next position shown by a cell to the right, so a wide
// character is stepped over. For a cell past the text of its row, it is the
// position of the cell itself.
func (r *renderer) textAfter(l *selLeaf, at image.Point) Pos {
	if l.vp != nil {
		if v := &l.vp.view; v.buf != nil {
			return Pos(v.index().After(at.Y, at.X, &r.vpScratch))
		}
		return Pos{}
	}
	size := l.size()
	p := l.tm.PosAt(at, size)
	for x := at.X + 1; x <= size.W; x++ {
		if q := l.tm.PosAt(image.Pt(x, at.Y), size); q != p {
			return q
		}
	}
	return p
}

// textLine returns the start and end of the given line in the text of
// leaf l.
func textLine(l *selLeaf, line int) (from, to Pos) {
	if l.vp != nil && l.vp.view.buf != nil {
		buf := l.vp.view.buf
		return buf.Clamp(Pos{Line: line}), buf.Clamp(Pos{Line: line, Col: math.MaxInt})
	}
	return Pos{Line: line}, Pos{Line: line, Col: math.MaxInt}
}

// textEnd returns the end of a selection at cell at of leaf l, a leaf of
// text. The cell is relative to the leaf's top-left. The end takes the whole
// word or line at the cell, as given by unit, or else the character there.
// With caret, it takes no character, and is the place before it.
//
// A cell above the leaf is at the leaf's start, and one below it at its end.
// A cell past either side of a row is at that end of the row.
func (r *renderer) textEnd(l *selLeaf, at image.Point, unit textsel.Unit, caret bool) selPos {
	w, h := l.rect.Dx(), l.rect.Dy()
	switch {
	case at.Y < 0:
		at = image.Point{}
	case at.Y >= h:
		at = image.Pt(w, h-1)
	default:
		at.X = min(max(at.X, 0), w)
	}
	p := r.textPosAt(l, at)
	e := selPos{leaf: l.key, at: image.Pt(min(at.X, w-1), at.Y), from: p, to: p, ok: true}
	switch unit {
	case textsel.UnitWord:
		if l.vp != nil {
			if from, to, ok := r.vpWord(l.vp, at); ok {
				e.from, e.to = from, to
			}
		} else if x0, x1, ok := r.wordIn(l, at); ok {
			e.from, e.to = r.textPosAt(l, image.Pt(x0, at.Y)), r.textAfter(l, image.Pt(x1, at.Y))
		}
	case textsel.UnitLine:
		e.from, e.to = textLine(l, p.Line)
	case textsel.UnitCell:
		if !caret {
			e.to = r.textAfter(l, at)
		}
	}
	if l.vp != nil {
		// A corner of a block is kept as its row, given by where the row
		// starts in the text, and its column.
		e.corner, e.col = r.textPosAt(l, image.Pt(0, at.Y)), at.X
		e.buf = l.vp.view.buf
		if e.buf != nil {
			e.rev = e.buf.Rev()
		}
	}
	return e
}

// textEndPos returns the end of the text of leaf l. For a viewport, that is
// the end of its buffer. For a [TextMap], it is a position past any text,
// which the TextMap clamps.
func textEndPos(l *selLeaf) Pos {
	if l.vp != nil {
		if l.vp.view.buf == nil {
			return Pos{}
		}
		return l.vp.view.buf.End()
	}
	return Pos{Line: math.MaxInt, Col: math.MaxInt}
}

// follow moves the positions of e, an end of a selection in leaf l, through
// the edits made to the leaf's text since they were found. It reports
// whether it could. It can't when the text was set again, or when the leaf
// now shows another buffer.
func follow(l *selLeaf, e *selPos) bool {
	if l.vp == nil {
		return true
	}
	buf := l.vp.view.buf
	if buf != e.buf {
		return false
	}
	if buf == nil || buf.Rev() == e.rev {
		return true
	}
	cs, ok := buf.changesSince(e.rev)
	if !ok {
		return false
	}
	for _, c := range cs {
		from, to := c.MapSpan(linebuf.Pos(e.from), linebuf.Pos(e.to))
		e.from, e.to, e.corner = Pos(from), Pos(to), Pos(c.Map(linebuf.Pos(e.corner), false))
	}
	e.rev = buf.Rev()
	return true
}

// heldRange returns the range to give an [Editable] for a selection from end
// a to end b. It runs from the caret at a to the caret at b, and includes
// all of what the ends take whole, such as words.
func heldRange(a, b selPos) Range {
	if b.from.Before(a.from) {
		return Range{Anchor: a.to, Head: b.from}
	}
	return Range{Anchor: a.from, Head: b.to}
}

// heldCaret returns the range to give h for a selection from end a to end b,
// as heldRange does. In a viewport, it also makes the caret show on the row
// that the pointer at b is on. It sets EndOfRow when the Head is where the
// line wraps after that row. A [TextMap] reports only positions, so EndOfRow
// stays unset in the range of an [Editable].
func (r *renderer) heldCaret(h *heldLeaf, a, b selPos) Range {
	rg := heldRange(a, b)
	if l := h.leaf.vp; l != nil && l.view.buf != nil {
		rg.EndOfRow = l.view.index().EndsRow(linebuf.Pos(rg.Head), b.at.Y, &r.vpScratch)
	}
	return rg
}

// wordIn returns the first and last columns of the word at cell at of leaf
// l, and whether there is a word there.
func (r *renderer) wordIn(l *selLeaf, at image.Point) (x0, x1 int, ok bool) {
	return r.words.At(l.rect.Dx(), at.X, func(x int) *uv.Cell { return r.leafCellOf(l, x, at.Y) })
}

// textCells calls fn with each cell on screen, inside clip, that shows the
// text of leaf l between from and to.
func (r *renderer) textCells(l *selLeaf, from, to Pos, clip image.Rectangle, fn func(p image.Point)) {
	if !from.Before(to) || clip.Empty() {
		return
	}
	if l.vp != nil {
		r.vpCells(l.vp, from, to, clip, fn)
		return
	}
	at := l.rect.Min
	l.tm.Cells(from, to, l.size(), func(y, x0, x1 int) {
		y += at.Y
		if y < clip.Min.Y || y >= clip.Max.Y {
			return
		}
		for x := max(at.X+x0, clip.Min.X); x < at.X+x1 && x < clip.Max.X; x++ {
			fn(image.Pt(x, y))
		}
	})
}

// leafTextOf returns the text of leaf l, a leaf of text, between from
// and to.
func leafTextOf(l *selLeaf, from, to Pos) string {
	if l.vp != nil {
		if l.vp.view.buf == nil {
			return ""
		}
		if fn := l.vp.selText; fn != nil {
			return fn(from, to)
		}
		return l.vp.view.buf.TextIn(from, to)
	}
	return l.tm.Text(from, to)
}

// heldAt returns the selection that the node with key k keeps outside the
// Root, as of the last frame, or nil.
func (r *Root) heldAt(k nodeKey) *heldLeaf {
	for i := range r.r.helds {
		if h := &r.r.helds[i]; h.leaf.key == k {
			return h
		}
	}
	return nil
}

// setHeld sets the range of h from the mouse and records it as seen. It
// keeps the resulting command for the Root to return.
func (r *Root) setHeld(h *heldLeaf, rg Range) {
	if cmd := h.set(rg); cmd != nil {
		r.heldCmds = append(r.heldCmds, cmd)
	}
	h.last = h.get()
}

// takeHeldCmds returns the commands of the ranges set from the mouse since
// its last call.
func (r *Root) takeHeldCmds() tea.Cmd {
	if len(r.heldCmds) == 0 {
		return nil
	}
	cmd := tea.Batch(r.heldCmds...)
	r.heldCmds = r.heldCmds[:0]
	return cmd
}

// collapseHeld collapses the ranges kept outside the Root to their carets.
// With keep, it leaves out the range of the node with key except.
func (r *Root) collapseHeld(except nodeKey, keep bool) {
	for i := range r.r.helds {
		h := &r.r.helds[i]
		if keep && h.leaf.key == except {
			continue
		}
		if rg := h.get(); !rg.Empty() {
			r.setHeld(h, rg.Collapse())
		}
	}
}

// checkHeld looks for ranges kept outside the Root that changed since the
// Root last saw them, for example from the keyboard. If such a range holds
// text, it becomes the selection, and any other selection is cleared.
func (r *Root) checkHeld() {
	for i := range r.r.helds {
		h := &r.r.helds[i]
		rg := h.get()
		if rg == h.last {
			continue
		}
		h.last = rg
		if rg.Empty() || r.sel.ok && r.sel.held && r.sel.key == h.leaf.key {
			continue
		}
		key := h.leaf.key
		r.collapseHeld(key, true)
		r.selSeq++
		r.sel = selection{ok: true, key: key, seq: r.selSeq, held: true, active: true}
		if f := r.r.frame; f != nil {
			if k := f.find(key); k >= 0 {
				r.sel.id = f.nearestID(k)
			}
		}
		if r.flash.ok && !r.flash.held {
			r.flash = selection{}
		}
	}
}

// heldEnd returns the end of a selection in h for the pointer at p on
// screen. The end takes text in whole units of unit.
func (r *Root) heldEnd(h *heldLeaf, p image.Point, unit textsel.Unit) selPos {
	return r.r.textEnd(&h.leaf, p.Sub(h.leaf.rect.Min), unit, true)
}

// startHeld starts selecting in h, a selection kept outside the Root. The
// left button went down at p on entry i of frame f, the node of h.
func (r *Root) startHeld(f *Frame, i int, h *heldLeaf, p image.Point, unit textsel.Unit, mod tea.KeyMod) {
	key := h.leaf.key
	r.collapseHeld(key, true)
	end := r.heldEnd(h, p, unit)
	anchor := end
	extend := mod.Contains(tea.ModShift) && unit == textsel.UnitCell
	if extend {
		// Shift moves the caret and keeps the Anchor.
		at := h.get().Anchor
		anchor = selPos{leaf: key, from: at, to: at, ok: true}
	}
	r.selSeq++
	r.sel = selection{
		ok: true, key: key, id: f.nearestID(i), seq: r.selSeq, press: p, pointer: p,
		unit: unit, held: true, anchor: anchor, head: end, active: unit != textsel.UnitCell || extend, dragging: true,
	}
	r.setHeld(h, r.r.heldCaret(h, anchor, end))
}

// dragHeld moves the Head of the range being dragged to the text under the
// pointer, in the last frame. It does nothing unless a range kept outside
// the Root is being dragged.
func (r *Root) dragHeld() {
	s := &r.sel
	if !s.ok || !s.held || !s.dragging {
		return
	}
	h := r.heldAt(s.key)
	if h == nil {
		return
	}
	s.head = r.heldEnd(h, s.pointer, s.unit)
	if rg := r.r.heldCaret(h, s.anchor, s.head); rg != h.get() {
		r.setHeld(h, rg)
	}
}

// heldSelection returns the text of the current selection when it is one
// kept outside the Root, and whether it holds any text.
func (r *Root) heldSelection() (string, bool) {
	h := r.heldAt(r.sel.key)
	if h == nil {
		return "", false
	}
	rg := h.get()
	if rg.Empty() {
		return "", false
	}
	m, key := &r.r.selMemo, textKey{seq: r.sel.seq, rg: rg}
	if text, ok := m.Get(key); ok {
		return text, true
	}
	t := selText{revs: m.Read()}
	t.from(&h.leaf)
	text := leafTextOf(&h.leaf, rg.From(), rg.To())
	m.Done(key, text, t.revs, !t.live)
	return text, true
}

// heldIn returns the selection that entry i of frame f keeps outside the
// Root, as of the last frame. When the entry isn't selectable itself, heldIn
// returns that of a node inside it. It returns nil when there is none.
func (r *Root) heldIn(f *Frame, i int) *heldLeaf {
	if h := r.heldAt(f.entries[i].key); h != nil || f.entries[i].selectable {
		return h
	}
	for k := range r.r.helds {
		h := &r.r.helds[k]
		for j := f.find(h.leaf.key); j >= 0; j = f.entries[j].parent {
			if j == i {
				return h
			}
		}
	}
	return nil
}

// selectAllHeld selects all the text of h, a selection that entry i of frame
// f keeps outside the Root. It reports whether there is any text.
func (r *Root) selectAllHeld(f *Frame, i int, h *heldLeaf) bool {
	key := h.leaf.key
	r.collapseHeld(key, true)
	r.flash = selection{}
	r.selSeq++
	r.sel = selection{ok: true, key: key, id: f.nearestID(i), seq: r.selSeq, held: true, active: true}
	r.setHeld(h, Range{Head: Pos{Line: math.MaxInt, Col: math.MaxInt}})
	if h.get().Empty() {
		r.sel = selection{}
		return false
	}
	return true
}

// Selection returns the text selected with the mouse, as laid out in the
// last frame, and whether any is selected.
//
// The text is read from the nodes inside the selected node. A [Text] or
// component is read in full, including what is scrolled out of sight, and
// lines that were wrapped to fit are joined again. A [TextSource] is asked
// for its text. What is drawn around these nodes, such as a [Box]'s border,
// is not part of the text.
//
// Every item of a [List] that the selection covers is read, including items
// the last frame did not build. Those are built now, as the list would build
// them, or read with [ListNode.ItemText].
//
// The text is cached until the next frame, so reading it again costs
// nothing. Text that came from a [TextMap] or [TextSource] is not cached,
// and is asked for again.
//
// The selection may also be the range of an [Editable], or of a viewport
// given [ViewportNode.Caret], made with the mouse or by the program.
// Selection reads the current range, so a range made since the last frame is
// seen at once.
//
// Selection can be called while a frame is laid out, for example by a
// [key.Handler.When] that help lists. It then reports the selection of
// the frame on screen. The text is included only if it was already read
// since that frame was drawn, because the frame it would be read from is
// being replaced.
func (r *Root) Selection() (string, bool) {
	if r.drawSel.on {
		return r.drawSel.text, r.drawSel.ok
	}
	r.checkHeld()
	s := &r.sel
	if s.ok && s.held {
		return r.heldSelection()
	}
	if !s.ok || !s.active || r.r.rngSeq != s.seq || !r.r.rng.show {
		return "", false
	}
	return r.r.selectedText()
}

// shownSelection reports whether the frame on screen has a selection. It
// returns the text only if it was already read, and doesn't read it.
func (r *Root) shownSelection() (string, bool) {
	r.checkHeld()
	s := &r.sel
	if s.ok && s.held {
		h := r.heldAt(s.key)
		if h == nil {
			return "", false
		}
		rg := h.get()
		if rg.Empty() {
			return "", false
		}
		text, _ := r.r.selMemo.Get(textKey{seq: s.seq, rg: rg})
		return text, true
	}
	if !s.ok || !s.active || r.r.rngSeq != s.seq || !r.r.rng.show {
		return "", false
	}
	text, _ := r.r.selMemo.Get(textKey{seq: r.r.rngSeq})
	return text, true
}

// ClearSelection clears the selected text, if any, for example when escape
// is pressed. When the selection is the range of an [Editable] or of a
// viewport's caret, the range is collapsed to its Head.
func (r *Root) ClearSelection() {
	r.checkHeld()
	if r.sel.ok && r.sel.held {
		if h := r.heldAt(r.sel.key); h != nil {
			if rg := h.get(); !rg.Empty() {
				r.setHeld(h, rg.Collapse())
			}
		}
	}
	r.sel = selection{}
}

// SelectAll selects all the text of the node with ID id, for example for
// ctrl+a. If that node isn't selectable, it uses the nearest selectable node
// around it. It includes text scrolled out of sight and every item of a
// [List] in the node.
//
// It reports whether the last frame has such a node with any text. A
// node without text clears the selection. The selection can be copied at
// once with [Root.CopySelection], and no [SelectionMsg] is sent for it.
// A list of many items costs no more, because their text is read only
// when it is wanted.
//
// For an [Editable], SelectAll sets the Editable's range to all of its text.
// id is then the ID of the Editable's node, or of a node around it that
// isn't selectable itself. The same goes for a viewport given
// [ViewportNode.Caret] and the text of its buffer.
func (r *Root) SelectAll(id ID) bool {
	f := r.r.frame
	i := f.index(id)
	if i < 0 || f.entries[i].offscreen {
		// A node that a scroll moved out of sight draws none of its text.
		return false
	}
	r.checkHeld()
	if h := r.heldIn(f, i); h != nil {
		return r.selectAllHeld(f, f.find(h.leaf.key), h)
	}
	for i >= 0 && !f.entries[i].selectable {
		i = f.entries[i].parent
	}
	if i < 0 {
		return false
	}
	e := &f.entries[i]
	r.collapseHeld(nodeKey{}, false)
	r.flash = selection{}
	r.selSeq++
	r.sel = selection{ok: true, key: e.key, id: f.nearestID(i), seq: r.selSeq, active: true}
	// Find the selection in the last frame now, instead of in the next one,
	// so that it can be copied before the next frame is drawn.
	if !r.r.selectAll(&r.sel, e.vis) {
		r.ClearSelection()
		return false
	}
	return true
}

// CopySelection returns a command that copies the text selected with the
// mouse to the clipboard, with the function given to [WithClipboard] and
// with OSC 52. It clears the selection, and sweeps a band across the copied
// text (see [WithCopyFlash]). It returns nil when nothing is selected.
// ctrl+c can therefore copy when there is a selection, and quit when there
// is none:
//
//	case "ctrl+c":
//		if cmd := m.ui.CopySelection(); cmd != nil {
//			return m, cmd
//		}
//		return m, tea.Quit
//
// A [CopyMsg] is sent once the text is copied.
//
// The range of an [Editable], or of a viewport's caret, is copied and left
// as it is. While the band sweeps across it, the band is drawn in place of
// the selection's color. That ends when the band has crossed the range, or
// when the range changes.
func (r *Root) CopySelection() tea.Cmd {
	text, ok := r.Selection()
	if !ok || text == "" {
		return nil
	}
	var flash tea.Cmd
	if r.copyFlash && anim.Animates() {
		r.flash, r.flashAt = r.sel, r.now()
		r.flash.dragging = false
		if r.sel.held {
			if h := r.heldAt(r.sel.key); h != nil {
				r.flashRange = h.get()
			}
		}
		flash = r.after(r.interval, func(time.Time) tea.Msg { return flashMsg{root: r} })
	}
	id, write := r.sel.id, r.clipboard
	if !r.sel.held {
		r.ClearSelection()
	}
	copyText := func() tea.Msg {
		// Write the system clipboard first. For OSC 52, the terminal writes
		// the same clipboard on its own schedule, and a write function that
		// checks what landed would read it midway.
		var err error
		if write != nil {
			err = write(text)
		}
		return tea.Sequence(tea.SetClipboard(text), func() tea.Msg { return CopyMsg{ID: id, Text: text, Err: err} })()
	}
	return tea.Batch(copyText, flash)
}

// flashFrame keeps the copy flash drawing when msg is its tick, until the
// flash is over or motion is turned off.
func (r *Root) flashFrame(msg tea.Msg) tea.Cmd {
	if f, ok := msg.(flashMsg); !ok || f.root != r || !r.flash.ok {
		return nil
	}
	if r.now().Sub(r.flashAt) >= flashFor || !anim.Animates() {
		r.flash = selection{}
		return nil
	}
	return r.after(r.interval, func(time.Time) tea.Msg { return flashMsg{root: r} })
}

// startSelect starts selecting text in the node of entry i, where the left
// button went down at p, and reports whether it did. A double click selects
// a word, and a triple click a line.
func (r *Root) startSelect(f *Frame, i int, p image.Point, mod tea.KeyMod) bool {
	e := &f.entries[i]
	if !p.In(e.vis) {
		return false
	}
	unit := r.selectUnit(e.key, p)
	if h := r.heldAt(e.key); h != nil {
		r.sel = selection{}
		r.startHeld(f, i, h, p, unit, mod)
		return true
	}
	// A selection starting elsewhere collapses the range of any Editable.
	r.collapseHeld(nodeKey{}, false)
	block := mod.Contains(tea.ModAlt)
	if block {
		unit = textsel.UnitCell
	}
	r.selSeq++
	r.sel = selection{
		ok: true, key: e.key, id: f.nearestID(i), seq: r.selSeq, press: p, pointer: p,
		unit: unit, block: block, active: unit != textsel.UnitCell, dragging: true,
	}
	return true
}

// continuesClick reports whether a press at p on the selectable node with
// key k is the next click of a double or triple click.
func (r *Root) continuesClick(k nodeKey, p image.Point) bool {
	m := &r.mouse
	return m.selKey == k && m.clicks.Next(p, r.now(), clickSlop, doubleClick)
}

// selectUnit counts a press at p on the node with key k. Presses that follow
// each other quickly enough make a double or triple click. It returns the
// unit of text that the press selects.
func (r *Root) selectUnit(k nodeKey, p image.Point) textsel.Unit {
	next := r.continuesClick(k, p)
	r.mouse.selKey = k
	return r.mouse.clicks.Press(next, p, r.now())
}

// moveSelect moves the end of the selection being dragged to p, in frame
// f. While p is past the node's edge, it returns the command that scrolls
// the node.
func (r *Root) moveSelect(f *Frame, p image.Point) tea.Cmd {
	s := &r.sel
	if !s.dragging {
		return nil
	}
	if f.find(s.key) < 0 {
		r.ClearSelection()
		return nil
	}
	s.pointer = p
	if p != s.press && !s.moved {
		s.active, s.moved = true, true
		// A press after a drag starts a new count of clicks.
		r.mouse.clicks.Reset()
	}
	r.dragHeld()
	return r.autoScroll(f)
}

// endSelect ends the drag that is selecting text, if any. When the drag
// selected some text, it returns a command that sends a [SelectionMsg].
// After a double click without a drag, the message waits until a third click
// can no longer widen the selection to the line.
func (r *Root) endSelect() tea.Cmd {
	s := &r.sel
	if !s.dragging {
		return nil
	}
	// The button may come up where the last frame did not see the pointer,
	// for example when motion is throttled. Find the end there now.
	r.dragHeld()
	if rr := r.r; !s.held && rr.rngSeq == s.seq {
		rr.sel, rr.selLost = *s, false
		if _, ok := rr.settle(); ok {
			s.anchor, s.head, s.headFirst = rr.sel.anchor, rr.sel.head, rr.sel.headFirst
		}
		if rr.selLost {
			r.ClearSelection()
			return nil
		}
	}
	s.dragging = false
	text, ok := r.Selection()
	if !s.active || !ok {
		r.ClearSelection()
		return nil
	}
	if s.unit != textsel.UnitWord || s.moved {
		msg := SelectionMsg{ID: s.id, Text: text}
		return func() tea.Msg { return msg }
	}
	seq := s.seq
	wait := max(doubleClick-r.now().Sub(r.mouse.clicks.Time()), 0)
	return r.after(wait, func(time.Time) tea.Msg { return selDoneMsg{root: r, seq: seq} })
}

// selectionDone sends the [SelectionMsg] of a double click when msg is its
// tick and no later click widened or ended the selection.
func (r *Root) selectionDone(msg tea.Msg) tea.Cmd {
	d, ok := msg.(selDoneMsg)
	if !ok || d.root != r || d.seq != r.sel.seq || r.sel.dragging {
		return nil
	}
	text, ok := r.Selection()
	if !ok {
		return nil
	}
	out := SelectionMsg{ID: r.sel.id, Text: text}
	return func() tea.Msg { return out }
}

// checkSelect drops the selection when its node is no longer in frame f, or
// is animating out in it.
func (r *Root) checkSelect(f *Frame) {
	if i := f.find(r.sel.key); r.sel.ok && (i < 0 || f.entries[i].leaving) {
		r.sel = selection{}
	}
}

// autoScroll returns the command for the next tick that scrolls the node
// being selected in. It returns nil when the pointer is not past the node's
// edge, when nothing there can scroll, or when a tick is already due.
func (r *Root) autoScroll(f *Frame) tea.Cmd {
	if r.sel.scrolling {
		return nil
	}
	if _, _, chain := r.scrollStep(f); chain == nil {
		return nil
	}
	r.sel.scrolling = true
	return r.after(scrollEvery, func(time.Time) tea.Msg { return selScrollMsg{root: r} })
}

// scrollStep returns the direction, dx and dy, in which to scroll the text
// being selected in. When the pointer is past an edge of the part of the
// text in sight, that direction brings more text into sight at that edge.
//
// The pointer can't go past the edge of the screen. The first and last row
// of the screen therefore count as past the edge of text that reaches them,
// unless the drag started on that row. The columns don't, because a drag often
// goes to the side of the screen only to take whole lines.
//
// chain holds the entries that take the scroll, as they would for the wheel.
// They are those of frame f at the point just inside that edge, from the
// innermost with an [on.Scroll] handler outward. What covers the text there,
// for example a heading that stays at the top, is passed by. chain is nil
// when no entry has such a handler.
func (r *Root) scrollStep(f *Frame) (dx, dy int, chain []int) {
	s := &r.sel
	if !s.dragging || f == nil || !s.held && r.r.rngSeq != s.seq {
		return 0, 0, nil
	}
	// shown is the part of the text in sight, and all is the whole text, as
	// laid out. How much of a TextMap is out of sight is not known, so its
	// text is taken to go on without end. The same goes for a list at the
	// edge of the part in sight that has more items there than it built.
	var shown, all image.Rectangle
	if s.held {
		if l := r.heldAt(s.key); l != nil {
			shown, all = l.leaf.clip, textsel.Endless
			if l.leaf.vp != nil {
				all = l.leaf.rect
			}
		}
	} else {
		shown, all = r.r.outline.Extent()
	}
	if shown.Empty() {
		return 0, 0, nil
	}
	p := s.pointer
	switch screen := r.r.area; p.Y {
	case s.press.Y:
	case screen.Min.Y:
		p.Y--
	case screen.Max.Y - 1:
		p.Y++
	}
	dx = textsel.EdgeStep(p.X, shown.Min.X, shown.Max.X, all.Min.X, all.Max.X)
	dy = textsel.EdgeStep(p.Y, shown.Min.Y, shown.Max.Y, all.Min.Y, all.Max.Y)
	if dx == 0 && dy == 0 {
		return 0, 0, nil
	}
	in := image.Pt(min(max(p.X, shown.Min.X), shown.Max.X-1), min(max(p.Y, shown.Min.Y), shown.Max.Y-1))
	r.mouse.scrollChain = f.underIn(f.find(s.key), in, r.mouse.scrollChain[:0])
	for j, i := range r.mouse.scrollChain {
		if has(f.handlers[i], kindsOf(on.KindScroll)) {
			return dx, dy, r.mouse.scrollChain[j:]
		}
	}
	return 0, 0, nil
}

// scrollSelection scrolls the text under the end of the selection by a step
// when msg is its tick, while the pointer is held past the edge. It runs
// the [on.Scroll] handlers that the wheel would. When the innermost can't
// scroll that way, the next one out takes the step. That happens, for
// example, for a viewport that is at its end but partly scrolled out of the
// page around it.
func (r *Root) scrollSelection(msg tea.Msg) tea.Cmd {
	if t, ok := msg.(selScrollMsg); !ok || t.root != r {
		return nil
	}
	r.sel.scrolling = false
	f := r.r.frame
	dx, dy, chain := r.scrollStep(f)
	if chain == nil {
		return nil
	}
	outer := r.mouse.routing
	r.mouse.routing = f
	defer func() { r.mouse.routing = outer }()
	p := r.sel.pointer
	var cmds []tea.Cmd
	wheel := func(d int, back, fwd tea.MouseButton) {
		if d != 0 {
			b := fwd
			if d < 0 {
				b = back
			}
			msg := tea.MouseWheelMsg{X: p.X, Y: p.Y, Button: b}
			cmds = f.offer(cmds, chain, kindsOf(on.KindScroll), msg, p, false)
		}
	}
	wheel(dy, tea.MouseWheelUp, tea.MouseWheelDown)
	wheel(dx, tea.MouseWheelLeft, tea.MouseWheelRight)
	return tea.Batch(append(cmds, r.autoScroll(f))...)
}
