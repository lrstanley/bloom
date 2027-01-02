// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package wires has the characters of lines that turn and meet, such as those from one task to
// the next. A cell of such a line is known by the sides that it goes on to, so that lines are
// joined by adding them up.
package wires

// Ways are the sides of a cell that a line goes on to.
type Ways uint8

// The sides of a cell.
const (
	Up Ways = 1 << iota
	Down
	Left
	Right

	// Across is a line from left to right, and Along one from top to bottom.
	Across = Left | Right
	Along  = Up | Down
)

var light = [...]string{
	0: " ", Up: "│", Down: "│", Along: "│", Left: "─", Right: "─", Across: "─",
	Up | Left: "╯", Up | Right: "╰", Down | Left: "╮", Down | Right: "╭",
	Along | Left: "┤", Along | Right: "├", Across | Up: "┴", Across | Down: "┬",
	Across | Along: "┼",
}

var heavy = [...]string{
	0: " ", Up: "┃", Down: "┃", Along: "┃", Left: "━", Right: "━", Across: "━",
	Up | Left: "┛", Up | Right: "┗", Down | Left: "┓", Down | Right: "┏",
	Along | Left: "┫", Along | Right: "┣", Across | Up: "┻", Across | Down: "┳",
	Across | Along: "╋",
}

// Glyph returns the character of a line that goes those ways, with round corners.
func (w Ways) Glyph() string { return light[w&(Across|Along)] }

// Heavy is [Ways.Glyph] for a thick line.
func (w Ways) Heavy() string { return heavy[w&(Across|Along)] }
