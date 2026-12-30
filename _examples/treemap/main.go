// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command treemap is a tour of the treemap petal, with three things to look at.
//
//   - A disk with 50,000 files. Enter, the wheel or a double click zooms into
//     a directory, and the breadcrumbs above follow. The files too small to see are in
//     one tile, which opens too. d deletes what's under the cursor, and the rest glides
//     into the room it took.
//   - A market, where a tile is as large as the company and colored by how its price
//     moved. The prices change while you watch, and the tiles stay where they are. The
//     large ones have the change in large digits.
//   - Volumes, which are as large as what they can hold, and filled up to what's in
//     them. Their color says which need care.
//
// Keys: the arrows (or h, j, k and l) move, enter opens, and backspace goes back up.
// v changes the look and t the tiling, and 1 to 3 change how many levels show. d
// deletes, r puts back what was deleted, p pauses the market, and q quits. Tab goes to
// the tabs at the top.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/treemap"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/media/fig"
	"bloomfx.dev/petals/media/fig/fonts"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Tiling, Delete, Restore, Pause, One, Two, Three, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:    key.New("app.look", "look", "v"),
		Tiling:  key.New("app.tiling", "tiling", "t"),
		Delete:  key.New("app.delete", "delete", "d"),
		Restore: key.New("app.restore", "restore", "r"),
		Pause:   key.New("app.pause", "pause", "p"),
		One:     key.New("app.levels-1", "one level", "1").WithSecondary(),
		Two:     key.New("app.levels-2", "two levels", "2").WithSecondary(),
		Three:   key.New("app.levels-3", "three levels", "3").WithSecondary(),
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The things to look at.
const (
	sceneDisk    = "disk"
	sceneMarket  = "market"
	sceneVolumes = "volumes"
)

// every is how often the prices change.
const every = 1200 * time.Millisecond

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	scene  *control.Choice[string]
	crumbs *nav.Breadcrumbs[string]
	maps   map[string]*treemap.Model
	bar    *help.Bar

	disk   treemap.Item
	market *market
	paused bool

	look   map[string]treemap.Look
	tiling map[string]treemap.Tiling
	last   string
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{
		theme: t, keys: defaultKeys(), disk: disk(), market: newMarket(), last: "enter zooms in, and backspace back out",
		look:   map[string]treemap.Look{sceneMarket: treemap.Filled, sceneVolumes: treemap.Filled},
		tiling: map[string]treemap.Tiling{},
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	m.maps = map[string]*treemap.Model{
		sceneDisk: treemap.New(m.disk).Format(feedback.Bytes).Title(false).
			OnZoom(func(e treemap.ZoomMsg) tea.Cmd { m.crumb(e.Path); return nil }),
		sceneMarket: treemap.New(m.market.item()).Format(func(v float64) string { return fmt.Sprintf("$%.0fB", v) }).
			Color(treemap.ByRatio).Ramp(func(sc style.Scope) chart.Ramp {
			return chart.Diverging(sc, style.Danger, style.Success)
		}).Label(m.price).Tip(m.quote),
		sceneVolumes: treemap.New(volumes()).Format(feedback.Bytes).Gauge(true).Tip(m.usage),
	}
	for name, tm := range m.maps {
		tm.SetID(bloom.ID(name)).FocusFrom(&m.focus).Look(m.look[name]).
			OnActivate(func(e treemap.ActivateMsg) tea.Cmd { m.last = "opened " + e.Item.Text; return nil })
	}

	// The breadcrumbs lead the map as well as follow it.
	m.crumbs = nav.NewBreadcrumbs[string]().FocusFrom(&m.focus).
		OnGo(func(e nav.CrumbMsg[string]) tea.Cmd {
			cmd := m.maps[sceneDisk].Zoom(m.maps[sceneDisk].Zoomed()[:e.Index]...)
			m.crumb(m.maps[sceneDisk].Zoomed())
			return cmd
		})
	m.crumb(nil)

	m.scene = control.NewChoice(
		control.Option[string]{Value: sceneDisk, Label: "Disk"},
		control.Option[string]{Value: sceneMarket, Label: "Market"},
		control.Option[string]{Value: sceneVolumes, Label: "Volumes"},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(msg control.ChoiceMsg[string]) tea.Cmd {
			m.last = map[string]string{
				sceneDisk:    "enter zooms in, and backspace back out",
				sceneMarket:  "as large as the company, colored by its day",
				sceneVolumes: "as large as they are, filled by what's in them",
			}[msg.Value]
			return nil
		})
	m.bar = help.NewBar(m.ui)
	m.focus.Set(sceneDisk)
	return m
}

// current returns the map on screen, and its name.
func (m *model) current() (tm *treemap.Model, name string) {
	name, _ = m.scene.Value()
	return m.maps[name], name
}

// crumb shows path in the breadcrumbs.
func (m *model) crumb(path []string) {
	crumbs := []nav.Crumb[string]{{Value: "", Label: m.disk.Text}}
	for i, p := range path {
		crumbs = append(crumbs, nav.Crumb[string]{Value: strings.Join(path[:i+1], ""), Label: p})
	}
	m.crumbs.SetCrumbs(crumbs...)
}

// price has the change of a company in large digits, if there's room for them, and only
// its name if there's no room at all.
func (m *model) price(t treemap.Tile, w, h int) string {
	name := t.Item.Text
	if t.Rest > 0 || lipgloss.Width(name) > w {
		return ""
	}
	change := percent(t.Ratio)
	name = lipgloss.NewStyle().Bold(true).Render(name)
	large := fonts.Future().Figure(strings.TrimSuffix(change, "%"), fig.Options{}).String()
	switch {
	case lipgloss.Width(large) <= w && h >= 5:
		return name + "\n" + strings.TrimRight(large, "\n")
	case h >= 2 && len(change) <= w:
		return name + "\n" + change
	case lipgloss.Width(name)+1+len(change) <= w:
		return name + " " + change
	}
	return name
}

// quote is the box beside a company.
func (m *model) quote(t treemap.Tile) bloom.Child {
	sc := m.theme.On(style.Overlay)
	name := t.Item.Text
	if t.Rest > 0 {
		name = fmt.Sprintf("%d more", t.Rest)
	}
	return bloom.Column(
		bloom.Text(name).Style(sc.Heading()),
		bloom.Text(fmt.Sprintf("$%.0fB  %s", t.Value, percent(t.Ratio))),
	)
}

// usage is the box beside a volume.
func (m *model) usage(t treemap.Tile) bloom.Child {
	if t.Rest > 0 {
		return nil
	}
	sc := m.theme.On(style.Overlay)
	return bloom.Column(
		bloom.Text(strings.Join(t.Path, " › ")).Style(sc.Heading()),
		bloom.Text(fmt.Sprintf("%.0f%% of %s used", t.Ratio*100, feedback.Bytes(t.Value))),
	)
}

// delete takes what's under the cursor off the disk.
func (m *model) delete() tea.Cmd {
	tm, _ := m.current()
	tile, ok := tm.Cursor()
	if !ok || tile.Rest > 0 {
		return nil
	}
	m.last = fmt.Sprintf("deleted %s, which frees %s", tile.Item.Text, feedback.Bytes(tile.Value))
	m.disk = without(m.disk, tile.Path)
	cmd := tm.Refresh(m.disk)
	m.crumb(tm.Zoomed())
	return cmd
}

// without returns it without what's at path. It leaves the slices of it as they are, since
// the map still reads them.
func without(it treemap.Item, path []string) treemap.Item {
	i := slices.IndexFunc(it.Children, func(c treemap.Item) bool { return c.Text == path[0] })
	if i < 0 {
		return it
	}
	it.Children = slices.Clone(it.Children)
	if len(path) == 1 {
		it.Children = slices.Delete(it.Children, i, i+1)
	} else {
		it.Children[i] = without(it.Children[i], path[1:])
	}
	return it
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.scene.Update(msg)
	cmds = append(cmds, cmd)
	if _, ok := msg.(tickMsg); ok {
		cmds = append(cmds, tick())
		if _, name := m.current(); name == sceneMarket && !m.paused {
			m.market.trade()
			cmds = append(cmds, m.maps[sceneMarket].Refresh(m.market.item()))
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "treemap"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	tm, name := m.current()
	about := fmt.Sprintf("%s · %s", m.look[name], m.tiling[name])
	head := bloom.Row(bloom.Auto(m.scene), bloom.Fill(nil), bloom.Auto(bloom.Text(about).Style(t.Muted()))).Gap(2)

	rows := []bloom.Child{bloom.Fixed(1, head), bloom.Fixed(1, nil)}
	if name == sceneDisk {
		rows = append(rows, bloom.Fixed(1, m.crumbs))
	}
	rows = append(rows, bloom.Fill(tm), bloom.Fixed(1, bloom.Row(
		bloom.Auto(bloom.Text(m.last).Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(2)))

	levels := func(b key.Binding, n int) key.Handler {
		return key.Do(b, func() tea.Cmd { tm.Levels(n); return nil })
	}
	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(rows...)).ID("app").Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look[name] = (m.look[name] + 1) % treemap.Look(len(treemap.Looks())) //nolint:gosec // there are few
			tm.Look(m.look[name])
			return nil
		}),
		key.Do(m.keys.Tiling, func() tea.Cmd {
			m.tiling[name] = (m.tiling[name] + 1) % treemap.Tiling(len(treemap.Tilings())) //nolint:gosec // as above
			tm.Tiling(m.tiling[name])
			return nil
		}),
		key.Do(m.keys.Delete, m.delete).When(func() bool { return name == sceneDisk }),
		key.Do(m.keys.Restore, func() tea.Cmd {
			m.disk, m.last = disk(), "restored"
			return tm.Refresh(m.disk)
		}).When(func() bool { return name == sceneDisk }),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }).
			When(func() bool { return name == sceneMarket }),
		levels(m.keys.One, 1), levels(m.keys.Two, 2), levels(m.keys.Three, 3),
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
