// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"encoding/binary"
	"hash/maphash"
	"strings"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Kind is what a [Block] is.
type Kind uint8

const (
	// Paragraph is a paragraph of text, also one in a list or a quote.
	Paragraph Kind = iota
	// Title is the heading of a section.
	Title
	// Code is a block of code.
	Code
	// Table is a table.
	Table
	// Image is a paragraph that has nothing but an image.
	Image
	// Divider is a line across the document.
	Divider
)

// Block is a part of a document that's drawn as one, for [View.Render].
type Block struct {
	Kind Kind
	// Text is what the block says, without markup. It's the code of a [Code] block, and
	// the description of an [Image].
	Text string
	// Level is the level of a [Title], from 1 to 6.
	Level int
	// ID is what a link in the document goes to the block by, without the "#", or empty.
	ID string
	// Lang is what language a [Code] block says it's in, such as "go", and Info all that
	// its first line says.
	Lang, Info string
	// URL is where an [Image] is.
	URL string
	// Rows are the cells of a [Table], the header first.
	Rows [][]string
}

// look is how a part of a text is written.
type look uint16

const (
	strong look = 1 << iota
	emphasis
	strike
	codeSpan
	keyCap
	underline
	image
)

// run is a part of a text that's written in one way.
type run struct {
	text string
	look look
	link int // which of the block's links it's in, from 1, or 0
}

// cell is a text that wraps on its own: a paragraph, or a cell of a table. at is where it
// starts in the text of its block.
type cell struct {
	at   int
	runs []run
}

func (c *cell) len() (n int) {
	for i := range c.runs {
		n += len(c.runs[i].text)
	}
	return n
}

// text returns what the cell says.
func (c *cell) text() string {
	if len(c.runs) == 1 {
		return c.runs[0].text
	}
	var b strings.Builder
	for i := range c.runs {
		b.WriteString(c.runs[i].text)
	}
	return b.String()
}

// link is a link in a block. from and to are where it is in the block's text.
type link struct {
	url      string
	from, to int
}

// marker is what goes before the first line of a list's item.
type marker uint8

const (
	noMarker marker = iota
	bullet
	number
	taskOpen
	taskDone
)

// lead is what's before a block for something that it's in: the bar of a quote, or the
// indent of a list's item.
type lead struct {
	quote bool
	tone  style.Tone // of a quote that's a note
	note  bool
	// The rest is for the item of a list. first is set on the block that has the marker.
	marker marker
	first  bool
	depth  int    // how many lists are around it
	text   string // of a number
	width  int
}

// block is a [Block] with what it takes to draw it.
type block struct {
	Block

	cells []cell // the text, or the cells of a table row by row
	cols  int    // how many a table has
	align []lipgloss.Position
	links []link
	image string // where the last image is that it has
	label bool   // it says what kind of note it's in

	leads []lead
	// gap is how many lines there are to the next block, and under how many of the leads
	// go on through them.
	gap, under int

	sum   uint64
	cache *cache
}

var seed = maphash.MakeSeed()

// hash sets the block's sum, which is the same for one that's drawn the same.
func (b *block) hash() {
	var h maphash.Hash
	h.SetSeed(seed)
	num := func(ns ...int) {
		var buf [8]byte
		for _, n := range ns {
			binary.LittleEndian.PutUint64(buf[:], uint64(n)) //nolint:gosec // Any number will do.
			_, _ = h.Write(buf[:])
		}
	}
	str := func(s string) { num(len(s)); _, _ = h.WriteString(s) }
	num(int(b.Kind), b.Level, b.cols, len(b.cells), len(b.links))
	str(b.Text)
	str(b.ID)
	str(b.Info)
	str(b.URL)
	for i := range b.cells {
		num(b.cells[i].at, len(b.cells[i].runs))
		for _, r := range b.cells[i].runs {
			num(len(r.text), int(r.look), r.link)
		}
	}
	for _, l := range b.links {
		str(l.url)
	}
	// What's before a block is drawn apart from it, but a quote has a look for its text, and
	// a note one for its label.
	for _, l := range b.leads {
		kind := 0
		if l.quote {
			kind = 1
		}
		if l.note {
			kind = 2 + int(l.tone)
		}
		num(kind)
	}
	if b.label {
		num(1)
	}
	for _, a := range b.align {
		num(int(a * 2))
	}
	b.sum = h.Sum64()
}
