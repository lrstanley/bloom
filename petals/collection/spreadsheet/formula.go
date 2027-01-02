// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"math"
	"strconv"
	"strings"
)

// maxFormula is how long a formula can be. It also limits how deep one can nest.
const maxFormula = 8192

// maxText is how long a text can be that a formula comes to.
const maxText = 32767

// tokenKind is what a token of a formula is.
type tokenKind uint8

const (
	tokEnd tokenKind = iota
	tokNumber
	tokText
	tokRef
	tokName
	tokOp // including % and the : of a range
	tokOpen
	tokClose
	tokComma
	tokBad
)

// token is a part of a formula, from byte from up to to of its text.
type token struct {
	kind     tokenKind
	from, to int
	text     string // the operator, the name in capitals, or the text without its quotes
	num      float64
	ref      formulaRef
}

// lexer splits a formula into tokens. The = before the formula is left out.
type lexer struct {
	s  string
	at int
}

func (l *lexer) next() token {
	s := l.s
	for l.at < len(s) && (s[l.at] == ' ' || s[l.at] == '\t' || s[l.at] == '\n') {
		l.at++
	}
	t := token{from: l.at, to: l.at}
	if l.at >= len(s) {
		return t
	}
	rest := s[l.at:]
	n := 1
	switch c := rest[0]; {
	case isDigit(c) || c == '.' && len(rest) > 1 && isDigit(rest[1]):
		t.kind, n = tokNumber, scanNumber(rest)
		t.num, _ = strconv.ParseFloat(rest[:n], 64) // one that's too large is infinite, which fails later
	case c == '"':
		t.kind, t.text, n = scanText(rest)
	case isLetter(c) || c == '$' || c == '_':
		r, size, ok := scanRef(rest)
		if ok && !strings.HasPrefix(strings.TrimLeft(rest[size:], " "), "(") { // as in LOG10(
			t.kind, t.ref, n = tokRef, r, size
			break
		}
		for n < len(rest) && (isLetter(rest[n]) || isDigit(rest[n]) || rest[n] == '_' || rest[n] == '.') {
			n++
		}
		t.kind, t.text = tokName, strings.ToUpper(rest[:n])
	case c == '(':
		t.kind = tokOpen
	case c == ')':
		t.kind = tokClose
	case c == ',' || c == ';':
		t.kind = tokComma
	case strings.HasPrefix(rest, errRef.Code):
		t.kind, t.ref, n = tokRef, formulaRef{Ref: Ref{-1, -1}}, len(errRef.Code)
	case strings.HasPrefix(rest, "<=") || strings.HasPrefix(rest, ">=") || strings.HasPrefix(rest, "<>"):
		t.kind, t.text, n = tokOp, rest[:2], 2
	case strings.IndexByte("+-*/^%&=<>:", c) >= 0:
		t.kind, t.text = tokOp, rest[:1]
	default:
		t.kind, n = tokBad, len(rest)
	}
	l.at += n
	t.to = l.at
	return t
}

// scanNumber returns how long the number is that s starts with.
func scanNumber(s string) int {
	n := 0
	digits := func() {
		for n < len(s) && isDigit(s[n]) {
			n++
		}
	}
	digits()
	if n < len(s) && s[n] == '.' {
		n++
		digits()
	}
	if exp := n; exp < len(s) && s[exp]|0x20 == 'e' {
		exp++
		if exp < len(s) && (s[exp] == '+' || s[exp] == '-') {
			exp++
		}
		if exp < len(s) && isDigit(s[exp]) {
			n = exp
			digits()
		}
	}
	return n
}

// scanText reads the text in quotes that s starts with. Two quotes in it are one.
func scanText(s string) (kind tokenKind, text string, n int) {
	for i := 1; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '"' {
			i++
			continue
		}
		return tokText, strings.ReplaceAll(s[1:i], `""`, `"`), i + 1
	}
	return tokBad, "", len(s)
}

// tokens returns the tokens of a formula with its =, whose places count that too. It returns
// none for what isn't a formula.
func tokens(text string) []token {
	if text == "" || text[0] != '=' || len(text) > maxFormula {
		return nil
	}
	var out []token
	for l := (lexer{s: text, at: 1}); ; {
		t := l.next()
		if t.kind == tokEnd {
			return out
		}
		out = append(out, t)
	}
}

// used is a cell or a range that a formula refers to, and where that's written in it.
type used struct {
	Range

	from, to int
}

// uses returns what a formula refers to, in order.
func uses(text string) []used {
	var out []used
	for _, w := range refs(text) {
		out = append(out, used{span(w.first.Ref, w.last.Ref), w.from, w.to})
	}
	return out
}

// written is a cell or a range as it's written in a formula. For a cell, first and last are the same.
type written struct {
	first, last formulaRef
	ranged      bool
	from, to    int
}

// refs returns the cells and ranges that are written in a formula, but for those that no sheet has.
func refs(text string) []written {
	var out []written
	ts := tokens(text)
	for i := 0; i < len(ts); i++ {
		t := &ts[i]
		if t.kind != tokRef || !t.ref.valid() {
			continue
		}
		w := written{first: t.ref, last: t.ref, from: t.from, to: t.to}
		if i+2 < len(ts) && ts[i+1].text == ":" && ts[i+2].kind == tokRef && ts[i+2].ref.valid() {
			i += 2
			w.last, w.ranged, w.to = ts[i].ref, true, ts[i].to
		}
		out = append(out, w)
	}
	return out
}

// rewrite returns the text of a cell in which a formula refers to other cells. fn returns the ends of
// what it refers to then, and false if that's gone.
func rewrite(text string, fn func(first, last formulaRef) (formulaRef, formulaRef, bool)) string {
	var b strings.Builder
	done := 0
	for _, w := range refs(text) {
		first, last, ok := fn(w.first, w.last)
		if ok && first == w.first && last == w.last {
			continue // as it was typed
		}
		b.WriteString(text[done:w.from])
		switch {
		case !ok:
			b.WriteString(errRef.Code)
		case w.ranged:
			b.WriteString(first.String() + ":" + last.String())
		default:
			b.WriteString(first.String())
		}
		done = w.to
	}
	return b.String() + text[done:]
}

// moved returns the text of a cell for a copy of it that's some columns and rows away. Cells in
// a formula move along, but for what has a $ before it.
func moved(text string, cols, rows int) string {
	return rewrite(text, func(first, last formulaRef) (formulaRef, formulaRef, bool) {
		first, last = first.moved(cols, rows), last.moved(cols, rows)
		return first, last, first.valid() && last.valid()
	})
}

// closed returns a formula with the brackets that it lacks at its end.
func closed(text string) string {
	open := 0
	for _, t := range tokens(text) {
		switch t.kind {
		case tokOpen:
			open++
		case tokClose:
			open--
		case tokBad:
			return text
		case tokEnd, tokNumber, tokText, tokRef, tokName, tokOp, tokComma:
		}
	}
	return text + strings.Repeat(")", max(open, 0))
}

// formula is one that was read.
type formula struct {
	root node
	deps []Range // what it refers to
}

// refersTo reports whether a cell is among those that a formula refers to.
func (f *formula) refersTo(at Ref) bool {
	for _, r := range f.deps {
		if r.Has(at) {
			return true
		}
	}
	return false
}

// node is a part of a formula. All cells that it refers to have their values when it's
// evaluated.
type node interface{ eval(s *Sheet) Value }

type (
	literal struct{ v Value }
	cellOf  struct{ at Ref }
	rangeOf struct{ r Range }
	negated struct{ of node }
	percent struct{ of node }
	binary  struct {
		op   string
		a, b node
	}
	call struct {
		name string
		args []node
	}
)

func (n literal) eval(*Sheet) Value { return n.v }

func (n cellOf) eval(s *Sheet) Value {
	if c := s.cell(n.at); c != nil {
		return c.val
	}
	return Value{}
}

func (rangeOf) eval(*Sheet) Value { return failed(errRange) }

func (n negated) eval(s *Sheet) Value {
	v, err := n.of.eval(s).Float()
	if err != nil {
		return failed(err)
	}
	return NumberOf(-v)
}

func (n percent) eval(s *Sheet) Value {
	v, err := n.of.eval(s).Float()
	if err != nil {
		return failed(err)
	}
	return NumberOf(v / 100)
}

func (n binary) eval(s *Sheet) Value {
	a, b := n.a.eval(s), n.b.eval(s)
	for _, v := range [...]Value{a, b} {
		if v.Kind == Failed {
			return v
		}
	}
	switch n.op {
	case "&":
		// A few cells that each join the one before with itself would fill the memory otherwise.
		x, y := a.String(), b.String()
		if len(x)+len(y) > maxText {
			return failed(errLong)
		}
		return TextOf(x + y)
	case "=", "<>", "<", ">", "<=", ">=":
		return compare(n.op, a, b)
	}
	x, err := a.Float()
	if err != nil {
		return failed(err)
	}
	y, err := b.Float()
	if err != nil {
		return failed(err)
	}
	switch n.op {
	case "+":
		x += y
	case "-":
		x -= y
	case "*":
		x *= y
	case "/":
		if y == 0 {
			return failed(errDiv)
		}
		x /= y
	case "^":
		x = math.Pow(x, y)
	}
	return NumberOf(x)
}

// compare compares two values. Text comes after all numbers, and the case of its letters
// doesn't matter.
func compare(op string, a, b Value) Value {
	for _, p := range [...][2]*Value{{&a, &b}, {&b, &a}} {
		if p[0].Kind == Empty { // it's as what it's compared to
			p[0].Kind = p[1].Kind
		}
	}
	c := 0
	switch {
	case a.Kind != b.Kind:
		c = int(a.Kind) - int(b.Kind)
	case a.Kind == Text:
		c = strings.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text))
	case a.Number < b.Number:
		c = -1
	case a.Number > b.Number:
		c = 1
	}
	switch op {
	case "=":
		return BoolOf(c == 0)
	case "<>":
		return BoolOf(c != 0)
	case "<":
		return BoolOf(c < 0)
	case ">":
		return BoolOf(c > 0)
	case "<=":
		return BoolOf(c <= 0)
	}
	return BoolOf(c >= 0)
}

func (n call) eval(s *Sheet) Value {
	if n.name == "IF" { // it only looks at the one it returns
		return n.choose(s)
	}
	fn := s.funcs[n.name]
	if fn == nil {
		fn = builtins[n.name]
	}
	if fn == nil {
		return Fail("#NAME?", "there's no function "+n.name)
	}
	args := make([]Arg, len(n.args))
	for i, a := range n.args {
		if r, ok := a.(rangeOf); ok {
			args[i] = Arg{sheet: s, cells: r.r}
		} else {
			args[i] = Arg{one: a.eval(s)}
		}
		for v := range args[i].All() {
			if v.Kind == Failed {
				return v
			}
		}
	}
	return fn(args)
}

func (n call) choose(s *Sheet) Value {
	if len(n.args) < 2 || len(n.args) > 3 {
		return failed(errArgs)
	}
	yes, err := n.args[0].eval(s).truth()
	switch {
	case err != nil:
		return failed(err)
	case yes:
		return n.args[1].eval(s)
	case len(n.args) == 3:
		return n.args[2].eval(s)
	}
	return BoolOf(false)
}

// parser reads a formula, by how tightly its operators bind.
type parser struct {
	lexer

	tok  token
	deps []Range
	err  *Error
}

// parse reads a formula with its =. If it can't be read, its value is an error.
func parse(text string) *formula {
	if len(text) > maxFormula {
		return &formula{root: literal{Fail("#ERROR!", "the formula is too long")}}
	}
	p := parser{s: text, at: 1}
	p.advance()
	root := p.expr(0)
	if p.tok.kind != tokEnd {
		p.fail()
	}
	if p.err != nil {
		return &formula{root: literal{failed(p.err)}}
	}
	return &formula{root: root, deps: p.deps}
}

func (p *parser) advance() { p.tok = p.next() }

// fail says what can't be read, unless something before it couldn't be either.
func (p *parser) fail() node {
	if p.err == nil {
		at := p.s[p.tok.from:p.tok.to]
		reason := "the formula isn't complete"
		if at != "" {
			reason = "the formula can't be read at " + at
		}
		p.err = &Error{"#ERROR!", reason}
	}
	p.tok = token{}
	p.at = len(p.s)
	return literal{}
}

// binds returns how tightly an operator between two values binds, or 0 if it's none.
func binds(t token) int {
	if t.kind != tokOp {
		return 0
	}
	switch t.text {
	case "=", "<>", "<", ">", "<=", ">=":
		return 1
	case "&":
		return 2
	case "+", "-":
		return 3
	case "*", "/":
		return 4
	case "^":
		return 5
	}
	return 0
}

// expr reads values with operators between them that bind tighter than least.
func (p *parser) expr(least int) node {
	a := p.unary()
	for {
		op := p.tok
		b := binds(op)
		if b <= least {
			return a
		}
		p.advance()
		a = binary{op.text, a, p.expr(b)}
	}
}

// unary reads a value with the signs before and after it. As in other spreadsheets, -2^2 is 4.
func (p *parser) unary() node {
	if p.tok.kind == tokOp && (p.tok.text == "-" || p.tok.text == "+") {
		minus := p.tok.text == "-"
		p.advance()
		of := p.unary()
		if minus {
			return negated{of}
		}
		return of
	}
	n := p.value()
	for p.tok.kind == tokOp && p.tok.text == "%" {
		p.advance()
		n = percent{n}
	}
	return n
}

func (p *parser) value() node {
	t := p.tok
	switch t.kind {
	case tokNumber:
		p.advance()
		return literal{NumberOf(t.num)}
	case tokText:
		p.advance()
		return literal{TextOf(t.text)}
	case tokOpen:
		p.advance()
		n := p.expr(0)
		p.close()
		return n
	case tokRef:
		p.advance()
		return p.ref(t.ref)
	case tokName:
		p.advance()
		if p.tok.kind == tokOpen {
			p.advance()
			return p.call(t.text)
		}
		if t.text == yes || t.text == no {
			return literal{BoolOf(t.text == yes)}
		}
		return literal{Fail("#NAME?", "there's nothing named "+t.text)}
	case tokEnd, tokOp, tokClose, tokComma, tokBad:
	}
	return p.fail()
}

// close reads a closing bracket. At the end of the formula, it can be left out.
func (p *parser) close() {
	if p.tok.kind == tokClose {
		p.advance()
	} else if p.tok.kind != tokEnd {
		p.fail()
	}
}

// ref reads the rest of a range that starts with a cell, if it's one.
func (p *parser) ref(from formulaRef) node {
	to, ranged := from, false
	if p.tok.kind == tokOp && p.tok.text == ":" {
		p.advance()
		if p.tok.kind != tokRef {
			return p.fail()
		}
		to, ranged = p.tok.ref, true
		p.advance()
	}
	if !from.valid() || !to.valid() {
		return literal{failed(errRef)}
	}
	r := span(from.Ref, to.Ref)
	p.deps = append(p.deps, r)
	if ranged {
		return rangeOf{r}
	}
	return cellOf{from.Ref}
}

// call reads the arguments of a function, and the bracket after them.
func (p *parser) call(name string) node {
	c := call{name: name}
	for p.tok.kind != tokClose && p.tok.kind != tokEnd {
		c.args = append(c.args, p.expr(0))
		if p.tok.kind != tokComma {
			break
		}
		p.advance()
		if p.tok.kind == tokClose || p.tok.kind == tokEnd {
			return p.fail()
		}
	}
	p.close()
	return c
}
