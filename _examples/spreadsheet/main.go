// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command spreadsheet calculates with the spreadsheet petal.
//
//	spreadsheet [file.csv]
//
// Without a file, it shows the sales of a few regions, with their totals. A file is only read: what
// changes isn't written back to it.
//
// Keys: the arrows move the cursor, and with shift they select, which shows the sum and the
// average. Typing replaces what's in a cell, enter edits it, and = starts a formula, for which
// the arrows or the mouse pick cells. ctrl+c and ctrl+v copy and paste, ctrl+d fills a formula down,
// alt+i inserts a row and alt+d deletes one, and ctrl+z undoes. alt+l goes to the next look. F1
// lists every key, and ctrl+q quits.
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/spreadsheet"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	look = key.Register(key.New("app.look", "look", "alt+l"))
	quit = key.Register(key.New("app.quit", "quit", "ctrl+q", "ctrl+c").WithWeight(2))
)

// looks are the looks that a key goes through.
var looks = []struct {
	spreadsheet.Look

	name string
}{
	{spreadsheet.Ruled, "ruled"}, {spreadsheet.Zebra, "zebra"}, {spreadsheet.Borderless, "borderless"},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	bar   *help.Bar
	help  *help.Overlay
	view  *spreadsheet.View
	look  int
}

func newModel(name string, sheet *spreadsheet.Sheet) *model {
	m := &model{}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write), bloom.WithTooltips(bloom.Tooltips{}),
	)
	km := help.DefaultKeyMap()
	km.Toggle = km.Toggle.WithKeys("f1") // a ? is typed into a cell
	m.bar, m.help = help.NewBar(m.ui), help.NewOverlay(m.ui).KeyMap(km)
	m.view = spreadsheet.New(sheet).Title(name).Info(looks[0].name).Boxed(true).Freeze(1, 1).
		Format(spreadsheet.Decimals(-1, ",")).Tone(trend).FocusFrom(&m.focus)
	m.focus.Set(m.view.ID())
	return m
}

// trend gives the small charts a color of their own.
func trend(_ spreadsheet.Ref, v spreadsheet.Value) style.Tone {
	if v.Kind == spreadsheet.Text && v.Text >= "▁" && v.Text < "▉" {
		return style.Info
	}
	return style.Neutral
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	more, _ := m.view.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, more)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	return m.help.Attach(bloom.Box(m.ui.Theme().Fill().Padding(0, 1), bloom.Column(
		bloom.Fill(m.view),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, func() tea.Cmd {
			m.look = (m.look + 1) % len(looks)
			m.view.Look(looks[m.look].Look).Info(looks[m.look].name)
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	))
}

// sample returns the sales of a few regions. The totals are formulas.
func sample() *spreadsheet.Sheet {
	rows := [][]string{
		{"Region", "Jan", "Feb", "Mar", "Apr", "Total", "Trend"},
		{"North", "12400", "13100", "14250", "16500"},
		{"South", "9800", "9100", "-1200", "10400"},
		{"East", "15200", "15900", "17100", "18300"},
		{"West", "7600", "8200", "8800", "9950"},
		{"Online", "21000", "24300", "26150", "31200"},
	}
	last := len(rows)
	for i := 1; i < last; i++ {
		rows[i] = append(rows[i], fmt.Sprintf("=SUM(B%d:E%[1]d)", i+1), fmt.Sprintf("=SPARK(B%d:E%[1]d)", i+1))
	}
	total, average := []string{"Total"}, []string{"Average"}
	for _, col := range "BCDEF" {
		total = append(total, fmt.Sprintf("=SUM(%c2:%[1]c%d)", col, last))
		average = append(average, fmt.Sprintf("=ROUND(AVG(%c2:%[1]c%d))", col, last))
	}
	total = append(total, fmt.Sprintf("=SPARK(B%d:E%[1]d)", last+1))
	return spreadsheet.NewSheet(append(rows, total, average, nil,
		[]string{"Growth", fmt.Sprintf("=ROUND((E%d-B%[1]d)/B%[1]d*100, 1)", last+1), "% since January"})...)
}

// read returns what's in a CSV file.
func read(name string) (*spreadsheet.Sheet, error) {
	f, err := os.Open(name) //nolint:gosec // the user names the file
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return spreadsheet.NewSheet(rows...), nil
}

func main() {
	name, sheet := "sales-2026", sample()
	if len(os.Args) > 1 {
		var err error
		if sheet, err = read(os.Args[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		name = filepath.Base(os.Args[1])
	}
	if _, err := tea.NewProgram(newModel(name, sheet)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
