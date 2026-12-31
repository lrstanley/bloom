// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"strings"
	"unicode/utf8"

	"bloomfx.dev/petals/content/code/syntax"
)

// class is what a byte can start or be a part of.
type class uint16

const (
	isName class = 1 << iota
	isDigit
	isSpace
	isQuote   // it starts a string
	isComment // or a comment
	isMark    // or something else that's looked at before names
	isPunct   // it's punctuation rather than an operator
	isClose   // it ends what a value can be, so a division can follow
	isLink    // what's named after a keyword can still come after it
)

// table is what's worked out from a [Language] once.
type table struct {
	of       [256]class
	stops    [256]uint32 // which strings have something to look at there, a bit for each
	words    words
	comments []string
	prefixes map[string]prefix
}

// prefix is what a word before a string says about it.
type prefix uint8

const (
	rawPrefix  prefix = 1 << iota // it has no escapes
	codePrefix                    // it has code in brackets
)

func (l *Language) build() {
	t := &table{}
	l.table = t
	for c := range 256 {
		switch b := byte(c); {
		case b >= '0' && b <= '9':
			t.of[c] = isName | isDigit
		case b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= utf8.RuneSelf:
			t.of[c] = isName
		case b == ' ' || b == '\t' || b == '\r':
			t.of[c] = isSpace
		}
	}
	for c, as := range map[string]class{"()[]{},;.:": isPunct, ")]}": isClose, ".*&(<": isLink} {
		for i := range len(c) {
			t.of[c[i]] |= as
		}
	}
	put := func(s string, as class) {
		for i := range len(s) {
			t.of[s[i]] |= as
		}
	}
	first := func(s string, as class) { put(s[:min(len(s), 1)], as) }
	put(l.NameChars, isName)
	for i := range l.Strings {
		first(l.Strings[i].Open, isQuote)
	}
	first(l.HereDoc, isQuote)
	t.comments = l.LineComments
	if l.LineComment != "" {
		t.comments = append([]string{l.LineComment}, t.comments...)
	}
	for _, s := range t.comments {
		first(s, isComment)
	}
	for _, s := range l.BlockComments {
		first(s[0], isComment)
	}
	put(l.Variables+l.Attributes+l.Symbols, isMark)
	first(l.Directive, isMark)

	list := map[string]word{}
	add := func(text string, set func(*word)) {
		for w := range strings.FieldsSeq(text) {
			if l.IgnoreCase {
				w = strings.ToLower(w)
			}
			it := list[w]
			set(&it)
			list[w] = it
		}
	}
	add(l.Functions, func(w *word) { w.kind = syntax.Function })
	add(l.Types, func(w *word) { w.kind = syntax.Type })
	add(l.Constants, func(w *word) { w.kind = syntax.Constant })
	add(l.Keywords, func(w *word) { w.kind = syntax.Keyword })
	add(l.NameFunctions, func(w *word) { w.next = syntax.Function })
	add(l.NameTypes, func(w *word) { w.next = syntax.Type })
	t.words = newWords(list)

	t.prefixes = map[string]prefix{}
	for w := range strings.FieldsSeq(l.Prefixes) {
		var p prefix
		if strings.ContainsAny(w, "rR") {
			p |= rawPrefix
		}
		if strings.ContainsAny(w, "fF") {
			p |= codePrefix
		}
		t.prefixes[w] = p
	}
	for k := range l.Strings {
		t.stop(&l.Strings[k], l.Variables, 1<<(k&31))
	}
}

// stop notes which characters mean something in a string, whose bit is bit.
func (t *table) stop(q *String, variables string, bit uint32) {
	if q.Close == "" {
		for c := range t.stops {
			t.stops[c] |= bit
		}
		return
	}
	in := q.Close[:1] + `\{}` + q.Code[0][:min(len(q.Code[0]), 1)]
	if q.Format {
		in += "%"
	}
	if q.Variables {
		in += variables
	}
	for i := range len(in) {
		t.stops[in[i]] |= bit
	}
}

// What a line leaves open. The rest of the state says which one, and takes at most 32 bits
// in all, so that a language can be inside another.
const (
	openNothing = iota
	openComment // which of the block comments, and how many are inside each other
	openString  // which of the strings
	openHere    // a hash of the name of its end
)

const (
	openBits = 2
	whichMax = 1<<5 - 1
	hashMask = 1<<28 - 1
	// openTabs is added to a hash if the end can be indented.
	openTabs = 1 << 30
)

// hereString is what [Language.HereDoc] is where the end can be followed by more.
const hereString = "<<<"

// lexer reads a line.
type lexer struct {
	l    *Language
	s    string
	i    int // where it is
	dst  []syntax.Token
	open syntax.State
	here syntax.State // what's open once the line ends

	depth     int  // how many strings the code is in
	directive bool // whether the line is for another program than the compiler
	named     int  // where the last name ended that isn't a keyword
}

const (
	// maxCode is how many strings can be in each other's code.
	maxCode = 3
	// maxCloser is how far the end of a bracket or a pattern in a line can be. Without
	// a limit, a line that opens thousands and closes none would take very long.
	maxCloser = 1 << 10
)

// add adds what's between from and to, which is of kind.
func (x *lexer) add(from, to int, kind syntax.Kind) { x.dst = add(x.dst, from, to, kind) }

func add(dst []syntax.Token, from, to int, kind syntax.Kind) []syntax.Token {
	if to <= from || kind == syntax.Plain {
		return dst
	}
	if n := len(dst); n > 0 && dst[n-1].End == from && dst[n-1].Kind == kind {
		dst[n-1].End = to
		return dst
	}
	return append(dst, syntax.Token{Start: from, End: to, Kind: kind})
}

// line reads a line of a language that's only a table.
func (l *Language) line(prev syntax.State, s string, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	l.once.Do(l.build)
	x := lexer{l: l, s: s, dst: dst}
	if prev != 0 && !x.resume(prev) || !x.run() {
		return x.dst, x.open
	}
	return x.dst, x.here
}

// run reads what's left of the line. It reports whether nothing is still open at its end,
// except for what starts on the next line.
func (x *lexer) run() bool { //nolint:gocognit // Each case is short, and the order of them matters.
	l, s := x.l, x.s
	t := l.table
	var after syntax.Kind // what a name is because of the keyword before it
	value := true         // whether a pattern can start here, rather than a division
	start := x.i == 0     // whether there was only space so far
	for x.i < len(s) {
		c := s[x.i]
		of := t.of[c]
		if of&isSpace != 0 {
			x.i++
			continue
		}
		at, first := x.i, start
		start = false
		if of&isComment != 0 {
			if ended, ok := x.comment(); !ended {
				return false
			} else if ok {
				continue
			}
		}
		if of&isMark != 0 && x.mark(first) {
			value, after = false, 0
			continue
		}
		if of&isQuote != 0 {
			if ended, ok := x.quote(at, at, 0); !ended {
				return false
			} else if ok {
				value, after = false, 0
				continue
			}
		}
		if first && (l.Sections || l.Targets) && x.heading() {
			continue
		}
		switch {
		case of&isDigit != 0 || (c == '.' || of&isName != 0 && (c == '-' || c == '+')) && x.digit(at+1) && (c != '.' || at == 0 || s[at-1] != '.'):
			x.number()
			value, after = false, 0
		case of&isName != 0:
			i := at + 1
			for i < len(s) && t.of[s[i]]&isName != 0 {
				i++
			}
			x.i = i
			if i < len(s) && t.of[s[i]]&isQuote != 0 && len(t.prefixes) > 0 {
				if p, is := t.prefixes[s[at:i]]; is {
					if ended, ok := x.quote(at, i, p); !ended {
						return false
					} else if ok {
						value = false
						continue
					}
				}
			}
			kind, next := x.name(at, after, first)
			x.add(at, x.i, kind)
			value, after = kind == syntax.Keyword, next
			if !value {
				x.named = x.i
			}
		case l.Lifetimes && c == '\'':
			x.i++
			for x.i < len(s) && t.of[s[x.i]]&isName != 0 {
				x.i++
			}
			x.add(at, x.i, syntax.Attribute)
		case c == '/' && l.Regexps && value && x.pattern():
			value = false
		default:
			x.i++
			x.add(at, x.i, of.operator())
			value = of&isClose == 0
			if of&isLink == 0 {
				after = 0
			}
			if c == '(' && after != 0 {
				if at > 0 && s[at-1] == ' ' {
					after = x.receiver(after)
				} else {
					after = 0
				}
			}
		}
	}
	return true
}

// digit reports whether there's a digit at at.
func (x *lexer) digit(at int) bool { return at < len(x.s) && x.s[at] >= '0' && x.s[at] <= '9' }

// operator returns what a character is that's nothing else.
func (c class) operator() syntax.Kind {
	if c&isPunct != 0 {
		return syntax.Punctuation
	}
	return syntax.Operator
}

// receiver skips what's in brackets between a keyword and the name after it, as in
// "func (s *Server) run()". If that's not what the bracket is for, no name follows.
func (x *lexer) receiver(after syntax.Kind) syntax.Kind {
	end := strings.IndexByte(near(x.s[x.i:]), ')')
	if end < 0 {
		return 0
	}
	rest := strings.TrimLeft(x.s[x.i+end+1:], " ")
	if rest == "" || x.l.table.of[rest[0]]&isName == 0 {
		return 0
	}
	in := x.s[x.i : x.i+end]
	at := x.i
	for i := 0; i < len(in); {
		if x.l.table.of[in[i]]&isName == 0 {
			if in[i] != ' ' {
				x.add(at+i, at+i+1, x.l.table.of[in[i]].operator())
			}
			i++
			continue
		}
		j := i
		for j < len(in) && x.l.table.of[in[j]]&isName != 0 {
			j++
		}
		if i > 0 && (in[i-1] == '*' || in[i-1] == ' ') {
			x.add(at+i, at+j, syntax.Type)
		}
		i = j
	}
	x.i += end
	return after
}

// name returns what the name that starts at from and ends at x.i is, and what the one after
// it is because of it. first is whether the line starts with it.
func (x *lexer) name(from int, after syntax.Kind, first bool) (kind, next syntax.Kind) { //nolint:gocognit // Each case is short, and the order of them matters.
	l, s := x.l, x.s
	text := s[from:x.i]
	var known *word
	if l.IgnoreCase {
		var low [32]byte
		if len(text) <= len(low) {
			for i := range len(text) {
				c := text[i]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				low[i] = c
			}
			known = l.table.words.find(string(low[:len(text)]))
		}
	} else {
		known = l.table.words.find(text)
	}
	if known != nil && known.kind == syntax.Plain {
		known = nil
	}
	field := from > 0 && s[from-1] == '.' && (from < 2 || s[from-2] != '.')
	if l.Keys != "" && x.isKey(x.i) && (known == nil || known.kind != syntax.Keyword || !l.Calls) {
		return syntax.Tag, 0
	}
	if known != nil && !field && (first || !l.FirstKeywords || known.kind != syntax.Keyword) {
		return known.kind, known.next
	}
	follows := byte(0) // what's right after it
	if x.i < len(s) {
		follows = s[x.i]
	}
	if after != 0 {
		if follows == '.' { // the name is that of a method, or in a package
			if l.TypeAfter {
				return syntax.Plain, after
			}
			return syntax.Type, after
		}
		return after, 0
	}
	if l.TypeAfter && !field && x.typeAfter(from, text, follows) {
		if follows == '.' {
			return syntax.Plain, syntax.Type
		}
		return syntax.Type, 0
	}
	switch {
	case l.Macros && follows == '!' && (x.i+1 == len(s) || s[x.i+1] != '='):
		return syntax.Function, 0
	case l.Calls && follows == '(':
		if l.Capitals && !l.CapitalFunctions && !field && capital(text) != syntax.Plain {
			return syntax.Type, 0
		}
		return syntax.Function, 0
	case l.Heads && from > 0 && s[from-1] == '(':
		return syntax.Function, 0
	case l.Capitals:
		return capital(text), 0
	case l.Upper && capital(text) == syntax.Constant:
		return syntax.Constant, 0
	case l.TypeBefore && !field && !x.directive && x.typeBefore():
		return syntax.Type, 0
	}
	return syntax.Plain, 0
}

// typeAfter reports whether the name at from is a type by what's before it, in a language
// where that's the name of a value, as in "p *Point". follows is what's right after it.
func (x *lexer) typeAfter(from int, text string, follows byte) bool {
	s := x.s
	switch follows {
	case '{': // Point{1, 2}
		return true
	case '(':
		return false
	}
	at := from
	for at > 0 && (s[at-1] == '*' || s[at-1] == ']' || s[at-1] == '[' || s[at-1] == '.') {
		at--
	}
	if at == 0 {
		return false
	}
	before := s[at-1]
	switch before {
	case ' ', '\t':
		for at > 0 && (s[at-1] == ' ' || s[at-1] == '\t') {
			at--
		}
		if at > 0 && (at == x.named || s[at-1] == ')') {
			return true // "p Point", or "run() Point"
		}
	case '(':
		if at > 1 && s[at-2] == '.' && at == from { // v.(Point)
			return true
		}
	}
	if text[0] < 'A' || text[0] > 'Z' {
		return false
	}
	// []Point and *Point, but not n*Point
	return s[from-1] == ']' || s[from-1] == '*' && x.l.table.of[before]&(isName|isClose) == 0
}

// typeBefore reports whether the name that ends at x.i is a type by what's after it, in
// a language where that's the name of a value, as in "Point *p".
func (x *lexer) typeBefore() bool {
	s, at := x.s, x.i
	for at < len(s) && (s[at] == ' ' || s[at] == '\t') {
		at++
	}
	if at == x.i {
		return false
	}
	for at < len(s) && (s[at] == '*' || s[at] == '&') {
		at++
	}
	return at < len(s) && x.l.table.of[s[at]]&(isName|isDigit) == isName
}

// capital returns what a name is by its capitals.
func capital(word string) syntax.Kind {
	i := 0
	for i < len(word)-1 && word[i] == '_' {
		i++
	}
	if word[i] < 'A' || word[i] > 'Z' {
		return syntax.Plain
	}
	if i == len(word)-1 {
		return syntax.Type
	}
	for ; i < len(word); i++ {
		if word[i] >= 'a' && word[i] <= 'z' {
			return syntax.Type
		}
	}
	return syntax.Constant
}

// isKey reports whether what ends at at is a key, by what's after it.
func (x *lexer) isKey(at int) bool {
	for at < len(x.s) && x.s[at] == ' ' {
		at++
	}
	if at == len(x.s) || strings.IndexByte(x.l.Keys, x.s[at]) < 0 {
		return false
	}
	if at+1 == len(x.s) {
		return true
	}
	if x.s[at+1] == '/' && x.l.LineComment != "//" && strings.HasPrefix(x.s[at:], "://") {
		return false // it's an address
	}
	return x.s[at+1] != '=' && x.s[at+1] != ':' // == and :: are operators
}

// heading reads a line that starts with a section or a target.
func (x *lexer) heading() bool {
	if x.l.Sections && x.s[x.i] == '[' {
		if end := strings.LastIndexByte(x.s, ']'); end > x.i {
			rest := strings.TrimLeft(x.s[end+1:], " \t\r")
			if rest == "" || strings.HasPrefix(rest, x.l.LineComment) {
				x.add(x.i, end+1, syntax.Heading)
				x.i = end + 1
				return true
			}
		}
	}
	if x.l.Targets && x.i == 0 {
		end := strings.IndexByte(x.s, ':')
		if end > 0 && !strings.ContainsAny(x.s[:end], "=#") && !strings.HasPrefix(x.s[end:], ":=") && !strings.HasPrefix(x.s[end:], "::=") {
			x.add(0, end, syntax.Function)
			x.i = end
			return true
		}
	}
	return false
}

// number reads a number.
func (x *lexer) number() {
	from, s := x.i, x.s
	if s[from] == '-' || s[from] == '+' {
		x.i++
	}
	hex := strings.HasPrefix(s[from:], "0x") || strings.HasPrefix(s[from:], "0X")
	for ; x.i < len(s); x.i++ {
		c := s[x.i]
		switch {
		case c >= '0' && c <= '9' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			continue
		case c == '.' && (x.i+1 == len(s) || s[x.i+1] != '.' && (x.l.table.of[s[x.i+1]]&isName == 0 || x.l.table.of[s[x.i+1]]&isDigit != 0)):
			continue // but not in 1..5 or 1.max()
		case (c == '-' || c == ':') && strings.IndexByte(x.l.NameChars, '-') >= 0 && x.i > from && x.i+1 < len(s) && x.l.table.of[s[x.i+1]]&isDigit != 0:
			continue // a date or a time
		case c == '\'' && x.i+1 < len(s) && x.l.table.of[s[x.i+1]]&(isName|isDigit) != 0:
			continue // 1'000 in C++, 8'hff in Verilog, and 1'i32 in Nim
		case (c == '+' || c == '-') && !hex && (s[x.i-1]|0x20) == 'e' && x.i+1 < len(s) && s[x.i+1] >= '0' && s[x.i+1] <= '9':
			continue
		}
		break
	}
	x.add(from, x.i, syntax.Number)
}

// pattern reads a pattern such as /a.b/, unless there's no end to it on the line.
func (x *lexer) pattern() bool {
	set := false
	for i := x.i + 1; i < min(len(x.s), x.i+maxCloser); i++ {
		switch x.s[i] {
		case '\\':
			i++
		case '[':
			set = true
		case ']':
			set = false
		case '/':
			if set {
				continue
			}
			if i == x.i+1 {
				return false
			}
			i++
			for i < len(x.s) && x.s[i] >= 'a' && x.s[i] <= 'z' {
				i++
			}
			x.add(x.i, i, syntax.String)
			x.i = i
			return true
		}
	}
	return false
}

// mark reads a variable, an attribute, a symbol or a directive. first is whether there's
// only space before it.
func (x *lexer) mark(first bool) bool { //nolint:gocognit // Each case is short, and the order of them matters.
	l, s, from := x.l, x.s, x.i
	c := s[from]
	switch {
	case first && l.Directive != "" && strings.HasPrefix(s[from:], l.Directive):
		i := from + len(l.Directive)
		for i < len(s) && s[i] == ' ' {
			i++
		}
		word := i
		for i < len(s) && l.table.of[s[i]]&isName != 0 {
			i++
		}
		if i == word {
			return false
		}
		x.add(from, i, syntax.Keyword)
		x.i, x.directive = skipSpaces(s, i), true
		if s[word:i] == "include" && x.i < len(s) && s[x.i] == '<' {
			if end := strings.IndexByte(s[x.i:], '>'); end > 0 {
				x.add(x.i, x.i+end+1, syntax.String)
				x.i += end + 1
			}
		}
		return true
	case strings.IndexByte(l.Variables, c) >= 0:
		if n := x.variable(from); n > 0 {
			x.add(from, from+n, syntax.Variable)
			x.i = from + n
			return true
		}
	case strings.IndexByte(l.Attributes, c) >= 0:
		i := from + 1
		if i < len(s) && s[i] == '!' {
			i++
		}
		if i < len(s) && s[i] == '[' { // #[derive(Debug)]
			end := strings.LastIndexByte(s, ']')
			if end < i {
				end = len(s) - 1
			} else if near := closing(s[i:]); near > 0 {
				end = i + near - 1
			}
			x.add(from, end+1, syntax.Attribute)
			x.i = end + 1
			return true
		}
		for i < len(s) && (l.table.of[s[i]]&isName != 0 || s[i] == '.') {
			i++
		}
		if i == from+1 && c == '\\' && i < len(s) { // \% and \\ in LaTeX
			_, n := utf8.DecodeRuneInString(s[i:])
			i += n
		}
		if i > from+1 {
			x.add(from, i, syntax.Attribute)
			x.i = i
			return true
		}
	case strings.IndexByte(l.Symbols, c) >= 0:
		if from > 0 && (s[from-1] == c || l.table.of[s[from-1]]&isName != 0) {
			return false
		}
		i := from + 1
		if i == len(s) || l.table.of[s[i]]&isName == 0 || l.table.of[s[i]]&isDigit != 0 {
			return false
		}
		for i < len(s) && l.table.of[s[i]]&isName != 0 {
			i++
		}
		x.add(from, i, syntax.Constant)
		x.i = i
		return true
	}
	return false
}

// variable returns how long the variable at at is, such as $name, ${name} or $1. It's 0 if
// there's none.
func (x *lexer) variable(at int) int {
	s := x.s[at:]
	i := 1
	for i < min(len(s), maxMarks) && s[i] == s[0] {
		i++ // $$ and @@
	}
	if i == len(s) {
		return 0
	}
	switch c := s[i]; {
	case c == '{', c == '(' && x.l.Targets:
		if end := closing(s[i:]); end > 0 {
			return i + end
		}
		return 0
	case x.l.table.of[c]&isDigit != 0:
		return i + 1
	case c == '#' && i+1 < len(s) && x.l.table.of[s[i+1]]&isName != 0:
		i++ // $#list
	case strings.IndexByte("?!#*@-", c) >= 0 && s[0] == '$':
		return i + 1
	}
	from := i
	for i < len(s) && x.l.table.of[s[i]]&isName != 0 {
		i++
	}
	if i == from {
		if from > 1 {
			return from // $$ alone
		}
		return 0
	}
	return i
}

// maxMarks is how many characters such as $ can start a variable.
const maxMarks = 4

// closing returns where the bracket that s starts with is closed, just after that, or 0.
func closing(s string) int {
	open, end, depth := s[0], s[0]+2, 0
	if open == '(' {
		end = ')'
	}
	for i := range min(len(s), maxCloser) {
		switch s[i] {
		case open:
			depth++
		case end:
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

// comment reads a comment, if one starts here. It isn't ended if it goes on past the line.
func (x *lexer) comment() (ended, ok bool) {
	s := x.s[x.i:]
	for _, p := range x.l.table.comments {
		if x.l.firstComments && strings.TrimLeft(x.s[:x.i], " \t") != "" {
			break
		}
		if !strings.HasPrefix(s, p) || x.l.SpacedComments && x.i > 0 && x.l.table.of[x.s[x.i-1]]&isSpace == 0 {
			continue
		}
		// A longer start of a block comment wins, as in Lua.
		longer := false
		for _, b := range x.l.BlockComments {
			longer = longer || len(b[0]) > len(p) && strings.HasPrefix(s, b[0])
		}
		if !longer {
			x.add(x.i, len(x.s), syntax.Comment)
			x.i, x.open = len(x.s), x.here
			return false, true
		}
	}
	for k, b := range x.l.BlockComments {
		if strings.HasPrefix(s, b[0]) {
			return x.block(k, x.i, x.i+len(b[0]), 1), true
		}
	}
	return true, false
}

// block reads block comment k from from, looking for its end from at on. depth is how many
// are open. It reports whether the comment ends.
func (x *lexer) block(k, from, at, depth int) bool {
	b := &x.l.BlockComments[k]
	end := -2 // where the next end is, once that's known
	for {
		if end != -1 && end < at {
			if end = strings.Index(x.s[at:], b[1]); end >= 0 {
				end += at
			}
		}
		if x.l.NestedComments {
			rest := x.s[at:]
			if end >= 0 {
				rest = x.s[at:min(end+len(b[0])-1, len(x.s))]
			}
			if in := strings.Index(rest, b[0]); in >= 0 {
				depth, at = min(depth+1, whichMax), at+in+len(b[0])
				continue
			}
		}
		if end < 0 {
			x.add(from, len(x.s), syntax.Comment)
			x.i = len(x.s)
			x.open = openComment | syntax.State(k<<openBits|depth<<(openBits+5)) //nolint:gosec // Both are small.
			return false
		}
		at = end + len(b[1])
		depth--
		if depth == 0 {
			x.add(from, at, syntax.Comment)
			x.i = at
			return true
		}
	}
}
