// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/content/code/syntax/chroma"
	"bloomfx.dev/petals/content/code/syntax/crayon"
	"bloomfx.dev/petals/content/code/syntax/glint"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/input/editor/vim"
	"bloomfx.dev/petals/media/minimap"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const panelWidth = 42

// colors is what finds the colors of the code.
type colors uint8

const (
	byLang colors = iota // the package that's part of petals
	byChroma
	byGlint
	byCrayon
)

// highlighter returns what highlights a file, whose language is l.
func (c colors) highlighter(name string, l *lang.Language) syntax.Highlighter {
	switch c {
	case byChroma:
		return chroma.For(name)
	case byGlint:
		return glint.For(name)
	case byCrayon:
		return crayon.For(name)
	case byLang:
	}
	return l
}

// noBlame is what the option for the blame is without any.
const noBlame = code.Blame(0xff)

// page is a page of the panel.
type page uint8

const (
	optionsPage page = iota
	themesPage
)

// panel has the options for how the files are shown.
type panel struct {
	m       *model
	pages   *nav.Tabs[page]
	themes  *themes
	toggles []*control.Toggle

	keys   *control.Choice[bool] // whether they're those of vim
	colors *control.Choice[colors]
	guides *control.Choice[code.Guides]
	blame  *control.Choice[code.Blame]
	over   *control.Choice[code.Minimap]
	look   *control.Choice[minimap.Look]
	whole  *control.Toggle

	readOnly, follow                                                                    *control.Toggle
	wrap, relative, folds, sticky, same, swatches, whitespace, coverage, below, wideTab *control.Toggle
}

func option[T comparable](label string, v T) control.Option[T] {
	return control.Option[T]{Value: v, Label: label}
}

func newPanel(m *model, vimKeys bool) *panel {
	p := &panel{m: m, themes: newThemes(m)}
	p.themes.list.SetCursor(m.tint.ID)
	p.pages = nav.NewTabs(nav.Tab[page]{Value: optionsPage, Label: "Options"}, nav.Tab[page]{Value: themesPage, Label: "Themes"}).
		Look(nav.OnBorder).KeyMap(nav.DefaultTabsKeyMap().FocusedOnly()).FocusFrom(&m.focus).OnChange(func(nav.TabMsg[page]) tea.Cmd { return nil })
	toggle := func(label string, on bool) *control.Toggle {
		t := control.NewSwitch(label).Trailing(true).FocusFrom(&m.focus).SetChecked(on).
			OnChange(func(control.ToggleMsg) tea.Cmd { return p.apply(m) })
		p.toggles = append(p.toggles, t)
		return t
	}
	p.keys = control.NewChoice(option("modeless", false), option("vim", true)).
		Look(control.Segments).FocusFrom(&m.focus).
		OnChange(func(msg control.ChoiceMsg[bool]) tea.Cmd { m.setKeys(msg.Value); return nil })
	p.keys.SetValue(vimKeys)
	p.colors = control.NewChoice(option("lang", byLang), option("chroma", byChroma), option("glint", byGlint), option("crayon", byCrayon)).
		Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(control.ChoiceMsg[colors]) tea.Cmd { return p.apply(m) })
	p.guides = control.NewChoice(option("off", code.NoGuides), option("all", code.AllGuides), option("block", code.CaretGuide)).
		Look(control.Segments).FocusFrom(&m.focus).Select(1).
		OnChange(func(control.ChoiceMsg[code.Guides]) tea.Cmd { return p.apply(m) })
	p.blame = control.NewChoice(option("off", noBlame), option("line", code.CaretBlame), option("all", code.LineBlame)).
		Look(control.Segments).FocusFrom(&m.focus).Select(1).
		OnChange(func(control.ChoiceMsg[code.Blame]) tea.Cmd { return p.apply(m) })
	p.over = control.NewChoice(option("off", code.NoMinimap), option("beside", code.MinimapBeside), option("over", code.MinimapOver)).
		Look(control.Segments).FocusFrom(&m.focus).Select(1).
		OnChange(func(control.ChoiceMsg[code.Minimap]) tea.Cmd { return p.apply(m) })
	looks := make([]control.Option[minimap.Look], 0, len(minimap.Looks()))
	for _, l := range minimap.Looks() {
		looks = append(looks, option(l.String(), l))
	}
	p.look = control.NewChoice(looks...).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(control.ChoiceMsg[minimap.Look]) tea.Cmd { return p.apply(m) })
	p.whole = toggle("All of the text", true)
	p.readOnly = toggle("Read only", false)
	p.follow = toggle("Scrolling moves the caret", true)
	p.wrap = toggle("Wrap", false)
	p.relative = toggle("Relative numbers", false)
	p.folds = toggle("Folds", true)
	p.sticky = toggle("Sticky first lines", true)
	p.same = toggle("Uses of the word", true)
	p.swatches = toggle("Colors as they look", true)
	p.whitespace = toggle("Whitespace", false)
	p.wideTab = toggle("Tabs of 8", false)
	p.coverage = toggle("Coverage", false)
	p.below = toggle("Messages below", false)
	return p
}

// setKeys sets the keys of the editors.
func (m *model) setKeys(vimKeys bool) {
	for _, f := range m.files {
		switch {
		case f.edit == nil:
		case vimKeys:
			f.edit.Keys(vim.New())
		default:
			f.edit.Keys(editor.Modeless())
		}
	}
}

// apply gives the file that's shown the options.
func (p *panel) apply(m *model) tea.Cmd {
	f := m.cur()
	v := f.view
	if by, _ := p.colors.Value(); f.lang != nil && (by != f.by || !f.colored) {
		v.Highlighter(by.highlighter(f.name, f.lang))
		f.by, f.colored = by, true
	}
	over, _ := p.over.Value()
	look, _ := p.look.Value()
	guides, _ := p.guides.Value()
	v.Minimap(over).Guides(guides).Wrap(p.wrap.Checked()).Folding(p.folds.Checked()).
		MessagesBelow(p.below.Checked()).HighlightWord(p.same.Checked()).Swatches(p.swatches.Checked()).Sticky(0).TabWidth(4)
	perDot := 1
	if p.whole.Checked() {
		perDot = 0 // as many as it takes
	}
	v.Map().Look(look).LinesPerDot(perDot)
	v.Numbers(code.Absolute).Whitespace(code.HideWhitespace).Blame(nil).Bars()
	if p.relative.Checked() {
		v.Numbers(code.Relative)
	}
	if p.whitespace.Checked() {
		v.Whitespace(code.AllWhitespace)
	}
	if p.sticky.Checked() {
		v.Sticky(3)
	}
	if p.wideTab.Checked() {
		v.TabWidth(8)
	}
	if at, _ := p.blame.Value(); at != noBlame && f.hasBlame() {
		v.BlameAt(at).Blame(author)
	}
	if p.coverage.Checked() {
		v.Bars(covered)
	}
	if f.edit != nil {
		f.edit.ReadOnly(p.readOnly.Checked() || f.fixed).ScrollMoves(p.follow.Checked())
	}
	info := ""
	if f.colorable() {
		info = f.lang.Name
	}
	if f.fixed {
		info += " · read only"
	}
	v.Info(info)
	return v.Init() // chroma reads all of the text in the background
}

// author returns who wrote a line of the samples.
func author(line int) string {
	return []string{"ana, 2 days ago", "marek, last year", "ana, 2 days ago", "jo, 3 weeks ago"}[line/7%4]
}

// covered returns whether the tests of the samples run a line.
func covered(line int) code.Bar {
	switch line / 11 % 5 {
	case 3:
		return code.Uncovered
	case 4:
		return code.NoBar
	}
	return code.Covered
}

// open shows a page.
func (p *panel) open(at page) { p.pages.SetValue(at) }

func (p *panel) page() page { at, _ := p.pages.Value(); return at }

func (p *panel) focus() tea.Cmd {
	if p.page() == themesPage {
		return p.themes.list.Focus()
	}
	if p.m.cur().edit != nil {
		return p.keys.Focus()
	}
	return p.guides.Focus()
}

func (p *panel) update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	var cmds []tea.Cmd
	add := func(cmd tea.Cmd, _ bool) { cmds = append(cmds, cmd) }
	add(p.themes.shade.Update(msg))
	add(p.themes.list.Update(msg, f))
	add(p.keys.Update(msg))
	add(p.colors.Update(msg))
	add(p.guides.Update(msg))
	add(p.blame.Update(msg))
	add(p.over.Update(msg))
	add(p.look.Update(msg))
	for _, t := range p.toggles {
		add(t.Update(msg))
	}
	return tea.Batch(cmds...)
}

// Layout implements [bloom.Child].
func (p *panel) Layout(ctx bloom.Context) bloom.Child {
	sc := ctx.Theme()
	box := bloom.Box(sc.Box(style.Idle).Padding(0, 1), bloom.Fill(p.options(sc)))
	if p.page() == themesPage {
		shown, _ := p.themes.list.Matched()
		box = bloom.Box(sc.Box(style.Idle).Padding(0, 1), bloom.Fill(p.themes.layout())).
			Edge(bloom.Bottom, bloom.End, bloom.Text(strconv.Itoa(shown)+" themes").Style(sc.Muted()))
	}
	return box.Edge(bloom.Top, bloom.Start, p.pages)
}

// options returns the page with the options, in sections. It leaves out those that do
// nothing for the file.
func (p *panel) options(sc style.Scope) bloom.Child {
	f := p.m.cur()
	var rows []bloom.Child
	section := func(name string) {
		if len(rows) > 0 {
			rows = append(rows, bloom.Fixed(1, nil))
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(name).Style(sc.ToneText(style.Primary).Bold(true))),
			bloom.Fill(bloom.Rule(lipgloss.NormalBorder()).Style(sc.Line()).Inset(0)),
		).Gap(1)))
	}
	pick := func(name string, c bloom.Child) {
		rows = append(rows, bloom.Fixed(1, bloom.Row(bloom.Fill(bloom.Text(name).Style(sc.Text())), bloom.Auto(c))))
	}
	add := func(ts ...*control.Toggle) {
		for _, t := range ts {
			rows = append(rows, bloom.Auto(t))
		}
	}
	if f.edit != nil {
		section("Editing")
		pick("Keys", p.keys)
		add(p.follow)
		if !f.fixed {
			add(p.readOnly)
		}
	}
	section("Text")
	if f.colorable() {
		pick("Lexer", p.colors)
	}
	pick("Guides", p.guides)
	add(p.wrap, p.same, p.swatches, p.whitespace, p.wideTab)
	section("Lines")
	if f.hasBlame() {
		pick("Blame", p.blame)
	}
	add(p.relative, p.folds, p.sticky, p.coverage, p.below)
	section("Minimap")
	pick("Place", p.over)
	if over, _ := p.over.Value(); over != code.NoMinimap {
		pick("Style", p.look)
		add(p.whole)
	}
	return bloom.Column(rows...)
}
