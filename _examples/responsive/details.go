// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
)

// details is the panel beside the reader. It shows the open article's title,
// its tags, and how long it is.
type details struct {
	st  *styles
	art article
}

func (d details) Layout(bloom.Context) bloom.Child {
	paragraphs := fmt.Sprintf("%d paragraphs", strings.Count(d.art.body, "§"))
	info := bloom.Column(
		bloom.Text(d.art.title).Style(d.st.bold),
		bloom.Fixed(1, nil),
		chips(d.art.tags),
		bloom.Space(),
		bloom.Text(paragraphs).Style(d.st.note),
	)
	return bloom.Box(d.st.pane, info)
}

// chips returns tags as chips, which wrap onto more lines to fit.
func chips(tags []string) bloom.Child {
	cs := make([]bloom.Child, len(tags))
	for i, tag := range tags {
		cs[i] = feedback.NewBadge("#" + tag).Tone(style.Secondary)
	}
	return bloom.Wrap(cs...).Gap(1, 1)
}
