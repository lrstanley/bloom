// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"getsteep.dev/steep/snapshot"
)

// TestChecklistLooks draws the catalog's two checklists, one running and one
// stopped by a failure. It draws them in each look, at each color depth, at
// two widths.
func TestChecklistLooks(t *testing.T) {
	t.Parallel()

	looks := map[string]ChecklistLook{"plain": ChecklistPlain, "tree": ChecklistTree, "boxed": ChecklistBoxed}
	for name, sc := range spinDepths() {
		for lookName, look := range looks {
			for _, w := range []int{44, 26} {
				t.Run(name+"/"+lookName+"/"+strconv.Itoa(w), func(t *testing.T) {
					t.Parallel()
					st := ChecklistStylesFor(sc, look)
					both := bloom.Column(bloom.Auto(ci(st)), bloom.Fixed(1, nil), bloom.Auto(release(st)))
					snapshot.RequireEqual(t, bloom.New().Render(w, 22, both), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

// TestChecklistCursor draws a focused checklist with its cursor on the
// failed step.
func TestChecklistCursor(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := release(ChecklistStylesFor(sc, ChecklistBoxed))
			c.Focus()
			c.cursor = 1
			snapshot.RequireEqual(t, bloom.New().Render(36, 8, c))
		})
	}
}

// TestChecklistSummaryLooks draws steps with summaries: a bar, text and nothing. The
// cursor is on one of them, and the pointer over another, so that their fills
// show behind the summaries.
func TestChecklistSummaryLooks(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := ci(ChecklistStylesFor(sc, ChecklistBoxed))
			bar := NewProgress().Styles(ProgressStylesFor(sc, BlockBar)).Set(0.4)
			c.Summary(func(s StepInfo) bloom.Child {
				switch s.Key {
				case "test/focus":
					return bar
				case "checkout":
					return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
						return bloom.Text("0e62bb8").Style(ctx.Theme().Muted()).Truncate()
					})
				case "publish":
					return bloom.Row(bloom.Space(), bloom.Text("needs approval").Style(sc.ToneText(style.Warning)).Truncate())
				}
				return nil
			})
			c.Focus()
			c.cursor, c.hovered = 0, len(c.steps)-1
			ui := bloom.New(bloom.WithTheme(sc.Theme()))
			snapshot.RequireEqual(t, ui.Render(44, 12, c), snapshot.WithSpinners(true))
		})
	}
}

// TestChecklistScrolled draws an expanded step whose output is taller than
// its viewport, scrolled up from the end. It shows the scrollbar, and the
// lines of the tree beside the output.
func TestChecklistScrolled(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := expandedList(sc)
			c.steps[1].at = bloom.ViewportPos{Line: 20}
			snapshot.RequireEqual(t, bloom.New().Render(40, 8, c), snapshot.WithSpinners(true))
		})
	}
}
