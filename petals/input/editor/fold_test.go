// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code/lang"
)

const blocks = "a {\n\tb\n\tc\n}\nd {\n\te\n}\nf"

// at returns blocks with the caret before the letter.
func at(letter string) string { return strings.Replace(blocks, letter, "‸"+letter, 1) }

func TestFoldKeys(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text   string
		keys   []string
		want   string
		folded []int // the lines that stand for a closed fold after
	}{
		"fold":           {at("c"), []string{"alt+-"}, strings.Replace(blocks, "a {", "a {‸", 1), []int{0}},
		"open":           {at("a"), []string{"alt+-", "alt+-"}, at("a"), nil},
		"all":            {at("f"), []string{"alt+0"}, at("f"), []int{0, 4}},
		"none":           {at("f"), []string{"alt+0", "alt+="}, at("f"), nil},
		"down":           {at("a"), []string{"alt+-", "down"}, at("}"), []int{0}},
		"up":             {at("}"), []string{"alt+0", "up"}, at("a"), []int{0, 4}},
		"right opens it": {at("a"), []string{"alt+-", "end", "right"}, strings.Replace(blocks, "\tb", "‸\tb", 1), nil},
		"a new line":     {at("a"), []string{"alt+-", "end", "enter"}, "a {\n\t‸\n\tb\n\tc\n}\nd {\n\te\n}\nf", nil},
		"typing":         {at("a"), []string{"alt+-", "x"}, "x" + at("a"), []int{0}},
		"delete it":      {at("a"), []string{"alt+-", "alt+x"}, "‸}\nd {\n\te\n}\nf", nil},
		"move it":        {at("d"), []string{"alt+-", "alt+down"}, "a {\n\tb\n\tc\n}\n}\n‸d {\n\te\nf", []int{5}},
		"move past it":   {at("}"), []string{"alt+0", "alt+up"}, "‸}\na {\n\tb\n\tc\nd {\n\te\n}\nf", []int{4}},
		"comment it":     {at("a"), []string{"alt+-", "ctrl+/"}, "// ‸a {\n// \tb\n// \tc\n}\nd {\n\te\n}\nf", []int{0}},
		"select all":     {at("a"), []string{"alt+0", "ctrl+a"}, "«" + blocks + "‸", []int{0, 4}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, 40, 12, tc.text)
			p.e.Folding(true).Language(lang.Go)
			p.draw()
			p.press(tc.keys...)
			p.want(tc.want)
			var folded []int
			for i := range p.e.Buffer().Len() {
				if f, ok := p.e.View().FoldedAt(i); ok && f.From == i {
					folded = append(folded, i)
				}
			}
			if len(folded) != len(tc.folded) || len(folded) > 0 && folded[0] != tc.folded[0] {
				t.Errorf("folded are %v, want %v", folded, tc.folded)
			}
		})
	}
}

func TestMoveLinesUndone(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"a\n‸b\nc", "a\n‸\nc", "\n‸\n\nx", "‸a\nb", "a\n‸b"} {
		for _, down := range []bool{true, false} {
			p := newPage(t, 20, 6, text)
			if p.e.MoveLines(down) {
				p.e.Undo()
			}
			p.want(text)
		}
	}
	p := newPage(t, 20, 6, "a\n‸b\nc")
	p.e.MoveLines(true)
	p.want("a\nc\n‸b")
	p.e.MoveLines(false)
	p.e.MoveLines(false)
	p.want("‸b\na\nc")
}

// A fold that the mouse closed around the caret takes it out.
func TestTypeAfterClickingFold(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 12, at("c"))
	p.e.Folding(true)
	p.draw()
	p.e.View().Fold(0)
	p.draw()
	p.press("x")
	p.want(strings.Replace(blocks, "a {", "a {x‸", 1))
}
