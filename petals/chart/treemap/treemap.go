// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Coloring is what the colors of the tiles say. Items with a [Item.Tone] have that
// color with any of them.
type Coloring uint8

const (
	// ByBranch gives each item in the one zoomed into a color of its own, which what's
	// inside it has too.
	ByBranch Coloring = iota
	// ByValue colors tiles along a ramp (see [Model.Ramp]) by how large they are.
	ByValue
	// ByRatio colors them along a ramp by their [Item.Ratio].
	ByRatio
)

var coloringNames = [...]string{"branch", "value", "ratio"}

// String returns the coloring's name, such as "branch".
func (c Coloring) String() string {
	if int(c) < len(coloringNames) {
		return coloringNames[c]
	}
	return "coloring(" + strconv.Itoa(int(c)) + ")"
}

// Colorings returns every coloring, for example for a picker.
func Colorings() []Coloring { return []Coloring{ByBranch, ByValue, ByRatio} }

// MoveMsg is sent when the user moves the cursor to another tile, unless
// [Model.OnMove] is set.
type MoveMsg struct {
	Tile

	// ID is the ID of the map.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens an item with nothing inside it, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Tile

	// ID is the ID of the map.
	ID bloom.ID
}

// ZoomMsg is sent when the user zooms into an item or back out, unless [Model.OnZoom]
// is set.
type ZoomMsg struct {
	// ID is the ID of the map.
	ID bloom.ID
	// Path is the path of the item zoomed into, which is empty for the root.
	Path []string
	// Rest is set if only the items in it that were too small are shown.
	Rest bool
}

// Model is a map of a tree, with a cursor that moves from tile to tile, and a zoom that
// goes into the tree and back up. Make one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	ramp   func(style.Scope) chart.Ramp

	tiling   Tiling
	levels   int
	gap      image.Point
	untitled bool
	coloring Coloring
	gauge    bool
	format   func(float64) string
	empty    string
	tip      func(Tile) bloom.Child
	label    func(t Tile, w, h int) string

	root *Item
	sums []sum
	// view is the path of the item zoomed into, and at the item. tone is that of the
	// items it's in. Each of skips is a zoom into the rest of view, and is how many
	// items aren't in it, the largest ones.
	view  []string
	skips []int
	at    ref
	tone  style.Tone

	// cur is the path of the cursor, or if rest is set, of the item whose rest it's on.
	// aim is the place it's at in the scene, for where the arrows go next.
	cur  []string
	rest bool
	aim  image.Point

	pointer pointer
	gone    bool      // the item at cur isn't among those shown anymore
	pointed bool      // the last click put the cursor where it is
	pressed bool      // and so did the one before
	wheeled time.Time // when the wheel last zoomed

	focus   *bloom.Focus
	focused bool

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd
	onZoom     func(ZoomMsg) tea.Cmd

	now   func() time.Time
	rev   int // counts what a scene is made from
	drawn drawn
}

// pointer is where the pointer is, in cells of the map.
type pointer struct {
	on     bool
	x, y   int
	recent bool // it moved since a key did
}

// drawn is what's on screen, and what's kept to draw the next frame faster.
type drawn struct {
	setup  setup
	scene  *scene
	kept   memory
	frame  frame
	inks   []ink
	method ansi.Method // how the terminal measures text, as of the last layout

	// from is the scene before this one, while it turns into it.
	from  *scene
	since time.Time
}

// New returns a map of what's in root, with the cursor on the largest item.
func New(root Item) *Model {
	m := &Model{
		id: bloom.NewID("treemap"), keys: key.NewKeys(DefaultKeyMap()), levels: 2, format: feedback.Number,
		empty: "No data", now: time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles {
		st := StylesFor(sc, m.look)
		if m.ramp != nil {
			st.Ramp = RampPaint(sc, m.ramp(sc))
		}
		return st
	})
	return m.SetRoot(root)
}

// ID returns the map's ID. It's the ID of the map's node in the frame, which takes
// focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the map's ID, in place of the one it was made with. Use it to give the map
// an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// SetRoot replaces the items. The cursor and the zoom stay with the keys of theirs. If
// the item zoomed into is gone, the map goes up to the nearest one that it was in.
//
// The map reads the items here, and doesn't copy them. To change them later, call
// SetRoot again.
func (m *Model) SetRoot(root Item) *Model {
	m.root = &root
	m.sums = addUp(m.sums[:0], m.root)
	m.rev++
	m.goTo(m.view, m.skips)
	it, there := m.lookUp(m.cur)
	m.gone, m.drawn.from = !there || m.sums[it.at].value == 0 || m.passed(m.cur), nil
	m.rest = m.rest && !m.gone
	return m
}

// Refresh is [Model.SetRoot], but the tiles glide to their new sizes. The command that
// it returns draws the frames of that.
func (m *Model) Refresh(root Item) tea.Cmd {
	from := m.drawn.scene
	m.SetRoot(root)
	if from != nil && m.current().same(from) {
		return nil
	}
	return m.animate(from, m.styles.Get().Glide)
}

// passed reports whether the item at path is in the one zoomed into, but is one of the
// larger ones, which aren't in the rest that's shown.
func (m *Model) passed(path []string) bool {
	n := len(m.view)
	if len(m.skips) == 0 || len(path) <= n || !under(path, m.view) {
		return false
	}
	it, ok := m.at.child(m.sums, path[n])
	return ok && m.at.larger(m.sums, m.sums[it.at].value, it.at) < m.skips[len(m.skips)-1]
}

// lookUp returns the item at path.
func (m *Model) lookUp(path []string) (at ref, ok bool) {
	at, ok = ref{it: m.root}, true
	for i := 0; ok && i < len(path); i++ {
		at, ok = at.child(m.sums, path[i])
	}
	return at, ok
}

// goTo zooms into the item at view, or the nearest one it's in.
func (m *Model) goTo(view []string, skips []int) {
	m.at, m.tone = ref{it: m.root}, style.Neutral
	n := 0
	for ; n < len(view); n++ {
		next, ok := m.at.child(m.sums, view[n])
		if !ok || len(next.it.Children) == 0 {
			break
		}
		if m.at.it.Tone != style.Neutral {
			m.tone = m.at.it.Tone
		}
		m.at = next
	}
	if n < len(view) {
		skips = nil
	}
	if len(skips) > 0 {
		// There may be fewer items than before.
		count := m.at.larger(m.sums, 0, 0) // which aren't worth zero
		for len(skips) > 0 && skips[len(skips)-1] >= count {
			skips = skips[:len(skips)-1]
		}
	}
	if !slices.Equal(m.view, view[:n]) || !slices.Equal(m.skips, skips) {
		m.view, m.skips = slices.Clone(view[:n]), slices.Clone(skips)
		m.rev++
	}
}

// animate has the map turn from the scene from into the next one.
func (m *Model) animate(from *scene, tr style.Transition) tea.Cmd {
	if from == nil || !tr.Enabled() || !tr.Move {
		return nil
	}
	m.drawn.from, m.drawn.since = from, m.now()
	return redraw.Frames(0, tr.Duration)
}

// Zoom zooms into the item at path, or without one, back out to the root. If nothing is
// inside the item, or it isn't there, it zooms into the nearest one that it's in. The
// command that it returns draws the frames of the way there. It doesn't send
// a [ZoomMsg].
func (m *Model) Zoom(path ...string) tea.Cmd { return m.zoom(path, nil) }

func (m *Model) zoom(path []string, skips []int) tea.Cmd {
	from, was, skipped := m.drawn.scene, m.view, len(m.skips)
	m.goTo(path, skips)
	same := slices.Equal(was, m.view)
	if same && skipped == len(m.skips) {
		return nil
	}
	m.drawn.kept, m.gone = memory{}, false
	switch {
	case same && skipped > len(m.skips):
		m.cur, m.rest = was, true
	case !same && under(was, m.view):
		m.cur, m.rest = was, skipped > 0
	case !under(m.cur, m.view) || same || m.rest:
		m.cur, m.rest = m.view, false // on the first of them
	}
	return m.animate(from, m.styles.Get().Zoom)
}

// under reports whether path is in the item at of, or is of.
func under(path, of []string) bool { return len(path) >= len(of) && slices.Equal(path[:len(of)], of) }

// Zoomed returns the path of the item zoomed into, for example for the crumbs of
// a [bloomfx.dev/petals/nav.Breadcrumbs]. It's empty for the root.
func (m *Model) Zoomed() []string { return slices.Clone(m.view) }

// SetCursor moves the cursor to the item at path, for example to keep it in step with
// a tree beside the map. It doesn't send a [MoveMsg]. If the item isn't in the one
// zoomed into, the map zooms out to one that it's in. If it's too small or too deep to
// be drawn, the cursor is on the tile that it's in.
func (m *Model) SetCursor(path ...string) *Model {
	m.cur, m.rest, m.gone = slices.Clone(path), false, false
	n := 0
	for n < len(m.view) && n < len(path) && m.view[n] == path[n] {
		n++
	}
	if n < len(m.view) || m.passed(path) {
		m.goTo(m.view[:n], nil)
		m.drawn.kept, m.drawn.from = memory{}, nil
	}
	return m
}

// Cursor returns the tile under the cursor. It reports false before the map is first
// drawn, and if there's nothing on it.
func (m *Model) Cursor() (Tile, bool) {
	if s := m.current(); s != nil {
		if i := m.cursor(s); i >= 0 {
			return s.tile(i), true
		}
	}
	return Tile{}, false
}

// cursor returns the tile of s that the cursor is on, or -1.
func (m *Model) cursor(s *scene) int {
	if len(s.tiles) < 2 {
		return -1
	}
	i := max(s.find(m.cur, m.rest), 0)
	if m.gone && s.tiles[i].rest > 0 {
		i = s.tiles[i].parent // it isn't one of those either
	}
	if s.tiles[i].pick && i > 0 {
		return i
	}
	// It's an item with others drawn in it, or it's gone. The one now where it was is
	// the nearest.
	if o := s.owner(m.aim); o > 0 && s.tiles[o].pick && len(m.cur) > len(s.view)+s.tiles[i].depth {
		for up := s.tiles[o].parent; up >= 0; up = s.tiles[up].parent {
			if up == i {
				return o
			}
		}
	}
	return s.first(i)
}

// Look sets what the tiles are drawn with. The default is [Lines].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Tiling sets how the room is split between the items. The default is [Squarified]. The
// tiles of a [Jigsaw] aren't rectangles, so [Boxes] are drawn as [Lines] there.
func (m *Model) Tiling(t Tiling) *Model { m.tiling = t; return m }

// Levels sets how many levels of the tree show at once, if there's room for them. The
// default is 2: the items in the one zoomed into, with what's inside them.
func (m *Model) Levels(n int) *Model { m.levels = max(n, 1); return m }

// Gap sets how many columns and rows are between [Boxes]. The default is none.
func (m *Model) Gap(columns, rows int) *Model {
	m.gap = image.Pt(max(columns, 0), max(rows, 0))
	return m
}

// Title sets whether the name and the value of the item zoomed into are on top. A click
// on it zooms out. It's on by default, but [Compact] never has one.
func (m *Model) Title(show bool) *Model { m.untitled = !show; return m }

// Color sets what the colors say. The default is [ByBranch].
func (m *Model) Color(c Coloring) *Model { m.coloring = c; return m }

// Ramp sets fn to return the colors for [ByValue] and [ByRatio], such as [chart.Heat].
// The default goes from faint to the primary tone. For values on either side of
// a middle, such as gains and losses:
//
//	m.Color(treemap.ByRatio).Ramp(func(sc style.Scope) chart.Ramp {
//		return chart.Diverging(sc, style.Danger, style.Success)
//	})
func (m *Model) Ramp(fn func(sc style.Scope) chart.Ramp) *Model {
	m.ramp = fn
	m.styles.Reset()
	return m
}

// Gauge sets whether each tile fills up from the bottom by its [Item.Ratio], like
// a tank. The tile then says two things: how large the item is, and how full.
func (m *Model) Gauge(show bool) *Model { m.gauge = show; return m }

// Format sets fn to write the values, such as [feedback.Bytes]. The default is
// [feedback.Number].
func (m *Model) Format(fn func(v float64) string) *Model { m.format = fn; m.rev++; return m }

// Label sets fn to return what's on a tile with room for w×h cells, in place of its name
// and value, for example in large letters. It can have colors and line breaks, and what
// doesn't fit is cut. For a tile that fn returns "" for, the map draws its own.
func (m *Model) Label(fn func(t Tile, w, h int) string) *Model { m.label = fn; return m }

// Tip sets fn to return what the box beside a tile shows, while the pointer or the
// cursor is on it. If fn returns nil, there's no box. By default, it has the path of the
// item, its value and its share, and shows only if the label of the tile was cut.
func (m *Model) Tip(fn func(Tile) bloom.Child) *Model { m.tip = fn; return m }

// EmptyText sets what the map says when there's nothing on it. The default is "No data".
func (m *Model) EmptyText(s string) *Model { m.empty = s; return m }

// Styles sets how the map looks, whatever the theme. It replaces the styles of its
// [Model.Look] and [Model.Ramp].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the map's styles, in place of those of its [Model.Look]
// and [Model.Ramp]. The scope passed to fn is for the theme and the layer the map is
// drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the map is drawn. If the styles are slow to make, keep them until
// what they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the map handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the map look up the keys of its [KeyMap] by ID in lk, for example in the
// user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// OnMove sets fn to run when the user moves the cursor to another tile, for example to
// select the same item in a tree. Without it, the map sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens an item with nothing inside it. Without
// it, the map sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnZoom sets fn to run when the user zooms in or out, for example to set the crumbs of
// where they are. Without it, the map sends a [ZoomMsg].
func (m *Model) OnZoom(fn func(ZoomMsg) tea.Cmd) *Model { m.onZoom = fn; return m }

// FocusFrom makes the map take its focus from f, the model's focus. The map is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the map keeps its own focus, which [Model.Focus], [Model.Blur] and
// a click change. If a node around the map can take the model's focus, the map is then
// drawn focused only while the nearest such node has that focus (see
// [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the map.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the map.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the map has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}
