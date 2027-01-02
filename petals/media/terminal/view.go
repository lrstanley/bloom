// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// View is a terminal with a program in it. Make one with [New], and start it with [View.Start].
type View struct {
	id      bloom.ID
	engine  Engine
	program Program
	keys    key.Keys[KeyMap]
	styles  styled.Styles[Styles]
	extra   []key.Handler

	// What's shown.
	title, info string
	look        Look
	noHints     bool
	noScrollbar bool
	starting    bloom.Child

	history    int
	fps        int
	every      time.Duration // between two sizes, or 0 for as the program keeps up
	cols, rows int           // if they're set
	onCopy     func(string) tea.Cmd
	noSelect   bool // selecting doesn't copy
	noShare    bool // what the program copies isn't copied

	run   *run   // nil until it's started
	frame *frame // the last one of run
	exit  *Exit  // how the program ended
	state State  // what was told of the last frame

	// released is whether the keys are for what's around the program. With manual set, they
	// are each time that the view gets the focus.
	released, manual bool
	selected         selection
	selection        uint64 // tells them apart, or 0 if nothing is selected
	selections       uint64 // how many there were
	pointer          pointer
	rang             bool      // the bell did while the view had no focus
	bellUntil        time.Time // the bell is shown

	focused   bool
	focus     *bloom.Focus
	unfocused bool // the window has no focus

	drawn drawn
}

// drawn is how the view was last drawn, to tell when that changes.
type drawn struct {
	focused, told bool // told is whether the program knows it
	colors        Colors
	shift         int  // how many rows are above those in sight, for the one that says how it ended
	busy          bool // a command that moves the progress is on its way
	still         bool // nothing moves that needn't
}

// Look is what's around the program.
type Look uint8

const (
	// Plain is only the program. What there is to say is in its corners.
	Plain Look = iota
	// Bordered has a box around it, with its title, its progress and a scrollbar on the border.
	Bordered
)

// defaultHistory is how many rows that have left the screen are kept by default, and defaultFPS
// how many frames are shown a second.
const defaultHistory, defaultFPS = 10_000, 60

// New returns a terminal for a program, with the default styles and keys. It starts focused.
// engine is the emulator, such as that of [bloomfx.dev/petals/media/terminal/ghostty].
func New(engine Engine, program Program) *View {
	v := &View{
		engine: engine, program: program, keys: key.NewKeys(DefaultKeyMap()),
		history: defaultHistory, fps: defaultFPS, onCopy: tea.SetClipboard, focused: true, frame: &frame{},
	}
	v.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, v.look) })
	return v.SetID(bloom.NewID("terminal"))
}

// ID returns the view's ID, which is the ID of its node in the frame.
func (v *View) ID() bloom.ID { return v.id }

// SetID sets the view's ID, in place of the one [New] made. Use it to give the view an ID
// the program knows, for example to focus it with [bloom.Focus].
func (v *View) SetID(id bloom.ID) *View { v.id = id; return v }

// Start starts the program as soon as the view is drawn for the first time, which is when its
// size is known. Return the command, and give [View.Update] every message. If it's been
// started already, it does nothing.
func (v *View) Start() tea.Cmd {
	if v.run != nil {
		return nil
	}
	return v.Restart()
}

// Restart starts the program again. If it still runs, it's ended. The history is lost.
func (v *View) Restart() tea.Cmd {
	v.Close()
	v.exit, v.frame, v.state, v.released = nil, &frame{}, State{}, v.manual && !v.Focused()
	v.ClearSelection()
	v.run = newRun(v.engine, v.program, Config{History: v.history, Cell: cell}, v.interval())
	v.run.resizeEvery(v.every)
	v.drawn.told = false
	v.run.colors(v.drawn.colors)
	if v.cols > 0 {
		v.run.resize(v.cols, v.rows)
	}
	return v.run.listen
}

// Close ends the program, as closing the window of a terminal does, and frees what the
// terminal needs. Call it when the view isn't needed anymore. It can be started again.
func (v *View) Close() {
	if v.run != nil {
		v.run.close()
		v.run = nil
	}
}

// Running reports whether the program was started and hasn't ended.
func (v *View) Running() bool { return v.run != nil && v.exit == nil }

// Exit returns how the program ended. ok is false if it hasn't.
func (v *View) Exit() (e Exit, ok bool) {
	if v.exit == nil {
		return Exit{}, false
	}
	return *v.exit, true
}

// SetProgram sets what's run at the next [View.Start] or [View.Restart].
func (v *View) SetProgram(p Program) *View { v.program = p; return v }

// State returns what the program set last, such as its title, and how far it's scrolled. What
// it has in it is as the program sent it, so don't draw its texts as they are: a [bloom.Text]
// leaves out what could do harm.
func (v *View) State() State { return v.frame.state }

// Title sets the title for while the program has none.
func (v *View) Title(s string) *View { v.title = s; return v }

// Info sets a text at the other end of the title's line. Only [Bordered] shows it.
func (v *View) Info(s string) *View { v.info = s; return v }

// Look sets what's around the program. The default is [Plain].
func (v *View) Look(l Look) *View { v.look = l; v.styles.Reset(); return v }

// HideHints sets whether the texts that say which keys give the keyboard to the program, and
// take it back, are left out.
func (v *View) HideHints(hide bool) *View { v.noHints = hide; return v }

// HideScrollbar sets whether the scrollbar is left out.
func (v *View) HideScrollbar(hide bool) *View { v.noScrollbar = hide; return v }

// Starting sets what's shown until the program shows something. The default is nothing,
// because most only take a moment.
func (v *View) Starting(c bloom.Child) *View { v.starting = c; return v }

// History sets how many rows that have left the screen are kept at least, from the next start on.
// The default is 10000. Programs that fill the screen have none.
func (v *View) History(rows int) *View { v.history = max(rows, 0); return v }

// FPS sets how many frames a second the view shows at most. The default is 60, as for Bubble
// Tea. For more, also set [tea.WithFPS], which goes up to 120. A program that draws less often
// isn't drawn more often for it.
func (v *View) FPS(n int) *View {
	v.fps = max(n, 1)
	if v.run != nil {
		v.run.pace(v.interval())
	}
	return v
}

func (v *View) interval() time.Duration { return time.Second / time.Duration(v.fps) }

// Size sets the size of the program's screen, which is then cut off if there's less room. By
// default, it's that of the view. With a size, a program starts without having been drawn.
func (v *View) Size(cols, rows int) *View {
	if v.cols, v.rows = cols, rows; v.run != nil {
		v.run.resize(cols, rows)
	}
	return v
}

// ResizeEvery sets how long there is between two sizes that the program is told while the view is
// being resized. It's told the first one right away, and always the last one.
//
// The default is 0, for as fast as the program keeps up: one that fills the screen is told the
// next size once it has drawn the last one. Set it for a program that takes long to draw, or that's
// far away.
func (v *View) ResizeEvery(d time.Duration) *View {
	if v.every = max(d, 0); v.run != nil {
		v.run.resizeEvery(v.every)
	}
	return v
}

// Send sends text to the program, as if it were typed. The enter key is "\r".
func (v *View) Send(text string) {
	if v.run != nil {
		v.run.send(text)
	}
}

// SendKey sends a key to the program.
func (v *View) SendKey(k tea.KeyMsg) {
	if v.run != nil {
		v.run.key(k)
	}
}

// Paste sends text to the program as what's pasted. Programs that tell the two apart don't run
// each line of it, for example.
func (v *View) Paste(text string) {
	if v.run != nil {
		v.run.paste(text)
	}
}

// Capture gives the keyboard to the program: while the view has focus, it gets all keys but
// those of [KeyMap.Release] and the few others that work meanwhile.
func (v *View) Capture() tea.Cmd { return v.capture(true) }

// Release takes the keyboard from the program, so that keys reach what's around it. The view
// then has keys of its own, to scroll and to copy.
func (v *View) Release() tea.Cmd { return v.capture(false) }

func (v *View) capture(on bool) tea.Cmd {
	if v.released == !on {
		return nil
	}
	v.released = !on
	return v.send(CaptureMsg{ID: v.id, Captured: on})
}

// Captured reports whether the program gets the keys that are pressed now.
func (v *View) Captured() bool { return v.Focused() && !v.released && v.Running() }

// CaptureOnFocus sets whether the program gets the keyboard as soon as the view gets the focus.
// It's the default. Without it, that takes a click or the enter key, so that a user who goes
// through the program with the tab key doesn't get stuck.
func (v *View) CaptureOnFocus(on bool) *View {
	v.manual = !on
	if v.manual && !v.Focused() {
		v.released = true
	}
	return v
}

// CopyOnSelect sets whether text is copied as soon as it's been selected. It's the default,
// because while the program has the keyboard, there may be no key for it.
func (v *View) CopyOnSelect(on bool) *View { v.noSelect = !on; return v }

// ShareClipboard sets whether the program can copy text for the user (OSC 52). It's the
// default, but only works while the view has the focus. Otherwise, there's a [ClipboardMsg].
// It can never read what the user copied.
func (v *View) ShareClipboard(on bool) *View { v.noShare = !on; return v }

// Scroll scrolls up by some rows, or down if it's negative.
func (v *View) Scroll(rows int) *View {
	if v.run != nil {
		v.run.scroll(rows)
	}
	return v
}

// ScrollTo puts a row of the history at the top. The one after the last is the first of the
// screen, where the view follows what the program writes.
func (v *View) ScrollTo(row int) *View {
	if v.run != nil {
		v.run.scrollTo(row)
	}
	return v
}

// Rang reports whether the bell rang while the view had no focus. It's over once it has.
func (v *View) Rang() bool { return v.rang }

// Styles sets how the view looks, whatever the theme. It replaces the styles of its
// [View.Look].
func (v *View) Styles(s Styles) *View { v.styles.Set(s); return v }

// StylesFunc sets fn to return the view's styles for the theme and the layer it's drawn on
// (see [bloom.Context.Theme]). fn runs each time the view is drawn. If the styles are slow
// to make, keep them until what they're made from changes.
func (v *View) StylesFunc(fn func(sc style.Scope) Styles) *View { v.styles.Func(fn); return v }

// KeyMap sets the keys the view handles while it has focus.
func (v *View) KeyMap(km KeyMap) *View { v.keys.Set(km); return v }

// Rebind has the view look its keys up in lk by their IDs, for example in the user's keymap.
func (v *View) Rebind(lk key.Lookup) *View { v.keys.Use(lk); return v }

// Keys sets the program's own handlers on the view's node, after the view's own. They come
// before the program in the terminal, so they also work while that has the keyboard.
func (v *View) Keys(hs ...key.Handler) *View { v.extra = hs; return v }

// OnCopy sets fn to copy text, in place of [tea.SetClipboard].
func (v *View) OnCopy(fn func(text string) tea.Cmd) *View { v.onCopy = fn; return v }

// Focus gives the view focus, so that it handles keys.
func (v *View) Focus() tea.Cmd { v.focused = true; return nil }

// Blur takes the focus from the view.
func (v *View) Blur() { v.focused = false }

// Focused reports whether the view has focus.
func (v *View) Focused() bool {
	if v.focus != nil {
		return v.focus.Is(v.id)
	}
	return v.focused
}

// FocusFrom makes the view take its focus from f, the model's focus. It's then focused while
// f has its ID, and with [bloom.WithFocus], tab and a click can focus it. Without it, the
// view keeps its own focus.
func (v *View) FocusFrom(f *bloom.Focus) *View { v.focus = f; return v }
