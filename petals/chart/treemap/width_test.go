// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// hearts returns a map with a heart in all of its texts.
func hearts(heart string, look Look, tiling Tiling) *Model {
	m := New(Item{Text: heart + " all " + heart, Children: []Item{
		{Key: "a", Text: heart + " first " + heart, Children: []Item{
			{Text: heart + heart, Value: 30}, {Text: "a longer name " + heart + heart, Value: 20}, {Text: heart + "x", Value: 3},
		}},
		{Text: "second" + heart, Value: 20},
		{Text: heart + " third", Value: 9},
		{Text: "fourth " + heart, Value: 1},
		{Text: "fifth " + heart, Value: 0.1},
	}}).Look(look).Tiling(tiling).Format(func(v float64) string { return feedback.Number(v) + heart })
	now := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m.StylesFunc(func(sc style.Scope) Styles {
		st := StylesFor(sc, look)
		st.Back = heart + " "
		return st
	})
	return m
}

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, tiling := range []Tiling{Squarified, Jigsaw} {
			for _, size := range [][2]int{{90, 20}, {50, 14}, {26, 9}} {
				widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := hearts(heart, look, tiling)
					m.Focus()
					m.SetCursor("a", "a longer name "+heart+heart)
					return func() bloom.Child { return m }, nil
				})
			}
		}
	}
	widthtest.Check(t, 50, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := hearts(heart, Lines, Squarified)
		m.Zoom("a")
		return func() bloom.Child { return m }, nil
	})
	widthtest.Check(t, 50, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := hearts(heart, Filled, Squarified).
			Label(func(i Tile, _, _ int) string {
				return strconv.Itoa(len(i.Path)) + heart + "\n" + heart + " by the program"
			})
		return func() bloom.Child { return m }, nil
	})
	widthtest.Check(t, 30, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New(Item{}).EmptyText(heart + " no data " + heart)
		return func() bloom.Child { return m }, nil
	})
}

// A label with wide characters has room for all of it.
func TestLabelWide(t *testing.T) {
	t.Parallel()
	m := New(Item{Text: "all", Children: []Item{{Text: "a", Value: 1}}}).
		Label(func(Tile, int, int) string { return "日本語の名前" })
	if got := bloom.New().Render(40, 8, m); !strings.Contains(got, "日本語の名前") {
		t.Errorf("it's cut:\n%s", ansi.Strip(got))
	}
}
