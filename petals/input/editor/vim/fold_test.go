// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vim

import "testing"

func TestFolds(t *testing.T) {
	t.Parallel()
	const blocks = "a {\n\tb\n\tc\n}\nd {\n\te\n}\nf"
	for keys, want := range map[string]string{
		"za":            "‸" + blocks,
		"zcj":           "a {\n\tb\n\tc\n‸}\nd {\n\te\n}\nf",
		"zaza":          "‸" + blocks,
		"zazaj":         "a {\n‸\tb\n\tc\n}\nd {\n\te\n}\nf",
		"zMzRjj":        "a {\n\tb\n‸\tc\n}\nd {\n\te\n}\nf",
		"zM2j":          "a {\n\tb\n\tc\n}\n‸d {\n\te\n}\nf",
		"zMGkk":         "a {\n\tb\n\tc\n}\n‸d {\n\te\n}\nf",
		"zMdd":          "‸}\nd {\n\te\n}\nf",
		"zMdj":          "‸d {\n\te\n}\nf",
		"zM2dd":         "‸d {\n\te\n}\nf",
		"zMVd":          "‸}\nd {\n\te\n}\nf",
		"zMVjjd":        "‸}\nf",
		"zMyyjp":        "a {\n\tb\n\tc\n}\n‸a {\n\tb\n\tc\nd {\n\te\n}\nf",
		"zM3G":          "‸" + blocks,
		"zM>>":          "\t‸a {\n\t\tb\n\t\tc\n}\nd {\n\te\n}\nf",
		"jjzcx":         "a‸ \n\tb\n\tc\n}\nd {\n\te\n}\nf",
		"zM/e<enter>x":  "a {\n\tb\n\tc\n}\nd {\n‸\t\n}\nf",
		"zMjjzojx":      "a {\n\tb\n\tc\n}\nd {\n‸e\n}\nf",
		"zMddu":         "‸" + blocks,
		"zMw":           "a ‸{\n\tb\n\tc\n}\nd {\n\te\n}\nf",
		"zMj:1d<enter>": "‸}\nd {\n\te\n}\nf",
	} {
		t.Run(keys, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, "‸"+blocks)
			p.e.Folding(true)
			p.draw()
			if got := p.press(keys).content(); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}
