// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"path"
	"strings"
)

// fileKind is what a file holds, as far as its name says.
type fileKind uint8

const (
	other fileKind = iota
	code
	media
)

// kindOf returns the kind of the file called name.
func kindOf(name string) fileKind { return kinds[strings.ToLower(path.Ext(name))] }

var kinds = func() map[string]fileKind {
	out := map[string]fileKind{}
	add := func(k fileKind, exts string) {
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
