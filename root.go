// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"cmp"
	"image/color"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/internal/motion"
	"bloomfx.dev/bloom/internal/textsel"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Root renders a layout as a model's [tea.View], and keeps what it can reuse
// between frames. Keep one in the root model, by pointer, and call its Init,
// Update, and View from the model's:
//
//	type model struct {
//		ui    *bloom.Root // bloom.New()
//		count int
//	}
//
//	func (m *model) Init() tea.Cmd { return m.ui.Init() }
//
//	func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
//		switch msg := msg.(type) {
//		case savedMsg: // the model's own messages, as ever
//			m.count = msg.count
//		}
//		return m, m.ui.Update(msg)
//	}
//
//	func (m *model) View() tea.View { return m.ui.View(m.layout()) }
//
// # Doing it yourself
//
// [Root.Update] and [Root.View] only combine other methods of Root. Update
// records the window's size and gives key presses to [Root.Key]. View fills
// the window with [Root.ViewSize], in the alternate screen.
//
// A model can call those methods itself to decide more, for example which
// keys bloom gets to see, or how much of the window it fills. Nothing else
// is needed in place of Update and View:
//
//	func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
//		switch msg := msg.(type) {
//		case tea.WindowSizeMsg:
//			m.width, m.height = msg.Width, msg.Height
//		case tea.KeyPressMsg:
//			if msg.String() == "ctrl+z" {
//				return m, tea.Suspend // bloom never sees this key
//			}
//			cmd, used := m.ui.Key(msg) // in place of Update, not as well as it
//			if !used && msg.String() == "q" {
//				return m, tea.Batch(cmd, tea.Quit) // nothing in the layout took it
//			}
//			return m, cmd
//		}
//		return m, m.ui.Update(msg) // the mouse, tooltips, and animations
//	}
//
//	func (m *model) View() tea.View {
//		v := m.ui.ViewSize(m.width, m.height-1, m.layout()) // all but the last row
//		v.SetContent(v.Content + "\n" + m.footer())
//		v.AltScreen = true
//		return v
//	}
//
// A model can also keep some of its other messages from Update. bloom needs
// three kinds of message:
//
//   - mouse messages
//   - the terminal's messages about its focus, its colors, its modes, and its
//     support for images
//   - the messages sent by the Root's own commands, which have no exported
//     types
//
// Because of the last kind, skip the messages you know instead of passing on
// only the ones you know. If a message kept from Update sets off a layout
// animation, the animation starts moving with the next message that is
// passed on.
type Root struct {
	r         *renderer
	interval  time.Duration
	unfocused time.Duration // the interval while the terminal is not focused
	blurred   bool
	pending   bool
	now       func() time.Time
	mouse     mouse
	tip       tipState
	keys      keyState
	images    ImageSupport // what the terminal reported
	// drawSel is the selection of the frame on screen. Selection reports it
	// while the next frame is laid out.
	drawSel struct {
		text   string
		ok, on bool
	}

	// sel is the text selected with the mouse. flash is the text copied
	// last, kept while a highlight band sweeps across it.
	sel        selection
	selSeq     int
	flash      selection
	flashAt    time.Time
	flashRange Range     // the range of the Editable that flash is over; the flash ends when it changes
	heldCmds   []tea.Cmd // commands from setting ranges kept outside the Root, not yet returned
	copyFlash  bool
	clickDelay bool
	clipboard  func(text string) error

	size Size // the window's size, as last reported to Update
	// followWidth is whether the terminal's report sets how text is measured.
	// It is off once the model set that with WithWidthMethod.
	followWidth bool

	// The colors of a cell that sets none of its own. fg and bg are set by
	// the model with SetColors, and win over the theme's colors. term has the
	// terminal's, used when neither of those is set.
	fg, bg color.Color
	term   TerminalColors
	// themeFunc makes the theme from term, or is nil if the model set it. fade
	// is the change to another theme that is under way.
	themeFunc func(TerminalColors) *style.Theme
	fade      themeFade
	// after returns a command that sends what fn returns after d, like
	// tea.Tick. Tests replace it to send at once.
	after func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd
}

// layoutFrameMsg asks root for the next frame of a layout animation.
type layoutFrameMsg struct{ root *Root }

// QuietMsg implements [QuietMsg].
func (layoutFrameMsg) QuietMsg() {}

// remeasuredMsg has Bubble Tea draw another frame after the one that first
// measures text as the terminal does. A [Measurer] isn't told how text is
// measured, so a component with one can only know from its last layout.
type remeasuredMsg struct{}

// QuietMsg implements [QuietMsg].
func (remeasuredMsg) QuietMsg() {}

// Option configures a [Root].
type Option func(*config)

type config struct {
	theme        *style.Theme
	themeFunc    func(TerminalColors) *style.Theme
	method       ansi.Method
	methodSet    bool
	fg, bg       color.Color
	fps          int
	unfocusedFPS int
	now          func() time.Time
	focus        *Focus
	selStyle     lipgloss.Style
	selStyled    bool
	wordChars    *string
	clipboard    func(text string) error
	noFlash      bool
	noClickDelay bool
	tips         Tooltips
	tipsOn       bool
	keymap       key.Lookup
	keyTimeout   time.Duration
	focusKeys    *FocusKeyMap
	wheel        int
	seqKeys      *SequenceKeyMap
	dragKeys     *DragKeyMap
}

// WithWidthMethod sets how the width of text is measured, and keeps the
// terminal from changing it. If it isn't how Bubble Tea measures the text, what
// comes after an emoji in a row can be drawn in the wrong place.
//
// Without this option, the root measures as Bubble Tea does. It starts with
// [ansi.WcWidth], and changes to [ansi.GraphemeWidth] when a [tea.ModeReportMsg]
// given to [Root.Update] says that the terminal can measure text by grapheme
// cluster ([ansi.ModeUnicodeCore]). Bubble Tea asks the terminal for that report
// once, as the program starts. Not every terminal answers, and some are never
// asked, such as Apple's Terminal and most of those used over SSH.
//
// Set the method for a root that doesn't get the report: one made after the
// program started, or one whose output isn't drawn by Bubble Tea.
func WithWidthMethod(method ansi.Method) Option {
	return func(c *config) { c.method, c.methodSet = method, true }
}

// WithWheelStep sets how many rows, or columns when scrolling sideways, one
// step of the mouse wheel scrolls. It applies to a viewport given
// [ViewportNode.OnScroll], and to a component that reads
// [Context.WheelStep]. The default is [DefaultWheelStep], 3. Values below
// one use one. Many terminals send more than one step for each notch of the
// wheel.
func WithWheelStep(rows int) Option { return func(c *config) { c.wheel = max(rows, 1) } }

// WithColors sets the colors shown by a cell that sets none of its own, from
// the first frame on. See [Root.SetColors], which changes them later.
func WithColors(fg, bg color.Color) Option {
	return func(c *config) { c.fg, c.bg = fg, bg }
}

// WithFPS sets how many frames per second layout animations are drawn at.
// The default is 60. Values below one use one.
func WithFPS(n int) Option { return func(c *config) { c.fps = max(n, 1) } }

// WithUnfocusedFPS sets how many frames per second layout animations are
// drawn at while the terminal is not focused. The default is 20, and the
// rate is never above that of [WithFPS]. Values below one use one.
//
// Terminals report focus only while ReportFocus is set on the [tea.View].
// [Root.View] does not set it, so set it on the view that it returns.
// Until the terminal reports that it lost the focus, the root treats it as
// focused.
func WithUnfocusedFPS(n int) Option { return func(c *config) { c.unfocusedFPS = max(n, 1) } }

// WithClock sets the clock the root reads, for example for layout animations
// and to recognize double clicks. It is for tests. It must not be nil.
func WithClock(now func() time.Time) Option { return func(c *config) { c.now = now } }

// WithFocus gives the root the model's focus, f, so that clicks can move it.
// A click focuses the innermost node under the pointer that [Focus.Next]
// could focus. It does so before any handler for the click runs, so a
// handler can move the focus on from there.
//
// With tooltips on (see [WithTooltips]), a key press that moves the focus
// onto a node shows the node's tooltip.
//
// f also picks the terminal cursor. A cursor given inside a focusable node
// is shown only while that node is focused (see [TextNode.Cursor] and [DrawableNode.Cursor]).
//
// f must keep its address, so make it a field of a model that is used by
// pointer.
func WithFocus(f *Focus) Option { return func(c *config) { c.focus = f } }

// New returns a Root configured by opts.
func New(opts ...Option) *Root {
	c := config{method: ansi.WcWidth, fps: 60, unfocusedFPS: 20, now: time.Now, keyTimeout: time.Second}
	for _, opt := range opts {
		opt(&c)
	}
	r := &Root{
		r:         newRenderer(c.method),
		interval:  time.Second / time.Duration(c.fps),
		unfocused: time.Second / time.Duration(min(c.unfocusedFPS, c.fps)),
		now:       c.now,

		followWidth: !c.methodSet,

		copyFlash:  !c.noFlash,
		clickDelay: !c.noClickDelay,
		clipboard:  c.clipboard,
		after:      tea.Tick,
		keys:       keyState{lookup: c.keymap, timeout: c.keyTimeout, focus: DefaultFocusKeyMap(), seqKeys: DefaultSequenceKeyMap(), drag: DefaultDragKeyMap(), hintDelay: -1},
	}
	if c.focusKeys != nil {
		r.keys.focus = *c.focusKeys
	}
	if c.seqKeys != nil {
		r.keys.seqKeys = *c.seqKeys
	}
	if c.dragKeys != nil {
		r.keys.drag = *c.dragKeys
	}
	r.r.motion = motion.New(c.now)
	r.r.presence = newLayerPresences(c.now, c.method)
	r.r.screen = r.handlerFrame
	r.r.lastFrame = r.Frame
	r.r.wheel = c.wheel
	r.images = ImageSupport{CellWidth: defaultImageSupport.CellWidth, CellHeight: defaultImageSupport.CellHeight}
	r.r.focus = c.focus
	r.r.selPaint.Style = textsel.NewStyle(cellStyle(c.selStyle), c.selStyled)
	r.r.rooted = true
	r.r.words.Chars = defaultWordChars
	if c.wordChars != nil {
		r.r.words.Chars = *c.wordChars
	}
	r.SetColors(c.fg, c.bg)
	if c.themeFunc != nil {
		r.SetThemeFunc(c.themeFunc)
	} else {
		r.SetTheme(c.theme)
	}
	r.tip.configure(c.tips)
	if c.tipsOn {
		r.EnableTooltips(true)
	}
	return r
}

// Init asks the terminal for its default colors, for [Root.SetThemeFunc] and for
// effects that blend colors. It asks even if the program paints the screen now,
// because the terminal reports the painted colors from then on. Return its
// command from the model's Init.
func (r *Root) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.RequestForegroundColor)
}

// Size returns the size of the window as last reported to [Root.Update]. It
// is zero before then.
func (r *Root) Size() Size { return r.size }

// SetColors sets the colors shown by a cell that sets none of its own.
// Effects that blend colors need them, for example a dimmed backdrop, a
// fade, the mouse selection, and a tooltip's background.
//
// A theme that paints the screen provides these colors (see
// [Root.SetTheme]). A model that paints the screen in other colors, for
// example with the BackgroundColor and ForegroundColor of its [tea.View],
// must set them here, and again whenever they change.
//
// A nil color falls back to the theme's color, and then to the terminal's
// own, as reported to [Root.Update]. If the terminal has not reported one,
// light gray on black is used.
//
// A report from the terminal never replaces a color set here. The report is
// kept, and is used once the color is set back to nil. While the screen is
// painted, the terminal reports the colors it is painted with. A model that
// stops painting can therefore ask again, with [tea.RequestBackgroundColor]
// and [tea.RequestForegroundColor].
func (r *Root) SetColors(fg, bg color.Color) {
	r.fg, r.bg = fg, bg
}

// Update handles a message on behalf of the layout. Pass every message to it
// and return its command. To handle the window's size or the keys yourself,
// see [Root].
//
// Update does the following:
//
//   - It gives a key press to the key handlers of the layout, like
//     [Root.Key].
//   - It records the window's size, for [Root.View].
//   - It records what the terminal reports about its default colors (see
//     [Root.SetColors]), its focus, how it measures text (see
//     [WithWidthMethod]), and how it draws images (see [Picture]).
//   - It schedules frames while layout animations run, and fewer of them
//     while the terminal is not focused (see [WithUnfocusedFPS]). It also
//     schedules one after each message that isn't a [QuietMsg].
//   - It runs mouse handlers for mouse events that the OnMouse handler of
//     [Root.View] did not see, for example because the view is built some
//     other way. It returns the handlers' commands.
//   - It runs [on.Hover] handlers when nodes move under the pointer or the
//     window loses focus.
//   - It cancels a drag when its node leaves the frame or is covered, or the
//     window loses focus (see [on.Drag]).
//   - It ends the wait for the next key of a sequence (see [Root.Key]).
//   - It runs the bindings that [Root.RunNext] asked for.
func (r *Root) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		cmd, _ := r.Key(msg)
		return cmd
	case tea.WindowSizeMsg:
		r.size = Size{W: msg.Width, H: msg.Height}
	case tea.BackgroundColorMsg:
		if _, bg := r.painted(); !echoes(msg.Color, r.term.Bg, bg) {
			r.term.Bg = msg.Color
			r.retheme()
		}
	case tea.ForegroundColorMsg:
		if fg, _ := r.painted(); !echoes(msg.Color, r.term.Fg, fg) {
			r.term.Fg = msg.Color
			r.retheme()
		}
	case tea.ImageSupportMsg:
		s := &r.images
		s.Protocol = msg.Protocol
		if msg.CellWidth > 0 && msg.CellHeight > 0 {
			s.CellWidth, s.CellHeight = msg.CellWidth, msg.CellHeight
		}
	case tea.ColorProfileMsg:
		r.images.Depth = style.DepthOf(msg.Profile)
		r.term.Profile = msg.Profile
		r.retheme()
	case tea.ModeReportMsg:
		// Bubble Tea changes how it measures text on the same reports.
		if r.followWidth && msg.Mode == ansi.ModeUnicodeCore &&
			(msg.Value == ansi.ModeReset || msg.Value == ansi.ModeSet || msg.Value == ansi.ModePermanentlySet) {
			if r.r.method != ansi.GraphemeWidth {
				r.setMethod(ansi.GraphemeWidth)
				return tea.Batch(r.update(msg), func() tea.Msg { return remeasuredMsg{} })
			}
		}
	case tea.FocusMsg:
		r.blurred = false
	case tea.BlurMsg:
		r.blurred = true
	}
	return r.update(msg)
}

// setMethod changes how text is measured from the next frame on, and drops
// what was kept from measuring it another way.
func (r *Root) setMethod(method ansi.Method) {
	if r.r.method == method {
		return
	}
	r.r.setMethod(method)
	r.r.presence.setMethod(method)
	r.tip.memo = tipChips{}
	for i := range r.tip.pins {
		r.tip.pins[i].memo = tipChips{}
	}
}

// update does the part of Update that is the same for every message. Update
// and Key call it after handling msg itself.
func (r *Root) update(msg tea.Msg) tea.Cmd {
	r.checkHeld()
	r.keyHint(msg)
	return tea.Batch(
		r.input(msg), r.tick(msg),
		r.scrollSelection(msg), r.selectionDone(msg), r.runHeldClick(msg), r.flashFrame(msg),
		r.takeHeldCmds(),
		r.tipUpdate(msg),
		r.keyTimeout(msg),
		r.runNext(msg),
	)
}

// QuietMsg is a message that doesn't change what's on screen, such as the timer
// of a component that only looks at the [Frame]. [Root.Update] schedules a frame
// after any other message, because it can start an animation. A component that
// sends a message after each one it gets would then keep an idle program busy.
type QuietMsg interface {
	tea.Msg

	// QuietMsg does nothing. It marks the message.
	QuietMsg()
}

// tick returns the command for the next layout animation frame, if one is
// due.
func (r *Root) tick(msg tea.Msg) tea.Cmd {
	if tick, ok := msg.(layoutFrameMsg); ok {
		if tick.root != r {
			return nil
		}
		r.pending = false
		// Only a frame moves a fade along. Other messages, such as those of a
		// moving pointer, can come many times more often.
		r.stepFade()
	}
	// A quiet message doesn't start an animation, so it only keeps one going.
	if _, quiet := msg.(QuietMsg); quiet && !r.r.motion.Running() && !r.r.presence.running && !r.fade.at.Animating() {
		return nil
	}
	// With motion off, boxes reach their targets as they are laid out, so no
	// frames are needed. Otherwise, any message schedules a frame while a
	// box could animate or a layer could enter or exit, because the frame
	// drawn for the message may start an animation.
	if r.pending || (r.r.motion.Len() == 0 && !r.r.presence.armed() && !r.fade.at.Animating()) || !anim.Animates() {
		return nil
	}
	r.pending = true
	d := r.interval
	if r.blurred {
		d = r.unfocused
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return layoutFrameMsg{root: r} })
}

// Render lays out and draws c in a w×h frame and returns it as a string. A
// height of zero or less is c's natural height, for programs that do not use
// the whole screen. Nothing is drawn while the width is zero or less, which
// is the case before Bubble Tea reports the window's size.
//
// A layout may list [Root.Bindings] while it is laid out, for example to
// show help. If the bindings changed with this frame, the layout is drawn a
// second time, so that it lists this frame's bindings and not the previous
// frame's.
//
// A string can't show the images that a terminal draws, so each [Picture] is
// drawn with half blocks.
func (r *Root) Render(w, h int, c Child) string {
	images := r.images
	images.Protocol = tea.ImageProtocolHalfBlocks
	return r.render(w, h, c, images)
}

// render is Render with pictures drawn as images says.
func (r *Root) render(w, h int, c Child, images ImageSupport) string {
	r.keys.drawing, r.keys.read, r.keys.readOK = true, nil, false
	defer func() { r.keys.drawing = false }()
	r.r.images = images
	out := r.draw(w, h, c)
	if r.keys.readOK && !reflect.DeepEqual(r.keys.read, r.bindings()) {
		r.keys.readOK = false
		out = r.draw(w, h, c)
	}
	return out
}

// draw lays out and draws c once, for render.
func (r *Root) draw(w, h int, c Child) string {
	if w <= 0 {
		c = nil
	}
	// If an Editable changed its own range since the last frame, that range
	// becomes the selection.
	r.checkHeld()
	// The text copied last is drawn as selected, with a highlight band
	// sweeping across it. This ends when the band has crossed the text, or
	// when motion is turned off. Over the range of an Editable, it also ends
	// when the range changes.
	shown := &r.sel
	r.r.flashT, r.r.heldFlashT = -1, -1
	if r.flash.ok {
		t := float64(r.now().Sub(r.flashAt)) / float64(flashFor)
		switch {
		case t >= 1 || !anim.Animates():
			r.flash = selection{}
		case r.flash.held:
			if h := r.heldAt(r.flash.key); h != nil && h.get() == r.flashRange {
				r.r.heldFlash, r.r.heldFlashT = r.flash.key, t
			} else {
				r.flash = selection{}
			}
		case !r.sel.ok:
			shown, r.r.flashT = &r.flash, t
		}
	}
	r.r.sel, r.r.dragged, r.r.selLost = *shown, r.mouse.drag, false
	fg, bg := r.painted()
	r.r.env.Fg = cmp.Or(r.fg, fg, r.term.Fg, canvas.DefaultEnv.Fg)
	r.r.env.Bg = cmp.Or(r.bg, bg, r.term.Bg, canvas.DefaultEnv.Bg)
	r.noteFocus()
	// A layer can start entering or exiting only on a frame that another
	// frame follows.
	r.r.presence.follow = r.pending
	// Laying out the frame forgets where the selection is until the frame is
	// painted. In between, [Root.Selection] reports the selection of the
	// frame on screen. A [key.Handler.When] called from Layout can ask for
	// it.
	r.drawSel.text, r.drawSel.ok = r.shownSelection()
	r.drawSel.on = true
	out := r.r.render(w, h, c)
	r.drawSel.on = false
	// Drawing found where the selection starts and ends in this frame. These
	// positions follow the text from frame to frame. The selection is
	// dropped when they could not be followed, because its text was set
	// again.
	if r.r.selLost {
		*shown = selection{}
	} else {
		shown.anchor, shown.head, shown.headFirst = r.r.sel.anchor, r.r.sel.head, r.r.sel.headFirst
	}
	r.r.updateFrame()
	if testing.Testing() {
		checkIDs(r.r.entries)
		checkKeys(r.r.entries, r.r.keys)
	}
	return out
}

// View lays out and draws c to fill the window, in the alternate screen. The
// window's size is the one [Root.Update] recorded. If the theme paints the
// screen, the view has the theme's colors (see [Root.SetTheme]).
//
// View is short for the following, which a model can use to pick another
// size:
//
//	size := m.ui.Size()
//	v := m.ui.ViewSize(size.W, size.H, m.layout())
//	v.AltScreen = true
//	v.ForegroundColor, v.BackgroundColor = colors // the theme's
//	return v
//
// To change anything else, set a field of the returned view:
//
//	v := m.ui.View(m.layout())
//	v.AltScreen = false
//	v.WindowTitle = "inbox"
//	return v
func (r *Root) View(c Child) tea.View {
	v := r.ViewSize(r.size.W, r.size.H, c)
	v.AltScreen = true
	v.ForegroundColor, v.BackgroundColor = r.painted()
	return v
}

// ViewSize lays out and draws c in a w×h frame, and returns a view showing
// it. The view has the cursor of the node that placed one, and the
// images of each [Picture] that the terminal draws.
//
// The view's OnMouse handler runs the mouse handlers of the nodes under the
// pointer in this frame, which is the frame on screen when Bubble Tea calls
// OnMouse. If the latest frame draws the same content, its handlers are used
// instead. The handlers run on the event loop, before Update gets the event,
// so they can change the model. Their commands are returned to run in the
// background.
//
// The view's MouseMode reports as little as the frame needs:
//
//   - All motion, while a node has a hover style, an [on.Hover] handler, or
//     a tooltip that the pointer can open.
//   - Otherwise cell motion, while a node takes clicks, the wheel, or drags,
//     is selectable, or can be focused with a click (see [WithFocus]).
//   - Otherwise none. A tooltip pinned open needs no mouse events.
//
// Set MouseMode on the returned view to ask for something else.
func (r *Root) ViewSize(w, h int, c Child) tea.View {
	content := r.render(w, h, c, r.images)
	f := r.r.frame
	v := tea.NewView(content)
	v.OnMouse = func(msg tea.MouseMsg) tea.Cmd {
		// Bubble Tea routes the mouse with the last view it painted. When a
		// newer view has the same content, Bubble Tea may keep the old one,
		// so the newer handlers and tooltips would never be used. If the
		// latest frame has different content, it may not be on screen yet,
		// so f is used.
		if content == r.r.out {
			return r.mouseEvent(r.r.frame, msg)
		}
		return r.mouseEvent(f, msg)
	}
	v.Cursor = f.cursor
	v.Images = slices.Clip(r.r.shown)
	v.MouseMode = f.mouseMode(r.r.focus != nil)
	return v
}

// Frame returns the geometry of the last frame rendered, for moving focus
// with [Focus] and for finding where nodes are on screen.
func (r *Root) Frame() *Frame {
	return r.r.frame
}

// handlerFrame returns the frame whose handlers are running, or else the
// last frame drawn. It is what [Context.Frame] returns.
func (r *Root) handlerFrame() *Frame {
	if r.mouse.routing != nil {
		return r.mouse.routing
	}
	return r.r.frame
}

// updateFrame makes the Frame for the frame just drawn, or keeps the last
// one when nothing about it changed. Handlers are closures made by the
// latest View, so a frame with any handlers is always made again. It then
// shares the parts that did not change.
func (r *renderer) updateFrame() {
	f := r.frame
	same := f != nil && slices.Equal(f.entries, r.entries) && sameCursor(f.cursor, r.cursor) && sameTips(f.tips, r.tips)
	keyed := keyedOf(r.keys)
	if same && !hasHandlers(f.handlers) && !hasHandlers(r.handlers) && len(f.keyed) == 0 && len(keyed) == 0 {
		return
	}
	entries, tips, cursor := r.entries, r.tips, r.cursor
	if same {
		entries, tips, cursor = f.entries, f.tips, f.cursor
	} else {
		entries, tips = slices.Clone(entries), slices.Clone(tips)
	}
	handlers := slices.Clone(r.handlers)
	r.frame = &Frame{
		entries: entries, handlers: handlers, keys: slices.Clone(r.keys), keyed: keyed, tips: tips, cursor: cursor,
		needs: needsOf(entries, handlers, tips),
	}
}

func hasHandlers(handlers [][]on.Handler) bool {
	for _, h := range handlers {
		if len(h) > 0 {
			return true
		}
	}
	return false
}

func sameCursor(a, b *tea.Cursor) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

// poolMethod is how [Render], [Measure], [Solve], and [Debug] measure text.
// They have no terminal to ask. It is the method of Lip Gloss, which what they
// return is often used with, and of the terminals that most programs run in.
const poolMethod = ansi.GraphemeWidth

var renderers = sync.Pool{New: func() any { return newRenderer(poolMethod) }}

// layouts are for [Solve] and [Debug], which end frames of a renderer's
// cache without drawing them. The cache may then reuse a canvas that the
// renderer's last drawn frame still refers to. If [Render] used the same
// renderer, its next frame could be mistaken for that last frame. These
// renderers are therefore kept in a pool of their own.
var layouts = sync.Pool{New: func() any { return newRenderer(poolMethod) }}

// Render lays out and draws c in a w×h frame and returns it as a string. Use
// it where a layout is wanted as a string. A w or h of zero or less is c's
// natural size on that axis.
//
// Render keeps no state between calls, and draws animations at their
// targets. A model's View should use a [Root] instead, which keeps more
// between frames.
//
// Text is measured with [ansi.GraphemeWidth], as Lip Gloss does, whatever the
// terminal does. To draw for a terminal that measures it another way, use
// [Root.Render] of a Root made with [WithWidthMethod]. The two differ only for
// text with some emoji and a few scripts.
func Render(w, h int, c Child) string {
	r, _ := renderers.Get().(*renderer)
	defer renderers.Put(r)
	return r.render(w, h, c)
}

// Measure returns the size c takes in a w×h space. This is its natural size,
// cut to w×h, as in a slot that is sized to its content. A w or h of zero or
// less is unbounded on that axis.
//
// Use it in a [Measurer] that falls back to the size of another child, or in
// a component that sizes children outside of its Layout. In Layout, use
// [Context.Measure], which measures text as the terminal does. Like [Render],
// Measure keeps no state between calls, and measures text with
// [ansi.GraphemeWidth].
func Measure(w, h int, c Child) Size {
	pool := &engines[poolMethod]
	e, _ := pool.Get().(*engine)
	defer pool.Put(e)
	return e.sizeOf(w, h, c)
}

// sizeOf returns the size c takes in a w×h space, for an engine of [engines].
func (e *engine) sizeOf(w, h int, c Child) Size {
	defer e.frameMemos.Retire()
	defer e.textMemos.Retire()
	s := e.measure(e.tree(c), space(w, h))
	e.cache.EndFrame(0) // it holds sizes, not cells: no frame to size it by
	return s
}

// engines are for [Measure] and [Context.Measure], by the [ansi.Method] they
// measure with. They are kept apart from renderers, so that measuring doesn't
// drop what a renderer keeps for its next frame.
var engines = [...]sync.Pool{
	ansi.WcWidth:       {New: func() any { return newEngine(ansi.WcWidth) }},
	ansi.GraphemeWidth: {New: func() any { return newEngine(ansi.GraphemeWidth) }},
}

func newEngine(method ansi.Method) *engine {
	return &engine{method: method, cache: canvas.NewCache(method)}
}

// Solve lays out c in a w×h frame without drawing it, and returns the
// frame's geometry. Use it in Update for a component that needs its size
// there.
//
// Solve keeps no state between calls, and reports where layout animations
// end. A [Root] may draw a node somewhere between while an animation runs.
// Effects are not run either, so a node moved by a transition, for example
// with [fx.Slide], is reported where it was laid out. Like [Render], Solve
// measures text with [ansi.GraphemeWidth]. In a terminal that doesn't, a slot
// sized to text with emoji can differ by a few cells from the one on screen,
// which [Root.Frame] has:
//
//	case tea.WindowSizeMsg:
//		m.width, m.height = msg.Width, msg.Height
//		if r, ok := bloom.Solve(m.width, m.height, m.layout()).Rect(paneReader); ok {
//			m.reader.SetWidth(r.Dx())
//			m.reader.SetHeight(r.Dy())
//		}
func Solve(w, h int, c Child) *Frame {
	r, _ := layouts.Get().(*renderer)
	defer layouts.Put(r)
	r.parse = false
	defer func() { r.parse = true }()
	r.paintTree(w, h, c)
	r.placeEntries()
	r.cache.EndFrame(w * h)
	r.blocks.Retire() // or the pool would keep every picture
	return &Frame{
		entries: slices.Clone(r.entries), handlers: slices.Clone(r.handlers), keys: slices.Clone(r.keys), keyed: keyedOf(r.keys),
		cursor: r.cursor,
	}
}
