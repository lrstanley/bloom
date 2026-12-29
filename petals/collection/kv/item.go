// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"cmp"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"github.com/charmbracelet/x/ansi"
)

// Item is a label and its value, or the [Heading] of a group. Its texts are
// plain. ANSI styles in them are dropped.
type Item struct {
	// Key identifies the item. It must be unique in the list, so that the
	// cursor and a revealed value stay with the item when [Model.SetItems]
	// replaces the items. If it's empty, Label is the key, so give a label
	// that's in several groups a Key in each.
	Key string
	// Label names the value.
	Label string
	// Value is the text beside the label. If there's nothing to show there at
	// all, the row shows [Styles.Empty].
	Value string
	// Tone is the tone of the value, for example [style.Success] for one
	// that's as it should be. [style.Neutral], the zero value, draws it as
	// plain text.
	Tone style.Tone
	// Mark goes before the value, in its tone, for example "●" for a status.
	Mark string
	// Badges go after the value, for example an item's tags.
	Badges []Badge
	// Note goes last, muted, for example how long the value has been so.
	Note string

	// Copy is what's copied. If it's empty, that's Value, or else the text of
	// the badges. Set it if the value is shown in a short form.
	Copy string
	// Secret shows a mask in place of the value until the user reveals it. It
	// can be copied without that.
	Secret bool

	// Wrap wraps the value onto as many lines as it needs, instead of cutting
	// it with "…". See [Model.Wrap] for every item at once.
	Wrap bool
	// Wide gives the item the whole width where the list has more than one
	// column, for a value that's too long for one.
	Wide bool
	// Child is drawn in place of the value, the badges and the note, for
	// example a progress bar. It gets the clicks that its own handlers take, and
	// a click anywhere else on the row copies Copy or Value, if either is set.
	// It isn't drawn for a Secret.
	Child bloom.Child

	heading bool
}

// Badge is a short label after a value, such as a tag, drawn in Tone.
type Badge struct {
	Text string
	Tone style.Tone
}

// Tags returns a neutral badge for each of texts.
func Tags(texts ...string) []Badge {
	out := make([]Badge, len(texts))
	for i, s := range texts {
		out[i].Text = s
	}
	return out
}

// Heading returns the heading of a group of items, which is the items after it,
// up to the next heading. It takes the whole width, and the cursor passes over
// it.
func Heading(title string) Item { return Item{Label: title, heading: true} }

// clean returns it with its key set, and without styles in its texts.
func clean(it Item) Item {
	it.Label, it.Value, it.Note, it.Mark = ansi.Strip(it.Label), ansi.Strip(it.Value), ansi.Strip(it.Note), ansi.Strip(it.Mark)
	it.Key = cmp.Or(it.Key, it.Label)
	if len(it.Badges) > 0 {
		badges := make([]Badge, len(it.Badges))
		for i, b := range it.Badges {
			badges[i] = Badge{Text: ansi.Strip(b.Text), Tone: b.Tone}
		}
		it.Badges = badges
	}
	return it
}

// copied returns the text that copying the item copies.
func (it *Item) copied() string {
	if s := cmp.Or(it.Copy, it.Value); s != "" || it.Child != nil {
		return s
	}
	texts := make([]string, len(it.Badges))
	for i, b := range it.Badges {
		texts[i] = b.Text
	}
	return strings.Join(texts, " ")
}
