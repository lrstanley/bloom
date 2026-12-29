// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// OpenMsg is sent when a thumbnail is opened, with enter or a double click, if
// the [Thumbnails] have no [Thumbnails.OnOpen].
type OpenMsg struct {
	// ID is the ID of the [Thumbnails].
	ID bloom.ID
	// Index is which picture was opened, and Picture is that picture.
	Index   int
	Picture *Picture
}

// Thumbnails is a grid of pictures to pick from, which scrolls. It lays out only
// the ones in sight. Make one with [NewThumbnails].
type Thumbnails struct {
	id, listID bloom.ID
	pics       []*Picture
	cur        int

	tile   bloom.Size // the least size of a thumbnail, without its box and caption
	sizing Sizing
	empty  string
	keys   key.Keys[ThumbnailsKeyMap]
	styles styled.Styles[ThumbnailsStyles]
	onOpen func(OpenMsg) tea.Cmd

	focus   *bloom.Focus
	focused bool

	off   int  // the first row, while loose
	loose bool // scrolled away from the selected one, until that changes

	// From the last layout.
	cols  int
	frame func() *bloom.Frame
}

// NewThumbnails returns a grid of ps, with the first one selected.
func NewThumbnails(ps ...*Picture) *Thumbnails {
	t := &Thumbnails{
		tile: bloom.Size{W: 20, H: 6}, sizing: Crop, empty: "No pictures", cols: 1,
		keys: key.NewKeys(DefaultThumbnailsKeyMap()),
	}
	t.styles = styled.New(DefaultThumbnailsStyles)
	return t.SetID(bloom.NewID("thumbnails")).Pictures(ps...)
}

// ID returns the ID of the grid's node in the frame.
func (t *Thumbnails) ID() bloom.ID { return t.id }

// SetID replaces the ID that [NewThumbnails] made.
func (t *Thumbnails) SetID(id bloom.ID) *Thumbnails { t.id, t.listID = id, id.Sub("rows"); return t }

// Pictures sets the pictures. Each one's [Picture.Caption] goes under it. The
// other options of a picture, such as its [Picture.Sizing], are for where it's
// placed on its own. The selected picture stays selected if it's still there.
func (t *Thumbnails) Pictures(ps ...*Picture) *Thumbnails {
	_, was := t.Selected()
	t.pics = slices.Clone(ps)
	return t.Select(max(slices.Index(t.pics, was), 0))
}

// Tile sets the size of a thumbnail in cells, without its box and its caption.
// Thumbnails are wider if that fills a row. The default is 20×6.
func (t *Thumbnails) Tile(w, h int) *Thumbnails {
	t.tile = bloom.Size{W: max(w, 1), H: max(h, 1)}
	return t
}

// Sizing sets how large a picture is in its tile. The default is [Crop].
func (t *Thumbnails) Sizing(s Sizing) *Thumbnails { t.sizing = s; return t }

// Empty sets the text that shows when there are no pictures.
func (t *Thumbnails) Empty(s string) *Thumbnails { t.empty = s; return t }

// OnOpen sets fn to run when a thumbnail is opened. Without it, an [OpenMsg] is
// sent.
func (t *Thumbnails) OnOpen(fn func(msg OpenMsg) tea.Cmd) *Thumbnails { t.onOpen = fn; return t }

// Select selects picture i, or the nearest one there is, and scrolls to it.
func (t *Thumbnails) Select(i int) *Thumbnails {
	t.cur, t.loose = max(min(i, len(t.pics)-1), 0), false
	return t
}

// Selected returns the selected picture, and which one it is. Without any
// pictures, it returns -1 and nil.
func (t *Thumbnails) Selected() (int, *Picture) {
	if t.cur >= len(t.pics) {
		return -1, nil
	}
	return t.cur, t.pics[t.cur]
}

// Open opens the selected picture, as enter does.
func (t *Thumbnails) Open() tea.Cmd {
	i, p := t.Selected()
	if p == nil {
		return nil
	}
	msg := OpenMsg{ID: t.id, Index: i, Picture: p}
	if t.onOpen != nil {
		return t.onOpen(msg)
	}
	return func() tea.Msg { return msg }
}

// Styles sets how the thumbnails look, whatever the theme.
func (t *Thumbnails) Styles(s ThumbnailsStyles) *Thumbnails { t.styles.Set(s); return t }

// StylesFunc sets fn to return the styles for the theme and layer the thumbnails
// are drawn on (see [bloom.Context.Theme]).
func (t *Thumbnails) StylesFunc(fn func(sc style.Scope) ThumbnailsStyles) *Thumbnails {
	t.styles.Func(fn)
	return t
}

// KeyMap sets the keys the thumbnails handle while they have focus.
func (t *Thumbnails) KeyMap(km ThumbnailsKeyMap) *Thumbnails { t.keys.Set(km); return t }

// Rebind makes the thumbnails take their keys from lk, such as the user's keymap,
// by the IDs of their bindings.
func (t *Thumbnails) Rebind(lk key.Lookup) *Thumbnails { t.keys.Use(lk); return t }

// FocusFrom makes the thumbnails take their focus from f, the model's focus. They
// are then one stop for the tab key, and a click focuses them.
//
// Without FocusFrom, they keep their own focus, which [Thumbnails.Focus] and
// [Thumbnails.Blur] change.
func (t *Thumbnails) FocusFrom(f *bloom.Focus) *Thumbnails { t.focus = f; return t }

// Focus focuses the thumbnails.
func (t *Thumbnails) Focus() tea.Cmd {
	if t.focus != nil {
		t.focus.Set(t.id)
	}
	t.focused = true
	return nil
}

// Blur removes the focus from the thumbnails.
func (t *Thumbnails) Blur() {
	if t.focus != nil && t.focus.Is(t.id) {
		t.focus.Clear()
	}
	t.focused = false
}

// Focused reports whether the thumbnails have focus.
func (t *Thumbnails) Focused() bool {
	if t.focus != nil {
		return t.focus.Is(t.id)
	}
	return t.focused
}

// Layout implements [bloom.Child].
func (t *Thumbnails) Layout(ctx bloom.Context) bloom.Child {
	st := t.styles.Ref(ctx)
	t.frame = ctx.Frame

	var body bloom.Child
	if len(t.pics) == 0 {
		body = bloom.Text(t.empty).Style(st.Empty).Truncate()
	} else {
		body = bloom.Row(
			bloom.Fill(t.rows(ctx, st)),
			bloom.Fixed(1, bloom.ScrollbarOf(t.listID).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover).OnScroll(func(at int) tea.Cmd {
				t.off, t.loose = at, true
				return nil
			})),
		)
	}
	node := bloom.Box(lipgloss.NewStyle(), body).ID(t.id)
	if t.focus != nil || t.focused {
		node = node.Keys(t.handlers()...)
	}
	if t.focus != nil {
		node = node.Focusable()
	}
	return node
}

func (t *Thumbnails) rows(ctx bloom.Context, st *ThumbnailsStyles) bloom.Child {
	boxW, boxH := st.Tile.GetHorizontalFrameSize(), st.Tile.GetVerticalFrameSize()
	t.cols = max((ctx.Width()-1)/(t.tile.W+boxW), 1)
	captions := slices.ContainsFunc(t.pics, func(p *Picture) bool { return p.caption != "" })
	h := t.tile.H + boxH
	if captions {
		h++
	}
	focused := drawfocus.Shown(ctx, t.Focused(), t.focus)
	list := bloom.List((len(t.pics)+t.cols-1)/t.cols, func(row int) bloom.Child {
		tiles := make([]bloom.Child, t.cols)
		for i := range tiles {
			if at := row*t.cols + i; at < len(t.pics) {
				tiles[i] = bloom.Fill(t.thumbnail(st, at, captions, focused))
			} else {
				tiles[i] = bloom.Fill(nil)
			}
		}
		return bloom.Column(bloom.Fixed(h, bloom.Row(tiles...)))
	}).ID(t.listID).On(on.Scroll(func(_, dy int) tea.Cmd { return t.scroll(dy) }))
	if t.loose {
		return list.Offset(t.off)
	}
	if v, ok := ctx.Frame().List(t.listID); ok {
		list = list.Offset(v.First)
	}
	return list.Keep(t.cur / t.cols)
}

func (t *Thumbnails) thumbnail(st *ThumbnailsStyles, i int, caption, focused bool) bloom.Child {
	p := t.pics[i]
	box, look := st.Tile, st.Caption
	if i == t.cur {
		if box, look = st.Selected, st.CaptionSelected; focused {
			box = st.SelectedFocused
		}
	}
	body := bloom.Column(bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Centered(p.body(ctx, &st.Picture, p.thumbID, t.sizing, bloom.Size{W: ctx.Width(), H: ctx.Height()}))
	})))
	if caption {
		body = bloom.Column(bloom.Fill(body), bloom.Fixed(1, bloom.Centered(bloom.Text(p.caption).Style(look).Truncate())))
	}
	node := bloom.Box(box, body).On(
		on.Click(func() tea.Cmd {
			if t.focus == nil {
				t.focused = true
			}
			t.cur = i // it's in sight, so there's nothing to scroll to
			return nil
		}),
		on.DoubleClick(func() tea.Cmd { t.cur = i; return t.Open() }),
	)
	if i != t.cur {
		node = node.HoverStyle(st.TileHover)
	}
	return node
}

// scroll scrolls by dy rows. What it can't use goes to what's around the grid.
func (t *Thumbnails) scroll(dy int) tea.Cmd {
	v, ok := t.view()
	if !ok || dy == 0 {
		return on.Pass
	}
	to := max(min(v.First+dy, v.Count-v.Visible), 0)
	if to == v.First {
		return on.Pass
	}
	t.off, t.loose = to, true
	return nil
}

func (t *Thumbnails) view() (bloom.ListView, bool) {
	if t.frame == nil {
		return bloom.ListView{}, false
	}
	return t.frame().List(t.listID)
}

// HandleKey handles the keys of the thumbnails while they have focus, and reports
// whether it used k. It's for a program that routes keys itself. With
// [bloom.Root.Update], the Root gives the thumbnails their keys.
func (t *Thumbnails) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !t.Focused() {
		return nil, false
	}
	return key.Run(k, t.handlers()...)
}

func (t *Thumbnails) handlers() []key.Handler {
	km := t.keys.Get()
	to := func(b key.Binding, at func() int) key.Handler {
		return key.Do(b, func() tea.Cmd { t.Select(at()); return nil })
	}
	// A step that would leave the grid goes nowhere, so that a column is kept.
	by := func(b key.Binding, n func() int) key.Handler {
		return to(b, func() int {
			if i := t.cur + n(); i >= 0 && i < len(t.pics) {
				return i
			}
			return t.cur
		})
	}
	page := func(dir int) func() int {
		return func() int {
			v, _ := t.view()
			row := t.cur / t.cols
			last := (len(t.pics) - 1) / t.cols
			at := max(min(row+dir*max(v.Visible, 1), last), 0)*t.cols + t.cur%t.cols
			return at
		}
	}
	return []key.Handler{
		by(km.Left, func() int { return -1 }),
		by(km.Right, func() int { return 1 }),
		by(km.Up, func() int { return -t.cols }),
		to(km.Down, func() int {
			if t.cur/t.cols == (len(t.pics)-1)/t.cols {
				return t.cur
			}
			return t.cur + t.cols // the last one, if the last row is shorter
		}),
		to(km.PageUp, page(-1)),
		to(km.PageDown, page(1)),
		to(km.First, func() int { return 0 }),
		to(km.Last, func() int { return len(t.pics) - 1 }),
		key.Do(km.Open, t.Open),
	}
}
