// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package filekind tells what a file holds by its name, and has a glyph for it.
package filekind

import (
	"path"
	"strings"

	"bloomfx.dev/bloom/style"
)

type kind uint8

const (
	other kind = iota
	code
	media
)

// The glyph of a directory, and its tone.
const (
	Dir     = "▸"
	DirTone = style.Primary
)

// Icon returns the glyph of the file called name, and its tone: ◆ for source code, ◇ for an
// image, video or sound, and ○ for anything else. They are in any font.
func Icon(name string) (glyph string, tone style.Tone) {
	switch kinds[strings.ToLower(path.Ext(name))] {
	case code:
		return "◆", style.Info
	case media:
		return "◇", style.Secondary
	case other:
	}
	return "○", style.Neutral
}

var kinds = func() map[string]kind {
	out := map[string]kind{}
	add := func(k kind, exts string) {
		for ext := range strings.FieldsSeq(exts) {
			out[ext] = k
		}
	}
	add(code, ".go .c .h .cc .cpp .hpp .cs .rs .zig .java .kt .scala .swift .m .py .rb .php .pl .lua .js .mjs .ts "+
		".jsx .tsx .vue .svelte .css .scss .html .sh .bash .zsh .fish .ps1 .sql .ex .exs .erl .hs .ml .clj .r "+
		".jl .dart .nim .proto .tf .nix")
	add(media, ".png .jpg .jpeg .gif .webp .bmp .tif .tiff .svg .ico .heic .avif .mp4 .mkv .mov .avi .webm .mp3 "+
		".wav .flac .ogg .m4a .opus")
	return out
}()
