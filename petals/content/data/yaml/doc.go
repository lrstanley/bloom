// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package yaml reads YAML for the structured data explorer of
// [bloomfx.dev/petals/content/data].
//
//	docs, err := yaml.Parse(b)
//	if err != nil {
//		return err
//	}
//	explorer := data.New(docs...).Syntax(data.YAML)
//
// It's a module of its own, so that only programs that read YAML depend on a
// YAML parser, which is go.yaml.in/yaml/v4.
//
// # What the nodes have
//
// The keys keep their order, and numbers the way they're written, such as 0x1F.
// Each document of a file becomes a node. Comments are left out.
//
// Anchors, and tags that aren't YAML's own, go in the node's Note, for example
// "&defaults" or "!Ref". An alias has the value of its anchor, with the alias in
// its Note. A merge key, "<<", stays a key like any other, so that the explorer
// shows what the file says.
//
// An alias to something that it's inside of, or that would make the documents
// very large, isn't followed. It's a null with the alias as its text.
package yaml
