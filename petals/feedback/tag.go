// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// RemoveMsg asks to remove a tag. The user clicked its mark, or pressed
// [TagKeyMap.Remove] while it had focus. A tag sends it when [Tag.OnRemove]
// isn't set.
type RemoveMsg struct {
	// ID is the ID of the [Tag], and Text is its text.
	ID   bloom.ID
	Text string
}

// TagKeyMap holds the keys of a [Tag], which work while it has focus.
type TagKeyMap struct {
	// Remove asks to remove the tag, as a click on its mark does.
	Remove key.Binding
}

// DefaultTagKeyMap returns the default keys: backspace and delete remove the
// tag.
func DefaultTagKeyMap() TagKeyMap {
	return TagKeyMap{Remove: key.New("tag.remove", "remove tag", "backspace", "delete")}
}

// Registered so that a [key.Map] knows the IDs of the tag's bindings.
var _ = key.Register(DefaultTagKeyMap())

// Tag is a label that the user can remove, such as a filter that's on. Make one
// with [NewTag], and keep it in the model. For a label that can't be removed,
// use a [Badge].
//
// A tag never removes itself. It asks to be, and the program stops laying it
// out.
type Tag struct {
	id       bloom.ID
	text     string
	tone     style.Tone
	variant  style.Variant
	styles   styled.Styles[TagStyles]
	keys     key.Keys[TagKeyMap]
	focus    *bloom.Focus
	focused  bool
	hovered  bool // the pointer is on its mark
	onRemove func() tea.Cmd
}

// NewTag returns a tag that shows text, in the [style.Neutral] tone and the
// [style.Soft] variant.
func NewTag(text string) *Tag {
	t := &Tag{
		id: bloom.NewID("tag"), text: text, variant: style.Soft,
		keys: key.NewKeys(DefaultTagKeyMap()),
	}
	t.styles = styled.New(func(sc style.Scope) TagStyles { return TagStylesFor(sc, t.tone, t.variant) })
	return t
}

// ID returns the tag's ID. It is the ID of its node in the frame, which takes
// focus.
func (t *Tag) ID() bloom.ID { return t.id }

// SetID replaces the ID that [NewTag] made, for example to focus the tag by an
// ID that the program knows.
func (t *Tag) SetID(id bloom.ID) *Tag { t.id = id; return t }

// Label sets the tag's text.
func (t *Tag) Label(s string) *Tag { t.text = s; return t }

// Text returns the tag's text.
func (t *Tag) Text() string { return t.text }

// Tone sets the tone of the tag, such as [style.Danger] for one that isn't
// valid. The default is [style.Neutral].
func (t *Tag) Tone(tone style.Tone) *Tag { t.tone = tone; return t.restyle() }

// Variant sets how much the tag stands out. The default is [style.Soft].
func (t *Tag) Variant(v style.Variant) *Tag { t.variant = v; return t.restyle() }

func (t *Tag) restyle() *Tag { t.styles.Reset(); return t }

// Styles sets how the tag looks, whatever the theme. It replaces the styles of
// its [Tag.Tone] and [Tag.Variant].
func (t *Tag) Styles(s TagStyles) *Tag { t.styles.Set(s); return t }

// StylesFunc sets fn to return the tag's styles, in place of those of its
// [Tag.Tone] and [Tag.Variant]. fn runs each time the tag is drawn, with the
// scope of the theme and layer it's drawn on (see [bloom.Context.Theme]).
func (t *Tag) StylesFunc(fn func(sc style.Scope) TagStyles) *Tag {
	t.styles.Func(fn)
	return t
}

// KeyMap sets the keys the tag handles while it has focus.
func (t *Tag) KeyMap(km TagKeyMap) *Tag { t.keys.Set(km); return t }

// Rebind makes the tag take its keys from lk, such as the user's keymap, by the
// IDs of its [TagKeyMap].
func (t *Tag) Rebind(lk key.Lookup) *Tag { t.keys.Use(lk); return t }

// OnRemove sets fn to run when the user asks to remove the tag. Without it, the
// tag sends a [RemoveMsg]. If the tag had the focus, fn can also move it, for
// example to the tag after it.
func (t *Tag) OnRemove(fn func() tea.Cmd) *Tag { t.onRemove = fn; return t }

// FocusFrom makes the tag take its focus from f, the model's focus. With
// [bloom.WithFocus], the tab key and a click then focus it.
//
// Without FocusFrom, the tag keeps its own focus, which only [Tag.Focus] and
// [Tag.Blur] change.
func (t *Tag) FocusFrom(f *bloom.Focus) *Tag { t.focus = f; return t }

// Focus focuses the tag.
func (t *Tag) Focus() tea.Cmd {
	if t.focus != nil {
		t.focus.Set(t.id)
	}
	t.focused = true
	return nil
}

// Blur takes the focus from the tag.
func (t *Tag) Blur() {
	if t.focus != nil && t.focus.Is(t.id) {
		t.focus.Clear()
	}
	t.focused = false
}

// Focused reports whether the tag has focus.
func (t *Tag) Focused() bool {
	if t.focus != nil {
		return t.focus.Is(t.id)
	}
	return t.focused
}

// Remove asks to remove the tag, as a click on its mark does.
func (t *Tag) Remove() tea.Cmd {
	if t.onRemove != nil {
		return t.onRemove()
	}
	msg := RemoveMsg{ID: t.id, Text: t.text}
	return func() tea.Msg { return msg }
}

// HandleKey handles the tag's keys while it has focus, as [key.Run] does. Use
// it in a program that routes keys itself rather than with
// [bloom.Root.Update].
func (t *Tag) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !t.Focused() {
		return nil, false
	}
	return key.Run(k, t.handler())
}

func (t *Tag) handler() key.Handler { return key.Do(t.keys.Get().Remove, t.Remove) }

// Layout implements [bloom.Child]. The tag is one line at its natural size. If
// its text doesn't fit, it's cut with "…", and all of it is in a tooltip.
func (t *Tag) Layout(ctx bloom.Context) bloom.Child {
	st, method := t.styles.Ref(ctx), ctx.WidthMethod()
	face, mark := &st.Idle, st.MarkStyle
	if drawfocus.Visible(ctx, t.Focused(), t.focus) {
		face = &st.Focused
	}
	if t.hovered {
		mark = st.MarkHover
	}
	// A click on what's after the mark counts too, because the mark is only a
	// cell wide.
	remove := fixed(style.Onto(mark, face.ink().UnsetUnderline()).Render(st.Mark)+face.after(), method).
		On(on.Click(t.Remove), on.Hover(func(over bool) tea.Cmd { t.hovered = over; return nil }))
	node := bloom.Row(fixed(face.before(), method), face.label(t.text), fixed(face.pad(st.Gap), method), remove).ID(t.id)
	switch {
	case t.focus != nil:
		node = node.Keys(t.handler()).Focusable()
	case t.focused:
		// Without the model's focus, the node would get keys wherever the focus
		// is, so it's given them only while the tag is focused.
		node = node.Keys(t.handler())
	}
	return natural(node)
}

// TagStyles is how a [Tag] looks. Make them with [TagStylesFor].
type TagStyles struct {
	// Idle is the tag at rest, and Focused is the tag while it has focus. They
	// should be equally wide, so that nothing moves.
	Idle, Focused BadgeStyles
	// Mark goes after the text, such as "×". A click on it removes the tag. It
	// is drawn in MarkStyle, or in MarkHover under the pointer, onto the tag's
	// fill. Gap is the number of cells before it.
	Mark                 string
	MarkStyle, MarkHover lipgloss.Style
	Gap                  int
}

// DefaultTagStyles returns the styles of a [style.Neutral] [style.Soft] tag,
// for drawing on sc.
func DefaultTagStyles(sc style.Scope) TagStyles { return TagStylesFor(sc, style.Neutral, style.Soft) }

// TagStylesFor returns the styles of a tag in tone t and variant v, for drawing
// on sc. It's drawn as a badge is (see [BadgeStylesFor]). The focus underlines
// its text, as in [style.Scope.Tone].
//
// On a neutral tag, the "×" is muted, and in the danger tone under the pointer.
// A solid tag has it in the color of its text, and the pointer reverses it.
func TagStylesFor(sc style.Scope, t style.Tone, v style.Variant) TagStyles {
	s := TagStyles{
		Idle:      badgeStyles(sc, t, v, style.Idle),
		Focused:   badgeStyles(sc, t, v, style.Focus),
		Mark:      "×",
		Gap:       1,
		MarkStyle: lipgloss.NewStyle().Bold(false),
	}
	if v == style.Solid {
		s.MarkHover = lipgloss.NewStyle().Reverse(!s.Idle.Face.GetReverse())
		return s
	}
	if t == style.Neutral {
		s.MarkStyle = sc.Muted().Bold(false)
	}
	s.MarkHover = sc.ToneText(style.Danger).Bold(true)
	return s
}
