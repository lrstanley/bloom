// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"html"
	"path"
	"strconv"
	"strings"
	"unicode"

	"bloomfx.dev/petals/internal/safe"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
)

// inlines reads the text of a cell.
type inlines struct {
	p    *parser
	b    *block
	cell cell
	size int
	look look
	link int
	// anchor is set once an HTML tag started a link. One in a link of the text is a part of it.
	anchor bool
	open   []byte // the text of the last run, as long as it goes on
}

func (in *inlines) children(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		in.node(c)
	}
}

// in adds what's in n in look l.
func (in *inlines) in(l look, n ast.Node) {
	was := in.look
	in.look |= l
	in.children(n)
	in.look = was
}

func (in *inlines) node(n ast.Node) {
	src := in.p.src
	switch n := n.(type) {
	case *ast.Text:
		s := string(n.Segment.Value(src))
		if !n.IsRaw() {
			s = plainOf(n.Segment.Value(src))
		}
		in.text(s)
		switch {
		case n.HardLineBreak():
			in.text("\n")
		case n.SoftLineBreak():
			in.text(" ")
		}
	case *ast.String:
		in.text(string(n.Value))
	case *ast.CodeSpan:
		in.in(codeSpan, n)
	case *ast.Emphasis:
		if n.Level > 1 {
			in.in(strong, n)
		} else {
			in.in(emphasis, n)
		}
	case *extast.Strikethrough:
		in.in(strike, n)
	case *ast.Link:
		in.linked(plainOf(n.Destination), func() { in.children(n) })
	case *ast.AutoLink:
		url := string(n.URL(src))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(url), "mailto:") {
			url = "mailto:" + url
		}
		in.linked(url, func() { in.text(string(n.Label(src))) })
	case *ast.Image:
		alt := inlines{p: in.p, b: &block{}}
		alt.children(n)
		alt.done()
		in.image(alt.cell.text(), plainOf(n.Destination))
	case *ast.RawHTML:
		for i := range n.Segments.Len() {
			seg := n.Segments.At(i)
			tags(string(seg.Value(src)), in.text, in.tag)
		}
	case *extast.FootnoteLink:
		in.linked("#"+noteID(n.Index), func() { in.text("[" + strconv.Itoa(n.Index) + "]") })
	case *extast.FootnoteBacklink, *extast.TaskCheckBox:
	default:
		in.children(n)
	}
}

// text adds s.
func (in *inlines) text(s string) {
	s = clean(s)
	if s == "" {
		return
	}
	in.size += len(s)
	if n := len(in.cell.runs); n > 0 && in.look&image == 0 {
		if last := &in.cell.runs[n-1]; last.look == in.look && last.link == in.link {
			in.open = append(in.open, s...)
			return
		}
	}
	in.endRun()
	in.open = append(in.open, s...)
	in.cell.runs = append(in.cell.runs, run{look: in.look, link: in.link})
}

// endRun sets the text of the last run.
func (in *inlines) endRun() {
	if n := len(in.cell.runs); n > 0 {
		in.cell.runs[n-1].text = string(in.open)
	}
	in.open = in.open[:0]
}

// linked adds what fn does as a link to url. A link in another is a part of that.
func (in *inlines) linked(url string, fn func()) {
	if in.link > 0 {
		fn()
		return
	}
	in.startLink(url)
	fn()
	in.endLink()
}

func (in *inlines) startLink(url string) {
	if in.link == 0 && url != "" {
		in.b.links = append(in.b.links, link{url: safe.Line(url), from: in.cell.at + in.size})
		in.link = len(in.b.links)
	}
}

func (in *inlines) endLink() {
	if in.link > 0 {
		in.b.links[in.link-1].to, in.link, in.anchor = in.cell.at+in.size, 0, false
	}
}

// image adds an image, as a link to it.
func (in *inlines) image(alt, url string) {
	if alt = strings.TrimSpace(alt); alt == "" {
		if alt = path.Base(url); alt == "." || alt == "/" {
			alt = "image"
		}
	}
	in.b.image = safe.Line(url)
	was := in.look
	in.linked(url, func() {
		in.look |= image
		in.text(alt)
	})
	in.look = was
}

// done ends the cell.
func (in *inlines) done() { in.endLink(); in.endRun() }

// finish ends the cell, and makes it the text of the block.
func (in *inlines) finish() {
	in.done()
	in.trim()
	in.b.cells = []cell{in.cell}
	in.b.Text = in.cell.text()
}

// trim removes the space at the end, such as that before a break that's the last thing.
func (in *inlines) trim() {
	for n := len(in.cell.runs); n > 0; n-- {
		r := &in.cell.runs[n-1]
		r.text = strings.TrimRight(r.text, " \n")
		if r.text != "" {
			break
		}
		in.cell.runs = in.cell.runs[:n-1]
	}
	size := in.cell.at + in.cell.len()
	for i := range in.b.links {
		l := &in.b.links[i]
		l.from, l.to = min(l.from, size), min(l.to, size)
	}
}

// tag is an HTML tag in a text.
func (in *inlines) tag(name string, closed bool, attrs string) {
	switch name {
	case "br":
		in.text("\n")
		return
	case "img":
		in.image(html.UnescapeString(attr(attrs, "alt")), html.UnescapeString(attr(attrs, "src")))
		return
	case "a":
		if closed {
			if in.anchor {
				in.endLink()
			}
		} else if in.link == 0 {
			in.startLink(html.UnescapeString(attr(attrs, "href")))
			in.anchor = in.link > 0
		}
		return
	}
	if l := htmlLooks[name]; closed {
		in.look &^= l
	} else {
		in.look |= l
	}
}

var htmlLooks = map[string]look{
	"b": strong, "strong": strong, "summary": strong, "th": strong, "dt": strong,
	"i": emphasis, "em": emphasis, "cite": emphasis, "var": emphasis,
	"s": strike, "del": strike, "strike": strike, "u": underline, "ins": underline,
	"code": codeSpan, "tt": codeSpan, "samp": codeSpan, "kbd": keyCap,
}

// tags splits s, which is HTML, into the text and the tags in it. It leaves out comments.
func tags(s string, text func(string), tag func(name string, closed bool, attrs string)) {
	for s != "" {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			text(html.UnescapeString(s))
			return
		}
		if i > 0 {
			text(html.UnescapeString(s[:i]))
			s = s[i:]
		}
		if strings.HasPrefix(s, "<!--") {
			end := strings.Index(s, "-->")
			if end < 0 {
				return
			}
			s = s[end+3:]
			continue
		}
		end := tagEnd(s)
		if end < 0 {
			text(html.UnescapeString(s))
			return
		}
		in := s[1:end]
		s = s[end+1:]
		in, closed := strings.CutPrefix(in, "/")
		n := strings.IndexFunc(in, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if n < 0 {
			n = len(in)
		}
		if n > 0 { // and not <!doctype>, for example
			tag(strings.ToLower(in[:n]), closed, in[n:])
		}
	}
}

// tagEnd returns where the tag at the start of s ends, or -1. A ">" in quotes doesn't end it.
func tagEnd(s string) int {
	quote := byte(0)
	for i := range len(s) {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i
		}
	}
	return -1
}

// attr returns the attribute name of a tag, or "".
func attr(attrs, name string) string {
	for s := attrs; ; {
		s = strings.TrimLeft(s, " \t\n/")
		if s == "" {
			return ""
		}
		n := strings.IndexAny(s, "= \t\n/")
		if n < 0 {
			return ""
		}
		key, rest := s[:n], strings.TrimLeft(s[n:], " \t\n")
		if key == "" {
			s = s[1:]
			continue
		}
		val := ""
		if after, ok := strings.CutPrefix(rest, "="); ok {
			rest = strings.TrimLeft(after, " \t\n")
			if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
				val, rest, _ = strings.Cut(rest[1:], rest[:1])
			} else {
				end := strings.IndexAny(rest, " \t\n")
				if end < 0 {
					end = len(rest)
				}
				val, rest = rest[:end], rest[end:]
			}
		}
		if strings.EqualFold(key, name) {
			return val
		}
		s = rest
	}
}

// html adds the text of a block of HTML, without its tags. A tag for a paragraph, a heading
// and so on starts another block.
func (p *parser) html(n *ast.HTMLBlock) {
	var s strings.Builder
	for i := range n.Lines().Len() {
		line := n.Lines().At(i)
		s.Write(line.Value(p.src))
	}
	if n.HasClosure() {
		s.Write(n.ClosureLine.Value(p.src))
	}

	b := &block{}
	in := inlines{p: p, b: b}
	flush := func() {
		in.finish()
		if b.Kind == Title && b.Text != "" {
			p.title(b)
		} else {
			b.Kind = Paragraph
			p.paragraph(b)
		}
		b = &block{}
		in = inlines{p: p, b: b, look: in.look}
	}
	hidden, pre := 0, 0 // how many tags are open whose text isn't shown, or is as it is
	tags(s.String(), func(s string) {
		switch {
		case hidden > 0:
		case pre > 0:
			in.text(s)
		default:
			in.space(s)
		}
	}, func(name string, closed bool, attrs string) {
		d := 1
		if closed {
			d = -1
		}
		switch name {
		case "script", "style", "template", "title":
			hidden = max(hidden+d, 0)
		case "pre":
			flush()
			pre = max(pre+d, 0)
		case "h1", "h2", "h3", "h4", "h5", "h6":
			flush()
			if !closed {
				b.Kind, b.Level = Title, int(name[1]-'0')
			}
		case "p", "div", "li", "ul", "ol", "dl", "dt", "dd", "tr", "table", "details", "summary", "section", "article", "blockquote", "center":
			in.tag(name, closed, attrs)
			flush()
		case "hr":
			flush()
			p.add(&block{Kind: Divider})
		case "td", "th":
			in.space(" ")
			in.tag(name, closed, attrs)
		default:
			if hidden == 0 {
				in.tag(name, closed, attrs)
			}
		}
	})
	flush()
}

// space adds s with each stretch of space in it as one, as HTML has it.
func (in *inlines) space(s string) {
	fields := strings.Fields(s)
	blank := func(s string) bool { return s != "" && strings.TrimSpace(s) == "" }
	if s == "" {
		return
	}
	out := strings.Join(fields, " ")
	if n := len(in.open); blank(s[:1]) && n > 0 && !blank(string(in.open[n-1:])) {
		out = " " + out
	}
	if len(fields) > 0 && blank(s[len(s)-1:]) {
		out += " "
	}
	in.text(out)
}
