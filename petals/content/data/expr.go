// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/match"
)

// The filter's expressions are a small part of jq's language: paths, pipes,
// commas, comparisons, and functions that test a value. Each part is an expr,
// which gives any number of values for the value it's run on.

// value is a value that an expression is run on, or gives. at is its node in
// the documents. It's nil for a value the expression made, such as a literal,
// or the null of a key that isn't there.
type value struct {
	at *node
	of *Node
}

func valueOf(n *node) value { return value{at: n, of: n.of} }

var (
	null = &Node{Kind: Null, Value: nullText}
	yes  = &Node{Kind: Bool, Value: strconv.FormatBool(true)}
	no   = &Node{Kind: Bool, Value: strconv.FormatBool(false)}
)

func boolean(b bool) value {
	if b {
		return value{of: yes}
	}
	return value{of: no}
}

// truth reports whether v counts as true, which is any value but false and null.
func (v value) truth() bool { return v.of.Kind != Null && (v.of.Kind != Bool || v.of.truth()) }

// maxSteps limits how many values an expression can go through, so that one
// like "..|..|.." doesn't stop the program. A select takes about five for each
// value it tests, so it's enough for several of them on a million values.
const maxSteps = 20_000_000

var (
	errTooMuch = errors.New("goes through too many values")
	errNotPath = errors.New("not a path, try select(…)")
)

// run is one run of an expression.
type run struct {
	steps  int
	prefix bool // see [begun]
	err    error
}

// step counts a value gone through, and reports whether to go on.
func (r *run) step() bool {
	r.steps++
	if r.steps > maxSteps {
		r.err = errTooMuch
	}
	return r.err == nil
}

// expr runs a part of an expression on in, and calls out with each value it
// gives.
type expr func(r *run, in value, out func(value))

// results returns the nodes that e gives for each of docs, in the order it
// gives them. If there are none, and e ends in a name, that name can also be the
// start of a key.
func (e expr) results(docs []*node) ([]*node, error) {
	for _, prefix := range [...]bool{false, true} {
		r := run{prefix: prefix}
		var ns []*node
		other := false // whether e gave a value that isn't in the documents
		for _, d := range docs {
			e(&r, valueOf(d), func(v value) {
				if v.at != nil {
					ns = append(ns, v.at)
				}
				other = other || (v.at == nil && v.of != null)
			})
		}
		switch {
		case r.err != nil:
			return nil, r.err
		case other:
			return nil, errNotPath
		case len(ns) > 0:
			return ns, nil
		}
	}
	return nil, nil
}

// any reports whether e gives a value for in that counts as true.
func (e expr) any(r *run, in value) bool {
	found := false
	e(r, in, func(v value) { found = found || v.truth() })
	return found
}

func identity(_ *run, in value, out func(value)) { out(in) }

func literal(n Node) expr {
	return func(_ *run, _ value, out func(value)) { out(value{of: &n}) }
}

// each gives the values in an array or object.
func each(r *run, in value, out func(value)) {
	if in.at == nil {
		return
	}
	for _, k := range in.at.children() {
		if !r.step() {
			return
		}
		out(valueOf(k))
	}
}

// recurse gives the value and everything inside it.
func recurse(r *run, in value, out func(value)) {
	if !r.step() {
		return
	}
	out(in)
	each(r, in, func(v value) { recurse(r, v, out) })
}

func pipe(a, b expr) expr {
	return func(r *run, in value, out func(value)) {
		a(r, in, func(v value) {
			if r.step() {
				b(r, v, out)
			}
		})
	}
}

// field gives the value of the key name. For an object without the key, it
// gives null, unless strict is set.
func field(name string, strict bool) expr {
	return func(_ *run, in value, out func(value)) {
		if in.of.Kind != Object {
			if in.of.Kind == Null && !strict {
				out(value{of: null})
			}
			return
		}
		if in.at != nil {
			// If the key is there twice, the last one counts, as in jq.
			for i, kid := range slices.Backward(in.at.of.Children) {
				if kid.Key == name {
					out(valueOf(in.at.children()[i]))
					return
				}
			}
		}
		if !strict {
			out(value{of: null})
		}
	}
}

// begun gives the value of the key name, or in a run with prefix set, those of
// each key that starts with it. It's for a name at the end of an expression,
// which can still be being typed.
func begun(name string) expr {
	whole := field(name, true)
	return func(r *run, in value, out func(value)) {
		if !r.prefix {
			whole(r, in, out)
			return
		}
		each(r, in, func(v value) {
			if match.HasPrefixFold(v.of.Key, name) {
				out(v)
			}
		})
	}
}

// item gives item i of an array, or null if there's none. A negative i counts
// from the end.
func item(i int) expr {
	return func(_ *run, in value, out func(value)) {
		switch {
		case in.of.Kind == Null:
			out(value{of: null})
		case in.of.Kind != Array:
		default:
			at := i
			if at < 0 {
				at += len(in.of.Children)
			}
			if in.at == nil || at < 0 || at >= len(in.of.Children) {
				out(value{of: null})
				return
			}
			out(valueOf(in.at.children()[at]))
		}
	}
}

// slice gives the items of an array from from up to to, each on its own, which
// jq gives as one array. Negative ones count from the end.
func slice(from, to *int) expr {
	return func(r *run, in value, out func(value)) {
		if in.of.Kind != Array || in.at == nil {
			return
		}
		n := len(in.of.Children)
		bound := func(p *int, unset int) int {
			if p == nil {
				return unset
			}
			i := *p
			if i < 0 {
				i += n
			}
			return min(max(i, 0), n)
		}
		a, b := bound(from, 0), bound(to, n)
		for i := a; i < b && r.step(); i++ {
			out(valueOf(in.at.children()[i]))
		}
	}
}

// choose gives in if cond gives a value for it that counts as true.
func choose(cond expr) expr {
	return func(r *run, in value, out func(value)) {
		if r.step() && cond.any(r, in) {
			out(in)
		}
	}
}

// compare gives whether test holds for each value of a with each value of b.
func compare(a, b expr, test func(a, b *Node) bool) expr {
	return func(r *run, in value, out func(value)) {
		a(r, in, func(x value) {
			b(r, in, func(y value) {
				if r.step() {
					out(boolean(test(x.of, y.of)))
				}
			})
		})
	}
}

// equal reports whether a and b are the same value. Numbers are the same if
// they're worth the same, and objects whatever the order of their keys is.
func equal(a, b *Node) bool {
	if a.Kind != b.Kind || len(a.Children) != len(b.Children) {
		return false
	}
	switch a.Kind {
	case Null:
		return true
	case Bool:
		return a.truth() == b.truth()
	case Number:
		x, xok := parseNumber(a.Value)
		y, yok := parseNumber(b.Value)
		if !xok || !yok {
			return a.Value == b.Value
		}
		return x.f == y.f && x.compare(y) == 0 // a NaN is not the same as anything
	case String:
		return a.Value == b.Value
	case Array:
		for i := range a.Children {
			if !equal(&a.Children[i], &b.Children[i]) {
				return false
			}
		}
	case Object:
		for i := range a.Children {
			x, found := &a.Children[i], false
			for j := 0; j < len(b.Children) && !found; j++ {
				y := &b.Children[j]
				found = x.Key == y.Key && equal(x, y)
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// ordered returns a test of the order of two numbers, or two strings. It never
// holds for other values, or for two of different kinds, where jq would order
// them by kind. So "select(.replicas > 1)" leaves out what has no replicas.
func ordered(test func(c int) bool) func(a, b *Node) bool {
	return func(a, b *Node) bool {
		switch {
		case a.Kind == Number && b.Kind == Number:
			x, xok := parseNumber(a.Value)
			y, yok := parseNumber(b.Value)
			return xok && yok && !math.IsNaN(x.f) && !math.IsNaN(y.f) && test(x.compare(y))
		case a.Kind == String && b.Kind == String:
			return test(strings.Compare(a.Value, b.Value))
		}
		return false
	}
}

// texts returns a test of two strings, which doesn't hold for other values.
func texts(test func(a, b string) bool) func(a, b *Node) bool {
	return func(a, b *Node) bool { return a.Kind == String && b.Kind == String && test(a.Value, b.Value) }
}

// has reports whether a has the key or the index b.
func has(a, b *Node) bool {
	switch {
	case a.Kind == Object && b.Kind == String:
		return slices.ContainsFunc(a.Children, func(n Node) bool { return n.Key == b.Value })
	case a.Kind == Array && b.Kind == Number:
		i, ok := parseNumber(b.Value)
		return ok && i.f >= 0 && i.f < float64(len(a.Children))
	}
	return false
}

// length gives the length of a string in characters, how many values there are
// in an array or object, 0 for null, and the size of a number without its sign.
func length(_ *run, in value, out func(value)) {
	n := Node{Kind: Number}
	switch in.of.Kind {
	case Null, Array, Object:
		n.Value = strconv.Itoa(len(in.of.Children))
	case String:
		n.Value = strconv.Itoa(utf8.RuneCountInString(in.of.Value))
	case Number:
		n.Value = strings.TrimPrefix(in.of.Value, "-")
	case Bool:
		return
	}
	out(value{of: &n})
}

// kindsOf are the functions that give a value only if it's of one of some kinds.
var kindsOf = map[string][]Kind{
	"nulls":     {Null},
	"booleans":  {Bool},
	"numbers":   {Number},
	"strings":   {String},
	"arrays":    {Array},
	"objects":   {Object},
	"scalars":   {Null, Bool, Number, String},
	"iterables": {Array, Object},
	"values":    {Bool, Number, String, Array, Object},
}

// tests are the functions that test a value against their argument.
var tests = map[string]func(a, b *Node) bool{
	"has":        has,
	"contains":   texts(strings.Contains),
	"startswith": texts(strings.HasPrefix),
	"endswith":   texts(strings.HasSuffix),
}

// isExpr reports whether the query q is an expression, rather than text to look
// for.
func isExpr(q string) bool {
	return strings.HasPrefix(q, ".") || strings.HasPrefix(q, "(.") || isSelect(q)
}

func isSelect(q string) bool {
	rest, ok := strings.CutPrefix(q, "select")
	return ok && strings.HasPrefix(strings.TrimSpace(rest), "(")
}

// parse returns the expression that src says. An error says what's wrong in a
// few words, because it goes at the end of the filter's line.
func parse(src string) (expr, error) {
	p := parser{src: src}
	p.next()
	e := p.pipe()
	if p.err == nil && p.tok != tokEnd {
		p.unexpected()
	}
	if p.err != nil {
		return nil, p.err
	}
	if isSelect(src) {
		// On its own, select would only ever give a whole document.
		e = pipe(recurse, e)
	}
	return e, nil
}

// token is the kind of a token of an expression.
type token uint8

const (
	tokEnd    token = iota
	tokOp           // a sign, or a few that go together, such as "=="
	tokName         // a name, such as "select"
	tokField        // a dot with a name or a string after it, or with neither at the end
	tokString       // a string in quotes
	tokNumber
)

// parser reads an expression. It keeps the first error, and once there's one,
// every token is tokEnd.
type parser struct {
	src string
	pos int
	at  int // where the token starts

	tok   token
	text  string // the token's text, or what a string or field says
	begun bool   // whether the expression ends right after a dot or a name
	space bool   // whether there's space before the token
	deep  int    // how many parentheses the parser is in
	err   error
}

func (p *parser) failf(format string, args ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, args...)
	}
	p.tok, p.text, p.pos = tokEnd, "", len(p.src)
}

// unexpected fails because of the current token.
func (p *parser) unexpected() {
	switch p.tok {
	case tokEnd:
		p.failf("not finished")
	case tokField:
		p.failf("unexpected .%s", p.text)
	case tokOp, tokName, tokString, tokNumber:
		p.failf("unexpected %s", p.text)
	}
}

func isNameByte(c byte, first bool) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || !first && c >= '0' && c <= '9'
}

// name reads a name, which can be empty.
func (p *parser) name() string {
	from := p.pos
	for p.pos < len(p.src) && isNameByte(p.src[p.pos], p.pos == from) {
		p.pos++
	}
	return p.src[from:p.pos]
}

// next reads the next token.
func (p *parser) next() {
	if p.err != nil {
		return
	}
	from := p.pos
	p.pos = len(p.src) - len(strings.TrimLeftFunc(p.src[p.pos:], unicode.IsSpace))
	p.at, p.space, p.begun = p.pos, p.pos > from, false
	rest := p.src[p.pos:]
	if rest == "" {
		p.tok, p.text = tokEnd, ""
		return
	}
	switch c := rest[0]; {
	case strings.HasPrefix(rest, ".."):
		p.op("..")
	case c == '.':
		p.dot()
	case c == '"':
		p.string(tokString)
	case c >= '0' && c <= '9', c == '-' && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9':
		n := 1
		for n < len(rest) && (strings.IndexByte("0123456789.eE", rest[n]) >= 0 ||
			strings.IndexByte("+-", rest[n]) >= 0 && (rest[n-1] == 'e' || rest[n-1] == 'E')) {
			n++
		}
		if _, ok := parseNumber(rest[:n]); !ok {
			p.failf("%s isn't a number", rest[:n])
			return
		}
		p.tok, p.text = tokNumber, rest[:n]
		p.pos += n
	case isNameByte(c, true):
		p.tok, p.text = tokName, p.name()
		p.begun = p.pos == len(p.src)
	default:
		for _, op := range [...]string{"==", "!=", "<=", ">=", "//"} {
			if strings.HasPrefix(rest, op) {
				p.op(op)
				return
			}
		}
		_, n := utf8.DecodeRuneInString(rest)
		p.op(rest[:n])
	}
}

func (p *parser) op(s string) {
	p.tok, p.text = tokOp, s
	p.pos += len(s)
}

// dot reads a dot, and the name or string after it. A dot before a bracket, or
// one with nothing after it, is an operator of its own.
func (p *parser) dot() {
	p.pos++
	if p.pos < len(p.src) && p.src[p.pos] == '"' {
		p.string(tokField)
		return
	}
	name := p.name()
	p.begun = p.pos == len(p.src)
	if name == "" {
		p.tok, p.text = tokOp, "."
		return
	}
	p.tok, p.text = tokField, name
}

// string reads a string in quotes as a token of kind tok, which says what the string
// does.
func (p *parser) string(tok token) {
	end := p.pos + 1
	for end < len(p.src) && p.src[end] != '"' {
		if p.src[end] == '\\' {
			end++
		}
		end++
	}
	if end >= len(p.src) {
		p.failf("no closing quote")
		return
	}
	s, err := jsontext.AppendUnquote(nil, p.src[p.pos:end+1])
	if err != nil {
		p.failf("bad string")
		return
	}
	p.pos = end + 1
	p.tok, p.text = tok, string(s)
}

// accept reads past the operator op if it's next, and reports whether it was.
func (p *parser) accept(op string) bool {
	if p.tok != tokOp || p.text != op {
		return false
	}
	p.next()
	return true
}

// expect reads past the operator op, which must be next.
func (p *parser) expect(op string) {
	if !p.accept(op) {
		p.unexpected()
	}
}

// word reads past the name w if it's next, and reports whether it was.
func (p *parser) word(w string) bool {
	if p.tok != tokName || p.text != w {
		return false
	}
	p.next()
	return true
}

// pipe reads expressions with | between them, each of which is run on what the
// one before gives.
func (p *parser) pipe() expr {
	p.deep++
	if p.deep > 200 {
		p.failf("too many parentheses")
	}
	defer func() { p.deep-- }()
	e := p.comma()
	for p.accept("|") {
		e = pipe(e, p.comma())
	}
	return e
}

// comma reads expressions with a comma between them, which give what each does.
func (p *parser) comma() expr {
	e := p.or()
	for p.accept(",") {
		a, b := e, p.or()
		e = func(r *run, in value, out func(value)) {
			a(r, in, out)
			b(r, in, out)
		}
	}
	return e
}

func (p *parser) or() expr {
	e := p.and()
	for p.word("or") {
		a, b := e, p.and()
		e = func(r *run, in value, out func(value)) { out(boolean(a.any(r, in) || b.any(r, in))) }
	}
	return e
}

func (p *parser) and() expr {
	e := p.comparison()
	for p.word("and") {
		a, b := e, p.comparison()
		e = func(r *run, in value, out func(value)) { out(boolean(a.any(r, in) && b.any(r, in))) }
	}
	return e
}

var comparisons = map[string]func(a, b *Node) bool{
	"==": equal,
	"!=": func(a, b *Node) bool { return !equal(a, b) },
	"<":  ordered(func(c int) bool { return c < 0 }),
	"<=": ordered(func(c int) bool { return c <= 0 }),
	">":  ordered(func(c int) bool { return c > 0 }),
	">=": ordered(func(c int) bool { return c >= 0 }),
}

func (p *parser) comparison() expr {
	a := p.postfix()
	if p.tok != tokOp {
		return a
	}
	if p.text == "=" {
		p.failf("compare with ==")
		return a
	}
	test, ok := comparisons[p.text]
	if !ok {
		return a
	}
	p.next()
	return compare(a, p.postfix(), test)
}

// postfix reads a term, and the steps of a path after it.
func (p *parser) postfix() expr {
	e := p.term()
	for p.err == nil {
		switch {
		case p.tok == tokField:
			e = pipe(e, p.field())
		case p.tok == tokOp && p.text == "." && p.begun:
			// Nothing comes after the dot yet, so it gives what could.
			p.next()
			e = pipe(e, each)
		case p.tok == tokOp && p.text == ".":
			p.next()
			if p.tok != tokOp || p.text != "[" {
				p.unexpected()
			}
		case p.accept("["):
			e = pipe(e, p.brackets())
		case p.accept("?"):
			// Paths never fail here, so there's nothing to leave out.
		default:
			return e
		}
	}
	return e
}

// field reads a field, which is next.
func (p *parser) field() expr {
	name, last := p.text, p.begun
	p.next()
	if last {
		return begun(name)
	}
	return field(name, false)
}

// brackets reads the rest of a step in brackets: [], ["key"], [0] or [1:3].
func (p *parser) brackets() expr {
	if p.accept("]") {
		return each
	}
	if p.tok == tokString {
		name := p.text
		p.next()
		p.expect("]")
		return field(name, false)
	}
	from := p.whole()
	if p.accept(":") {
		to := p.whole()
		if from == nil && to == nil {
			p.unexpected()
		}
		p.expect("]")
		return slice(from, to)
	}
	if from == nil {
		p.unexpected()
		return identity
	}
	p.expect("]")
	return item(*from)
}

// whole reads a whole number if one is next, and otherwise returns nil.
func (p *parser) whole() *int {
	if p.tok != tokNumber {
		return nil
	}
	i, err := strconv.Atoi(p.text)
	if err != nil {
		p.failf("%s isn't an index", p.text)
		return nil
	}
	p.next()
	return &i
}

// term reads a path's start, a literal, a function, or an expression in
// parentheses.
func (p *parser) term() expr {
	switch text := p.text; p.tok {
	case tokField:
		return p.field()
	case tokString:
		p.next()
		return literal(Node{Kind: String, Value: text})
	case tokNumber:
		p.next()
		return literal(Node{Kind: Number, Value: text})
	case tokName:
		p.next()
		return p.function(text)
	case tokOp:
		switch {
		case p.accept("."):
			return identity
		case p.accept(".."):
			// "..name" is short for each name anywhere, where jq takes
			// "..|.name?" and gives null for each value without one.
			if p.tok != tokName || p.space {
				return recurse
			}
			name, last := p.text, p.begun
			p.next()
			if last {
				return pipe(recurse, begun(name))
			}
			return pipe(recurse, field(name, true))
		case p.accept("("):
			e := p.pipe()
			p.expect(")")
			return e
		}
	case tokEnd:
	}
	p.unexpected()
	return identity
}

// function reads the arguments of the function name, which are next.
func (p *parser) function(name string) expr {
	switch name {
	case "true", "false":
		return literal(Node{Kind: Bool, Value: name})
	case nullText:
		return literal(Node{Kind: Null, Value: name})
	case "not":
		return func(_ *run, in value, out func(value)) { out(boolean(!in.truth())) }
	case "length":
		return length
	case "type":
		return func(_ *run, in value, out func(value)) {
			out(value{of: &Node{Kind: String, Value: in.of.Kind.String()}})
		}
	case "select":
		p.expect("(")
		cond := p.pipe()
		p.expect(")")
		return choose(cond)
	case "test":
		return p.regexp()
	}
	if kinds, ok := kindsOf[name]; ok {
		return func(_ *run, in value, out func(value)) {
			if slices.Contains(kinds, in.of.Kind) {
				out(in)
			}
		}
	}
	test, ok := tests[name]
	if !ok {
		p.failf("no function %s", name)
		return identity
	}
	p.expect("(")
	arg := p.pipe()
	p.expect(")")
	return compare(identity, arg, test)
}

// regexp reads the arguments of the function test: a regular expression, and
// after a semicolon, its flags.
func (p *parser) regexp() expr {
	p.expect("(")
	src, flags := p.text, ""
	if p.tok != tokString {
		p.unexpected()
		return identity
	}
	p.next()
	if p.accept(";") {
		if flags = p.text; p.tok != tokString || strings.Trim(flags, "is") != "" {
			p.failf("flags can be \"i\" or \"s\"")
			return identity
		}
		p.next()
	}
	p.expect(")")
	if flags != "" {
		src = "(?" + flags + ")" + src
	}
	re, err := regexp.Compile(src)
	if err != nil {
		if se, ok := errors.AsType[*syntax.Error](err); ok {
			p.failf("%s", se.Code)
		}
		p.failf("bad regular expression")
		return identity
	}
	return func(_ *run, in value, out func(value)) {
		out(boolean(in.of.Kind == String && re.MatchString(in.of.Value)))
	}
}
