// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"fmt"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/jump"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Tab is one tab of a [Tabs], with a value of type T.
type Tab[T comparable] struct {
	// Value is what the tab stands for, such as the page it shows.
	Value T
	// Label names the tab. If it's empty, the tab shows its value as
	// fmt.Sprint prints it, so tabs of strings need only their values.
	Label string
	// Badge is short text after the label, such as a count of what's
	// unread. It is drawn in Tone, and a neutral badge is muted. Empty
	// shows no badge.
	Badge string
	Tone  style.Tone
	// Closable shows a close mark after the label. A click on the mark asks
	// to close the tab, as do a middle click on the tab, and
	// [TabsKeyMap.Close] while the tab is active. The owner must remove the
	// tab: see [Tabs.OnClose].
	Closable bool
	// Modified marks a tab with changes, such as an unsaved file. The mark
	// takes the place of the close mark, which shows again while the pointer
	// is over the tab.
	Modified bool
	// Tip is the tab's tooltip, such as the full path of a file it shows.
	Tip string
	// Disabled shows the tab, but it can't be switched to, and the keys skip
	// it. Why is its tooltip, such as "needs admin".
	Disabled bool
	Why      string
}

// name returns the tab's label, or its value if it has no label.
func (tab *Tab[T]) name() string {
	if tab.Label != "" {
		return tab.Label
	}
	return fmt.Sprint(tab.Value)
}

// TabMsg says that the user made another tab active. The tabs send it when
// [Tabs.OnChange] isn't set.
type TabMsg[T comparable] struct {
	// ID is the ID of the [Tabs].
	ID bloom.ID
	// Index is the index of the tab, and Value is its value.
	Index int
	Value T
}

// CloseMsg asks to close a tab. The user clicked its close mark,
// middle-clicked it, or pressed [TabsKeyMap.Close] while it was active. The
// tabs send it when [Tabs.OnClose] isn't set. Remove the tab with
// [Tabs.Remove], or ask first, for example whether to save its changes.
type CloseMsg[T comparable] struct {
	// ID is the ID of the [Tabs].
	ID bloom.ID
	// Index is the index of the tab, and Value is its value.
	Index int
	Value T
}

// Tabs is a row or column of tabs that switch between views. The program
// decides what each tab shows, by reading [Tabs.Value] or [Tabs.Index].
// [TabsLook] lists the ways to mark the active tab: underlined, as a pill,
// as a folder's tab, on a powerline, on a box's border, or down a sidebar.
// Make one with [NewTabs].
type Tabs[T comparable] struct {
	id     bloom.ID
	tabs   []Tab[T]
	active int // -1 with no tabs
	styles styled.Styles[TabsStyles]
	look   TabsLook
	tone   style.Tone
	keys   key.Keys[TabsKeyMap]

	focus   *bloom.Focus
	focused bool

	onChange func(TabMsg[T]) tea.Cmd
	onClose  func(CloseMsg[T]) tea.Cmd

	hovered, closeHovered int // -1 for none
}

// NewTabs returns tabs with the default styles and keys. The first tab that
// isn't disabled is active.
func NewTabs[T comparable](tabs ...Tab[T]) *Tabs[T] {
	t := &Tabs[T]{
		id:           bloom.NewID("tabs"),
		tone:         style.Primary,
		keys:         key.NewKeys(DefaultTabsKeyMap()),
		active:       -1,
		hovered:      -1,
		closeHovered: -1,
	}
	t.styles = styled.New(func(sc style.Scope) TabsStyles { return TabsStylesFor(sc, t.look, t.tone) })
	t.SetTabs(tabs...)
	return t
}

// ID returns the tabs' ID. It is the ID of their node in the frame, which
// takes focus, and the IDs of the single tabs are made from it.
func (t *Tabs[T]) ID() bloom.ID { return t.id }

// SetID replaces the ID that [NewTabs] made. Use it to give the tabs an ID
// that the program knows, for example to focus them through [bloom.Focus].
func (t *Tabs[T]) SetID(id bloom.ID) *Tabs[T] { t.id = id; return t }

// SetTabs replaces the tabs. The active tab stays active if one of the
// new tabs has its value. Otherwise the first tab that isn't disabled
// becomes active.
func (t *Tabs[T]) SetTabs(tabs ...Tab[T]) *Tabs[T] {
	v, ok := t.Value()
	t.tabs = tabs
	t.hovered, t.closeHovered = -1, -1
	if ok && t.SetValue(v) {
		return t
	}
	t.active = t.step(-1, 1)
	if t.active < 0 && len(tabs) > 0 {
		t.active = 0
	}
	return t
}

// Tabs returns the tabs. Change one in place, such as its badge, and the
// change shows the next time the tabs are drawn.
func (t *Tabs[T]) Tabs() []Tab[T] { return t.tabs }

// Remove removes tab i, for example when asked to close it. The active tab
// stays active, unless it's the one removed. Then the tab after it becomes
// active, or the tab before it if there is none after. Both skip disabled
// tabs. Remove doesn't run [Tabs.OnChange].
func (t *Tabs[T]) Remove(i int) *Tabs[T] {
	if i < 0 || i >= len(t.tabs) {
		return t
	}
	t.tabs = append(t.tabs[:i:i], t.tabs[i+1:]...)
	t.hovered, t.closeHovered = -1, -1
	switch {
	case i < t.active:
		t.active--
	case i == t.active:
		next := t.step(i-1, 1)
		if next < 0 {
			next = t.step(i, -1)
		}
		if next < 0 && len(t.tabs) > 0 {
			next = min(i, len(t.tabs)-1)
		}
		t.active = next
	}
	return t
}

// Look sets how the active tab is marked and how the tabs are laid out. The
// default is [Underline].
func (t *Tabs[T]) Look(l TabsLook) *Tabs[T] { t.look = l; return t.restyle() }

// Tone sets the tone of the active tab. The default is [style.Primary].
func (t *Tabs[T]) Tone(tone style.Tone) *Tabs[T] { t.tone = tone; return t.restyle() }

func (t *Tabs[T]) restyle() *Tabs[T] { t.styles.Reset(); return t }

// Styles sets how the tabs look, whatever the theme. It replaces the styles
// that [Tabs.Look] and [Tabs.Tone] give.
func (t *Tabs[T]) Styles(s TabsStyles) *Tabs[T] { t.styles.Set(s); return t }

// StylesFunc sets fn to return the styles for the theme and layer the tabs
// are drawn on (see [bloom.Context.Theme]). It replaces the styles that
// [Tabs.Look] and [Tabs.Tone] give. fn runs each time the tabs are drawn, so
// cache styles that are slow to make until what they're made from changes.
func (t *Tabs[T]) StylesFunc(fn func(sc style.Scope) TabsStyles) *Tabs[T] {
	t.styles.Func(fn)
	return t
}

func (t *Tabs[T]) st() TabsStyles { return t.styles.Get() }

// KeyMap sets the keys the tabs handle.
func (t *Tabs[T]) KeyMap(km TabsKeyMap) *Tabs[T] { t.keys.Set(km); return t }

// Rebind makes the tabs take their keys from lk, such as the user's keymap,
// by the IDs of their [TabsKeyMap].
func (t *Tabs[T]) Rebind(lk key.Lookup) *Tabs[T] { t.keys.Use(lk); return t }

func (t *Tabs[T]) km() *TabsKeyMap { return t.keys.Get() }

// OnChange sets fn to run when the user makes another tab active. Without
// it, the tabs send a [TabMsg].
func (t *Tabs[T]) OnChange(fn func(TabMsg[T]) tea.Cmd) *Tabs[T] { t.onChange = fn; return t }

// OnClose sets fn to run when the user asks to close a tab. Without it,
// the tabs send a [CloseMsg]. The tab stays until it's removed, with
// [Tabs.Remove] or [Tabs.SetTabs].
func (t *Tabs[T]) OnClose(fn func(CloseMsg[T]) tea.Cmd) *Tabs[T] { t.onClose = fn; return t }

// FocusFrom makes the tabs take focus from f, the model's focus. The tabs
// are focused while f has their ID, and the arrows switch tabs then. With
// [bloom.WithFocus], the tab key and a click focus the tabs.
//
// Without FocusFrom, the tabs keep their own focus, which only
// [Tabs.Focus] and [Tabs.Blur] change. They are switched by the mouse, and
// by the keys that work wherever the focus is. They are drawn focused only
// while the model's focus reaches them too. That is when the nearest node
// around them that can take the focus has it, or when there is no such
// node (see [bloom.Context.Focus]).
func (t *Tabs[T]) FocusFrom(f *bloom.Focus) *Tabs[T] { t.focus = f; return t }

// Focus focuses the tabs.
func (t *Tabs[T]) Focus() tea.Cmd {
	if t.focus != nil {
		t.focus.Set(t.id)
	}
	t.focused = true
	return nil
}

// Blur removes the focus from the tabs.
func (t *Tabs[T]) Blur() {
	if t.focus != nil && t.focus.Is(t.id) {
		t.focus.Clear()
	}
	t.focused = false
}

// Focused reports whether the tabs have focus.
func (t *Tabs[T]) Focused() bool {
	if t.focus != nil {
		return t.focus.Is(t.id)
	}
	return t.focused
}

// Index returns the index of the active tab, or -1 with no tabs.
func (t *Tabs[T]) Index() int { return t.active }

// Value returns the value of the active tab, and whether there is one.
func (t *Tabs[T]) Value() (T, bool) {
	if t.active < 0 || t.active >= len(t.tabs) {
		var zero T
		return zero, false
	}
	return t.tabs[t.active].Value, true
}

// SetValue makes the first tab with value v active, even if it's disabled.
// It reports whether there is such a tab. It doesn't run [Tabs.OnChange].
func (t *Tabs[T]) SetValue(v T) bool {
	for i, tab := range t.tabs {
		if tab.Value == v {
			t.active = i
			return true
		}
	}
	return false
}

// Select makes tab i active, even if it's disabled. It does nothing if i is
// out of range, and doesn't run [Tabs.OnChange].
func (t *Tabs[T]) Select(i int) *Tabs[T] {
	if i >= 0 && i < len(t.tabs) {
		t.active = i
	}
	return t
}

// step returns the nearest tab that isn't disabled after from, in direction
// dir (1 or -1), or -1 if there is none. It doesn't wrap around.
func (t *Tabs[T]) step(from, dir int) int {
	for i := from + dir; i >= 0 && i < len(t.tabs); i += dir {
		if !t.tabs[i].Disabled {
			return i
		}
	}
	return -1
}

// endOf returns where to call step from to find the first tab in direction
// dir: before the first tab for 1, or past the last for -1.
func (t *Tabs[T]) endOf(dir int) int {
	if dir < 0 {
		return len(t.tabs)
	}
	return -1
}

// Switch makes tab i active as if the user had, which runs [Tabs.OnChange].
// It does nothing if the tab is disabled or already active.
func (t *Tabs[T]) Switch(i int) tea.Cmd {
	if i < 0 || i >= len(t.tabs) || i == t.active || t.tabs[i].Disabled {
		return nil
	}
	t.active = i
	msg := TabMsg[T]{ID: t.id, Index: i, Value: t.tabs[i].Value}
	if t.onChange != nil {
		return t.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// Next switches to the next tab that isn't disabled, wrapping around from
// the last to the first.
func (t *Tabs[T]) Next() tea.Cmd { return t.Switch(t.around(1)) }

// Prev switches to the previous tab that isn't disabled, wrapping around
// from the first to the last.
func (t *Tabs[T]) Prev() tea.Cmd { return t.Switch(t.around(-1)) }

// around returns the next tab in direction dir that isn't disabled, wrapping
// around at the ends, or -1 if there is none.
func (t *Tabs[T]) around(dir int) int {
	if i := t.step(t.active, dir); i >= 0 {
		return i
	}
	return t.step(t.endOf(dir), dir)
}

// switchOrPass switches to tab i for a key. If i is disabled, already active
// or out of range, it leaves the key to the nodes around the tabs. That
// happens, for example, when i is the only tab that isn't disabled.
func (t *Tabs[T]) switchOrPass(i int) tea.Cmd {
	if i < 0 || i >= len(t.tabs) || t.tabs[i].Disabled || i == t.active {
		return on.Pass
	}
	return t.Switch(i)
}

// move switches to the next tab in direction dir that isn't disabled. If
// there is none, it leaves the key to the nodes around the tabs.
func (t *Tabs[T]) move(dir int) tea.Cmd {
	i := t.step(t.active, dir)
	if i < 0 {
		return on.Pass
	}
	return t.Switch(i)
}

// end switches to the first tab that isn't disabled for dir 1, or to the
// last for -1.
func (t *Tabs[T]) end(dir int) tea.Cmd { return t.Switch(t.step(t.endOf(dir), dir)) }

// Close asks to close tab i, as a click on its close mark does, which runs
// [Tabs.OnClose]. It does nothing if the tab is disabled or isn't closable.
func (t *Tabs[T]) Close(i int) tea.Cmd {
	if !t.closable(i) {
		return nil
	}
	msg := CloseMsg[T]{ID: t.id, Index: i, Value: t.tabs[i].Value}
	if t.onClose != nil {
		return t.onClose(msg)
	}
	return func() tea.Msg { return msg }
}

// closable reports whether the user can ask to close tab i.
func (t *Tabs[T]) closable(i int) bool {
	return i >= 0 && i < len(t.tabs) && t.tabs[i].Closable && !t.tabs[i].Disabled
}

// HandleKey runs the tabs' binding for k with [key.Run], if there is one,
// and reports whether it used k. The keys that work only with focus are
// tried first, while the tabs have it, then the keys that work wherever the
// focus is.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], the
// Root gives keys to the bindings on the tabs' nodes.
func (t *Tabs[T]) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if t.Focused() {
		if cmd, used := key.Run(k, t.focusedKeys(t.st().Look == Vertical)...); used {
			return cmd, true
		}
	}
	return key.Run(k, t.anywhereKeys()...)
}

// anywhereKeys returns the tabs' bindings that work wherever the focus is.
func (t *Tabs[T]) anywhereKeys() []key.Handler {
	km := t.km()
	return append([]key.Handler{
		key.Do(km.Prev, func() tea.Cmd { return t.switchOrPass(t.around(-1)) }),
		key.Do(km.Next, func() tea.Cmd { return t.switchOrPass(t.around(1)) }),
		key.Do(km.Close, func() tea.Cmd { return t.Close(t.active) }).When(func() bool { return t.closable(t.active) }),
	}, jump.Handlers(km.Jump[:], len(t.tabs), "go to tab", func(i int) tea.Cmd {
		if i == t.active {
			return nil
		}
		return t.switchOrPass(i)
	})...)
}

// focusedKeys returns the tabs' bindings that work while the tabs have
// focus. vertical is whether the tabs are laid out down rather than across.
func (t *Tabs[T]) focusedKeys(vertical bool) []key.Handler {
	km := t.km()
	// Only the arrows in the direction of the layout are bound. The others,
	// such as up and down for tabs laid out across, are left to the nodes
	// around the tabs.
	prev, next := km.Left, km.Right
	if vertical {
		prev, next = km.Up, km.Down
	}
	return []key.Handler{
		key.Do(prev, func() tea.Cmd { return t.move(-1) }),
		key.Do(next, func() tea.Cmd { return t.move(1) }),
		key.Do(km.First, func() tea.Cmd { return t.end(1) }),
		key.Do(km.Last, func() tea.Cmd { return t.end(-1) }),
	}
}
