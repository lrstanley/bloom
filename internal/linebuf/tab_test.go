// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTabWidth(t *testing.T) {
	t.Parallel()

	const text = "\tif x {\n\t\ty\nab\tc\n日\tx\nwords go here\tand on\n\x1b[31m\tred\x1b[m"
	for _, literal := range []bool{false, true} {
		for _, tab := range []int{1, 2, 3, 8, MaxTab, 4} {
			// A store with tabs draws as one with the spaces that they stand for.
			b, want := &Store{}, &Store{}
			b.SetLiteral(literal)
			want.SetLiteral(literal)
			b.AppendText(text)
			b.Measure(ansi.GraphemeWidth) // what's kept from before isn't used
			b.SetTabWidth(tab)
			if b.TabWidth() != tab {
				t.Fatalf("the width is %d, want %d", b.TabWidth(), tab)
			}
			for line := range strings.SplitSeq(text, "\n") {
				var out strings.Builder
				for i, part := range strings.Split(line, "\t") {
					if i > 0 {
						probe := &Store{}
						probe.SetLiteral(literal)
						probe.AppendText(out.String() + "|")
						x := probe.Measure(ansi.GraphemeWidth).Width(0) - 1
						out.WriteString(strings.Repeat(" ", tab-x%tab))
					}
					out.WriteString(part)
				}
				want.AppendText(out.String())
			}
			for i := range b.Len() {
				got := b.CutRow(i, ansi.GraphemeWidth, 0, math.MaxInt, &RowStyle{})
				if w := want.CutRow(i, ansi.GraphemeWidth, 0, math.MaxInt, &RowStyle{}); got != w {
					t.Errorf("literal %v, tab %d, line %d: got %q, want %q", literal, tab, i, got, w)
				}
				if got, w := b.Measure(ansi.GraphemeWidth).Width(i), want.Measure(ansi.GraphemeWidth).Width(i); got != w {
					t.Errorf("literal %v, tab %d, line %d: %d wide, want %d", literal, tab, i, got, w)
				}
				for _, mode := range []Mode{Words, Chars} {
					var one, two []int
					rows, wants := b.RowStarts(i, ansi.GraphemeWidth, 9, mode, &one), want.RowStarts(i, ansi.GraphemeWidth, 9, mode, &two)
					if len(rows) != len(wants) {
						t.Errorf("literal %v, tab %d, line %d: wraps at %v, want %v", literal, tab, i, rows, wants)
					}
				}
			}
		}
	}

	b := &Store{}
	b.SetTabWidth(0)
	if b.TabWidth() != 1 {
		t.Error("a tab has no width")
	}
	b.SetTabWidth(100)
	if b.TabWidth() != MaxTab {
		t.Error("a tab is too wide")
	}
}
