// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package nav holds the petals for finding the way around a program: [Tabs],
// which switch between views, [Breadcrumbs], which show where the user is in a
// hierarchy, a [Stepper], which shows the steps of a flow, a [Paginator], which
// goes through pages, a [Split], which shows two panes with a divider to move
// between them, and a [StatusBar], which shows the program's state on one line.
//
// The look of tabs marks the active tab with an underline, a pill, a folder's
// tab, a powerline, brackets on a box's border, or a bar down a sidebar:
//
//	pages := nav.NewTabs(
//		nav.Tab[page]{Value: pageServices, Label: "Services"},
//		nav.Tab[page]{Value: pageDeploys, Label: "Deploys", Badge: "3", Tone: style.Warning},
//		nav.Tab[page]{Value: pageLogs, Label: "Logs"},
//	)
//
// The program decides what each tab shows, by reading [Tabs.Value]:
//
//	switch p, _ := m.pages.Value(); p {
//	case pageServices:
//		body = m.services
//	// ...
//	}
//
// # Tab looks
//
// [Tabs.Look] picks one of seven [TabsLook]s, by default [Underline], and
// [Tabs.Tone] sets the [style.Tone] of the active tab:
//
//	underline      Services  Deploys 3  Logs  Settings
//	               ──────────━━━━━━━━━━━──────────────────
//
//	pill           Services [Deploys 3] Logs   Settings      (on a fill)
//	compact pill   Services [Deploys 3] Logs Settings        (on a fill)
//
//	folder                   ╭───────────╮
//	                Services │ Deploys 3 │  Logs    Settings
//	               ──────────╯           ╰──────────────────
//
//	powerline      Services [Deploys 3] Logs   Settings     (on a bar)
//
//	on-border      ╭─ Services [Deploys 3] Logs  Settings ───╮
//	               │                                         │
//
//	vertical         Services
//	               ▌ Deploys      3                          (on a fill)
//	                 Logs
//
// [CompactPill] sets the tabs a cell apart, and pads only the active one, to
// widen its fill. The tabs after the active one move over to make room. The
// row is equally wide whichever tab is active, so it never takes more room
// when the tabs switch. The other looks never move a tab. On a border, for
// example, every tab keeps room for the brackets.
//
// The underline of [Underline] and the bar of [Vertical] glide to the tab
// that becomes active, with the motion of [style.MotionChange]. With
// motion reduced or off, they move at once. They glide on a layer that
// the [bloom.Root] moves, so pass the Root every message, as for any
// layout animation.
//
// Put [OnBorder] tabs on a box's border with [bloom.BoxNode.Edge]:
//
//	bloom.Box(panel, list).Edge(bloom.Top, bloom.Start, m.views)
//
// # Tabs
//
// [Tab.Badge] is short text after the label, such as a count of what's
// unread or failing. It is drawn in [Tab.Tone].
//
// [Tab.Closable] shows a close mark after the label. A click on the mark
// asks to close the tab, as do a middle click on the tab and
// [TabsKeyMap.Close]. [Tab.Modified] marks a tab with changes, such as an
// unsaved file. The modified mark takes the place of the close mark, which
// shows again while the pointer is over the tab, as in editors.
//
// The tabs never close a tab themselves. They run [Tabs.OnClose], or send a
// [CloseMsg] without it. The owner then removes the tab with [Tabs.Remove],
// or asks first, for example whether to save its changes.
//
// [Tab.Disabled] shows a tab that can't be switched to. It is drawn subtle,
// with [Tab.Why] as its tooltip. [Tab.Tip] is the tooltip of any other tab,
// such as the whole path of a file.
//
// [Tabs.Tabs] returns the tabs themselves. Change one in place, such as its
// badge, and the change shows the next time the tabs are drawn.
//
// # Switching tabs
//
// A click on a tab switches to it, and the wheel over the tabs switches to
// the tab before or after.
//
// If the tabs don't all fit, as many as fit are shown around the active
// one, with a marker such as "‹" on each side that has more. A click on a
// marker switches to the nearest hidden tab, and its tooltip lists the
// hidden tabs. The markers of [Vertical] tabs also say how many are hidden,
// such as "↓ 3".
//
// When the user switches tabs, the tabs run [Tabs.OnChange], or send a
// [TabMsg] without it. A program switches them with [Tabs.SetValue] and
// [Tabs.Select], which send nothing.
//
// Some keys work wherever the focus is, because they are bound on a node
// around the tabs. Something else can take them first, such as a text input
// typing a digit. With [Tabs.FocusFrom], the tab key also stops at the tabs,
// and the arrows switch tabs while the tabs have focus, as in a browser's
// tab list. These are the bindings of [DefaultTabsKeyMap], by ID:
//
//	tabs.prev            [          switch to the tab before, going round
//	tabs.next            ]          switch to the tab after, going round
//	tabs.jump-1 … -9     1 … 9      switch to one of the first nine tabs
//	tabs.close           ctrl+w     ask to close the active tab
//	tabs.left, .right    ←/h, →/l   with focus, the tab before or after
//	tabs.up, .down       ↑/k, ↓/j   with focus, the same, for vertical tabs
//	tabs.first, .last    home, end  with focus, the first or last tab
//
// At the first and last tab, the arrows leave the key to the nodes around
// the tabs. So do arrows in the other direction, such as up and down for
// tabs laid out across.
//
// [TabsKeyMap.FocusedOnly] turns off the keys that work wherever the focus
// is. Use it for tabs that should leave those keys to others, such as the
// tabs within a page:
//
//	views.KeyMap(nav.DefaultTabsKeyMap().FocusedOnly())
//
// The keys are bound on the tabs' nodes, and [bloom.Root.Update] routes key
// presses to them, so the program's Update needs nothing for them. A program
// that routes keys itself gives them to [Tabs.HandleKey].
//
// # Tab styles
//
// [TabsStyles] is for looks that [Tabs.Look] and [Tabs.Tone] don't give. It
// holds how each tab looks in each state, and the styles of the tabs' marks,
// rule, indicator, folder frame, bar and overflow markers. Make one from a
// [style.Scope], a look and a tone with [TabsStylesFor], and set it with
// [Tabs.Styles] or [Tabs.StylesFunc].
//
// Where colors can't show, the active tab is still set apart by the
// indicator, the brackets, a folder's frame, or a fill in reverse video. The
// focus is shown by an underline.
//
// # Breadcrumbs
//
// [Breadcrumbs] are one row with a [Crumb] for each level of a hierarchy, from
// the root to where the user is. A click on a crumb goes up to it. The last one
// is where the user is, so it's bold, and not a link:
//
//	m.path = nav.NewBreadcrumbs(
//		nav.Crumb[string]{Value: "acme"},
//		nav.Crumb[string]{Value: "payments"},
//		nav.Crumb[string]{Value: "production", Siblings: m.environments},
//		nav.Crumb[string]{Value: "gw", Label: "api-gateway"},
//	).OnGo(func(msg nav.CrumbMsg[string]) tea.Cmd {
//		return m.open(msg.Index, msg.Value)
//	})
//
// A crumb with [Crumb.Siblings] has a "▾" after it. A click on that lists the
// places at its level, starting on the crumb itself, to switch to another. On
// the last crumb, a click on the label does too.
//
// [Breadcrumbs.Look] picks what goes between the crumbs. By default, that's
// [CrumbChevron]:
//
//	chevron   acme › payments › production ▾ › api-gateway
//	slash     acme / payments / production ▾ / api-gateway
//	angle     acme ❯ payments ❯ production ▾ ❯ api-gateway
//	folded    acme › … › api-gateway
//
// If the crumbs don't all fit, those after the first fold into a "…", as many
// as it takes. A click on it lists them, and its tooltip names them. With less
// room still, the first one folds too, and then the last one is cut.
//
// When the user picks a crumb or a sibling, the breadcrumbs run
// [Breadcrumbs.OnGo], or send a [CrumbMsg] without it. Both say which level to
// go to, and the value there. The breadcrumbs never change the path themselves.
// The program does, with [Breadcrumbs.SetCrumbs], which it can call each time in
// View. [Breadcrumbs.Up] goes up a level, for a key of the program's own.
//
// The breadcrumbs have a menu. Pass them every message, with the frame on
// screen, so that it closes when it should:
//
//	cmd, _ := m.path.Update(msg, m.ui.Frame())
//
// With [Breadcrumbs.FocusFrom], the tab key stops at the breadcrumbs. These are
// the bindings of [DefaultBreadcrumbsKeyMap], by ID, which work while the
// breadcrumbs have focus:
//
//	breadcrumbs.left, .right    ←/h, →/l      the crumb before or after
//	breadcrumbs.first, .last    home, end     the first or last crumb
//	breadcrumbs.go              enter, space  go to the crumb
//	breadcrumbs.menu            down          list the crumb's siblings
//	breadcrumbs.up              backspace     go up a level
//
// On the "…" and on the last crumb, enter opens the menu, whose keys are those
// of [menu.KeyMap]. [Breadcrumbs.Menu] returns the menu, to change its look.
//
// [BreadcrumbsStyles] is for looks that [Breadcrumbs.Look] and
// [Breadcrumbs.Tone] don't give. Make one with [BreadcrumbsStylesFor].
//
// # The stepper
//
// A [Stepper] shows the [Step]s of a flow, with where the user is and what's
// left. The line between the steps fills as they are finished:
//
//	m.steps = nav.NewStepper(
//		nav.Step{Label: "Source"},
//		nav.Step{Label: "Build", Detail: "go build ./cmd/api"},
//		nav.Step{Label: "Secrets", Optional: true},
//		nav.Step{Label: "Review"},
//	)
//
// The program decides what each step shows, by reading [Stepper.Index]. Its
// buttons go through the steps with [Stepper.Next], [Stepper.Prev] and
// [Stepper.Skip], which does nothing on a step that isn't [Step.Optional].
// Next on the last step finishes the flow, as [Stepper.Finished] reports.
//
// [Stepper.Look] picks one of four [StepperLook]s, by default [StepperNumbers],
// and [Stepper.Tone] sets the [style.Tone] of the current step:
//
//	numbers    ✓ ━━━━━━━━━━━ ✗ ──────────(3)──────────(4)
//	          Source        Build        Secrets?     Review
//
//	dots      ●━━━━━●━━━━━◉─────○  step 3 of 4
//
//	inline    ✓ Source ━━━━ ◉ Build ──── ○ Secrets? ──── ○ Review
//
//	vertical  ✓ Source
//	          ┃ main
//	          ◉ Build
//	          │ go build ./cmd/api
//	          ○ Secrets optional
//
// [StepperVertical] shows each [Step.Detail] under its label, and the other looks
// show it as the step's tooltip. With less room, the steps show only the label of
// the current one, and then only the current step. A vertical stepper shows only
// the current detail, and then only the steps around the current one.
//
// A step is done once the user has gone past it, and stays done when they go
// back. Set [Step.State] for what the stepper can't know, such as [StepError].
// [Stepper.Steps] returns the steps themselves, to change in place:
//
//	m.steps.Steps()[build].State = nav.StepError
//
// A click on a finished step goes back to it. The user can go ahead only past
// steps that are done or optional, or to any step with [Stepper.AnyOrder].
// [Stepper.Disabled] keeps them on the step, for example while it runs.
//
// When the step changes, the stepper runs [Stepper.OnChange], or sends a
// [StepMsg] without it. [Stepper.Select] and [Stepper.Reset] send nothing.
// To check a step before the user leaves it by a click or a key, set
// [Stepper.OnGo]. It runs in place of going there, and calls [Stepper.Go] if
// the user may.
//
// With [Stepper.FocusFrom], the tab key stops at the stepper. These are the
// bindings of [DefaultStepperKeyMap], by ID, which work while it has focus:
//
//	stepper.left, .right    ←/h, →/l   the step before or after
//	stepper.up, .down       ↑/k, ↓/j   the same, for a vertical stepper
//	stepper.first, .last    home, end  the first or last step that can be gone to
//
// [StepperStyles] is for looks that [Stepper.Look] and [Stepper.Tone] don't
// give, such as other marks. Make one with [StepperStylesFor].
//
// # The paginator
//
// A [Paginator] shows which page of a list the user is on, and goes to others.
// Tell it how many items there are, and how many a page has:
//
//	m.pages = nav.NewPaginator(len(m.rows)).SetSize(25)
//
// The program shows the items of the page, whose indexes [Paginator.Bounds]
// returns:
//
//	from, to := m.pages.Bounds()
//	return bloom.Column(bloom.Fill(m.table(m.rows[from:to])), m.pages)
//
// Without [Paginator.SetSize], a page has one item, as in a carousel. The total is
// then the number of pages, and [Paginator.Index] says which one to show.
//
// [Paginator.Look] picks one of three [PaginatorLook]s, by default
// [PaginatorNumbers], and [Paginator.Tone] sets the [style.Tone] of the current
// page:
//
//	numbers    ‹ prev  1  …  5  6 [7] 8  9  …  12  next ›
//	dots       ○ ○ ○ ● ○
//	compact    ‹  7 / 12 ›
//
// Clicks go to a page, or to the one before or after. The buttons don't move when
// the page changes, so the pointer can stay on one. Where there's little room, the
// paginator drops the labels of the buttons, then the range below, then pages,
// and then shows the compact look.
//
// [Paginator.Sizes] puts a select of how many items a page has before the pages,
// and [Paginator.Range] puts text there that says which ones it shows, such as
// that of [PageRange]:
//
//	m.pages.Sizes(10, 25, 50).Range(nav.PageRange)
//
//	Rows  25  ▾    101–125 of 288    ‹  5 / 12 ›
//
// Another size keeps the first item of the page in sight.
//
// A click on a "…" or on the "7 / 12" opens a field in place of the pages, to type
// the number of the one to go to. So does [Paginator.Jump]. A number past the end
// goes to the last page. [Paginator.Jumps] turns the field off:
//
//	Go to  7    of 12  ⏎
//
// When the user goes to another page or picks another size, the paginator runs
// [Paginator.OnChange], or sends a [PageMsg] without it. [Paginator.Select],
// [Paginator.SetSize] and [Paginator.SetTotal] send nothing.
//
// The select has a menu, and the field closes when the focus leaves it. Pass the
// paginator every message, with the frame on screen:
//
//	cmd, _ := m.pages.Update(msg, m.ui.Frame())
//
// With [Paginator.FocusFrom], the tab key stops at the paginator. While it has
// focus, the wheel turns the pages too. These are the bindings of
// [DefaultPaginatorKeyMap], by ID. The first three work wherever the focus is,
// unless something else takes the key first, such as a text input:
//
//	paginator.prev, .next      p, n       the page before or after
//	paginator.jump             g          type the number of a page
//	paginator.cancel           esc        in the field, close it
//	paginator.left, .right     ←/h, →/l   with focus, the page before or after
//	paginator.first, .last     home, end  with focus, the first or last page
//
// The field and the select also have the keys of [input.TextKeyMap] and
// [dropdown.SelectKeyMap]. [PaginatorKeyMap.FocusedOnly] turns off the first
// three, for a page with more than one paginator.
//
// [PaginatorStyles] is for looks that [Paginator.Look] and [Paginator.Tone] don't
// give, such as other dots or labels. Make one with [PaginatorStylesFor].
//
// # Split panes
//
// A [Split] shows two panes, side by side or with [Split.Stacked] one above the
// other. The user drags the divider between them, and a double click on it goes
// back to the size of [Split.Start]. Keep the split in the model, and set its
// panes in View:
//
//	m.split = nav.NewSplit(nil, nil).Start(0.3).Min(16, 30).Collapsible(true, false)
//
//	return m.split.SetPanes(m.files, m.editor) // in View
//
// A pane can be another split, for more than two. [Split.Look] picks one of three
// [SplitLook]s, by default [SplitLine]:
//
//	line       │       thick      ┃       dots       │
//	           ┃                  ┃                  │
//	     files ┃ editor     files ┃ editor     files ⋮ editor
//	           ┃                  ┃                  │
//	           │                  ┃                  │
//
// No pane gets smaller than its [Split.Min]. Where there's no room for both, only
// the pane of [Split.Keep] shows. The split remembers what the user chose, so in a
// larger terminal the panes have their sizes back.
//
// The panes of [Split.Collapsible] collapse too, as the divider is dragged more than
// halfway over the smallest size. The divider stays, with a mark that points to where
// the pane opens. A click on it, a drag or a key brings the pane back at the size it
// had. [Split.Toggle] is for a key of the program's own, wherever the focus is:
//
//	key.Do(keys.Sidebar, func() tea.Cmd { return m.split.Toggle(nav.SplitFirst) })
//
// When the sizes change, the split runs [Split.OnChange], or sends a [SplitMsg]
// without it. Save its Ratio and Collapsed once it's Done, and pass them to
// [Split.SetRatio] and [Split.SetCollapsed] when the program runs again. Those two
// send nothing, and [Split.Resize], [Split.Collapse] and [Split.Expand] do.
//
// The divider glides there for a key and for the program, unless motion is off. It
// never does while it's dragged.
//
// With [Split.FocusFrom], the tab key stops at the divider. These are the bindings of
// [DefaultSplitKeyMap], by ID. All need the focus:
//
//	split.left, .right         ←/h, →/l   move the divider a cell
//	split.up, .down            ↑/k, ↓/j   move the divider of stacked panes a cell
//	split.big-less, .big-more  shift+←/→  move it five cells, or with shift+↑/↓
//	split.min, .max            home, end  make the first pane as small or large as it gets
//	split.reset                enter      go back to the size it started with
//	split.collapse, .expand    space      collapse a pane, or bring it back
//
// [SplitStyles] is for looks that [Split.Look] and [Split.Tone] don't give, such as
// other glyphs or a longer grip. Make one with [SplitStylesFor].
//
// # The status bar
//
// A [StatusBar] is one row of [Segment]s, at the left, in the center and at
// the right. Keep the bar in the model, and set its segments in View:
//
//	return bloom.Column(
//		bloom.Fill(body),
//		m.status.Left(
//			nav.Segment{Text: "NORMAL", Short: "N", Tone: style.Primary, Badge: true, Weight: 2},
//			nav.Segment{Text: "⎇ " + m.branch, OnClick: m.pickBranch},
//			nav.Segment{Text: m.path, MinWidth: 12, Weight: 1},
//		).Center(
//			nav.Segment{Child: m.spinner, Text: "2 tasks", Short: "2", Tone: style.Info, Hidden: m.tasks == 0},
//		).Right(
//			nav.Segment{Text: m.clock.Text()},
//		),
//	)
//
// [StatusBar.Look] picks one of three [StatusBarLook]s, by default
// [StatusFlat]:
//
//	flat       [NORMAL] main │ main.go    ⠴ 2 tasks       Ln 142 │ 14:02
//	powerline  [NORMAL]▶ main ▶ main.go ▶  ⠴ 2 tasks   ◀ Ln 142 ◀ 14:02
//	pills      [NORMAL] [main] [main.go]  [⠴ 2 tasks]   [Ln 142] [14:02]
//
// As the bar gets narrower, the segments with a [Segment.MinWidth] are cut
// first. Then segments switch to their [Segment.Short] text, and then they are
// left out, those with the lowest [Segment.Weight] first.
//
// [Segment.Child] puts another petal in the bar:
//
//   - A [help.Bar] shows the keys that work now. Give it a MinWidth, and it
//     leaves out hints before other segments give way:
//     nav.Segment{Child: m.hints, MinWidth: 20}.
//   - A [feedback.Spinner] without a label, before the text, shows work in the
//     background. Give it the segment's tone.
//   - A [bloom.TooltipSink] shows the tooltip of what's under the pointer. It
//     takes all the room there is, so give it a MinWidth.
//
// A [Clock] is the text of the time, or of the time left in a session. It has
// the program drawn again when that text changes:
//
//	m.ttl = nav.NewCountdown(expires)                      // "28m"
//	return tea.Batch(m.ui.Init(), m.ttl.Start())           // in Init
//	cmd, _ := m.ttl.Update(msg)                            // in Update
//	nav.Segment{Text: "ttl " + m.ttl.Text(), OnClick: m.renew} // in View
//
// The status bar has no keys and takes no focus. Bind what a segment's
// OnClick does to a key of the program's own.
//
// [style.Tone]: https://pkg.go.dev/bloomfx.dev/bloom/style#Tone
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [style.MotionChange]: https://pkg.go.dev/bloomfx.dev/bloom/style#MotionChange
// [bloom.Root]: https://pkg.go.dev/bloomfx.dev/bloom#Root
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.BoxNode.Edge]: https://pkg.go.dev/bloomfx.dev/bloom#BoxNode.Edge
// [bloom.TooltipSink]: https://pkg.go.dev/bloomfx.dev/bloom#TooltipSink
// [menu.KeyMap]: https://pkg.go.dev/bloomfx.dev/petals/nav/menu#KeyMap
// [input.TextKeyMap]: https://pkg.go.dev/bloomfx.dev/petals/input#TextKeyMap
// [dropdown.SelectKeyMap]: https://pkg.go.dev/bloomfx.dev/petals/control/dropdown#SelectKeyMap
// [help.Bar]: https://pkg.go.dev/bloomfx.dev/petals/help#Bar
// [feedback.Spinner]: https://pkg.go.dev/bloomfx.dev/petals/feedback#Spinner
package nav
