// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/petals/collection/props"
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/overlay"
	"bloomfx.dev/petals/overlay/sheet"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// themes are those that the user can pick. The last one has only the terminal's own 16 colors,
// so that it's as the rest of the terminal is.
var themes = []struct {
	name    string
	tint    *tint.Tint
	profile colorprofile.Profile
}{
	{"tokyo", tint.TintTokyoNight, colorprofile.TrueColor},
	{"mocha", tint.TintCatppuccinMocha, colorprofile.TrueColor},
	{"rose", tint.TintRosePine, colorprofile.TrueColor},
	{"gruvbox", tint.TintGruvboxDark, colorprofile.TrueColor},
	{"nord", tint.TintNord, colorprofile.TrueColor},
	{"latte", tint.TintCatppuccinLatte, colorprofile.TrueColor},
	{"day", tint.TintTokyoNightDay, colorprofile.TrueColor},
	{"terminal", tint.TintTokyoNight, colorprofile.ANSI},
}

// readable is how wide the conversation gets on a wide screen, unless the user wants all of it.
const readable = 120

// narrowest is how narrow it gets for the settings to be beside it. In less, they're over it.
const narrowest = 56

// panelStart is how wide the settings are, until the user drags their edge.
const panelStart = 42

// same is the detail of a kind of tools that has as much as the others.
const same = -1

// settings are what the user can change. A program would keep them in a file, for which
// [chat.Options] can be written as JSON, YAML or TOML.
type settings struct {
	Tools, Diffs, Thoughts chat.Detail
	Commands, Lookups      int // a [chat.Detail], or same
	Lines, Pictures        float64
	From                   chat.End
	Group                  chat.Group
	Split                  chat.Split
	Times, Pin, Numbers    bool

	Theme, Look      int
	Effects          chat.Effects
	Edges, Scrollbar bool
	Wide             bool
	Labels, Controls side // of the settings themselves

	Hidden, Ignored, Generated bool // whether these files are suggested
}

func defaultSettings() settings {
	o := chat.DefaultOptions()
	return settings{
		Tools: o.Tools, Diffs: o.Diffs, Thoughts: o.Reasoning, Commands: same, Lookups: same,
		Lines: float64(o.Lines), Pictures: float64(o.PictureLines), Numbers: o.Numbers, From: o.From, Group: o.Group, Split: o.Split, Times: o.Times, Pin: true,
		Effects: chat.Lively, Edges: o.Edges, Scrollbar: o.Scrollbar,
		Hidden: true, Generated: true,
	}
}

// options returns those of the conversation.
func (s *settings) options() chat.Options {
	o := chat.DefaultOptions()
	o.Tools, o.Diffs, o.Reasoning = s.Tools, s.Diffs, s.Thoughts
	o.ToolsBy = make(map[chat.Kind]chat.Detail)
	by := func(d int, kinds ...chat.Kind) {
		for _, k := range kinds {
			if d != same {
				o.ToolsBy[k] = chat.Details()[d]
			}
		}
	}
	by(s.Commands, chat.Run)
	by(s.Lookups, chat.Read, chat.List, chat.Search, chat.Fetch)
	o.Lines, o.From, o.Group, o.Split = int(s.Lines), s.From, s.Group, s.Split
	o.Times, o.Pin, o.Numbers, o.PictureLines = s.Times, s.Pin, s.Numbers, int(s.Pictures)
	o.Effects, o.Edges, o.Scrollbar = s.Effects, s.Edges, s.Scrollbar
	return o
}

// skips returns the files that the menu leaves out.
func (s *settings) skips() walk.Skip {
	out := walk.Default
	for skip, shown := range map[walk.Skip]bool{walk.Hidden: s.Hidden, walk.Ignored: s.Ignored, generated: s.Generated} {
		if out |= skip; shown {
			out &^= skip
		}
	}
	return out
}

// generated are the files that a program wrote, as .gitattributes or their first lines say.
const generated = walk.Attributes | walk.Generated

// apply has the program be as its settings say, once they've changed.
func (m *model) apply() {
	s, was := &m.set, m.shown
	m.shown = m.set
	if s.Theme != was.Theme {
		t := themes[s.Theme]
		m.theme = theme.New(t.tint, t.profile)
		m.ui.SetTheme(m.theme)
	}
	if s.Look != was.Look {
		looks[s.Look].set(m.prompt, m.chat)
	}
	if s.skips() != was.skips() {
		m.prompt.Sources(m.sources()...)
	}
	m.props.Align(s.Labels.position(), s.Controls.position())
	m.chat.SetOptions(s.options())
}

// change changes a setting with a key, and says what it is now.
func (m *model) change(fn func(s *settings) string) func() tea.Cmd {
	return func() tea.Cmd {
		said := fn(&m.set)
		m.apply()
		m.props.Load()
		return m.tell(said)
	}
}

// next returns the one of all that comes after v.
func next[T comparable](all []T, v T) T { return all[(slices.Index(all, v)+1)%len(all)] }

func onOff(on bool) string {
	if on {
		return " on"
	}
	return " off"
}

// side is where the labels or the controls of the settings are in their column.
type side int

func sides() []side { return []side{0, 1, 2} }

func (s side) String() string { return [...]string{"left", "center", "right"}[s] }

func (s side) position() lipgloss.Position {
	return [...]lipgloss.Position{lipgloss.Left, lipgloss.Center, lipgloss.Right}[s]
}

// one returns a control that goes through values.
func one[T comparable](name func(T) string, values ...T) *control.Choice[T] {
	opts := make([]control.Option[T], len(values))
	for i, v := range values {
		opts[i] = control.Option[T]{Value: v, Label: name(v)}
	}
	return control.NewChoice(opts...).Look(control.Cycle)
}

// named returns a control for the index of a name.
func named(n int, name func(i int) string) *control.Choice[int] {
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	return one(name, all...)
}

// lines returns a control for how many lines something has.
func lines(least, most float64) *control.Slider {
	return control.NewSlider().ShowValue(true).Min(least).Max(most).Format(func(v float64) string { return strconv.Itoa(int(v)) })
}

func text[T fmt.Stringer](v T) string { return v.String() }

// newSettings makes the panel of the settings, which take effect as they're changed.
func (m *model) newSettings() {
	s, d := &m.set, defaultSettings()
	toggle := func() *control.Toggle { return control.NewSwitch("") }
	kind := func() *control.Choice[int] {
		return one(func(d int) string {
			if d == same {
				return "as others"
			}
			return chat.Details()[d].String()
		}, same, int(chat.Hidden), int(chat.Brief), int(chat.Preview), int(chat.Full))
	}
	detail := func() *control.Choice[chat.Detail] { return one(text, chat.Details()...) }
	m.props = props.New(
		props.Category("Tools",
			props.Setting("tools", "Detail", detail()).Bind(&s.Tools).Default(d.Tools).
				Help("How much shows of each call of a tool."),
			props.Setting("commands", "Commands", kind()).Bind(&s.Commands).Default(d.Commands).
				Help("How much shows of the commands it runs."),
			props.Setting("lookups", "Lookups", kind()).Bind(&s.Lookups).Default(d.Lookups).
				Help("How much shows of what it reads and searches."),
			props.Setting("diffs", "Changes", detail()).Bind(&s.Diffs).Default(d.Diffs).
				Help("How much shows of what it changes in a file."),
			props.Setting("thoughts", "Thinking", detail()).Bind(&s.Thoughts).Default(d.Thoughts).
				Help("How much shows of what it thinks."),
			props.Setting("lines", "Preview size", lines(1, 40)).Bind(&s.Lines).Default(d.Lines).
				Help("How many lines a preview has."),
			props.Setting("from", "Preview shows", one(func(e chat.End) string {
				return [...]string{"best lines", "first lines", "last lines"}[e]
			}, chat.Either, chat.Head, chat.Tail)).Bind(&s.From).Default(d.From).
				Help("Which lines of the output a preview has. The best are a command's last and a file's first."),
			props.Setting("group", "Group", one(text, chat.Apart, chat.Lookups, chat.Together)).Bind(&s.Group).Default(d.Group).
				Help("Which calls in a row become one line."),
			props.Setting("split", "Two sides", one(text, chat.Auto, chat.Never, chat.Always)).Bind(&s.Split).Default(d.Split).
				Help("The old and the new text of a change beside each other."),
		),
		props.Category("Looks",
			props.Setting("theme", "Theme", named(len(themes), func(i int) string { return themes[i].name })).Bind(&s.Theme).Default(d.Theme).
				Help("The colors of everything."),
			props.Setting("look", "Look", named(len(looks), func(i int) string { return looks[i].name })).Bind(&s.Look).Default(d.Look).
				Help("How messages and the composer are drawn."),
			props.Setting("effects", "Motion", one(text, chat.Still, chat.Calm, chat.Lively)).Bind(&s.Effects).Default(d.Effects).
				Help("How much moves."),
			props.Setting("edges", "Fade edges", toggle()).Bind(&s.Edges).Default(d.Edges).
				Help("Text fades out where it scrolls away."),
			props.Setting("pin", "Pin question", toggle()).Bind(&s.Pin).Default(d.Pin).
				Help("Your question stays at the top while you read the answer."),
			props.Setting("pictures", "Pictures", lines(0, 30)).Bind(&s.Pictures).Default(d.Pictures).
				Help("How many lines a picture takes. With 0, only its name shows."),
			props.Setting("numbers", "Line numbers", toggle()).Bind(&s.Numbers).Default(d.Numbers).
				Help("The number of each line beside code."),
			props.Setting("times", "Times", toggle()).Bind(&s.Times).Default(d.Times).
				Help("When messages were sent, and how long calls took."),
			props.Setting("scrollbar", "Scrollbar", toggle()).Bind(&s.Scrollbar).Default(d.Scrollbar).
				Help("A scrollbar beside the conversation."),
			props.Setting("wide", "Full width", toggle()).Bind(&s.Wide).Default(d.Wide).
				Help("The conversation takes all of a wide screen."),
		),
		props.Category("Files after @",
			props.Setting("hidden", "Hidden", toggle()).Bind(&s.Hidden).Default(d.Hidden).
				Help("Suggest files whose name starts with a dot."),
			props.Setting("ignored", "Ignored", toggle()).Bind(&s.Ignored).Default(d.Ignored).
				Help("Suggest files that .gitignore leaves out."),
			props.Setting("generated", "Generated", toggle()).Bind(&s.Generated).Default(d.Generated).
				Help("Suggest files that a program wrote."),
		),
		props.Category("This panel",
			props.Setting("labels", "Names", one(text, sides()...)).Bind(&s.Labels).Default(d.Labels).
				Help("Where the names of the settings are in their column."),
			props.Setting("controls", "Values", one(text, sides()...)).Bind(&s.Controls).Default(d.Controls).
				Help("Where the values of the settings are in their column."),
		),
	).Look(props.Grid).ShowKeys(false).FocusFrom(&m.focus).
		OnChange(func(props.ChangeMsg) tea.Cmd { m.apply(); return nil })
	m.panel = sheet.New("Settings").Modal(false).Start(panelStart).Limits(34, 60).Focus(&m.focus).OnDismiss(func(overlay.Reason) bool {
		m.prompt.Focus()
		return true
	})
}

// settings opens the panel, or closes it.
func (m *model) settings() tea.Cmd {
	if m.panel.IsOpen() {
		return m.panel.Close()
	}
	return tea.Batch(m.panel.Open(), m.props.Focus())
}

// pickTheme is for /theme.
func (m *model) pickTheme(name string) error {
	i := slices.Index(themeNames(), name)
	if i < 0 {
		return fmt.Errorf("no such theme: there's %s", strings.Join(themeNames(), ", "))
	}
	m.set.Theme = i
	m.apply()
	m.props.Load()
	return nil
}

func themeNames() []string {
	out := make([]string, len(themes))
	for i := range themes {
		out[i] = themes[i].name
	}
	return out
}

// suggest returns what a key does that has the menu suggest some files, or leave them out. An
// open menu changes at once.
func (m *model) suggest(name string, of func(s *settings) *bool) func() tea.Cmd {
	change := m.change(func(s *settings) string {
		on := of(s)
		*on = !*on
		return name + " files" + onOff(*on)
	})
	return func() tea.Cmd { return tea.Batch(change(), m.prompt.Suggest(m.ui.Frame())) }
}

// panelWidth returns how much of the screen the settings take.
func (m *model) panelWidth() int {
	switch n := m.panel.Size(); {
	case !m.panel.IsOpen():
		return 0
	case n > 0:
		return n
	}
	return panelStart
}

// beside puts the settings at the side of the page.
func (m *model) beside(page bloom.Child) bloom.Child {
	return m.panel.Attach(page, m.props)
}
