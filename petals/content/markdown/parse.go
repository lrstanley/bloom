// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"bytes"
	"cmp"
	"html"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/safe"
	"charm.land/lipgloss/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	gmparser "github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// maxDepth is how many quotes and lists a block can be in. More aren't drawn.
const maxDepth = 12

// dialect is GitHub's Markdown, with footnotes.
var dialect = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote),
	goldmark.WithParserOptions(gmparser.WithParagraphTransformers(util.Prioritized(bombs{}, 100))), // before tables
).Parser()

// bombs keeps the parser from making tables that have far more cells than there's text for.
// Each row gets as many as the header has, so a few kilobytes could be millions. Once a
// document has [spareCells] of those, a text that would add to them stays a paragraph.
type bombs struct{}

var spentCells = gmparser.NewContextKey()

// spareCells is how many cells the tables of a document can have that it has no text for.
const spareCells = 4096

func (bombs) Transform(n *ast.Paragraph, r text.Reader, pc gmparser.Context) {
	lines := n.Lines()
	cols := 0
	for i := 1; i < lines.Len(); i++ {
		line := lines.At(i)
		if s := bytes.TrimSpace(line.Value(r.Source())); len(bytes.Trim(s, "-:| \t\r\v\f")) == 0 {
			s = bytes.TrimSuffix(bytes.TrimPrefix(s, []byte("|")), []byte("|"))
			cols = max(cols, bytes.Count(s, []byte("|"))+1)
		}
	}
	size := 0
	for i := range lines.Len() {
		line := lines.At(i)
		size += line.Len()
	}
	over := max(cols*lines.Len()-size/2, 0) // a cell with text is two bytes at least
	spent, _ := pc.Get(spentCells).(int)
	if over == 0 || spent+over <= spareCells {
		pc.Set(spentCells, spent+over)
		return
	}
	// The ones after this one look for a table in a paragraph only.
	plain := ast.NewTextBlock()
	plain.SetLines(lines)
	n.Parent().ReplaceChild(n.Parent(), n, plain)
}

// parser makes the blocks of a document.
type parser struct {
	src    []byte
	blocks []*block
	around []*holder
	slugs  slugs
}

// holder is a quote or an item that the next blocks are in, or a list, which has no lead.
type holder struct {
	lead  lead
	list  bool
	tight bool
	used  bool // a block has its marker
}

// parse returns the blocks of src.
func parse(src string) []*block {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	return parseBody(src[frontMatter(src):])
}

// parseBody is parse for a text whose lines end in "\n", without data at its start.
func parseBody(src string) []*block {
	p := parser{src: []byte(src), slugs: slugs{}}
	p.children(dialect.Parse(text.NewReader(p.src)))
	for _, b := range p.blocks {
		b.hash()
	}
	return p.blocks
}

// frontMatter returns how long the data at the start of src is, between lines of "---", or
// of "+++" for TOML. It isn't a part of the text.
func frontMatter(src string) int {
	for _, fence := range []string{"---\n", "+++\n"} {
		if !strings.HasPrefix(src, fence) {
			continue
		}
		if i := strings.Index(src[len(fence)-1:], "\n"+fence); i > 0 {
			return len(fence) + i + len(fence)
		}
	}
	return 0
}

func (p *parser) children(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		p.node(c)
	}
}

// inside adds the blocks that fn does to h.
func (p *parser) inside(h *holder, fn func()) {
	p.around = append(p.around, h)
	fn()
	p.around = p.around[:len(p.around)-1]
}

func (p *parser) node(n ast.Node) {
	switch n := n.(type) {
	case *ast.Heading:
		b := &block{Kind: Title, Level: n.Level}
		p.prose(b, n)
		p.title(b)
	case *ast.Paragraph, *ast.TextBlock:
		b := &block{}
		p.prose(b, n)
		p.paragraph(b)
	case *ast.FencedCodeBlock:
		info := ""
		if n.Info != nil {
			info = oneLine(clean(plainOf(n.Info.Segment.Value(p.src))))
		}
		p.code(n, info)
	case *ast.CodeBlock:
		p.code(n, "")
	case *ast.ThematicBreak:
		p.add(&block{Kind: Divider})
	case *ast.Blockquote:
		p.quote(n)
	case *ast.List:
		p.list(n)
	case *ast.HTMLBlock:
		p.html(n)
	case *extast.Table:
		p.table(n)
	case *extast.FootnoteList:
		p.add(&block{Kind: Divider})
		p.inside(&holder{list: true, tight: true}, func() { p.children(n) })
	case *extast.Footnote:
		first := len(p.blocks)
		p.item(lead{marker: number, text: strconv.Itoa(n.Index) + ".", width: len(strconv.Itoa(n.Index)) + 2}, n)
		p.blocks[first].ID = noteID(n.Index)
	default:
		p.children(n)
	}
}

func noteID(index int) string { return "fn-" + strconv.Itoa(index) }

// add adds b inside of what the parser is in.
func (p *parser) add(b *block) {
	depth := 0
	for _, h := range p.around {
		switch {
		case h.list:
			depth++
		case len(b.leads) < maxDepth:
			l := h.lead
			l.first, l.depth = !h.used && l.marker != noMarker, max(depth-1, 0)
			b.leads = append(b.leads, l)
		}
	}
	if len(p.blocks) > 0 {
		p.space(p.blocks[len(p.blocks)-1], b)
	}
	for _, h := range p.around {
		h.used = true
	}
	p.blocks = append(p.blocks, b)
}

// space sets what's between a and b, the block after it.
func (p *parser) space(a, b *block) {
	a.gap, a.under = 1, 0
	for _, h := range p.around {
		if !h.used {
			break // a isn't in it
		}
		if h.list {
			a.gap = 1
			if h.tight && a.flows() && b.flows() {
				a.gap = 0
			}
			continue
		}
		if a.under < min(len(a.leads), len(b.leads)) {
			a.under++
		}
		if h.lead.quote {
			a.gap = 1
		}
	}
}

// flows reports whether the block goes right under another in a list without blank lines.
func (b *block) flows() bool { return b.Kind == Paragraph || b.Kind == Title }

// paragraph adds b, unless it's empty.
func (p *parser) paragraph(b *block) {
	if rs := b.cells[0].runs; len(rs) == 1 && rs[0].look&image != 0 {
		b.Kind, b.URL = Image, b.image
	}
	if b.Text != "" {
		p.add(b)
	}
}

// title adds b, a heading, with an ID of its own.
func (p *parser) title(b *block) {
	b.ID = p.slugs.of(b.Text)
	p.add(b)
}

func (p *parser) code(n ast.Node, info string) {
	var s strings.Builder
	for i := range n.Lines().Len() {
		line := n.Lines().At(i)
		s.Write(line.Value(p.src))
	}
	lang, _, _ := strings.Cut(strings.TrimSpace(info), " ")
	lang, _, _ = strings.Cut(lang, "{") // as in go{1,3}
	code := safe.Lines(strings.TrimSuffix(s.String(), "\n"))
	p.add(&block{Kind: Code, Text: code, Lang: strings.TrimPrefix(lang, "."), Info: info})
}

// notes are the kinds of notes that GitHub has.
var notes = map[string]style.Tone{
	"NOTE": style.Info, "TIP": style.Success, "IMPORTANT": style.Primary, "WARNING": style.Warning, "CAUTION": style.Danger,
}

// quote adds what's in a quote. If its first line is "[!NOTE]", it's a note.
func (p *parser) quote(n *ast.Blockquote) {
	h := &holder{lead: lead{quote: true, width: 2}}
	first, ok := n.FirstChild().(*ast.Paragraph)
	if !ok || first.Lines().Len() == 0 {
		p.inside(h, func() { p.children(n) })
		return
	}
	line := first.Lines().At(0)
	name := strings.TrimSpace(string(line.Value(p.src)))
	name, open := strings.CutPrefix(name, "[!")
	name, closed := strings.CutSuffix(name, "]")
	tone, known := notes[strings.ToUpper(name)]
	if !open || !closed || !known {
		p.inside(h, func() { p.children(n) })
		return
	}
	for c := first.FirstChild(); c != nil; {
		next := c.NextSibling()
		t, isText := c.(*ast.Text)
		first.RemoveChild(first, c)
		if isText && (t.SoftLineBreak() || t.HardLineBreak()) {
			break
		}
		c = next
	}
	h.lead.note, h.lead.tone = true, tone
	p.inside(h, func() {
		label := strings.ToUpper(name[:1]) + strings.ToLower(name[1:])
		p.add(&block{Text: label, cells: []cell{{runs: []run{{text: label}}}}, label: true})
		before := len(p.blocks)
		p.children(n)
		if len(p.blocks) > before {
			p.blocks[before-1].gap = 0
		}
	})
}

func (p *parser) list(n *ast.List) {
	// Numbers line up at their right, so the widest sets how far all are indented.
	width := 2
	if n.IsOrdered() {
		width = len(strconv.Itoa(n.Start+max(n.ChildCount()-1, 0))) + 2
	}
	p.inside(&holder{list: true, tight: n.IsTight}, func() {
		i := n.Start
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			l := lead{marker: bullet, width: width}
			if n.IsOrdered() {
				l.marker, l.text = number, strconv.Itoa(i)+"."
			}
			if box := task(c); box != nil {
				l.marker = taskOpen
				if box.IsChecked {
					l.marker = taskDone
				}
				l.width = max(width, 2)
			}
			p.item(l, c)
			i++
		}
	})
}

// task returns the check box that item starts with, or nil.
func task(item ast.Node) *extast.TaskCheckBox {
	if first := item.FirstChild(); first != nil {
		box, _ := first.FirstChild().(*extast.TaskCheckBox)
		return box
	}
	return nil
}

// item adds what's in n behind l.
func (p *parser) item(l lead, n ast.Node) {
	h := &holder{lead: l}
	p.inside(h, func() {
		p.children(n)
		if !h.used { // the marker shows, even with nothing behind it
			p.add(&block{Text: " ", cells: []cell{{runs: []run{{text: " "}}}}})
		}
	})
}

func (p *parser) table(n *extast.Table) {
	b := &block{Kind: Table, cols: len(n.Alignments)}
	for _, a := range n.Alignments {
		at := lipgloss.Left
		switch a {
		case extast.AlignRight:
			at = lipgloss.Right
		case extast.AlignCenter:
			at = lipgloss.Center
		case extast.AlignLeft, extast.AlignNone:
		}
		b.align = append(b.align, at)
	}
	var out strings.Builder
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		texts := make([]string, b.cols)
		c := row.FirstChild()
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		for i := range b.cols {
			if i > 0 {
				out.WriteByte('\t')
			}
			in := inlines{p: p, b: b, cell: cell{at: out.Len()}}
			if c != nil {
				in.children(c)
				c = c.NextSibling()
			}
			in.done()
			texts[i] = in.cell.text()
			out.WriteString(texts[i])
			b.cells = append(b.cells, in.cell)
		}
		b.Rows = append(b.Rows, texts)
	}
	b.Text = out.String()
	p.add(b)
}

// prose sets the text of b to what's in n.
func (p *parser) prose(b *block, n ast.Node) {
	in := inlines{p: p, b: b}
	in.children(n)
	in.finish()
}

// clean makes text safe to show. A tab is a space in a text that wraps.
func clean(s string) string { return strings.ReplaceAll(safe.Lines(s), "\t", " ") }

// plainOf returns s, which can have escapes such as "\*" and entities such as "&amp;",
// without them.
func plainOf(s []byte) string {
	if !slices.ContainsFunc(s, func(c byte) bool { return c == '\\' || c == '&' }) {
		return string(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && s[i+1] < unicode.MaxASCII && (unicode.IsPunct(rune(s[i+1])) || unicode.IsSymbol(rune(s[i+1]))):
			i++
			b.WriteByte(s[i])
		case c == '&':
			end := slices.Index(s[i:min(i+40, len(s))], ';')
			if end < 0 {
				b.WriteByte(c)
				continue
			}
			b.WriteString(html.UnescapeString(string(s[i : i+end+1])))
			i += end
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// slugs are the IDs that headings have, and how many have each.
type slugs map[string]int

// of returns the ID of a heading that says s, as GitHub makes it: in lower case, without
// punctuation, and with dashes for spaces. If another has that, a number goes after it.
func (sl slugs) of(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			b.WriteRune(r)
		}
	}
	base := cmp.Or(b.String(), "section")
	id := base
	for {
		if _, taken := sl[id]; !taken {
			break
		}
		sl[base]++
		id = base + "-" + strconv.Itoa(sl[base])
	}
	sl[id] = 0
	return id
}
