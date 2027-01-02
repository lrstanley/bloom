// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// View shows a [Sheet], and lets the user change it. Make one with [New].
type View struct {
	id     bloom.ID
	sheet  *Sheet
	keys   key.Keys[KeyMap]
	lookup key.Lookup
	typed  *KeyMap // keys without those that type text, or nil until they're needed
	styles styled.Styles[Styles]
	extra  []key.Handler

	// What's shown.
	title, info  string
	look         Look
	boxed        bool
	cols, rows   int // how large the grid is at least
	frozen       Ref // how many columns and rows are
	format       func(at Ref, n float64) string
	tone         func(at Ref, v Value) style.Tone
	widths       map[int]int // those that were set
	fitted       fitted
	noBar        bool
	noStatus     bool
	noTitle      bool
	noScrollbar  bool
	readOnly     bool
	noTypeToEdit bool

	// at is the cell with the cursor. All from anchor to there are selected. With keep set,
	// moving the cursor doesn't end that.
	at, anchor Ref
	keep       bool
	stats      struct {
		Stats

		version uint64
		of      Range
	}

	edit *edit
	past history
	clip clipboard

	press press
	hover struct {
		on   bool
		x, y int
	}

	onMove   func(MoveMsg) tea.Cmd
	onChange func(ChangeMsg) tea.Cmd
	onCopy   func(string) tea.Cmd
	onPaste  func() tea.Cmd

	focused bool
	focus   *bloom.Focus

	drawn drawn
}

// MoveMsg is sent when the user moves the cursor, or selects other cells, unless
// [View.OnMove] is set.
type MoveMsg struct {
	// ID is the view's ID, and At the cell with the cursor.
	ID bloom.ID
	At Ref
	// Selection is what's selected, which is only the cursor's cell unless there's more.
	Selection Range
}

// ChangeMsg is sent when the user changes cells, unless [View.OnChange] is set. They're already
// changed in the [Sheet].
type ChangeMsg struct {
	// ID is the view's ID.
	ID bloom.ID
	// Range has all cells that were changed. It can have others too.
	Range Range
}

// Look is how the cells are told apart.
type Look uint8

const (
	// Ruled has lines between the columns, and one under the letters.
	Ruled Look = iota
	// Zebra shades every other row.
	Zebra
	// Borderless has neither, and the letters are underlined.
	Borderless
)

// The size of the grid by default.
const defaultCols, defaultRows = 26, 100

// New returns a view of a sheet, with the default styles and keys. It starts focused. With nil,
// the sheet is a new one.
func New(s *Sheet) *View {
	if s == nil {
		s = NewSheet()
	}
	v := &View{
		sheet: s, keys: key.NewKeys(DefaultKeyMap()), cols: defaultCols, rows: defaultRows, widths: map[int]int{},
		onCopy: tea.SetClipboard, onPaste: func() tea.Cmd { return tea.ReadClipboard }, focused: true,
	}
	v.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, v.look) }).Finish(func(s Styles, sc style.Scope) Styles {
		if v.boxed {
			s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
			s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground()
		}
		return s
	})
	return v.Format(nil).SetID(bloom.NewID("spreadsheet"))
}

// ID returns the view's ID, which is the ID of its node in the frame.
func (v *View) ID() bloom.ID { return v.id }

// SetID sets the view's ID, in place of the one [New] made. Use it to give the view an ID the
// program knows, for example to focus it with [bloom.Focus].
func (v *View) SetID(id bloom.ID) *View { v.id = id; return v }

// Sheet returns the sheet that's shown. The program can change it at any time. Undoing only
// undoes what the user did.
func (v *View) Sheet() *Sheet { return v.sheet }

// SetSheet shows another sheet, from its first cell. It ends an edit, and what was done before
// can't be undone.
func (v *View) SetSheet(s *Sheet) *View {
	v.CancelEdit()
	v.sheet, v.past, v.fitted, v.stats.version = s, history{}, fitted{}, 0
	v.drawn.top, v.drawn.left = 0, 0
	return v.Go(Ref{})
}

// Cursor returns the cell with the cursor.
func (v *View) Cursor() Ref { return v.at }

// Go moves the cursor to a cell, scrolls to it, and ends the selection.
func (v *View) Go(at Ref) *View {
	v.at, v.keep = v.clamp(at), false
	v.anchor, v.drawn.follow = v.at, true
	return v
}

// Select selects a range, with the cursor in its last cell, and scrolls there.
func (v *View) Select(r Range) *View {
	v.Go(r.To)
	v.anchor = v.clamp(r.From)
	return v
}

// Selection returns what's selected, which is at least the cell with the cursor.
func (v *View) Selection() Range { return span(v.anchor, v.at) }

// Stats returns the sum of what's selected, and the like, for a program that has a status line
// of its own.
func (v *View) Stats() Stats {
	r := v.Selection()
	if v.stats.version != v.sheet.version || v.stats.of != r {
		v.stats.Stats, v.stats.version, v.stats.of = v.sheet.Stats(r), v.sheet.version, r
	}
	return v.stats.Stats
}

// size returns how large the grid is.
func (v *View) size() (cols, rows int) {
	cols, rows = v.sheet.Size()
	return max(cols, v.cols), max(rows, v.rows)
}

// clamp returns the cell of the grid nearest to at.
func (v *View) clamp(at Ref) Ref {
	cols, rows := v.size()
	return Ref{max(min(at.Col, cols-1), 0), max(min(at.Row, rows-1), 0)}
}

// Size sets how many columns and rows there are to move to. The default is 26 by 100. If the
// sheet has more, all of them are shown.
func (v *View) Size(cols, rows int) *View {
	v.cols, v.rows = min(max(cols, 1), maxCols), min(max(rows, 1), maxRows)
	return v
}

// Freeze sets how many of the first columns and rows stay in sight while the others scroll, such as
// 1 and 1 for a sheet with titles. They scroll like the others where there's too little room.
func (v *View) Freeze(cols, rows int) *View { v.frozen = Ref{max(cols, 0), max(rows, 0)}; return v }

// Width sets how wide a column is, without the space around its text. With 0, it's as wide as what's
// in it, within limits. Dragging the edge of a column does the same.
func (v *View) Width(col, width int) *View {
	if width <= 0 {
		delete(v.widths, col)
	} else {
		v.widths[col] = width
	}
	return v
}

// Format sets fn to write the numbers, for example by column. [Decimals] makes one. The default is
// as many digits as a number needs, up to 10. Formulas use the number as it is.
func (v *View) Format(fn func(at Ref, n float64) string) *View {
	if fn == nil {
		fn = Decimals(-1, "")
	}
	v.format, v.fitted = fn, fitted{}
	return v
}

// Tone sets fn to give cells a color, such as those over a limit. With [style.Neutral], a cell has the
// color that it has without fn. That's the one of [Styles.Negative] for a number below zero.
func (v *View) Tone(fn func(at Ref, v Value) style.Tone) *View { v.tone = fn; return v }

// Title sets the view's title, such as the name of the file. It goes on the top border of a
// view in a box, and otherwise on a line above the cells.
func (v *View) Title(s string) *View { v.title = s; return v }

// Info sets the text at the other end of the title's line.
func (v *View) Info(s string) *View { v.info = s; return v }

// HideTitle sets whether the title and the info are left out.
func (v *View) HideTitle(hide bool) *View { v.noTitle = hide; return v }

// Look sets how the cells are told apart. The default is [Ruled].
func (v *View) Look(l Look) *View { v.look = l; v.styles.Reset(); return v }

// Boxed sets whether the view is in a box, with its title, its status and its scrollbar on
// the border.
func (v *View) Boxed(on bool) *View { v.boxed = on; v.styles.Refresh(); return v }

// HideBar sets whether the formula bar is left out. It's the line above the cells that says what the one
// with the cursor holds.
func (v *View) HideBar(hide bool) *View { v.noBar = hide; return v }

// HideStatus sets whether the status is left out. It's the line under the cells with the sum and the
// average of what's selected, and what's wrong with a formula.
func (v *View) HideStatus(hide bool) *View { v.noStatus = hide; return v }

// HideScrollbar sets whether the scrollbar is left out.
func (v *View) HideScrollbar(hide bool) *View { v.noScrollbar = hide; return v }

// ReadOnly sets whether the user can't change any cells. An edit in progress is canceled.
func (v *View) ReadOnly(on bool) *View {
	v.readOnly = on
	if on {
		v.CancelEdit()
	}
	return v
}

// TypeToEdit sets whether typing starts an edit that replaces what's in the cell, as in most
// spreadsheets. It's on by default. If it's off, or the view is [View.ReadOnly], letters are keys: those of
// vi move the cursor, and the program's own work too while the view has focus.
func (v *View) TypeToEdit(on bool) *View { v.noTypeToEdit = !on; return v }

// Styles sets how the view looks, whatever the theme. It replaces the styles of its
// [View.Look].
func (v *View) Styles(s Styles) *View { v.styles.Set(s); return v }

// StylesFunc sets fn to return the view's styles for the theme and the layer it's drawn on
// (see [bloom.Context.Theme]). fn runs each time the view is drawn. If the styles are slow
// to make, keep them until what they're made from changes.
func (v *View) StylesFunc(fn func(sc style.Scope) Styles) *View { v.styles.Func(fn); return v }

// KeyMap sets the keys the view handles while it has focus.
func (v *View) KeyMap(km KeyMap) *View { v.keys.Set(km); v.typed = nil; return v }

// Rebind has the view look its keys up in lk by their IDs, for example in the user's keymap.
func (v *View) Rebind(lk key.Lookup) *View {
	v.keys.Use(lk)
	v.lookup, v.typed = lk, nil
	if v.edit != nil {
		v.edit.in.Rebind(lk)
	}
	return v
}

// Keys sets the program's own handlers on the view's node, after the view's own.
func (v *View) Keys(hs ...key.Handler) *View { v.extra = hs; return v }

// OnMove sets fn to run when the user moves the cursor or selects, in place of a [MoveMsg].
func (v *View) OnMove(fn func(MoveMsg) tea.Cmd) *View { v.onMove = fn; return v }

// OnChange sets fn to run when the user changes cells, in place of a [ChangeMsg].
func (v *View) OnChange(fn func(ChangeMsg) tea.Cmd) *View { v.onChange = fn; return v }

// OnCopy sets fn to copy text, in place of [tea.SetClipboard].
func (v *View) OnCopy(fn func(text string) tea.Cmd) *View { v.onCopy = fn; return v }

// OnPaste sets how the paste key gets what's on the clipboard. fn returns a command whose message
// is a [tea.ClipboardMsg] or a [tea.PasteMsg]. The default asks the terminal. Many don't answer,
// and then the view pastes what was last copied in it. Nil has it always do so.
func (v *View) OnPaste(fn func() tea.Cmd) *View { v.onPaste = fn; return v }

// Focus gives the view focus, so that it handles keys.
func (v *View) Focus() tea.Cmd {
	v.focused = true
	if v.edit != nil {
		return v.edit.in.Focus()
	}
	return nil
}

// Blur takes the focus from the view. An edit in progress goes on once it's back.
func (v *View) Blur() {
	v.focused = false
	if v.edit != nil {
		v.edit.in.Blur()
	}
}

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
