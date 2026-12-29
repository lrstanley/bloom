// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fit

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLine(t *testing.T) {
	t.Parallel()

	full := Line{
		Lead:  []bloom.Child{Sep("! ", lipgloss.NewStyle())},
		End:   []bloom.Child{Sep(" ok", lipgloss.NewStyle())},
		Title: "Disk full", Text: "Only 2 MB are left", Sep: ": ",
	}
	title, text := full, full
	title.Text, text.Title = "", ""
	for _, tt := range []struct {
		name string
		line Line
		w    int
		want string
	}{
		{"all", full, 40, "! Disk full: Only 2 MB are left ok"},
		{"cut text", full, 24, "! Disk full: Only 2 … ok"},
		{"no text", full, 23, "! Disk full ok"},
		{"cut title", full, 12, "! Disk f… ok"},
		{"title only", title, 40, "! Disk full ok"},
		{"text only", text, 16, "! Only 2 MB … ok"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := strings.TrimRight(ansi.Strip(bloom.Render(tt.w, 1, tt.line)), " "); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
