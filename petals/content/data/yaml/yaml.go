// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package yaml

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"

	"bloomfx.dev/petals/content/data"
	"go.yaml.in/yaml/v4"
)

// maxAliased is how many values the aliases of a file can add to it. A small file
// of aliases to lists of aliases can otherwise stand for billions of values.
const maxAliased = 1_000_000

// maxKey is how long a key that's an object or array can be as JSON, in bytes.
// One in the key of another is escaped again each time, which doubles its
// backslashes.
const maxKey = 64 << 10

// Parse reads the YAML documents in b, and returns a node for each.
func Parse(b []byte) ([]data.Node, error) {
	l, err := yaml.NewLoader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := reader{anchors: map[*yaml.Node]anchor{}}
	var docs []data.Node
	for {
		var n yaml.Node
		err = l.Load(&n)
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, err
		}
		doc, _ := r.read(&n)
		docs = append(docs, doc)
	}
}

// reader turns the parser's nodes into the explorer's.
type reader struct {
	// anchors holds what each node with an anchor was read as. A node that's
	// still being read isn't in it yet.
	anchors map[*yaml.Node]anchor
	aliased int // how many values the aliases have added
}

type anchor struct {
	node data.Node
	size int
}

// read returns n as the explorer has it, and how many values it is, with those
// inside it.
func (r *reader) read(n *yaml.Node) (out data.Node, size int) {
	size = 1
	switch n.Kind {
	case yaml.DocumentNode, yaml.StreamNode:
		if len(n.Content) == 0 {
			return data.Node{Kind: data.Null}, 1
		}
		return r.read(n.Content[0])
	case yaml.AliasNode:
		return r.alias(n)
	case yaml.MappingNode:
		out.Kind = data.Object
		out.Children = make([]data.Node, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := r.key(n.Content[i]) // first, because the value can be an alias of it
			c, s := r.read(n.Content[i+1])
			c.Key = k
			out.Children = append(out.Children, c)
			size += s
		}
	case yaml.SequenceNode:
		out.Kind = data.Array
		out.Children = make([]data.Node, 0, len(n.Content))
		for _, item := range n.Content {
			c, s := r.read(item)
			out.Children = append(out.Children, c)
			size += s
		}
	case yaml.ScalarNode:
		out.Kind, out.Value = kindOf(n), n.Value
	}
	if n.Anchor != "" {
		r.anchors[n] = anchor{node: out, size: size}
	}
	out.Note = note(n)
	return out, size
}

// alias returns the value that the alias n stands for. Its children are those of
// the anchor, not a copy.
func (r *reader) alias(n *yaml.Node) (out data.Node, size int) {
	text := "*" + n.Value
	a, ok := r.anchors[n.Alias]
	if !ok || r.aliased+a.size > maxAliased {
		return data.Node{Kind: data.Null, Value: text}, 1
	}
	r.aliased += a.size
	out = a.node
	out.Note = text
	return out, a.size
}

// key returns the key of a mapping as text. A key can be any value in YAML, and
// one that isn't plain is written as JSON.
func (r *reader) key(n *yaml.Node) string {
	k, _ := r.read(n)
	if k.Kind != data.Object && k.Kind != data.Array {
		return k.Value
	}
	b, err := json.Marshal(k)
	if err != nil || len(b) > maxKey {
		return "?" // for example, a key that is itself an object with a key twice
	}
	return string(b)
}

// kindOf returns the kind of a scalar.
func kindOf(n *yaml.Node) data.Kind {
	switch n.ShortTag() {
	case "!!null":
		return data.Null
	case "!!bool":
		return data.Bool
	case "!!int", "!!float":
		return data.Number
	}
	return data.String
}

// note returns the anchor and the tag of n, as they're written.
func note(n *yaml.Node) string {
	var parts []string
	if n.Anchor != "" {
		parts = append(parts, "&"+n.Anchor)
	}
	switch tag := n.ShortTag(); tag {
	case "", "!", "!!null", "!!bool", "!!int", "!!float", "!!str", "!!map", "!!seq", "!!merge", "!!timestamp":
	default:
		parts = append(parts, tag)
	}
	return strings.Join(parts, " ")
}
