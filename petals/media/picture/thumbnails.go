// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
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
	// grid moves over the pictures, and lays out those in sight. The item of
	// each has its position in pics as its key.
	grid *collection.Model
	pics []*Picture

	tile   bloom.Size // the least size of a thumbnail, without its box and caption
	sizing Sizing
	keys   key.Keys[ThumbnailsKeyMap]
	styles styled.Styles[ThumbnailsStyles]
	onOpen func(OpenMsg) tea.Cmd
	focus  *bloom.Focus

	// From the last layout: its styles, whether any picture has a caption, and
	// the frame on screen.
	st       *ThumbnailsStyles
	captions bool
	frame    func() *bloom.Frame
}

// NewThumbnails returns a grid of ps, with the first one selected.
func NewThumbnails(ps ...*Picture) *Thumbnails {
	t := &Thumbnails{
		tile: bloom.Size{W: 20, H: 6}, sizing: Crop,
		keys:   key.NewKeys(DefaultThumbnailsKeyMap()),
		styles: styled.New(DefaultThumbnailsStyles),
	}
	// Until the layout knows the width, there's one to a row.
	t.grid = collection.New(nil).Grid(collection.Grid{MinWidth: 1}).Free(true).Drag(false).ActivateOnDoubleClick(true).
		Render(t.thumbnail).
		StylesFunc(func(style.Scope) collection.Styles {
			return collection.Styles{Note: t.st.Empty, Scrollbar: t.st.Scrollbar, ScrollbarHover: t.st.ScrollbarHover}
		}).
		OnMove(func(collection.Event) tea.Cmd { return nil }).
		OnActivate(func(collection.Event) tea.Cmd { return t.Open() })
	t.grid.Blur()
	t.bind()
	return t.SetID(bloom.NewID("thumbnails")).Empty("No pictures").Pictures(ps...)
}

// shots are the items of the grid, for its pictures.
type shots []*Picture

func (s shots) Len() int { return len(s) }

func (s shots) Item(i int) collection.Item {
	return collection.Item{Key: strconv.Itoa(i), Text: s[i].caption}
}

// ID returns the ID of the grid's node in the frame.
func (t *Thumbnails) ID() bloom.ID { return t.grid.ID() }

// SetID replaces the ID that [NewThumbnails] made.
func (t *Thumbnails) SetID(id bloom.ID) *Thumbnails { t.grid.SetID(id); return t }

// Pictures sets the pictures. Each one's [Picture.Caption] goes under it. The
// other options of a picture, such as its [Picture.Sizing], are for where it's
// placed on its own. The selected picture stays selected if it's still there.
func (t *Thumbnails) Pictures(ps ...*Picture) *Thumbnails {
	_, was := t.Selected()
	t.pics = slices.Clone(ps)
	t.grid.SetSource(shots(t.pics))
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
func (t *Thumbnails) Empty(s string) *Thumbnails { t.grid.Empty(s); return t }

// OnOpen sets fn to run when a thumbnail is opened. Without it, an [OpenMsg] is
// sent.
func (t *Thumbnails) OnOpen(fn func(msg OpenMsg) tea.Cmd) *Thumbnails { t.onOpen = fn; return t }

// Select selects picture i, or the nearest one there is, and scrolls to it.
func (t *Thumbnails) Select(i int) *Thumbnails {
	t.grid.MoveTo(i, 1) // each picture has a row
	return t
}

// Selected returns the selected picture, and which one it is. Without any
// pictures, it returns -1 and nil.
func (t *Thumbnails) Selected() (int, *Picture) {
	r, ok := t.grid.Cursor()
	if !ok {
		return -1, nil
	}
	return r.Index, t.pics[r.Index]
}

// Open opens the selected picture, as enter does.
func (t *Thumbnails) Open() tea.Cmd {
	i, p := t.Selected()
	if p == nil {
		return nil
	}
	msg := OpenMsg{ID: t.ID(), Index: i, Picture: p}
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
func (t *Thumbnails) KeyMap(km ThumbnailsKeyMap) *Thumbnails { t.keys.Set(km); t.bind(); return t }

// Rebind makes the thumbnails take their keys from lk, such as the user's keymap,
// by the IDs of their bindings.
func (t *Thumbnails) Rebind(lk key.Lookup) *Thumbnails { t.keys.Use(lk); t.bind(); return t }

// FocusFrom makes the thumbnails take their focus from f, the model's focus. They
// are then one stop for the tab key, and a click focuses them.
//
// Without FocusFrom, they keep their own focus, which [Thumbnails.Focus] and
// [Thumbnails.Blur] change.
func (t *Thumbnails) FocusFrom(f *bloom.Focus) *Thumbnails {
	t.focus = f
	t.grid.FocusFrom(f)
	return t
}

// Focus focuses the thumbnails.
func (t *Thumbnails) Focus() tea.Cmd { return t.grid.Focus() }

// Blur removes the focus from the thumbnails.
func (t *Thumbnails) Blur() { t.grid.Blur() }

// Focused reports whether the thumbnails have focus.
func (t *Thumbnails) Focused() bool { return t.grid.Focused() }

// Layout implements [bloom.Child].
func (t *Thumbnails) Layout(ctx bloom.Context) bloom.Child {
	t.st, t.frame = t.styles.Ref(ctx), ctx.Frame
	t.captions = slices.ContainsFunc(t.pics, func(p *Picture) bool { return p.caption != "" })
	t.bind() // the user's keymap can have changed
	t.grid.Grid(collection.Grid{MinWidth: t.tile.W + t.st.Tile.GetHorizontalFrameSize()})
	node := bloom.Box(lipgloss.NewStyle(), t.grid)
	if t.Focused() {
		// This box doesn't take the focus itself, so its keys would work
		// wherever the focus is.
		node = node.Keys(t.pages()...)
	}
	return node
}

// thumbnail draws the picture of row r.
func (t *Thumbnails) thumbnail(r collection.Row) bloom.Child {
	p, st := t.pics[r.Index], t.st
	box, look := st.Tile, st.Caption
	switch {
	case r.Cursor && r.Focused:
		box, look = st.SelectedFocused, st.CaptionSelected
	case r.Cursor:
		box, look = st.Selected, st.CaptionSelected
	case r.Hovered:
		box = st.TileHover
	}
	body := bloom.Column(bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Centered(p.body(ctx, &st.Picture, p.thumbID, t.sizing, bloom.Size{W: ctx.Width(), H: ctx.Height()}))
	})))
	h := t.tile.H + box.GetVerticalFrameSize()
	if t.captions {
		body = bloom.Column(bloom.Fill(body), bloom.Fixed(1, bloom.Centered(bloom.Text(p.caption).Style(look).Truncate())))
		h++
	}
	return bloom.Column(bloom.Fixed(h, bloom.Box(box, body).On(on.Down(func() tea.Cmd {
		if t.focus == nil {
			t.grid.Focus() // with the model's focus, the Root does this
		}
		return nil
	}))))
}

// HandleKey handles the keys of the thumbnails while they have focus, and reports
// whether it used k. It's for a program that routes keys itself. With
// [bloom.Root.Update], the Root gives the thumbnails their keys.
func (t *Thumbnails) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !t.Focused() {
		return nil, false
	}
	if cmd, used := t.grid.HandleKey(k, t.onScreen()); used {
		return cmd, true
	}
	return key.Run(k, t.pages()...)
}

// onScreen returns the frame on screen, or nil before the first one.
func (t *Thumbnails) onScreen() *bloom.Frame {
	if t.frame == nil {
		return nil
	}
	return t.frame()
}

// pages are the keys that move by as many rows as show. The grid's own would
// move by one less.
func (t *Thumbnails) pages() []key.Handler {
	by := func(dir int) func() tea.Cmd {
		return func() tea.Cmd {
			v, _ := t.grid.Scrolled(t.onScreen())
			return t.grid.StepLines(dir * max(v.Visible, 1))
		}
	}
	km := t.keys.Get()
	return []key.Handler{key.Do(km.PageUp, by(-1)), key.Do(km.PageDown, by(1))}
}

// bind gives the grid the keys of the thumbnails.
func (t *Thumbnails) bind() {
	km := t.keys.Get()
	t.grid.KeyMap(collection.KeyMap{
		Left: km.Left, Right: km.Right, Up: km.Up, Down: km.Down,
		Home: km.First, End: km.Last, Activate: km.Open,
	})
}
