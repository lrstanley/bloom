// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image/color"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Look is how messages are set apart.
type Look uint8

const (
	// Rails has a line down the side of each message, and the name over it. That of the user
	// is thick and in color, so that what they asked is easy to find again. The others have a
	// thin one that starts in the color of who it's from.
	Rails Look = iota
	// Flat has only the names over the messages.
	Flat
	// Filled has the user's messages on a panel. The others have nothing around them.
	Filled
	// Compact has no names, only a mark before each message, and no empty lines between
	// tools and what's around them.
	Compact
)

var lookNames = [...]string{"rails", "flat", "filled", "compact"}

// Looks returns every look, for example to let the user pick one.
func Looks() []Look { return []Look{Rails, Flat, Filled, Compact} }

// String returns the look's name, such as "rails".
func (l Look) String() string { return nameOf(lookNames[:], uint8(l), "look") }

// MarshalText implements [encoding.TextMarshaler], for the settings of a program.
func (l Look) MarshalText() ([]byte, error) { return []byte(l.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (l *Look) UnmarshalText(text []byte) error { return parseName(l, lookNames[:], text, "look") }

// Glyph is a mark in a style of its own.
type Glyph struct {
	Text  string
	Style lipgloss.Style
}

// RoleStyles is how the messages of a [Role] look.
type RoleStyles struct {
	// Name is the style of the name over the message.
	Name lipgloss.Style
	// Rail goes before each line of the message. Mark is there instead on its first line, if
	// it's set. RailCurrent is the style of both while the keys are on the message.
	Rail, Mark  Glyph
	RailCurrent lipgloss.Style
	// Text is the style of its text, unless [Model.Format] has something else draw it.
	Text lipgloss.Style
	// Panel is what the message is on: its background, and its padding.
	Panel lipgloss.Style
	// On is the layer that Panel is for what's drawn on it.
	On style.Layer
}

// Styles holds how a [Model] looks. Make them from a theme with [DefaultStyles] or
// [StylesFor], and change what should be different.
type Styles struct {
	// Roles are the styles of the messages, by [Role].
	Roles [3]RoleStyles
	// Names shows the line over a message with the name, the time and the button to copy it.
	Names bool
	// Gap is how many empty lines there are between messages, and PartGap between the parts
	// of one. Calls and thoughts that only show a line have none between them, also once
	// they're unfolded, so that nothing moves away from the pointer.
	Gap, PartGap int

	// Time is the style of the time of a message. Copy is the button that copies it, and
	// Copied is there for a moment once it did.
	Time                lipgloss.Style
	Copy, Copied        Glyph
	CopyHover           lipgloss.Style
	Empty               lipgloss.Style
	Scrollbar, ScrollOn bloom.ScrollbarStyle

	// Fold and Unfold go before what can be unfolded, and before what is.
	Fold, Unfold Glyph
	// Status are the marks of a call, by [Status]. While effects are on, a running one has
	// Spin in its place.
	Status [6]Glyph
	Spin   feedback.Spin
	// Tool is the style of a tool's name, Arg of what it was called with, and Note and Took of
	// how it went and how long it took. NoteFailed is for one that failed. Current is over the
	// name that the keys are on, and Hover over the one under the pointer.
	Tool, Arg, Note, NoteFailed, Took lipgloss.Style
	Current, Hover                    lipgloss.Style
	// Indent is how far what's under the name is from the left, and Bar goes before each of
	// its lines.
	Indent int
	Bar    Glyph
	// Output is the style of what came back, and Number that of the numbers of its lines. Code
	// has the styles of a command and a file.
	Output, Number lipgloss.Style
	Code           syntax.Styles
	// More says how many lines there are that don't show, and MoreHover is its style under
	// the pointer.
	More, MoreHover lipgloss.Style
	// Diff is how changed lines stand out.
	Diff diff.Look

	// Reasoning is the style of the line that says that the agent is thinking, and Thoughts
	// of what it thinks.
	Reasoning, Thoughts lipgloss.Style
	// Working is the style of the line at the end of a message that's being written.
	Working lipgloss.Style

	// Notice is the style of a notice by its tone, and NoticeLine of the line beside it.
	Notice     func(tone style.Tone) lipgloss.Style
	NoticeLine Glyph

	// Cursor goes after text that's being written. Glow is the color that its newest
	// characters have, if they have one.
	Cursor Glyph
	Glow   color.Color
	// Shine is the color of the light that runs over what's going on.
	Shine color.Color
	// Pin is the line that keeps the user's message in sight.
	Pin     lipgloss.Style
	PinMark Glyph
	// Latest is the button that goes to the end, and LatestHover that under the pointer.
	Latest, LatestHover lipgloss.Style
	LatestMark          string

	// Match is what the matches of a search are drawn in, and MatchCurrent the current one.
	// In Markdown, they look as the viewer's styles say.
	Match, MatchCurrent lipgloss.Style
	// Find is behind the find bar. FindSign goes before its field, in FindLabel. FindOption
	// is the style of its buttons, and FindOptionOn that of an option that's on. FindCount
	// is that of the number of matches, and FindError that of the text when there are none.
	Find, FindLabel, FindOption, FindOptionOn, FindCount, FindError lipgloss.Style
	FindSign                                                        string

	// Page is the color that lines fade into at the edges, or nil for no fading.
	Page color.Color
	// Enter is how a new message comes in, and Open how a part unfolds.
	Enter, Open style.Transition
}

// DefaultStyles returns the styles for drawing on sc, in the [Rails] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Rails) }

// StylesFor returns the styles of a conversation in look, for drawing on sc.
func StylesFor(sc style.Scope, look Look) Styles {
	plain := lipgloss.NewStyle()
	panel := tones.Above(sc)
	primary := sc.ToneText(style.Primary)
	button := sc.Theme().On(style.Overlay)
	role := func(t style.Tone) RoleStyles {
		return RoleStyles{
			Name:        sc.ToneText(t).Bold(true),
			Rail:        Glyph{"▌ ", sc.ToneText(t)},
			RailCurrent: sc.Text().Bold(true),
			Text:        sc.Text(),
			On:          sc.Layer(),
		}
	}
	s := Styles{
		Roles: [3]RoleStyles{User: role(style.Info), Assistant: role(style.Primary), System: role(style.Neutral)},
		Names: true, Gap: 1, PartGap: 1,

		Time:      sc.Subtle(),
		Copy:      Glyph{"copy", sc.Subtle()},
		CopyHover: primary.Underline(true),
		Copied:    Glyph{"copied", sc.ToneText(style.Success)},
		Empty:     sc.Subtle(),
		Scrollbar: bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
		ScrollOn:  bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: primary},

		Fold: Glyph{"▸", sc.Subtle()}, Unfold: Glyph{"▾", sc.Subtle()},
		Status: [6]Glyph{
			Done:     {"✓", sc.ToneText(style.Success)},
			Queued:   {"○", sc.Subtle()},
			Waiting:  {"?", sc.ToneText(style.Warning).Bold(true)},
			Running:  {"●", sc.ToneText(style.Warning)},
			Failed:   {"✗", sc.ToneText(style.Danger)},
			Canceled: {"–", sc.Subtle()},
		},
		Spin: feedback.Dots,
		Tool: sc.Text().Bold(true), Arg: sc.Muted(), Note: sc.Subtle(), NoteFailed: sc.ToneText(style.Danger), Took: sc.Subtle(),
		Current: primary.Bold(true), Hover: sc.Text().Underline(true),
		Indent: 2, Bar: Glyph{"│ ", sc.Line()},
		Output: sc.Muted(), Number: sc.Subtle(), Code: syntax.StylesFor(sc),
		More: sc.Subtle().Italic(true), MoreHover: primary,

		Reasoning: sc.Muted().Italic(true), Thoughts: sc.Muted().Italic(true),
		Working: sc.Muted(),
		Notice:  sc.ToneText, NoticeLine: Glyph{"─", sc.Line()},

		Cursor:  Glyph{"▌", primary},
		Pin:     panel.Filled(panel.Muted()).Padding(0, 1),
		PinMark: Glyph{"❯ ", panel.ToneText(style.Info)},
		Latest:  button.Filled(button.ToneText(style.Primary)).Padding(0, 1), LatestMark: "▼",

		Match:        sc.Tone(style.Warning, style.Soft, style.Idle),
		MatchCurrent: sc.Tone(style.Warning, style.Solid, style.Idle),
		Find:         sc.Text(), FindLabel: primary, FindSign: "/",
		FindOption: sc.Subtle(), FindOptionOn: sc.Tone(style.Primary, style.Soft, style.Idle).Bold(true),
		FindCount: sc.Muted(), FindError: sc.ToneText(style.Danger),

		Enter: sc.Theme().Motion(style.MotionToast),
		Open:  sc.Theme().Motion(style.MotionChange),
	}
	if sc.Theme().Depth() == style.DepthNone {
		s.Match, s.MatchCurrent, s.FindOptionOn = plain.Underline(true), plain.Reverse(true), plain.Reverse(true)
	}
	s.LatestHover = s.Latest.Bold(true).Underline(true)
	if c, page := primary.GetForeground(), blend.PageOf(sc); blend.Mixable(c, page) {
		s.Glow, s.Page = c, page
		if text := sc.Text().GetForeground(); blend.Mixable(text) {
			s.Shine = text
		}
	}
	if !style.HasColor(s.Latest.GetBackground()) {
		// The page would show through, and so would the text beneath.
		s.Latest, s.LatestHover = s.Latest.Reverse(true), s.LatestHover.Reverse(true)
		s.Pin = sc.Text().Underline(true).UnderlineSpaces(true).Padding(0, 1)
		s.PinMark.Style = sc.ToneText(style.Info).Bold(true).Underline(true).UnderlineSpaces(true)
	}

	user, assistant, system := &s.Roles[User], &s.Roles[Assistant], &s.Roles[System]
	switch look {
	case Flat:
		for i := range s.Roles {
			s.Roles[i].Rail = Glyph{}
		}
	case Filled:
		for i := range s.Roles {
			s.Roles[i].Rail = Glyph{"  ", plain}
		}
		user.Rail = Glyph{"▌ ", sc.ToneText(style.Info)}
		user.Panel, user.On = panel.Fill().PaddingTop(1).PaddingRight(2).PaddingBottom(1), panel.Layer()
		if !style.HasColor(user.Panel.GetBackground()) {
			user.Panel = plain // there's no panel to see, so its padding would only take room
		}
		user.Name, user.Text = panel.ToneText(style.Info).Bold(true), panel.Text()
		user.Rail.Style = user.Rail.Style.Background(user.Panel.GetBackground())
		user.RailCurrent = panel.Text().Bold(true).Background(user.Panel.GetBackground())
	case Compact:
		s.Names, s.PartGap = false, 0
		for i := range s.Roles {
			s.Roles[i].Rail = Glyph{"  ", plain}
		}
		user.Mark = Glyph{"❯ ", sc.ToneText(style.Info).Bold(true)}
		assistant.Mark = Glyph{"● ", primary}
		system.Mark = Glyph{"· ", sc.Muted()}
	case Rails:
		for _, r := range []*RoleStyles{assistant, system} {
			r.Mark, r.Rail = r.Rail, Glyph{"│ ", sc.Line()}
		}
	}
	return s
}
