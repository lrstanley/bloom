// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/input/prompt"
	"charm.land/lipgloss/v2"
)

// look is one way for the program to look.
type look struct {
	name string
	set  func(p *prompt.Model, c *chat.Model)
}

// looks are those that alt+s goes through. All but the last come with the petals.
var looks = []look{
	{"boxed", with(prompt.Boxed, chat.Rails)},
	{"ruled", with(prompt.Ruled, chat.Compact)},
	{"barred", with(prompt.Barred, chat.Flat)},
	{"filled", with(prompt.Filled, chat.Filled)},
	{"dotted", func(p *prompt.Model, c *chat.Model) { p.StylesFunc(dotted); c.StylesFunc(stars) }},
}

func with(p prompt.Look, c chat.Look) func(*prompt.Model, *chat.Model) {
	return func(pm *prompt.Model, cm *chat.Model) { pm.Look(p); cm.Look(c) }
}

// dotted returns styles of the program's own, which start from those of a look: dots down the
// side of the text in the tone of the mode, and no frame.
func dotted(sc style.Scope) prompt.Styles {
	st := prompt.StylesFor(sc, prompt.Ruled)
	in := prompt.StylesFor(sc, prompt.Inline).Input
	in.Placeholder = sc.Subtle()
	st.Input, st.Tint = in, nil
	st.Marker, st.MarkerRest = "  > ", "::: "
	st.ModeMark = "● "
	st.Gap = 0
	st.Places.Badge, st.Places.Counter = prompt.Top, prompt.Top
	st.Under = lipgloss.NewStyle().Padding(1, 0, 0)
	return st
}

// stars returns those of the conversation: no names, a star before the agent's messages, and
// dots before the user's.
func stars(sc style.Scope) chat.Styles {
	st := chat.StylesFor(sc, chat.Compact)
	st.PartGap = 1
	st.Roles[chat.User].Mark.Text, st.Roles[chat.User].Rail = "::: ", chat.Glyph{Text: "::: ", Style: sc.ToneText(style.Info)}
	st.Roles[chat.Assistant].Mark.Text, st.Roles[chat.Assistant].Rail.Text = "  ✦ ", "    "
	st.Roles[chat.System].Mark.Text, st.Roles[chat.System].Rail.Text = "  · ", "    "
	st.Fold.Text, st.Unfold.Text = "", ""
	return st
}
