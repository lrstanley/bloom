// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command gallery shows real pictures with the picture petal. The terminal draws
// them with Kitty graphics, iTerm2 images or Sixel, if it can, and otherwise
// they're drawn with half blocks. It downloads them, about 1.6 MB in all, from The
// Met and NASA, so it needs a network connection.
//
//   - The wall is a grid of thumbnails. Enter, or a double click, opens one over
//     the dimmed wall. There, the wheel zooms around the pointer, dragging moves
//     the picture, and the arrows go on to the next one once there's no more of
//     it to see.
//   - The article has figures between its paragraphs. Each is downloaded once it's
//     scrolled into sight.
//   - r tries again to get the pictures that couldn't be downloaded.
//
// The terminal's own pixels are out of reach of effects, so the wall's pictures
// stay bright behind an open one. b draws them all with half blocks instead, which
// dim along with the rest.
//
// Keys: tab switches between the wall and the article, and q quits.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/media/picture"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// paragraphs go between the article's figures.
var paragraphs = []string{
	"Pictures in a layout are nodes like any other. The layout gives each one its room, and the terminal " +
		"draws the picture there, if it can. Everywhere else, half blocks do.",
	"As a figure reaches the edge of the page, it's cut off a row at a time, like the text around it. The " +
		"terminal has the picture already, so scrolling sends only where it is now.",
	"None of the figures is downloaded before it's in sight. Until then, its title holds its place.",
	"A figure is as wide as the page, unless that makes it too tall to see at once. Make the window " +
		"narrower to see them shrink.",
}

const articleID bloom.ID = "article"

type page int

const (
	pageWall page = iota
	pageArticle
)

type keys struct {
	Page, HalfBlocks, Retry, Quit, Exit key.Binding
	Close, Next, Previous               key.Binding
	Up, Down                            key.Binding
}

func defaultKeys() keys {
	return keys{
		Page:       key.New("app.page", "wall/article", "tab"),
		HalfBlocks: key.New("app.half-blocks", "half blocks", "b"),
		Retry:      key.New("app.retry", "try again", "r"),
		Quit:       key.New("app.quit", "quit", "q"),
		Exit:       key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
		Close:      key.New("app.close", "close", "esc"),
		Next:       key.New("app.next", "next", "right", "n").WithHidden(),
		Previous:   key.New("app.previous", "previous", "left", "p").WithHidden(),
		Up:         key.New("app.up", "scroll", "up", "k").WithHelp("↑/↓"),
		Down:       key.New("app.down", "scroll down", "down", "j").WithSecondary(),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui   *bloom.Root
	keys keys
	bar  *help.Bar
	tabs *nav.Tabs[page]

	loader  *picture.Loader
	wall    *picture.Thumbnails
	viewer  *picture.Viewer
	figures []*picture.Picture
	photos  []*picture.Picture

	open   anim.Presence // of the picture over the wall
	shown  int
	scroll int
	blocks bool
	w, h   int
}

// newModel returns the gallery, which gets its pictures from fetch.
func newModel(fetch fetchFunc) *model {
	fetch = once(fetch)
	m := &model{
		keys:   defaultKeys(),
		loader: picture.NewLoader(nil),
		viewer: picture.NewViewer(nil),
		open:   anim.NewPresence(anim.Duration(140 * time.Millisecond)),
	}
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	load := func(w work, caption string) *picture.Picture {
		return m.loader.Load(w.read(fetch)).Pixels(w.size.X, w.size.Y).Alt(w.title).Caption(caption)
	}
	for _, w := range works {
		m.photos = append(m.photos, load(w, w.title))
	}
	for _, i := range []int{0, 6, 1, 7} {
		m.figures = append(m.figures, load(works[i], works[i].String()).Max(0, 22))
	}
	m.wall = picture.NewThumbnails(m.photos...).Tile(26, 8).OnOpen(func(msg picture.OpenMsg) tea.Cmd {
		m.show(msg.Index)
		return m.open.Show()
	})
	m.wall.Focus()
	m.viewer.Focus()
	m.tabs = nav.NewTabs(nav.Tab[page]{Value: pageWall, Label: "Wall"}, nav.Tab[page]{Value: pageArticle, Label: "Article"})
	m.bar = help.NewBar(m.ui)
	return m
}

// Init asks how the terminal draws pictures, so that they have their right size
// from the start.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tea.RequestImageSupport) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.w, m.h = size.Width, size.Height
	}
	load, _ := m.loader.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, load, anim.Update(msg, &m.open))
}

// show shows a work in the viewer, going round at the ends.
func (m *model) show(i int) {
	m.shown = (i + len(works)) % len(works)
	m.wall.Select(m.shown)
	m.viewer.Show(m.photos[m.shown])
}

// useHalfBlocks draws every picture with half blocks, or with what the terminal has.
func (m *model) useHalfBlocks(use bool) {
	m.blocks = use
	for _, p := range slices.Concat(m.photos, m.figures) {
		p.HalfBlocks(use)
	}
}

// failed returns the pictures that couldn't be downloaded.
func (m *model) failed() []*picture.Picture {
	var failed []*picture.Picture
	for _, p := range slices.Concat(m.photos, m.figures) {
		if p.Err() != nil {
			failed = append(failed, p)
		}
	}
	return failed
}

// retryKey is the key to try again, while there's something to try. The open picture
// has it too, since it keeps keys from the wall.
func (m *model) retryKey() key.Handler {
	return key.Do(m.keys.Retry, m.retry).When(func() bool { return len(m.failed()) > 0 })
}

// retry downloads the pictures that failed again, once they're in sight.
func (m *model) retry() tea.Cmd {
	for _, p := range m.failed() {
		p.Reload()
	}
	return nil
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.AltScreen = true
	v.WindowTitle = "gallery"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	var body bloom.Child = m.wall
	if p, _ := m.tabs.Value(); p == pageArticle {
		body = m.article(t)
	}
	header := bloom.Row(
		bloom.Fill(m.tabs),
		bloom.Auto(bloom.Text(m.method()).Style(t.Muted()).Truncate()),
		bloom.Fixed(1, nil),
	)
	screen := bloom.Overlay(
		bloom.Column(bloom.Fixed(1, header), bloom.Fixed(1, nil), bloom.Fill(body), bloom.Fixed(1, m.bar)),
		m.lightbox(t),
	)
	return bloom.Box(t.Fill(), screen).Keys(
		key.Do(m.keys.Page, m.tabs.Next),
		key.Do(m.keys.HalfBlocks, func() tea.Cmd { m.useHalfBlocks(!m.blocks); return nil }),
		m.retryKey(),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

// method says how the pictures are drawn.
func (m *model) method() string {
	s := m.ui.ImageSupport()
	switch {
	case m.blocks, s.Protocol == tea.ImageProtocolHalfBlocks:
		return "drawn with half blocks"
	case s.Protocol == tea.ImageProtocolAuto:
		return "asking the terminal…"
	}
	return fmt.Sprintf("drawn with %s, in cells of %d×%d pixels", s.Protocol, s.CellWidth, s.CellHeight)
}

// lightbox is the open picture, over the rest of the screen.
func (m *model) lightbox(t *style.Theme) bloom.LayerNode {
	raised := t.On(style.Raised)
	step := func(d int) func() tea.Cmd {
		return func() tea.Cmd { m.show(m.shown + d); return nil }
	}
	w := works[m.shown]
	text := bloom.Row(
		bloom.Fill(bloom.Text(w.String()).Style(raised.Text()).Truncate()),
		bloom.Auto(bloom.Text(fmt.Sprintf("%d of %d", m.shown+1, len(works))).Style(raised.Muted()).NoWrap()),
	).Gap(2)
	return bloom.Layer(bloom.Box(raised.Box(style.Idle).Padding(0, 1), bloom.Column(
		bloom.Fill(m.viewer),
		bloom.Fixed(1, nil),
		bloom.Fixed(1, text),
	)).Theme(raised)).
		Size(max(m.w*4/5, 24), max(m.h*7/8, 8)).
		Modal().
		Backdrop(fx.Dim{Amount: 0.6}).
		Presence(m.open, fx.Fade{}).
		On(on.ClickOutside(m.open.Hide)).
		Keys(
			key.Do(m.keys.Previous, step(-1)),
			key.Do(m.keys.Next, step(1)),
			m.retryKey(),
			key.Do(m.keys.Close, m.open.Hide),
		)
}

// article is text with figures, in a scroll.
func (m *model) article(t *style.Theme) bloom.Child {
	parts := []bloom.Child{bloom.Text("Pictures in a page").Style(t.Heading())}
	for i, p := range paragraphs {
		parts = append(parts, bloom.Text(p), m.figures[i])
	}
	by := func(d int) func() tea.Cmd { return func() tea.Cmd { return m.scrollBy(d) } }
	scroll := bloom.Scroll(bloom.Column(parts...).Gap(1).ID(articleID.Sub("content")), m.scroll).ID(articleID).
		On(on.Scroll(func(_, dy int) tea.Cmd { return m.scrollBy(3 * dy) }))
	return bloom.Row(
		bloom.Space(),
		bloom.Fixed(min(m.w-6, 72), scroll),
		bloom.Fixed(1, bloom.ScrollbarOf(articleID).OnScroll(func(at int) tea.Cmd { m.scroll = at; return nil })),
		bloom.Space(),
	).Gap(1).Keys(key.Do(m.keys.Up, by(-2)), key.Do(m.keys.Down, by(2)))
}

// scrollBy scrolls the article, no further than its end in the last frame.
func (m *model) scrollBy(d int) tea.Cmd {
	f := m.ui.Frame()
	view, _ := f.Rect(articleID)
	content, _ := f.Rect(articleID.Sub("content"))
	m.scroll = min(max(m.scroll+d, 0), max(content.Dy()-view.Dy(), 0))
	return nil
}

func main() {
	p := tea.NewProgram(newModel(download), tea.WithFilter(bloom.ThrottleMouse(15*time.Millisecond)))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
		os.Exit(1)
	}
}
