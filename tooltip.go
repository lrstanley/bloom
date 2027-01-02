// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"cmp"
	"image"
	"reflect"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/internal/anchor"
	"bloomfx.dev/bloom/internal/same"
	"bloomfx.dev/bloom/internal/textfit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const (
	defaultTipDelay = 500 * time.Millisecond
	defaultTipWarm  = 300 * time.Millisecond
	defaultTipWidth = 60
	// tipTint is how far the default chip's background is mixed from the
	// terminal's background toward its foreground.
	tipTint = 0.25
)

// Tooltips configures the tooltips of a [Root]. Give it with [WithTooltips]
// or [Root.SetTooltips]. A field left at its zero value takes its default.
//
// A tooltip is short text about one node. There are two kinds: text given
// with the node's Tooltip method, and the full text of a [TextNode.Truncate]
// node that was cut to fit. The full text is not shown if the node, or one
// it is inside, has NoTooltip.
//
// A tooltip shows when the pointer rests on the node, or when a key press
// moves the focus onto it (see [WithFocus]). It goes away on any key press,
// click, or wheel event. It also goes away when the pointer leaves the node,
// unless the pointer moves onto the tooltip's bubble. A node's TooltipOpen
// pins its tooltip open.
//
// Root draws tooltips over everything in the layout. They take no space in
// the layout and no mouse events. A click on a tooltip reaches what is
// beneath it, and the pointer over a tooltip counts as over what is beneath
// it.
//
// A tooltip given with Tooltip is a bubble beside its node, on the side
// given with [TipSide]. Without one, it goes on whichever side hides the
// least of what is on screen, preferring above, then below, right, and left.
// It is drawn over its node, the cell under the pointer, or the cursor only
// if it fits nowhere else. When the pointer is on a node taller than a row,
// the bubble goes beside the node's cells on the pointer's row, to stay near
// the pointer. It may then cover the node's other rows.
//
// Cut text is unfolded: its full text is drawn over it, in place, on its
// row. It stays while the pointer is over the cut text. The rest of the full
// text covers what is beside the node, for example the next cell of a
// table's row, and moving the pointer there closes the tooltip.
//
// Either kind can be shown in a [TooltipSink] instead, for example in a
// status line, or drawn by the app from [Root.Tooltip].
type Tooltips struct {
	// Style is the style of the chip, which is the box a tooltip's text is
	// drawn in. Without one, the chip has a cell of padding on either side
	// and a background between the terminal's default background and
	// foreground.
	Style lipgloss.Style
	// Delay is how long the pointer must rest on a node, or the focus must
	// stay on it, before its tooltip shows. The default is 500ms. A negative
	// delay shows it at once. A tooltip's [TipDelay] replaces it.
	Delay time.Duration
	// Warm is a period that starts when a tooltip closes because the pointer
	// left it. The next tooltip the pointer moves onto during that period
	// shows at once, without waiting for its delay. The default is 300ms.
	// With a negative value, tooltips always wait for their delay.
	Warm time.Duration
	// MaxWidth is the widest a tooltip beside its node gets before its text
	// wraps, including its padding and border. The default is 60 cells. It
	// is never wider than the screen.
	MaxWidth int
	// Truncated is how the full text of a [TextNode.Truncate] node that was
	// cut is shown. [TipDefault] is [TipUnfold]. The other modes are
	// [TipBubble], [TipSink], [TipHidden], and [TipOff], which does not show
	// it at all.
	//
	// Unless it is TipOff, each node that was cut has a tooltip of its own.
	// That adds a little to the cost of a frame drawn with tooltips on.
	Truncated TipMode
	// Explicit is how the text given with Tooltip is shown. [TipDefault] is
	// [TipBubble]. The other modes are [TipSink] and [TipHidden]. Any other
	// mode is taken as TipBubble.
	Explicit TipMode
}

// TipMode is how one kind of tooltip is shown. [Tooltips] has a mode for
// each kind. The zero value, [TipDefault], is the kind's default.
type TipMode uint8

const (
	// TipDefault is the kind's default: TipUnfold for truncated text, and
	// TipBubble for the text given with Tooltip.
	TipDefault TipMode = iota
	// TipUnfold draws the full text over the text that was cut, in place, as
	// if the rest of it were revealed. It is the default for truncated text.
	//
	// The first glyph of the full text is in the cell of the first glyph of
	// the cut text, with the chip's padding before it. The chip is shifted
	// left only to stay on screen. Text wider than the screen is shown as a
	// bubble instead. When the pointer opened the tooltip, it stays open
	// only while the pointer is over the cut text.
	TipUnfold
	// TipBubble draws a tooltip in a chip beside its node. It is the default
	// for the text given with Tooltip.
	TipBubble
	// TipSink shows tooltips in a [TooltipSink] that the layout places, for
	// example in a status line. While a sink has a cell on screen, none of
	// the kind are drawn beside their nodes. While no sink has one, they are
	// shown in the kind's default way.
	TipSink
	// TipHidden draws no tooltips of the kind, but opens and closes them as
	// it otherwise would. Use it in an app that draws the tooltip of the
	// pointer or the focus itself, from [Root.Tooltip].
	TipHidden
	// TipOff shows no tooltips of the kind. Unlike with TipHidden, none of
	// the kind ever opens.
	TipOff
)

var tipModeNames = [...]string{"default", "unfold", "bubble", "sink", "hidden", "off"}

// String returns the mode's name, such as "bubble".
func (m TipMode) String() string {
	if int(m) < len(tipModeNames) {
		return tipModeNames[m]
	}
	return "tip(" + strconv.Itoa(int(m)) + ")"
}

// WithTooltips turns tooltips on, configured with t. Without it, they are
// off: a node's Tooltip does nothing, and drawing a frame costs nothing
// more. [Root.EnableTooltips] turns them on or off later.
func WithTooltips(t Tooltips) Option {
	return func(c *config) { c.tips, c.tipsOn = t, true }
}

// SetTooltips replaces the configuration of tooltips, for example for a new
// theme. It does not turn them on or off.
func (r *Root) SetTooltips(t Tooltips) {
	r.tip.configure(t)
	r.r.autoTips = r.tip.on && r.tip.cfg.Truncated != TipOff
}

// EnableTooltips turns tooltips on or off, for example for a user's setting.
// Turning them off closes the one showing.
func (r *Root) EnableTooltips(on bool) {
	r.tip.on, r.r.tipsOn, r.r.top, r.r.sinkText = on, on, nil, nil
	r.r.autoTips = on && r.tip.cfg.Truncated != TipOff
	if on {
		r.r.top, r.r.sinkText = r.paintTips, r.sinkText
		return
	}
	s := &r.tip
	s.disarm()
	s.close(time.Time{}, false)
	s.blockedOK, s.warmUntil = false, time.Time{}
	clear(s.pins)
	s.pins = s.pins[:0]
}

// Tooltip returns the text of the tooltip that is showing for the pointer or
// the focus, however it is shown. It reports false while there is none. It
// does not report tooltips that are pinned open.
//
// Use it in an app that shows the tooltip itself, for example in a status
// line of its own. To have the root draw nothing for the tooltip, set the
// [Tooltips] mode of its kind to [TipHidden], which still opens and closes
// it as usual. An app that only needs to place the tooltip can use
// [TooltipSink], a node that shows it in the same frame it opens in.
//
// The text is of the tooltip that the root last drew, or has opened since,
// so read it in View, before the frame is drawn.
func (r *Root) Tooltip() (string, bool) {
	s := &r.tip
	f := r.r.frame
	if !s.on || !s.shown || f == nil {
		return "", false
	}
	if t := tipIn(f.tips, f.find(s.shownKey)); t != nil && !t.pinOnly {
		return t.text(), true
	}
	return "", false
}

// tooltip is the tooltip a node was given with Tooltip.
type tooltip struct {
	text    string
	side    Direction // where it goes, or 0 to place it automatically
	style   lipgloss.Style
	styled  bool
	delay   time.Duration
	delayed bool
}

// TipOption configures the tooltip given with a node's Tooltip method.
type TipOption func(*tooltip)

// TipSide puts the tooltip on the given side of its node, even when it
// covers what is there. Above or below the node, it goes on the next row. To
// the left or right, it leaves a blank cell between. It is shifted along the
// side to stay on screen.
//
// It goes on the opposite side when it does not fit on side, or would cover
// the cell under the pointer or the cursor there. When it fits on neither,
// it goes where it would without TipSide, which is on whichever side hides
// the least of what is on screen.
func TipSide(side Direction) TipOption { return func(t *tooltip) { t.side = side } }

// TipStyle draws the tooltip with style, in place of the [Tooltips] Style.
func TipStyle(style lipgloss.Style) TipOption {
	return func(t *tooltip) { t.style, t.styled = style, true }
}

// TipDelay sets how long the pointer must rest on the tooltip's node, or the
// focus must stay on it, before the tooltip shows. It replaces the
// [Tooltips] Delay. A delay of zero or less shows the tooltip at once.
func TipDelay(d time.Duration) TipOption {
	return func(t *tooltip) { t.delay, t.delayed = max(d, 0), true }
}

// newTooltip returns a tooltip showing text, configured by opts, or nil when
// text is empty.
func newTooltip(text string, opts []TipOption) *tooltip {
	if text == "" {
		return nil
	}
	t := &tooltip{text: text}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// equal reports whether t and u show the same way.
func (t *tooltip) equal(u *tooltip) bool {
	return t == u || (t.text == u.text && t.side == u.side && t.styled == u.styled &&
		t.delay == u.delay && t.delayed == u.delayed && (!t.styled || same.Style(&t.style, &u.style)))
}

// tipAt is the tooltip of the node of one of a frame's entries. It is the
// tooltip the node was given. For a truncated text node that was cut and
// given none, it is the node's full text.
type tipAt struct {
	entry int
	tip   *tooltip // nil for cut text, which shows full instead
	// pinned is set for a node with TooltipOpen. pinOnly is set for cut text
	// with NoTooltip, on itself or on a node around it. Its full text shows
	// only while it is pinned, and the pointer and the focus pass over it.
	pinned, pinOnly bool
	// For cut text, full is the line it was cut from, and box is its box in
	// the frame being drawn. box is only valid while that frame is drawn.
	full string
	box  int
}

// tipIn returns the tooltip of entry i in tips, or nil if it has none. tips
// must be in the order of their entries.
func tipIn(tips []tipAt, i int) *tipAt {
	if i < 0 {
		return nil
	}
	if j, ok := slices.BinarySearchFunc(tips, i, func(t tipAt, i int) int { return cmp.Compare(t.entry, i) }); ok {
		return &tips[j]
	}
	return nil
}

func sameTips(a, b []tipAt) bool {
	return slices.EqualFunc(a, b, func(x, y tipAt) bool {
		return x.entry == y.entry && x.full == y.full && x.pinned == y.pinned && x.pinOnly == y.pinOnly &&
			(x.tip == nil) == (y.tip == nil) && (x.tip == nil || x.tip.equal(y.tip))
	})
}

// text returns the text the tooltip shows.
func (t *tipAt) text() string {
	if t.tip != nil {
		return t.tip.text
	}
	return t.full
}

// side returns the side of its node that the tooltip asks to go on, or 0 if
// it asks for none.
func (t *tipAt) side() Direction {
	if t.tip != nil {
		return t.tip.side
	}
	return 0
}

// tipTarget returns the entry in chain whose tooltip the pointer shows, or
// -1. chain is ordered innermost first, and the innermost entry with a
// tooltip is used. A node without a tooltip of its own therefore shows that
// of the nearest node it is inside that has one.
func (f *Frame) tipTarget(chain []int) int {
	for _, i := range chain {
		if t := tipIn(f.tips, i); t != nil && !t.pinOnly {
			return i
		}
	}
	return -1
}

// tipSource is what caused a tooltip to show.
type tipSource uint8

const (
	tipPointer tipSource = iota + 1 // the pointer resting on the node
	tipFocus                        // a key press moving the focus onto it
)

// tipMsg is the tick that ends the wait before a tooltip shows. seq is the
// count of the wait it was sent for.
type tipMsg struct {
	root *Root
	seq  int
}

// tipState is what a Root keeps about tooltips: the one waiting to show, the
// one showing, and the configuration.
type tipState struct {
	on     bool
	cfg    Tooltips // with the defaults filled in
	styled bool     // cfg.Style was given
	seq    int      // counts waits started, to match a tick to its wait

	// The tooltip waiting to show, while armed. src is what started the
	// wait. For the pointer, key is the node it rests on. For the focus, key
	// is the node the focus went to, and is known only once keyOK is set.
	// prev is the node that was focused when the key was pressed. The wait
	// ends if the focus is still there.
	armed bool
	src   tipSource
	key   nodeKey
	keyOK bool
	prev  ID

	// The tooltip showing, while shown is set. shownSrc is what showed it,
	// and shownKey is its node. vis is where that node was on screen, and
	// the tooltip closes if the node does not stay there. For the focus, it
	// also closes when the node with ID shownKey.id is no longer focused.
	//
	// For the pointer, the bubble is placed beside the node's cells on row,
	// where the pointer was. chip is where the tooltip was last drawn, and
	// unfolded is set if it was unfolded over its node.
	shown    bool
	shownSrc tipSource
	shownKey nodeKey
	vis      image.Rectangle
	row      int
	chip     image.Rectangle
	unfolded bool

	// Where the bubble showing was placed. It stays there, rather than move
	// as what is under it changes.
	place  placement
	busy   []image.Rectangle // scratch for placing tooltips; see busyAreas
	busyOK bool
	avoid  []image.Rectangle

	// sunkActive is set while the sinks of the frame being drawn show the
	// tooltip of the pointer or the focus.
	sunkActive bool

	// pins are the tooltips pinned open in the last frame drawn. taken is
	// where pinned tooltips were placed in the frame being drawn, which the
	// bubbles placed after them avoid.
	pins   []pin
	taken  []image.Rectangle
	others []image.Rectangle // scratch

	// The node that was under the pointer when a key, click, or wheel event
	// last closed tooltips. Its tooltip does not show until the pointer has
	// left it.
	blocked   nodeKey
	blockedOK bool
	// The next tooltip the pointer moves onto before this time shows at
	// once.
	warmUntil time.Time

	// The focused node in the last frame drawn, from before a key press
	// moves the focus.
	lastFocus ID

	memo tipChips
}

// pin is a tooltip pinned open, found in the frame by the key of its node.
// It keeps the tooltip's chip, and its place while what it is placed against
// stays the same.
type pin struct {
	key      nodeKey
	seen     bool // in the frame being drawn
	unfolded bool
	keep     bool // its bubble keeps the place it has
	place    placement
	memo     tipChips
}

// placement is where a bubble was placed, and what the place depended on.
// The bubble was of the given size, beside anchor, on a screen of size
// screen, and asked to go on side. at is where it went. ok is false when no
// bubble was placed.
type placement struct {
	ok     bool
	anchor image.Rectangle
	size   image.Point
	screen image.Point
	side   Direction
	at     image.Rectangle
}

// keeps reports whether the bubble that p placed can stay where it is. The
// size, target, screen, and side must be the same as when it was placed, and
// it must cover none of avoid. It reports false if p placed no bubble.
func (p *placement) keeps(target, screen image.Rectangle, size image.Point, side Direction, avoid []image.Rectangle) bool {
	return p.ok && p.anchor == target && p.size == size && p.screen == screen.Size() && p.side == side &&
		!slices.ContainsFunc(avoid, p.at.Overlaps)
}

// tipChips caches the chips last drawn for a tooltip, unfolded and as a
// bubble. They are kept apart because cut text too wide to unfold is tried
// unfolded, and then shown as a bubble, in every frame. Neither is then
// drawn again.
type tipChips struct{ fold, bubble chipMemo }

// chipMemo caches the chip last drawn, because rendering with Lip Gloss is
// slow. limit is the width it was wrapped to, or 0 if it was not wrapped.
type chipMemo struct {
	ok    bool
	text  string
	style lipgloss.Style
	limit int
	out   *canvas.Canvas
}

func (s *tipState) configure(t Tooltips) {
	switch {
	case t.Delay == 0:
		t.Delay = defaultTipDelay
	case t.Delay < 0:
		t.Delay = 0
	}
	if t.Warm == 0 {
		t.Warm = defaultTipWarm
	}
	if t.MaxWidth <= 0 {
		t.MaxWidth = defaultTipWidth
	}
	t.Truncated = cmp.Or(t.Truncated, TipUnfold)
	if t.Explicit != TipSink && t.Explicit != TipHidden {
		t.Explicit = TipBubble
	}
	s.cfg, s.styled = t, !reflect.ValueOf(t.Style).IsZero()
}

// modeOf returns how tooltip t is shown, which is the mode of its kind.
func (s *tipState) modeOf(t *tipAt) TipMode {
	if t.tip != nil {
		return s.cfg.Explicit
	}
	return s.cfg.Truncated
}

// floats reports whether tooltip t is drawn over the frame, beside its node
// or unfolded, rather than hidden or shown in a sink. sinkOn is whether a
// sink is on screen.
func (s *tipState) floats(t *tipAt, sinkOn bool) bool {
	m := s.modeOf(t)
	return m != TipHidden && (m != TipSink || !sinkOn)
}

// disarm stops the tooltip waiting to show, if any.
func (s *tipState) disarm() { s.armed, s.keyOK = false, false }

// close closes the tooltip showing, if any. With warm set, because the
// pointer left the tooltip, it also starts the warm window.
func (s *tipState) close(now time.Time, warm bool) {
	if s.shown && warm && s.shownSrc == tipPointer && s.cfg.Warm > 0 {
		s.warmUntil = now.Add(s.cfg.Warm)
	}
	s.shown, s.chip, s.unfolded, s.place = false, image.Rectangle{}, false, placement{}
}

// delayOf returns how long t waits before it shows.
func (s *tipState) delayOf(t *tipAt) time.Duration {
	if t.tip != nil && t.tip.delayed {
		return t.tip.delay
	}
	return s.cfg.Delay
}

// tipUpdate updates tooltips for the messages that [Root.Update] gets, other
// than mouse messages. A key press closes the tooltip showing, and may show
// the one of the node it focuses. The terminal losing focus closes the
// tooltip showing. The tick of a waiting tooltip may show it.
func (r *Root) tipUpdate(msg tea.Msg) tea.Cmd {
	s := &r.tip
	if !s.on {
		return nil
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		r.dismissTip(r.r.frame, r.pointerChain(r.r.frame))
		return r.armFocus()
	case tea.BlurMsg:
		s.disarm()
		s.close(r.now(), false)
	case tipMsg:
		if msg.root == r && s.armed && msg.seq == s.seq {
			return r.fireTip()
		}
	}
	return nil
}

// pointerChain returns the entries of f under the pointer, innermost first,
// or nil when the pointer's position is not known.
func (r *Root) pointerChain(f *Frame) []int {
	if f == nil || !r.mouse.atOK {
		return nil
	}
	chain, _ := f.under(r.mouse.at, r.mouse.chain[:0])
	r.mouse.chain = chain
	return chain
}

// tipMouse updates tooltips for mouse event msg at p in frame f. chain holds
// the entries under the pointer. Motion with no button down arms the tooltip
// of the node it moves onto, or keeps the one showing. Any click or wheel
// event closes the one showing.
//
// The tooltip of the pointer stays open while the pointer is over its node
// or its bubble. Unfolded text is not a bubble. It covers cells past the cut
// text, for example the next cell of a table row, and moving onto those
// cells closes it, as leaving its node does.
func (r *Root) tipMouse(f *Frame, msg tea.MouseMsg, p image.Point, chain []int) tea.Cmd {
	s := &r.tip
	if !s.on {
		return nil
	}
	switch msg.(type) {
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		r.dismissTip(f, chain)
		return nil
	case tea.MouseMotionMsg:
	default:
		return nil
	}
	if msg.Mouse().Button != tea.MouseNone || !r.canPoint() {
		if s.armed && s.src == tipPointer {
			s.disarm()
		}
		return nil
	}
	i := f.tipTarget(chain)
	var k nodeKey
	if i >= 0 {
		k = f.entries[i].key
	}
	if s.blockedOK && (i < 0 || k != s.blocked) {
		s.blockedOK = false
	}
	if s.shown && s.shownSrc == tipPointer {
		if (i >= 0 && k == s.shownKey) || (!s.unfolded && p.In(s.chip)) {
			return nil
		}
		s.close(r.now(), true)
	}
	switch {
	case i < 0, s.blockedOK:
		if s.armed && s.src == tipPointer {
			s.disarm()
		}
		return nil
	case s.armed && s.src == tipPointer && s.key == k:
		// Motion inside the node does not start the wait again.
		return nil
	case s.shown && s.shownKey == k:
		// The node's tooltip already shows, for the focus. If the pointer
		// was waiting on another node, it has left that node.
		if s.armed && s.src == tipPointer {
			s.disarm()
		}
		return nil
	}
	return r.armPointer(f, i)
}

// canPoint reports whether the pointer can arm a tooltip. Its position must
// be known, in a focused terminal, with no button down, and nothing being
// dragged or selected.
func (r *Root) canPoint() bool {
	m := &r.mouse
	return !r.blurred && m.atOK && m.press.button == tea.MouseNone && m.drag == nil && !r.sel.dragging
}

// armPointer arms the tooltip of entry i of f, which the pointer moved onto.
// It returns the command for the tick that ends the wait. A tooltip without
// a delay, or armed inside the warm window, shows at once.
func (r *Root) armPointer(f *Frame, i int) tea.Cmd {
	s := &r.tip
	t := tipIn(f.tips, i)
	d := s.delayOf(t)
	if d <= 0 || r.now().Before(s.warmUntil) {
		r.showTip(f, i, tipPointer)
		return nil
	}
	s.seq++
	s.armed, s.src, s.key, s.keyOK = true, tipPointer, f.entries[i].key, true
	return r.tipTick(d)
}

// armFocus arms the tooltip of the node that a key press focuses, if the
// root has a focus. It returns the command for a tick that finds out which
// node that is, once the model has moved the focus.
func (r *Root) armFocus() tea.Cmd {
	if r.r.focus == nil {
		return nil
	}
	s := &r.tip
	s.seq++
	s.armed, s.src, s.keyOK = true, tipFocus, false
	s.prev = s.lastFocus
	return r.tipTick(0)
}

// tipTick returns the command that waits for d, and then sends the tick of
// the tooltip armed last.
func (r *Root) tipTick(d time.Duration) tea.Cmd {
	seq := r.tip.seq
	return r.after(d, func(time.Time) tea.Msg { return tipMsg{root: r, seq: seq} })
}

// fireTip handles the tick of the armed tooltip, which it checks against the
// frame on screen.
//
// For the pointer, the tooltip shows if the pointer is still on the node it
// rested on. The motion that left the node may not have been reported.
//
// For the focus, the first tick finds the node the key press focused. A
// second tick, after that node's delay, shows its tooltip if the focus is
// still on it. Without a delay, the first tick shows it.
func (r *Root) fireTip() tea.Cmd {
	s := &r.tip
	f := r.r.frame
	if f == nil {
		s.disarm()
		return nil
	}
	if s.src == tipPointer {
		i := f.tipTarget(r.pointerChain(f))
		if !r.canPoint() || i < 0 || f.entries[i].key != s.key {
			s.disarm()
			return nil
		}
		r.showTip(f, i, tipPointer)
		return nil
	}

	i := r.focusedTip(f)
	if i < 0 || (s.keyOK && f.entries[i].key != s.key) {
		s.disarm()
		return nil
	}
	if s.keyOK {
		r.showTip(f, i, tipFocus)
		return nil
	}
	// The focus did not move, for example because the key typed into a
	// field. Its tooltip does not come back.
	if id := f.entries[i].id; id == s.prev {
		s.disarm()
		return nil
	}
	if d := s.delayOf(tipIn(f.tips, i)); d > 0 {
		s.seq++
		s.key, s.keyOK = f.entries[i].key, true
		return r.tipTick(d)
	}
	r.showTip(f, i, tipFocus)
	return nil
}

// focusedTip returns the entry of the focused node in f, or -1 if it has no
// tooltip or is not on screen.
func (r *Root) focusedTip(f *Frame) int {
	id := r.r.focus.Current()
	if id.IsZero() {
		return -1
	}
	if i := f.index(id); i >= 0 && !f.entries[i].vis.Empty() {
		if t := tipIn(f.tips, i); t != nil && !t.pinOnly {
			return i
		}
	}
	return -1
}

// showTip shows the tooltip of entry i of f, in place of any other. src is
// what caused it to show.
func (r *Root) showTip(f *Frame, i int, src tipSource) {
	s := &r.tip
	e := &f.entries[i]
	s.disarm()
	s.shown, s.shownSrc, s.shownKey, s.vis = true, src, e.key, e.vis
	s.row, s.chip, s.unfolded, s.place = r.mouse.at.Y, image.Rectangle{}, false, placement{}
}

// dismissTip closes the tooltip showing and stops the one waiting, for a
// key, click, or wheel event. chain holds the entries of f under the
// pointer. The tooltip of the node under the pointer does not show again
// until the pointer has left that node.
func (r *Root) dismissTip(f *Frame, chain []int) {
	s := &r.tip
	s.disarm()
	s.close(r.now(), false)
	s.blockedOK, s.warmUntil = false, time.Time{}
	if f != nil {
		if i := f.tipTarget(chain); i >= 0 {
			s.blocked, s.blockedOK = f.entries[i].key, true
		}
	}
}

// noteFocus records the focus of the frame being drawn, so that a key press
// can tell whether it moved the focus.
func (r *Root) noteFocus() {
	if r.tip.on && r.r.focus != nil {
		r.tip.lastFocus = r.r.focus.Current()
	}
}

// paintTips draws the tooltips over the frame just painted, which is w×h, as
// the renderer's top layer. It draws the pinned tooltips first, and then the
// one of the pointer or the focus, if any, over them.
//
// It closes the tooltip of the pointer or the focus if its node has left the
// frame, moved, lost its tooltip, or been covered by a modal layer. For the
// focus, it also closes it if the focus has left the node.
func (r *Root) paintTips(w, h int) {
	s, rr := &r.tip, r.r
	s.busyOK = false
	i, t := r.activeTip()
	if s.shown && (t == nil || rr.entries[i].vis != s.vis) {
		s.close(r.now(), false)
		t = nil
		if s.sunkActive {
			// The sinks were given its text before it was found to be gone.
			rr.refillSinks()
		}
	}
	screen := image.Rect(0, 0, w, h)
	if screen.Empty() {
		return
	}
	sinkOn := slices.ContainsFunc(rr.sinks, func(s sinkAt) bool { return !s.vis.Empty() })
	s.taken = s.taken[:0]
	r.paintPins(screen, sinkOn)
	if t != nil {
		r.paintActive(t, screen, sinkOn)
	}
}

// activeTip returns the tooltip of the pointer or the focus that is showing,
// and its entry in the frame being drawn. It returns -1 and nil when none
// shows.
//
// One whose node is gone, has no tooltip, or is covered by a modal layer
// does not count as showing. Neither does one of the focus whose node is no
// longer focused. [Root.paintTips] also closes one whose node moved.
func (r *Root) activeTip() (int, *tipAt) {
	s, rr := &r.tip, r.r
	if !s.shown {
		return -1, nil
	}
	i := findKey(rr.entries, s.shownKey)
	t := tipIn(rr.tips, i)
	if t == nil || t.pinOnly || covered(rr.entries, i, true) || (s.shownSrc == tipFocus && !rr.focus.Is(s.shownKey.id)) {
		return -1, nil
	}
	return i, t
}

// paintActive draws t, the tooltip of the pointer or the focus, on screen.
// It draws nothing when t is shown some other way: pinned open, in a sink,
// or by the app. sinkOn is whether a sink is on screen. A tooltip shown some
// other way has no cells of its own to keep it open when the pointer moves
// onto them.
func (r *Root) paintActive(t *tipAt, screen image.Rectangle, sinkOn bool) {
	s, rr := &r.tip, r.r
	s.chip, s.unfolded = image.Rectangle{}, false
	if t.pinned || !s.floats(t, sinkOn) {
		return
	}
	src, rect, ok := r.unfold(t, screen, &s.memo.fold)
	s.unfolded = ok
	if !ok {
		src = r.chip(&s.memo.bubble, t, min(s.cfg.MaxWidth, screen.Dx()))
		size := image.Pt(src.Width(), src.Height())
		if size.X <= 0 || size.Y <= 0 {
			return
		}
		rect = r.placeBubble(t, screen, size)
	}
	s.chip = rect.Intersect(screen)
	rr.topOps = append(rr.topOps, op{kind: opBlit, src: src, rect: rect, clip: screen})
}

// unfold returns the full text of cut text t drawn as a chip, and where the
// chip goes on screen, over the cut text. The first glyph of the full text
// goes in the cell of the first glyph drawn of the cut text, with the chip's
// padding before it. The chip is shifted left to stay on screen. It is
// cached in m.
//
// It reports false for a tooltip shown as a bubble instead. That is one
// given with Tooltip, one of text wider than screen, or any with [Tooltips]
// Truncated set to TipBubble.
func (r *Root) unfold(t *tipAt, screen image.Rectangle, m *chipMemo) (*canvas.Canvas, image.Rectangle, bool) {
	if t.tip != nil || r.tip.cfg.Truncated == TipBubble {
		return nil, image.Rectangle{}, false
	}
	// Measure the text first, so that a line too wide to unfold is not
	// drawn.
	if w, _ := r.r.cache.Size(t.text()); w > screen.Dx() {
		return nil, image.Rectangle{}, false
	}
	st := r.tipStyle(nil)
	src := r.chip(m, t, 0)
	if src.Width()-st.GetHorizontalFrameSize() > screen.Dx() || src.Width() <= 0 {
		return nil, image.Rectangle{}, false
	}
	lead := st.GetMarginLeft() + st.GetBorderLeftSize() + st.GetPaddingLeft()
	top := st.GetMarginTop() + st.GetBorderTopSize() + st.GetPaddingTop()
	// Shift left just enough to stay on screen, but never so far that the
	// text itself starts off screen. Only the chip's padding may.
	glyph := r.r.firstGlyph(t)
	x := max(min(glyph.X-lead, screen.Max.X-src.Width()), screen.Min.X-lead)
	at := image.Pt(x, glyph.Y-top)
	return src, image.Rectangle{Min: at, Max: at.Add(image.Pt(src.Width(), src.Height()))}, true
}

// anchorOf returns the cells that the bubble of the tooltip showing goes
// beside. They are the cells of its node on screen. For the pointer, they
// are only those on the row the pointer was on, so that the bubble is near
// the pointer on a large node.
func (s *tipState) anchorOf() image.Rectangle {
	target := s.vis
	if s.shownSrc == tipPointer && s.row >= target.Min.Y && s.row < target.Max.Y {
		target.Min.Y, target.Max.Y = s.row, s.row+1
	}
	return target
}

// placeBubble returns where the bubble of t, the tooltip showing, goes on
// screen. size is the size of its chip.
//
// It goes against the side it asks for, as [placeSide] puts it. If it asks
// for none, or fits on neither that side nor the opposite one, it goes where
// it hides the least of the frame, as [Root.fitTip] finds. Either way, it
// avoids the cell under the pointer, the cursor, and the tooltips pinned
// open.
//
// It then stays there, so that it does not move as what is beneath it
// changes. It is placed again only when what it goes beside, its size, its
// side, or the screen's size changes, or when a tooltip pinned open is over
// it.
func (r *Root) placeBubble(t *tipAt, screen image.Rectangle, size image.Point) image.Rectangle {
	s := &r.tip
	target, side := s.anchorOf(), t.side()
	if s.place.keeps(target, screen, size, side, s.taken) {
		return s.place.at
	}
	s.avoid = append(r.pointerCells(s.avoid[:0]), s.taken...)
	var rect image.Rectangle
	ok := false
	if side != 0 {
		rect, ok = placeSide(target, screen, size, side, s.avoid)
	}
	if !ok {
		rect = r.fitTip(target, screen, size)
	}
	s.place = placement{ok: true, anchor: target, size: size, screen: screen.Size(), side: side, at: rect}
	return rect
}

// pointerCells appends to cells the ones that no tooltip may cover when it
// is placed: the cell under the pointer, and the cursor's.
func (r *Root) pointerCells(cells []image.Rectangle) []image.Rectangle {
	if r.mouse.atOK {
		cells = append(cells, image.Rectangle{Min: r.mouse.at, Max: r.mouse.at.Add(image.Pt(1, 1))})
	}
	if c := r.r.cursor; c != nil {
		cells = append(cells, image.Rect(c.X, c.Y, c.X+1, c.Y+1))
	}
	return cells
}

// fitTip returns where the bubble of the tooltip showing, of the given size,
// goes beside target on screen, as [Root.fit] finds. It covers one of the
// areas to avoid only if it fits nowhere else. Ties go to the place nearest
// the pointer for a tooltip of the pointer, and nearest the middle of target
// otherwise.
func (r *Root) fitTip(target, screen image.Rectangle, size image.Point) image.Rectangle {
	s := &r.tip
	near := middle(target)
	if r.mouse.atOK && s.shownSrc == tipPointer {
		near = r.mouse.at
	}
	s.busyOK = false
	rect, _ := r.fit(target, screen, size, near, s.avoid)
	return rect
}

// middle returns the cell in the middle of rect. When there is more than
// one, it returns the upper left one.
func middle(rect image.Rectangle) image.Point {
	return image.Pt(rect.Min.X+(rect.Dx()-1)/2, rect.Min.Y+(rect.Dy()-1)/2)
}

// fit returns where a bubble of the given size goes beside target on screen,
// as [anchor.Scene.Fit] finds. That is where it hides the least of the frame
// drawn beneath it. Nodes that take clicks, focus, or the pointer count
// double. Ties go to the place nearest near.
//
// It never covers an area of avoid unless it would do so wherever it goes.
// fit then reports false.
func (r *Root) fit(target, screen image.Rectangle, size, near image.Point, avoid []image.Rectangle) (image.Rectangle, bool) {
	cells := r.r.contentCanvas()
	scene := anchor.Scene{
		Screen: screen, Busy: r.busyAreas(), Avoid: avoid,
		Cell: func(p image.Point) anchor.Cell { return cellKind(cells.CellAt(p.X, p.Y)) },
	}
	return scene.Fit(target, size, near)
}

// busyAreas returns where the nodes that take clicks, focus, or the pointer
// are in the frame being drawn. The result is kept while busyOK is set.
func (r *Root) busyAreas() []image.Rectangle {
	s, rr := &r.tip, r.r
	if s.busyOK {
		return s.busy
	}
	s.busy = s.busy[:0]
	for j := range rr.entries {
		if e := &rr.entries[j]; e.focusable || e.hoverable || len(rr.handlers[j]) > 0 {
			s.busy = append(s.busy, e.vis)
		}
	}
	s.busyOK = true
	return s.busy
}

// placeAmong returns where the bubble of tooltip t, of the given size, goes
// beside target on screen when it is shown with other tooltips. It must
// cover none of avoid, the cell under the pointer, or the cursor. It goes on
// the side it asks for, as [placeSide] puts it, or else where it hides the
// least of the frame, as [Root.fit] finds. If it fits nowhere, placeAmong
// reports false.
//
// p records where the bubble goes, so that it does not move. It stays there
// while target, size, its side, and the screen stay the same and it covers
// none of avoid, even once the pointer or the cursor is over it.
//
// Reading what is on screen means drawing the frame again when a tooltip was
// drawn over it. placeAmong therefore first checks whether the bubble fits
// anywhere, so one that fits nowhere costs little.
func (r *Root) placeAmong(p *placement, t *tipAt, target, screen image.Rectangle, size image.Point, avoid []image.Rectangle) (image.Rectangle, bool) {
	side := t.side()
	if p.keeps(target, screen, size, side, avoid) {
		return p.at, true
	}
	s := &r.tip
	s.others = r.pointerCells(append(s.others[:0], avoid...))
	var rect image.Rectangle
	ok := false
	if side != 0 {
		rect, ok = placeSide(target, screen, size, side, s.others)
	}
	if !ok {
		blank := anchor.Scene{Screen: screen, Avoid: s.others}
		if _, ok = blank.Fit(target, size, middle(target)); ok {
			rect, ok = r.fit(target, screen, size, middle(target), s.others)
		}
	}
	*p = placement{ok: ok, anchor: target, size: size, screen: screen.Size(), side: side, at: rect}
	return rect, ok
}

// paintPins draws the tooltips pinned open in the frame being drawn on
// screen. It leaves out those under a modal layer, and those of a kind shown
// in a sink or by the app. sinkOn is whether a sink is on screen.
//
// Cut text is unfolded over itself, wherever it is. Bubbles are placed in
// the order of the tree. Each goes where it covers none of the unfolded
// text, the other bubbles, or the nodes of the other pinned tooltips. One
// that fits nowhere is left out of the frame. Bubbles that can stay where
// they were are placed before any other, so that none moves to make room for
// another.
func (r *Root) paintPins(screen image.Rectangle, sinkOn bool) {
	s, rr := &r.tip, r.r
	for k := range s.pins {
		s.pins[k].seen = false
	}
	// Draw the unfolded text first. Collect the nodes of all the pinned
	// tooltips too, because the bubbles then avoid them.
	s.avoid = s.avoid[:0]
	bubbles := false
	for j := range rr.tips {
		t := &rr.tips[j]
		if !r.pinShown(t, sinkOn) {
			continue
		}
		p := s.pinOf(rr.entries[t.entry].key)
		s.avoid = append(s.avoid, rr.entries[t.entry].vis)
		var src *canvas.Canvas
		var rect image.Rectangle
		src, rect, p.unfolded = r.unfold(t, screen, &p.memo.fold)
		if p.unfolded {
			rr.topOps = append(rr.topOps, op{kind: opBlit, src: src, rect: rect, clip: screen})
			s.taken = append(s.taken, rect.Intersect(screen))
		} else {
			bubbles = true
		}
	}
	if bubbles {
		s.avoid = append(s.avoid, s.taken...)
		for j := range rr.tips {
			if t := &rr.tips[j]; r.pinShown(t, sinkOn) {
				p := s.pinOf(rr.entries[t.entry].key)
				src := r.chip(&p.memo.bubble, t, min(s.cfg.MaxWidth, screen.Dx()))
				p.keep = !p.unfolded && p.place.keeps(rr.entries[t.entry].vis, screen, image.Pt(src.Width(), src.Height()), t.side(), s.avoid)
			}
		}
		// Place the bubbles that keep their place first, then the others.
		for _, kept := range [...]bool{true, false} {
			for j := range rr.tips {
				t := &rr.tips[j]
				if !r.pinShown(t, sinkOn) {
					continue
				}
				p := s.pinOf(rr.entries[t.entry].key)
				if p.unfolded || p.keep != kept {
					continue
				}
				src := r.chip(&p.memo.bubble, t, min(s.cfg.MaxWidth, screen.Dx()))
				size := image.Pt(src.Width(), src.Height())
				if size.X <= 0 || size.Y <= 0 {
					continue
				}
				rect, ok := r.placeAmong(&p.place, t, rr.entries[t.entry].vis, screen, size, s.avoid)
				if !ok {
					continue
				}
				rr.topOps = append(rr.topOps, op{kind: opBlit, src: src, rect: rect, clip: screen})
				s.taken = append(s.taken, rect)
				s.avoid = append(s.avoid, rect)
			}
		}
	}
	s.pins = slices.DeleteFunc(s.pins, func(p pin) bool { return !p.seen })
}

// pinShown reports whether tooltip t of the frame being drawn is pinned open
// and drawn over the frame by [Root.paintPins]. It is not when an effect
// moved its node off screen.
func (r *Root) pinShown(t *tipAt, sinkOn bool) bool {
	return t.pinned && r.tip.floats(t, sinkOn) && !r.r.entries[t.entry].vis.Empty() && !covered(r.r.entries, t.entry, true)
}

// pinOf returns what is kept about the pinned tooltip of the node with key
// k, adding it if it is new. It also marks it as seen in the frame being
// drawn.
func (s *tipState) pinOf(k nodeKey) *pin {
	for i := range s.pins {
		if s.pins[i].key == k {
			s.pins[i].seen = true
			return &s.pins[i]
		}
	}
	s.pins = append(s.pins, pin{key: k, seen: true})
	return &s.pins[len(s.pins)-1]
}

// sinkText returns the text that the tooltip sinks of the frame being drawn
// show, or "" for none. Only tooltips of a kind shown in a sink count. The
// one of the pointer or the focus comes first, and then the first one pinned
// open, in the order of the tree.
//
// It is the renderer's sinkText, which is called once the tree is painted,
// before the frame is drawn. A sink therefore shows a tooltip in the frame
// it opens in.
func (r *Root) sinkText() string {
	s, rr := &r.tip, r.r
	s.sunkActive = false
	if _, t := r.activeTip(); t != nil && s.modeOf(t) == TipSink {
		s.sunkActive = true
		return t.text()
	}
	for j := range rr.tips {
		if t := &rr.tips[j]; t.pinned && s.modeOf(t) == TipSink && !covered(rr.entries, t.entry, true) {
			return t.text()
		}
	}
	return ""
}

// cellKind returns what cell c of a frame shows, for placing a tooltip
// over it.
func cellKind(c *uv.Cell) anchor.Cell {
	switch {
	case c == nil || blankCell(c):
		return anchor.Blank
	case c.Width == 1 && (c.Content == " " || c.Content == ""):
		return anchor.Painted
	}
	// This is a glyph, or a cell that a wide glyph covers past its first.
	return anchor.Glyph
}

// chip returns tooltip t drawn as a chip, cached in m. It is wrapped to
// limit cells, with its padding and border included. With a limit of 0, it
// is kept on one line.
func (r *Root) chip(m *chipMemo, t *tipAt, limit int) *canvas.Canvas {
	// The style is compared in the renderer, because a local copy would be
	// allocated.
	r.r.style = r.tipStyle(t.tip)
	text := t.text()
	if m.ok && m.limit == limit && m.text == text && same.Style(&m.style, &r.r.style) {
		return m.out
	}
	st := r.r.style
	out := st
	if tw, _ := canvas.Measure(text, r.r.method); limit > 0 && out.GetWidth() == 0 && tw+out.GetHorizontalFrameSize() > limit {
		out = out.Width(max(limit-out.GetHorizontalMargins(), 0))
	}
	parsed := r.r.cache.Sanitized(textfit.Render(out, text, r.r.method))
	src := fillChip(parsed, st, r.r.method)
	if src == parsed {
		// The chip is kept for longer than the cache keeps parsed, which it
		// then reuses to parse other text into, so make a copy.
		src = canvas.New(parsed.Width(), parsed.Height(), r.r.method)
		src.Blit(parsed, src.Bounds(), src.Bounds())
	}
	*m = chipMemo{ok: true, text: text, style: st, limit: limit, out: src}
	return src
}

// fillChip returns chip src, drawn with style st, with st's colors given to
// the cells inside its border that have none. A reset inside styled text
// leaves such cells. Filling them gives the chip one background across, so
// that it is clear where it ends. The text's own colors are kept.
//
// src itself is returned when no cell needs a color. The cells that a wide
// glyph covers past its first are left as they are. They draw nothing, and
// setting one would blank the glyph.
func fillChip(src *canvas.Canvas, st lipgloss.Style, method ansi.Method) *canvas.Canvas {
	fg, bg := st.GetForeground(), st.GetBackground()
	_, noFg := fg.(lipgloss.NoColor)
	_, noBg := bg.(lipgloss.NoColor)
	if noFg && noBg {
		return src
	}
	inner := src.Bounds()
	inner.Min.X += st.GetMarginLeft() + st.GetBorderLeftSize()
	inner.Min.Y += st.GetMarginTop() + st.GetBorderTopSize()
	inner.Max.X -= st.GetMarginRight() + st.GetBorderRightSize()
	inner.Max.Y -= st.GetMarginBottom() + st.GetBorderBottomSize()
	var out *canvas.Canvas
	for y := inner.Min.Y; y < inner.Max.Y; y++ {
		for x := inner.Min.X; x < inner.Max.X; x++ {
			c := src.CellAt(x, y)
			if c == nil || c.Width == 0 || ((noFg || c.Style.Fg != nil) && (noBg || c.Style.Bg != nil)) {
				continue
			}
			if out == nil {
				out = canvas.New(src.Width(), src.Height(), method)
				out.Blit(src, out.Bounds(), out.Bounds())
			}
			cell := *c
			if !noFg && cell.Style.Fg == nil {
				cell.Style.Fg = fg
			}
			if !noBg && cell.Style.Bg == nil {
				cell.Style.Bg = bg
			}
			out.SetCell(x, y, &cell)
		}
	}
	if out == nil {
		return src
	}
	return out
}

// tipStyle returns the style tooltip t is drawn with. It is the tooltip's
// own, or else the root's, or else the default, which is worked out from the
// screen's colors. A nil t is the full text of cut text, which has no style
// of its own.
func (r *Root) tipStyle(t *tooltip) lipgloss.Style {
	switch {
	case t != nil && t.styled:
		return t.style
	case r.tip.styled:
		return r.tip.cfg.Style
	}
	st := lipgloss.NewStyle().Padding(0, 1)
	if env := &r.r.env; env.Fg != nil && env.Bg != nil {
		st = st.Foreground(env.Fg).Background(r.r.mixer.Mix(env.Bg, env.Fg, tipTint))
	}
	return st
}

// placeSide returns where a chip of the given size goes against side of
// target inside screen. Above or below target, it goes on the next row. To
// the left or right, it leaves a cell between. It is shifted along the side
// to stay inside screen.
//
// It goes on the opposite side when it does not fit on side, or would cover
// an area of avoid there. When it fits on neither, placeSide reports false.
func placeSide(target, screen image.Rectangle, size image.Point, side Direction, avoid []image.Rectangle) (image.Rectangle, bool) {
	var gap image.Point
	if dx, dy := side.Vector(); dy == 0 {
		gap.X = -dx
	}
	var first image.Rectangle
	for i, d := range [...]Direction{side, anchor.Opposite(side)} {
		at := anchor.On(target, screen, size, side, d, gap, anchor.Start)
		rect := image.Rectangle{Min: at, Max: at.Add(size)}
		if rect.In(screen) && !rect.Overlaps(target) && !slices.ContainsFunc(avoid, rect.Overlaps) {
			return rect, true
		}
		if i == 0 {
			first = rect
		}
	}
	return first, false
}

// firstGlyph returns the cell where the first glyph of cut text t is drawn
// in the frame being drawn. It is inside the entry's rectangle, which is
// where the text's box was laid out, moved by the effects the box is inside.
func (r *renderer) firstGlyph(t *tipAt) image.Point {
	b := &r.boxes[t.box]
	n, _ := b.child.(TextNode)
	if n.hover != nil && r.isHovered(b) {
		n.style = *n.hover
	}
	return glyphAt(n.style, r.entries[t.entry].rect)
}

// glyphAt returns the cell where the first glyph of a truncated line that
// was cut is drawn, for a text node with style st at rect. It is inside the
// style's margin, border, and padding, where the style's alignment puts the
// line. The line is as wide as the room [textfit.LineWidth] gives it.
func glyphAt(st lipgloss.Style, rect image.Rectangle) image.Point {
	// Use the size that textOf renders at, which is the node's unless the
	// style sets one.
	w, h := st.GetWidth(), st.GetHeight()
	if w == 0 {
		w = max(rect.Dx()-st.GetHorizontalMargins(), 0)
	}
	if h == 0 {
		h = max(rect.Dy()-st.GetVerticalMargins(), 0)
	}
	inW := w - st.GetHorizontalBorderSize() - st.GetHorizontalPadding()
	inH := h - st.GetVerticalBorderSize() - st.GetVerticalPadding()
	room := textfit.LineWidth(st, rect.Dx())
	return image.Pt(
		rect.Min.X+st.GetMarginLeft()+st.GetBorderLeftSize()+st.GetPaddingLeft()+alignedAt(st.GetAlignHorizontal(), inW-room),
		rect.Min.Y+st.GetMarginTop()+st.GetBorderTopSize()+st.GetPaddingTop()+alignedAt(st.GetAlignVertical(), inH-1),
	)
}

// alignedAt returns where Lip Gloss starts a line that is aligned at pos and
// is gap cells shorter than its room, counted from the start of the room.
// Lip Gloss aligns only to the start, middle, and end.
func alignedAt(pos lipgloss.Position, gap int) int {
	switch {
	case gap <= 0:
		return 0
	case pos == lipgloss.Right: // and Bottom
		return gap
	case pos == lipgloss.Center:
		return gap / 2
	}
	return 0
}

// TooltipSinkNode shows the text of a tooltip in the layout, for example in
// a status line. Build one with [TooltipSink].
type TooltipSinkNode struct {
	meta

	style  lipgloss.Style
	styled bool
}

// TooltipSink returns a node that shows the text of a tooltip in the layout,
// for example in a status line. It shows the kinds of tooltip whose
// [Tooltips] mode is [TipSink], and is blank while there is none to show.
//
// It shows the tooltip of the pointer or the focus, or else the first one
// pinned open, in the order of the tree. It shows a tooltip in the same
// frame the tooltip opens in. Every sink on screen shows the same text.
//
// While a sink has a cell on screen, tooltips of those kinds are not drawn
// beside their nodes. A sink that is laid out but clipped or scrolled out of
// sight is not on screen, and the tooltips are then shown in their default
// way.
//
// The tooltip of the pointer stays open while the pointer is over its node.
// Moving the pointer onto the sink does not keep it open.
//
// A sink is a row tall, inside its style's frame, and as wide as the space
// it is given. Text too long for it is cut with "…", and shows no tooltip of
// its own.
func TooltipSink() TooltipSinkNode { return TooltipSinkNode{} }

// Style draws the sink's text with style. The style's background fills the
// sink, even while it is blank.
func (n TooltipSinkNode) Style(style lipgloss.Style) TooltipSinkNode {
	n.style, n.styled = style, true
	return n
}

// line returns the text node sink n draws to show text.
func (n TooltipSinkNode) line(text string) TextNode {
	return TextNode{s: textfit.OneLine(text), style: n.style, styled: n.styled, truncate: true}
}

// sinkAt is a tooltip sink of the frame being drawn. It holds the sink's
// box, the op that draws it, and its cells on screen.
// [renderer.placeEntries] moves those cells as the effects the sink is
// inside do.
type sinkAt struct {
	box, op int
	vis     image.Rectangle
}

// measureSink returns the natural size of sink n, box i, within avail. It is
// a row tall, inside its style's frame. It is as wide as avail, or only as
// wide as its frame when the width is unbounded.
func (e *engine) measureSink(i int, n TooltipSinkNode, avail Size) Size {
	w := avail.W
	if w >= unbounded {
		w = 0
	}
	s := e.rendered(i, n.line(""), w).size
	if w > 0 {
		s.W = w
	}
	s.H = max(s.H, 1)
	return s
}

// paintSink adds the op for tooltip sink box i, visible at vis.
// [renderer.fillSinks] gives the op its text once the tree is painted.
func (r *renderer) paintSink(i int, vis image.Rectangle) {
	if !r.parse || vis.Empty() {
		return
	}
	r.sinks = append(r.sinks, sinkAt{box: i, op: len(r.ops), vis: vis})
	r.ops = append(r.ops, op{kind: opBlit, rect: r.boxes[i].rect, clip: vis})
}

// fillSinks gives the tooltip sinks of the frame being drawn the text that
// sinkText returns, cut to fit each. It does so before the frame is compared
// with the last one. The frame is therefore drawn again when a sink shows
// other text, and not when it shows the same.
func (r *renderer) fillSinks() {
	var text string
	if r.sinkText != nil {
		text = r.sinkText()
	}
	for _, s := range r.sinks {
		b := &r.boxes[s.box]
		n, _ := b.child.(TooltipSinkNode)
		out, _ := r.textAt(s.box, n.line(text), b.rect.Dx(), b.rect.Dy())
		r.ops[s.op].src = r.cache.Sanitized(out)
	}
}

// refillSinks gives the tooltip sinks the text that sinkText now returns,
// and draws the frame again with it. The top calls it when it finds, after
// the frame was drawn, that the tooltip the sinks were given has closed.
func (r *renderer) refillSinks() {
	r.fillSinks()
	r.redraw()
	r.topRedrawn = true
}
