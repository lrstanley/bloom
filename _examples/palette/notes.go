// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "strings"

// note is a note in the app, with its name and text.
type note struct{ name, text string }

func (n note) lines() []string { return strings.Split(strings.TrimSpace(n.text), "\n") }

var notes = []note{
	{"README.md", `# Notes
A place for the team's notes, kept as plain text.

## Layout
Each note is a file. Headings split it up,
and @ in the palette goes to one.

## Search
/ in the palette searches every note at once,
streaming in what it finds, a note at a time.

## Themes
The palette's Theme page tries each tint on
as the cursor rests on it.`},
	{"standup.md", `# Standup
## Monday
- palette: pages and modes
- table: resizing columns

## Tuesday
- palette: streaming search
- tree: lazy loading, reviewed

## Wednesday
- release notes for the petals
- fix the theme flicker on resize`},
	{"release.md", `# Release
## Checklist
- tag the petals module
- record every tour again
- update the changelog

## Highlights
- a command palette, with pages and modes
- a table that sorts and resizes
- themes from the terminal's own colors`},
	{"ideas.md", `# Ideas
## Palette
- fuzzy search over every action
- a page of themes, previewed live
- prefix modes: > : @ /

## Later
- a calendar petal
- a color picker
- drag and drop between lists`},
	{"meeting.md", `# Meeting
## Agenda
- the search index
- theme picker feedback

## Decisions
- search streams results in
- the palette keeps recent commands

## Follow up
- review the palette's keymap IDs`},
	{"todo.md", `# Todo
- [x] palette layout
- [x] recent commands
- [ ] search across notes
- [ ] themes for 16 colors
- [ ] reduced motion check`},
}

// noteOf returns the note with the given name, or the first note if there
// is none.
func noteOf(name string) note {
	for _, n := range notes {
		if n.name == name {
			return n
		}
	}
	return notes[0]
}
