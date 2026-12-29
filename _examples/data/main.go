// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command data is a tour of the structured data explorer, with a tab for each of
// a few files: YAML, JSON, and JSON Lines. To look through files of your own, run
// it with their names:
//
//		go run ./data ~/.docker/config.json compose.yaml
//
//	  - Objects and arrays fold, with a click, space, or the arrows.
//	  - The filter finds values by a path or a condition, such as
//	    ".services[] | select(.replicas > 1)", or by their text.
//	  - The path of the value under the cursor is at the bottom. A click on a part
//	    of it goes there.
//
// The line at the bottom shows the keys that work now, listed by the help petal.
//
// Keys: tab and shift+tab switch files. The arrows (or h, j, k and l) move and
// fold, space folds, and L and H fold everything inside a value. / opens the
// filter, y copies the path, and Y the value. s switches between JSON and YAML, g
// turns the guides on and off, and q quits.
package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/data"
	"bloomfx.dev/petals/content/data/yaml"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

//go:embed files
var files embed.FS

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Next, Prev, Syntax, Guides, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Next:   key.New("app.next", "next file", "tab"),
		Prev:   key.New("app.prev", "previous file", "shift+tab").WithSecondary(),
		Syntax: key.New("app.syntax", "json/yaml", "s"),
		Guides: key.New("app.guides", "guides", "g").WithSecondary(),
		Quit:   key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// file is an open file, with an explorer of its own, which keeps its place while
// another file shows.
type file struct {
	name     string
	explorer *data.Model
	syntax   data.Syntax
}

// open reads b, the content of the file called name.
func open(name string, b []byte) (*file, error) {
	f := &file{name: name}
	parse := data.ParseJSON
	if ext := filepath.Ext(name); ext == ".yaml" || ext == ".yml" {
		parse, f.syntax = yaml.Parse, data.YAML
	}
	docs, err := parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	f.explorer = data.New(docs...).Syntax(f.syntax).Boxed(true).Title(name).Info(size(len(b))).
		OnCopy(func(text string) tea.Cmd {
			return tea.Batch(tea.SetClipboard(text), func() tea.Msg { return clip.Write(text) })
		})
	switch {
	case len(docs) == 1:
		f.explorer.ExpandTo(2)
	case f.syntax == data.JSON:
		f.explorer.ExpandTo(0) // one line for each, as in the file
	}
	return f, nil
}

func size(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1000)
}

// load opens the files called names, or without any, the ones that come with the
// example.
func load(names []string) ([]*file, error) {
	read := os.ReadFile
	if len(names) == 0 {
		names = []string{"files/services.json", "files/deploy.yaml", "files/events.jsonl"}
		read = files.ReadFile
	}
	var (
		out  []*file
		errs []error
	)
	for _, name := range names {
		b, err := read(name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		f, err := open(filepath.Base(name), b)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, f)
	}
	return out, errors.Join(errs...)
}

type model struct {
	ui     *bloom.Root
	keys   keys
	files  []*file
	tabs   *nav.Tabs[int]
	guides bool
	bar    *help.Bar
}

func newModel(fs []*file) *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{keys: defaultKeys(), files: fs, guides: true}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithTooltips(bloom.Tooltips{}))
	tabs := make([]nav.Tab[int], len(fs))
	for i, f := range fs {
		tabs[i] = nav.Tab[int]{Value: i, Label: f.name}
	}
	m.tabs = nav.NewTabs(tabs...).OnChange(func(nav.TabMsg[int]) tea.Cmd { return nil })
	m.bar = help.NewBar(m.ui)
	return m
}

// file returns the file that shows.
func (m *model) file() *file {
	i, _ := m.tabs.Value()
	return m.files[i]
}

func (m *model) handlers() []key.Handler {
	// While the filter is typed into, it takes the letters.
	return []key.Handler{
		key.Do(m.keys.Next, func() tea.Cmd { return m.tabs.Next() }),
		key.Do(m.keys.Prev, func() tea.Cmd { return m.tabs.Prev() }),
		key.Do(m.keys.Syntax, func() tea.Cmd {
			f := m.file()
			f.syntax = data.JSON + data.YAML - f.syntax
			f.explorer.Syntax(f.syntax)
			return nil
		}),
		key.Do(m.keys.Guides, func() tea.Cmd {
			m.guides = !m.guides
			for _, f := range m.files {
				f.explorer.Guides(m.guides)
			}
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	paste, _ := m.file().explorer.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, paste)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	return bloom.Column(
		bloom.Auto(m.tabs),
		bloom.Fill(m.file().explorer),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Keys(m.handlers()...)
}

func main() {
	fs, err := load(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
		os.Exit(1)
	}
	if _, err = tea.NewProgram(newModel(fs)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
