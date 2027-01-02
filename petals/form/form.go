// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
)

// ErrCanceled is what [Form.Run] returns if the user leaves the form without
// submitting it.
var ErrCanceled = errors.New("form canceled")

// SubmitMsg reports that the user submitted a form whose fields are all valid.
// The form sends it when [Form.OnSubmit] isn't set.
type SubmitMsg struct {
	// ID is the form's ID.
	ID bloom.ID
}

// CancelMsg reports that the user left a form, and that any changes were
// discarded. The form sends it when [Form.OnCancel] isn't set.
type CancelMsg struct {
	// ID is the form's ID.
	ID bloom.ID
}

// Words are what a form says besides the program's own labels. An empty one
// keeps its default.
type Words struct {
	// Next and Back are the labels of the buttons that turn a wizard's pages.
	Next, Back string
	// Unsaved is asked before changes are discarded. Discard and Keep are the
	// labels of the buttons that answer it.
	Unsaved, Discard, Keep string
	// Progress returns the text for page n of a wizard with total pages.
	Progress func(n, total int) string
}

// Form is a list of labeled fields with buttons under them. Make one with
// [New], and give it the model's focus with [Form.FocusFrom].
type Form struct {
	id     bloom.ID
	items  []Item
	rows   []*Row
	pages  []*page // the wizard's
	whole  []*page // all of the form as one page
	styles styled.Styles[Styles]
	keys   key.Keys[KeyMap]
	moves  key.Keys[bloom.FocusKeyMap] // the keys that move the focus, for the hint and shift+tab

	title    string
	framed   bool
	wizard   bool
	labels   Placement
	tone     style.Tone
	words    Words
	confirm  bool
	noSubmit bool // leaves out the button
	noCancel bool
	validate func() error
	submit   func() error
	onSubmit func() tea.Cmd
	onCancel func() tea.Cmd

	focus *bloom.Focus
	seen  bloom.FocusSession // the focus as of the last Update

	last   *Row // the last one that had the focus
	page   *page
	turned time.Time // when the page came in, and from which side
	from   bloom.Direction
	top    int  // the first row in sight
	follow bool // keep the field with focus in sight
	err    error
	sent   []baseline // what the rows started from before the last submit, for an error of it

	asking bool     // asks whether to discard the changes
	back   bloom.ID // what had the focus before the form took it to a button

	busy bool

	stepper *nav.Stepper // the wizard's steps

	buttons struct{ cancel, back, next, submit, keep, discard *control.Button }

	now func() time.Time
}

// page is what a form shows at a time.
type page struct {
	id    bloom.ID // of its contents, which scroll
	group *Group   // whose title and help it has, or nil
	items []Item
	rows  []*Row
	tried bool // it was checked, so its step shows an error
}

// visible reports whether the page is shown. One whose section is hidden still is
// if it has a field from outside the section to show.
func (p *page) visible() bool {
	return p.group == nil || holds(p.group.when) || slices.ContainsFunc(p.rows, (*Row).visible)
}

func (p *page) title() string {
	if p.group == nil {
		return ""
	}
	return p.group.title
}

// New returns a form of items: a [Field] for each value to fill in, and
// a [Section], [Note] or [Content] to arrange them. It has the default styles and
// keys, and buttons that cancel and submit it.
func New(items ...Item) *Form {
	m := &Form{
		id: bloom.NewID("form"), items: items, confirm: true, tone: style.Primary,
		keys: key.NewKeys(DefaultKeyMap()), moves: key.NewKeys(bloom.DefaultFocusKeyMap()),
		words: Words{
			Next: "Next", Back: "Back",
			Unsaved: "Discard the changes?", Discard: "Discard", Keep: "Keep editing",
			Progress: progress,
		},
		follow: true, now: time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.tone) })

	// Every page can be picked, because goTo stops at the first one that isn't
	// valid. The form turns the pages itself, so it needn't hear of it.
	m.stepper = nav.NewStepper().AnyOrder(true).OnGo(m.goTo).OnChange(func(nav.StepMsg) tea.Cmd { return nil })

	b := &m.buttons
	b.cancel = control.NewButton("Cancel").Variant(style.Ghost).OnPress(m.Cancel)
	b.back = control.NewButton(m.words.Back).Variant(style.Soft).OnPress(m.Back)
	b.next = control.NewButton(m.words.Next).Tone(m.tone).OnPress(m.Next)
	b.submit = control.NewButton("Submit").Tone(m.tone).OnPress(m.Submit)
	b.keep = control.NewButton(m.words.Keep).Variant(style.Soft).OnPress(m.keep)
	b.discard = control.NewButton(m.words.Discard).Tone(style.Danger).OnPress(m.discard)

	m.collect()
	for _, r := range m.rows {
		if r.c.OnSubmit != nil {
			r.c.OnSubmit(m.advance)
		}
	}
	m.rebindRows(nil)
	m.showKeys()
	m.SetID(m.id).FocusFrom(&bloom.Focus{})
	for _, r := range m.rows {
		if r.bound == nil || r.bound.IsZero() || r.bound.Load() {
			r.store() // the default of a control, as it is once it's all set up
		}
	}
	m.rebase()
	m.review() // so that Row.Err is right from the start
	return m
}

// collect finds the form's rows, and splits its items into pages.
func (m *Form) collect() {
	var walk func(p *page, items []Item, groups []*Group)
	walk = func(p *page, items []Item, groups []*Group) {
		for _, it := range items {
			switch it := it.(type) {
			case *Row:
				it.groups = groups
				p.rows = append(p.rows, it)
			case *Group:
				walk(p, it.items, append(slices.Clip(groups), it))
			case *block:
			}
		}
	}
	// A field outside every section goes on the page of the section before it, or
	// on that of the first section.
	var loose []Item
	for _, it := range m.items {
		g, ok := it.(*Group)
		switch {
		case ok:
			m.pages = append(m.pages, &page{group: g, items: append(loose, g)})
			loose = nil
		case len(m.pages) == 0:
			loose = append(loose, it)
		default:
			p := m.pages[len(m.pages)-1]
			p.items = append(slices.Clip(p.items), it)
		}
	}
	if len(m.pages) == 0 {
		m.pages = []*page{{items: loose}}
	}
	for _, p := range m.pages {
		walk(p, p.items, nil)
	}
	all := &page{items: m.items}
	walk(all, m.items, nil)
	m.rows, m.whole = all.rows, []*page{all}
	m.assign()
}

// assign records which page each row is on.
func (m *Form) assign() {
	pages := m.whole
	if m.wizard {
		pages = m.pages
	}
	for _, p := range pages {
		for _, r := range p.rows {
			r.page = p
		}
	}
	m.page = pages[0]
}

// shownPages returns the pages that aren't skipped.
func (m *Form) shownPages() []*page {
	if !m.wizard {
		return m.whole
	}
	out := make([]*page, 0, len(m.pages))
	for _, p := range m.pages {
		if p.visible() {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return m.pages[:1]
	}
	return out
}

// ID returns the form's ID, which is also the ID of its node in the frame.
func (m *Form) ID() bloom.ID { return m.id }

// SetID sets the form's ID, replacing the one [New] made. The IDs of its buttons
// are made from it.
func (m *Form) SetID(id bloom.ID) *Form {
	m.id = id
	b := &m.buttons
	b.cancel.SetID(id.Sub("cancel"))
	b.back.SetID(id.Sub("back"))
	b.next.SetID(id.Sub("next"))
	b.submit.SetID(id.Sub("submit"))
	b.keep.SetID(id.Sub("keep"))
	b.discard.SetID(id.Sub("discard"))
	m.stepper.SetID(id.Sub("steps"))
	m.whole[0].id = id.Sub("page")
	for i, p := range m.pages {
		p.id = id.Sub("page").Sub(i)
	}
	return m
}

// Title sets the form's title. It's drawn above the fields, or on the top border
// of a [Form.Framed] form, with a mark after it while the form has changes.
func (m *Form) Title(s string) *Form { m.title = s; return m }

// Framed sets whether the form draws a box around itself. The title goes on its
// top border, the scrollbar on its right one, and the keys that move between
// fields on the bottom one.
func (m *Form) Framed(on bool) *Form { m.framed = on; return m }

// Wizard sets whether each top-level [Section] is a page of its own, with a header
// of steps above them. A page must be valid before the next one shows. A field
// outside every section goes on the page of the section before it, or on the
// first page, and keeps that page in place while its section is hidden.
func (m *Form) Wizard(on bool) *Form {
	m.wizard = on
	m.assign()
	return m
}

// Labels sets where the labels go. The default is [Auto].
func (m *Form) Labels(p Placement) *Form { m.labels = p; return m }

// Look sets the look of every control in the form that has an [input.Look], such
// as an input or a select. The default is the look that each has.
//
// Set the look here rather than on each control, so that the labels line up with
// the text in boxed fields.
func (m *Form) Look(l input.Look) *Form {
	for _, r := range m.rows {
		if r.c.Look != nil {
			r.c.Look(l)
			r.boxed = l == input.Boxed
		}
	}
	return m
}

// Tone sets the tone of the submit button, the headings and the field with focus.
// The default is [style.Primary].
func (m *Form) Tone(t style.Tone) *Form {
	m.tone = t
	m.buttons.submit.Tone(t)
	m.buttons.next.Tone(t)
	m.styles.Reset()
	return m
}

// Styles sets how the form looks, whatever the theme.
func (m *Form) Styles(s Styles) *Form { m.styles.Set(s); return m }

// StylesFunc sets fn to return the form's styles for the theme and the layer it's
// drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the form is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *Form) StylesFunc(fn func(sc style.Scope) Styles) *Form {
	m.styles.Func(fn)
	return m
}

// SubmitLabel sets the label of the button that submits the form, for example
// "Create". The default is "Submit". An empty label leaves the button out.
func (m *Form) SubmitLabel(s string) *Form {
	m.buttons.submit.Label(s)
	m.noSubmit = s == ""
	return m
}

// CancelLabel sets the label of the button that leaves the form. The default is
// "Cancel". An empty label leaves the button out, but not its key.
func (m *Form) CancelLabel(s string) *Form {
	m.buttons.cancel.Label(s)
	m.noCancel = s == ""
	return m
}

// Words sets what the form says besides that, for example in another language.
func (m *Form) Words(w Words) *Form {
	o, b := &m.words, &m.buttons
	w.Next, w.Back = cmp.Or(w.Next, o.Next), cmp.Or(w.Back, o.Back)
	w.Unsaved, w.Discard, w.Keep = cmp.Or(w.Unsaved, o.Unsaved), cmp.Or(w.Discard, o.Discard), cmp.Or(w.Keep, o.Keep)
	if w.Progress == nil {
		w.Progress = o.Progress
	}
	*o = w
	b.next.Label(w.Next)
	b.back.Label(w.Back)
	b.keep.Label(w.Keep)
	b.discard.Label(w.Discard)
	return m
}

func progress(n, total int) string {
	return "step " + strconv.Itoa(n) + " of " + strconv.Itoa(total)
}

// KeyMap sets the keys the form handles.
func (m *Form) KeyMap(km KeyMap) *Form { m.keys.Set(km); return m.showKeys() }

// Rebind has the form look up its keys in lk by their IDs, for example in the
// user's keymap. It does the same for the form's controls and buttons.
func (m *Form) Rebind(lk key.Lookup) *Form {
	m.keys.Use(lk)
	m.moves.Use(lk)
	m.rebindRows(lk)
	for _, b := range m.allButtons() {
		b.Rebind(lk)
	}
	return m.showKeys()
}

func (m *Form) rebindRows(lk key.Lookup) {
	for _, r := range m.rows {
		switch {
		case r.c.Rebind == nil:
		case r.c.OnSubmit != nil:
			r.c.Rebind(advancing{lk, m})
		case lk != nil:
			r.c.Rebind(lk)
		}
	}
}

// km returns the keys in effect. If the key lookup changed them, it first shows
// the new ones on the buttons.
func (m *Form) km() *KeyMap {
	if m.keys.Sync() {
		m.showKeys()
	}
	return m.keys.Get()
}

func (m *Form) showKeys() *Form {
	km, b := m.keys.Get(), &m.buttons
	b.cancel.ShowKey(km.Cancel)
	b.keep.ShowKey(km.Cancel)
	b.discard.ShowKey(km.Discard)
	b.back.ShowKey(km.PrevPage)
	b.next.ShowKey(km.NextPage)
	b.submit.ShowKey(km.Submit)
	return m
}

func (m *Form) allButtons() []*control.Button {
	b := &m.buttons
	return []*control.Button{b.cancel, b.back, b.next, b.submit, b.keep, b.discard}
}

// ConfirmDiscard sets whether leaving a form that has changes asks first. The
// question takes the place of the buttons. The default is true.
func (m *Form) ConfirmDiscard(on bool) *Form { m.confirm = on; return m }

// Validate sets fn to check the form as a whole when it's submitted, once every
// field is valid. Return [At] to show an error at a field. Any other error shows
// above the buttons.
func (m *Form) Validate(fn func() error) *Form { m.validate = fn; return m }

// SubmitWith sets fn to do the work of submitting the form, for example to send it
// to a server. fn runs in a command, so it can take its time. It can read the
// variables the form is bound to, because they don't change while it runs, but it
// mustn't touch the rest of the model.
//
// While fn runs, the submit button shows a spinner and the fields are disabled.
// If fn returns nil, [Form.OnSubmit] runs. If it returns an error, the user can
// change the form and try again. [At] puts the error at a field:
//
//	SubmitWith(func() error {
//		err := client.Create(svc)
//		if errors.Is(err, api.ErrExists) {
//			return form.At(&svc.Name, errors.New("already taken"))
//		}
//		return err
//	})
func (m *Form) SubmitWith(fn func() error) *Form { m.submit = fn; return m }

// OnSubmit sets fn to run once the form is submitted. Without it, the form sends
// a [SubmitMsg].
//
// By then the form has no changes anymore: it starts from the values that were
// submitted. If the program doesn't take them, [Form.SetErr] makes them changes
// again.
func (m *Form) OnSubmit(fn func() tea.Cmd) *Form { m.onSubmit = fn; return m }

// OnCancel sets fn to run when the user leaves the form without submitting it.
// Without it, the form sends a [CancelMsg].
func (m *Form) OnCancel(fn func() tea.Cmd) *Form { m.onCancel = fn; return m }

// FocusFrom has the form's fields and buttons take their focus from f, the model's
// focus, which the program also gives to its Root with [bloom.WithFocus]. Without
// it, the form can be drawn but not used.
func (m *Form) FocusFrom(f *bloom.Focus) *Form {
	m.focus, m.seen = f, f.Session()
	for _, r := range m.rows {
		r.focusFrom(f)
	}
	for _, b := range m.allButtons() {
		b.FocusFrom(f)
	}
	return m
}

// Focus focuses the first field on the page that's shown.
func (m *Form) Focus() tea.Cmd {
	for _, r := range m.page.rows {
		if r.focusable() {
			return m.focusRow(r)
		}
	}
	return m.buttons.submit.Focus()
}

// Focused reports whether one of the form's fields or buttons has the focus.
func (m *Form) Focused() bool {
	if m.current() != nil {
		return true
	}
	for _, b := range m.allButtons() {
		if b.Focused() {
			return true
		}
	}
	return false
}

// Dirty reports whether a value differs from the one the form started from.
func (m *Form) Dirty() bool { return slices.ContainsFunc(m.rows, (*Row).dirty) }

// Page returns the index of the page that a [Form.Wizard] shows, among those that
// aren't skipped.
func (m *Form) Page() int { return max(slices.Index(m.shownPages(), m.page), 0) }

// IsSubmitting reports whether the function of [Form.SubmitWith] is running.
func (m *Form) IsSubmitting() bool { return m.busy }

// Err returns the error that shows above the buttons.
func (m *Form) Err() error { return m.err }
