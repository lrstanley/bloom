// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// shop is a document with a value of each kind, and keys that aren't names.
const shop = `{
	"name": "shop",
	"open": true,
	"owner": null,
	"items": [
		{"sku": "a-1", "price": 5, "tags": ["new", "red"], "stock": {"eu": 3}},
		{"sku": "b-2", "price": 12.50, "tags": [], "stock": {"eu": 0, "us": 7}},
		{"sku": "B-3", "price": 1e2, "tags": ["red"]}
	],
	"the key": {"0": "zero", "a.b": {"c": 1}},
	"itemCount": 3
}`

func parseDocs(t testing.TB, src string) []Node {
	t.Helper()
	ns, err := ParseJSON([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return ns
}

// paths returns the paths that query finds in docs, or the error.
func paths(m *Model, query string) string {
	ns, _, err := m.search(query)
	if err != nil {
		return "error: " + err.Error()
	}
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		out = append(out, n.String())
	}
	return strings.Join(out, " ")
}

func TestExpressions(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, shop)...)
	for _, tt := range []struct{ query, want string }{
		// Paths.
		{`.`, `.`},
		{`.name`, `.name`},
		{`.items[1].stock.us`, `.items[1].stock.us`},
		{`.items.[1]`, `.items[1]`},
		{`.items[-1].sku`, `.items[2].sku`},
		{`.items[9]`, ``},
		{`.items[1:]`, `.items[1] .items[2]`},
		{`.items[:-2]`, `.items[0]`},
		{`.items[0:9].sku`, `.items[0].sku .items[1].sku .items[2].sku`},
		{`.items[].price`, `.items[0].price .items[1].price .items[2].price`},
		{`.items[]?.stock?.us`, `.items[1].stock.us`},
		{`.["the key"]["a.b"].c`, `.["the key"]["a.b"].c`},
		{`."the key"."0"`, `.["the key"]["0"]`},
		{`."\u006eame"`, `.name`},
		{`.nope`, ``},
		{`.nope.deeper[0]`, ``},
		{`.name.deeper`, ``},
		{`.name, .open`, `.name .open`},
		{`.items | .[0] | .sku`, `.items[0].sku`},
		{`(.items[0], .items[1]) | .sku`, `.items[0].sku .items[1].sku`},
		{`..sku`, `.items[0].sku .items[1].sku .items[2].sku`},
		{`.. | .eu`, `.items[0].stock.eu .items[1].stock.eu`},

		// While it's being typed.
		{`.items[0].`, `.items[0].sku .items[0].price .items[0].tags .items[0].stock`},
		{`.items[].st`, `.items[0].stock .items[1].stock`},
		{`.item`, `.items .itemCount`},
		{`.ITEMC`, `.itemCount`},
		{`.items`, `.items`}, // itemCount starts with "item", but items is there
		{`.items[0].s | .eu`, ``},
		{`..pri`, `.items[0].price .items[1].price .items[2].price`},

		// Conditions.
		{`.items[] | select(.price > 5)`, `.items[1] .items[2]`},
		{`.items[]|select(.price>=5 and .price<100)`, `.items[0] .items[1]`},
		{`.items[] | select(.price == 100).sku`, `.items[2].sku`},
		{`.items[] | select(.price == 12.5)`, `.items[1]`},
		{`.items[] | select(.sku != "a-1") | .sku`, `.items[1].sku .items[2].sku`},
		{`.items[] | select(.sku < "a")`, `.items[2]`},
		{`.items[] | select(.stock)`, `.items[0] .items[1]`},
		{`.items[] | select(.stock | not)`, `.items[2]`},
		{`.items[] | select(.stock == null)`, `.items[2]`},
		{`.items[] | select(.stock.us > 1 or .sku == "a-1")`, `.items[0] .items[1]`},
		{`.items[] | select(.tags[] == "red")`, `.items[0] .items[2]`},
		{`.items[] | select(.tags | length > 1)`, `.items[0]`},
		{`.items[] | select((.tags | length) == 0)`, `.items[1]`},
		{`.items[] | select(.tags[] | contains("re"))`, `.items[0] .items[2]`},
		{`.items[] | select(.stock | has("us"))`, `.items[1]`},
		{`.items[] | select(.tags | has(1))`, `.items[0]`},
		{`.items[] | select(.sku | startswith("b"))`, `.items[1]`},
		{`.items[] | select(.sku | endswith("3"))`, `.items[2]`},
		{`.items[] | select(.sku | test("^b-\\d$"; "i"))`, `.items[1] .items[2]`},
		{`.[] | select(type == "boolean")`, `.open`},
		{`.[] | numbers`, `.itemCount`},
		{`.. | nulls`, `.owner`},
		// Values of other kinds have no order, where jq has one.
		{`.[] | select(. > 1)`, `.itemCount`},
		{`select(.price > 50)`, `.items[2]`},
		{`select(.eu) | .us`, `.items[1].stock.us`},

		// What's wrong with it.
		{`.items[`, `error: not finished`},
		{`.items[] |`, `error: not finished`},
		{`.items[] | select(.price`, `error: not finished`},
		{`.items[] | select(.price >`, `error: not finished`},
		{`.items]`, `error: unexpected ]`},
		{`.items[] | select(.price = 5)`, `error: compare with ==`},
		{`.items | map(.sku)`, `error: no function map`},
		{`.items | length`, `error: not a path, try select(…)`},
		{`.itemCount > 1`, `error: not a path, try select(…)`},
		{`."name`, `error: no closing quote`},
		{`.items[1.5]`, `error: 1.5 isn't an index`},
		{`.a | test("(")`, `error: missing closing )`},
		{`.a | test("a"; "x")`, `error: flags can be "i" or "s"`},
		{`.a + .b`, `error: unexpected +`},
		{`.a // .b`, `error: unexpected //`},
		{`.a . .b`, `error: unexpected .b`},
		{strings.Repeat(".|(", 300), `error: too many parentheses`},
	} {
		if got := paths(m, tt.query); got != tt.want {
			t.Errorf("%s\n got %s\nwant %s", tt.query, got, tt.want)
		}
	}
}

// Every path is an expression that finds its own node.
func TestPathsFindThemselves(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, shop+` [[1, [2]], {"": 1, "é": 2, "a\"b\\": 3, "_x9": 4, "9x": 5, "a\u0000b": 6}] 7`)...)
	m.ExpandTo(-1)
	n := 0
	var try func(at *node)
	try = func(at *node) {
		n++
		defer func() {
			for _, k := range at.children() {
				try(k)
			}
		}()
		if !m.Reveal(at.root().index, at.String()) {
			t.Errorf("%s isn't found", at)
			return
		}
		if e, _ := m.Cursor(); e.Path != at.String() || e.Doc != at.root().index {
			t.Errorf("%s in %d finds %s in %d", at, at.root().index, e.Path, e.Doc)
		}
	}
	for _, d := range m.docs {
		try(d)
	}
	if n != 43 {
		t.Errorf("went through %d nodes", n)
	}
}

func TestTooMuch(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, strings.Repeat("[", 200)+strings.Repeat("]", 200))...)
	if got, want := paths(m, "..|..|..|.."), "error: goes through too many values"; got != want {
		t.Errorf("got %.100s, want %s", got, want)
	}
}

func TestText(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, shop)...)
	for _, tt := range []struct{ query, want string }{
		{`red`, `.items[0].tags[1] .items[2].tags[0]`},
		{`b-`, `.items[1].sku .items[2].sku`},
		{`B-`, `.items[2].sku`}, // capitals make it match case
		{`sku a`, `.items[0].sku`},
		{`sku: b`, `.items[1].sku .items[2].sku`},
		{`price:`, `.items[0].price .items[1].price .items[2].price`},
		{`12.5`, `.items[1].price`},
		{`null`, `.owner`},
		{`"the key"`, `.["the key"]`},
		{`"key the"`, ``},
		{`"a.b`, `.["the key"]["a.b"]`},
		{`selected`, ``},
	} {
		if got := paths(m, tt.query); got != tt.want {
			t.Errorf("%s\n got %s\nwant %s", tt.query, got, tt.want)
		}
	}
}

func TestDuplicateKeys(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, `{"a": 1, "b": 0, "a": 2, "a": 3}`)...)
	var ids []string
	for _, n := range m.docs[0].children() {
		ids = append(ids, n.id())
	}
	if want := []string{".a", ".b", ".a\x001", ".a\x002"}; !slices.Equal(ids, want) {
		t.Errorf("got %q, want %q", ids, want)
	}
	// The last one is the one that counts.
	m.Reveal(0, ".a")
	if m.cursor().of.Value != "3" {
		t.Errorf("the cursor is on %s", m.cursor().of.Value)
	}
}

func FuzzFilter(f *testing.F) {
	for _, q := range []string{`.items[] | select(.price > 5)`, `..sku`, `."a b"[1:-2]?`, `"x`, `select(test("a";"i"))`, `.a.`, `.[0`, `é.`} {
		f.Add(q)
	}
	docs := parseDocs(f, shop)
	f.Fuzz(func(t *testing.T, q string) {
		m := New(docs...).Filter(q)
		if n := m.Matches(); m.FilterErr() == nil && m.Query() != "" && n > 0 && m.Collection().Len() == 0 {
			t.Errorf("%q finds %d but shows nothing", q, n)
		}
		render(m)
	})
}

// TestFilterMarks checks which parts of a query are drawn as the values are. Each
// mark is written with the letter of its token.
func TestFilterMarks(t *testing.T) {
	t.Parallel()

	letter := func(s string) lipgloss.Style { return lipgloss.NewStyle().SetString(s) }
	tokens := Tokens{
		Key: letter("k"), String: letter("s"), Number: letter("n"), Bool: letter("b"), Null: letter("0"), Punct: letter("p"),
	}
	for q, want := range map[string]string{
		"":                                    "",
		"name: web 8080":                      "",
		`.spec.items[-1] | select(.on==true)`: `kkkkkkkkkkkpnnp p       pkkkppbbbbp`,
		`  .a["b c"], null`:                   `  kkpsssssp` + "p 0000",
		`.é`:                                  `ppp`,
		`select(.name == "we`:                 `      pkkkkk pp sss`,
		`.a | .b |`:                           `kk p kk p`,
	} {
		got := []byte(strings.Repeat(" ", len(q)))
		for _, m := range tokens.marks(0, q) {
			for i := m.Start; i < m.End; i++ {
				got[i] = m.Style.Value()[0]
			}
		}
		if s := strings.TrimRight(string(got), " "); s != want {
			t.Errorf("%s is drawn as\n%s, want\n%s", q, s, want)
		}
	}
}
