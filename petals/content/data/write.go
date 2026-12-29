// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"encoding/json/jsontext"
	"strconv"
	"strings"
	"unicode"

	"bloomfx.dev/petals/collection"
	"charm.land/lipgloss/v2"
)

// quote returns s as a string of JSON.
func quote(s string) string {
	// The only error is for text that isn't valid UTF-8, and b is then right but
	// for the characters that aren't.
	b, _ := jsontext.AppendQuote(nil, s) //nolint:errcheck // see above
	return string(b)
}

// maxShown is how many bytes of a key or value a row has at most. No terminal is
// wide enough for more, and a value can be megabytes long.
const maxShown = 1024

// writer writes a row's value with its styles.
type writer struct {
	b    strings.Builder
	ink  *Tokens
	yaml bool
	// space is set for a space before whatever is written next, if anything is.
	space bool
}

// put writes s, which has its styles.
func (w *writer) put(s string) {
	if w.space {
		w.b.WriteByte(' ')
		w.space = false
	}
	w.b.WriteString(s)
}

func (w *writer) punct(s string) { w.put(w.ink.Punct.Render(s)) }

// row writes the value of n, without what's inside it. text finds the text to
// highlight, if it isn't nil.
func (w *writer) row(n *node, r *collection.Row, text *finder) {
	of := n.of
	inKey, inValue := text.where(of.Key[:min(len(of.Key), maxShown)], of.Value[:min(len(of.Value), maxShown)])
	ks := w.ink.Key
	if r.Ancestor {
		ks = w.ink.Ancestor
	}
	switch {
	case n.parent != nil && n.parent.of.Kind == Object:
		w.text(of.Key, ks, inKey)
		w.punct(":")
		w.space = true
	case n.parent != nil && w.yaml:
		w.punct("-")
		w.space = true
	case n.parent == nil && w.yaml && r.Branch:
		w.punct("---")
		w.space = true
	}
	if w.yaml && of.Note != "" {
		w.put(w.ink.Note.Render(shown(of.Note)))
		w.space = true
	}
	switch {
	case !r.Branch:
		w.value(of, inValue)
		w.comma(n)
	case r.Expanded && !w.yaml:
		w.punct(opening(of.Kind))
	case !r.Expanded:
		w.folded(n)
		w.comma(n)
	}
	if !w.yaml && of.Note != "" {
		w.space = true
		w.put(w.ink.Note.Render(shown(of.Note)))
	}
}

// comma writes the comma after n, if there's one.
func (w *writer) comma(n *node) {
	if !w.yaml && n.parent != nil && n.index < len(n.parent.of.Children)-1 {
		w.punct(",")
	}
}

// folded writes what shows of an array or object that isn't expanded. For a
// document, or an object in an array, that's its first plain value, because it
// has no key to tell it from the others.
func (w *writer) folded(n *node) {
	of := n.of
	open, shut := opening(of.Kind), closing(of.Kind)
	if w.yaml {
		open, shut = "", ""
	}
	if of.Kind == Object && (n.parent == nil || n.parent.of.Kind == Array) {
		for i := range of.Children {
			c := &of.Children[i]
			if c.Kind == Object || c.Kind == Array || c.Kind == Null {
				continue
			}
			if open != "" {
				w.punct(open)
			}
			w.text(c.Key, w.ink.Key, nil)
			w.punct(": ")
			w.value(c, nil)
			if len(of.Children) > 1 {
				if !w.yaml {
					w.punct(",")
				}
				w.punct(" …")
			}
			if shut != "" {
				w.punct(shut)
			}
			return
		}
	}
	if !w.yaml {
		w.punct(open + "…" + shut)
	}
}

// value writes n, which is empty if it's an array or object. The letters at pos
// are highlighted.
func (w *writer) value(n *Node, pos []int) {
	switch n.Kind {
	case Array, Object:
		w.punct(opening(n.Kind) + closing(n.Kind))
	case String:
		w.text(n.Value, w.ink.String, pos)
	case Number:
		w.put(collection.Highlight(shown(n.Value), pos, w.ink.Number, w.ink.Match))
	case Bool:
		w.put(collection.Highlight(shown(n.Value), pos, w.ink.Bool, w.ink.Match))
	case Null:
		s := n.Value
		if s == "" {
			s = nullText
		}
		w.put(collection.Highlight(shown(s), pos, w.ink.Null, w.ink.Match))
	}
}

// text writes the string s in base, with the letters at pos highlighted. It has
// quotes, except in YAML where it can do without. What can't be printed is
// escaped.
func (w *writer) text(s string, base lipgloss.Style, pos []int) {
	cut := len(s) > maxShown
	if cut {
		s = strings.ToValidUTF8(s[:maxShown], "") // the cut can be inside a character
	}
	quoted := !w.yaml || !plain(s)
	if quoted {
		w.put(base.Render(`"`))
	}
	var part strings.Builder
	matched := false
	flush := func() {
		if part.Len() > 0 {
			st := base
			if matched {
				st = w.ink.Match
			}
			w.put(st.Render(part.String()))
			part.Reset()
		}
	}
	for i, r := range s {
		for len(pos) > 0 && pos[0] < i {
			pos = pos[1:]
		}
		if at := len(pos) > 0 && pos[0] == i; at != matched {
			flush()
			matched = at
		}
		if quoted && (r == '"' || r == '\\') {
			part.WriteByte('\\')
		}
		writeRune(&part, r)
	}
	flush()
	if cut {
		w.put(base.Render("…"))
	}
	if quoted {
		w.put(base.Render(`"`))
	}
}

// shown returns s with what can't be printed escaped, and cut if it's very long.
func shown(s string) string {
	if len(s) > maxShown {
		s = strings.ToValidUTF8(s[:maxShown], "") + "…"
	}
	if strings.IndexFunc(s, func(r rune) bool { return !printable(r) }) < 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		writeRune(&b, r)
	}
	return b.String()
}

// printable reports whether r shows as it is. The zero-width joiner does, because
// emoji are made with it. Others that take no space, such as those that change the
// direction of the text, don't.
func printable(r rune) bool { return unicode.IsPrint(r) || r == '\u200d' }

// writeRune writes r, escaped as in JSON if it can't be printed.
func writeRune(b *strings.Builder, r rune) {
	switch {
	case printable(r):
		b.WriteRune(r)
	case r == '\n':
		b.WriteString(`\n`)
	case r == '\t':
		b.WriteString(`\t`)
	case r == '\r':
		b.WriteString(`\r`)
	case r > 0xffff:
		q := strconv.QuoteRuneToASCII(r) // '\U000e0001'
		b.WriteString(q[1 : len(q)-1])
	default:
		b.WriteString(`\u`)
		h := strconv.FormatInt(int64(r), 16)
		b.WriteString("0000"[len(h):] + h)
	}
}

func opening(k Kind) string {
	if k == Array {
		return "["
	}
	return "{"
}

func closing(k Kind) string {
	if k == Array {
		return "]"
	}
	return "}"
}

// plain reports whether YAML reads s as this same string without quotes. It
// doubts some that would do, but never lets one through that wouldn't.
func plain(s string) bool {
	if s == "" || strings.TrimSpace(s) != s || strings.HasPrefix(s, "---") || strings.HasPrefix(s, "...") {
		return false
	}
	switch strings.ToLower(s) {
	case nullText, "~", "true", "false", "yes", "no", "on", "off", "y", "n", "<<", "=":
		return false
	}
	if _, ok := parseNumber(s); ok && strings.ContainsAny(s[:min(len(s), 2)], ".0123456789") {
		return false // but not "inf", which is a number only with a dot before it
	}
	if strings.ContainsRune("!&*|>%@`\"'#,[]{}", rune(s[0])) {
		return false
	}
	if strings.IndexByte("-?:", s[0]) >= 0 && (len(s) == 1 || s[1] == ' ') {
		return false
	}
	return !strings.Contains(s, ": ") && !strings.HasSuffix(s, ":") && !strings.Contains(s, " #") &&
		strings.IndexFunc(s, func(r rune) bool { return !printable(r) }) < 0
}
