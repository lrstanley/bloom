// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command tree is a tour of the tree petal, in four trees:
//
//   - A project's files, with square guides. Some of the directories are
//     read only once they're opened. One of them fails the first time, and r
//     reads it again.
//   - The same files, with rounded guides. Files can be marked at any depth,
//     and a collapsed directory shows how many are marked inside it. A drag,
//     or alt and an arrow, moves files.
//   - Servers by region, with arrows only. Each has a status icon in a tone.
//   - An API's files, with only the indent. Typing after / filters them, and
//     keeps the ancestors of each match open.
//
// In each of them, the branches that the top row is in stay above it.
//
// Every tree shares the model's focus, so tab and a click move between them,
// and Root.Update routes keys to the focused one. The line at the bottom
// shows what the trees did last and the keys that work now, listed by the
// help petal.
//
// Keys: tab and shift+tab move the focus. The arrows (or h, j, k, and l)
// move, expand, and collapse, space marks, and alt and an arrow moves a
// file. / filters, enter applies the filter, and esc clears it. r reads a
// directory again, z changes the density, and q quits. A click on an arrow
// expands, a drag moves, and the wheel scrolls.
package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Density, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Density: key.New("app.density", "density", "z"),
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// readDelay is how long reading a directory takes.
const readDelay = 900 * time.Millisecond

// readMsg says that a directory of a tree has been read. It arrives
// after readDelay.
type readMsg struct {
	tree *tree.Model
	key  string
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	files, marks, servers, api *tree.Model
	trees                      []*tree.Model
	// roots holds the root node of each tree. The program owns the nodes: it
	// reads directories into them, and moves the nodes that are dropped.
	roots map[*tree.Model]*node
	tries map[string]int // how many times each directory was read, by tree and key
	bar   *help.Bar
	last  string

	comfortable bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{
		theme: t, keys: defaultKeys(), roots: map[*tree.Model]*node{}, tries: map[string]int{},
		last: "→ opens · r reads again · drag or alt+arrows move",
	}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)

	m.files = m.newTree("files", project(), tree.Square, tree.Bar).Title("Guides · read later").
		OnLoad(func(e tree.Event) tea.Cmd {
			m.last = "files: reading " + e.Item.Text
			return m.read(m.files, e.Key)
		})
	m.files.SetExpanded("bloom", true).SetExpanded("bloom/layer", true)

	m.marks = m.newTree("marks", project(), tree.Rounded, tree.Bar).Title("Rounded · marks · drag").
		Selection(tree.SelectMultiple).Movable(true).
		OnLoad(func(e tree.Event) tea.Cmd { return m.read(m.marks, e.Key) }).
		OnDrop(func(msg tree.DropMsg) tea.Cmd {
			m.roots[m.marks].move(msg.Keys, msg.Parent, msg.Before)
			m.marks.SetSource(m.roots[m.marks].items())
			// Reveal moves the cursor to what was moved, even if it went
			// into a collapsed branch.
			m.marks.Reveal(msg.Keys[0])
			to := msg.Parent
			if to == "" {
				to = "the top"
			}
			m.last = fmt.Sprintf("marks: moved %d into %s", len(msg.Keys), to)
			return nil
		})
	m.marks.SetExpanded("bloom", true)
	m.marks.SetSelected("bloom/layer/stack.go", "bloom/go.mod", "README.md")

	m.servers = m.newTree("servers", servers(), tree.ArrowsOnly, tree.Arrow).Title("Arrows only")
	m.servers.SetExpanded("production", true).SetExpanded("production/eu-west", true)

	m.api = m.newTree("api", api(), tree.IndentOnly, tree.Bar).Title("Indent · filter").
		NoMatch("No files match")
	m.api.Filter("gen")

	m.bar = help.NewBar(m.ui)
	m.files.Focus()
	return m
}

// newTree returns a tree of root's nodes with ID name, drawn with guides in
// look. It shares the model's focus, and the status line shows what it did.
func (m *model) newTree(name string, root *node, guides tree.Guides, look tree.Look) *tree.Model {
	t := tree.New(root.items()).SetID(bloom.ID(name)).FocusFrom(&m.focus).
		Guides(guides).Look(look).Boxed(true).Sticky(true).
		OnActivate(func(e tree.Event) tea.Cmd {
			m.last = name + ": opened " + e.Item.Text
			return nil
		}).
		OnSelect(func(msg tree.SelectMsg) tea.Cmd {
			m.last = fmt.Sprintf("%s: %d marked", name, len(msg.Keys))
			return nil
		})
	m.roots[t] = root
	m.trees = append(m.trees, t)
	return t
}

// read reads the directory with key k of t, which takes readDelay. Update
// handles the result, and makes the first read of vendor/ fail.
func (m *model) read(t *tree.Model, k string) tea.Cmd {
	return tea.Tick(readDelay, func(time.Time) tea.Msg { return readMsg{tree: t, key: k} })
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case readMsg:
		try := string(msg.tree.ID()) + ":" + msg.key
		m.tries[try]++
		root := m.roots[msg.tree]
		if msg.key == "bloom/vendor" && m.tries[try] == 1 {
			msg.tree.Loaded(msg.key, errors.New("permission denied"))
			m.last = "vendor/ couldn't be read: r tries again"
			return m, cmd
		}
		root.find(msg.key).readDir()
		msg.tree.SetSource(root.items()).Loaded(msg.key, nil)
		return m, cmd
	}
	// Pass everything else to the trees, for the frames of their spinners
	// and text pasted into a filter.
	for _, t := range m.trees {
		if tcmd, used := t.Update(msg, m.ui.Frame()); used {
			cmd = tea.Batch(cmd, tcmd)
		}
	}
	return m, cmd
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "tree"
	return v
}

// toggleDensity switches between packed rows and rows with space
// between them.
func (m *model) toggleDensity() tea.Cmd {
	m.comfortable = !m.comfortable
	density := tree.Compact
	if m.comfortable {
		density = tree.Comfortable
	}
	for _, t := range m.trees {
		t.Density(density)
	}
	return nil
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)
	body := bloom.Box(panel.Fill().Padding(1, 2), bloom.Column(
		bloom.Fill(bloom.Row(bloom.Fill(m.files), bloom.Fill(m.marks)).Gap(2)),
		bloom.Fill(bloom.Row(bloom.Fill(m.servers), bloom.Fill(m.api)).Gap(2)),
	).Gap(1)).Theme(panel)
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(bloom.Fill(body), bloom.Fixed(1, footer))).ID("app").Keys(
		key.Do(m.keys.Density, m.toggleDensity),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// node is a node of a tree that the program owns. It is a file, a directory
// whose children are known, a directory that hasn't been read yet, or a
// group of servers.
type node struct {
	key, text, detail, hint, icon string
	tone                          style.Tone
	kids                          []*node
	unread                        []*node // what a read will find, or nil if there is nothing to read
}

// items returns n's children as items for the tree petal.
func (n *node) items() tree.Items {
	out := make(tree.Items, len(n.kids))
	for i, k := range n.kids {
		out[i] = tree.Item{
			Key: k.key, Text: k.text, Detail: k.detail, Hint: k.hint, Icon: k.icon, Tone: k.tone,
			Lazy: k.unread != nil,
		}
		if len(k.kids) > 0 {
			out[i].Children = k.items()
		}
	}
	return out
}

// readDir reads a directory, which makes what it holds its children. It does
// nothing if n is nil or was already read.
func (n *node) readDir() {
	if n != nil && n.unread != nil {
		n.kids, n.unread = n.unread, nil
	}
}

// find returns the node with key k under n, or nil.
func (n *node) find(k string) *node {
	for _, c := range n.kids {
		if c.key == k {
			return c
		}
		if f := c.find(k); f != nil {
			return f
		}
	}
	return nil
}

// take removes the nodes with keys ks from anywhere under n, and
// returns them.
func (n *node) take(ks []string) []*node {
	var out []*node
	n.kids = slices.DeleteFunc(n.kids, func(c *node) bool {
		if slices.Contains(ks, c.key) {
			out = append(out, c)
			return true
		}
		return false
	})
	for _, c := range n.kids {
		out = append(out, c.take(ks)...)
	}
	return out
}

// move moves the nodes with keys ks into the node with key parent, or to the
// top level if parent is empty. They go before the node with key before, or
// last if there is no such node. If the parent isn't there, nothing moves.
func (n *node) move(ks []string, parent, before string) {
	to := n
	if parent != "" {
		// Find the parent before taking the nodes out of the tree. If it
		// isn't there, they stay where they are.
		if to = n.find(parent); to == nil {
			return
		}
		to.readDir() // read the directory first, so that its other files aren't lost
	}
	moved := n.take(ks)
	at := len(to.kids)
	if i := slices.IndexFunc(to.kids, func(c *node) bool { return c.key == before }); i >= 0 {
		at = i
	}
	to.kids = slices.Insert(to.kids, at, moved...)
}

// dir returns a directory that holds kids. If later is set, it is read only
// once it's opened.
func dir(name string, later bool, kids ...*node) *node {
	n := &node{key: name, text: name + "/"}
	if later {
		n.unread = append([]*node{}, kids...)
	} else {
		n.kids = kids
	}
	return n
}

// keyed sets the key of every node under n to prefix followed by the
// node's path.
func (n *node) keyed(prefix string) *node {
	for _, k := range slices.Concat(n.kids, n.unread) {
		k.key = prefix + k.key
		k.keyed(k.key + "/")
	}
	return n
}

func file(name, size string) *node { return &node{key: name, text: name, hint: size} }

// project returns a Go project's files. Some of the directories are read
// only once they're opened.
func project() *node {
	return (&node{kids: []*node{
		dir("bloom", false,
			dir("layer", false, file("layer.go", "4.1K"), file("stack.go", "2.0K")),
			dir("focus", true, file("focus.go", "3.3K"), file("scope.go", "1.8K")),
			dir("cmd", true, dir("bloom", true, file("main.go", "0.6K")), file("gen.go", "1.1K")),
			dir("vendor", true, file("modules.txt", "0.2K")),
			file("go.mod", "0.4K"),
		),
		file("README.md", "6.0K"),
	}}).keyed("")
}

// servers returns servers grouped by environment and region, each with
// its status.
func servers() *node {
	type status struct {
		icon string
		tone style.Tone
	}
	up, warn, down := status{"●", style.Success}, status{"▲", style.Warning}, status{"✗", style.Danger}
	server := func(name string, st status, hint string) *node {
		return &node{key: name, text: name, icon: st.icon, tone: st.tone, hint: hint}
	}
	group := func(name string, kids ...*node) *node {
		n := dir(name, false, kids...)
		n.text, n.detail = name, fmt.Sprintf("(%d)", len(kids))
		return n
	}
	return (&node{kids: []*node{
		group("production",
			group("eu-west", server("api-1", up, "12ms"), server("api-2", warn, "340ms"), server("worker-1", up, "")),
			group("us-east", server("api-3", up, "9ms"), server("api-4", up, "11ms"), server("worker-2", down, "")),
		),
		group("staging", server("api-s1", up, "20ms"), server("api-s2", up, "18ms")),
	}}).keyed("")
}

// api returns an API's files, used to show the filter.
func api() *node {
	return (&node{kids: []*node{
		dir("api", false, file("gen.go", "1.2K"),
			dir("handlers", false, file("generate.go", "5.5K"), file("users.go", "2.9K")),
			file("server.go", "4.0K")),
		dir("docs", false, file("gen-notes.md", "0.9K"), file("intro.md", "2.2K")),
		file("go.mod", "0.3K"),
	}}).keyed("")
}
