// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// View shows bytes. Make one with [New].
type View struct {
	id     bloom.ID
	data   []byte
	ranges []Range
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	extra  []key.Handler

	// What's shown.
	title, info string
	look        Look
	format      Format
	group       int
	columns     int
	base        uint64
	boxed       bool
	ruler       bool
	noText      bool
	noTitle     bool
	noScrollbar bool
	empty       bloom.Child

	// at is the byte with the cursor, in pane. With selecting set, the bytes from anchor to
	// there are selected. With keep set, moving the cursor doesn't end that.
	at, anchor      int
	pane            Pane
	selecting, keep bool

	big       bool // the inspector reads numbers as big-endian
	inspect   bool
	inspector *Inspector

	search search
	find   finder

	onMove func(offset int) tea.Cmd
	onCopy func(string) tea.Cmd

	focused bool
	focus   *bloom.Focus

	drawn drawn
}

// MoveMsg is sent when the user moves the cursor to another byte, unless [View.OnMove] is
// set.
type MoveMsg struct {
	// ID is the view's ID, and Offset the index of the byte.
	ID     bloom.ID
	Offset int
}

// Pane is a part of the view that the cursor can be in.
type Pane uint8

const (
	// Digits is the pane with the bytes as numbers.
	Digits Pane = iota
	// Text is the one with the bytes as characters.
	Text
)

// Format is how the bytes are written in the [Digits] pane.
type Format uint8

const (
	// Hex writes a byte as two hexadecimal digits.
	Hex Format = iota
	// Binary writes a byte as eight bits.
	Binary
)

// Look is how the kinds of bytes are told apart.
type Look uint8

const (
	// Plain only dims zeros.
	Plain Look = iota
	// Colored has a color for each kind of byte: letters and signs, spaces, control
	// characters, and those that aren't ASCII.
	Colored
)

// maxColumns is how many bytes are in a row at most by default.
const maxColumns = 32

// New returns a view of data, with the default styles and keys. It starts focused. The view
// doesn't copy the data, which must not change until it's replaced with [View.SetData].
func New(data []byte) *View {
	v := &View{
		keys: key.NewKeys(DefaultKeyMap()), group: 1, columns: maxColumns, onCopy: tea.SetClipboard, focused: true,
	}
	v.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, v.look) }).Finish(func(s Styles, sc style.Scope) Styles {
		if v.boxed {
			s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
			s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground()
		}
		return s
	})
	v.find, v.inspector = newFinder(v), newInspector(v)
	return v.SetID(bloom.NewID("hex")).SetData(data)
}

// ID returns the view's ID, which is the ID of its node in the frame.
func (v *View) ID() bloom.ID { return v.id }

// SetID sets the view's ID, in place of the one [New] made. Use it to give the view an ID
// the program knows, for example to focus it with [bloom.Focus].
func (v *View) SetID(id bloom.ID) *View {
	v.id = id
	v.find.text.SetID(id + "/find")
	return v
}

// SetData replaces the data. The cursor stays at its offset, or if that's gone, goes to the
// last byte. A search goes on in the new data.
func (v *View) SetData(data []byte) *View {
	v.data = data
	v.at, v.anchor = v.clamp(v.at), v.clamp(v.anchor)
	v.search.find(data)
	return v
}

// Data returns the data. It must not be changed.
func (v *View) Data() []byte { return v.data }

// clamp returns the offset of the byte nearest to off.
func (v *View) clamp(off int) int { return max(min(off, len(v.data)-1), 0) }

// Offset returns the index of the byte with the cursor.
func (v *View) Offset() int { return v.at }

// Go moves the cursor to the byte at an offset, scrolls to it, and ends the selection.
func (v *View) Go(offset int) *View {
	v.at, v.selecting, v.keep = v.clamp(offset), false, false
	v.drawn.follow = center
	return v
}

// Select selects the bytes from from up to to, which isn't included, and scrolls to them.
func (v *View) Select(from, to int) *View {
	if from = max(from, 0); from >= min(to, len(v.data)) {
		return v.ClearSelection()
	}
	v.Go(from)
	v.anchor, v.at, v.selecting = from, v.clamp(to-1), true
	return v
}

// ClearSelection ends the selection.
func (v *View) ClearSelection() *View { v.selecting, v.keep = false, false; return v }

// Selection returns the offsets of the first byte that's selected and of the one after the
// last. ok is false if nothing is selected.
func (v *View) Selection() (from, to int, ok bool) {
	if !v.selecting || len(v.data) == 0 {
		return 0, 0, false
	}
	return min(v.anchor, v.at), max(v.anchor, v.at) + 1, true
}

// Pane returns the pane that the cursor is in. Without room for the characters, it's among
// the digits.
func (v *View) Pane() Pane {
	if !v.hasText() {
		return Digits
	}
	return v.pane
}

// SetPane puts the cursor into a pane. Copying copies what that shows, and a search starts
// with looking for that.
func (v *View) SetPane(p Pane) *View { v.pane = p; return v }

// Title sets the view's title, such as the name of the file. It goes on the top border of a
// view in a box, and otherwise on a line above the bytes.
func (v *View) Title(s string) *View { v.title = s; return v }

// Info sets the text at the other end of the title's line. The default is where the cursor
// is, in which range, and how many bytes are selected.
func (v *View) Info(s string) *View { v.info = s; return v }

// HideTitle sets whether the title and the info are left out.
func (v *View) HideTitle(hide bool) *View { v.noTitle = hide; return v }

// Look sets how the kinds of bytes are told apart. The default is [Plain].
func (v *View) Look(l Look) *View { v.look = l; v.styles.Reset(); return v }

// Format sets how the bytes are written. The default is [Hex]. The b key switches it.
func (v *View) Format(f Format) *View { v.format = f; v.drawn.follow = near; return v }

// Group sets how many bytes are written without a space between them: 1, 2, 4 or 8. The
// default is 1. The w key goes through them.
func (v *View) Group(bytes int) *View {
	v.group = 1
	for v.group < min(bytes, perBlock) {
		v.group *= 2
	}
	return v
}

// Columns sets how many bytes a row has at most. The default is 32. If that many don't fit,
// it's the largest power of two that does.
func (v *View) Columns(most int) *View { v.columns = max(most, 1); v.drawn.follow = near; return v }

// Base sets the address of the first byte, for data that's a part of something, such as of
// a process's memory. It's added to the offsets that are shown, and to no others.
func (v *View) Base(address uint64) *View { v.base = address; return v }

// Ruler sets whether a row above the bytes numbers the columns.
func (v *View) Ruler(on bool) *View { v.ruler = on; return v }

// HideText sets whether the pane with the characters is left out. It also is if there's no
// room for it.
func (v *View) HideText(hide bool) *View { v.noText = hide; return v }

// Boxed sets whether the view is in a box, with its title and scrollbar on the border.
func (v *View) Boxed(on bool) *View { v.boxed = on; v.styles.Refresh(); return v }

// Empty sets what's shown if there's no data. The default is a text that says so.
func (v *View) Empty(c bloom.Child) *View { v.empty = c; return v }

// HideScrollbar sets whether the scrollbar is left out.
func (v *View) HideScrollbar(hide bool) *View { v.noScrollbar = hide; return v }

// Inspect sets whether the [Inspector] is beside the bytes, if there's room. The i key
// switches it.
func (v *View) Inspect(on bool) *View { v.inspect = on; return v }

// Inspector returns the view's inspector, to change what it shows, or to place it somewhere
// else in the program. Don't also turn on [View.Inspect] then, and leave the key hex.inspect
// out of the [KeyMap].
func (v *View) Inspector() *Inspector { return v.inspector }

// BigEndian sets whether the inspector reads numbers with their highest byte first. By
// default, the lowest is. The e key switches it.
func (v *View) BigEndian(on bool) *View { v.big = on; return v }

// IsBigEndian reports whether the inspector reads numbers with their highest byte first.
func (v *View) IsBigEndian() bool { return v.big }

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
func (v *View) Rebind(lk key.Lookup) *View {
	v.keys.Use(lk)
	v.find.keys.Use(lk)
	v.find.text.Rebind(lk)
	return v
}

// Keys sets the program's own handlers on the view's node, after the view's own.
func (v *View) Keys(hs ...key.Handler) *View { v.extra = hs; return v }

// OnMove sets fn to run when the user moves the cursor, in place of a [MoveMsg].
func (v *View) OnMove(fn func(offset int) tea.Cmd) *View { v.onMove = fn; return v }

// OnCopy sets fn to copy text, in place of [tea.SetClipboard].
func (v *View) OnCopy(fn func(text string) tea.Cmd) *View { v.onCopy = fn; return v }

// Focus gives the view focus, so that it handles keys.
func (v *View) Focus() tea.Cmd { v.focused = true; v.focusFind(); return nil }

// Blur takes the focus from the view.
func (v *View) Blur() { v.focused = false; v.focusFind() }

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
