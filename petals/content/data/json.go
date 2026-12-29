// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
)

// ParseJSON reads the JSON values in b, and returns a node for each. Usually
// that is one, but b can also be JSON Lines, or any number of values after each
// other.
//
// The keys keep their order, and numbers the way they're written. An object can
// have the same key twice. An error says on which line and column b stops being
// JSON.
func ParseJSON(b []byte) ([]Node, error) {
	b = bytes.TrimPrefix(b, []byte("\ufeff"))
	d := jsontext.NewDecoder(bytes.NewReader(b), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	var docs []Node
	for {
		n, err := readJSON(d)
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, jsonError(b, err)
		}
		docs = append(docs, n)
	}
}

// readJSON reads the next value from d.
func readJSON(d *jsontext.Decoder) (Node, error) {
	t, err := d.ReadToken()
	if err != nil {
		return Node{}, err
	}
	switch t.Kind() {
	case jsontext.KindString:
		return Node{Kind: String, Value: t.String()}, nil
	case jsontext.KindNumber:
		return Node{Kind: Number, Value: t.String()}, nil
	case jsontext.KindTrue, jsontext.KindFalse:
		return Node{Kind: Bool, Value: t.String()}, nil
	case jsontext.KindBeginObject:
		return readInside(d, Object, jsontext.KindEndObject)
	case jsontext.KindBeginArray:
		return readInside(d, Array, jsontext.KindEndArray)
	case jsontext.KindNull, jsontext.KindInvalid, jsontext.KindEndObject, jsontext.KindEndArray:
		// The decoder never gives any but the first of these here.
	}
	return Node{Kind: Null, Value: nullText}, nil
}

// readInside reads the rest of an array or object, up to the token that ends it.
func readInside(d *jsontext.Decoder, kind Kind, end jsontext.Kind) (Node, error) {
	n := Node{Kind: kind}
	for d.PeekKind() != end {
		var k string
		if kind == Object {
			t, err := d.ReadToken()
			if err != nil {
				return n, err
			}
			k = t.String()
		}
		c, err := readJSON(d)
		if err != nil {
			return n, err
		}
		c.Key = k
		n.Children = append(n.Children, c)
	}
	_, err := d.ReadToken()
	return n, err
}

// jsonError returns err with the line and column in b that it's about.
func jsonError(b []byte, err error) error {
	at := int64(len(b))
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		at, err = min(se.ByteOffset, at), se.Err
	}
	before := b[:at]
	line := bytes.Count(before, []byte("\n")) + 1
	col := len(bytes.Runes(before[bytes.LastIndexByte(before, '\n')+1:])) + 1
	return fmt.Errorf("line %d, column %d: %w", line, col, err)
}
