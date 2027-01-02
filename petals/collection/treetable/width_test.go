// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treetable

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{60, 30, 16} {
		widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			m := New(files,
				table.NewColumn(heart+" NAME", func(f *file) string { return heart + " " + f.name }).Sortable().Pin(),
				Sum(heart+" SIZE", size, func(int) string { return heart }),
				Share(heart+" SHARE", size, nil),
				table.NewColumn("OWNER", func(f *file) string { return heart + f.owner }).Collapse(1),
			).Key(func(f *file) string { return f.name }).SetRows(disk())
			m.SetExpanded("node_modules", true).SetExpanded("typescript", true)
			return func() bloom.Child { return m }, nil
		})
	}
}
