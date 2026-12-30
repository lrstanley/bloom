// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"strconv"
)

// Pen is what a series is drawn with. A mark gets the pen of its series in
// [Area.Pen].
type Pen struct {
	// Color is the color of lines and points. Nil is the terminal's text color.
	Color color.Color
	// Fill is the color of areas, such as the one under a line. It's Color
	// faded into the background, or Color itself where colors can't be mixed.
	Fill color.Color
	// Dash breaks up lines, to tell apart series that share a color.
	Dash Dash
	// Shape is what [Canvas.Point] draws, to tell apart series of points.
	Shape Shape
}

// Dash is the pattern a line is drawn in. The pattern has its place on the
// canvas, so it goes on from one piece of a line to the next.
type Dash uint8

// Dashes.
const (
	Solid Dash = iota
	Dashed
	Dotted
	DashDot
)

const numDashes = int(DashDot) + 1

var (
	dashNames = [numDashes]string{"solid", "dashed", "dotted", "dash-dot"}
	// dashKeys are the patterns as a legend shows them.
	dashKeys = [numDashes]string{"━━", "╍╍", "··", "━·"}
	// dashBits are the dots of each pattern that are drawn, as many as there
	// are bytes, over and over.
	dashBits = [numDashes]string{"#", "####  ", "#  ", "####  #  "}
)

// String returns the dash's name, such as "dash-dot".
func (d Dash) String() string {
	if int(d) < numDashes {
		return dashNames[d]
	}
	return "dash(" + strconv.Itoa(int(d)) + ")"
}

// Key returns two cells that show the pattern, such as "╍╍", for a legend.
func (d Dash) Key() string { return dashKeys[int(d)%numDashes] }

// on reports whether the pattern draws dot i, which is 0 or more.
func (d Dash) on(i int) bool {
	bits := dashBits[int(d)%numDashes]
	return bits[i%len(bits)] == '#'
}

// Shape is what a single value looks like. Each takes a cell.
type Shape uint8

// Shapes.
const (
	Circle   Shape = iota // ●
	Triangle              // ▲
	Diamond               // ◆
	Square                // ■
	Cross                 // ✕
	Star                  // ★
)

const numShapes = int(Star) + 1

var (
	shapeNames  = [numShapes]string{"circle", "triangle", "diamond", "square", "cross", "star"}
	shapeGlyphs = [numShapes]string{"●", "▲", "◆", "■", "✕", "★"}
)

// String returns the shape's name, such as "circle".
func (s Shape) String() string {
	if int(s) < numShapes {
		return shapeNames[s]
	}
	return "shape(" + strconv.Itoa(int(s)) + ")"
}

// Glyph returns the shape itself, such as "●".
func (s Shape) Glyph() string { return shapeGlyphs[int(s)%numShapes] }
