// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/data"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without styles, and trims the spaces at the end of each line.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

const service = `{
	"name": "api",
	"replicas": 3,
	"ports": [{"name": "http", "port": 8080}, {"name": "metrics", "port": 9090}],
	"limits": {"cpu": "500m"}
}`

// The values at the top show, and what's inside them is folded. The last line
// has the path of the value under the cursor.
func Example() {
	docs, err := data.ParseJSON([]byte(service))
	if err != nil {
		fmt.Println(err)
		return
	}
	m := data.New(docs...)
	m.Reveal(0, ".ports[1].port")
	fmt.Println(show(m, 52, 13))
	// Output:
	//   ▾ {  4 keys
	//   │   "name": "api",
	//   │   "replicas": 3,
	//   │ ▾ "ports": [  2 items
	//   │ │ ▸ {"name": "http", …},  2 keys
	//   │ │ ▾ {  2 keys
	//   │ │ │   "name": "metrics",
	// ▎ │ │ │   "port": 9090
	//   │ │   }
	//   │   ],
	//   │ ▸ "limits": {…}  1 key
	//     }
	//   path .ports[1].port             y path · Y value
}

// The filter finds values by path and condition, in a part of jq's language, or
// by their text.
func ExampleModel_Filter() {
	docs, _ := data.ParseJSON([]byte(service)) //nolint:errcheck // it's valid
	m := data.New(docs...).HidePath(true)
	for _, q := range []string{".ports[] | select(.port > 9000)", "http"} {
		fmt.Println(show(m.Filter(q), 52, 5))
	}
	// Output:
	// / .ports[] | select(.port > 9000)            1 match
	//   ▾ {  4 keys
	//   │ ▾ "ports": [  2 items
	// ▎ │ │ ▸ {"name": "metrics", …}  2 keys
	//
	// / http                                       1 match
	//   ▾ {  4 keys
	//   │ ▾ "ports": [  2 items
	//   │ │ ▾ {  2 keys
	// ▎ │ │ │   "name": "http",
}

// JSON can be written as YAML, where the indent shows what's inside what.
func ExampleModel_Syntax() {
	docs, _ := data.ParseJSON([]byte(service)) //nolint:errcheck // it's valid
	m := data.New(docs...).Syntax(data.YAML).HidePath(true).ExpandTo(2)
	fmt.Println(show(m, 40, 7))
	// Output:
	// ▎   name: api
	//     replicas: 3
	//   ▾ ports:  2 items
	//   │ ▸ - name: http …  2 keys
	//   │ ▸ - name: metrics …  2 keys
	//   ▾ limits:  1 key
	//   │   cpu: 500m
}

// Any other format can be shown too, from nodes that the program makes.
func ExampleNode() {
	m := data.New(data.Node{Kind: data.Object, Children: []data.Node{
		{Key: "title", Kind: data.String, Value: "bloom"},
		{Key: "created", Kind: data.Number, Value: "1767139200", Note: "2025-12-31"},
	}}).HidePath(true)
	fmt.Println(show(m, 40, 4))
	// Output:
	// ▎ ▾ {  2 keys
	//   │   "title": "bloom",
	//   │   "created": 1767139200 2025-12-31
	//     }
}

// OnCopy replaces how text is copied. By default, the terminal is asked to.
func ExampleModel_OnCopy() {
	docs, _ := data.ParseJSON([]byte(service)) //nolint:errcheck // it's valid
	m := data.New(docs...).OnCopy(func(text string) tea.Cmd {
		fmt.Println(text)
		return nil
	})
	m.Reveal(0, ".limits")
	m.CopyPath()
	m.CopyValue()
	// Output:
	// .limits
	// {
	//   "cpu": "500m"
	// }
}
