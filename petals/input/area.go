// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/recall"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The default smallest and largest number of rows of an [Area].
const (
	defaultMinRows = 3
	defaultMaxRows = 10
)

// Area is a field for multi-line plain text. It grows with what's typed into
// it up to its largest number of rows, and then scrolls. Make one with
// [NewArea].
type Area struct {
	field

	keys   key.Keys[AreaKeyMap]
	styles styled.Styles[Styles]

	minRows, maxRows int
	wrap             bloom.WrapMode
	numbers          bool
	promptWidth      int
	promptText       string // what Prompt set, or "" after PromptFunc
	prompt           func(row bloom.GutterRow) string
	noScrollbars     bool
}

// NewArea returns an empty text area with the default styles and keys. It
// starts focused, grows from 3 rows to 10, and wraps its lines at words.
func NewArea() *Area {
	m := &Area{
		field:   newField("area", textedit.New().Multiline(true)),
		keys:    key.NewKeys(DefaultAreaKeyMap()),
		minRows: defaultMinRows,
		maxRows: defaultMaxRows,
		wrap:    bloom.WrapWords,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// TextID returns the ID of the viewport inside the field that the text is
// drawn in. Use it, for example, for a [bloom.ScrollbarOf] drawn outside the
// input.
func (m *Area) TextID() bloom.ID { return m.textID() }

// SetID sets the area's ID, replacing the one [NewArea] made. Use it to give
// the area an ID that the program can focus with [bloom.Focus].
func (m *Area) SetID(id bloom.ID) *Area { m.id = id; return m }

// Editor returns the model of the text being edited. Use it to move the
// caret, to select, and to set how cutting and pasting reach the clipboard.
func (m *Area) Editor() *textedit.Model { return m.ed }

// Look sets how the area's field is framed. The default is [Inset].
func (m *Area) Look(l Look) *Area { m.look = l; m.styles.Reset(); return m }

// Styles sets how the area looks, whatever the theme. It replaces the styles
// made from [Area.Look].
func (m *Area) Styles(s Styles) *Area { m.styles.Set(s); return m }

// StylesFunc sets fn to return the area's styles for the theme and the layer
// it's drawn on (see [bloom.Context.Theme]). They replace the styles made
// from [Area.Look].
//
// fn runs each time the area is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Area) StylesFunc(fn func(sc style.Scope) Styles) *Area { m.styles.Func(fn); return m }

// KeyMap sets the keys the area handles.
func (m *Area) KeyMap(km AreaKeyMap) *Area {
	m.keys.Set(km)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// Rebind has the area look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Area) Rebind(lk key.Lookup) *Area {
	m.keys.Use(lk)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// km returns the keys in effect. If the key lookup changed them, it first
// passes the editing keys on to the editor.
func (m *Area) km() *AreaKeyMap {
	if m.keys.Sync() {
		m.ed.KeyMap(m.keys.Get().Edit)
	}
	return m.keys.Get()
}

// Label sets the area's label. It goes on the top edge of a field with a top
// border, as in the [Boxed] look, and otherwise above the field.
func (m *Area) Label(s string) *Area { m.label = s; return m }

// FoldPastes has a paste of more than lines lines, or more than chars
// characters, become a chip instead of filling the area. A chip is a label such
// as "Pasted text · 48 lines". The value still has all of the text pasted, and
// the [textedit.KeyMap] OpenChip key, ctrl+o, turns the chip beside the caret
// back into text.
//
// Zero turns that limit off, and both are off by default. For a prompt, 10
// lines and 1000 characters keep a short snippet readable. For a field of a few
// rows, use about what fits in it.
func (m *Area) FoldPastes(lines, chars int) *Area { m.ed.FoldPastes(lines, chars); return m }

// InsertChip puts c at the caret and replaces the selection, as though the user
// had pasted it, for example for a file they attached. f is the frame on screen.
// It reports whether it did. It doesn't if c's Text doesn't fit in [Area.Limit]
// (see [textedit.Model.InsertChip]). The command is for the [ChangeMsg].
//
// Value has the chip's Text. To find the chips again, for example for the data
// attached to them when the area is submitted, use [textedit.Model.Chips] of
// [Area.Editor].
func (m *Area) InsertChip(c textedit.Chip, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.ed.InsertChip(c) {
		return nil, false
	}
	return m.after(func() *bloom.Frame { return f })(true), true
}

// ShowCaret scrolls the text to have the caret in sight. Use it after moving the
// caret or editing with [Area.Editor], which doesn't scroll. f is the frame on screen.
func (m *Area) ShowCaret(f *bloom.Frame) { m.scroll(f) }

// Marks sets fn to draw parts of the text in styles of their own, for example the
// mentions in a message or what's wrong in an expression. fn returns the function
// that gives the marks of a line, as for [bloom.ViewportNode.Marks]. It makes their
// styles from sc, the theme and the layer the area is drawn on:
//
//	m.msg.Marks(func(sc style.Scope) func(int, string) []bloom.Mark {
//		return bloom.MarkMatches(mention, sc.ToneText(style.Primary))
//	})
//
// The marks are drawn on the field's fill, unless their styles have a fill of their
// own. They only change how the text looks, and not its value. A chip covers the
// marks in it, and a disabled area has none.
//
// Both functions run each time the area is drawn, so they should be quick.
func (m *Area) Marks(fn func(sc style.Scope) func(line int, text string) []bloom.Mark) *Area {
	m.marks = fn
	return m
}

// Placeholder sets the text shown while the area is empty. The text wraps.
func (m *Area) Placeholder(s string) *Area { m.placeholder = s; return m }

// Counter sets whether the area shows how many characters the value has, and
// the limit if [Area.Limit] sets one. A line break counts as one character, and
// a chip as many as its Text has.
// The counter goes on the top edge of a field with a top border, and
// otherwise under the field.
func (m *Area) Counter(on bool) *Area { m.counter = on; return m }

// Limit caps the value at n characters, counted as graphemes. What's typed
// or pasted is cut to fit. Zero, the default, means no limit.
func (m *Area) Limit(n int) *Area { m.ed.Limit(n); return m }

// Rows sets how many rows of text the field shows. It starts with lo rows
// and grows up to hi as lines are added or wrap. Past hi, the text scrolls.
//
// With a hi of zero there is no maximum. The field then takes all the room
// it's given, for example in a [bloom.Fill] slot, and scrolls once the text
// fills it. An area given less room than lo rows is drawn shorter, and
// scrolls.
func (m *Area) Rows(lo, hi int) *Area {
	m.minRows = max(lo, 1)
	m.maxRows = max(hi, 0)
	if m.maxRows > 0 {
		m.maxRows = max(m.maxRows, m.minRows)
	}
	return m
}

// Wrap sets how lines wider than the field are wrapped. They can wrap at
// words, the default, or at any character. With [bloom.WrapNone] they don't
// wrap, and the text scrolls sideways to keep the caret in sight.
func (m *Area) Wrap(mode bloom.WrapMode) *Area { m.wrap = mode; return m }

// HideScrollbar sets whether the area leaves out its scrollbars. One is on
// its right border, or in its last column if it has none. With
// [bloom.WrapNone], another is on its bottom border. When they're hidden,
// the text also uses the last column.
//
// The program can then draw a scrollbar elsewhere with [bloom.ScrollbarOf]
// and [Area.TextID], for example on the border of a box around the area:
//
//	bloom.Box(border, area.HideScrollbar(true)).
//		Edge(bloom.Right, bloom.Stretch, bloom.ScrollbarOf(area.TextID()))
func (m *Area) HideScrollbar(hide bool) *Area { m.noScrollbars = hide; return m }

// WheelStep sets how many rows, or columns when scrolling sideways, one step
// of the mouse wheel scrolls the text. Zero or less, the default, uses the
// Root's [bloom.WithWheelStep], which is 3 unless set.
func (m *Area) WheelStep(rows int) *Area { m.wheel = max(rows, 0); return m }

// LineNumbers sets whether the lines are numbered, in a column on their
// left. The number of the caret's line stands out while the area has focus.
// Rows that continue a wrapped line have no number.
func (m *Area) LineNumbers(on bool) *Area { m.numbers = on; return m }

// Prompt puts s before each row of text, in a column as wide as s. For
// example, "> " marks a quote, and "│ " draws a line down the side. An empty
// s removes the prompt.
func (m *Area) Prompt(s string) *Area {
	m.PromptFunc(ansi.StringWidth(s), func(row bloom.GutterRow) string {
		if row.Line < 0 {
			return ""
		}
		return s
	})
	m.promptText = s // Layout measures it as the terminal does
	return m
}

// PromptFunc puts the result of fn before each row, in a column width cells
// wide. Use it when rows need different prompts, for example one for a
// line's first row and another for the rows it wraps to.
//
// fn is called for each row in sight. For rows below the last line, the
// row's Line is -1. A nil fn or a width of zero removes the prompt.
func (m *Area) PromptFunc(width int, fn func(row bloom.GutterRow) string) *Area {
	if width <= 0 || fn == nil {
		width, fn = 0, nil
	}
	m.promptWidth, m.prompt, m.promptText = width, fn, ""
	return m
}

// Disabled sets whether the area is disabled. A disabled area can't be
// focused or edited.
func (m *Area) Disabled(on bool) *Area { m.disable(on); return m }

// History sets the values that the [AreaKeyMap] Older and Newer keys, up and
// down, bring back. The area adds each value it submits to h. Nil, the
// default, turns the keys off.
//
// Up brings back an older value only from the first row, and down a newer one
// only from the last. Elsewhere, they move the caret. A value is brought back
// with the caret at its end.
//
// Down past the newest value brings back the text from before the first up.
// Until the value is submitted or [Area.SetValue] sets another, edits to an
// older value are kept too, for when the user comes back to it. They don't
// change h.
//
// A value brought back sends a [ChangeMsg], and can't be undone. It's cut to
// [Area.Limit]. The history has only the values, so a value with chips in it
// comes back as text. The chips of the text that wasn't submitted, and those put
// in an older value, are kept.
func (m *Area) History(h *History) *Area { m.past = recall.Of(h); return m }

// Validate sets fn to check the value as it changes. Its error first shows
// under the field when the focus leaves after an edit, or when the value is
// submitted. From then on it's kept up to date as the value changes, until
// the value is valid.
//
// With [Area.Required], a blank value fails before fn runs, so fn sees only
// values that aren't blank. fn runs with each change, so it should be quick.
// For checks that take time, use [Area.SetErr].
func (m *Area) Validate(fn func(value string) error) *Area {
	m.validate = fn
	m.check()
	return m
}

// Required sets whether the area needs a value. While a required area's
// value is blank and it has no chips, its error is [ErrRequired].
func (m *Area) Required(on bool) *Area {
	m.required = on
	m.check()
	return m
}

// SetErr sets the value's error and shows it. Use it for the result of a
// check that takes time. The error lasts until the value next changes, or
// until [Area.SetValue] sets a value. The value is then validated again.
func (m *Area) SetErr(err error) *Area { m.setErr(err); return m }

// OnChange sets fn to run each time the user changes the value. Without it,
// the area sends a [ChangeMsg].
func (m *Area) OnChange(fn func(ChangeMsg) tea.Cmd) *Area { m.onChange = fn; return m }

// OnSubmit sets fn to run when the [AreaKeyMap] Submit key is pressed and
// the value is valid. Without it, the area sends a [SubmitMsg].
func (m *Area) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Area { m.onSubmit = fn; return m }

// Keys sets the program's own handlers on the field's node, after the area's
// own. Calling Keys again replaces them.
//
// The handlers get keys only while the area has focus, and only keys that
// the area doesn't use. Enter and the letters it types don't reach them.
func (m *Area) Keys(hs ...key.Handler) *Area { m.extra = hs; return m }

// Intercept sets handlers on the field's node before the area's own. They
// can take keys that the area would otherwise use, for example enter to send
// a message instead of starting a line. They get keys only while the area
// has focus. Calling Intercept again replaces them.
func (m *Area) Intercept(hs ...key.Handler) *Area { m.first = hs; return m }

// SetValue replaces the value and any chips, puts the caret at its end, scrolls
// to the caret, and clears the undo history. It doesn't send a [ChangeMsg].
func (m *Area) SetValue(s string) *Area {
	m.ed.Reset(s)
	m.past.Reset()
	m.pos = bloom.ViewportEnd
	m.errFor = nil // setting a value drops SetErr's error, even if the value is the same
	m.check()
	return m
}

// FocusFrom has the area take its focus from f, the model's focus. The area
// is focused while f holds its ID. FocusFrom also makes the field's node
// focusable, so [bloom.Root] routes keys to it only while it has focus. With
// [bloom.WithFocus], a click focuses it.
//
// Without FocusFrom, the area keeps its own focus, which only [Area.Focus]
// and [Area.Blur] change.
//
// An area that keeps its own focus may be inside a node that can be focused.
// It's then drawn as focused only while that node, the nearest one around
// it, also has the focus (see [bloom.Context.Focus]).
func (m *Area) FocusFrom(f *bloom.Focus) *Area { m.focus = f; return m }

// Update handles a message while the area has focus, and reports whether it
// used msg. f is the frame on screen, which tells how the area was drawn.
// Pass it every message.
//
// It handles text pasted by the terminal, and the clipboard's text that the
// paste key asked for. It ignores key presses, which reach the area's node
// through [bloom.Root.Update] or [Area.HandleKey].
func (m *Area) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	before := m.ed.Version()
	cmd, used := m.ed.Update(msg)
	if !used {
		return nil, false
	}
	return tea.Batch(cmd, m.after(func() *bloom.Frame { return f })(m.ed.Version() != before)), true
}

// HandleKey handles key press k while the area has focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a
// program that routes keys itself instead of with [bloom.Root.Update].
//
// It handles typing and the keys of the [AreaKeyMap], the way [key.Run]
// does. It leaves keys it doesn't use to the caller, for example tab. A
// binding rebound to a key sequence works only through the Root.
func (m *Area) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f })...)
}

// handlers returns the area's bindings, for its field's node. frame returns
// the frame on screen. The caret moves by the rows of that frame, and is
// kept in sight after each handler runs.
func (m *Area) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	hs := []key.Handler{
		key.Captures(key.CaptureText),
		// Up and down move by the rows that the frame on screen wrapped the text
		// to. This handler gives those rows to the editor before any other handler
		// runs. It doesn't use up the key.
		key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) {
			m.syncRows(frame())
			return nil, false
		}),
	}
	hs = append(hs, m.first...)
	after := m.after(frame)
	hs = append(hs, key.Do(km.Submit, m.submit))
	if m.past.HasHistory() { // without one, help leaves the keys out
		// These come before the editor's bindings of the same keys, which move the
		// caret.
		hs = append(hs,
			key.Do(km.Older, func() tea.Cmd { return m.recallOlder(after) }).When(func() bool {
				return m.onFirstRow(frame()) && m.past.CanGoBack(m.Value())
			}),
			key.Do(km.Newer, func() tea.Cmd { return m.recallNewer(after) }).When(func() bool {
				return m.past.Walking() && m.onLastRow(frame())
			}),
		)
	}
	hs = append(hs, m.ed.Handlers(after)...)
	return append(hs, m.extra...)
}

// syncRows has the editor move the caret up and down by the rows of the text
// in f, and move by pages of one row less than the text's height. Without f,
// the caret moves by lines.
func (m *Area) syncRows(f *bloom.Frame) {
	if f != nil {
		if v, ok := f.Viewport(m.TextID()); ok {
			m.ed.SetRows(v).PageSize(max(v.Rows-1, 1))
			return
		}
	}
	m.ed.SetRows(nil)
}

// onFirstRow reports whether the caret is on the first row of the text in f,
// or without f, on its first line.
func (m *Area) onFirstRow(f *bloom.Frame) bool {
	if f != nil {
		if v, ok := f.Viewport(m.TextID()); ok {
			return v.RowStart(m.ed.Range()).Head == bloom.Pos{}
		}
	}
	return m.ed.Cursor().Line == 0
}

// onLastRow reports whether the caret is on the last row of the text in f, or
// without f, on its last line.
func (m *Area) onLastRow(f *bloom.Frame) bool {
	if f != nil {
		if v, ok := f.Viewport(m.TextID()); ok {
			return v.RowEnd(m.ed.Range()).Head == m.ed.Buffer().End()
		}
	}
	return m.ed.Cursor().Line == m.ed.Len()-1
}

// after returns the function to run after a key or a paste does something.
// It keeps the caret in sight, and if the value changed, runs
// [field.changed].
func (m *Area) after(frame func() *bloom.Frame) func(changed bool) tea.Cmd {
	return func(changed bool) tea.Cmd {
		m.scroll(frame())
		if !changed {
			return nil
		}
		return m.changed()
	}
}
