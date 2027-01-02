// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// moreKey is the key of the row that loads more. No event's key can start with
// the byte it does, unless the program means it to.
const moreKey = "\x00more"

// moreRow is what the row that loads more has in place of an event's index.
const moreRow = -1

// Model is a timeline: events on a vertical rail, under the days they happened
// on, with a cursor over them. It lays out only the events in sight. Make one with
// [New].
type Model struct {
	// sh handles the filter, the focus and the frame around the rows. rows is
	// the same collection as sh.Rows, for short.
	sh   *shell.Model
	rows *collection.Model

	events []Event
	// items are the rows: the events, a heading before each day, and the row
	// that loads more. of has the index of the event that each row is for. For
	// a heading, that's the first of its day.
	items []collection.Item
	of    []int
	// expanded holds the keys of the expanded events.
	expanded map[string]struct{}
	// left is set if events with an even index go to the left of a rail in the
	// middle, and not to the right. It changes as events are added at the
	// start, so that the others stay on their side.
	left bool

	styles  styled.Styles[Styles]
	look    Look
	density Density
	boxed   bool
	drawn   Styles      // the styles of the last layout, which its rows are drawn with
	bodyW   int         // how wide a body was in the last layout, or 0 before there's one
	method  ansi.Method // how the terminal measures text, as of the last layout
	keys    key.Keys[KeyMap]

	exact   bool
	timeFmt func(t, now time.Time) string
	dayFmt  func(day, now time.Time) string
	zone    *time.Location
	now     func() time.Time
	run     int // counts the calls to Start, so that only the last one's ticks count

	more   string // the text of the row that loads more, or empty for no such row
	spin   *feedback.Spinner
	failed error // why loading more failed

	onMove, onActivate func(Ref) tea.Cmd
	onExpand           func(ExpandMsg) tea.Cmd
	onMore             func() tea.Cmd
}

// New returns a timeline of events, in the order they're to be shown, which is
// usually the newest first. It starts focused, with the cursor on the first event,
// all of them folded, and a filter that / opens.
func New(events ...Event) *Model {
	m := &Model{
		keys:     key.NewKeys(DefaultKeyMap()),
		expanded: map[string]struct{}{},
		zone:     time.Local,
		now:      time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.density) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.drawn = m.styles.Get()
	m.spin = feedback.NewSpinner("").
		StylesFunc(func(style.Scope) feedback.SpinnerStyles { return m.drawn.Spinner })
	// The timeline places the rows' scrollbar itself, on the border of its frame
	// if it has one. A filter keeps the order, because it's that of time.
	m.rows = collection.New(nil).HideScrollbar(true).
		Matcher(collection.Contains).KeepOrder(true).
		Render(m.content).RenderInert(m.day).RenderUnder(m.gap).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.rows() }).
		OnMove(func(collection.Event) tea.Cmd { return m.moved() }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.entered(m.of[e.Index]) })
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.drawn.Filter }, m.matchSuffix)
	return m.SetID(bloom.NewID("timeline")).SetEvents(events...)
}

// ID returns the timeline's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.sh.ID }

// SetID sets the timeline's ID, in place of the one [New] made. Use it to give the
// timeline an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.sh.SetID(id); return m }

// SetEvents replaces the events. They aren't copied, so don't change them while
// they show. The cursor and what's expanded stay with their keys. If the event
// under the cursor is gone, the cursor stays on the same row.
func (m *Model) SetEvents(events ...Event) *Model {
	first := m.keyOf(0)
	m.events = slices.Clip(events)
	m.fill(0)
	if first == "" {
		// Without events, the cursor was on the row that loads more, if any.
		m.rows.SetCursor(m.keyOf(0))
	} else if i := slices.IndexFunc(m.items, func(it collection.Item) bool { return it.Key == first }); i >= 0 {
		m.left = m.left != (m.of[i]%2 == 1)
	}
	if len(m.expanded) > 0 {
		kept := make(map[string]struct{}, len(m.expanded))
		for i := range m.items {
			if _, ok := m.expanded[m.items[i].Key]; ok {
				kept[m.items[i].Key] = struct{}{}
			}
		}
		m.expanded = kept
	}
	return m
}

// Prepend adds events before the others, such as those that just happened in a
// timeline with the newest first. The cursor stays on its event.
func (m *Model) Prepend(events ...Event) *Model {
	return m.SetEvents(slices.Concat(events, m.events)...)
}

// Append adds events after the others, such as older ones that were loaded. It
// ends the loading that [Model.OnMore] started. If the cursor is on the row that
// loads more, it goes to the first of the events added.
func (m *Model) Append(events ...Event) *Model {
	m.spin.Finish(feedback.Succeeded)
	m.failed = nil
	n, cur := len(m.events), m.onMoreRow()
	m.events = append(m.events, events...)
	m.fill(n)
	if cur && len(events) > 0 {
		m.rows.SetCursor(m.keyOf(n))
	}
	return m
}

// fill makes the rows of the events from index from on. The rows before those
// stay.
func (m *Model) fill(from int) {
	n := len(m.of)
	for n > 0 && (m.of[n-1] == moreRow || m.of[n-1] >= from) {
		n--
	}
	m.items, m.of = m.items[:n], m.of[:n]
	var day time.Time
	if n > 0 {
		day = m.dayOf(from - 1)
	}
	for i := from; i < len(m.events); i++ {
		e := &m.events[i]
		if d := midnight(e.Time.In(m.zone)); !e.Time.IsZero() && !d.Equal(day) {
			day = d
			m.put(collection.Item{Key: "\x00" + d.Format(time.DateOnly), Text: d.Format(time.DateOnly), Inert: true}, i)
		}
		text := e.text()
		m.put(collection.Item{Key: e.key(text), Text: text}, i)
	}
	if m.more != "" {
		m.put(collection.Item{Key: moreKey}, moreRow)
	}
	m.rows.SetSource(collection.Items(m.items))
	m.sh.Counted()
}

func (m *Model) put(it collection.Item, of int) {
	m.items, m.of = append(m.items, it), append(m.of, of)
}

// dayOf returns the day that event i is under.
func (m *Model) dayOf(i int) time.Time {
	for ; i >= 0; i-- {
		if t := m.events[i].Time; !t.IsZero() {
			return midnight(t.In(m.zone))
		}
	}
	return time.Time{}
}

// keyOf returns the key of event i, or "" if there's no such event.
func (m *Model) keyOf(i int) string {
	if i < 0 || i >= len(m.events) {
		return ""
	}
	e := &m.events[i]
	if e.Key != "" {
		return e.Key
	}
	return e.key(e.text())
}

// Events returns the events, including those that the filter hides.
func (m *Model) Events() []Event { return m.events }

// Title sets the timeline's title. It goes on the top border of the [Styles] Frame
// if that has one, and otherwise on a line above the events.
func (m *Model) Title(s string) *Model { m.sh.Title = s; return m }

// Info sets the text at the other end of the title's line, for example what the
// events are about.
func (m *Model) Info(s string) *Model { m.sh.Info = s; return m }

// Look sets how the events are laid out. The default is [Rail].
func (m *Model) Look(l Look) *Model { m.look = l; return m.restyle() }

// Density sets how much room the events take. The default is [Compact].
func (m *Model) Density(d Density) *Model { m.density = d; return m.restyle() }

func (m *Model) restyle() *Model { m.styles.Reset(); return m }

// Boxed sets whether the timeline is in a box, with the title and the info on its
// top border, and the scrollbar on its right border. Its border is brighter while
// the timeline has the focus. The box also applies to styles set with
// [Model.Styles] and [Model.StylesFunc].
func (m *Model) Boxed(on bool) *Model {
	m.boxed = on
	m.styles.Refresh()
	return m
}

// Styles sets how the timeline looks, in place of the styles of its [Model.Look]
// and [Model.Density]. The styles stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the timeline's styles, in place of those of its
// [Model.Look] and [Model.Density]. It is called each time the timeline is drawn,
// with the theme and the layer it's drawn on (see [bloom.Context.Theme]). If the
// styles are slow to build, fn should keep them until what they're built from
// changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the timeline's own keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys of the collection under the timeline, which move through
// the events and activate them.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.sh.RowKeyMap(km); return m }

// Rebind has the timeline look its keys up in lk by their IDs. That covers its own
// keys, the rows' and the filter's. Use it to apply the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the timeline's node, after the
// timeline's own. They work while the timeline has focus, and help lists them with
// the timeline's own. While the filter is open, the letters they're bound to are
// typed into it instead.
func (m *Model) Keys(hs ...key.Handler) *Model { m.sh.Extra = append(m.sh.Extra, hs...); return m }

// ExactTimes sets whether the times show the time of day, such as "14:02", in
// place of how long ago the events were. The t key switches between the two. The
// whole date and time is always in the tooltip of a time, in a program with
// [bloom.WithTooltips].
func (m *Model) ExactTimes(on bool) *Model { m.exact = on; return m }

// TimeFormat sets fn to return the text for a time that shows how long ago it was,
// in place of [Ago]. If it's longer than [Styles] TimeWidth, it's cut with "…".
func (m *Model) TimeFormat(fn func(t, now time.Time) string) *Model { m.timeFmt = fn; return m }

// DayFormat sets fn to return the heading of a day, given the time of the first
// event under it. By default that's "Today", "Yesterday", the weekday within the
// last week, and otherwise the date, such as "23 Nov" or "2025-11-23". If it's
// longer than [Styles] TimeWidth, it's cut with "…".
func (m *Model) DayFormat(fn func(t, now time.Time) string) *Model { m.dayFmt = fn; return m }

// Zone sets the time zone of the times, which also says when a day starts. The
// default is [time.Local].
func (m *Model) Zone(loc *time.Location) *Model {
	m.zone = loc
	m.fill(0)
	return m
}

// Clock sets the function that tells the time now. The default is [time.Now].
func (m *Model) Clock(now func() time.Time) *Model { m.now = now; return m }

// More sets the text of a row after the last event that loads more of them, such
// as "load 20 more". Empty text removes the row, for example once there are no
// more. See [Model.OnMore].
func (m *Model) More(text string) *Model {
	was := m.more != ""
	m.more = text
	if text == "" {
		m.spin.Finish(feedback.Canceled)
		m.failed = nil
	}
	if was != (text != "") {
		m.fill(len(m.events))
	}
	return m
}

// OnMore sets fn to run when the row of [Model.More] is activated. Without it, the
// timeline sends a [MoreMsg]. The row shows that events are loading until they're
// given to [Model.Append], or until [Model.LoadFailed] is called.
func (m *Model) OnMore(fn func() tea.Cmd) *Model { m.onMore = fn; return m }

// LoadMore loads more events, as activating the row of [Model.More] does. It does
// nothing without that row, or while events are loading.
func (m *Model) LoadMore() tea.Cmd {
	if m.more == "" || m.Loading() {
		return nil
	}
	m.failed = nil
	spin := m.spin.Start()
	if m.onMore != nil {
		return tea.Batch(spin, m.onMore())
	}
	return tea.Batch(spin, send(MoreMsg{ID: m.sh.ID}))
}

// Loading reports whether more events are being loaded.
func (m *Model) Loading() bool { return m.spin.Spinning() }

// LoadFailed says that loading more events didn't work. The row that loads more
// shows err, and tries again when it's activated.
func (m *Model) LoadFailed(err error) *Model {
	m.spin.Finish(feedback.Failed)
	m.failed = err
	return m
}

// Filterable sets whether / opens the filter. The filter is a line above the
// events, and shows only the events whose sentences have each word that's typed
// into it. It doesn't search their bodies, or events that aren't loaded. It's on by
// default. Turning it off clears the filter.
func (m *Model) Filterable(on bool) *Model { m.sh.SetFilterable(on); return m }

// Filter shows only the events that match query, under their days. The filter's
// line shows query, but isn't opened for typing.
func (m *Model) Filter(query string) *Model { m.sh.SetFilter(query); return m }

// Query returns the filter's query.
func (m *Model) Query() string { return m.rows.Query() }

// Filtering reports whether the filter is open for typing.
func (m *Model) Filtering() bool { return m.sh.Filtering() }

// OpenFilter opens the filter for typing, as / does.
func (m *Model) OpenFilter() *Model { m.sh.OpenFilter(); return m }

// ApplyFilter closes the filter for typing and keeps what it shows, as enter does
// while typing.
func (m *Model) ApplyFilter() *Model { m.sh.ApplyFilter(); return m }

// ClearFilter clears the filter and closes it, as esc does.
func (m *Model) ClearFilter() *Model { m.sh.ClearFilter(); return m }

// Matcher sets how the filter matches events. Use [collection.Contains], the
// default, [collection.Fuzzy], or a matcher of the program's own.
func (m *Model) Matcher(fn collection.Matcher) *Model {
	m.rows.Matcher(fn)
	m.sh.Counted()
	return m
}

// matchSuffix returns the text at the end of the filter's line: how many events
// matched, of how many there are.
func (m *Model) matchSuffix() string {
	return strconv.Itoa(m.rows.Matches()) + " of " + strconv.Itoa(len(m.events))
}

// HideScrollbar sets whether the scrollbar is left out of the timeline's layout.
// Use it to place [Model.Scrollbar] somewhere else.
func (m *Model) HideScrollbar(hide bool) *Model { m.sh.NoScrollbar = hide; return m }

// Scrollbar returns the timeline's scrollbar, for placing somewhere other than
// where the timeline puts it. Use it with [Model.HideScrollbar]. ctx is the context
// of the layout the scrollbar is placed in.
func (m *Model) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	return m.sh.Scrollbar(ctx, m.styles.Beside(ctx).Rows.Scrollbar)
}

// Empty sets the text that shows when there are no events. hint shows under it, and
// says what to do about it. An empty hint shows nothing.
func (m *Model) Empty(text, hint string) *Model { m.sh.Empty, m.sh.EmptyHint = text, hint; return m }

// NoMatch sets the text that shows when the filter matches nothing. The query goes
// after it.
func (m *Model) NoMatch(text string) *Model { m.sh.NoMatch = text; return m }

// EmptyView sets fn to return what shows in place of the rows while there are
// none, such as a [bloomfx.dev/petals/feedback/blank.Slate] with a button.
// query is what the filter has, or "" without a filter. If fn returns nil, the
// text of [Model.Empty] or [Model.NoMatch] shows. fn runs each time the
// timeline is drawn without rows.
//
// With [Model.FocusFrom], the keys of the view work only while the timeline has the
// focus. Don't give the view a focus of its own, or the focus is lost with it
// once there are events.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model {
	m.sh.EmptyView = fn
	return m
}

// FocusFrom has the timeline take its focus from f, the model's focus. The timeline
// is focused while f has its ID. This also makes its node focusable, so
// [bloom.Root] routes keys to it only while it's focused, and a click focuses it if
// the Root has [bloom.WithFocus].
//
// Without it, the timeline keeps its own focus, which only [Model.Focus] and
// [Model.Blur] change.
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.sh.FocusFrom(f); return m }

// Focus focuses the timeline.
func (m *Model) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the timeline.
func (m *Model) Blur() { m.sh.Blur() }

// Focused reports whether the timeline has focus.
func (m *Model) Focused() bool { return m.sh.Focused() }

// Collection returns the collection under the timeline. Use it for what the
// timeline has no method for, for example to move the cursor with
// [collection.Model.Step]. Its rows are the events, the headings of the days, and
// the row that loads more. Set its keys, styles, source, rendering and hooks
// through the timeline instead.
func (m *Model) Collection() *collection.Model { return m.rows }

// at returns the index of the event under the cursor, or -1 if there's none.
func (m *Model) at() int {
	if r, ok := m.rows.Cursor(); ok {
		return m.of[r.Index] // moreRow is -1 too
	}
	return -1
}

// onMoreRow reports whether the cursor is on the row that loads more.
func (m *Model) onMoreRow() bool {
	r, ok := m.rows.Cursor()
	return ok && r.Key == moreKey
}

// Cursor returns the event under the cursor, its key, and whether there is one.
// There is none while the cursor is on the row that loads more.
func (m *Model) Cursor() (Event, string, bool) {
	i := m.at()
	if i < 0 {
		return Event{}, "", false
	}
	return m.events[i], m.keyOf(i), true
}

// SetCursor moves the cursor to the event with key k, and reports whether that
// event is shown. If it isn't, the cursor stays. It doesn't run OnMove.
func (m *Model) SetCursor(k string) bool { return m.rows.SetCursor(k) }

// Expanded reports whether the event with key k shows its details.
func (m *Model) Expanded(k string) bool { _, ok := m.expanded[k]; return ok }

// SetExpanded expands or folds the events with keys ks. It doesn't run OnExpand.
func (m *Model) SetExpanded(expanded bool, ks ...string) *Model {
	for _, k := range ks {
		if expanded {
			m.expanded[k] = struct{}{}
		} else {
			delete(m.expanded, k)
		}
	}
	return m
}

// foldable reports whether event i has more to show than it does while it's
// folded. That's where it has an arrow.
func (m *Model) foldable(i int) bool {
	e := &m.events[i]
	if e.Child != nil {
		return true
	}
	first, more := firstLine(e.Body)
	return first != "" && (more || !m.drawn.Preview || m.bodyW > 0 && m.method.StringWidth(first) > m.bodyW)
}

// longLine is how many bytes of a body's first line are looked at while it's
// folded, which is more than fit on a line. A body can be one very long line, and
// each frame measures it.
const longLine = 2048

// firstLine returns the first line of body, or the start of a very long one, and
// whether there's more. It has spaces for tabs, as they're drawn, so that its width
// is right.
func firstLine(body string) (first string, more bool) {
	first, rest, _ := strings.Cut(strings.Trim(body, "\r\n"), "\n")
	first, more = strings.TrimSuffix(first, "\r"), rest != ""
	if len(first) > longLine {
		first, more = first[:longLine], true
	}
	return strings.ReplaceAll(first, "\t", "    "), more
}

// Ref is an event of a timeline that something happened to.
type Ref struct {
	// ID is the timeline's ID.
	ID bloom.ID
	// Key is the event's key, and Event the event.
	Key   string
	Event Event
	// Index is the event's position among the timeline's events.
	Index int
}

// MoveMsg is sent when the cursor moves onto another event, unless [Model.OnMove]
// is set.
type MoveMsg struct{ Ref }

// ActivateMsg is sent when an event is activated, unless [Model.OnActivate] is set.
type ActivateMsg struct{ Ref }

// ExpandMsg is sent when an event is expanded or folded, unless [Model.OnExpand] is
// set.
type ExpandMsg struct {
	Ref

	Expanded bool
}

// MoreMsg asks the program for more events, unless [Model.OnMore] is set. Give them
// to [Model.Append], or say why there are none with [Model.LoadFailed].
type MoreMsg struct{ ID bloom.ID }

// OnMove sets fn to run when the cursor moves onto another event. Without it, the
// timeline sends a [MoveMsg].
func (m *Model) OnMove(fn func(r Ref) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when an event is activated, for example to open what
// it's about. The o key and a click on an event's target do that, and so do enter
// and a click on an event with nothing to expand. Without it, the timeline sends an
// [ActivateMsg].
func (m *Model) OnActivate(fn func(r Ref) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnExpand sets fn to run when an event is expanded or folded, for example to read
// its details the first time. Without it, the timeline sends an [ExpandMsg].
func (m *Model) OnExpand(fn func(msg ExpandMsg) tea.Cmd) *Model { m.onExpand = fn; return m }

func (m *Model) ref(i int) Ref {
	return Ref{ID: m.sh.ID, Key: m.keyOf(i), Event: m.events[i], Index: i}
}

func send(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

// moved runs OnMove for the event under the cursor.
func (m *Model) moved() tea.Cmd {
	i := m.at()
	switch {
	case i < 0:
		return nil
	case m.onMove != nil:
		return m.onMove(m.ref(i))
	}
	return send(MoveMsg{m.ref(i)})
}

// entered handles enter and a click on event i, or on the row that loads more.
func (m *Model) entered(i int) tea.Cmd {
	switch {
	case i == moreRow:
		return m.LoadMore()
	case m.foldable(i):
		return m.toggle(i)
	}
	return m.activate(i)
}

func (m *Model) activate(i int) tea.Cmd {
	if m.onActivate != nil {
		return m.onActivate(m.ref(i))
	}
	return send(ActivateMsg{m.ref(i)})
}

// toggle expands event i, or folds it.
func (m *Model) toggle(i int) tea.Cmd {
	msg := ExpandMsg{Ref: m.ref(i)}
	msg.Expanded = !m.Expanded(msg.Key)
	m.SetExpanded(msg.Expanded, msg.Key)
	if m.onExpand != nil {
		return m.onExpand(msg)
	}
	return send(msg)
}

// clicked moves the cursor to the event with key k, and then runs do with its
// index, if do isn't nil. It's for the parts of a row that do something of their
// own.
func (m *Model) clicked(k string, do func(i int) tea.Cmd) tea.Cmd {
	was := m.at()
	if !m.rows.SetCursor(k) {
		return nil
	}
	var cmds []tea.Cmd
	if m.at() != was {
		cmds = append(cmds, m.moved())
	}
	if do != nil && m.at() >= 0 {
		cmds = append(cmds, do(m.at()))
	}
	return tea.Batch(cmds...)
}

// tickMsg says that a minute has passed since the timeline was started, or since
// the last one.
type tickMsg struct {
	m   *Model
	run int
}

// Start has the program drawn again each minute, so that the times and the names of
// the days stay right. Return the command, for example from Init, and pass the
// timeline every message.
func (m *Model) Start() tea.Cmd {
	m.run++
	return m.tick()
}

func (m *Model) tick() tea.Cmd {
	msg := tickMsg{m, m.run}
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return msg })
}

// Update handles a message, and reports whether it used it. f is the frame on
// screen. Pass it every message, for the minutes that pass (see [Model.Start]), the
// spinner that shows while events load, and text that the terminal pastes into the
// open filter. It ignores key presses, which reach the timeline's node through
// [bloom.Root.Update], or [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if t, ok := msg.(tickMsg); ok && t.m == m {
		if t.run != m.run {
			return nil, true
		}
		return m.tick(), true
	}
	if cmd, used := m.spin.Update(msg); used {
		return cmd, true
	}
	return m.sh.Update(msg, f)
}

// HandleKey handles key press k with the timeline's keys, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program that
// routes keys itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.sh.HandleKey(k, f, m.handlers)
}
