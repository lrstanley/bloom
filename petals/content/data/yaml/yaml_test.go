// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package yaml

import (
	"encoding/json/v2"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/data"
	"github.com/charmbracelet/x/ansi"
)

// show returns the values of src expanded, one on each line.
func show(t *testing.T, src string) string {
	t.Helper()
	docs, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	m := data.New(docs...).Syntax(data.YAML).Guides(false).HidePath(true).HideScrollbar(true).ExpandTo(-1)
	m.Blur()
	var out []string
	for line := range strings.Lines(ansi.Strip(bloom.Render(60, m.Collection().Len(), m))) {
		out = append(out, strings.TrimRight(line, " \n"))
	}
	return strings.Join(out, "\n")
}

func TestParse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, want string }{
		{
			"scalars", `
b: hello world # a comment
a: "42"
hex: 0x1F
float: 1.50
inf: -.inf
yes: true
no: null
none:
date: 2024-01-02
folded: >-
  two
  words
block: |
  a
  b
`,
			`
▎   b: hello world
    a: "42"
    hex: 0x1F
    float: 1.50
    inf: -.inf
    "yes": true
    "no": null
    none: null
    date: 2024-01-02
    folded: two words
    block: "a\nb\n"`,
		},
		{
			"anchors", `
base: &base {cpu: 1, tags: &tags [a, b]}
web:
  <<: *base
  cpu: 2
  tags: *tags
name: &name x
copy: *name
`,
			`
▎ ▾ base: &base  2 keys
      cpu: 1
    ▾ tags: &tags  2 items
        - a
        - b
  ▾ web:  3 keys
    ▾ "<<": *base  2 keys
        cpu: 1
      ▾ tags: &tags  2 items
          - a
          - b
      cpu: 2
    ▾ tags: *tags  2 items
        - a
        - b
    name: &name x
    copy: *name x`,
		},
		{"tags", "a: !Ref Bucket\nb: !!str 1\nc: !Sub [x]\nd: !!binary aGk=\ne: &x !T z", `
▎   a: !Ref Bucket
    b: "1"
  ▾ c: !Sub  1 item
      - x
    d: !!binary aGk=
    e: &x !T z`},
		{"keys", "1: a\ntrue: b\n[x, 1]: c\n{k: v}: d\n? |\n  long\n: e\n", `
▎   "1": a
    "true": b
    "[\"x\",1]": c
    "{\"k\":\"v\"}": d
    "long\n": e`},
		{"documents", "a: 1\n---\n- x\n---\nplain\n", `
▎ ▾ ---  1 key
      a: 1
  ▾ ---  1 item
      - x
    plain`},
		{"cycle", "a: &a\n  b: 1\n  self: *a\n", `
▎ ▾ a: &a  2 keys
      b: 1
      self: *a`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := show(t, tt.src); got != strings.TrimPrefix(tt.want, "\n") {
				t.Errorf("got\n%s\nwant%s", got, tt.want)
			}
		})
	}
}

func TestParseEmptyAndErrors(t *testing.T) {
	t.Parallel()
	if docs, err := Parse([]byte("# nothing\n")); err != nil || len(docs) > 1 {
		t.Errorf("a comment gives %v, %v", docs, err)
	}
	for _, src := range []string{"a: [1", "a: b: c", "\t- x", "a: *nope"} {
		if docs, err := Parse([]byte(src)); err == nil {
			t.Errorf("%q gives %v", src, docs)
		} else if !strings.Contains(err.Error(), "1") {
			t.Errorf("%q doesn't say where: %v", src, err)
		}
	}
}

// A few lines of aliases to lists of aliases stand for 9^9 values. They are cut
// off, and the rest can still be read, searched and copied.
func TestManyAliases(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("a0: &a0 [x, x, x, x, x, x, x, x, x]\n")
	for i := '1'; i <= '9'; i++ {
		b.WriteString("a" + string(i) + ": &a" + string(i) + " [" + strings.TrimSuffix(strings.Repeat("*a"+string(i-1)+", ", 9), ", ") + "]\n")
	}
	start := time.Now()
	docs, err := Parse([]byte(b.String()))
	if err != nil {
		// The parser may refuse such a file itself.
		t.Skip(err)
	}
	m := data.New(docs...).Filter("nothing has this")
	if m.Matches() != 0 {
		t.Errorf("found %d", m.Matches())
	}
	out, err := json.Marshal(docs[0])
	if err != nil || len(out) > 20*maxAliased {
		t.Errorf("copies as %d bytes, %v", len(out), err)
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("took %s", took)
	}
}

// Keys that are objects, each in the key of the next, are cut off before their
// escapes double too often.
func TestNestedKeys(t *testing.T) {
	t.Parallel()
	docs, err := Parse([]byte(strings.Repeat("{? ", 40) + "a" + strings.Repeat(" : 1}", 40)))
	if err != nil {
		t.Fatal(err)
	}
	if k := docs[0].Children[0].Key; len(k) > maxKey {
		t.Errorf("the key is %d bytes", len(k))
	}
}

// A key can have an anchor that its own value uses.
func TestAliasOfKey(t *testing.T) {
	t.Parallel()
	docs, err := Parse([]byte("&n name: *n"))
	if err != nil {
		t.Fatal(err)
	}
	if c := docs[0].Children[0]; c.Key != "name" || c.Value != "name" || c.Kind != data.String {
		t.Errorf("got %+v", c)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("a: &x [1, *x]\nb: {<<: *x}\n---\n? [k]\n: !t v"))
	f.Fuzz(func(_ *testing.T, b []byte) {
		docs, err := Parse(b)
		if err != nil {
			return
		}
		m := data.New(docs...).Syntax(data.YAML).ExpandTo(2)
		bloom.Render(40, 10, m)
	})
}
