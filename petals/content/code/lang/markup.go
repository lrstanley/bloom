// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"slices"
	"strings"

	"bloomfx.dev/petals/content/code/syntax"
)

// These are languages that aren't only a table. Some have others inside them, whose state
// is in the bits from innerBits on.
var (
	// HTML is HTML, with its scripts and styles, and what's built on it, such as Vue.
	HTML = &Language{
		Name: "html", Aliases: []string{"htm", "xhtml", "vue", "svelte", "astro", "erb", "eruby", "ejs", "heex", "eex", "handlebars", "hbs", "mustache", "jinja", "jinja2", "j2", "django", "liquid", "twig", "gotmpl", "templ"},
		Files:         []string{"*.html", "*.htm", "*.xhtml", "*.vue", "*.svelte", "*.astro", "*.gohtml", "*.tmpl", "*.erb", "*.ejs", "*.heex", "*.eex", "*.hbs", "*.handlebars", "*.mustache", "*.jinja", "*.jinja2", "*.j2", "*.liquid", "*.twig"},
		BlockComments: [][2]string{{commentStart, commentEnd}}, Indent: "  ", IndentAfter: ">{", lex: lexHTML,
	}

	// XML is XML, and what's written in it, such as SVG.
	XML = &Language{
		Name: "xml", Aliases: []string{"svg", "xsd", "xsl", "plist", "rss"},
		Files:         []string{"*.xml", "*.svg", "*.xsd", "*.xsl", "*.xslt", "*.plist", "*.csproj", "*.props", "*.targets", "*.wsdl"},
		BlockComments: [][2]string{{commentStart, commentEnd}}, Indent: "  ", IndentAfter: ">", lex: lexHTML,
	}

	// CSS is CSS.
	CSS = &Language{
		Name: "css", Files: []string{"*.css"}, BlockComments: slashStar, Indent: "  ", IndentAfter: "{(", lex: lexCSS,
	}

	// SCSS is SCSS, and close enough to Less.
	SCSS = &Language{
		Name: "scss", Aliases: []string{"sass", "less"}, Files: []string{"*.scss", "*.sass", "*.less"},
		LineComment: "//", BlockComments: slashStar, Indent: "  ", IndentAfter: "{(", lex: lexCSS,
	}

	// Markdown is Markdown, with the code in it in the languages of the package.
	Markdown = &Language{
		Name: "markdown", Aliases: []string{"md", "mdx"}, Files: []string{"*.md", "*.markdown", "*.mdx", "*.mkd"},
		BlockComments: [][2]string{{commentStart, commentEnd}}, Indent: "  ", IndentAfter: "\x00",
	}

	// YAML is YAML.
	YAML = &Language{
		Name: "yaml", Aliases: []string{"yml"}, Files: []string{"*.yaml", "*.yml", ".clang-format", ".clangd"},
		LineComment: "#", Indent: "  ", IndentAfter: ":{[|>", lex: lexYAML,
	}

	// Diff is what git and diff write.
	Diff = &Language{
		Name: "diff", Aliases: []string{"patch", "udiff"}, Files: []string{"*.diff", "*.patch"}, IndentAfter: "\x00", lex: lexDiff,
	}
)

func init() { Markdown.lex = lexMarkdown } //nolint:gochecknoinits // It looks languages up, which have Markdown among them.

const (
	dashes       = "---"
	commentStart = "<!--"
	commentEnd   = "-->"
)

// The states of the languages here have their mode in the lowest bits.
const (
	modeBits  = 4
	modeMask  = 1<<modeBits - 1
	innerBits = 24
)

const (
	htmlText = iota
	htmlComment
	htmlTag    // between a tag's name and its end
	htmlSingle // in the value of an attribute
	htmlDouble
	htmlInside // in a script or a style
	htmlData
)

// htmlEmbeds are the elements with something else in them.
var htmlEmbeds = [...]struct {
	name string
	l    *Language
}{{"script", JavaScript}, {"style", CSS}}

func lexHTML(l *Language, prev syntax.State, s string, dst []syntax.Token) ([]syntax.Token, syntax.State) { //nolint:gocognit,funlen // Each case is short, and the order of them matters.
	mode := prev & modeMask
	embed := prev >> modeBits & modeMask                                  // 1 more than which of the htmlEmbeds is open
	if int(embed) > len(htmlEmbeds) || mode == htmlInside && embed == 0 { //nolint:gosec // It's masked.
		mode, embed = htmlText, 0
	}
	i := 0
	// until colors what's up to and with end, and reports whether it's there.
	until := func(from int, end string, kind syntax.Kind) bool {
		k := strings.Index(s[i:], end)
		if k < 0 {
			dst, i = add(dst, from, len(s), kind), len(s)
			return false
		}
		i += k + len(end)
		dst = add(dst, from, i, kind)
		return true
	}
	for {
		switch mode {
		case htmlInside:
			e := htmlEmbeds[embed-1]
			end := tagEnd(s[i:], e.name)
			if end < 0 {
				var open syntax.State
				dst, open = within(e.l, prev>>innerBits, s, i, len(s), dst)
				return dst, htmlInside | embed<<modeBits | open<<innerBits
			}
			dst, _ = within(e.l, prev>>innerBits, s, i, i+end, dst)
			i, mode, embed, prev = i+end, htmlText, 0, 0
		case htmlComment:
			if !until(i, commentEnd, syntax.Comment) {
				return dst, mode
			}
			mode = htmlText
		case htmlData:
			if !until(i, "]]>", syntax.String) {
				return dst, mode
			}
			mode = htmlText
		case htmlSingle, htmlDouble:
			end := `"`
			if mode == htmlSingle {
				end = "'"
			}
			if !until(i, end, syntax.String) {
				return dst, mode | embed<<modeBits
			}
			mode = htmlTag
		case htmlTag:
			for i < len(s) && mode == htmlTag {
				switch c := s[i]; c {
				case ' ', '\t', '\r':
					i++
				case '>':
					dst = add(dst, i, i+1, syntax.Punctuation)
					i++
					mode = htmlText
					if embed > 0 {
						mode, prev = htmlInside, 0
					}
				case '\'':
					dst = add(dst, i, i+1, syntax.String)
					i, mode = i+1, htmlSingle
				case '"':
					dst = add(dst, i, i+1, syntax.String)
					i, mode = i+1, htmlDouble
				case '/', '?':
					dst = add(dst, i, i+1, syntax.Punctuation)
					if c == '/' {
						embed = 0
					}
					i++
				case '=':
					dst = add(dst, i, i+1, syntax.Operator)
					i++
				default:
					from := i
					i = attrEnds.skip(s, i, true)
					kind := syntax.Attribute
					if from > 0 && s[from-1] == '=' {
						kind = syntax.String
					}
					dst = add(dst, from, i, kind)
				}
			}
			if i >= len(s) && mode == htmlTag {
				return dst, htmlTag | embed<<modeBits
			}
		default:
			i = textEnds.skip(s, i, true)
			if i >= len(s) {
				return dst, htmlText
			}
			rest := s[i:]
			switch {
			case rest[0] == '&':
				if end := strings.IndexByte(rest[:min(len(rest), maxEntity)], ';'); end > 1 && !strings.ContainsAny(rest[:end], " <") {
					dst = add(dst, i, i+end+1, syntax.Escape)
					i += end
				}
				i++
			case strings.HasPrefix(rest, "<!--"):
				mode = htmlComment
			case strings.HasPrefix(rest, "<![CDATA["):
				mode = htmlData
			default:
				from := i
				i++
				for i < len(s) && (s[i] == '/' || s[i] == '!' || s[i] == '?') {
					i++
				}
				name := i
				i = tagEnds.skip(s, i, true)
				if i == name && name == from+1 {
					break // a lone <
				}
				dst = add(dst, from, name, syntax.Punctuation)
				dst = add(dst, name, i, syntax.Tag)
				mode, embed = htmlTag, 0
				if name == from+1 && l.Name != "xml" {
					for k, e := range htmlEmbeds {
						if strings.EqualFold(s[name:i], e.name) {
							embed = syntax.State(k) + 1
						}
					}
				}
			}
		}
	}
}

// maxEntity is how long the name of a character can be, such as &amp;.
const maxEntity = 40

// tagEnd returns where the end of the element called name starts in s, or -1.
func tagEnd(s, name string) int {
	for from := 0; ; {
		k := strings.Index(s[from:], "</")
		if k < 0 {
			return -1
		}
		from += k
		if rest := s[from+2:]; len(rest) >= len(name) && strings.EqualFold(rest[:len(name)], name) {
			return from
		}
		from += 2
	}
}

// within reads what's between from and to in s, which is in language l.
func within(l *Language, prev syntax.State, s string, from, to int, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	n := len(dst)
	in, open := l.Line(prev, s[from:to], dst[n:])
	for i := range in {
		in[i].Start += from
		in[i].End += from
	}
	return append(dst, in...), open // that's in place, unless it had to grow
}

// chars is a set of characters.
type chars [256]bool

func newChars(list string) *chars {
	var c chars
	for i := range len(list) {
		c[list[i]] = true
	}
	return &c
}

// skip returns where the first character of s is, from at on, that's in the set if until is
// set, or else that isn't.
func (c *chars) skip(s string, at int, until bool) int {
	for at < len(s) && c[s[at]] != until {
		at++
	}
	return at
}

const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var (
	punctuation = newChars("()[]{},;.:")
	spaces      = newChars(" \t\r")
	attrEnds    = newChars(" \t\r=>'\"")
	tagEnds     = newChars(" \t\r/><")
	textEnds    = newChars("<&")
	inlineMarks = newChars("\\`*_[<h|")
	flowEnds    = newChars(",]}{[")
	// wordChars are those of a word in any language, and cssChars those of a name in CSS.
	wordChars = func() *chars {
		c := newChars(letters)
		for i := 0x80; i < len(c); i++ {
			c[i] = true
		}
		return c
	}()
	cssChars = func() *chars {
		c := *wordChars
		c['-'], c['_'] = true, true
		return &c
	}()
)

// trimEnd returns s without the space at its end.
func trimEnd(s string) string {
	n := len(s)
	for n > 0 && spaces[s[n-1]] {
		n--
	}
	return s[:n]
}

func operator(c byte) syntax.Kind {
	if punctuation[c] {
		return syntax.Punctuation
	}
	return syntax.Operator
}

// The state of CSS is 1 in a comment, and above that, how many blocks are open.
func lexCSS(l *Language, prev syntax.State, s string, dst []syntax.Token) ([]syntax.Token, syntax.State) { //nolint:gocognit,funlen // Each case is short, and the order of them matters.
	const maxDepth = 63
	comment, depth := prev&1 != 0, prev>>1&maxDepth
	i := 0
	name := func(at int) int { return cssChars.skip(s, at, false) }
	selector := depth == 0 || strings.IndexByte(s, '{') >= 0 // a block in a block
	value := false                                           // whether it's after the ":" of a property
	for i < len(s) {
		if comment || s[i] == '/' && i+1 < len(s) && s[i+1] == '*' {
			from := i
			if !comment {
				i += 2
			}
			end := strings.Index(s[i:], "*/")
			if end < 0 {
				return add(dst, from, len(s), syntax.Comment), 1 | depth<<1
			}
			i += end + 2
			dst, comment = add(dst, from, i, syntax.Comment), false
			continue
		}
		from, c := i, s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && l.LineComment != "" && strings.HasPrefix(s[i:], "//"):
			return add(dst, i, len(s), syntax.Comment), depth << 1
		case c == '"' || c == '\'':
			for i++; i < len(s) && s[i] != c; i++ {
				if s[i] == '\\' {
					i++
				}
			}
			i = min(i+1, len(s))
			dst = add(dst, from, i, syntax.String)
		case c == '@' || c == '$':
			i = name(i + 1)
			kind := syntax.Keyword
			if c == '$' {
				kind = syntax.Variable
			}
			dst = add(dst, from, i, kind)
			value, selector = c == '$', selector && c == '$'
		case c == '-' && strings.HasPrefix(s[i:], "--"):
			i = name(i)
			dst = add(dst, from, i, syntax.Variable)
		case c == '#' && (value || !selector):
			i = name(i + 1)
			dst = add(dst, from, i, syntax.Number)
		case c == '.' && i+1 < len(s) && (s[i+1] < '0' || s[i+1] > '9'), c == '#':
			i = name(i + 1)
			dst = add(dst, from, i, syntax.Type)
		case c >= '0' && c <= '9' || c == '.':
			for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
				i++
			}
			i = name(i)
			if i < len(s) && s[i] == '%' {
				i++
			}
			dst = add(dst, from, i, syntax.Number)
		case cssChars[c] && (c != '-' || i+1 < len(s) && cssChars[s[i+1]]):
			i = name(i)
			rest := s[skipSpaces(s, i):]
			switch {
			case strings.HasPrefix(rest, "(") && len(rest) == len(s)-i:
				dst = add(dst, from, i, syntax.Function)
			case value || !selector && !strings.HasPrefix(rest, ":"):
				dst = add(dst, from, i, syntax.Constant)
			case !selector:
				dst = add(dst, from, i, syntax.Attribute)
			case from > 0 && s[from-1] == ':':
				dst = add(dst, from, i, syntax.Keyword)
			default:
				dst = add(dst, from, i, syntax.Tag)
			}
		default:
			i++
			kind := operator(c)
			switch c {
			case '{':
				depth, value = min(depth+1, maxDepth), false
				selector = strings.IndexByte(s[i:], '{') >= 0
			case '}':
				depth, value = max(depth, 1)-1, false
				selector = depth == 0 || strings.IndexByte(s[i:], '{') >= 0
			case ';':
				value = false
			case ':':
				value = value || !selector
			case '&':
				kind = syntax.Tag
			case '!':
				i = name(i)
				kind = syntax.Keyword
			}
			dst = add(dst, from, i, kind)
		}
	}
	state := depth << 1
	if comment {
		state |= 1
	}
	return dst, state
}

const (
	mdStart = iota // of the text, where settings can be
	mdBody
	mdFence
	mdComment
	mdSettings
)

// The state of a fence has which character it is, how many there are, and the language
// in it.
const (
	fenceTilde = 1 << modeBits
	fenceSize  = modeBits + 1
	fenceLang  = fenceSize + 5
	fenceMost  = 31
)

func lexMarkdown(_ *Language, prev syntax.State, s string, dst []syntax.Token) ([]syntax.Token, syntax.State) { //nolint:gocognit,funlen // Each case is short, and the order of them matters.
	text := strings.TrimLeft(s, " ")
	pad := len(s) - len(text)
	text = trimEnd(text)
	switch prev & modeMask {
	case mdStart:
		if s == dashes {
			return add(dst, 0, len(s), syntax.Punctuation), mdSettings
		}
	case mdSettings:
		if text == dashes {
			return add(dst, 0, len(s), syntax.Punctuation), mdBody
		}
		out, in := lexYAML(YAML, prev>>innerBits, s, dst)
		return out, mdSettings | in<<innerBits
	case mdFence:
		char, size := byte('`'), int(prev>>fenceSize&fenceMost) //nolint:gosec // It's masked.
		if prev&fenceTilde != 0 {
			char = '~'
		}
		if n := run(text, char); n >= size && n == len(text) {
			return add(dst, pad, pad+n, syntax.Punctuation), mdBody
		}
		in := all()[int(prev>>fenceLang&(1<<(innerBits-fenceLang)-1))%len(all())] //nolint:gosec // It's masked.
		if in == Text {
			return add(dst, 0, len(s), syntax.String), prev
		}
		out, open := in.Line(prev>>innerBits, s, dst)
		return out, prev&(1<<innerBits-1) | open<<innerBits
	case mdComment:
		end := strings.Index(s, commentEnd)
		if end < 0 {
			return add(dst, 0, len(s), syntax.Comment), mdComment
		}
		dst = add(dst, 0, end+3, syntax.Comment)
		return inline(s, end+3, dst), mdBody
	}
	if text == "" {
		return dst, mdBody
	}
	if c := text[0]; (c == '`' || c == '~') && (c == '~' || strings.IndexByte(text[run(text, c):], c) < 0) {
		if n := run(text, c); n >= 3 {
			state := mdFence | syntax.State(min(n, fenceMost))<<fenceSize //nolint:gosec // It's small.
			if c == '~' {
				state |= fenceTilde
			}
			info := strings.TrimLeft(text[n:], " \t{.")
			if end := strings.IndexAny(info, " ,{}"); end >= 0 {
				info = info[:end]
			}
			in := Text
			if info != "" {
				in = Find(info)
			}
			if in == Markdown {
				in = Text // it could be inside itself without an end
			}
			state |= syntax.State(slices.Index(all(), in)) << fenceLang //nolint:gosec // It's always there.
			dst = add(dst, pad, pad+n, syntax.Punctuation)
			return add(dst, pad+n, pad+len(text), syntax.Tag), state
		}
	}
	if n := run(text, '#'); n > 0 && n <= 6 && (n == len(text) || text[n] == ' ') {
		return add(dst, pad, pad+len(text), syntax.Heading), mdBody
	}
	at := pad
	for at < len(s) && s[at] == '>' {
		dst = add(dst, at, at+1, syntax.Comment)
		at = skipSpaces(s, at+1)
	}
	rest := s[at:]
	switch {
	case isRule(text):
		return add(dst, pad, pad+len(text), syntax.Punctuation), mdBody
	case len(rest) > 1 && strings.IndexByte("-*+", rest[0]) >= 0 && rest[1] == ' ':
		dst = add(dst, at, at+1, syntax.Keyword)
		at += 2
		for _, box := range []string{"[ ]", "[x]", "[X]"} {
			if strings.HasPrefix(s[at:], box) {
				dst = add(dst, at, at+3, syntax.Constant)
				at += 3
			}
		}
	default:
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n > 0 && n+1 < len(rest) && (rest[n] == '.' || rest[n] == ')') && rest[n+1] == ' ' {
			dst = add(dst, at, at+n+1, syntax.Keyword)
			at += n + 1
		}
	}
	if k := strings.Index(s[at:], commentStart); k >= 0 && !strings.Contains(s[at+k:], commentEnd) {
		dst = inline(s[:at+k], at, dst)
		return add(dst, at+k, len(s), syntax.Comment), mdComment
	}
	return inline(s, at, dst), mdBody
}

// isRule reports whether a line only has one character over and over, which draws a line, or
// makes the one before it a heading.
func isRule(s string) bool {
	c, n := s[0], 0
	if c != '-' && c != '*' && c != '_' && c != '=' {
		return false
	}
	for i := range len(s) {
		switch s[i] {
		case c:
			n++
		case ' ':
		default:
			return false
		}
	}
	return n >= 3
}

// near returns the start of s, where the end of something is looked for (see [maxCloser]).
func near(s string) string { return s[:min(len(s), maxCloser)] }

// run returns how many times s starts with c.
func run(s string, c byte) (n int) {
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// inline reads what's in a paragraph of Markdown from i on.
func inline(s string, i int, dst []syntax.Token) []syntax.Token { //nolint:gocognit // Each case is short, and the order of them matters.
	wordy := func(at int) bool {
		return at >= 0 && at < len(s) && wordChars[s[at]]
	}
	for {
		i = inlineMarks.skip(s, i, true)
		if i >= len(s) {
			return dst
		}
		c := s[i]
		switch c {
		case '\\':
			if i+1 < len(s) && s[i+1] < 0x80 && !wordy(i+1) {
				dst = add(dst, i, i+2, syntax.Escape)
				i++
			}
		case '`':
			n := run(s[i:], c)
			if end := strings.Index(s[i+n:], s[i:i+n]); end >= 0 {
				dst = add(dst, i, i+2*n+end, syntax.String)
				i += 2*n + end
			} else {
				i += n
			}
			continue
		case '*', '_':
			n := min(run(s[i:], c), 3)
			if c == '_' && wordy(i-1) || i+n >= len(s) || s[i+n] == ' ' {
				i += n
				continue
			}
			end := strings.Index(near(s[i+n:]), s[i:i+n])
			if end <= 0 || s[i+n+end-1] == ' ' || c == '_' && wordy(i+2*n+end) {
				i += n
				continue
			}
			kind := syntax.Emphasis
			if n > 1 {
				kind = syntax.Strong
			}
			dst = add(dst, i, i+2*n+end, kind)
			i += 2*n + end
			continue
		case '[':
			end := closingSquare(s[i:])
			if end == 0 {
				break
			}
			to := i + end
			switch {
			case to < len(s) && s[to] == '(':
				if k := strings.IndexByte(near(s[to:]), ')'); k > 0 {
					dst = add(dst, i, to, syntax.Tag)
					dst = add(dst, to, to+k+1, syntax.Link)
					i = to + k + 1
					continue
				}
			case to < len(s) && (s[to] == '[' || s[to] == ':'):
				dst = add(dst, i, to, syntax.Tag)
				i = to
				continue
			}
		case '<':
			if end := strings.IndexByte(near(s[i:]), '>'); end > 1 && (wordy(i+1) || s[i+1] == '/' || s[i+1] == '!') {
				kind := syntax.Tag
				switch in := s[i+1 : i+end]; {
				case strings.HasPrefix(in, "http"), strings.Contains(in, "@"):
					kind = syntax.Link
				case s[i+1] == '!':
					kind = syntax.Comment
				}
				dst = add(dst, i, i+end+1, kind)
				i += end + 1
				continue
			}
		case 'h':
			if !wordy(i-1) && (strings.HasPrefix(s[i:], "https://") || strings.HasPrefix(s[i:], "http://")) {
				end := strings.IndexAny(s[i:], " )>|\"'")
				if end < 0 {
					end = len(s) - i
				}
				dst = add(dst, i, i+end, syntax.Link)
				i += end
				continue
			}
		case '|':
			dst = add(dst, i, i+1, syntax.Punctuation)
		}
		i++
	}
}

func closingSquare(s string) int {
	depth := 0
	for i := range near(s) {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

const (
	yamlNone   = iota
	yamlBlock  // in a text after "|" or ">", with how far its key is indented
	yamlSingle // in quotes
	yamlDouble
)

func lexYAML(_ *Language, prev syntax.State, s string, dst []syntax.Token) ([]syntax.Token, syntax.State) { //nolint:gocognit,funlen // Each case is short, and the order of them matters.
	const maxIndent = 255
	i := skipSpaces(s, 0)
	mode, indent := prev&modeMask, int(prev>>modeBits&maxIndent) //nolint:gosec // It's masked.
	switch mode {
	case yamlBlock:
		if i == len(s) || i >= indent {
			return add(dst, 0, len(s), syntax.String), prev
		}
	case yamlSingle, yamlDouble:
		i = 0
	}
	// quoted reads up to the end of a string from from, and reports whether it's there.
	quoted := func(from int, c byte) bool {
		for i < len(s) {
			switch {
			case s[i] == '\\' && c == '"':
				dst = add(dst, from, i, syntax.String)
				n := escapeLen(s[i:])
				dst = add(dst, i, i+n, syntax.Escape)
				i += n
				from = i
				continue
			case s[i] == c && c == '\'' && strings.HasPrefix(s[i:], "''"):
				i += 2
				continue
			case s[i] == c:
				i++
				kind := syntax.String
				if yamlKeyEnd(s, i) {
					kind = syntax.Tag
				}
				dst = add(dst, from, i, kind)
				return true
			}
			i++
		}
		dst = add(dst, from, len(s), syntax.String)
		return false
	}
	if mode == yamlSingle && !quoted(0, '\'') || mode == yamlDouble && !quoted(0, '"') {
		return dst, mode
	}
	if i == 0 && (strings.HasPrefix(s, dashes) || strings.HasPrefix(s, "...")) {
		dst = add(dst, 0, 3, syntax.Punctuation)
		i = 3
	}
	if i == 0 && strings.HasPrefix(s, "%") {
		return add(dst, 0, len(s), syntax.Keyword), yamlNone
	}
	key := i // how far the last key is indented
	flow := 0
	for i < len(s) {
		c := s[i]
		from := i
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return add(dst, i, len(s), syntax.Comment), yamlNone
		case (c == '-' || c == '?') && (i+1 == len(s) || s[i+1] == ' '):
			i++
			dst = add(dst, from, i, syntax.Punctuation)
			for k := i; k < len(s); k++ {
				if s[k] != ' ' {
					key = k
					break
				}
			}
		case c == '"' || c == '\'':
			i++
			if !quoted(from, c) {
				if c == '"' {
					return dst, yamlDouble
				}
				return dst, yamlSingle
			}
		case c == '{' || c == '[':
			flow++
			i++
			dst = add(dst, from, i, syntax.Punctuation)
		case flow > 0 && (c == '}' || c == ']' || c == ','):
			if c != ',' {
				flow--
			}
			i++
			dst = add(dst, from, i, syntax.Punctuation)
		case c == ':' && yamlKeyEnd(s, i):
			i++
			dst = add(dst, from, i, syntax.Punctuation)
		case c == '&' || c == '*' || c == '!':
			for i < len(s) && s[i] != ' ' && s[i] != ',' {
				i++
			}
			kind := syntax.Variable
			if c == '!' {
				kind = syntax.Type
			}
			dst = add(dst, from, i, kind)
		case c == '|' || c == '>':
			end := i + 1 // of what can be after it, up to a comment
			for end < len(s) && strings.IndexByte("+-0123456789 \r", s[end]) >= 0 {
				end++
			}
			if end == len(s) || s[end] == '#' && s[end-1] == ' ' {
				if end < len(s) {
					end--
				}
				dst = add(dst, i, end, syntax.Operator)
				return add(dst, end, len(s), syntax.Comment), yamlBlock | syntax.State(min(key+1, maxIndent))<<modeBits //nolint:gosec // It's small.
			}
			i++
		default:
			isKey := false
			for i < len(s) {
				if s[i] == ':' && yamlKeyEnd(s, i) {
					isKey = true
					break
				}
				if s[i] == '#' && s[i-1] == ' ' || flow > 0 && flowEnds[s[i]] {
					break
				}
				i++
			}
			word := trimEnd(s[from:i])
			kind := syntax.Tag
			if !isKey {
				kind = yamlKind(word)
			}
			dst = add(dst, from, from+len(word), kind)
			if i == from {
				i++
			}
		}
	}
	return dst, yamlNone
}

// yamlKeyEnd reports whether a ":" that ends a key is at at.
func yamlKeyEnd(s string, at int) bool {
	return at < len(s) && s[at] == ':' && (at+1 == len(s) || spaces[s[at+1]] || s[at+1] == ',')
}

// yamlKind returns what a value without quotes is.
func yamlKind(s string) syntax.Kind {
	if s == "" {
		return syntax.Plain
	}
	if len(s) <= len("false") {
		for _, w := range [...]string{"true", "false", "null", "~", "yes", "no", "on", "off"} {
			if strings.EqualFold(s, w) {
				return syntax.Constant
			}
		}
	}
	if s[0] > '9' {
		return syntax.Plain
	}
	digits := false
	for i := range len(s) {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digits = true
		case strings.IndexByte("+-._:eExXTZabcdfABCDF", c) < 0 || i == 0 && strings.IndexByte("+-.", c) < 0:
			return syntax.Plain
		}
	}
	if digits {
		return syntax.Number
	}
	return syntax.Plain
}

func lexDiff(_ *Language, _ syntax.State, s string, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	kind := syntax.Plain
	switch {
	case strings.HasPrefix(s, "+++"), strings.HasPrefix(s, dashes), strings.HasPrefix(s, "diff "):
		kind = syntax.Heading
	case strings.HasPrefix(s, "+"), strings.HasPrefix(s, ">"):
		kind = syntax.Inserted
	case strings.HasPrefix(s, "-"), strings.HasPrefix(s, "<"):
		kind = syntax.Deleted
	case strings.HasPrefix(s, "@@"):
		if end := strings.Index(s[2:], "@@"); end >= 0 {
			dst = add(dst, 0, end+4, syntax.Keyword)
			return add(dst, end+4, len(s), syntax.Comment), 0
		}
	case s != "" && s[0] != ' ' && s[0] != '\\':
		kind = syntax.Comment // index 1234, new file mode, and the like
	}
	return add(dst, 0, len(s), kind), 0
}
