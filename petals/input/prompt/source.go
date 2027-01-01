// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"context"
	"io/fs"
	"strings"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/filekind"
	"bloomfx.dev/petals/walk"
)

// Source is what the menu suggests after a trigger, such as the commands after "/" or
// files after "@". [Commands] and [Files] make the usual ones.
type Source struct {
	// Trigger is what the word being typed starts with, such as "/", "@" or "$". It
	// can be any text without a space in it.
	Trigger string
	// Title goes at the top of the menu.
	Title string
	// Items are what there is to suggest. The menu shows those that fit what's
	// typed, the best first.
	Items []Item
	// Load sends more items, for when it takes time to get them. It runs in the
	// background when the menu opens, and what it sends shows as it comes, so there
	// can be a million. It can call send as often as it likes, from any goroutine.
	// ctx ends once the menu closes.
	Load func(ctx context.Context, send func(items ...Item)) error
	// Find returns more items for what's typed, for when something else has to look
	// for them, such as a server. It runs in a command each time that typed, which
	// is what's after the trigger so far, changes. The menu picks those that fit
	// from what it returns, as it does from Items. ctx ends once they aren't wanted
	// anymore. A source with Load doesn't use it.
	Find func(ctx context.Context, typed string) ([]Item, error)
	// First limits it to the first word of the message. Anywhere else, what
	// starts with the trigger is then only text.
	First bool
	// Icon returns a glyph for an item and its tone, which the menu shows before
	// the name in place of the trigger. It runs as the menu draws the item.
	Icon func(it Item) (glyph string, tone style.Tone)
	// Chip puts in what's picked as a chip, which the caret steps over as one
	// character. Otherwise it's text, and in [Message.Commands] once it's sent.
	Chip bool
}

// Item is something that a [Source] suggests.
type Item struct {
	// Name is what goes in the text, after the trigger. The menu shows one that
	// ends in a slash, as a directory's does, in bold.
	Name string
	// Detail says more about it, in the menu.
	Detail string
	// Args are what goes after a command. Enter then leaves the command in the text
	// for the user to go on, and the menu suggests what there is for each. Without
	// Args, it sends a command that's all there is.
	Args []Arg
	// Data is the program's own. It's in the [Message], with the chip or the
	// [Command].
	Data any
}

// Commands returns a source of commands after "/", which can be anywhere in a message. To
// have them after something else, or only at its start, set Trigger or First:
//
//	cmds := prompt.Commands(items...)
//	cmds.Trigger, cmds.First = ":", true
func Commands(items ...Item) Source {
	return Source{Trigger: "/", Title: "commands", Items: items}
}

// mostFiles is how many files there are at most, so that the root of a disk doesn't fill the
// memory.
const mostFiles = 1_000_000

// Files returns a source of the files and directories in fsys, which become chips after
// "@". It finds those in every directory, and leaves out [walk.Default], which is what a
// .gitignore file ignores. Use [FilesWith] for other choices, such as to leave out hidden
// files too.
//
// Their names are their paths, and a directory's ends in a slash. The menu has an icon before
// each, which the source's Icon can change. What they stand for is the path after the "@", in
// quotes if there's a space in it. They're read each time the menu opens, from several
// goroutines at once, those the least deep first, and up to a million.
func Files(fsys fs.FS) Source { return FilesWith(fsys, walk.Options{Skip: walk.Default}) }

// fileIcon returns the icon of a file or directory, as the file browser has it.
func fileIcon(it Item) (glyph string, tone style.Tone) {
	if strings.HasSuffix(it.Name, "/") {
		return filekind.Dir, filekind.DirTone
	}
	return filekind.Icon(it.Name)
}

// FilesWith is [Files] with a choice of what to leave out. To let the user change it, call
// [Model.Sources] again with another one, and then [Model.Suggest].
func FilesWith(fsys fs.FS, o walk.Options) Source {
	return Source{
		Trigger: "@", Title: "files", Chip: true, Icon: fileIcon,
		Load: func(ctx context.Context, send func(...Item)) error {
			n := 0
			return walk.Walk(ctx, fsys, ".", o, func(found []walk.Entry) error {
				items := make([]Item, len(found))
				for i := range found {
					if items[i].Name = found[i].Path; found[i].IsDir() {
						items[i].Name += "/"
					}
				}
				send(items...)
				if n += len(items); n >= mostFiles {
					return fs.SkipAll
				}
				return nil
			})
		},
	}
}
