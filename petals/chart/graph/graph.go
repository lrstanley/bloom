// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"image"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// MoveMsg is sent when the user selects another node, unless [Model.OnMove] is set.
type MoveMsg struct {
	Node

	// ID is the ID of the graph.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens a node, with a click or with enter, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Node

	// ID is the ID of the graph.
	ID bloom.ID
}

// FoldMsg is sent when the user folds or unfolds a group, unless [Model.OnFold] is set.
type FoldMsg struct {
	// ID is the ID of the graph, and Group the key of the group.
	ID    bloom.ID
	Group string
	// Folded is whether it's folded now.
	Folded bool
}

// Flow is which way a graph goes.
type Flow uint8

const (
	// Right has what comes first on the left.
	Right Flow = iota
	// Down has it at the top.
	Down
	// Free is for a graph that doesn't go one way, such as services that call each other. The
	// nodes push each other apart, and edges pull them together.
	Free
)

var flowNames = [...]string{"right", "down", "free"}

// String returns the name of the flow, such as "right".
func (f Flow) String() string {
	if int(f) < len(flowNames) {
		return flowNames[f]
	}
	return "flow(" + strconv.Itoa(int(f)) + ")"
}

// Flows returns every flow, for example for a picker.
func Flows() []Flow { return []Flow{Right, Down, Free} }

// Reach is what lights up with the selected node.
type Reach uint8

const (
	// Near lights the edges to and from the node.
	Near Reach = iota
	// After lights all that comes after it, directly or not, such as the jobs that wait for it.
	// The rest is dim.
	After
	// Before lights all that comes before it, such as what it needs.
	Before
	// Around lights both.
	Around
)

var reachNames = [...]string{"near", "after", "before", "around"}

// String returns the name of the reach, such as "after".
func (r Reach) String() string {
	if int(r) < len(reachNames) {
		return reachNames[r]
	}
	return "reach(" + strconv.Itoa(int(r)) + ")"
}

// Reaches returns every reach, for example for a picker.
func Reaches() []Reach { return []Reach{Near, After, Before, Around} }

// Model shows nodes and the edges between them. Make one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	tone   style.Tone
	flow   Flow
	reach  Reach
	widest int
	legend bool
	empty  string
	tip    func(Node) bloom.Child

	nodes  []Node
	edges  []Edge
	named  []Group // from SetGroups
	folded map[string]bool

	// These are made from those.
	groups  []group
	index   map[string]int // the number of a node, or that of a group after them, by key
	groupOf map[string]int
	links   []link // those of the edges whose ends are there
	out, in [][]int

	scene *scene // where everything is, which is out of date if stale is set
	stale bool
	light light

	sel     string // the key of the selected node or folded group
	focus   *bloom.Focus
	focused bool

	drawn     dims
	cams      [2]axis   // to the right, and down
	placed    placed    // why it isn't where it starts, if so
	revealing bool      // the selected node has to be brought into sight
	pin       string    // what stays where it is on screen as the rest is arranged anew
	until     time.Time // when the last frame that was asked for is due

	// These are for [Free].
	sim   forces
	start []body // where the nodes were before they settled
	heat  float64
	home  image.Rectangle // what they're in once they have
	moved bool            // the user moved one

	pointer struct {
		on   bool
		x, y int
	}
	held  drag
	keyed bool // the node was selected with a key

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd
	onFold     func(FoldMsg) tea.Cmd

	now   func() time.Time
	paint painter
}

// New returns a graph of nodes, joined by edges, that goes to the right.
func New(nodes []Node, edges []Edge) *Model {
	m := &Model{
		id: bloom.NewID("graph"), keys: key.NewKeys(DefaultKeyMap()), tone: style.Primary, widest: 28,
		empty: "No nodes", folded: map[string]bool{}, now: time.Now, sim: forces{held: -1},
	}
	m.paint.Method = ansi.WcWidth
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.tone) })
	m.nodes, m.edges = slices.Clone(nodes), slices.Clone(edges)
	return m.resolve()
}

// ID returns the graph's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the graph's ID, in place of the one it was made with. Use it to give the graph an
// ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// SetNodes replaces the nodes, for example because one has another status. What's selected stays
// with its key, and where it is on screen.
func (m *Model) SetNodes(nodes ...Node) *Model {
	m.nodes = slices.Clone(nodes)
	return m.resolve()
}

// SetEdges replaces the edges. One to or from a node that isn't there isn't drawn, and neither
// is one from a node to itself.
func (m *Model) SetEdges(edges ...Edge) *Model {
	m.edges = slices.Clone(edges)
	return m.resolve()
}

// SetGroups names the groups that nodes are in. A group that's only in [Node.Group] is called by
// its key.
func (m *Model) SetGroups(groups ...Group) *Model {
	m.named = slices.Clone(groups)
	return m.resolve()
}

// Nodes returns the nodes.
func (m *Model) Nodes() []Node { return slices.Clone(m.nodes) }

// resolve finds what the keys of nodes, edges and groups are for.
func (m *Model) resolve() *Model {
	m.groups, m.groupOf, m.index = nil, map[string]int{}, make(map[string]int, len(m.nodes))
	add := func(g Group) int {
		if g.Text = safe.Line(g.Text); g.Text == "" {
			g.Text = safe.Line(g.Key)
		}
		m.groupOf[g.Key] = len(m.groups)
		m.groups = append(m.groups, group{Group: g})
		return len(m.groups) - 1
	}
	for _, g := range m.named {
		if _, ok := m.groupOf[g.Key]; !ok && g.Key != "" {
			add(g)
		}
	}
	for i := range m.nodes {
		n := &m.nodes[i]
		if n.Group == "" {
			continue
		}
		g, ok := m.groupOf[n.Group]
		if !ok {
			g = add(Group{Key: n.Group})
		}
		m.groups[g].members = append(m.groups[g].members, i)
	}
	for i := range m.groups {
		m.index[m.groups[i].Key] = len(m.nodes) + i
	}
	for i := len(m.nodes) - 1; i >= 0; i-- { // the first with a key has it
		m.index[m.nodes[i].key()] = i
	}

	all := len(m.nodes) + len(m.groups)
	m.links, m.out, m.in = m.links[:0], make([][]int, all), make([][]int, all)
	for _, e := range m.edges {
		from, ok := m.index[e.From]
		to, ok2 := m.index[e.To]
		if !ok || !ok2 || from == to {
			continue
		}
		m.out[from] = append(m.out[from], len(m.links))
		m.in[to] = append(m.in[to], len(m.links))
		m.links = append(m.links, link{from, to})
	}
	m.stale = true
	return m
}

// Flow sets which way the graph goes. The default is [Right]. With [Free], see [Model.Settle].
func (m *Model) Flow(f Flow) *Model {
	if f != m.flow {
		m.flow, m.stale, m.placed = f, true, atStart
	}
	return m
}

// Look sets how the nodes are drawn. The default is [Boxed].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Tone sets the color of the selected node and of its edges. The default is [style.Primary].
func (m *Model) Tone(t style.Tone) *Model { m.tone = t; m.styles.Reset(); return m }

// Reach sets what lights up with the selected node. The default is [Near]. The user can change
// it with a key.
func (m *Model) Reach(r Reach) *Model { m.reach = r; return m }

// NodeWidth sets how wide the texts of a node can be, in cells. What's longer is cut, and is all
// there in the box beside the node. The default is 28.
func (m *Model) NodeWidth(w int) *Model { m.widest, m.stale = max(w, 1), true; return m }

// Legend sets whether what the glyphs mean is under the graph, if there's room for it. It's off
// by default.
func (m *Model) Legend(show bool) *Model { m.legend = show; return m }

// EmptyText sets what the graph says without nodes. The default is "No nodes".
func (m *Model) EmptyText(s string) *Model { m.empty = safe.Line(s); return m }

// Tip sets fn to return what the box beside the node under the pointer shows. If fn returns nil,
// there's no box. By default, it has the texts of the node if they aren't all on screen. For a
// folded group, it gets what [Model.Cursor] returns for one.
func (m *Model) Tip(fn func(Node) bloom.Child) *Model { m.tip = fn; return m }

// Styles sets how the graph looks, whatever the theme. It replaces the styles of its
// [Model.Look] and [Model.Tone].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the graph's styles, in place of those of its [Model.Look] and
// [Model.Tone]. The scope passed to fn is for the theme and the layer the graph is drawn on (see
// [bloom.Context.Theme]).
//
// fn runs each time the graph is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the graph handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the graph look up the keys of its [KeyMap] by ID in lk, for example in the user's
// keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// OnMove sets fn to run when the user selects another node. Without it, the graph sends a
// [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens a node, for example to show its log. Without it,
// the graph sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnFold sets fn to run when the user folds or unfolds a group. Without it, the graph sends a
// [FoldMsg].
func (m *Model) OnFold(fn func(FoldMsg) tea.Cmd) *Model { m.onFold = fn; return m }

// SetFolded folds the group with a key to a single node, or unfolds it. It sends nothing.
func (m *Model) SetFolded(k string, folded bool) *Model {
	if m.folded[k] != folded {
		if folded {
			m.folded[k] = true
		} else {
			delete(m.folded, k)
		}
		m.stale = true
	}
	return m
}

// Folded reports whether the group with a key is folded.
func (m *Model) Folded(k string) bool { return m.folded[k] }

// Cursor returns the selected node. It reports false if there's none. For a folded group, it's a
// node with the key, the texts and the status of the group.
func (m *Model) Cursor() (Node, bool) { m.arranged(); return m.find(m.sel) }

// find returns the node or the folded group with a key.
func (m *Model) find(k string) (Node, bool) {
	i, ok := m.index[k]
	if !ok {
		return Node{}, false
	}
	if i < len(m.nodes) {
		return m.nodes[i], true
	}
	it := m.folding(i - len(m.nodes))
	return Node{Key: it.key, Text: it.text, Detail: it.detail, Status: it.status}, true
}

// SetCursor selects the node with key k, brings it into sight, and reports whether there is one.
// If it's in a folded group, that's selected instead. It sends nothing.
func (m *Model) SetCursor(k string) bool {
	s := m.arranged()
	i, ok := m.index[k]
	if ok && i < len(m.nodes) {
		k = s.items[s.holder[i]].key
	}
	if _, ok = s.at[k]; !ok {
		return false
	}
	m.sel, m.revealing = k, true
	return true
}

// ClearCursor selects nothing.
func (m *Model) ClearCursor() *Model { m.sel = ""; return m }

// Settle has the nodes of a graph that's [Free] move to their places from where they were before,
// or for a new graph, from the middle. Run the command that it returns, which draws the frames of
// that. Without it, they're there at once:
//
//	func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.services.Settle()) }
//
// With reduced motion, they're always there at once.
func (m *Model) Settle() tea.Cmd {
	if m.flow != Free || !m.styles.Get().Settle {
		return nil
	}
	m.arranged()
	for i := range m.start {
		b := &m.sim.bodies[i]
		b.x, b.y, b.vx, b.vy = m.start[i].x, m.start[i].y, 0, 0
	}
	m.sim.held, m.sim.heat, m.sim.last = -1, m.heat, m.now()
	return m.frames(m.sim.left())
}

// frames returns the command that draws the frames of the next while. It leaves out those that
// are on their way already.
func (m *Model) frames(d time.Duration) tea.Cmd {
	now := m.now()
	queued := m.until.Sub(now)
	if d <= queued {
		return nil
	}
	m.until = now.Add(d)
	return redraw.Frames(queued, d)
}

// FocusFrom makes the graph take its focus from f, the model's focus. The graph is then focused
// while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the graph keeps its own focus, which [Model.Focus], [Model.Blur] and a
// click change. If a node around it can take the model's focus, the graph is then drawn focused
// only while the nearest such node has that focus (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the graph.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the graph.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the graph has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}
