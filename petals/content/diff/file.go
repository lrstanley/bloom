// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"errors"
	"iter"
	"slices"
	"strconv"
	"strings"
)

// Op is what happened to a line.
type Op uint8

const (
	// Same is for a line that's in both texts.
	Same Op = iota
	// Removed is for one that's only in the old text, and Added for one that's only in
	// the new one.
	Removed
	Added
)

var opNames = [...]string{"same", "removed", "added"}

// String returns the name, such as "added".
func (o Op) String() string { return name(opNames[:], uint8(o), "op") }

// Line is a line of a [Hunk].
type Line struct {
	Op Op
	// Text is the line without its newline. It can end in "\r".
	Text string
	// NoNewline is set for the last line of a text that doesn't end in a newline.
	NoNewline bool
}

// Hunk is lines that changed, with a few around them that didn't.
type Hunk struct {
	// Old and New are the numbers of the first line in each text, counted from 1. If the
	// hunk has no lines of a text, it's the number of the line before, as in a patch.
	Old, New int
	// Section is what the lines are in, such as the first line of a function.
	Section string
	Lines   []Line
}

// Counts returns how many lines of each text the hunk has.
func (h *Hunk) Counts() (before, after int) {
	for i := range h.Lines {
		if h.Lines[i].Op != Added {
			before++
		}
		if h.Lines[i].Op != Removed {
			after++
		}
	}
	return before, after
}

// Stat returns how many lines the hunk adds and removes.
func (h *Hunk) Stat() (added, removed int) {
	for i := range h.Lines {
		switch h.Lines[i].Op {
		case Added:
			added++
		case Removed:
			removed++
		case Same:
		}
	}
	return added, removed
}

// start returns the index in each text of the first line at or after the hunk.
func (h *Hunk) start() (before, after int) {
	before, after = h.Counts()
	return first(h.Old, before), first(h.New, after)
}

func first(number, count int) int {
	if count > 0 {
		number--
	}
	return max(number, 0)
}

// number is the opposite of first.
func number(index, count int) int {
	if count > 0 {
		index++
	}
	return index
}

// Status is what happened to a file.
type Status uint8

const (
	// Modified is for a file whose text or mode changed.
	Modified Status = iota
	Created
	Deleted
	// Renamed and Copied are for a file that has the text of another one, maybe with
	// changes.
	Renamed
	Copied
)

var statusNames = [...]string{"modified", "created", "deleted", "renamed", "copied"}

// String returns the name, such as "renamed".
func (s Status) String() string { return name(statusNames[:], uint8(s), "status") }

func name(names []string, i uint8, kind string) string {
	if int(i) < len(names) {
		return names[i]
	}
	return kind + "(" + strconv.Itoa(int(i)) + ")"
}

// File is the changes to one file. Get one from [Compare] or [Parse].
type File struct {
	// Old and New are the names of the file before and after. Old is empty for a file
	// that was created, and New for one that was deleted.
	Old, New string
	// OldMode and NewMode are its modes, such as "100644", where a patch says them.
	OldMode, NewMode string
	// Copied is set if Old is still there. Otherwise the file was renamed if the names
	// differ.
	Copied bool
	// Binary is set for a file that isn't text, whose changes a patch leaves out.
	Binary bool
	Hunks  []Hunk

	// text are both texts, if all of them is known.
	text *texts
}

// texts are all of the lines of the old and the new text.
type texts struct{ before, after []Line }

// Name returns the name of the file, which is the old one if it was deleted.
func (f *File) Name() string {
	if f.New == "" {
		return f.Old
	}
	return f.New
}

// Status returns what happened to the file.
func (f *File) Status() Status {
	switch {
	case f.Old == "" && f.New != "":
		return Created
	case f.New == "" && f.Old != "":
		return Deleted
	case f.Copied:
		return Copied
	case f.Old != f.New:
		return Renamed
	}
	return Modified
}

// Stat returns how many lines the file's hunks add and remove.
func (f *File) Stat() (added, removed int) {
	for i := range f.Hunks {
		a, r := f.Hunks[i].Stat()
		added, removed = added+a, removed+r
	}
	return added, removed
}

// Lines returns the lines of the hunks as a [View] shows them and finds something in them, one
// after another.
func (f *File) Lines() iter.Seq[string] {
	crlf := f.crlf()
	return func(yield func(string) bool) {
		for i := range f.Hunks {
			for _, l := range f.Hunks[i].Lines {
				if crlf {
					l.Text = strings.TrimSuffix(l.Text, "\r")
				}
				if !yield(l.Text) {
					return
				}
			}
		}
	}
}

// crlf reports whether every line of the hunks ends in "\r\n".
func (f *File) crlf() bool {
	for i := range f.Hunks {
		for _, l := range f.Hunks[i].Lines {
			if !l.NoNewline && !strings.HasSuffix(l.Text, "\r") {
				return false
			}
		}
	}
	return len(f.Hunks) > 0
}

// Text returns the texts before and after. ok is false for a file from a patch, which has
// only some of the lines, until it's given the rest with [File.WithOld].
func (f *File) Text() (before, after string, ok bool) {
	if f.text == nil {
		return "", "", false
	}
	return join(f.text.before), join(f.text.after), true
}

// ErrMismatch is returned by [File.WithOld] for a text that the hunks aren't of.
var ErrMismatch = errors.New("the text doesn't have the lines of the patch")

// WithOld returns the file with all of its text, so that a [View] can show the lines
// between the hunks too. text is that of the file before the changes. It's an
// [ErrMismatch] if the hunks don't fit it.
func (f *File) WithOld(text string) (File, error) {
	before := split(text)
	after, ok := apply(before, f.Hunks)
	if !ok || f.Binary {
		return *f, ErrMismatch
	}
	out := *f
	out.text = &texts{before: before, after: after}
	return out, nil
}

// Revert returns the file without the changes of a hunk, by its index. The numbers of the
// hunks after it, and the new text that [File.Text] returns, change with it. A file that
// was created or deleted isn't anymore after its last hunk.
func (f *File) Revert(hunk int) File {
	if hunk < 0 || hunk >= len(f.Hunks) {
		return *f
	}
	out := *f
	added, removed := f.Hunks[hunk].Stat()
	out.Hunks = slices.Delete(slices.Clone(f.Hunks), hunk, hunk+1)
	for i := hunk; i < len(out.Hunks); i++ {
		out.Hunks[i].New += removed - added
	}
	if len(out.Hunks) == 0 {
		switch f.Status() {
		case Created:
			out.Old, out.OldMode = f.New, f.NewMode
		case Deleted:
			out.New, out.NewMode = f.Old, f.OldMode
		case Modified, Renamed, Copied:
		}
	}
	if f.text != nil {
		after, _ := apply(f.text.before, out.Hunks)
		out.text = &texts{before: f.text.before, after: after}
	}
	return out
}

// apply makes the changes of hunks to lines, and reports whether they fit.
func apply(lines []Line, hunks []Hunk) (out []Line, ok bool) {
	at := 0
	for i := range hunks {
		h := &hunks[i]
		from, to := h.start()
		if from < at || from > len(lines) {
			return nil, false
		}
		out = append(out, lines[at:from]...)
		if to != len(out) {
			return nil, false // the numbers of the new text are wrong
		}
		at = from
		for _, l := range h.Lines {
			if l.Op != Added {
				if at >= len(lines) || lines[at].Text != l.Text || lines[at].NoNewline != l.NoNewline {
					return nil, false
				}
				at++
			}
			if l.Op != Removed {
				out = append(out, Line{Text: l.Text, NoNewline: l.NoNewline})
			}
		}
	}
	return append(out, lines[at:]...), true
}

// split returns the lines of a text.
func split(text string) []Line {
	if text == "" {
		return nil
	}
	out := make([]Line, 0, strings.Count(text, "\n")+1)
	for {
		line, rest, more := strings.Cut(text, "\n")
		out = append(out, Line{Text: line, NoNewline: !more})
		if rest == "" {
			return out
		}
		text = rest
	}
}

func join(lines []Line) string {
	n := 0
	for i := range lines {
		n += len(lines[i].Text) + 1
	}
	var b strings.Builder
	b.Grow(n)
	for i := range lines {
		b.WriteString(lines[i].Text)
		if !lines[i].NoNewline {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
