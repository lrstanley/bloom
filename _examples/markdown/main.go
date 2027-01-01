// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command markdown reads a manual of two pages, with the contents of the page apart from
// its text:
//
//   - In a wide window, they're in the program's own sidebar, under the list of pages.
//   - In a narrow one, they're in a popover, which closes with the pick.
//
// It's the same widget in both, so the section that's being read stays marked. The
// breadcrumbs at the top follow it too, and go to another page or section. A link to the
// other page opens it at the right section.
//
// Keys: the arrows scroll, { and } go from section to section, [ and ] from link to link,
// and enter follows one. / searches, y copies, and t goes to the contents. o opens the
// other page, p switches to less color, tab moves the focus, and q quits.
package main

import (
	"embed"
	"fmt"
	"os"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/content/markdown"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

//go:embed docs
var docs embed.FS

var (
	quit  = key.Register(key.New("app.quit", "quit", "q", "ctrl+c").WithPriority())
	other = key.Register(key.New("app.other", "other page", "o"))
	plain = key.Register(key.New("app.plain", "less color", "p").WithSecondary())
)

// pages are the pages of the manual, the first one being where it starts.
var pages = []nav.Crumb[string]{{Value: "guide.md", Label: "Guide"}, {Value: "reference.md", Label: "Reference"}}

// sidebarFrom is how wide the window is at least for the sidebar.
const sidebarFrom = 90

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	width int

	page    string
	pages   *list.Model
	doc     *markdown.View
	path    *nav.Breadcrumbs[string] // each crumb's value is a link, such as "guide.md#install"
	popover *overlay.Popover
	button  *control.Button
	bar     *help.Bar
	look    markdown.Look
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	m.pages = list.New(list.Items{
		{Key: "guide.md", Title: "Guide", Hint: "10 min"},
		{Key: "reference.md", Title: "Reference"},
	}).Title("Pages").Filterable(false).Selection(list.SelectSingle).FocusFrom(&m.focus).
		OnMove(func(list.Event) tea.Cmd { return nil }).
		OnSelect(func(list.SelectMsg) tea.Cmd { return nil }).
		OnActivate(func(e list.Event) tea.Cmd { m.show(e.Key, ""); return m.doc.Focus() })

	m.doc = markdown.New("").SetID("doc").Boxed(true).MaxWidth(84).FocusFrom(&m.focus).
		OnLink(m.follow).OnContents(m.toContents)
	m.doc.Contents().Levels(2, 3).OnPick(func(markdown.Heading) tea.Cmd {
		return tea.Batch(m.popover.Close(), m.doc.Focus())
	})

	m.path = nav.NewBreadcrumbs[string]().FocusFrom(&m.focus).OnGo(func(c nav.CrumbMsg[string]) tea.Cmd {
		m.open(c.Value)
		return m.doc.Focus()
	})

	m.popover = overlay.NewPopover().Focus(&m.focus).Side(bloom.Bottom, bloom.End)
	m.button = control.NewButton("☰ Contents").Variant(style.Soft).FocusFrom(&m.focus).OnPress(m.toContents)
	m.bar = help.NewBar(m.ui)
	m.show(pages[0].Value, "")
	m.doc.Focus()
	return m
}

// open opens a link to a page, and maybe to a section of it.
func (m *model) open(link string) {
	page, section, _ := strings.Cut(link, "#")
	m.show(page, section)
}

// show opens page at the section with ID section, or at its top.
func (m *model) show(page, section string) {
	if page != m.page {
		text, err := docs.ReadFile("docs/" + page)
		if err != nil {
			m.say("There's no page " + page)
			return
		}
		m.page = page
		m.doc.SetText(string(text)).Title(page)
		m.pages.SetCursor(page)
		m.pages.SetSelected(page)
	}
	m.say("")
	if section == "" {
		m.doc.ScrollToTop()
	} else if !m.doc.GoTo(section) {
		m.say("There's no section " + section)
	}
}

// say shows s on the bottom border of the page.
func (m *model) say(s string) {
	if s == "" {
		m.doc.Foot(nil, nil)
		return
	}
	m.doc.Foot(bloom.Text(" "+s+" ").Style(m.theme.ToneText(style.Info)).Truncate(), nil)
}

// follow opens a link to another page.
func (m *model) follow(l markdown.LinkMsg) tea.Cmd {
	if page, _, _ := strings.Cut(l.URL, "#"); strings.HasSuffix(page, ".md") {
		m.open(l.URL)
		return nil
	}
	m.say("→ " + l.URL) // a program would open a browser
	return nil
}

func (m *model) wide() bool { return m.width >= sidebarFrom }

// toContents goes to the contents in the sidebar, or opens the popover with them.
func (m *model) toContents() tea.Cmd {
	if m.wide() {
		return m.doc.Contents().Focus()
	}
	return m.popover.Toggle()
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = size.Width
	}
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, p := range []interface {
		Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	}{m.doc, m.path, m.popover} {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "markdown"
	return v
}

func (m *model) layout() bloom.Child {
	page := []bloom.Child{bloom.Fill(m.doc)}
	top := []bloom.Child{bloom.Fill(m.path.SetCrumbs(m.crumbs()...))}
	if m.wide() {
		side := bloom.Column(bloom.Fixed(4, m.pages), bloom.Fill(m.doc.Contents()))
		page = append([]bloom.Child{bloom.Fixed(28, bloom.Box(m.theme.Fill().Padding(1, 0, 0, 1), side))}, page...)
	} else {
		contents := bloom.Column(bloom.Fixed(12, bloom.Row(bloom.Fixed(32, m.doc.Contents()))))
		top = append(top, bloom.Auto(m.popover.Attach(m.button, contents)))
	}
	return bloom.Box(m.theme.Fill(), bloom.Column(
		bloom.Auto(bloom.Row(top...)),
		bloom.Fill(bloom.Row(page...).Gap(1)),
		bloom.Fixed(1, m.bar),
	)).ID("app").Keys(
		key.Do(other, func() tea.Cmd {
			page := pages[0]
			if m.page == page.Value {
				page = pages[1]
			}
			m.show(page.Value, "")
			return nil
		}),
		key.Do(plain, func() tea.Cmd {
			m.look = markdown.Plain - m.look
			m.doc.Look(m.look)
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

// crumbs returns the path to what's being read: the page, and the section in those around it.
func (m *model) crumbs() []nav.Crumb[string] {
	page := pages[slices.IndexFunc(pages, func(p nav.Crumb[string]) bool { return p.Value == m.page })]
	page.Siblings = func() []nav.Crumb[string] { return pages }
	path := []nav.Crumb[string]{{Value: pages[0].Value, Label: "Orchard"}, page}

	at, ok := m.doc.Section()
	if !ok {
		return path
	}
	var around []markdown.Heading
	for _, h := range m.doc.Headings() {
		for len(around) > 0 && around[len(around)-1].Level >= h.Level {
			around = around[:len(around)-1]
		}
		around = append(around, h)
		if h == at {
			break
		}
	}
	for _, h := range around {
		if h.Level > 1 { // the first heading is the page's title
			path = append(path, nav.Crumb[string]{Value: m.page + "#" + h.ID, Label: h.Text})
		}
	}
	return path
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
