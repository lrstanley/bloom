// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"getsteep.dev/steep/snapshot"
)

// reviewed adds the actions, and a badge to the first hunk.
func reviewed(v *View) *View {
	return v.Actions(Stage(), Revert()).Badge(func(at At) bloom.Child {
		if at == (At{0, 0}) {
			return feedback.NewBadge("staged").Tone(style.Success)
		}
		return nil
	})
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, size := range [][2]int{{126, 32}, {80, 32}, {44, 14}} {
			for _, look := range []Look{Fills, Bars} {
				t.Run(fmt.Sprintf("%s/%dx%d/%d", name, size[0], size[1], look), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], several()...)
					reviewed(p.v).Look(look).Boxed(look == Fills).Go(At{0, 1})
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestVariantSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(v *View) *View{
		"one":     func(v *View) *View { return v.SetFiles(server()) },
		"wrapped": func(v *View) *View { return v.Wrap(true) },
		"split":   func(v *View) *View { return v.Mode(Split).Wrap(true) },
		"plain": func(v *View) *View {
			return v.SetFiles(server()).HideTitle(true).Headers(false).Numbers(false).HideScrollbar(true)
		},
		"context":  func(v *View) *View { return v.AllContext(true) },
		"folded":   func(v *View) *View { return v.Fold(At{0, 0}, true).FoldFile(1, true) },
		"all":      func(v *View) *View { return v.FoldAll(true) },
		"sticky":   func(v *View) *View { return v.Go(At{1, 0}) },
		"hatched":  func(v *View) *View { return v.Mode(Split).StylesFunc(hatched) },
		"no files": func(v *View) *View { return v.SetFiles() },
	} {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 76, 20, several()...)
				p.v = set(reviewed(p.v))
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}

func hatched(sc style.Scope) Styles {
	st := DefaultStyles(sc)
	st.Hatch, st.Blank = "╱", sc.Line()
	return st
}
