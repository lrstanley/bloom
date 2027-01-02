// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package petals_test

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/barlist"
	"bloomfx.dev/petals/chart/gantt"
	"bloomfx.dev/petals/chart/graph"
	"bloomfx.dev/petals/chart/heatmap"
	"bloomfx.dev/petals/chart/ridge"
	"bloomfx.dev/petals/chart/trace"
	"bloomfx.dev/petals/chart/treemap"
	"bloomfx.dev/petals/chart/world"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/board"
	"bloomfx.dev/petals/collection/cards"
	"bloomfx.dev/petals/collection/files"
	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/collection/props"
	"bloomfx.dev/petals/collection/spreadsheet"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/data"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/content/hex"
	"bloomfx.dev/petals/content/timeline"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/colors"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/control/toolbar"
	"bloomfx.dev/petals/control/transfer"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/alert"
	"bloomfx.dev/petals/feedback/blank"
	"bloomfx.dev/petals/feedback/gauge"
	"bloomfx.dev/petals/feedback/timer"
	"bloomfx.dev/petals/feedback/toast"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/help/rebind"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/input/prompt"
	"bloomfx.dev/petals/input/query"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/media/ambient"
	"bloomfx.dev/petals/media/fig"
	"bloomfx.dev/petals/media/glyphs"
	"bloomfx.dev/petals/media/minimap"
	"bloomfx.dev/petals/media/picture"
	"bloomfx.dev/petals/media/qr"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/nav/accordion"
	"bloomfx.dev/petals/nav/menu"
	"bloomfx.dev/petals/nav/sidebar"
	"bloomfx.dev/petals/overlay"
	"bloomfx.dev/petals/overlay/sheet"
	"bloomfx.dev/petals/overlay/tour"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func newTheme(bg, fg string) *style.Theme {
	return style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), Paint: true,
	}, style.DepthTrue), style.WithMotion(anim.Off))
}

// look is two ways to draw one petal: options sets its look with the petal's
// options, and styles gives it the equivalent styles, made for sc.
type look struct {
	options func() bloom.Child
	styles  func(sc style.Scope) bloom.Child
}

// openMenu returns an open menu, which draws nothing while it's closed.
func openMenu() *menu.Model {
	m := menu.New(menu.Item{Label: "Open"}, menu.Item{Label: "Wrap", Kind: menu.Check, On: true})
	m.Open()
	return m
}

// newMap returns a map of a text with a mark in it.
func newMap() *minimap.Map {
	return minimap.New(bloom.NewBuffer("one\n\ttwo\nthree"), "text", &bloom.ViewportPos{}).
		SetMarks(minimap.Marks{Tone: style.Danger, Lines: []int{1}})
}

func newSettings() props.Item {
	return props.Category("Editor", props.Setting("wrap", "Wrap", control.NewSwitch(""))).Folded(true)
}

// newKeys returns a keymap in which two bindings of the keybinding editor have the same key.
func newKeys() *key.Map {
	km, _ := key.NewMap(map[string][]string{"rebind.add": {"x"}}) //nolint:errcheck // that's the conflict
	return km
}

func rebound(b key.Binding) bool { return b.ID == "rebind.add" || b.ID == "rebind.remove" }

func looks() map[string]look {
	services := []string{"api", "web"}
	share := chart.Slice{Label: "a", Value: 3}
	sizes := treemap.Item{Text: "all", Children: []treemap.Item{{Text: "a", Value: 3}, {Text: "b", Value: 1}}}
	route := barlist.Item{Text: "/login", Value: 220}
	call := trace.Span{Name: "GET /", Lane: "api", Duration: time.Second}
	users := world.Country{Code: "US", Value: 4}
	spread := ridge.Ridge{Label: "api", Values: []float64{0, 1, 5, 2, 0}}
	jobs := []graph.Node{{Text: "build", Status: graph.OK}, {Text: "deploy"}}
	needs := []graph.Edge{{From: "build", To: "deploy"}}
	plan := gantt.Task{Text: "API", Start: datetime.NewDate(2026, 3, 3), End: datetime.NewDate(2026, 3, 9), Progress: 0.5}
	icons := glyphs.Set{Glyphs: []glyphs.Glyph{{Text: "✓", Name: "check"}, {Text: "✗", Name: "cross"}}}
	grid := heatmap.NewMatrix(heatmap.Row{Label: "a", Values: []float64{1, 2, 3}})
	column := func() table.Column[string] {
		return table.NewColumn("NAME", func(s string) string { return s })
	}
	return map[string]look{
		"ambient": {
			func() bloom.Child { return ambient.New(ambient.Blossom).Tone(style.Success, style.Danger) },
			func(sc style.Scope) bloom.Child {
				return ambient.New(ambient.Blossom).Styles(ambient.StylesFor(sc, ambient.Blossom, style.Success, style.Danger))
			},
		},
		"button": {
			func() bloom.Child { return control.NewButton("Go").Tone(style.Danger).Variant(style.Soft) },
			func(sc style.Scope) bloom.Child {
				return control.NewButton("Go").Styles(control.ButtonStylesFor(sc, style.Danger, style.Soft))
			},
		},
		"button boxed": {
			func() bloom.Child { return control.NewButton("Go").Tone(style.Primary).Boxed(true) },
			func(sc style.Scope) bloom.Child {
				return control.NewButton("Go").Styles(control.BoxedButtonStylesFor(sc, style.Primary, style.Solid))
			},
		},
		"checkbox": {
			func() bloom.Child { return control.NewCheckbox("Wrap").SetChecked(true) },
			func(sc style.Scope) bloom.Child {
				return control.NewCheckbox("Wrap").SetChecked(true).Styles(control.DefaultCheckboxStyles(sc))
			},
		},
		"switch": {
			func() bloom.Child { return control.NewSwitch("Wrap").Look(control.OnOff).Tone(style.Success) },
			func(sc style.Scope) bloom.Child {
				return control.NewSwitch("Wrap").Styles(control.ToggleStylesFor(sc, control.OnOff, style.Success))
			},
		},
		"choice": {
			func() bloom.Child {
				return control.NewChoice(control.Option[int]{Label: "one"}).Look(control.Cards).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return control.NewChoice(control.Option[int]{Label: "one"}).
					Styles(control.ChoiceStylesFor(sc, control.Cards, style.Info))
			},
		},
		"slider": {
			func() bloom.Child {
				return control.NewSlider().SetValue(40).Look(control.BlockTrack).Tone(style.Info, style.Danger)
			},
			func(sc style.Scope) bloom.Child {
				return control.NewSlider().SetValue(40).
					Styles(control.SliderStylesFor(sc, control.BlockTrack, style.Info, style.Danger))
			},
		},
		"rating": {
			func() bloom.Child {
				return control.NewRating().SetValue(3).Look(control.RatingDots).Tone(style.Success)
			},
			func(sc style.Scope) bloom.Child {
				return control.NewRating().SetValue(3).Styles(control.RatingStylesFor(sc, control.RatingDots, style.Success))
			},
		},
		"query": {
			func() bloom.Child {
				return query.New(query.Field{Name: "a"}).SetText("a:b c").Look(query.Boxed).Count(1, 2)
			},
			func(sc style.Scope) bloom.Child {
				return query.New(query.Field{Name: "a"}).SetText("a:b c").Count(1, 2).Styles(query.StylesFor(sc, query.Boxed))
			},
		},
		"chat": {
			func() bloom.Child {
				return chat.New().Look(chat.Filled).SetMessages(chat.Message{Parts: []chat.Part{chat.Text("a b")}})
			},
			func(sc style.Scope) bloom.Child {
				return chat.New().Styles(chat.StylesFor(sc, chat.Filled)).SetMessages(chat.Message{Parts: []chat.Part{chat.Text("a b")}})
			},
		},
		"prompt": {
			func() bloom.Child {
				return prompt.New().SetText("a b").Look(prompt.Inset).Badge("c").Attach(prompt.Attachment{Name: "d"})
			},
			func(sc style.Scope) bloom.Child {
				return prompt.New().SetText("a b").Styles(prompt.StylesFor(sc, prompt.Inset)).Badge("c").
					Attach(prompt.Attachment{Name: "d"})
			},
		},
		"saved searches": {
			func() bloom.Child { return query.NewSaved(query.New(), query.Search{Name: "a", Query: "b"}) },
			func(sc style.Scope) bloom.Child {
				return query.NewSaved(query.New(), query.Search{Name: "a", Query: "b"}).Styles(query.DefaultSavedStyles(sc))
			},
		},
		"toolbar": {
			func() bloom.Child {
				return toolbar.New(toolbar.Item{Label: "one", Kind: menu.Radio, On: true}, toolbar.Item{Label: "two"}).
					Look(toolbar.Icons).Tone(style.Success)
			},
			func(sc style.Scope) bloom.Child {
				return toolbar.New(toolbar.Item{Label: "one", Kind: menu.Radio, On: true}, toolbar.Item{Label: "two"}).
					Styles(toolbar.StylesFor(sc, toolbar.Icons, style.Success))
			},
		},
		"color picker": {
			func() bloom.Child { return colors.NewPicker() },
			func(sc style.Scope) bloom.Child { return colors.NewPicker().Styles(colors.DefaultPickerStyles(sc)) },
		},
		"color field": {
			func() bloom.Child { return colors.NewField(nil).Look(input.Boxed).Label("one") },
			func(sc style.Scope) bloom.Child {
				return colors.NewField(nil).Label("one").Styles(colors.FieldStylesFor(sc, input.Boxed))
			},
		},
		"transfer": {
			func() bloom.Child {
				return transfer.New(list.Strings(services...)).Look(list.Inverted).Density(list.Comfortable)
			},
			func(sc style.Scope) bloom.Child {
				return transfer.New(list.Strings(services...)).Styles(transfer.StylesFor(sc, list.Inverted, list.Comfortable))
			},
		},
		"tabs": {
			func() bloom.Child {
				return nav.NewTabs(nav.Tab[int]{Label: "one"}, nav.Tab[int]{Label: "two"}).Look(nav.Pill).Tone(style.Secondary)
			},
			func(sc style.Scope) bloom.Child {
				return nav.NewTabs(nav.Tab[int]{Label: "one"}, nav.Tab[int]{Label: "two"}).Styles(nav.TabsStylesFor(sc, nav.Pill, style.Secondary))
			},
		},
		"breadcrumbs": {
			func() bloom.Child {
				return nav.NewBreadcrumbs(nav.Crumb[int]{Label: "one"}, nav.Crumb[int]{Label: "two"}).Look(nav.CrumbSlash).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return nav.NewBreadcrumbs(nav.Crumb[int]{Label: "one"}, nav.Crumb[int]{Label: "two"}).
					Styles(nav.BreadcrumbsStylesFor(sc, nav.CrumbSlash, style.Info))
			},
		},
		"alert": {
			func() bloom.Child {
				return alert.New("one").Text("two").Look(alert.Bordered).Density(alert.Comfortable).Tone(style.Danger)
			},
			func(sc style.Scope) bloom.Child {
				return alert.New("one").Text("two").Styles(alert.StylesFor(sc, alert.Bordered, alert.Comfortable, style.Danger))
			},
		},
		"blank": {
			func() bloom.Child { return blank.New(blank.NoResults, "one").Look(blank.Compact).Tone(style.Success) },
			func(sc style.Scope) bloom.Child {
				return blank.New(blank.NoResults, "one").
					Styles(blank.StylesFor(sc, blank.NoResults, blank.Compact, style.Success))
			},
		},
		"split pane": {
			func() bloom.Child { return nav.NewSplit(nil, nil).Look(nav.SplitThick).Tone(style.Info) },
			func(sc style.Scope) bloom.Child {
				return nav.NewSplit(nil, nil).Styles(nav.SplitStylesFor(sc, nav.SplitThick, style.Info))
			},
		},
		"accordion": {
			func() bloom.Child {
				return accordion.New(accordion.NewSection("one"), accordion.NewSection("two")).Look(accordion.Titled).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return accordion.New(accordion.NewSection("one"), accordion.NewSection("two")).
					Styles(accordion.StylesFor(sc, accordion.Titled, style.Info))
			},
		},
		"sidebar": {
			func() bloom.Child {
				s := sidebar.New(sidebar.Section[string]{Items: []sidebar.Item[string]{{Value: "one"}, {Value: "two"}}})
				s.SetValue("one")
				return s.Look(sidebar.Filled).Frame(sidebar.Boxed).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				s := sidebar.New(sidebar.Section[string]{Items: []sidebar.Item[string]{{Value: "one"}, {Value: "two"}}})
				s.SetValue("one")
				return s.Styles(sidebar.StylesFor(sc, sidebar.Filled, sidebar.Boxed, style.Info))
			},
		},
		"sheet": {
			func() bloom.Child {
				s := sheet.New("Details").Modal(false).Look(sheet.Boxed).Tone(style.Info).Start(20)
				s.Open()
				return s.Attach(bloom.Text("page"), bloom.Text("more"))
			},
			func(sc style.Scope) bloom.Child {
				s := sheet.New("Details").Modal(false).Styles(sheet.StylesFor(sc, sheet.Boxed, style.Info)).Start(20)
				s.Open()
				return s.Attach(bloom.Text("page"), bloom.Text("more"))
			},
		},
		"stepper": {
			func() bloom.Child {
				return nav.NewStepper(nav.Step{Label: "one"}, nav.Step{Label: "two"}).Select(1).Look(nav.StepperInline).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return nav.NewStepper(nav.Step{Label: "one"}, nav.Step{Label: "two"}).Select(1).
					Styles(nav.StepperStylesFor(sc, nav.StepperInline, style.Info))
			},
		},
		"paginator": {
			func() bloom.Child {
				return nav.NewPaginator(9).Sizes(1, 2).Look(nav.PaginatorCompact).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return nav.NewPaginator(9).Sizes(1, 2).Styles(nav.PaginatorStylesFor(sc, nav.PaginatorCompact, style.Info))
			},
		},
		"status bar": {
			func() bloom.Child {
				return nav.NewStatusBar().Look(nav.StatusPills).Left(nav.Segment{Text: "one"}, nav.Segment{Text: "two", Badge: true})
			},
			func(sc style.Scope) bloom.Child {
				return nav.NewStatusBar().Styles(nav.StatusBarStylesFor(sc, nav.StatusPills)).
					Left(nav.Segment{Text: "one"}, nav.Segment{Text: "two", Badge: true})
			},
		},
		"menu bar": {
			func() bloom.Child {
				return menu.NewMenuBar(menu.Item{Label: "File"}).End("a.go").Look(menu.MenuBarInverted)
			},
			func(sc style.Scope) bloom.Child {
				return menu.NewMenuBar(menu.Item{Label: "File"}).End("a.go").
					Styles(menu.MenuBarStylesFor(sc, menu.MenuBarInverted))
			},
		},
		"menu": {
			func() bloom.Child {
				return openMenu().Look(menu.Inverted).Frame(menu.Bordered).Density(menu.Spacious).Attach(bloom.Text("page"))
			},
			func(sc style.Scope) bloom.Child {
				return openMenu().Styles(menu.StylesFor(sc, menu.Inverted, menu.Bordered, menu.Spacious)).Attach(bloom.Text("page"))
			},
		},
		"text": {
			func() bloom.Child { return input.NewText().SetValue("hello").Look(input.Boxed) },
			func(sc style.Scope) bloom.Child {
				return input.NewText().SetValue("hello").Styles(input.StylesFor(sc, input.Boxed))
			},
		},
		"secret": {
			func() bloom.Child { return input.NewSecret().SetValue("hello").Look(input.Inline) },
			func(sc style.Scope) bloom.Child {
				return input.NewSecret().SetValue("hello").Styles(input.SecretStylesFor(sc, input.Inline))
			},
		},
		"area": {
			func() bloom.Child { return input.NewArea().SetValue("hello").Look(input.Underline) },
			func(sc style.Scope) bloom.Child {
				return input.NewArea().SetValue("hello").Styles(input.StylesFor(sc, input.Underline))
			},
		},
		"number": {
			func() bloom.Child { return input.NewNumber().Look(input.Underline).Stepper(input.Stacked) },
			func(sc style.Scope) bloom.Child {
				return input.NewNumber().Styles(input.NumberStylesFor(sc, input.Underline, input.Stacked))
			},
		},
		"masked": {
			func() bloom.Child { return input.NewMasked(input.IPv4Mask()).SetValue("10.0.4").Look(input.Boxed) },
			func(sc style.Scope) bloom.Child {
				return input.NewMasked(input.IPv4Mask()).SetValue("10.0.4").Styles(input.StylesFor(sc, input.Boxed))
			},
		},
		"editable": {
			func() bloom.Child {
				e := input.NewEditable().SetValue("hello").Look(input.Boxed)
				e.Edit()
				return e
			},
			func(sc style.Scope) bloom.Child {
				e := input.NewEditable().SetValue("hello").Styles(input.EditableStylesFor(sc, input.Boxed, input.PencilOnHover))
				e.Edit()
				return e
			},
		},
		"select": {
			func() bloom.Child { return dropdown.New(dropdown.Option[int]{Label: "one"}).Look(dropdown.Boxed) },
			func(sc style.Scope) bloom.Child {
				return dropdown.New(dropdown.Option[int]{Label: "one"}).Styles(dropdown.SelectStylesFor(sc, dropdown.Boxed))
			},
		},
		"combo": {
			func() bloom.Child {
				return dropdown.NewCombo(dropdown.Option[int]{Label: "one"}).Placeholder("pick").Look(dropdown.Underline)
			},
			func(sc style.Scope) bloom.Child {
				return dropdown.NewCombo(dropdown.Option[int]{Label: "one"}).Placeholder("pick").
					Styles(dropdown.ComboStylesFor(sc, dropdown.Underline))
			},
		},
		"tags": {
			func() bloom.Child {
				return dropdown.NewTags().Validate(func(s string) error {
					if s == "b" {
						return errors.New("odd")
					}
					return nil
				}).SetValue([]string{"a", "b"}).Look(dropdown.Boxed)
			},
			func(sc style.Scope) bloom.Child {
				return dropdown.NewTags().Validate(func(s string) error {
					if s == "b" {
						return errors.New("odd")
					}
					return nil
				}).SetValue([]string{"a", "b"}).Styles(dropdown.TagsStylesFor(sc, dropdown.Boxed))
			},
		},
		"multi-select": {
			func() bloom.Child {
				return dropdown.NewMultiSelect(dropdown.Option[int]{Label: "one"}).SetValue([]int{0}).Look(dropdown.Boxed)
			},
			func(sc style.Scope) bloom.Child {
				return dropdown.NewMultiSelect(dropdown.Option[int]{Label: "one"}).SetValue([]int{0}).
					Styles(dropdown.MultiSelectStylesFor(sc, dropdown.Boxed))
			},
		},
		"calendar": {
			func() bloom.Child { return datetime.NewCalendar() },
			func(sc style.Scope) bloom.Child {
				return datetime.NewCalendar().Styles(datetime.DefaultCalendarStyles(sc))
			},
		},
		"date picker": {
			func() bloom.Child { return datetime.NewPicker(nil).Look(datetime.Boxed) },
			func(sc style.Scope) bloom.Child {
				return datetime.NewPicker(nil).Styles(datetime.PickerStylesFor(sc, datetime.Boxed))
			},
		},
		"time field": {
			func() bloom.Child { return datetime.NewTimeField().Zones(time.UTC).Look(datetime.Boxed) },
			func(sc style.Scope) bloom.Child {
				return datetime.NewTimeField().Zones(time.UTC).Styles(datetime.TimeFieldStylesFor(sc, datetime.Boxed))
			},
		},
		"duration field": {
			func() bloom.Child { return datetime.NewDurationField().Look(datetime.Underline) },
			func(sc style.Scope) bloom.Child {
				return datetime.NewDurationField().Styles(datetime.DurationFieldStylesFor(sc, datetime.Underline))
			},
		},
		"form": {
			func() bloom.Child {
				return form.New(form.Field("Name", input.NewText())).Title("New").Tone(style.Info).
					SubmitLabel("").CancelLabel("").Framed(true)
			},
			func(sc style.Scope) bloom.Child {
				return form.New(form.Field("Name", input.NewText().Styles(input.DefaultStyles(sc)))).Title("New").
					Styles(form.StylesFor(sc, style.Info)).SubmitLabel("").CancelLabel("").Framed(true)
			},
		},
		"badge": {
			func() bloom.Child { return feedback.NewBadge("new").Tone(style.Info).Variant(style.Soft) },
			func(sc style.Scope) bloom.Child {
				return feedback.NewBadge("new").Styles(feedback.BadgeStylesFor(sc, style.Info, style.Soft))
			},
		},
		"tag": {
			func() bloom.Child { return feedback.NewTag("new").Variant(style.Outline) },
			func(sc style.Scope) bloom.Child {
				return feedback.NewTag("new").Styles(feedback.TagStylesFor(sc, style.Neutral, style.Outline))
			},
		},
		"dot": {
			func() bloom.Child { return feedback.NewDot("api").Note("up").Tone(style.Success) },
			func(sc style.Scope) bloom.Child {
				return feedback.NewDot("api").Note("up").Styles(feedback.DotStylesFor(sc, style.Success))
			},
		},
		"avatar": {
			func() bloom.Child {
				return feedback.NewAvatar("Jo Ray").Presence(feedback.Away).Tone(style.Info).Variant(style.Soft)
			},
			func(sc style.Scope) bloom.Child {
				return feedback.NewAvatar("Jo Ray").Presence(feedback.Away).
					Styles(feedback.AvatarStylesFor(sc, style.Info, style.Soft))
			},
		},
		"progress": {
			func() bloom.Child {
				return feedback.NewProgress().Set(0.5).Bar(feedback.LineBar).Tone(style.Primary, style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return feedback.NewProgress().Set(0.5).
					Styles(feedback.ProgressStylesFor(sc, feedback.LineBar, style.Primary, style.Info))
			},
		},
		"meters": {
			func() bloom.Child {
				return gauge.NewMeters(gauge.Meter{Label: "disk", Value: 0.5}).Bar(feedback.LineBar).Tone(style.Info, style.Danger)
			},
			func(sc style.Scope) bloom.Child {
				return gauge.NewMeters(gauge.Meter{Label: "disk", Value: 0.5}).
					Styles(gauge.MetersStylesFor(sc, feedback.LineBar, style.Info, style.Danger))
			},
		},
		"split": {
			func() bloom.Child { return gauge.NewSplit(gauge.Part{Label: "used", Value: 1}).Total(2) },
			func(sc style.Scope) bloom.Child {
				return gauge.NewSplit(gauge.Part{Label: "used", Value: 1}).Total(2).Styles(gauge.SplitStylesFor(sc))
			},
		},
		"arc": {
			func() bloom.Child { return gauge.NewArc("cpu").Set(0.5).Tone(style.Info) },
			func(sc style.Scope) bloom.Child {
				return gauge.NewArc("cpu").Set(0.5).Styles(gauge.ArcStylesFor(sc, style.Info))
			},
		},
		"timer": {
			func() bloom.Child {
				return timer.New(time.Minute).Look(timer.Digits).Title("Break").Controls(true).Bar(feedback.LineBar).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return timer.New(time.Minute).Look(timer.Digits).Title("Break").Controls(true).
					Styles(timer.StylesFor(sc, feedback.LineBar, style.Info))
			},
		},
		"display": {
			func() bloom.Child {
				return fig.NewDisplay("12:48").Look(fig.Segment).Tone(style.Success, style.Neutral)
			},
			func(sc style.Scope) bloom.Child {
				return fig.NewDisplay("12:48").Styles(fig.StylesFor(sc, fig.Segment, style.Success, style.Neutral))
			},
		},
		"glyphs": {
			func() bloom.Child { return glyphs.New(icons).Look(glyphs.Named) },
			func(sc style.Scope) bloom.Child { return glyphs.New(icons).Styles(glyphs.StylesFor(sc, glyphs.Named)) },
		},
		"minimap": {
			func() bloom.Child { return newMap().Look(minimap.HalfBlock) },
			func(sc style.Scope) bloom.Child { return newMap().Styles(minimap.StylesFor(sc, minimap.HalfBlock)) },
		},
		"qr": {
			func() bloom.Child { return qr.New("one") },
			func(sc style.Scope) bloom.Child { return qr.New("one").Styles(qr.DefaultStyles(sc)) },
		},
		"plot": {
			func() bloom.Child { return chart.NewPlot().Marker(chart.HalfBlock) },
			func(sc style.Scope) bloom.Child {
				return chart.NewPlot().Styles(chart.PlotStylesFor(sc, chart.HalfBlock))
			},
		},
		"sparkline": {
			func() bloom.Child {
				return chart.NewSparkline(1, 2).Labels(chart.SparkLast).Look(chart.SparkArea).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return chart.NewSparkline(1, 2).Labels(chart.SparkLast).Styles(chart.SparklineStylesFor(sc, chart.SparkArea, style.Info))
			},
		},
		"pie": {
			func() bloom.Child { return chart.NewPie(share).Look(chart.Disc).Marker(chart.HalfBlock) },
			func(sc style.Scope) bloom.Child {
				return chart.NewPie(share).Styles(chart.PieStylesFor(sc, chart.Disc, chart.HalfBlock))
			},
		},
		"stat": {
			func() bloom.Child {
				return chart.NewStat("users", 42).Compare(40, "").Look(chart.StatLarge).Frame(chart.StatFilled).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return chart.NewStat("users", 42).Compare(40, "").Look(chart.StatLarge).
					Styles(chart.StatStylesFor(sc, chart.StatFilled, style.Info))
			},
		},
		"heatmap": {
			func() bloom.Child { return heatmap.New(grid).Look(heatmap.Filled) },
			func(sc style.Scope) bloom.Child {
				return heatmap.New(grid).Styles(heatmap.StylesFor(sc, heatmap.Filled))
			},
		},
		"bar list": {
			func() bloom.Child { return barlist.New(route).Look(barlist.Thin).Tone(style.Info) },
			func(sc style.Scope) bloom.Child {
				return barlist.New(route).Styles(barlist.StylesFor(sc, barlist.Thin, style.Info))
			},
		},
		"gantt": {
			func() bloom.Child { return gantt.New(plan).Look(gantt.Outlined).Tone(style.Info) },
			func(sc style.Scope) bloom.Child {
				return gantt.New(plan).Styles(gantt.StylesFor(sc, gantt.Outlined, style.Info))
			},
		},
		"graph": {
			func() bloom.Child { return graph.New(jobs, needs).Look(graph.Compact).Tone(style.Info) },
			func(sc style.Scope) bloom.Child {
				return graph.New(jobs, needs).Styles(graph.StylesFor(sc, graph.Compact, style.Info))
			},
		},
		"ridge": {
			func() bloom.Child {
				return ridge.New(spread).Look(ridge.Filled).Marker(chart.Octant).Tone(style.Info)
			},
			func(sc style.Scope) bloom.Child {
				return ridge.New(spread).Styles(ridge.StylesFor(sc, ridge.Filled, chart.Octant, style.Info))
			},
		},
		"trace": {
			func() bloom.Child { return trace.New(call).Look(trace.Waterfall).Tones(style.Info) },
			func(sc style.Scope) bloom.Child {
				return trace.New(call).Styles(trace.StylesFor(sc, trace.Waterfall, style.Info))
			},
		},
		"treemap": {
			func() bloom.Child { return treemap.New(sizes).Look(treemap.Soft) },
			func(sc style.Scope) bloom.Child {
				return treemap.New(sizes).Styles(treemap.StylesFor(sc, treemap.Soft))
			},
		},
		"world": {
			func() bloom.Child { return world.New(users).Marker(chart.Octant).Tone(style.Info) },
			func(sc style.Scope) bloom.Child {
				return world.New(users).Styles(world.StylesFor(sc, chart.Octant, style.Info))
			},
		},
		"picture": {
			func() bloom.Child { return picture.New(nil).Alt("one").Caption("two") },
			func(sc style.Scope) bloom.Child {
				return picture.New(nil).Alt("one").Caption("two").Styles(picture.DefaultStyles(sc))
			},
		},
		"viewer": {
			func() bloom.Child { return picture.NewViewer(picture.New(nil).Alt("one")) },
			func(sc style.Scope) bloom.Child {
				return picture.NewViewer(picture.New(nil).Alt("one")).Styles(picture.DefaultViewerStyles(sc))
			},
		},
		"thumbnails": {
			func() bloom.Child { return picture.NewThumbnails(picture.New(nil).Alt("one").Caption("two")) },
			func(sc style.Scope) bloom.Child {
				return picture.NewThumbnails(picture.New(nil).Alt("one").Caption("two")).Styles(picture.DefaultThumbnailsStyles(sc))
			},
		},
		"board": {
			func() bloom.Child {
				return board.New(board.Column{Title: "todo"}).SetItems(board.Item{Title: "api", Column: "todo"}).Look(board.Filled)
			},
			func(sc style.Scope) bloom.Child {
				return board.New(board.Column{Title: "todo"}).SetItems(board.Item{Title: "api", Column: "todo"}).
					Styles(board.StylesFor(sc, board.Filled))
			},
		},
		"cards": {
			func() bloom.Child {
				return cards.New(cards.Items{{Title: "api", Meta: "3 pods"}, {Title: "web"}}).Look(cards.Filled)
			},
			func(sc style.Scope) bloom.Child {
				return cards.New(cards.Items{{Title: "api", Meta: "3 pods"}, {Title: "web"}}).Styles(cards.StylesFor(sc, cards.Filled))
			},
		},
		"checklist": {
			func() bloom.Child {
				return feedback.NewChecklist(feedback.Step{Key: "a", Label: "a"}).Look(feedback.ChecklistBoxed)
			},
			func(sc style.Scope) bloom.Child {
				return feedback.NewChecklist(feedback.Step{Key: "a", Label: "a"}).
					Styles(feedback.ChecklistStylesFor(sc, feedback.ChecklistBoxed))
			},
		},
		"tasks": {
			func() bloom.Child {
				return feedback.NewTasks(feedback.Task{Name: "a", Total: 1}).Look(feedback.TasksLine).Tone(style.Info, style.Danger)
			},
			func(sc style.Scope) bloom.Child {
				return feedback.NewTasks(feedback.Task{Name: "a", Total: 1}).
					Styles(feedback.TasksStylesFor(sc, feedback.TasksLine, style.Info, style.Danger))
			},
		},
		"collection": {
			func() bloom.Child { return collection.New(collection.Strings(services...)) },
			func(sc style.Scope) bloom.Child {
				return collection.New(collection.Strings(services...)).Styles(collection.DefaultStyles(sc))
			},
		},
		"description list": {
			func() bloom.Child { return kv.New(kv.Item{Label: "a", Badges: kv.Tags("b")}).Look(kv.LabelsRight) },
			func(sc style.Scope) bloom.Child {
				return kv.New(kv.Item{Label: "a", Badges: kv.Tags("b")}).Styles(kv.StylesFor(sc, kv.LabelsRight))
			},
		},
		// Its controls follow the theme by themselves, so they're folded away.
		"settings": {
			func() bloom.Child { return props.New(newSettings()).Look(props.Detailed) },
			func(sc style.Scope) bloom.Child {
				return props.New(newSettings()).Styles(props.StylesFor(sc, props.Detailed))
			},
		},
		"rebind": {
			func() bloom.Child { return rebind.New(newKeys()).Only(rebound) },
			func(sc style.Scope) bloom.Child {
				return rebind.New(newKeys()).Only(rebound).Styles(rebind.DefaultStyles(sc))
			},
		},
		"list": {
			func() bloom.Child {
				return list.New(list.Strings(services...)).Look(list.Inverted).Density(list.Comfortable)
			},
			func(sc style.Scope) bloom.Child {
				return list.New(list.Strings(services...)).Styles(list.StylesFor(sc, list.Inverted, list.Comfortable))
			},
		},
		"tree": {
			func() bloom.Child { return tree.New(tree.Strings(services...)).Guides(tree.Rounded).Look(tree.Arrow) },
			func(sc style.Scope) bloom.Child {
				return tree.New(tree.Strings(services...)).
					Styles(tree.StylesFor(sc, tree.Rounded, tree.Arrow, tree.Compact))
			},
		},
		"code": {
			func() bloom.Child { return code.New("one\n\ttwo").Guides(code.AllGuides) },
			func(sc style.Scope) bloom.Child {
				return code.New("one\n\ttwo").Guides(code.AllGuides).Styles(code.DefaultStyles(sc))
			},
		},
		"diff": {
			func() bloom.Child { return diff.New(diff.Compare("a", "a", "one\n", "two\n")).Look(diff.Bars) },
			func(sc style.Scope) bloom.Child {
				return diff.New(diff.Compare("a", "a", "one\n", "two\n")).Styles(diff.StylesFor(sc, diff.Bars))
			},
		},
		"hex": {
			func() bloom.Child { return hex.New([]byte("one\x00\ttwo\xff")).Look(hex.Colored) },
			func(sc style.Scope) bloom.Child {
				return hex.New([]byte("one\x00\ttwo\xff")).Styles(hex.StylesFor(sc, hex.Colored))
			},
		},
		"spreadsheet": {
			func() bloom.Child {
				return spreadsheet.New(spreadsheet.NewSheet([]string{"one", "=1/0"})).Look(spreadsheet.Zebra)
			},
			func(sc style.Scope) bloom.Child {
				return spreadsheet.New(spreadsheet.NewSheet([]string{"one", "=1/0"})).
					Styles(spreadsheet.StylesFor(sc, spreadsheet.Zebra))
			},
		},
		"terminal": {
			func() bloom.Child {
				return terminal.New(ghostty.New, terminal.Shell()).Title("sh").Look(terminal.Bordered)
			},
			func(sc style.Scope) bloom.Child {
				return terminal.New(ghostty.New, terminal.Shell()).Title("sh").
					Styles(terminal.StylesFor(sc, terminal.Bordered))
			},
		},
		"editor": {
			func() bloom.Child { return editor.New("one\ntwo") },
			func(sc style.Scope) bloom.Child {
				e := editor.New("one\ntwo").Styles(editor.DefaultStyles(sc))
				e.View().Styles(code.DefaultStyles(sc))
				return e
			},
		},
		"data": {
			func() bloom.Child {
				return data.New(data.Node{Kind: data.Bool, Value: "true"}).Look(data.Inverted).Guides(false)
			},
			func(sc style.Scope) bloom.Child {
				return data.New(data.Node{Kind: data.Bool, Value: "true"}).Styles(data.StylesFor(sc, data.Inverted, false))
			},
		},
		"timeline": {
			func() bloom.Child {
				return timeline.New(timeline.Event{Actor: "ana", Action: "merged", Body: "one\ntwo"}).
					Look(timeline.Brief).Density(timeline.Comfortable)
			},
			func(sc style.Scope) bloom.Child {
				return timeline.New(timeline.Event{Actor: "ana", Action: "merged", Body: "one\ntwo"}).
					Styles(timeline.StylesFor(sc, timeline.Brief, timeline.Comfortable))
			},
		},
		"files": {
			func() bloom.Child { return files.New(fstest.MapFS{}).Look(files.Tree) },
			func(sc style.Scope) bloom.Child {
				return files.New(fstest.MapFS{}).Look(files.Tree).Styles(files.StylesFor(sc, files.Tree))
			},
		},
		"finder": {
			func() bloom.Child { return finder.New(finder.Item{Text: "a"}).Look(collection.Arrow) },
			func(sc style.Scope) bloom.Child {
				return finder.New(finder.Item{Text: "a"}).Styles(finder.StylesFor(sc, collection.Arrow))
			},
		},
		"table": {
			func() bloom.Child { return table.New(column()).SetRows(services).Look(table.Inverted) },
			func(sc style.Scope) bloom.Child {
				return table.New(column()).SetRows(services).Styles(table.StylesFor(sc, table.Inverted, table.Compact))
			},
		},
	}
}

// TestLooksFollowTheTheme checks that a petal set up with options draws the
// same as one given the equivalent styles, and that it follows changes of
// the theme and of the layer it's drawn on. Styles that a program gives a
// petal must not change with the theme.
func TestLooksFollowTheTheme(t *testing.T) {
	t.Parallel()

	dark, light := newTheme("#101020", "#e0e0f0"), newTheme("#fafafa", "#202020")
	for name, l := range looks() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := bloom.New(bloom.WithTheme(dark))
			draw := func(c bloom.Child) string { return root.Render(30, 6, c) }
			own, fixed := l.options(), l.styles(dark.Scope)
			inDark := draw(own)
			if want := draw(fixed); inDark != want {
				t.Fatalf("its options draw\n%s\nand its styles\n%s", inDark, want)
			}

			root.SetTheme(light)
			if got, want := draw(own), draw(l.styles(light.Scope)); got != want {
				t.Errorf("in a new theme, its options draw\n%s\nand its styles\n%s", got, want)
			}
			if draw(own) == inDark {
				t.Error("it didn't change with the theme")
			}
			if draw(fixed) != inDark {
				t.Error("the styles it was given changed with the theme")
			}

			panel := dark.On(style.Raised)
			inPanel := func(c bloom.Child) string { return draw(bloom.Box(lipgloss.NewStyle(), c).Theme(panel)) }
			if got, want := inPanel(own), draw(bloom.Box(lipgloss.NewStyle(), l.styles(panel))); got != want {
				t.Errorf("on a panel, its options draw\n%s\nand its styles\n%s", got, want)
			}
		})
	}
}

// TestStylesFunc checks that the function is called each time the petal is
// drawn, so its result can depend on more than the theme, and that an option
// set afterwards replaces it.
func TestStylesFunc(t *testing.T) {
	t.Parallel()

	root := bloom.New(bloom.WithTheme(newTheme("#101020", "#e0e0f0")))
	draw := func(c bloom.Child) string { return root.Render(12, 1, c) }
	tone := style.Success
	b := control.NewButton("Go").StylesFunc(func(sc style.Scope) control.ButtonStyles {
		return control.ButtonStylesFor(sc, tone, style.Solid)
	})
	for _, tone = range []style.Tone{style.Success, style.Danger} {
		if got, want := draw(b), draw(control.NewButton("Go").Tone(tone)); got != want {
			t.Errorf("in %v it draws %q, want %q", tone, got, want)
		}
	}
	if got, want := draw(b.Tone(style.Info)), draw(control.NewButton("Go").Tone(style.Info)); got != want {
		t.Errorf("after Tone it draws %q, want %q", got, want)
	}
}

// TestRootPetalsFollowTheTheme checks that petals drawn by the root, over
// the page, follow the root's theme too.
func TestRootPetalsFollowTheTheme(t *testing.T) {
	t.Parallel()

	dark, light := newTheme("#101020", "#e0e0f0"), newTheme("#fafafa", "#202020")
	for name, draw := range map[string]func(root *bloom.Root) func() string{
		"toast": func(root *bloom.Root) func() string {
			s := toast.New(root).Variant(toast.Bar)
			s.Show(toast.Info("hello").Detail("more"))
			return func() string { return root.Render(40, 6, s.Attach(bloom.Text("page"))) }
		},
		"help": func(root *bloom.Root) func() string {
			o := help.NewOverlay(root)
			o.Open()
			return func() string { return root.Render(40, 12, o.Attach(bloom.Text("page"))) }
		},
		"menu": func(root *bloom.Root) func() string {
			m := menu.New(menu.Item{Label: "Open"})
			m.Open()
			return func() string { return root.Render(40, 6, m.Attach(bloom.Text("page"))) }
		},
		"dialog": func(root *bloom.Root) func() string {
			d := overlay.NewDialog(root, "Quit?").Text("Nothing is lost.")
			d.Open()
			return func() string { return root.Render(40, 12, d.Attach(bloom.Text("page"))) }
		},
		"popover": func(root *bloom.Root) func() string {
			p := overlay.NewPopover()
			p.Open()
			return func() string { return root.Render(40, 6, p.Attach(bloom.Text("Filter"), bloom.Text("by name"))) }
		},
		"sheet": func(root *bloom.Root) func() string {
			s := sheet.New("Details")
			s.Open()
			return func() string { return root.Render(60, 12, s.Attach(bloom.Text("page"), bloom.Text("more"))) }
		},
		"tour": func(root *bloom.Root) func() string {
			tr := tour.New(tour.Step{Title: "Welcome"})
			tr.Start()
			return func() string { return root.Render(60, 12, tr.Attach(bloom.Text("page"))) }
		},
		"dialog layer": func(root *bloom.Root) func() string {
			d := overlay.NewDialog(root, "Quit?").Text("Nothing is lost.")
			d.Open()
			return func() string { return root.Render(40, 12, bloom.Overlay(bloom.Text("page"), d.Layer())) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := bloom.New(bloom.WithTheme(dark))
			show := draw(root)
			before := show()
			root.SetTheme(light)
			if show() == before {
				t.Error("it didn't change with the theme")
			}
		})
	}
}

// TestEveryMessageToBoth checks that a key press is handled only once when a
// program gives every message to both the root and every petal. The root
// handles the key, or HandleKey does in a program that doesn't give keys to
// the root.
func TestEveryMessageToBoth(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	root := bloom.New(bloom.WithFocus(&focus))
	in := input.NewText().FocusFrom(&focus)
	wrap := control.NewCheckbox("Wrap").FocusFrom(&focus)
	send := func(k tea.KeyPressMsg) {
		root.Render(20, 4, bloom.Column(in, wrap))
		root.Update(k)
		in.Update(k, root.Frame())
		wrap.Update(k)
	}
	in.Focus()
	send(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := in.Value(); got != "a" {
		t.Errorf("typed %q, want a", got)
	}
	wrap.Focus()
	send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !wrap.Checked() {
		t.Error("space didn't check it, or did it twice")
	}

	in.Focus()
	if _, used := in.HandleKey(tea.KeyPressMsg{Code: 'b', Text: "b"}, root.Frame()); !used || in.Value() != "ab" {
		t.Errorf("HandleKey used it: %v, and the value is %q", used, in.Value())
	}
}

// TestStylesFollowMotion checks that styles cached while the program's
// motion is turned down are made again once it's turned back up.
func TestStylesFollowMotion(t *testing.T) { //nolint:paralleltest // it sets the program's motion.
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	st := styled.New(feedback.DefaultSpinnerStyles)
	for _, level := range []anim.MotionLevel{anim.Reduced, anim.Full} {
		anim.SetMotion(level)
		if got := st.Get().Motion; got != level {
			t.Errorf("motion %v kept styles made for %v", level, got)
		}
	}
}

// Every petal that shows an error can hide it again, to start over.
func TestHideErr(t *testing.T) {
	t.Parallel()

	type checked interface {
		Check() error
		Err() error
		ShowsErr() bool
		HideErr()
	}
	for name, p := range map[string]checked{
		"text":      input.NewText().Required(true),
		"area":      input.NewArea().Required(true),
		"secret":    input.NewSecret().Required(true),
		"pin":       input.NewPIN(4).Required(true),
		"number":    input.NewNumber().Validate(func(float64) error { return errors.New("odd") }),
		"masked":    input.NewMasked(input.DateMask()).Required(true),
		"choice":    control.NewChoice(control.Option[string]{Value: "a"}).Required(true),
		"select":    dropdown.New(dropdown.Option[string]{Value: "a"}).Required(true),
		"combo":     dropdown.NewCombo(dropdown.Option[string]{Value: "a"}).Required(true),
		"tags":      dropdown.NewTags().Required(true),
		"multi":     dropdown.NewMultiSelect(dropdown.Option[string]{Value: "a"}).Required(true),
		"date":      datetime.NewPicker(nil).Required(true),
		"time":      datetime.NewTimeField().Required(true),
		"duration":  datetime.NewDurationField().Required(true),
		"color":     colors.NewField(nil).Required(true),
		"from code": input.NewText().Required(true).SetErr(errors.New("taken")),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for range 2 {
				if p.Check() == nil || !p.ShowsErr() {
					t.Fatalf("error %v, shown: %v, after Check", p.Err(), p.ShowsErr())
				}
				p.HideErr()
				if p.ShowsErr() || p.Err() == nil || p.Err().Error() == "taken" {
					t.Fatalf("error %v, shown: %v, after HideErr", p.Err(), p.ShowsErr())
				}
			}
		})
	}
}

// TestEmptyViews checks that each petal with rows shows the program's own view
// when it has none, and gives it the filter's query.
func TestEmptyViews(t *testing.T) {
	t.Parallel()

	view := func(query string) bloom.Child { return bloom.Text("none for <" + query + ">") }
	for name, draw := range map[string]func(query string) bloom.Child{
		"cards":    func(q string) bloom.Child { return cards.New(nil).EmptyView(view).Filter(q) },
		"list":     func(q string) bloom.Child { return list.New(nil).EmptyView(view).Filter(q) },
		"tree":     func(q string) bloom.Child { return tree.New(nil).EmptyView(view).Filter(q) },
		"table":    func(q string) bloom.Child { return table.New[int]().EmptyView(view).Filter(q) },
		"data":     func(q string) bloom.Child { return data.New().EmptyView(view).Filter(q) },
		"timeline": func(q string) bloom.Child { return timeline.New().EmptyView(view).Filter(q) },
		"settings": func(q string) bloom.Child { return props.New().EmptyView(view).Search(q) },
		"rebind": func(q string) bloom.Child {
			return rebind.New(nil).Only(func(key.Binding) bool { return false }).EmptyView(view).Search(q)
		},
	} {
		for _, q := range []string{"", "zz"} {
			if got := bloom.Render(40, 6, draw(q)); !strings.Contains(got, "none for <"+q+">") {
				t.Errorf("%s, filtered by %q, shows:\n%s", name, q, got)
			}
		}
	}
}
