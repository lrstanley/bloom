// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // Commands are clearest by their names.
package vim

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

var errRange = errors.New("not a valid range")

// address reads a line at the start of s, such as "12", "$" or "'a+3", and returns what
// comes after it. ok reports whether there was one.
func (k *Keys) address(e *editor.Editor, s string) (line int, rest string, ok bool, err error) {
	line = k.head(e).Line
	digits := func() (n int, found bool) {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == 0 {
			return 0, false
		}
		n, err = strconv.Atoi(s[:i])
		s = s[i:]
		return n, true
	}
	switch {
	case s == "":
		return line, s, false, nil
	case s[0] == '.':
		s, ok = s[1:], true
	case s[0] == '$':
		line, s, ok = e.Buffer().Len()-1, s[1:], true
	case s[0] == '\'' && len(s) > 1:
		p, there := k.marks[s[1:2]]
		if !there {
			return 0, s, false, errRange
		}
		line, s, ok = p.Line, s[2:], true
	default:
		var n int
		if n, ok = digits(); ok {
			line = n - 1
		}
	}
	for err == nil && s != "" && (s[0] == '+' || s[0] == '-') {
		d := 1
		if s[0] == '-' {
			d = -1
		}
		s, ok = s[1:], true
		n, there := digits()
		if !there {
			n = 1
		}
		line += d * n
	}
	return line, s, ok, err
}

// lines reads the range at the start of a command. given reports whether there is one.
func (k *Keys) lines(e *editor.Editor, s string) (from, to int, rest string, given bool, err error) {
	s = strings.TrimLeft(s, " :")
	last := e.Buffer().Len() - 1
	if after, ok := strings.CutPrefix(s, "%"); ok {
		return 0, last, after, true, nil
	}
	from, s, given, err = k.address(e, s)
	to = from
	if after, ok := strings.CutPrefix(s, ","); ok && err == nil {
		given = true
		to, s, _, err = k.address(e, after)
	}
	if from > to {
		from, to = to, from
	}
	return min(max(from, 0), last), min(max(to, 0), last), s, given, err
}

// command runs what was typed after a colon.
func (k *Keys) command(e *editor.Editor, s string) tea.Cmd {
	from, to, s, given, err := k.lines(e, s)
	if err != nil {
		failed(e, err.Error())
		return nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		if given {
			k.jumped(e)
			k.settle(e, text{e.Buffer()}.first(to))
		}
		return nil
	}
	i := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	if i < 0 {
		i = len(s)
	}
	if i == 0 {
		i = 1 // a sign, such as >
	}
	name, args := s[:i], s[i:]
	bang := strings.HasPrefix(args, "!")
	args = strings.TrimSpace(strings.TrimPrefix(args, "!"))
	readOnly := e.IsReadOnly()
	switch {
	case name == "noh" || name == "nohlsearch":
		e.View().CloseFind()
	case name == "set" || name == "se":
		k.set(e, args)
	case name == "u" || name == "undo":
		e.Undo()
		k.settle(e, e.Caret())
	case name == "red" || name == "redo":
		e.Redo()
		k.settle(e, e.Caret())
	case readOnly && slices.Contains([]string{"s", "substitute", "d", "delete", "sort", "j", "join", ">", "<"}, name):
		failed(e, "the text is read-only")
	case name == "s" || name == "substitute":
		k.substitute(e, from, to, args)
	case name == "d" || name == "delete":
		return k.apply(e, &command{op: "d"}, []bloom.Range{{Anchor: pos{Line: from}, Head: pos{Line: to}}}, Normal, true)
	case name == "y" || name == "yank":
		return k.apply(e, &command{op: "y"}, []bloom.Range{{Anchor: pos{Line: from}, Head: pos{Line: to}}}, Normal, true)
	case name == "j" || name == "join":
		e.JoinLines(from, to, !bang)
		k.settle(e, text{e.Buffer()}.first(from))
	case name == ">" || name == "<":
		n := 1 + strings.Count(args, name)
		if name == "<" {
			n = -n
		}
		e.Indent(from, to, n)
		k.settle(e, e.Caret())
	case name == "sort":
		if !given {
			from, to = 0, e.Buffer().Len()-1
		}
		k.sort(e, from, to, bang, strings.Contains(args, "u"))
	default:
		msg := CommandMsg{ID: e.ID(), Name: name, Bang: bang, Args: args}
		if k.onCommand != nil {
			return k.onCommand(msg)
		}
		return func() tea.Msg { return msg }
	}
	return nil
}

// set changes an option, as :set does.
func (k *Keys) set(e *editor.Editor, args string) {
	v := e.View()
	for a := range strings.FieldsSeq(args) {
		opt, off := strings.CutPrefix(a, "no")
		if name, value, ok := strings.Cut(a, "="); ok {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				failed(e, "not a number: "+a)
				return
			}
			opt, off = name, false
			switch name {
			case "tabstop", "ts":
				e.TabWidth(n)
				continue
			case "scrolloff", "so":
				e.ScrollMargin(n)
				continue
			}
		}
		switch opt {
		case "number", "nu":
			if off {
				v.Numbers(code.NoNumbers)
			} else {
				v.Numbers(code.Absolute)
			}
		case "relativenumber", "rnu":
			if off {
				v.Numbers(code.Absolute)
			} else {
				v.Numbers(code.Relative)
			}
		case "wrap":
			v.Wrap(!off)
		case "list":
			if off {
				v.Whitespace(code.HideWhitespace)
			} else {
				v.Whitespace(code.AllWhitespace)
			}
		case "readonly", "ro":
			e.ReadOnly(!off)
		default:
			failed(e, "no such option: "+a)
			return
		}
	}
}

// substitute runs :s, whose arguments are like "/what/with/gi".
func (k *Keys) substitute(e *editor.Editor, from, to int, args string) {
	sep, size := utf8.DecodeRuneInString(args)
	if args == "" || unicode.IsLetter(sep) || unicode.IsSpace(sep) || sep == '\\' {
		failed(e, "use it like s/what/with/g")
		return
	}
	parts := []string{""}
	rest := args[size:]
	for rest != "" && len(parts) < 4 {
		r, n := utf8.DecodeRuneInString(rest)
		switch {
		case r == sep:
			parts = append(parts, "")
		case r == '\\' && strings.HasPrefix(rest[n:], string(sep)):
			parts[len(parts)-1] += string(sep)
			n += utf8.RuneLen(sep)
		case r == '\\' && len(rest) > n:
			_, m := utf8.DecodeRuneInString(rest[n:])
			parts[len(parts)-1] += rest[:n+m]
			n += m
		default:
			parts[len(parts)-1] += rest[:n]
		}
		rest = rest[n:]
	}
	parts = append(parts, "", "")
	what, flags := parts[0], parts[2]
	if what == "" {
		what = e.View().Query().Text
	}
	if strings.Contains(flags, "i") {
		what = "(?i)" + what
	}
	re, err := regexp.Compile(what)
	if err != nil {
		failed(e, err.Error())
		return
	}
	var count int
	with := template(parts[1])
	if strings.Contains(flags, "g") {
		count = e.ReplaceAll(re, from, to, with)
	} else {
		count = e.ReplaceFirst(re, from, to, with)
	}
	if count == 0 {
		failed(e, "nothing matches "+parts[0])
		return
	}
	k.settle(e, text{e.Buffer()}.first(min(to, e.Buffer().Len()-1)))
	said(e, strconv.Itoa(count)+" replaced")
}

// template turns what vim puts in for a match, such as "<\1&>", into that of
// [regexp.Regexp.Expand].
func template(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '$':
			b.WriteString("$$")
		case c == '&':
			b.WriteString("${0}")
		case c == '\\' && i+1 < len(s):
			i++
			switch d := s[i]; {
			case d >= '0' && d <= '9':
				b.WriteString("${" + string(d) + "}")
			case d == 'n' || d == 'r':
				b.WriteByte('\n')
			case d == 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(d)
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (k *Keys) sort(e *editor.Editor, from, to int, reverse, unique bool) {
	b := e.Buffer()
	end := pos{Line: to, Col: len(b.Text(to))}
	lines := strings.Split(b.TextIn(pos{Line: from}, end), "\n")
	slices.SortStableFunc(lines, func(a, b string) int {
		if reverse {
			return strings.Compare(b, a)
		}
		return strings.Compare(a, b)
	})
	if unique {
		lines = slices.Compact(lines)
	}
	e.Edit(bloom.Edit{From: pos{Line: from}, To: end, Text: strings.Join(lines, "\n")})
	k.settle(e, pos{Line: from})
}
