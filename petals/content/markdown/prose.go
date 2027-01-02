// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"regexp"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
)

// Prose shows Markdown as a part of something longer that scrolls, and while it's still
// being written. Make one with [View.Prose]. It's what a conversation of package
// [bloomfx.dev/petals/content/chat] draws its messages with:
//
//	md := markdown.New("")
//	m.chat = chat.New().Format(func(chat.Role) chat.Prose { return md.Prose() })
type Prose struct {
	v    *View
	part bool // the text is still being written

	// kept are the blocks of the first cut bytes of the text, which what comes after them
	// doesn't change.
	kept []*block
	cut  int

	styles *styled.Shared[Styles]
}

// Prose returns what shows a text in the way that v is set to when it's called. It doesn't
// scroll by itself, and has no title, sidebar or keys. Its text is selected along with what's
// around it, if that is selectable. It shows all of the text, also what would be data at the
// start of a file.
//
// All those of one view share its styles. So for many texts, make one view, and a Prose for
// each.
func (v *View) Prose() *Prose {
	p := *v
	p.id, p.styles, p.focused, p.focus = bloom.NewID("markdown"), nil, false, nil
	p.src, p.blocks, p.heads, p.ids, p.laid = "", nil, nil, nil, laid{}
	p.pos, p.pinned, p.target, p.hover, p.pressed, p.copied = pos{}, "", target{}, target{}, press{}, copied{}
	p.search = search{}
	return &Prose{v: &p, styles: v.styles.Share()}
}

// SetText sets the text. Pass false for done while more is to come. The text is then read
// only from the last block that can still change, so adding to a long one costs no more
// than adding to a short one, unless it's all one list or table. Once it's done, all of it is read, for what depends on the
// text after it, such as a link whose address is at the end.
func (p *Prose) SetText(text string, done bool) {
	if text == p.v.src && done != p.part {
		return
	}
	was := p.v.src
	grown := p.part && strings.HasPrefix(text, was)
	p.part = !done
	if done {
		p.kept, p.cut = nil, 0
		p.take(text, parseBody(lines(text)))
		return
	}
	if !grown {
		p.kept, p.cut = nil, 0
	}
	if at := settled(text, p.cut); at > p.cut {
		p.kept = join(p.kept, parseBody(lines(text[p.cut:at])))
		p.cut = at
	}
	p.take(text, join(p.kept, parseBody(lines(text[p.cut:]))))
}

// take shows blocks. A block of code that's being written keeps what was found in it.
func (p *Prose) take(text string, blocks []*block) {
	was := p.v.blocks
	p.v.take(text, blocks)
	p.v.search.again(blocks)
	if i := len(was) - 1; i >= 0 && i < len(blocks) {
		a, b := was[i], blocks[i]
		kept := slices.ContainsFunc(blocks, func(c *block) bool { return c.cache == a.cache })
		if !kept && a.Kind == Code && b.Kind == Code && a.Lang == b.Lang && strings.HasPrefix(b.Text, a.Text) {
			b.cache.was, b.cache.buf, b.cache.code = a.cache.parts, a.cache.buf, a.cache.code
			b.cache.guessed, b.cache.guessedAt = a.cache.guessed, a.cache.guessedAt
			b.cache.written = a.cache.written
		}
	}
	if n := len(blocks); p.part && n > 0 && blocks[n-1].Kind == Code && blocks[n-1].cache.written == nil {
		blocks[n-1].cache.written = &written{buf: codeBuffer("")}
	}
	for i, b := range blocks {
		if !p.part || i < len(blocks)-1 {
			b.cache.written = nil
		}
		if !p.part && b.Kind == Code && b.Lang == "" && b.cache.guessedAt < len(b.Text) {
			b.cache.guessedAt, b.cache.read, b.cache.drawn = 0, false, nil
		}
	}
}

// Count returns how many matches of re a text has that's given to [Prose.SetText] once it's
// done. They're what [View.Search] finds: what's read, and not the markup. It doesn't depend on
// the text that p has, and can be called from another goroutine.
func (p *Prose) Count(text string, re *regexp.Regexp) int {
	s := search{re: re}
	s.again(parseBody(lines(text)))
	return len(s.found)
}

// Mark marks every match of re in the text, as [View.Search] does, and match at, counted from
// 0, as the current one. Pass -1 for none of them to be, and nil to end the search.
func (p *Prose) Mark(re *regexp.Regexp, at int) {
	s := &p.v.search
	if s.re != re {
		s.re = re
		s.again(p.v.blocks)
	}
	if s.at = at; at >= len(s.found) {
		s.at = -1
	}
}

// RowOf returns the row that match i of [Prose.Mark] starts on, in the width that the text was
// last measured for.
func (p *Prose) RowOf(i int) int {
	v := p.v
	if i < 0 || i >= len(v.search.found) || v.laid.n == 0 {
		return 0
	}
	m := v.search.found[i]
	return v.laid.start[m.block] + v.rowOf(m)
}

// lines returns s with "\n" at the end of each line.
func lines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// join returns the blocks of a and b, which are apart from each other.
func join(a, b []*block) []*block {
	if len(a) > 0 && len(b) > 0 {
		a[len(a)-1].gap = 1
	}
	return append(slices.Clip(a), b...)
}

// settled returns where the last block of text starts that more text can change. It's from
// or later, which has to be where a block starts.
func settled(text string, from int) int {
	at, fence, blank := from, "", false
	for i := from; i < len(text); {
		n := strings.IndexByte(text[i:], '\n')
		if n < 0 {
			break // the line can still become anything
		}
		line := strings.TrimRight(text[i:i+n], " \t\r")
		mark := fenceOf(line)
		switch {
		case fence != "":
			if strings.HasPrefix(mark, fence) && strings.TrimLeft(line, " ") == mark {
				fence = ""
			}
			blank = false
		case line == "":
			blank = true
		default:
			if blank && starts(line) {
				at = i
			}
			fence, blank = mark, false
		}
		i += n + 1
	}
	return at
}

// fenceOf returns the "```" that line starts with, if it's the start or the end of a block
// of code, and otherwise "".
func fenceOf(line string) string {
	line = strings.TrimLeft(line, " ")
	for _, c := range []string{"`", "~"} {
		if n := len(line) - len(strings.TrimLeft(line, c)); n >= 3 {
			return line[:n]
		}
	}
	return ""
}

// starts reports whether a line after a blank one starts a block that has nothing to do
// with those before it. An item of a list, or a line that's indented, can go on with them.
func starts(line string) bool {
	switch c := line[0]; c {
	case ' ', '\t', '-', '+', '>', ':', '[':
		return false
	case '*':
		return len(line) > 1 && line[1] != ' ' && line[1] != '\t'
	default:
		return c < '0' || c > '9'
	}
}

// Rows returns how many rows [Prose.Part] has in all for a text w columns wide, drawn on sc. It
// measures text as the terminal did when a Part was last laid out (see
// [bloom.Context.WidthMethod]), and with ansi.WcWidth before that.
func (p *Prose) Rows(sc style.Scope, w int) int {
	v := p.v
	v.laid.st, v.looks = p.styles.On(sc)
	v.measure(p.width(w), 1)
	return v.laid.start[v.laid.n]
}

func (p *Prose) width(w int) int {
	if p.v.maxWidth > 0 {
		w = min(w, p.v.maxWidth)
	}
	return max(w, 1)
}

// Part returns the rows of the text from one up to another, counted from 0, in as many columns
// as it was last measured for (see [Prose.Rows]). Only the blocks that have some of those are
// laid out.
func (p *Prose) Part(from, to int) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		v, l := p.v, &p.v.laid
		v.ctx, v.method = ctx, ctx.WidthMethod()
		if to <= from {
			return bloom.Fixed(0, nil)
		}
		// A layout can try other widths, and the whole text would be measured again for each.
		p.Rows(ctx.Theme(), max(l.w, 1))
		if l.n == 0 {
			return bloom.Fixed(to-from, nil)
		}
		w := l.w
		first := min(l.at(from), l.n-1)
		cut := from - l.start[first]
		list := bloom.List(l.n, func(i int) bloom.Child { return v.block(l.st, i, w) }).Offset(first)
		return bloom.Fixed(to-from, bloom.Row(bloom.Fixed(w,
			bloom.Scroll(bloom.Column(bloom.Fixed(to-from+cut, list)), cut))))
	})
}
