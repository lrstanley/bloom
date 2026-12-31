// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command query is a tour of the query petal, a search field for filters and text.
// It searches the issues of a made-up project:
//
//   - Filters such as status:open become chips as they're typed, and the menu
//     suggests fields and their values. Its counts are of what each value would find
//     along with the rest of the query.
//   - The table and the count on the field follow the query as it's typed.
//   - Saved searches are at the right, with how many issues each finds.
//   - A click on a label in the table searches for others with it, and enter for
//     others by the same author.
//
// Try label:!bug, author:~sa, age:>30d and label:"first issue".
//
// Keys: tab accepts a suggestion, or else moves between the field, the table and the
// saved searches. / goes to the field. In it, enter searches and goes to the table,
// up brings back earlier queries, esc clears it, and ctrl+s saves the query. d removes a
// saved search. In the table, q quits, and ctrl+c does everywhere.
package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/feedback/blank"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/query"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Search, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Search: key.New("app.search", "search", "/"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys
	bar   *help.Bar

	issues []issue
	search *query.Model
	saved  *query.Saved
	table  *table.Model[issue]
	none   *blank.Slate
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), issues: makeIssues(318)}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	m.search = query.New(m.fields()...).Label("Issues").Look(query.Boxed).
		Placeholder("Search, or filter by status, label, author or age").
		History(input.NewHistory("author:sam status:open", "label:docs age:>4w")).
		FocusFrom(&m.focus).
		OnChange(func(query.ChangeMsg) tea.Cmd { return m.find() }).
		OnSubmit(func(query.SubmitMsg) tea.Cmd { return m.table.Focus() })

	m.saved = query.NewSaved(m.search,
		query.Search{Name: "my open bugs", Query: "status:open label:bug author:sam"},
		query.Search{Name: "needs triage", Query: "status:triage"},
		query.Search{Name: "stale > 30d", Query: "status:open age:>30d"},
	).FocusFrom(&m.focus).OnChange(func(query.SavedMsg) tea.Cmd { m.count(); return nil })

	m.table = table.New(
		table.NewColumn("", issue.mark).Tone(func(i issue) style.Tone { return statuses[i.status] }),
		table.NewColumn("TITLE", func(i issue) string { return i.title }).Grow(1).Min(16),
		table.NewColumn("LABELS", func(i issue) string { return strings.Join(i.labels, " ") }).Render(m.labels).Collapse(2),
		table.NewColumn("AUTHOR", func(i issue) string { return i.author }).Collapse(1),
		table.NewColumn("AGE", func(i issue) string { return fmt.Sprintf("%dd", i.age) }).Align(lipgloss.Right).
			Sort(func(a, b issue) int { return cmp.Compare(a.age, b.age) }),
	).Key(func(i issue) string { return i.id }).Boxed(true).Filterable(false).FocusFrom(&m.focus).
		OnActivate(func(e table.Event[issue]) tea.Cmd { return m.search.Run("author:" + e.Row.author) }).
		EmptyView(func(string) bloom.Child { return m.none })
	m.none = blank.New(blank.NoResults, "No issues match").Text("Remove a filter, or try other words.")

	m.find()
	m.count()
	m.search.Focus()
	return m
}

// fields are what issues can be filtered by.
func (m *model) fields() []query.Field {
	// values returns the values that suggest, with how many of the issues that the rest of
	// the query finds have each.
	values := func(names []string, tone func(string) style.Tone, of func(issue) []string) func(query.Query) []query.Value {
		return func(q query.Query) []query.Value {
			n := map[string]int{}
			for _, i := range m.issues {
				if i.matches(q) {
					for _, v := range of(i) {
						n[v]++
					}
				}
			}
			var out []query.Value
			for _, name := range names {
				if n[name] > 0 {
					out = append(out, query.Value{Text: name, Count: n[name], Tone: tone(name)})
				}
			}
			return out
		}
	}
	return []query.Field{
		{
			Name: "status", Detail: "open, closed or triage", Strict: true,
			Suggest: values([]string{"open", "closed", "triage"},
				func(s string) style.Tone { return statuses[s] }, func(i issue) []string { return []string{i.status} }),
		},
		{
			Name: "label", Detail: "what it's about",
			Suggest: values(labelNames, func(s string) style.Tone { return labels[s] }, func(i issue) []string { return i.labels }),
		},
		{
			Name: "author", Detail: "who opened it", Tone: style.Info,
			Suggest: values(authors, func(string) style.Tone { return style.Neutral }, func(i issue) []string { return []string{i.author} }),
		},
		{
			Name: "age", Detail: "since it was opened", Ordered: true, Hint: "days or weeks, such as 7d or 2w",
			Validate: func(s string) error { _, err := parseAge(s); return err },
			Values:   []query.Value{{Text: "7d"}, {Text: "30d"}, {Text: "12w"}},
		},
	}
}

// find shows the issues that the query in the field finds.
func (m *model) find() tea.Cmd {
	q := m.search.Value()
	found := slices.DeleteFunc(slices.Clone(m.issues), func(i issue) bool { return !i.matches(q) })
	m.table.SetRows(found)
	if len(found) > 0 {
		m.table.SetCursor(found[0].id) // start over at the top
	}
	m.search.Count(len(found), len(m.issues))
	return nil
}

// count sets how many issues each of the saved searches finds.
func (m *model) count() {
	searches := m.saved.Searches()
	for i := range searches {
		q := query.Parse(searches[i].Query, m.fields()...)
		searches[i].Count = 0
		for _, is := range m.issues {
			if is.matches(q) {
				searches[i].Count++
			}
		}
	}
	m.saved.SetSearches(searches...)
}

// labels draws the labels of an issue. A click on one searches for it.
func (m *model) labels(c table.Cell[issue]) bloom.Child {
	row := make([]bloom.Child, len(c.Row.labels))
	for i, l := range c.Row.labels {
		st := c.ToneStyle(labels[l])
		row[i] = bloom.Auto(bloom.Text(l).Style(st).HoverStyle(st.Underline(true)).NoWrap().On(on.Click(func() tea.Cmd {
			return m.search.Run(query.Filter{Field: "label", Value: l}.String())
		})))
	}
	return bloom.Row(row...).Gap(1)
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, p := range []interface {
		Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	}{m.search, m.saved, m.table} {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "query"
	return v
}

func (m *model) layout() bloom.Child {
	return bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fill(bloom.Column(bloom.Auto(m.search), bloom.Fill(m.table))).Min(50),
			bloom.Fixed(28, m.saved).Collapsible(1),
		)),
		bloom.Fixed(1, m.bar),
	).Keys(
		key.Do(m.keys.Search, m.search.Focus),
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
