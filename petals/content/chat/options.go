// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"slices"
	"strings"

	"bloomfx.dev/petals/content/diff"
)

// Options are what the user of a program can want to have another way. They're apart from
// how the program makes the conversation look (see [Styles]), so that it can keep them with
// its settings: every field can be written as JSON, YAML or TOML, with names such as
// "preview" for the values.
type Options struct {
	// Tools is how much shows of the calls of tools, and ToolsBy of those of some kinds. The
	// user can always unfold what doesn't show, except for what's [Hidden].
	//
	// With [Preview], calls that only look at something have just their line, since what came
	// back is more for the agent than for the user, unless it's a picture. Set ToolsBy for
	// those to have more.
	Tools   Detail          `json:"tools" yaml:"tools" toml:"tools"`
	ToolsBy map[Kind]Detail `json:"toolsBy,omitempty" yaml:"toolsBy,omitempty" toml:"toolsBy,omitempty"`
	// Diffs is how much shows of what a call changed.
	Diffs Detail `json:"diffs" yaml:"diffs" toml:"diffs"`
	// Reasoning is how much shows of what the agent thinks. With [Preview], that's the last
	// lines while it does, and then only how long it took.
	Reasoning Detail `json:"reasoning" yaml:"reasoning" toml:"reasoning"`

	// Lines is how many lines a [Preview] has, and DiffLines how many that of a diff has.
	Lines     int `json:"lines" yaml:"lines" toml:"lines"`
	DiffLines int `json:"diffLines" yaml:"diffLines" toml:"diffLines"`
	// CommandLines is how many lines of a command show over its output.
	CommandLines int `json:"commandLines" yaml:"commandLines" toml:"commandLines"`
	// PictureLines is how many lines a picture takes at most. With 0, only what it's called
	// shows, for a small window or a slow connection.
	PictureLines int `json:"pictureLines" yaml:"pictureLines" toml:"pictureLines"`
	// From is which lines a [Preview] of an output has.
	From End `json:"from" yaml:"from" toml:"from"`

	// Group is which calls that come one after another are put together in one line once
	// they've ended, such as "read 3 files, searched 2 times".
	Group Group `json:"group" yaml:"group" toml:"group"`

	// Split is how diffs are laid out, and SplitFrom how wide they have to be at least for
	// [Auto] to put the old and the new text side by side.
	Split     Split `json:"split" yaml:"split" toml:"split"`
	SplitFrom int   `json:"splitFrom" yaml:"splitFrom" toml:"splitFrom"`

	// Numbers shows the numbers of the lines of files and of diffs.
	Numbers bool `json:"numbers" yaml:"numbers" toml:"numbers"`
	// Times shows when messages were sent, and how long calls took.
	Times bool `json:"times" yaml:"times" toml:"times"`
	// Pin keeps the first line of the user's message in sight while the answer to it is.
	Pin bool `json:"pin" yaml:"pin" toml:"pin"`
	// Scrollbar shows where in the conversation this is.
	Scrollbar bool `json:"scrollbar" yaml:"scrollbar" toml:"scrollbar"`

	// Effects is how much moves. Edges has the lines at the top and the bottom fade out
	// where there are more behind them.
	Effects Effects `json:"effects" yaml:"effects" toml:"effects"`
	Edges   bool    `json:"edges" yaml:"edges" toml:"edges"`
}

// DefaultOptions returns the options of a new [Model].
func DefaultOptions() Options {
	return Options{
		Tools: Preview, Diffs: Preview, Reasoning: Preview,
		Lines: 10, DiffLines: 24, CommandLines: 3, PictureLines: 14,
		Group: Lookups, SplitFrom: 120,
		Numbers: true, Times: true, Scrollbar: true,
		Effects: Calm, Edges: true,
	}
}

// detail returns how much shows of a call.
func (o *Options) detail(t *Tool) Detail {
	d, ok := o.ToolsBy[t.Kind]
	if !ok {
		if d = o.Tools; d == Preview && t.Kind.looks() && len(t.Images) == 0 {
			d = Brief
		}
	}
	if d == Hidden && t.Status == Waiting {
		return Brief // the user has to know what they're asked
	}
	return d
}

// Detail is how much shows of something.
type Detail uint8

const (
	// Hidden shows nothing.
	Hidden Detail = iota
	// Brief shows one line, such as the name of the tool and the command.
	Brief
	// Preview also shows some lines of what came back.
	Preview
	// Full shows everything.
	Full
)

var detailNames = [...]string{"hidden", "brief", "preview", "full"}

// Details returns every level, for example to let the user pick one.
func Details() []Detail { return []Detail{Hidden, Brief, Preview, Full} }

// String returns the level's name, such as "brief".
func (d Detail) String() string { return nameOf(detailNames[:], uint8(d), "detail") }

// MarshalText implements [encoding.TextMarshaler].
func (d Detail) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (d *Detail) UnmarshalText(text []byte) error {
	return parseName(d, detailNames[:], text, "detail")
}

// End is an end of an output.
type End uint8

const (
	// Either is the last lines of a command, and of anything that's still running, and
	// otherwise the first ones.
	Either End = iota
	// Head is the first lines.
	Head
	// Tail is the last lines.
	Tail
)

var endNames = [...]string{"either", "head", "tail"}

// String returns the end's name, such as "tail".
func (e End) String() string { return nameOf(endNames[:], uint8(e), "end") }

// MarshalText implements [encoding.TextMarshaler].
func (e End) MarshalText() ([]byte, error) { return []byte(e.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (e *End) UnmarshalText(text []byte) error { return parseName(e, endNames[:], text, "end") }

// Group is which calls are put together in one line.
type Group uint8

const (
	// Apart has a line for each call.
	Apart Group = iota
	// Lookups puts together those that only looked at something: [Read], [List], [Search]
	// and [Fetch].
	Lookups
	// Together puts all of them together, except for those that changed something.
	Together
)

var groupNames = [...]string{"apart", "lookups", "together"}

// String returns the group's name, such as "lookups".
func (g Group) String() string { return nameOf(groupNames[:], uint8(g), "group") }

// MarshalText implements [encoding.TextMarshaler].
func (g Group) MarshalText() ([]byte, error) { return []byte(g.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (g *Group) UnmarshalText(text []byte) error { return parseName(g, groupNames[:], text, "group") }

// has reports whether a call is put together with those beside it.
func (g Group) has(t *Tool) bool {
	if !t.Status.Ended() || len(t.Diff) > 0 || len(t.Images) > 0 {
		return false
	}
	if t.Kind.looks() {
		return g != Apart
	}
	return g == Together && t.Kind != Edit
}

// looks reports whether a tool only looks at something.
func (k Kind) looks() bool { return k == Read || k == List || k == Search || k == Fetch }

// Split is how a diff is laid out.
type Split uint8

const (
	// Auto puts the old and the new text side by side where there's room for it.
	Auto Split = iota
	// Never has them in one column, and Always side by side.
	Never
	Always
)

var splitNames = [...]string{"auto", "never", "always"}

// String returns the split's name, such as "never".
func (s Split) String() string { return nameOf(splitNames[:], uint8(s), "split") }

// MarshalText implements [encoding.TextMarshaler].
func (s Split) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (s *Split) UnmarshalText(text []byte) error { return parseName(s, splitNames[:], text, "split") }

func (s Split) mode() diff.Mode {
	return [...]diff.Mode{diff.Auto, diff.Unified, diff.Split}[min(s, Always)]
}

// Effects is how much moves in a conversation. Whatever it is, it's no more than the theme
// allows, so someone who wants less motion gets less (see
// [bloomfx.dev/bloom/style.WithMotion]).
type Effects uint8

const (
	// Still has nothing move. What's going on is told by its marks and its words.
	Still Effects = iota
	// Calm has spinners turn, text come in evenly, and what's unfolded open up. New messages
	// fade in.
	Calm
	// Lively also has new messages slide in, light run over what's going on, and the newest
	// words glow.
	Lively
)

var effectNames = [...]string{"still", "calm", "lively"}

// String returns the name of the effects, such as "calm".
func (e Effects) String() string { return nameOf(effectNames[:], uint8(e), "effects") }

// MarshalText implements [encoding.TextMarshaler].
func (e Effects) MarshalText() ([]byte, error) { return []byte(e.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (e *Effects) UnmarshalText(text []byte) error {
	return parseName(e, effectNames[:], text, "effects")
}

// parseName sets v to the value of names that text is.
func parseName[T ~uint8](v *T, names []string, text []byte, kind string) error {
	i := slices.Index(names, strings.ToLower(string(text)))
	if i < 0 {
		return fmt.Errorf("chat: no such %s %q: there's %s", kind, text, strings.Join(names, ", "))
	}
	*v = T(i) //nolint:gosec // There are only a few names.
	return nil
}
