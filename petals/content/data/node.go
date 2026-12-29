// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"encoding/json/jsontext"
	"math"
	"strconv"
	"strings"
)

// Kind is the type of a [Node].
type Kind uint8

// The kinds are in the order that jq sorts them in.
const (
	// Null is no value.
	Null Kind = iota
	// Bool is true or false.
	Bool
	// Number is a number, whole or not.
	Number
	// String is text.
	String
	// Array is a list of values.
	Array
	// Object is a set of values that each have a key.
	Object
)

const nullText = "null"

var kindNames = [...]string{nullText, "boolean", "number", "string", "array", "object"}

// String returns the kind's name in JSON, such as "boolean".
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Node is a value of a document, with the values inside it. [ParseJSON] makes
// them from JSON. To show another format, make them from what its parser
// returns.
type Node struct {
	// Kind is the type of the value.
	Kind Kind
	// Key is the value's key in the object it's in. It's empty for the items of
	// an array and for a whole document.
	Key string
	// Value is the text of a String, or a Number, Bool or Null as it's written
	// in the document, for example "1.50" or "0x1F". An empty Null is "null".
	Value string
	// Note goes after the value, in a muted style. Use it for what the format
	// has and JSON doesn't, such as the anchor or tag of a YAML value.
	Note string
	// Children are the values in an Array or an Object, in the order of the
	// document.
	Children []Node
}

// MarshalJSONTo writes the node as JSON, so that
// [encoding/json/v2.Marshal] can. A number that JSON has no syntax for is written as a
// plain number, such as 31 for 0x1F, or if there's none, as a string.
func (n *Node) MarshalJSONTo(e *jsontext.Encoder) error { return n.write(e) }

func (n *Node) write(e *jsontext.Encoder) error {
	open, end := jsontext.BeginArray, jsontext.EndArray
	switch n.Kind {
	case Null:
		return e.WriteToken(jsontext.Null)
	case Bool:
		return e.WriteToken(jsontext.Bool(n.truth()))
	case Number:
		if s, ok := jsonNumber(n.Value); ok {
			return e.WriteValue(jsontext.Value(s))
		}
		return e.WriteToken(jsontext.String(n.Value))
	case String:
		return e.WriteToken(jsontext.String(n.Value))
	case Object:
		open, end = jsontext.BeginObject, jsontext.EndObject
	case Array:
	}
	if err := e.WriteToken(open); err != nil {
		return err
	}
	for i := range n.Children {
		c := &n.Children[i]
		if n.Kind == Object {
			if err := e.WriteToken(jsontext.String(c.Key)); err != nil {
				return err
			}
		}
		if err := c.write(e); err != nil {
			return err
		}
	}
	return e.WriteToken(end)
}

// text returns what copying the node copies: the text of a string, a number as
// it's written, or an array or object as indented JSON.
func (n *Node) text() string {
	switch n.Kind {
	case Null:
		return nullText
	case Bool, Number, String:
		return n.Value
	case Array, Object:
	}
	var b strings.Builder
	e := jsontext.NewEncoder(&b, jsontext.WithIndent("  "), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	if err := n.write(e); err != nil {
		return "" // a strings.Builder doesn't fail, and the options allow any text
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// truth reports whether a Bool is true.
func (n *Node) truth() bool { return strings.EqualFold(n.Value, "true") }

// number is a number of a document. It's whole if it fits an int64, which a
// float64 can't always hold exactly.
type number struct {
	f     float64
	i     int64
	whole bool
}

// parseNumber reads a number written in JSON or YAML, including hexadecimal,
// octal and binary ones, and infinities.
func parseNumber(s string) (number, bool) {
	s = strings.ReplaceAll(s, "_", "")
	bare := strings.TrimLeft(s, "+-")
	base := 10
	if strings.HasPrefix(bare, "0") {
		base = 0 // the prefix says, and in YAML, 0755 is octal too
	}
	if i, err := strconv.ParseInt(s, base, 64); err == nil {
		return number{f: float64(i), i: i, whole: true}, true
	}
	switch strings.ToLower(bare) {
	case ".inf", ".nan":
		s = strings.Replace(s, ".", "", 1)
	}
	f, err := strconv.ParseFloat(s, 64)
	return number{f: f}, err == nil || math.IsInf(f, 0)
}

// compare returns which of two numbers is larger, as [cmp.Compare] does.
func (a number) compare(b number) int {
	switch {
	case a.whole && b.whole && a.i != b.i:
		if a.i < b.i {
			return -1
		}
		return 1
	case a.f < b.f:
		return -1
	case a.f > b.f:
		return 1
	}
	return 0
}

// jsonNumber returns s as JSON writes the number, and whether it can.
func jsonNumber(s string) (string, bool) {
	if v := jsontext.Value(s); v.Kind() == '0' && v.IsValid() {
		return s, true
	}
	n, ok := parseNumber(s)
	switch {
	case !ok || math.IsInf(n.f, 0) || math.IsNaN(n.f):
		return "", false
	case n.whole:
		return strconv.FormatInt(n.i, 10), true
	}
	return strconv.FormatFloat(n.f, 'g', -1, 64), true
}
