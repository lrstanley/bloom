// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/findbar"
	tea "charm.land/bubbletea/v2"
)

// maxMatches is how many matches a search finds at most.
const maxMatches = 100_000

// ErrQuery is returned by [View.Find] for a query of bytes that has something else in it
// than hexadecimal digits.
var ErrQuery = errors.New("hex: not hexadecimal digits")

// Query is what the find bar looks for.
type Query struct {
	Text string
	// Bytes takes Text as hexadecimal digits, such as "7f 45" or "0x7f45", and not as text.
	// The digit of a byte that isn't all there yet is left out.
	Bytes bool
	// Case makes it matter whether letters are upper case. Without it, that matters only if
	// Text has upper-case letters itself.
	Case bool
}

// compile returns the bytes to look for, and whether the case of ASCII letters doesn't
// matter. They're in lower case then.
func (q Query) compile() (pattern []byte, fold bool, err error) {
	if !q.Bytes {
		if q.Case || strings.ContainsFunc(q.Text, unicode.IsUpper) {
			return []byte(q.Text), false, nil
		}
		return []byte(q.Text), true, nil
	}
	var high byte
	half := false
	for _, word := range strings.FieldsFunc(q.Text, func(r rune) bool { return unicode.IsSpace(r) || r == ',' }) {
		for _, c := range []byte(strings.TrimPrefix(strings.ToLower(word), "0x")) {
			d := strings.IndexByte(digits, c)
			switch {
			case d < 0:
				return nil, false, ErrQuery
			case half:
				pattern = append(pattern, high<<4|byte(d)) //nolint:gosec // it's below 16
			default:
				high = byte(d) //nolint:gosec // it's below 16
			}
			half = !half
		}
	}
	return pattern, false, nil
}

// search is what's looked for, and where it is.
type search struct {
	pattern []byte
	fold    bool
	found   []int // the offsets of the matches, in order
	at      int   // the index of the match that was gone to, or -1
}

// find finds all matches anew. They don't overlap.
func (s *search) find(data []byte) {
	s.found, s.at = s.found[:0], -1
	n := len(s.pattern)
	if n == 0 {
		return
	}
	index := func(off int) int {
		if i := bytes.Index(data[off:], s.pattern); i >= 0 {
			return off + i
		}
		return -1
	}
	if s.fold {
		index = folded(data, s.pattern)
	}
	for off := 0; len(s.found) < maxMatches; off += n {
		if off = index(off); off < 0 {
			return
		}
		s.found = append(s.found, off)
	}
}

// folded returns a function that returns where pattern, which is in lower case, is next in
// data, in either case, from an offset on, or -1. The offsets it's given must not go back: it
// keeps where each case of the first letter is next, so that all calls together read the
// data once.
func folded(data, pattern []byte) func(off int) int {
	lower := pattern[0]
	upper := lower
	if lower >= 'a' && lower <= 'z' {
		upper -= 'a' - 'A'
	}
	next := func(c byte, off int) int {
		if i := bytes.IndexByte(data[off:], c); i >= 0 {
			return off + i
		}
		return len(data)
	}
	l, u := -1, -1
	if upper == lower {
		u = len(data)
	}
	return func(off int) int {
		for ; ; off = min(l, u) + 1 {
			if l < off {
				l = next(lower, off)
			}
			if u < off {
				u = next(upper, off)
			}
			at := min(l, u)
			if at+len(pattern) > len(data) {
				return -1
			}
			if equalFold(data[at:at+len(pattern)], pattern) {
				return at
			}
		}
	}
}

// equalFold reports whether a is b, which is in lower case, but for the case of ASCII
// letters.
func equalFold(a, b []byte) bool {
	for i, c := range a {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != b[i] {
			return false
		}
	}
	return true
}

// near returns the index of the first match that ends after off.
func (s *search) near(off int) int {
	i, _ := slices.BinarySearch(s.found, off-len(s.pattern)+1)
	return i
}

// step goes to the first match that starts at off or after it, or the last that starts
// before it, around the ends of the data.
func (s *search) step(off int, next bool) bool {
	n := len(s.found)
	if n == 0 {
		return false
	}
	i, _ := slices.BinarySearch(s.found, off)
	if !next {
		i += n - 1
	}
	s.at = i % n
	return true
}

// Find looks for q, and goes to the first match at the cursor or after it. It returns
// [ErrQuery] if q has bytes that can't be read.
func (v *View) Find(q Query) error {
	v.find.q, v.find.from = q, v.at
	v.find.text.SetValue(q.Text)
	v.seek()
	return v.find.err
}

// EndSearch closes the find bar and ends the search.
func (v *View) EndSearch() *View {
	v.find.shown, v.find.typed = false, false
	v.focusFind()
	v.search = search{at: -1}
	return v
}

// Query returns what was last looked for.
func (v *View) Query() Query { return v.find.q }

// Matches returns the number of the match that was gone to, from 1, or 0 if none was, and
// how many there are. No more than 100,000 are found.
func (v *View) Matches() (at, total int) { return v.search.at + 1, len(v.search.found) }

// Next goes to the next match after the cursor, around the end of the data, and reports
// whether there is one.
func (v *View) Next() bool { return v.toMatch(v.at+1, true) }

// Prev goes to the match before the cursor, around the start of the data, and reports
// whether there is one.
func (v *View) Prev() bool { return v.toMatch(v.at, false) }

func (v *View) toMatch(off int, next bool) bool {
	if !v.search.step(off, next) {
		return false
	}
	v.Go(v.search.found[v.search.at])
	return true
}

// seek looks for the query, and goes to the first match from where the bar was opened.
func (v *View) seek() {
	fd, s := &v.find, &v.search
	s.pattern, s.fold, fd.err = fd.q.compile()
	s.find(v.data)
	v.toMatch(fd.from, true)
}

// finder is the find bar.
type finder struct {
	keys  key.Keys[code.FindKeyMap]
	text  *input.Text
	q     Query
	err   error
	shown bool // the bar is there
	typed bool // and keys go to it
	from  int  // where to look from
}

func newFinder(v *View) finder {
	return finder{
		keys: key.NewKeys(code.DefaultFindKeyMap()),
		text: findbar.NewField("find").OnChange(func(m input.ChangeMsg) tea.Cmd {
			return v.moving(func() { v.find.q.Text = m.Value; v.seek() })
		}),
	}
}

// OpenFind opens the find bar under the bytes and puts the typing there, with the last
// query. It looks for bytes if the cursor is among the digits, and otherwise for text. The /
// key does the same.
func (v *View) OpenFind() *View {
	fd := &v.find
	if was := fd.q.Bytes; !fd.shown {
		if fd.q.Bytes = v.Pane() == Digits; fd.q.Bytes != was {
			fd.q.Text = ""
		}
	}
	fd.from, fd.shown, fd.typed = v.at, true, true
	fd.text.SetValue(fd.q.Text)
	v.focusFind()
	fd.text.Editor().SelectAll() // so that typing starts over
	v.seek()
	return v
}

// FindOpen reports whether the find bar is shown. After enter, it's still shown, but the
// keys go to the view again.
func (v *View) FindOpen() bool { return v.find.shown }

// Finding reports whether what's typed goes to the find bar.
func (v *View) Finding() bool { return v.find.typed }

// FindKeyMap sets the keys of the find bar. Those for replacing, whole words and regular
// expressions do nothing.
func (v *View) FindKeyMap(km code.FindKeyMap) *View { v.find.keys.Set(km); return v }

// focusFind has the field take the keys while it's typed in.
func (v *View) focusFind() {
	if v.find.typed && (v.focus != nil || v.focused) {
		v.find.text.Focus()
	} else {
		v.find.text.Blur()
	}
}

// findHandlers returns the keys of the bar, which go before those of its field.
func (v *View) findHandlers() []key.Handler {
	fd := &v.find
	km := fd.keys.Get()
	option := func(b key.Binding, set *bool) key.Handler {
		return v.do(b, func() { *set = !*set; v.seek() })
	}
	return []key.Handler{
		v.do(km.Next, func() { v.Next() }),
		v.do(km.Prev, func() { v.Prev() }),
		v.do(km.Done, func() {
			fd.typed = false
			v.focusFind()
			if fd.q.Text == "" {
				v.EndSearch()
			}
		}),
		option(km.Case, &fd.q.Case),
		option(v.keys.Get().FindBytes, &fd.q.Bytes),
		v.do(km.Close, func() { v.EndSearch() }),
	}
}

// findBar returns the bar, or nil if it's closed.
func (v *View) findBar(st *Styles) bloom.Child {
	fd := &v.find
	if !fd.shown {
		return nil
	}
	hint := "find text"
	if fd.q.Bytes {
		hint = "find bytes, such as 7f 45"
	}
	fd.text.Placeholder(hint).Intercept(v.findHandlers()...)
	at, n := v.Matches()
	bar := findbar.Bar{
		ID: v.id, Field: fd.text, OnField: func() { fd.typed = true; v.focusFind() },
		Look: findbar.Look{
			Sign: st.FindSign, Label: st.FindLabel, Option: st.FindOption, OptionOn: st.FindOptionOn,
			Count: st.FindCount, Error: st.FindError,
		},
		Err: fd.err, At: at, Total: n, Max: maxMatches, Case: &fd.q.Case, Bytes: &fd.q.Bytes,
		Changed: func() tea.Cmd { return v.moving(v.seek) },
		Move: func(next bool) tea.Cmd {
			return v.moving(func() {
				if next {
					v.Next()
				} else {
					v.Prev()
				}
			})
		},
		Close: func() { v.EndSearch() },
	}
	if fd.q.Bytes {
		bar.Case = nil
	}
	return bloom.Box(st.Find, bar.Row())
}
