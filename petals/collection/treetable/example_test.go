// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treetable_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/collection/treetable"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and trims the spaces at the ends of its
// lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// File is a file with a size, or a directory with files.
type File struct {
	Name  string
	Size  int64
	Files []*File
}

func home() []*File {
	return []*File{
		{Name: "photos", Files: []*File{
			{Name: "2025", Files: []*File{{Name: "beach.raw", Size: 48e6}, {Name: "park.raw", Size: 32e6}}},
			{Name: "cat.jpg", Size: 4e6},
		}},
		{Name: "notes.txt", Size: 12e3},
		{Name: "music", Files: []*File{{Name: "song.flac", Size: 28e6}}},
	}
}

func name(f *File) string      { return f.Name }
func inside(f *File) []*File   { return f.Files }
func size(f *File) int64       { return f.Size }
func bytes(total int64) string { return feedback.Bytes(float64(total)) }

// Directories show the size of everything inside them, and each row shows how
// much of its directory it takes up.
func Example() {
	t := treetable.New(inside,
		table.NewColumn("NAME", name),
		treetable.Sum("SIZE", size, bytes),
		treetable.Share("SHARE", size, nil),
	).Key(name).SetRows(home()).SortBy(1, true)
	t.SetExpanded("photos", true).SetExpanded("2025", true)
	fmt.Println(show(t, 40, 11))
	// Output:
	//   NAME             SIZE ▼  SHARE
	// ───────────────────────────────────────
	// ▎ ▾ photos          84 MB  ███████▌
	//     ▾ 2025          80 MB  █████████▌
	//         beach.raw   48 MB  ██████
	//         park.raw    32 MB  ████
	//       cat.jpg        4 MB  ▌
	//   ▸ music           28 MB  ██▌
	//     notes.txt       12 kB  ▏
	// ───────────────────────────────────────
	//   8 rows           112 MB
}

// Without a Render, a share is a percent. Guides show which parent each row
// hangs from.
func ExampleShare_percent() {
	t := treetable.New(inside,
		table.NewColumn("NAME", name),
		treetable.Share("SHARE", size, nil).Render(nil).Align(lipgloss.Right).Width(5),
	).Key(name).SetRows(home()).Guides(collection.GuideRounded)
	t.SetExpanded("photos", true)
	fmt.Println(show(t, 28, 8))
	// Output:
	//   NAME             SHARE
	// ───────────────────────────
	// ▎ ▾ photos           75%
	//   ├─▸ 2025           95%
	//   ╰── cat.jpg         5%
	//     notes.txt        <1%
	//   ▸ music            25%
}

// The numbers can be anything that adds up, such as the points of an issue
// and its sub-issues. Here an issue has points of its own as well.
func ExampleSum() {
	type issue struct {
		Title  string
		Points int
		Sub    []*issue
	}
	t := treetable.New(func(i *issue) []*issue { return i.Sub },
		table.NewColumn("ISSUE", func(i *issue) string { return i.Title }),
		treetable.Sum("POINTS", func(i *issue) int { return i.Points }, nil),
	).Key(func(i *issue) string { return i.Title }).SetRows([]*issue{
		{Title: "Sign in", Points: 1, Sub: []*issue{{Title: "Form", Points: 2}, {Title: "Session", Points: 5}}},
		{Title: "Dark theme", Points: 3},
	}).FoldAll(false)
	fmt.Println(show(t, 28, 8))
	// Output:
	//   ISSUE           POINTS
	// ───────────────────────────
	// ▎ ▾ Sign in            8
	//       Form             2
	//       Session          5
	//     Dark theme         3
	// ───────────────────────────
	//   4 rows              11
}
