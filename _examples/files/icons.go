// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"context"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/files"
	nf "github.com/lrstanley/go-nf"
	"github.com/lrstanley/go-nf/glyphs/md"
	"github.com/lrstanley/go-nf/glyphs/neo"
)

// nerdIcons returns the Nerd Font icon of an entry, by its name. The tones are
// those of the plain icons, so that the colors stay the theme's.
func nerdIcons(e files.Entry) (glyph string, tone style.Tone) {
	_, tone = files.PlainIcons(e)
	switch {
	case e.Err != "":
		return md.FileAlert.String(), tone
	case e.IsDir():
		return md.Folder.String(), tone
	}
	if r := neo.ByPath(e.Name); r != nil {
		return r.String(), tone
	}
	return md.File.String(), tone
}

// hasNerdFont reports whether a Nerd Font seems to be installed. It can't tell
// whether the terminal uses it, so NERD_FONTS=true or false in the environment
// overrides it.
func hasNerdFont() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// An error means that a detector failed, and another may still have an answer.
	status, _ := nf.DetectInstalled(ctx)
	return status == nf.StatusEnabled || status == nf.StatusInstalled
}
