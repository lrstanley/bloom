// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vim

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/internal/widthtest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestWidth checks that the columns are those the text is drawn at, before and after the
// terminal reports how it measures it. In the texts, H is an emoji.
func TestWidth(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ text, keys, one, two string }{
		{"HHa‸bc\n12345678", "j", "HHabc\n123‸45678", "HHabc\n12345‸678"},
		{"12345678\nHHa‸bc", "k", "123‸45678\nHHabc", "12345‸678\nHHabc"},
		{"‸HHabcde", "6|", "HHabc‸de", "HHa‸bcde"},
		{"HH‸abc\n12345678", "<ctrl+v>jd", "HH‸bc\n1245678", "HH‸bc\n1234678"},
		{"HH‸abc\n12345678", "<ctrl+v>jIx<esc>", "HH‸xabc\n12x345678", "HH‸xabc\n1234x5678"},
		{"HH‸abc\n12345678", "<ctrl+v>jAx<esc>", "HH‸axbc\n123x45678", "HH‸axbc\n12345x678"},
		{"HH‸abc\n12345678", "<ctrl+v>jcx<esc>", "HH‸xbc\n12x45678", "HH‸xbc\n1234x678"},
		{"HH‸abc\n12345678\nHHabc\n12345678", "<ctrl+v>jd2j.", "HHbc\n1245678\nHH‸bc\n1245678", "HHbc\n1234678\nHH‸bc\n1234678"},
	} {
		for name, want := range map[string]string{"one": test.one, "two": test.two} {
			t.Run(test.keys+"/"+name, func(t *testing.T) {
				t.Parallel()
				emoji := strings.NewReplacer("H", widthtest.Emoji)
				p := newPage(t, emoji.Replace(test.text))
				if name == "two" {
					p.take(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
					p.draw()
				}
				if got := p.press(test.keys).content(); got != emoji.Replace(want) {
					t.Errorf("got:\n%s\nwant:\n%s", got, emoji.Replace(want))
				}
			})
		}
	}
}
