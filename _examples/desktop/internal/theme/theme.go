// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package theme has the desktop's styles, and the message that changes them.
// [NewStyles] makes them all from one bloom/style theme, which is made from a
// bubbletint tint. The model and each component keep their own copy of the
// styles. To change the theme, [Change] sends a [ChangeMsg] with the new
// styles, which the model and every component take in Update.
package theme

import (
	"sync/atomic"

	shared "bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// Tints are the tints the settings app offers, in the style of old screens
// and of eighties neon. The desktop starts with the first.
var Tints = []*tint.Tint{
	tint.TintRosePineMoon, tint.TintAmberCrtRetro, tint.TintGreenPhosphorCrt, tint.TintIbm5153Cga,
	tint.TintVacuumTube, tint.TintTerminalGreen1999, tint.TintOutrunElectric, tint.TintCursedVhs,
	tint.TintCyberdyne, tint.TintMiamiHeat,
}

// Styles are the desktop's styles.
type Styles struct {
	Tint  *tint.Tint   // the tint the styles are made from, which the settings app names
	Theme *style.Theme // the tint's theme, which every style asks for a role

	// The desktop: its wallpaper, and its icons.
	Paper     lipgloss.Style
	Icon      lipgloss.Style
	IconHover lipgloss.Style
	IconOn    lipgloss.Style

	// A window: its frame, its title bar, and the controls on the title bar.
	// The frame and title bar are brighter on the window in front.
	Frame   lipgloss.Style
	FrameOn lipgloss.Style
	Title   lipgloss.Style
	TitleOn lipgloss.Style
	Grip    lipgloss.Style
	GripOn  lipgloss.Style
	Control lipgloss.Style
	CtlOver lipgloss.Style
	CtlShut lipgloss.Style
	Corner  lipgloss.Style

	// The part of a title bar's line that shows how far the program in the
	// window is, and the same after an error, and while it waits.
	Progress     lipgloss.Style
	ProgressBad  lipgloss.Style
	ProgressWait lipgloss.Style

	// The outline of where a dragged window would snap to.
	Outline lipgloss.Style

	// The calculator's display and keys.
	Display    lipgloss.Style
	Key        lipgloss.Style
	KeyOp      lipgloss.Style
	KeyHover   lipgloss.Style
	KeyEq      lipgloss.Style
	KeyEqHover lipgloss.Style

	// The start menu: an item, which is as wide as the menu; the item under
	// the pointer; the rule above logging out; and the banner beside them.
	MenuItem   lipgloss.Style
	MenuHover  lipgloss.Style
	MenuRule   lipgloss.Style
	Banner     lipgloss.Style
	BannerText lipgloss.Style

	// The taskbar: the start button, a button for each window, and the
	// clock. TaskBell is the button of a window that wants to be
	// looked at.
	Bar      lipgloss.Style
	Start    lipgloss.Style
	StartOn  lipgloss.Style
	Task     lipgloss.Style
	TaskOn   lipgloss.Style
	TaskMin  lipgloss.Style
	TaskOver lipgloss.Style
	TaskBell lipgloss.Style
	Clock    lipgloss.Style

	// The splash: the logo, the progress bar under it, which is a thin line,
	// and the word under that.
	SplashLogo lipgloss.Style
	SplashBar  feedback.ProgressStyles
	SplashWord lipgloss.Style
}

// NewStyles makes the desktop's styles from the theme of tint t. Every style
// asks the theme for a role, and never for a color, so the desktop reads well
// with any tint, even one of a single hue.
//
// Windows and the taskbar are drawn on the surface layer. The calculator's
// keys and the taskbar's buttons are raised above it, and the start menu is
// an overlay.
func NewStyles(t *tint.Tint) Styles {
	th := shared.New(t, colorprofile.TrueColor)
	win := th.On(style.Surface) // a window, and the taskbar
	key := th.On(style.Raised)  // a key, and a taskbar button
	menu := th.On(style.Overlay)
	selected := th.On(style.SelectedRow)

	// A window is drawn as a frame because its title bar sits on the frame's
	// line, which a frame shows at any color depth. The window in front has
	// the focus, which colors its line.
	frame := win.Frame(style.Neutral, style.Idle).Padding(0, 1)
	icon := func(s lipgloss.Style) lipgloss.Style { return s.Width(12).Align(lipgloss.Center).Padding(0, 1) }
	rowOn := style.Onto(selected.Text(), win.Row(style.Selected|style.Focus)).Bold(true)
	banner := th.Tone(style.Primary, style.Solid, style.Idle)
	button := key.Fill() // a key, a taskbar button, and the clock
	line := lipgloss.NewStyle().Width(SplashWidth).Align(lipgloss.Center)

	return Styles{
		Tint:  t,
		Theme: th,

		Paper:     th.Line(),
		Icon:      icon(th.Text()),
		IconHover: icon(style.Onto(th.Text(), th.Row(style.Hover))),
		IconOn:    icon(th.Tone(style.Primary, style.Solid, style.Selected)),

		Frame:   frame,
		FrameOn: win.Frame(style.Neutral, style.Focus).Padding(0, 1),
		Title:   win.Muted(),
		TitleOn: win.Tone(style.Primary, style.Solid, style.Idle),
		Grip:    win.LineStrong(),
		GripOn:  win.ToneText(style.Primary),
		Control: win.Fill(),
		CtlOver: win.Tone(style.Primary, style.Solid, style.Hover),
		CtlShut: win.Tone(style.Danger, style.Solid, style.Hover),
		Corner:  win.ToneText(style.Primary),

		Progress:     win.ToneText(style.Success),
		ProgressBad:  win.ToneText(style.Danger),
		ProgressWait: win.ToneText(style.Warning),

		// The outline variant sets the line's color, and Border sets how the
		// line is drawn.
		Outline: th.Tone(style.Primary, style.Outline, style.Idle).Border(lipgloss.DoubleBorder()),

		Display:    th.On(style.Inset).Fill().Bold(true).Padding(0, 1),
		Key:        button,
		KeyOp:      key.ToneText(style.Secondary),
		KeyHover:   key.Tone(style.Secondary, style.Solid, style.Hover),
		KeyEq:      key.Tone(style.Primary, style.Solid, style.Idle),
		KeyEqHover: key.Tone(style.Primary, style.Solid, style.Hover),

		MenuItem:   menu.Fill().Width(MenuWidth),
		MenuHover:  style.Onto(selected.Text(), menu.Row(style.Selected|style.Focus)).Bold(true).Width(MenuWidth),
		MenuRule:   menu.Line(),
		Banner:     banner,
		BannerText: banner.Width(3).Align(lipgloss.Center),

		Bar:      win.Fill(),
		Start:    banner,
		StartOn:  th.Tone(style.Primary, style.Soft, style.Idle),
		Task:     button,
		TaskOn:   rowOn,
		TaskMin:  win.Muted(),
		TaskOver: style.Onto(key.Text(), key.Row(style.Hover)),
		TaskBell: th.Tone(style.Warning, style.Solid, style.Idle),
		Clock:    button,

		SplashLogo: line.Inherit(th.ToneText(style.Primary)).Bold(true),
		SplashBar:  splashBar(th.Scope),
		SplashWord: line.Inherit(th.Muted()),
	}
}

// MenuWidth is the width of the start menu's items, in cells.
const MenuWidth = 18

// splashBar returns the styles of the splash's progress bar, for drawing on
// sc. It is a thin line in the primary tone, over a subtle one. A frequency
// of 0 makes it show the power exactly, instead of springing after it.
func splashBar(sc style.Scope) feedback.ProgressStyles {
	st := feedback.ProgressStylesFor(sc, feedback.LineBar, style.Primary)
	st.Track, st.Frequency = sc.Subtle(), 0
	return st
}

// SplashWidth is the width of the splash's logo and progress bar, in cells.
const SplashWidth = 24

// ChangeMsg changes the desktop's theme to the one that Styles are made from.
// The model takes it first, and then gives it to each of its components,
// which pass it on to theirs. Each of them copies the styles. Every component
// checks every message for a ChangeMsg, so it holds a pointer to stay small.
//
// N is greater in a change that was asked for later. Commands can finish in
// another order than they were started in, so the model leaves out a message
// that is older than one it took.
type ChangeMsg struct {
	Styles *Styles
	N      int64
}

var changes atomic.Int64 // how many changes were asked for

// Change returns the command that changes the theme to tint t.
func Change(t *tint.Tint) tea.Cmd {
	n := changes.Add(1)
	return func() tea.Msg {
		st := NewStyles(t)
		return ChangeMsg{Styles: &st, N: n}
	}
}
