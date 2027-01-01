// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestWindow checks that what's in sight is what would be there if all of the conversation
// was drawn, wherever it's scrolled to.
func TestWindow(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, w := range []int{24, 50, 90} {
			t.Run(fmt.Sprintf("%v-%d", look, w), func(t *testing.T) {
				t.Parallel()
				a := newApp(t, w, 9)
				a.m.Look(look).SetMessages(session()...)
				a.rows()
				all := a.all()
				a.rows()
				a.m.ScrollToTop()
				for at := 0; at+a.h <= len(all); at++ {
					got, want := a.rows(), slices.Clone(all[at:at+a.h])
					if last, n := got[a.h-1], a.h-1; strings.HasSuffix(last, "▼ latest") { // it's over the text
						got[n] = strings.TrimRight(strings.TrimSuffix(last, "▼ latest"), " ")
						if strings.HasPrefix(want[n], got[n]) {
							want[n] = got[n]
						}
					}
					if !slices.Equal(got, want) {
						t.Fatalf("from row %d, got:\n%s\nwant:\n%s", at, strings.Join(got, "\n"), strings.Join(want, "\n"))
					}
					if moved := a.m.Scroll(1); moved != (at+a.h < len(all)) {
						t.Fatalf("at row %d of %d, Scroll(1) = %v", at, len(all), moved)
					}
				}
				if !a.m.AtEnd() {
					t.Error("it's not at the end")
				}
			})
		}
	}
}
