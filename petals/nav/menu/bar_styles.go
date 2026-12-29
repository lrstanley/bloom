// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
)

// MenuBarLook is how a [MenuBar] is drawn.
type MenuBarLook uint8 //nolint:revive // menu.Bar is a Look

const (
	// MenuBarFlat draws the titles on the shade of a surface, and the title
	// whose menu is open on a solid fill.
	MenuBarFlat MenuBarLook = iota
	// MenuBarInverted draws the bar itself as a solid fill, in reverse video, as
	// Turbo Vision does.
	MenuBarInverted
)

var menuBarLookNames = [...]string{"flat", "inverted"}

// String returns the look's name, such as "flat".
func (l MenuBarLook) String() string {
	if int(l) < len(menuBarLookNames) {
		return menuBarLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// MenuBarStyles is how a [MenuBar] looks. Make them from a scope with
// [DefaultMenuBarStyles] or [MenuBarStylesFor].
type MenuBarStyles struct { //nolint:revive // menu.Bar is a Look
	// Bar is the fill behind the titles, and any padding around them.
	Bar lipgloss.Style
	// Title is a title at rest, Hover is one under the pointer, Active is the
	// one that is highlighted or whose menu is open, and Disabled is one that
	// can't be picked. All should have the same padding.
	Title, Hover, Active, Disabled lipgloss.Style
	// Mnemonic is drawn onto the letter that opens a title's menu.
	Mnemonic lipgloss.Style
	// Marks holds the mark that goes before a title with an [Item.Status].
	Marks feedback.Styles
	// More is the title of the menu of the titles that don't fit.
	More string
	// End draws the text of [MenuBar.End].
	End lipgloss.Style
}

// DefaultMenuBarStyles returns the styles of a [MenuBarFlat] bar.
func DefaultMenuBarStyles(sc style.Scope) MenuBarStyles { return MenuBarStylesFor(sc, MenuBarFlat) }

// MenuBarStylesFor returns the styles of a menu bar with the given look. The bar
// is on the [style.Surface] layer of the theme of sc.
func MenuBarStylesFor(sc style.Scope, look MenuBarLook) MenuBarStyles { //nolint:revive // menu.Bar is a Look
	sc = sc.Theme().On(style.Surface)
	s := MenuBarStyles{
		Bar:      sc.Fill(),
		Title:    sc.Text(),
		Hover:    sc.Tone(style.Neutral, style.Ghost, style.Hover),
		Active:   sc.Tone(style.Primary, style.Solid, style.Idle),
		Disabled: sc.Subtle(),
		Mnemonic: lipgloss.NewStyle().Underline(true),
		Marks:    feedback.DefaultStyles(sc),
		More:     "»",
		End:      sc.Muted(),
	}
	if look == MenuBarInverted {
		s.Bar = sc.Fill().Reverse(true)
		s.Title, s.End = s.Bar, s.Bar
		// Lip Gloss doesn't reverse the spaces of underlined text.
		s.Hover = s.Bar.Italic(true)
		s.Disabled = s.Bar.Faint(true)
		if !style.HasColor(s.Active.GetForeground()) && !style.HasColor(s.Active.GetBackground()) {
			// Without color, the fills are the same, so the title is what isn't
			// in reverse video.
			s.Active = sc.Heading()
		}
	}
	for _, st := range []*lipgloss.Style{&s.Title, &s.Hover, &s.Active, &s.Disabled, &s.End} {
		*st = st.Bold(st == &s.Active).Padding(0, 1)
	}
	return s
}
