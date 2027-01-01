// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input/prompt"
	"charm.land/lipgloss/v2"
)

// look is one way for the program to look.
type look struct {
	name string
	// mine goes beside what the user wrote in the transcript, and rest beside its lines after
	// the first.
	mine, rest string
	set        func(p *prompt.Model)
}

// looks are those that alt+s goes through. All but the last come with the composer.
var looks = []look{
	{"boxed", "▌", "▌", func(p *prompt.Model) { p.Look(prompt.Boxed) }},
	{"ruled", "❯", "", func(p *prompt.Model) { p.Look(prompt.Ruled) }},
	{"barred", "┃", "┃", func(p *prompt.Model) { p.Look(prompt.Barred) }},
	{"filled", "›", "", func(p *prompt.Model) { p.Look(prompt.Filled) }},
	{"dotted", ":", ":", func(p *prompt.Model) { p.StylesFunc(dotted) }},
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
