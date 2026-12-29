// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// TagsChangeMsg is sent when the user adds, edits or removes a tag of a [Tags].
// One with [Tags.OnChange] set passes it to that function instead.
type TagsChangeMsg struct {
	// ID is the ID of the Tags, and Value its tags.
	ID    bloom.ID
	Value []string
}

// TagsSubmitMsg is sent when the user submits a [Tags] whose tags are valid.
// One with [Tags.OnSubmit] set passes it to that function instead.
type TagsSubmitMsg struct {
	// ID is the ID of the Tags, and Value its tags.
	ID    bloom.ID
	Value []string
}

// tag is one of the values of a [Tags].
type tag struct {
	text string
	err  error // what the program's check finds wrong with it, or nil
	chip *feedback.Tag
}

// Tags is a field for several values, which shows each as a tag that can be
// removed. A tag is typed, or picked from the options that a menu suggests. Make
// one with [NewTags].
type Tags struct {
	combo *Combo[string] // the text being typed, and the menu
	tags  []*tag

	// at is where among the tags the input is, and what's typed goes. That's
	// after them, except while a tag is edited in its place. editing is the text
	// that tag had, or empty if none is edited. It isn't among tags meanwhile.
	at      int
	editing string
	sel     int // the tag that the keys act on, or -1 for none

	label, placeholder string
	max                int
	counter, required  bool
	separators         string

	validate func(tag string) error
	given    error // from SetErr, until the tags change
	// shown is set once the tags were checked, or the focus left after an edit,
	// and any error then shows. touched is set by an edit, and the error of
	// a tag then shows.
	shown, touched bool
	notice         string // why a tag wasn't added, until the next key

	styles styled.Styles[TagsStyles]
	look   Look
	drawn  TagsStyles // the styles of the layout drawn last
	keys   key.Keys[TagsKeyMap]
	focus  *bloom.Focus

	onChange func(TagsChangeMsg) tea.Cmd
	onSubmit func(TagsSubmitMsg) tea.Cmd
}

// NewTags returns an empty field for tags, with the default styles and keys. Its
// menu suggests opts, and any other tag can be typed too (see [Tags.Strict]). An
// option's label is what the menu shows, and its value is the tag. The field
// starts focused.
func NewTags(opts ...Option[string]) *Tags {
	m := &Tags{sel: -1, separators: ",", keys: key.NewKeys(DefaultTagsKeyMap())}
	m.styles = styled.New(func(sc style.Scope) TagsStyles { return TagsStylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	c := NewCombo(opts...).Strict(false).OnChange(m.picked)
	c.skip, c.locked, c.settle, c.sparse = m.has, m.full, m.settle, true
	c.in.OnChange(func(msg input.ChangeMsg) tea.Cmd {
		m.touched, m.sel, m.notice = true, -1, ""
		return c.edited(msg)
	}).OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.submit() })
	m.combo = c
	return m.SetID(bloom.NewID("tags"))
}

// ID returns the ID of the field's text input, which takes the focus.
func (m *Tags) ID() bloom.ID { return m.combo.ID() }

// SetID sets the ID, in place of the one [NewTags] made. Use it to give the
// field an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Tags) SetID(id bloom.ID) *Tags {
	m.combo.SetID(id)
	m.combo.menu.Anchor(m.fieldID())
	return m
}

// fieldID returns the ID of the box around the tags and the input.
func (m *Tags) fieldID() bloom.ID { return m.ID().Sub("field") }

// Combo returns the combo that the tags are typed in and suggested by. Use it
// for what Tags doesn't set itself, for example [Combo.Load], [Combo.Recent] or
// [Combo.Matcher], and through [Combo.Input] for a limit on the characters of
// a tag. Don't set its value, styles, keys, focus or OnChange, or its input's
// OnChange and OnSubmit, because the tags use them.
func (m *Tags) Combo() *Combo[string] { return m.combo }

// SetOptions replaces the options that the menu suggests. It leaves out those
// that are among the tags already.
func (m *Tags) SetOptions(opts ...Option[string]) *Tags { m.combo.SetOptions(opts...); return m }

// Label sets the field's label. It's drawn on the field's top border if the look
// has one, or else before the field.
func (m *Tags) Label(s string) *Tags { m.label = s; return m }

// Placeholder sets the text shown while there are no tags and nothing is typed.
func (m *Tags) Placeholder(s string) *Tags { m.placeholder = s; m.sync(); return m }

// Max sets how many tags there can be. Once there are that many, nothing more
// can be typed until one is removed. Zero, the default, means no limit.
func (m *Tags) Max(n int) *Tags { m.max = max(n, 0); m.sync(); return m }

// Counter sets whether the field shows how many tags there are, and the most
// there can be if [Tags.Max] sets that. It goes on the field's top border if the
// look has one, or else at its end.
func (m *Tags) Counter(on bool) *Tags { m.counter = on; return m }

// Separators sets the characters that end a tag as it's typed, and that pasted
// text is split at, for example ", " for commas and spaces. The default is ",".
// Pasted text is split at line breaks too, whatever s is.
func (m *Tags) Separators(s string) *Tags { m.separators = s; return m }

// Strict sets whether only the options can be tags. It's off by default, and any
// text can be one. In a strict field, enter picks the suggestion under the
// cursor, and text that no option has as its label isn't added.
func (m *Tags) Strict(on bool) *Tags { m.combo.Strict(on); return m }

// Validate sets fn to check each tag. A tag that it returns an error for is kept,
// and is drawn as invalid. The error shows under the field, and submitting waits
// until the tag is edited or removed.
//
// fn runs when a tag is added, so it should be quick. For a check that takes
// time, use [Tags.SetErr].
func (m *Tags) Validate(fn func(tag string) error) *Tags {
	m.validate = fn
	for _, t := range m.tags {
		m.check(t)
	}
	return m
}

func (m *Tags) check(t *tag) {
	t.err = nil
	if m.validate != nil {
		t.err = m.validate(t.text)
	}
}

// Required makes the field invalid while it has no tags, with the error
// [ErrRequired].
func (m *Tags) Required(on bool) *Tags { m.required = on; return m }

// IsRequired reports whether the field needs a tag.
func (m *Tags) IsRequired() bool { return m.required }

// Err returns what's wrong with the tags, whether or not it shows yet. For a tag
// that [Tags.Validate] turns away, that's its error with the tag before it.
func (m *Tags) Err() error {
	switch {
	case m.given != nil:
		return m.given
	case m.required && len(m.tags) == 0:
		return ErrRequired
	}
	for _, t := range m.tags {
		if t.err != nil {
			return fmt.Errorf("%q: %w", t.text, t.err)
		}
	}
	return nil
}

// SetErr sets an error for the tags and shows it, for example the result of
// a check that takes time. It lasts until the tags change.
func (m *Tags) SetErr(err error) *Tags { m.given = err; return m }

// Check returns the field's error, if it has one. From then on, the field shows
// its error whenever it has one. Call it when a form is submitted, for example.
func (m *Tags) Check() error {
	m.shown = true
	return m.Err()
}

// ShowsErr reports whether the field shows its error now. That's once
// [Tags.Check] was called, or the focus left after an edit. The error of a tag
// shows as soon as the user has added it.
func (m *Tags) ShowsErr() bool {
	switch {
	case m.Err() == nil:
		return false
	case m.given != nil:
		return true
	case len(m.tags) == 0:
		return m.shown && m.editing == "" // the only tag may be back in a moment
	}
	return m.shown || m.touched
}

// HideErr hides the error, as before the first edit, and drops one from
// [Tags.SetErr]. Use it to start over, for example when a form is reset.
func (m *Tags) HideErr() { m.shown, m.touched, m.given = false, false, nil }

// Disabled stops the field from taking focus, and dims it. Its tags can't be
// removed then.
func (m *Tags) Disabled(on bool) *Tags {
	m.combo.Disabled(on)
	if on {
		m.sel, m.notice = -1, ""
	}
	return m
}

// IsDisabled reports whether the field is disabled.
func (m *Tags) IsDisabled() bool { return m.combo.IsDisabled() }

// Look sets how the field is framed. The default is [Inset].
func (m *Tags) Look(l Look) *Tags { m.look = l; m.styles.Reset(); return m }

// Styles sets how the field looks, whatever the theme. It replaces the styles of
// its [Tags.Look].
func (m *Tags) Styles(s TagsStyles) *Tags { m.styles.Set(s); return m }

// StylesFunc sets fn to return the field's styles, in place of those of its
// [Tags.Look]. fn runs each time the field is drawn, with the scope of the theme
// and the layer it's drawn on (see [bloom.Context.Theme]).
func (m *Tags) StylesFunc(fn func(sc style.Scope) TagsStyles) *Tags { m.styles.Func(fn); return m }

// KeyMap sets the keys of the tags. The combo's [ComboKeyMap] and the input's
// [input.TextKeyMap] are set through [Tags.Combo].
func (m *Tags) KeyMap(km TagsKeyMap) *Tags { m.keys.Set(km); return m }

// Rebind makes the field look up its keys by ID in lk, for example in the user's
// keymap. This covers those of its combo and its text input too.
func (m *Tags) Rebind(lk key.Lookup) *Tags {
	m.keys.Use(lk)
	m.combo.Rebind(lk)
	return m
}

func (m *Tags) km() *TagsKeyMap { m.keys.Sync(); return m.keys.Get() }

// OnChange sets fn to run when the user adds, edits or removes a tag. Without it,
// the field sends a [TagsChangeMsg]. A tag that's being edited isn't in the value
// until the edit ends, so fn runs for both.
func (m *Tags) OnChange(fn func(TagsChangeMsg) tea.Cmd) *Tags { m.onChange = fn; return m }

// OnSubmit sets fn to run when the user presses enter with nothing typed, and the
// tags are valid. Without it, the field sends a [TagsSubmitMsg].
func (m *Tags) OnSubmit(fn func(TagsSubmitMsg) tea.Cmd) *Tags { m.onSubmit = fn; return m }

// FocusFrom makes the field take its focus from f, the model's focus. It's then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can
// focus it. What's typed becomes a tag when the focus leaves.
//
// Without FocusFrom, the field keeps its own focus, which only [Tags.Focus],
// [Tags.Blur] and a mouse press on it change.
func (m *Tags) FocusFrom(f *bloom.Focus) *Tags {
	m.focus = f
	m.combo.FocusFrom(f)
	return m
}

// Focus focuses the field, unless it's disabled.
func (m *Tags) Focus() tea.Cmd { return m.combo.Focus() }

// Blur takes the focus from the field, closes its menu, and makes a tag of what's
// typed.
func (m *Tags) Blur() tea.Cmd { return m.combo.Blur() }

// Focused reports whether the field has focus.
func (m *Tags) Focused() bool { return m.combo.Focused() }

// IsOpen reports whether the menu is open.
func (m *Tags) IsOpen() bool { return m.combo.IsOpen() }

// Value returns the tags, or nil if there are none. What's being typed isn't one
// yet, and neither is a tag that's being edited.
func (m *Tags) Value() []string {
	var out []string
	for _, t := range m.tags {
		out = append(out, t.text)
	}
	return out
}

// Text returns what's being typed.
func (m *Tags) Text() string { return m.combo.Text() }

// SetValue replaces the tags, and drops what's typed. It leaves out blank ones
// and duplicates, but takes any others, even more than [Tags.Max]. It doesn't run
// [Tags.OnChange].
func (m *Tags) SetValue(tags []string) *Tags {
	m.tags, m.at, m.editing, m.given = nil, 0, "", nil
	for _, s := range tags {
		// The input would drop line breaks, for example.
		if s = strings.TrimSpace(textedit.New().Reset(s).Value()); s != "" && !m.has(s) {
			m.insert(s)
		}
	}
	m.rest("")
	m.sel, m.notice = -1, ""
	return m
}

// Clear removes every tag, and drops what's typed. It doesn't run
// [Tags.OnChange].
func (m *Tags) Clear() *Tags { return m.SetValue(nil) }

// has reports whether s is among the tags, ignoring case.
func (m *Tags) has(s string) bool {
	return slices.ContainsFunc(m.tags, func(t *tag) bool { return strings.EqualFold(t.text, s) })
}

// full reports whether there's no room for another tag. There always is for one
// being edited, because it goes back where it was.
func (m *Tags) full() bool { return m.max > 0 && len(m.tags) >= m.max && m.editing == "" }

// blocked reports whether nothing can be typed, because there are as many tags
// as there can be.
func (m *Tags) blocked() bool { return m.full() && m.Text() == "" }

func (m *Tags) block() {
	m.sel, m.notice = -1, "no more than "+strconv.Itoa(m.max)
}

// insert puts a tag with text s where the input is, in place of the one being
// edited.
func (m *Tags) insert(s string) {
	m.editing = ""
	t := &tag{text: s}
	t.chip = feedback.NewTag(s).
		StylesFunc(func(style.Scope) feedback.TagStyles { return *m.face(t) }).
		OnRemove(func() tea.Cmd {
			if m.IsDisabled() {
				return nil
			}
			return tea.Batch(m.Focus(), m.remove(slices.Index(m.tags, t)))
		})
	m.check(t)
	m.tags = slices.Insert(m.tags, m.at, t)
	m.at++
}

// add adds the tag s, unless there's one already or no room for it.
func (m *Tags) add(s string) {
	switch {
	case m.has(s):
		m.notice = strconv.Quote(s) + " is already added"
	case m.full():
		m.block()
	default:
		m.insert(s)
	}
}

// take adds what's typed as a tag. Text that is the label of an option adds that
// option. Without any text, a tag being edited is gone. It reports false if the
// text should stay in the input: the field is strict and no option has that
// label, or a tag is being edited and can't become that.
func (m *Tags) take(s string) bool {
	s = strings.TrimSpace(s)
	switch o, _, ok := m.combo.exact(s); {
	case s == "":
		m.editing = ""
		return true
	case s == m.editing: // unchanged, so it's fine even if no option has it as its label
	case ok:
		s = o.Value
	case m.combo.strict:
		m.notice = strconv.Quote(s) + " isn't one of the options"
		return false
	}
	m.add(s)
	return m.editing == ""
}

// rest leaves s in the input, with the caret before it, and closes the menu. A tag
// still being edited goes back as it was. If s is empty, the input goes back to
// after the tags.
func (m *Tags) rest(s string) tea.Cmd {
	if m.editing != "" {
		m.insert(m.editing)
	}
	if s == "" {
		m.at = len(m.tags)
	}
	m.typed(s)
	m.combo.in.Editor().SetCursor(textedit.Pos{}, false)
	m.sync()
	return m.combo.menu.Close()
}

// typed puts s in the input as though it was typed.
func (m *Tags) typed(s string) {
	m.combo.drop(s)
	m.combo.filtering = s != ""
}

// sync brings the input and the menu in line with the tags.
func (m *Tags) sync() {
	placeholder := m.placeholder
	if len(m.tags) > 0 || m.editing != "" {
		placeholder = ""
	}
	m.combo.in.Placeholder(placeholder)
	m.combo.rebuild()
}

// change runs fn, which can change the tags for the user, and sends them if it
// did.
func (m *Tags) change(fn func() tea.Cmd) tea.Cmd {
	before := m.Value()
	m.sel, m.notice = -1, ""
	cmd := fn()
	after := m.Value()
	if slices.Equal(before, after) {
		return cmd
	}
	m.touched, m.given = true, nil
	msg := TagsChangeMsg{ID: m.ID(), Value: after}
	if m.onChange != nil {
		return tea.Batch(cmd, m.onChange(msg))
	}
	return tea.Batch(cmd, func() tea.Msg { return msg })
}

// picked adds the option that the user picked from the menu.
func (m *Tags) picked(msg ChangeMsg[string]) tea.Cmd {
	return m.change(func() tea.Cmd {
		if msg.Value != "" {
			m.add(msg.Value)
		} else {
			m.take(msg.Text)
		}
		return m.rest("")
	})
}

// commit makes a tag of what's typed.
func (m *Tags) commit() tea.Cmd {
	return m.change(func() tea.Cmd {
		if !m.take(m.Text()) {
			return nil
		}
		return m.rest("")
	})
}

// separate makes a tag of what's before the caret, after a separator was typed
// there. What's after the caret stays in the input.
func (m *Tags) separate() tea.Cmd {
	before, after := m.around()
	if strings.TrimSpace(before) == "" {
		return nil
	}
	return m.change(func() tea.Cmd {
		if !m.take(before) {
			return nil
		}
		return m.rest(strings.TrimSpace(after))
	})
}

// around returns what's typed before and after the selection, which is empty if
// it's only a caret.
func (m *Tags) around() (before, after string) {
	from, to, _ := m.combo.in.Editor().Selection()
	return m.Text()[:from.Col], m.Text()[to.Col:]
}

// settle makes a tag of what's typed once the focus has left. What can't be a tag
// is dropped, and a tag that was being edited is then back as it was.
func (m *Tags) settle() tea.Cmd {
	cmd := m.change(func() tea.Cmd {
		m.take(m.Text())
		return m.rest("")
	})
	m.notice, m.shown = "", m.shown || m.touched
	return cmd
}

// remove removes tag i. The tag after it is then selected if i was.
func (m *Tags) remove(i int) tea.Cmd {
	if i < 0 || i >= len(m.tags) {
		return nil
	}
	sel := m.sel
	cmd := m.change(func() tea.Cmd { m.cut(i); m.sync(); return nil })
	if sel == i && i < len(m.tags) {
		m.sel = i
	}
	return cmd
}

// cut takes tag i out.
func (m *Tags) cut(i int) {
	m.tags = slices.Delete(m.tags, i, i+1)
	if m.at > i {
		m.at--
	}
}

// edit puts tag t in the input, in its place among the others. What was typed
// becomes a tag first.
func (m *Tags) edit(t *tag) tea.Cmd {
	if !slices.Contains(m.tags, t) {
		return nil // a click on its mark has just removed it
	}
	return m.change(func() tea.Cmd {
		if !m.take(m.Text()) {
			return nil
		}
		i := slices.Index(m.tags, t)
		m.cut(i)
		m.editing, m.at = t.text, i
		m.typed(t.text)
		m.sync()
		return m.combo.menu.Close()
	})
}

// cancel leaves the selected tag, or puts back the tag being edited.
func (m *Tags) cancel() tea.Cmd {
	if m.sel >= 0 {
		m.sel = -1
		return nil
	}
	return m.change(func() tea.Cmd { return m.rest("") })
}

// beside returns the tag that's by tags after the one selected, or after the
// input, where by is 1 or -1. It's -1 for the input. ok is false if there's
// nothing on that side.
func (m *Tags) beside(by int) (i int, ok bool) {
	switch {
	case m.sel < 0 && by > 0:
		i = m.at
	case m.sel < 0:
		i = m.at - 1
	case by > 0 && m.sel == m.at-1, by < 0 && m.sel == m.at:
		return -1, true // the input is between the two
	default:
		i = m.sel + by
	}
	return i, i >= 0 && i < len(m.tags)
}

// submit sends the tags if they're valid.
func (m *Tags) submit() tea.Cmd {
	if m.Check() != nil {
		return nil
	}
	msg := TagsSubmitMsg{ID: m.ID(), Value: m.Value()}
	if m.onSubmit != nil {
		return m.onSubmit(msg)
	}
	return func() tea.Msg { return msg }
}

// separates reports whether r ends a tag in pasted text.
func (m *Tags) separates(r rune) bool {
	return r == '\n' || r == '\r' || strings.ContainsRune(m.separators, r)
}

// paste puts in text from the clipboard. If it has separators, each of its parts
// becomes a tag.
func (m *Tags) paste(s string, f *bloom.Frame) tea.Cmd {
	s = strings.Trim(s, "\r\n")
	switch {
	case m.blocked():
		m.block()
		return nil
	case !strings.ContainsFunc(s, m.separates):
		cmd, _ := m.combo.Update(tea.PasteMsg{Content: s}, f)
		return cmd
	}
	before, after := m.around()
	return m.change(func() tea.Cmd {
		ed := m.combo.in.Editor()
		for part := range strings.FieldsFuncSeq(before+s+after, m.separates) {
			// The input lets in only what it would if the part was typed.
			ed.Reset("").Insert(part)
			// A blank part doesn't end an edit, as taking no text would.
			if v := ed.Value(); strings.TrimSpace(v) != "" {
				m.take(v)
			}
		}
		return m.rest("")
	})
}

// HandleKey handles key press k while the field has focus, as [key.Run] does. f
// is the frame on screen. It reports whether it used k. It's for a program that
// routes keys itself rather than with [bloom.Root.Update].
func (m *Tags) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	m.combo.in.Intercept(m.handlers()...)
	cmd, used := m.combo.in.HandleKey(k, f)
	return tea.Batch(cmd, m.combo.leave()), used
}

// Update handles text pasted from the terminal, and the options that the menu
// loads. If the field has the model's focus (see [Tags.FocusFrom]), Update also
// makes a tag of what's typed once the focus has left. f is the frame on screen.
// Update reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it, so that it sees
// the focus move. Update ignores key presses. They reach the field with
// Root.Update, or through [Tags.HandleKey].
func (m *Tags) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if m.Focused() {
			return m.paste(msg.Content, f), true
		}
	case tea.ClipboardMsg:
		// Only the editor knows whether it asked for the clipboard. It's given
		// none of the text, because it would join the lines.
		if m.Focused() {
			if _, asked := m.combo.in.Editor().Update(tea.ClipboardMsg{}); asked {
				return m.paste(msg.Content, f), true
			}
		}
	}
	return m.combo.Update(msg, f)
}

// handlers returns the key handlers of the tags, and then those of the combo.
// They go on the input's node before its own.
func (m *Tags) handlers() []key.Handler {
	km, c := m.km(), m.combo
	step := func(b key.Binding, by int) key.Handler {
		return key.Do(b, func() tea.Cmd {
			m.sel, _ = m.beside(by)
			m.notice = ""
			return c.menu.Close()
		}).When(func() bool {
			_, ok := m.beside(by)
			return ok && m.Text() == ""
		})
	}
	selected := func() bool { return m.sel >= 0 }
	hs := []key.Handler{
		step(km.Left, -1),
		step(km.Right, 1),
		key.Do(km.Edit, func() tea.Cmd { return m.edit(m.tags[m.sel]) }).When(selected),
		key.Do(km.Remove, func() tea.Cmd { return m.remove(m.sel) }).When(selected),
		key.Do(km.EditLast, func() tea.Cmd { return m.edit(m.tags[m.at-1]) }).When(func() bool {
			return !selected() && m.Text() == "" && m.at > 0
		}),
		key.Do(km.Cancel, m.cancel).When(func() bool {
			return selected() || m.editing != "" && !c.menu.IsOpen()
		}),
		key.Do(km.Add, m.commit).When(func() bool {
			if m.editing == "" && strings.TrimSpace(m.Text()) == "" {
				return false
			}
			// With the cursor on a suggestion, the combo's Pick adds that.
			return !c.listing() || !c.pickable() || !c.strict && !c.moved
		}),
		key.Func(m.typeKey),
	}
	return append(hs, c.handlers()...)
}

// typeKey handles a key that none of the tags' bindings took. It uses only
// separators, and text that there's no room for.
func (m *Tags) typeKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	m.sel, m.notice = -1, ""
	switch {
	case !key.IsText(k):
		return nil, false
	case m.blocked():
		m.block()
		return nil, true
	case strings.Contains(m.separators, k.Text):
		return m.separate(), true
	}
	return nil, false
}
