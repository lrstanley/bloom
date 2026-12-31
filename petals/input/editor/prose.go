// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"strings"
	"unicode/utf8"

	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/safe"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// prose draws text that's said about the code. It takes the parts of Markdown that such
// text has: code, links, headings, and strong or emphasized words. The rest it shows as it
// is, so plain text stays the same.
func (e *Editor) prose(s string) string {
	var out []string
	add := func(line string) {
		if line != "" || len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, line)
		}
	}
	var l *lang.Language // of the code that the line is in
	var state syntax.State
	for line := range strings.SplitSeq(safe.Lines(s), "\n") {
		text := strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(text, "```"); ok {
			if l != nil {
				l = nil
				continue
			}
			name, _, _ = strings.Cut(strings.TrimSpace(name), " ")
			if l = lang.Find(name); name == "" || l == nil {
				l = e.lang
			}
			state = 0
			continue
		}
		switch {
		case l != nil:
			var tokens []syntax.Token
			tokens, state = l.Line(state, line, nil)
			add(e.paint(line, tokens, 0, 0, lipgloss.Style{}))
		case text == "", strings.Trim(text, "-") == "" && len(text) > 2, strings.Trim(text, "*") == "" && len(text) > 2:
			add("")
		case strings.HasPrefix(line, "\t"), strings.HasPrefix(line, "    "):
			add(e.snippet(line))
		case text[0] == '#':
			if title := strings.TrimLeft(text, "#"); strings.HasPrefix(title, " ") {
				add(e.inline(strings.TrimSpace(title), lipgloss.NewStyle().Bold(true)))
				continue
			}
			fallthrough
		default:
			add(e.inline(strings.TrimRight(line, " \t"), lipgloss.NewStyle()))
		}
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// snippet draws a line of code on its own.
func (e *Editor) snippet(s string) string {
	tokens, _ := e.lang.Line(0, s, nil)
	return e.paint(s, tokens, 0, 0, lipgloss.Style{})
}

// paint draws code in the colors of the text. What's between from and to is drawn in mark.
func (e *Editor) paint(s string, tokens []syntax.Token, from, to int, mark lipgloss.Style) string {
	var b strings.Builder
	put := func(start, end int, k syntax.Kind) {
		is := e.view.CodeStyle(k)
		look := lipgloss.NewStyle().Foreground(is.GetForeground()).Bold(is.GetBold()).Italic(is.GetItalic())
		for start < end {
			stop, in := end, start >= from && start < to
			switch {
			case in:
				stop = min(end, to)
			case start < from:
				stop = min(end, from)
			}
			if in {
				b.WriteString(mark.Render(s[start:stop]))
			} else {
				b.WriteString(look.Render(s[start:stop]))
			}
			start = stop
		}
	}
	at := 0
	for _, t := range tokens {
		put(at, t.Start, syntax.Plain)
		put(max(at, t.Start), t.End, t.Kind)
		at = max(at, t.End)
	}
	put(at, len(s), syntax.Plain)
	return b.String()
}

// inline draws a line of prose in look.
func (e *Editor) inline(s string, look lipgloss.Style) string {
	var b strings.Builder
	from, before := 0, ' '
	flush := func(to int) {
		if from < to {
			b.WriteString(look.Render(s[from:to]))
		}
	}
	for i := 0; i < len(s); {
		out, n := "", 0
		switch s[i] {
		case '\\':
			if i+1 < len(s) && strings.IndexByte("\\`*_{}[]()#+-.!<>|~\"'&:$/", s[i+1]) >= 0 {
				out, n = look.Render(s[i+1:i+2]), 2
			}
		case '`':
			if end := strings.IndexByte(s[i+1:], '`'); end > 0 {
				out, n = e.snippet(s[i+1:i+1+end]), end+2
			}
		case '*', '_':
			out, n = e.emphasis(s[i:], before, look)
		case '[':
			out, n = e.link(s[i:], look)
		}
		if n == 0 {
			r, size := utf8.DecodeRuneInString(s[i:])
			before = r
			i += size
			continue
		}
		flush(i)
		b.WriteString(out)
		i += n
		from, before = i, 'a'
	}
	flush(len(s))
	return b.String()
}

// emphasis draws a word at the start of s that has * or _ around it, and returns how much
// of s that is.
func (e *Editor) emphasis(s string, before rune, look lipgloss.Style) (out string, n int) {
	mark := s[:1]
	if strings.HasPrefix(s[1:], mark) {
		mark = s[:2]
	}
	rest := s[len(mark):]
	end := strings.Index(rest, mark)
	if wordy(before) || end <= 0 || rest[0] == ' ' || rest[end-1] == ' ' {
		return "", 0
	}
	if r, _ := utf8.DecodeRuneInString(rest[end+len(mark):]); wordy(r) {
		return "", 0
	}
	if len(mark) == 2 { //nolint:mnd // The two of them are strong.
		look = look.Bold(true)
	} else {
		look = look.Italic(true)
	}
	return e.inline(rest[:end], look), end + 2*len(mark)
}

// link draws a link at the start of s, and returns how much of s that is.
func (e *Editor) link(s string, look lipgloss.Style) (out string, n int) {
	mid := strings.Index(s, "](")
	if mid < 0 || strings.ContainsRune(s[1:mid], '[') {
		return "", 0
	}
	n = strings.IndexByte(s[mid:], ')')
	if n < 0 {
		return "", 0
	}
	text, url := e.inline(s[1:mid], look.Foreground(e.view.CodeStyle(syntax.Link).GetForeground())), s[mid+2:mid+n]
	// Others could start a program.
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
		text = ansi.SetHyperlink(url) + text + ansi.ResetHyperlink()
	}
	return text, mid + n + 1
}
