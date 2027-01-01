// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command finder finds files with the finder petal, and prints those that were picked.
//
//	go run ./finder
//	go run ./finder ~/code
//	vim $(go run ./finder -inline ~/code)
//
// Without a directory, it finds the files of a project in memory. They show as they're read,
// and the one under the cursor is previewed.
//
// With -inline, it takes only a few lines below the shell's prompt, rather than the whole
// screen. With -reverse, the query is at the bottom, and ctrl+r turns it around.
//
// Keys: typing finds, the arrows move, tab marks, enter picks, ctrl+o hides the preview, and
// esc leaves.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/highlight"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	turn = key.Register(key.New("app.reverse", "turn around", "ctrl+r"))
	quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority().WithHidden())
)

const (
	// inlineRows is how many files show with -inline.
	inlineRows = 6
	// previewMost is how many bytes of a file are read.
	previewMost = 128 << 10
)

type model struct {
	ui      *bloom.Root
	fsys    fs.FS
	finder  *finder.Model
	inline  bool
	reverse bool
	done    bool // draw nothing more, so that -inline leaves nothing behind
	picked  []finder.Item
}

func newModel(fsys fs.FS, inline, reverse bool) *model {
	m := &model{fsys: fsys, inline: inline, reverse: reverse}
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.finder = finder.New().Multiple(true).Reverse(reverse).Placeholder("Find a file")
	if inline {
		m.finder.Inline(inlineRows)
		return m
	}
	color := highlight.New(t)
	m.finder.Boxed(true).Title("Find file").Footer(help.NewBar(m.ui)).
		Preview(func(_ context.Context, it finder.Item) (finder.Preview, error) {
			f, err := fsys.Open(it.Text)
			if err != nil {
				return finder.Preview{}, err
			}
			defer f.Close()
			text, err := io.ReadAll(io.LimitReader(f, previewMost))
			// Styles that are in the file could hide some of it, so show them instead.
			shows := strings.ReplaceAll(string(text), "\x1b", "␛")
			return finder.Preview{Detail: it.Detail, Text: color(it.Text, shows), Numbers: true}, err
		})
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.finder.Load(m.walk)) }

// walk sends the files below the directory. It passes over those that can't be read.
func (m *model) walk(ctx context.Context, send func(...finder.Item)) error {
	return fs.WalkDir(m.fsys, ".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil && path == ".":
			return err
		case err != nil:
			return fs.SkipDir
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case !d.Type().IsRegular():
			return nil
		}
		it := finder.Item{Text: path}
		if info, infoErr := d.Info(); infoErr == nil {
			it.Detail = feedback.Bytes(float64(info.Size()))
		}
		send(it)
		return nil
	})
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case finder.PickMsg:
		m.picked = msg.Items
		cmd = m.leave()
		return m, cmd
	case finder.CancelMsg:
		cmd = m.leave()
		return m, cmd
	}
	more, _ := m.finder.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, more)
}

func (m *model) leave() tea.Cmd {
	m.finder.Stop()
	m.done = true
	return tea.Quit
}

func (m *model) View() tea.View {
	if !m.inline {
		v := m.ui.View(m.layout())
		v.WindowTitle = "finder"
		return v
	}
	if m.done {
		return tea.NewView("")
	}
	// As tall as the finder, and without the alternate screen.
	return m.ui.ViewSize(m.ui.Size().W, 0, m.layout())
}

func (m *model) layout() bloom.Child {
	return bloom.Column(bloom.Fill(m.finder)).Keys(
		key.Do(turn, func() tea.Cmd {
			m.reverse = !m.reverse
			m.finder.Reverse(m.reverse)
			return nil
		}),
		key.Do(quit, m.leave),
	)
}

func main() {
	inline := flag.Bool("inline", false, "take only a few lines, rather than the whole screen")
	reverse := flag.Bool("reverse", false, "put the query at the bottom")
	flag.Parse()
	fsys, dir := project(), flag.Arg(0)
	if dir != "" {
		fsys = os.DirFS(dir)
	}
	m := newModel(fsys, *inline, *reverse)
	// Standard output is for what's picked, for other programs to read.
	if _, err := tea.NewProgram(m, tea.WithOutput(os.Stderr)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, it := range m.picked {
		fmt.Println(filepath.Join(dir, it.Text))
	}
}
