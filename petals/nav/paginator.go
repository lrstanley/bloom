// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"fmt"
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// PageMsg says that the user went to another page of a [Paginator], or changed
// how many items a page has. The paginator sends it when [Paginator.OnChange]
// isn't set.
type PageMsg struct {
	// ID is the ID of the [Paginator].
	ID bloom.ID
	// From is the index of the page it was on, and Index that of the page it's on
	// now. They can be the same if Size changed.
	From, Index int
	// Size is how many items a page has. The first item of the page is at
	// Index*Size.
	Size int
}

// Paginator shows which page of something the user is on, and goes to others. The
// program decides what's on a page, by reading [Paginator.Bounds] or
// [Paginator.Index]. [PaginatorLook] lists the ways to show the pages. Make one
// with [NewPaginator].
type Paginator struct {
	id     bloom.ID
	total  int
	size   int
	at     int
	styles styled.Styles[PaginatorStyles]
	drawn  PaginatorStyles // the styles of the layout drawn last
	look   PaginatorLook
	tone   style.Tone
	keys   key.Keys[PaginatorKeyMap]
	ranges func(from, to, total int) string

	disabled bool

	focus   *bloom.Focus
	focused bool
	hovered pagePart

	sizes []int // as the program gave them
	pick  *dropdown.Select[int]

	noJump  bool
	jumping bool
	field   *input.Text
	back    bloom.ID // what had the focus before the field

	onChange func(PageMsg) tea.Cmd
}

// pagePart is a part of a paginator that can be under the pointer: the page with
// that index, or one of those below.
type pagePart int

const (
	noPart pagePart = -1 - iota
	prevPart
	nextPart
	countPart // the "3 / 12"
	enterPart // the "⏎"
	lessPart  // the "…" before the current page
	morePart  // the "…" after it
)

// NewPaginator returns a paginator on the first page of total items, with the
// default styles and keys. A page has one item until [Paginator.SetSize] says
// otherwise, so total is also the number of pages.
func NewPaginator(total int) *Paginator {
	p := &Paginator{
		total:   max(total, 0),
		size:    1,
		tone:    style.Primary,
		keys:    key.NewKeys(DefaultPaginatorKeyMap()),
		hovered: noPart,
	}
	p.styles = styled.New(func(sc style.Scope) PaginatorStyles { return PaginatorStylesFor(sc, p.look, p.tone) })
	p.drawn = p.styles.Get()
	p.field = input.NewText().Restrict(input.IsDigit).
		StylesFunc(func(style.Scope) input.Styles { return p.drawn.Field }).
		OnChange(func(input.ChangeMsg) tea.Cmd { return nil }).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return p.submit() })
	p.pick = dropdown.New[int]().Placeholder("").
		StylesFunc(func(style.Scope) dropdown.SelectStyles { return p.drawn.Size }).
		OnChange(func(msg dropdown.ChangeMsg[int]) tea.Cmd {
			from := p.at
			p.SetSize(msg.Value)
			return p.report(from)
		})
	// Both start focused.
	p.field.Blur()
	p.pick.Blur()
	return p.SetID(bloom.NewID("paginator"))
}

// PageRange returns which items a page shows, such as "101–125 of 288", for
// [Paginator.Range]. If there are none, that's "0 of 0".
func PageRange(from, to, total int) string {
	if total == 0 {
		return "0 of 0"
	}
	return fmt.Sprintf("%d–%d of %d", from, to, total)
}

// ID returns the paginator's ID. It is the ID of the node of its pages in the
// frame, which takes focus.
func (p *Paginator) ID() bloom.ID { return p.id }

// SetID replaces the ID that [NewPaginator] made.
func (p *Paginator) SetID(id bloom.ID) *Paginator {
	p.id = id
	p.field.SetID(id.Sub("jump"))
	p.pick.SetID(id.Sub("size"))
	return p
}

// SetTotal sets how many items there are. If the page the paginator is on is now
// past the end, it's on the last one. It doesn't run [Paginator.OnChange].
func (p *Paginator) SetTotal(total int) *Paginator {
	p.total = max(total, 0)
	p.at = min(p.at, p.Pages()-1)
	return p
}

// Total returns how many items there are.
func (p *Paginator) Total() int { return p.total }

// SetSize sets how many items a page has, at least 1. The paginator goes to the
// page that has the first item of the one it was on. It doesn't run
// [Paginator.OnChange].
func (p *Paginator) SetSize(size int) *Paginator {
	if size = max(size, 1); size != p.size {
		p.at, p.size = p.at*p.size/size, size
		p.options()
	}
	return p
}

// Size returns how many items a page has.
func (p *Paginator) Size() int { return p.size }

// Sizes puts a select before the pages, to pick how many items a page has. The
// size there is now is one of its options too. Without sizes, the default, there
// is no select.
func (p *Paginator) Sizes(sizes ...int) *Paginator {
	p.sizes = sizes
	p.options()
	return p
}

// options sets the options of the select, with the size there is now picked.
func (p *Paginator) options() {
	if len(p.sizes) == 0 {
		return
	}
	sizes := append(slices.Clone(p.sizes), p.size)
	sizes = slices.DeleteFunc(sizes, func(n int) bool { return n < 1 })
	slices.Sort(sizes)
	sizes = slices.Compact(sizes)
	opts := make([]dropdown.Option[int], len(sizes))
	for i, n := range sizes {
		opts[i] = dropdown.Option[int]{Value: n, Label: strconv.Itoa(n)}
	}
	if !slices.Equal(p.pick.Options(), opts) {
		p.pick.SetOptions(opts...)
	}
	p.pick.SetValue(p.size)
}

// Range sets fn to return the text before the pages that says which items the
// page shows. They are counted from 1, and all three are 0 if there are none.
// [PageRange] is such a function. With nil, the default, there is no text.
func (p *Paginator) Range(fn func(from, to, total int) string) *Paginator { p.ranges = fn; return p }

// Jumps sets whether the user can type the number of the page to go to. By
// default, they can.
func (p *Paginator) Jumps(enabled bool) *Paginator {
	p.noJump = !enabled
	if !enabled {
		p.closeJump()
	}
	return p
}

// Look sets how the pages are shown. The default is [PaginatorNumbers].
func (p *Paginator) Look(l PaginatorLook) *Paginator { p.look = l; return p.restyle() }

// Tone sets the tone of the current page. The default is [style.Primary].
func (p *Paginator) Tone(t style.Tone) *Paginator { p.tone = t; return p.restyle() }

func (p *Paginator) restyle() *Paginator { p.styles.Reset(); return p }

// Styles sets how the paginator looks, whatever the theme. It replaces the styles
// that [Paginator.Look] and [Paginator.Tone] give.
func (p *Paginator) Styles(st PaginatorStyles) *Paginator { p.styles.Set(st); return p }

// StylesFunc sets fn to return the styles for the theme and layer the paginator is
// drawn on (see [bloom.Context.Theme]). It replaces the styles that
// [Paginator.Look] and [Paginator.Tone] give. fn runs each time the paginator is
// drawn, so cache styles that are slow to make until what they're made from
// changes.
func (p *Paginator) StylesFunc(fn func(sc style.Scope) PaginatorStyles) *Paginator {
	p.styles.Func(fn)
	return p
}

// KeyMap sets the keys the paginator handles.
func (p *Paginator) KeyMap(km PaginatorKeyMap) *Paginator { p.keys.Set(km); return p }

// Rebind makes the paginator take its keys, and those of its select and its field,
// from lk, such as the user's keymap, by the IDs of its [PaginatorKeyMap].
func (p *Paginator) Rebind(lk key.Lookup) *Paginator {
	p.keys.Use(lk)
	p.field.Rebind(lk)
	p.pick.Rebind(lk)
	return p
}

// Disabled sets whether the paginator is dimmed, and the user can't go to another
// page or change the size. The program still can.
func (p *Paginator) Disabled(disabled bool) *Paginator {
	p.disabled = disabled
	if disabled {
		p.Blur()
	}
	p.pick.Disabled(disabled)
	return p
}

// OnChange sets fn to run when the paginator goes to another page, or the user
// picks another size. Without it, the paginator sends a [PageMsg].
func (p *Paginator) OnChange(fn func(PageMsg) tea.Cmd) *Paginator { p.onChange = fn; return p }

// FocusFrom makes the paginator take focus from f, the model's focus. The
// paginator is focused while f has its ID, and the arrows go to the pages before
// and after then. With [bloom.WithFocus], the tab key and a click focus it. The
// select of [Paginator.Sizes] takes the focus on its own.
//
// Without FocusFrom, the paginator keeps its own focus, which only
// [Paginator.Focus] and [Paginator.Blur] change. Use FocusFrom as soon as anything
// else on screen can be focused, so that typing the number of a page doesn't reach
// it.
func (p *Paginator) FocusFrom(f *bloom.Focus) *Paginator {
	p.focus = f
	p.field.FocusFrom(f)
	p.pick.FocusFrom(f)
	return p
}

// Focus focuses the paginator, unless it's disabled.
func (p *Paginator) Focus() tea.Cmd {
	if p.disabled {
		return nil
	}
	if p.focus != nil {
		p.focus.Set(p.id)
	}
	p.focused = true
	return nil
}

// Blur removes the focus from the paginator, and closes its field and the menu of
// its select. If the field had the focus, that goes back to where it was.
func (p *Paginator) Blur() {
	p.closeJump()
	p.pick.Blur()
	if p.focus != nil && p.focus.Is(p.id) {
		p.focus.Clear()
	}
	p.focused = false
}

// Focused reports whether the paginator has focus.
func (p *Paginator) Focused() bool {
	switch {
	case p.disabled:
		return false
	case p.focus != nil:
		return p.focus.Is(p.id)
	}
	return p.focused
}

// Index returns the index of the current page. The first page is 0.
func (p *Paginator) Index() int { return p.at }

// Pages returns how many pages there are. That's 1 if there are no items.
func (p *Paginator) Pages() int { return max((p.total-1)/p.size+1, 1) }

// Bounds returns which items the current page has, from from up to to, to slice
// them with:
//
//	from, to := m.pages.Bounds()
//	rows := m.rows[from:to]
func (p *Paginator) Bounds() (from, to int) {
	from = p.at * p.size
	return from, min(from+p.size, p.total)
}

// Select puts the paginator on page i, and doesn't run [Paginator.OnChange]. It
// does nothing if i is out of range.
func (p *Paginator) Select(i int) *Paginator {
	if i >= 0 && i < p.Pages() {
		p.at = i
	}
	return p
}

// Go goes to page i, and runs [Paginator.OnChange]. It does nothing if i is out of
// range, or the current page.
func (p *Paginator) Go(i int) tea.Cmd {
	if i < 0 || i >= p.Pages() || i == p.at {
		return nil
	}
	from := p.at
	p.at = i
	return p.report(from)
}

// Next goes to the page after the current one, if there is one.
func (p *Paginator) Next() tea.Cmd { return p.Go(p.at + 1) }

// Prev goes to the page before the current one, if there is one.
func (p *Paginator) Prev() tea.Cmd { return p.Go(p.at - 1) }

// report tells the program about a change of the page or the size.
func (p *Paginator) report(from int) tea.Cmd {
	msg := PageMsg{ID: p.id, From: from, Index: p.at, Size: p.size}
	if p.onChange != nil {
		return p.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// reach reports whether the user can go to page i from the current one.
func (p *Paginator) reach(i int) bool {
	return !p.disabled && i >= 0 && i < p.Pages() && i != p.at
}

// jumps reports whether the user can open the field for the number of a page.
func (p *Paginator) jumps() bool { return !p.noJump && !p.disabled && !p.jumping && p.Pages() > 1 }

// Jumping reports whether the field for the number of a page is open.
func (p *Paginator) Jumping() bool { return p.jumping }

// Jump opens a field in place of the pages, to type the number of the one to go to,
// and focuses it. The field closes when the number is submitted or canceled, and
// the focus goes back to where it was. It also closes when the focus leaves it.
//
// Jump does nothing if there's only one page, or the paginator is disabled or
// doesn't have [Paginator.Jumps].
func (p *Paginator) Jump() tea.Cmd {
	if !p.jumps() {
		return nil
	}
	p.back = ""
	if p.focus != nil {
		p.back = p.focus.Current()
	}
	p.jumping, p.hovered = true, noPart
	p.field.Limit(digits(p.Pages())).SetValue(strconv.Itoa(p.at + 1))
	p.field.Editor().SelectAll() // so that typing replaces it
	p.field.Keys(key.Do(p.keys.Get().Cancel, func() tea.Cmd { p.closeJump(); return nil }))
	return p.field.Focus()
}

// closeJump closes the field. If it has the focus, that goes back to where it was.
func (p *Paginator) closeJump() {
	if !p.jumping {
		return
	}
	held := p.field.Focused()
	p.jumping, p.hovered = false, noPart
	p.field.Blur()
	if held && p.focus != nil {
		p.focus.Set(p.back)
	}
}

// submit goes to the page whose number is in the field, or to the nearest there is.
func (p *Paginator) submit() tea.Cmd {
	n, err := strconv.Atoi(p.field.Value())
	p.closeJump()
	if err != nil { // it's empty
		return nil
	}
	return p.Go(min(max(n, 1), p.Pages()) - 1)
}

// leave closes the field if the focus has left it, and keeps the focus off a field
// that's closed.
func (p *Paginator) leave() {
	switch {
	case p.focus == nil:
		if !p.pick.IsOpen() {
			// A click focuses the select, and nothing would take the focus from it
			// again once its menu closes.
			p.pick.Blur()
		}
	case !p.jumping:
		if p.focus.Is(p.field.ID()) { // from a dialog that opened over it, and closed
			p.focus.Set(p.back)
		}
	case p.field.Focused():
	case p.focus.Is(p.id) && !p.focus.Visible():
		p.focus.Set(p.field.ID()) // a click beside the field, such as on the "⏎"
	default:
		p.closeJump()
	}
}

// Update handles the menu of the sizes closing, and text that's pasted into the
// field for the number of a page. It closes the field when the focus has left it.
// f is the frame on screen. It reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. A paginator
// without either doesn't need it. Update ignores key presses, which reach the
// paginator through the Root, or through [Paginator.HandleKey].
func (p *Paginator) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	p.leave()
	cmd, used := p.pick.Update(msg, f)
	if used || !p.jumping {
		return cmd, used
	}
	fcmd, used := p.field.Update(msg, f)
	return tea.Batch(cmd, fcmd), used
}

// HandleKey runs the paginator's binding for k with [key.Run], if there is one, and
// reports whether it used k. The open field and the select come first, then the keys
// that work only with focus, and then those that work wherever the focus is. f is
// the frame on screen.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], the Root
// gives keys to the bindings on the paginator's nodes.
func (p *Paginator) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if p.jumping && p.field.Focused() {
		return p.field.HandleKey(k, f)
	}
	if cmd, used := p.pick.HandleKey(k, f); used {
		return cmd, true
	}
	if p.Focused() {
		if cmd, used := key.Run(k, p.focusedKeys()...); used {
			return cmd, true
		}
	}
	return key.Run(k, p.anywhereKeys()...)
}

// to returns the handler that goes to page i with b. If the user can't go there,
// the key is left to the nodes around the paginator, and out of help.
func (p *Paginator) to(b key.Binding, i func() int) key.Handler {
	return key.Do(b, func() tea.Cmd { return p.Go(i()) }).When(func() bool { return p.reach(i()) })
}

func (p *Paginator) before() int { return p.at - 1 }
func (p *Paginator) after() int  { return p.at + 1 }
func (p *Paginator) first() int  { return 0 }
func (p *Paginator) last() int   { return p.Pages() - 1 }

// anywhereKeys returns the bindings that work wherever the focus is.
func (p *Paginator) anywhereKeys() []key.Handler {
	km := p.keys.Get()
	return []key.Handler{
		p.to(km.Prev, p.before), p.to(km.Next, p.after),
		key.Do(km.Jump, p.Jump).When(p.jumps),
	}
}

// focusedKeys returns the bindings that work while the paginator has focus.
func (p *Paginator) focusedKeys() []key.Handler {
	km := p.keys.Get()
	return []key.Handler{
		p.to(km.Left, p.before), p.to(km.Right, p.after),
		p.to(km.First, p.first), p.to(km.Last, p.last),
	}
}

// wheel goes to the page before or after, while the paginator has focus. Otherwise,
// scrolling past it would turn the page.
func (p *Paginator) wheel(dx, dy int) tea.Cmd {
	d := dy
	if d == 0 {
		d = dx
	}
	i := p.at + min(max(d, -1), 1)
	if !p.Focused() || !p.reach(i) {
		return on.Pass
	}
	return p.Go(i)
}

// digits returns how many digits n has.
func digits(n int) int { return len(strconv.Itoa(n)) }
