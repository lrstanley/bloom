// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"cmp"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// MenuBarKeyMap is the keys of a [MenuBar]. Each title also has a key of its
// own, alt with its letter, and an open menu has the keys of [KeyMap]. There,
// Submenu and Back also switch to the menu of the title beside it.
type MenuBarKeyMap struct { //nolint:revive // menu.Bar is a Look
	// Activate highlights the first title, and leaves the bar again.
	Activate key.Binding
	// Tap does the same when it's pressed and let go with nothing between. It's
	// for a modifier key, whose presses only some terminals report, and only
	// when the program asks for them (see the package documentation).
	Tap key.Binding

	// The rest work while the bar is active and no menu is open. Left and Right
	// move to the title beside, and go around at the ends. Open opens the
	// title's menu, and Leave leaves the bar.
	Left, Right, Open, Leave key.Binding
}

// DefaultMenuBarKeyMap returns the default keys.
func DefaultMenuBarKeyMap() MenuBarKeyMap {
	return MenuBarKeyMap{
		Activate: key.New("menubar.activate", "menu", "f10").WithPriority(),
		Tap:      key.New("menubar.tap", "menu", "leftalt").WithHidden(),
		Left:     key.New("menubar.left", "menu before", "left").WithHelp("←").WithGroup("switch").WithOrder(-1),
		Right:    key.New("menubar.right", "next menu", "right").WithHelp("→").WithGroup("switch").WithOrder(-1),
		Open:     key.New("menubar.open", "open menu", "down", "enter", "space").WithHelp("↓"),
		Leave:    key.New("menubar.leave", "leave", "esc"),
	}
}

// Registered so that a [key.Map] knows the bar's IDs.
var _ = key.Register(DefaultMenuBarKeyMap())

// handlers returns the bar's key handlers. While it's active, the bar takes
// keys before anything else on screen, wherever the focus is.
func (b *MenuBar) handlers() []key.Handler {
	km := b.km()
	hs := []key.Handler{
		key.Captures(key.CaptureAll).When(b.waits),
		key.Do(km.Left, func() tea.Cmd { return b.move(-1) }).When(b.waits),
		key.Do(km.Right, func() tea.Cmd { return b.move(1) }).When(b.waits),
		key.Do(km.Open, func() tea.Cmd {
			return b.press(b.place(b.at, b.shown()), true)
		}).When(b.waits),
		key.Do(km.Leave, b.Leave).When(b.waits),
		key.Do(km.Activate, b.toggle),
		key.Do(km.Tap, func() tea.Cmd {
			b.tapped = true
			return on.Pass
		}),
	}
	for i := range b.items {
		k, ok := b.titleKey(i)
		if !ok {
			continue
		}
		hs = append(hs, key.Do(k, func() tea.Cmd { return b.pressKey(i) }).
			// The items can have changed since the frame was drawn.
			When(func() bool { return i < len(b.items) && b.items[i].usable() }))
	}
	if b.shortcuts {
		hs = b.bindItems(hs, nil, b.items)
	}
	return append(hs, key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
		switch {
		case !b.waits() || modifier(k):
			return nil, false
		case key.IsText(k):
			if i := markFor(b.marks, k.Text); i >= 0 {
				return b.pressKey(i), true
			}
			return nil, true // so that it doesn't run a shortcut of the program's
		}
		b.on = false // any other key leaves the bar, and does what it does without it
		return nil, false
	}))
}

// titleKey returns the key of title i, which is its [Item.Binding], or else alt
// with its letter. That goes before the focused node, as a text input has keys
// such as alt+f too. It isn't reached while a dialog is open over the bar. Its underlined letter shows it, so short help doesn't.
func (b *MenuBar) titleKey(i int) (key.Binding, bool) {
	it := &b.items[i]
	k := it.Binding
	if len(k.Keys) == 0 {
		if b.marks[i].r == 0 {
			return k, false
		}
		k = key.New("menubar.open-"+cmp.Or(it.ID, it.Label), it.Label, "alt+"+string(b.marks[i].r)).WithPriority()
	}
	k.Secondary = true
	return k, true
}

// bindItems adds to hs a handler for each shortcut of items, which are at path
// in the bar.
func (b *MenuBar) bindItems(hs []key.Handler, path []int, items []Item) []key.Handler {
	for j := range items {
		it := &items[j]
		if len(it.Items) > 0 {
			hs = b.bindItems(hs, append(slices.Clip(path), j), it.Items)
			continue
		}
		if len(path) == 0 || it.inert || !it.Binding.Enabled() {
			continue
		}
		k := it.Binding
		k.Secondary = true // the menu shows it
		at, id := append(slices.Clip(path), j), k.ID
		hs = append(hs, key.Do(k, func() tea.Cmd { return b.shortcut(at, id) }).When(it.usable))
	}
	return hs
}

// shortcut picks the item at path in the bar, if that still has the binding
// with the given ID.
func (b *MenuBar) shortcut(path []int, id string) tea.Cmd {
	b.read()
	items := b.items
	for n, j := range path {
		if j >= len(items) || !items[j].usable() {
			return on.Pass
		}
		if n < len(path)-1 {
			items = items[j].Items
			continue
		}
		if len(items[j].Items) > 0 || items[j].Binding.ID != id {
			return on.Pass
		}
		return b.pick(items, j)
	}
	return on.Pass
}

// modifier reports whether k is a modifier key by itself, such as shift. Some
// terminals report those.
func modifier(k tea.KeyPressMsg) bool {
	return k.Code >= tea.KeyLeftShift && k.Code <= tea.KeyIsoLevel5Shift
}

// HandleKey gives k to the open menu, and then to the bar. It reports whether
// one of them used it. f is the frame on screen. It's for a program that routes
// keys itself. With [bloom.Root.Update], the Root gives the bar its keys.
func (b *MenuBar) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if cmd, used := b.menu.HandleKey(k, f); used {
		return cmd, true
	}
	if f != nil {
		b.menu.frame = func() *bloom.Frame { return f }
	}
	return key.Run(k, b.handlers()...)
}
