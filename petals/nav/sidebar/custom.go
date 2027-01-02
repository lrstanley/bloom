// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"image"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
)

// Draw returns content of the program's for a place in a [Sidebar], such as
// [Section.Below]. in says how the sidebar is there. It runs for each frame. If it returns
// nil, nothing shows there.
type Draw func(in State) bloom.Child

// State is how a [Sidebar] is where a [Draw] shows something.
type State struct {
	// Rail is whether the sidebar is the rail, which has room for an icon.
	Rail bool
	// Width and Height are the size of the whole sidebar, inside its [Frame]. In a short
	// one, a footer can show less, for example.
	Width, Height int

	// For [Item.Draw], Active is whether the item is the current page, Focused whether the
	// keys are on it, and Hovered whether the pointer is. Row is how the text on its row
	// looks then. Text in other styles needs the fill of the row too (see [style.Onto]).
	Active, Focused, Hovered bool
	Row                      RowLook
	// Styles are those of the sidebar. They're only for reading.
	Styles *Styles
}

// Block returns an item that shows what draw returns among the others, as tall as that is.
// It isn't a page, and the keys skip it. What it shows can still be clicked, and take the
// focus, where that has handlers of its own.
//
//	sidebar.Block[route](func(in sidebar.State) bloom.Child {
//		if in.Rail {
//			return nil
//		}
//		return m.storage // a gauge
//	})
func Block[T comparable](draw Draw) Item[T] { return Item[T]{block: draw, still: true} }

// Note returns an item that's a line of quiet text among the others, such as "loading…". It
// isn't a page, and the rail leaves it out.
func Note[T comparable](text string) Item[T] { return Item[T]{Label: text, still: true} }

// Action is a button at the end of an item's row, or of a section's header, such as a star
// to add it to the favorites, or a "+" to make a new one.
type Action struct {
	// Icon is what shows, and Label is what it does, for its tooltip and for help.
	Icon, Label string
	// Tone is the tone of Icon. A [style.Neutral] one is muted.
	Tone style.Tone
	// Always shows it all the time. Without it, it shows while the pointer or the keys are
	// on the row, in place of the item's key.
	Always bool
	// Key runs it while the keys are on the row. An action of a header that doesn't fold
	// has it on each item in the section.
	Key key.Binding
	Run func() tea.Cmd
}

// Header sets what shows at the top of the sidebar, under the title, such as what switches
// between workspaces. It doesn't scroll. In a sidebar that's too short for it and a few
// items, it's left out, after the title and before the footer.
func (s *Sidebar[T]) Header(draw Draw) *Sidebar[T] { s.header = draw; return s }

// Footer sets what shows at the bottom of the sidebar, under everything else, such as who is
// logged in. It doesn't scroll.
func (s *Sidebar[T]) Footer(draw Draw) *Sidebar[T] { s.footer = draw; return s }

// ContextMsg says what to open a menu for. [Sidebar.OnContext] gets it.
type ContextMsg[T comparable] struct {
	// ID is the ID of the [Sidebar].
	ID bloom.ID
	// Value is the value of the item, unless it's for the header of a section, or for the
	// row that shows the rest of one. Section is then the title of that.
	Value   T
	Section string
	Header  bool
	// X and Y are where to open the menu, on screen: where the pointer is, or for the key,
	// under the start of the row.
	X, Y int
}

// OnContext sets fn to run on a right click on an item or a header, or for the [KeyMap] Menu
// key. Use it to open a menu there:
//
//	m.sidebar.OnContext(func(msg sidebar.ContextMsg[route]) tea.Cmd {
//		return m.menu.SetItems(m.actions(msg.Value)...).OpenAt(image.Pt(msg.X, msg.Y))
//	})
func (s *Sidebar[T]) OnContext(fn func(ContextMsg[T]) tea.Cmd) *Sidebar[T] {
	s.onContext = fn
	return s
}

func (s *Sidebar[T]) context(r *row[T], at image.Point) tea.Cmd {
	msg := ContextMsg[T]{ID: s.id, X: at.X, Y: at.Y}
	if r.item != nil {
		msg.Value = r.item.Value
	} else {
		msg.Section, msg.Header = r.sec.Title, true
	}
	return s.onContext(msg)
}

// contextKey opens the menu of the row that the keys are on.
func (s *Sidebar[T]) contextKey() tea.Cmd {
	r, ok := s.current()
	if !ok || s.frame == nil {
		return nil
	}
	rect, ok := s.frame().Rect(s.rowID(&r))
	if !ok {
		rect, _ = s.frame().Rect(s.id)
		rect.Max.Y = rect.Min.Y
	}
	return s.context(&r, image.Pt(rect.Min.X+2, rect.Max.Y))
}

// actionKeys returns the keys of the actions of row r.
func (s *Sidebar[T]) actionKeys(r *row[T]) []key.Handler {
	var acts []Action
	if r.item != nil {
		acts = append(acts, r.item.Actions...)
	}
	if r.item == nil || !r.sec.Foldable {
		acts = append(acts, r.sec.Actions...)
	}
	var hs []key.Handler
	for _, a := range acts {
		if a.Run == nil {
			continue
		}
		b := s.resolve(a.Key)
		if b.Label == "" {
			b.Label = a.Label
		}
		if b.Enabled() {
			hs = append(hs, key.Do(b, a.Run))
		}
	}
	return hs
}

// actions returns the buttons at the end of a row in look lk, and the cells they take. lit
// is whether the pointer or the keys are on the row.
func (p *painter[T]) actions(acts []Action, lk *RowLook, lit bool) (nodes []bloom.Child, width int) {
	for _, a := range acts {
		if a.Icon == "" || !lit && !a.Always {
			continue
		}
		look := p.st.Action
		if a.Tone != style.Neutral {
			look = p.st.badge(a.Tone, lk)
		}
		mark := bloom.Text(a.Icon).Style(onFill(lk, look)).HoverStyle(onFill(lk, p.st.ActionHover.Inherit(look))).NoWrap()
		run := a.Run
		node := bloom.Auto(mark).On(on.Click(func() tea.Cmd {
			if run == nil {
				return nil
			}
			return run()
		}))
		if a.Label != "" {
			node = node.Tooltip(a.Label)
		}
		nodes = append(nodes, bloom.Text(lk.Row.Render(" ")).NoWrap(), node)
		width += 1 + p.method.StringWidth(a.Icon)
	}
	return nodes, width
}

// state returns the state for a place that's not on a row.
func (p *painter[T]) state() State {
	return State{Rail: p.rail, Width: p.w, Height: p.h, Styles: p.st}
}

// custom returns what draw shows there, or nil.
func (p *painter[T]) custom(draw Draw) bloom.Child {
	if draw == nil {
		return nil
	}
	return draw(p.state())
}

// tall returns how many rows c takes in the width of the sidebar.
func (p *painter[T]) tall(c bloom.Child) int {
	if c == nil {
		return 0
	}
	return fit.SizeOn(p.ctx, p.scope, max(p.w, 0), 0, c).H
}
