// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax"
	tea "charm.land/bubbletea/v2"
)

// Doc is the text as it was when the [Assist] was asked something. It doesn't change, so
// another goroutine can read it.
type Doc struct {
	Text bloom.Snapshot
	// Rev is the revision of the text (see [bloom.Buffer.Rev]).
	Rev uint64
	// At is where the caret was.
	At bloom.Pos
	// Tab is how many columns wide a tab is, and Indent what a level of indentation is, a
	// tab or some spaces.
	Tab    int
	Indent string
}

// String returns all of the text. Its lines end in "\n".
func (d Doc) String() string { return d.Text.String() + "\n" }

// Line returns the caret's line, up to the caret and from it.
func (d Doc) Line() (before, after string) {
	s := d.Text.Text(d.At.Line)
	n := min(d.At.Col, len(s))
	return s[:n], s[n:]
}

// Assist is what knows about the code. Every function is optional, and the keys for those
// that are missing do nothing.
//
// The functions can be the program's own, for a language that only it has, such as the
// queries or the configuration that it takes. There's nothing to run or to connect to:
//
//	e.Assist(editor.Assist{
//		Check: func(_ context.Context, d editor.Doc) ([]code.Diagnostic, error) {
//			return problems(query.Parse(d.String())), nil
//		},
//		Complete: func(_ context.Context, d editor.Doc, _ string) ([]editor.Completion, error) {
//			return columns, nil
//		},
//	})
//
// Or they ask a language server, as [bloomfx.dev/petals/input/editor/lsp] does for those
// that other editors use. [Join] uses several at once.
//
// The editor runs them in other goroutines, outside its Update, so they can take their
// time. They must not use the editor, but the [Doc]. The editor cancels ctx once it no
// longer needs the answer. An error is shown on the line under the text.
type Assist struct {
	// Changed is told the text at first, and then a moment after each change.
	Changed func(ctx context.Context, d Doc) error
	// Check returns what's wrong with the text. It's asked at first, and then a moment
	// after each change.
	Check func(ctx context.Context, d Doc) ([]code.Diagnostic, error)
	// Tokens returns what the parts of each line are that a highlighter can't tell, such as
	// which names are types. They're drawn over what the highlighter found. It's asked when
	// Check is.
	Tokens func(ctx context.Context, d Doc) ([][]syntax.Token, error)
	// Complete returns what could go at the caret. trigger is the character of Triggers
	// that was typed, or empty if a word was typed or the key was pressed.
	Complete func(ctx context.Context, d Doc, trigger string) ([]Completion, error)
	// Triggers are the characters after which Complete is asked at once, such as ".".
	Triggers string
	// Hover returns what to say about what's at the caret, in Markdown or plain text. It's
	// also asked when the pointer rests on a word (see [Editor.MouseHover]).
	Hover func(ctx context.Context, d Doc) (string, error)
	// Signatures returns the ways to call the function whose arguments the caret is in. It's
	// asked after one of the characters of SignatureTriggers, such as "(,", and then
	// whenever the caret moves, until there are none. trigger is that character, or empty if
	// the caret moved or the key was pressed.
	Signatures        func(ctx context.Context, d Doc, trigger string) (Signatures, error)
	SignatureTriggers string
	// Definition returns where what's at the caret comes from.
	Definition func(ctx context.Context, d Doc) ([]Location, error)
	// Format returns the edits that format the text. Their positions are those in d.
	Format func(ctx context.Context, d Doc) ([]bloom.Edit, error)
}

// Location is a place in a file.
type Location struct {
	// Path is the file, or empty for the one that's edited.
	Path string
	At   bloom.Pos
}

// OpenMsg asks the program to open another file, which has the definition of what the
// caret was at.
type OpenMsg struct {
	Location

	// ID is the editor's ID.
	ID bloom.ID
}

// Completion is something that could go at the caret.
type Completion struct {
	// Label is what's shown, and what the user's typing is compared with, unless Filter is
	// set. Detail goes beside it, for example its type, and Doc is said about it while it's
	// selected, in Markdown or plain text.
	Label, Detail, Doc string
	// Filter is what the user's typing is compared with, if that's not the label.
	Filter string
	// Kind is what it is, which gives it its color.
	Kind syntax.Kind
	// Insert is what's put in, if that's not the label. It replaces what's between From
	// and To if To isn't zero, and otherwise the word at the caret.
	Insert   string
	From, To bloom.Pos
	// Also are edits elsewhere in the text, such as an import.
	Also []bloom.Edit
	// Sort orders those that fit what's typed equally well, such as all that start with
	// it. The default is the order they're in.
	Sort string
	// Preselect has the menu start at this one rather than the first, if it fits what's
	// typed as well as that.
	Preselect bool
	// Fallback leaves it out while anything else fits what's typed. It's for guesses, such
	// as the words of the text.
	Fallback bool

	order int // among those of other assistants (see [Join])
}

// Signatures are the ways to call the function whose arguments the caret is in.
type Signatures struct {
	// All has one for each way, and is empty where the caret isn't in a call. Active is the
	// one that fits what's there so far.
	All    []Signature
	Active int
	// Param is which parameter the argument at the caret is for, or -1 for none.
	Param int
}

// Signature is a way to call a function.
type Signature struct {
	// Label is how it's written, for example "Fprint(w io.Writer, a ...any)". Doc is what
	// it does, in Markdown or plain text.
	Label, Doc string
	Params     []Param
}

// Param is a parameter of a [Signature].
type Param struct {
	// From and To are the bytes of the label that it's at.
	From, To int
	// Doc is what it's for.
	Doc string
}

// changeWait is how long the text stays the same before the assistant is told of it.
const changeWait = 200 * time.Millisecond

type (
	tellMsg struct {
		id  bloom.ID
		rev uint64
	}
	toldMsg struct {
		id  bloom.ID
		err error
	}
	checkedMsg struct {
		id   bloom.ID
		err  error
		take func()
	}
	answerMsg struct {
		id     bloom.ID
		q      *question
		seq    uint64
		err    error
		take   func() tea.Cmd
		silent bool
	}
)

// Assist sets what knows about the code.
func (e *Editor) Assist(a Assist) *Editor {
	e.assist, e.told = a, 0
	if e.checking != nil {
		e.checking()
		e.checking = nil
	}
	e.view.DiagnosticsOf(checks)
	e.view.Names(e.buf.Rev(), nil)
	e.dismiss()
	return e
}

func (e *Editor) doc() Doc {
	return Doc{Text: e.buf.Snapshot(), Rev: e.buf.Rev(), At: e.sel.Head, Tab: e.buf.TabWidth(), Indent: e.unit()}
}

// watches reports whether the assistant wants to know when the text changes.
func (a *Assist) watches() bool { return a.Changed != nil || a.Check != nil || a.Tokens != nil }

// tell tells the assistant of the text in a moment, unless it knows it.
func (e *Editor) tell() tea.Cmd {
	if !e.assist.watches() || e.told == e.buf.Rev() {
		return nil
	}
	msg := tellMsg{id: e.ID(), rev: e.buf.Rev()}
	if e.told == 0 {
		return func() tea.Msg { return msg }
	}
	return tea.Tick(changeWait, func(time.Time) tea.Msg { return msg })
}

// question is something that the assistant is asked. What's asked next takes its place.
type question struct {
	stop context.CancelFunc
	seq  uint64    // counts them
	at   bloom.Pos // where the caret was, or before the text if it's not about that
}

func (q *question) cancel() {
	if q.stop != nil {
		q.stop()
		q.stop = nil
	}
	q.seq++ // an answer that's on its way isn't needed either
}

// request asks the assistant something about d.
func (e *Editor) request(q *question, d Doc, silent bool, fn func(ctx context.Context) (func() tea.Cmd, error)) tea.Cmd {
	q.cancel()
	ctx, cancel := context.WithCancel(context.Background())
	q.stop, q.at = cancel, d.At
	id, seq := e.ID(), q.seq
	return func() tea.Msg {
		defer cancel()
		take, err := fn(ctx)
		if ctx.Err() != nil {
			return nil
		}
		return answerMsg{id: id, q: q, seq: seq, err: err, take: take, silent: silent}
	}
}

// answered handles the messages of the assistant.
func (e *Editor) answered(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tellMsg:
		if msg.id != e.ID() {
			return nil, false
		}
		if msg.rev != e.buf.Rev() || e.telling || !e.assist.watches() {
			return nil, true // it changed again since, or is told once this is done
		}
		e.told = msg.rev
		check := e.check()
		fn, d, id := e.assist.Changed, e.doc(), msg.id
		if fn == nil {
			return check, true
		}
		e.telling = true
		return tea.Batch(check, func() tea.Msg { return toldMsg{id: id, err: fn(context.Background(), d)} }), true
	case checkedMsg:
		if msg.id != e.ID() {
			return nil, false
		}
		if msg.err != nil {
			e.Note(msg.err.Error(), style.Danger)
			return nil, true
		}
		msg.take()
		return nil, true
	case toldMsg:
		if msg.id != e.ID() {
			return nil, false
		}
		e.telling = false
		if msg.err != nil {
			e.Note(msg.err.Error(), style.Danger)
		}
		return e.tell(), true
	case answerMsg:
		if msg.id != e.ID() {
			return nil, false
		}
		if msg.seq != msg.q.seq {
			return nil, true
		}
		msg.q.stop = nil
		switch {
		case msg.err != nil:
			if !msg.silent {
				e.Note(msg.err.Error(), style.Danger)
			}
		default:
			cmd := msg.take()
			return tea.Batch(cmd, e.changed()), true
		}
		return nil, true
	case restMsg:
		if msg.id != e.ID() {
			return nil, false
		}
		return e.rested(msg), true
	}
	return nil, false
}

// checks owns the diagnostics of [Assist.Check].
const checks = "assist"

// check asks what's wrong with the text and what its parts are, in place of what was asked
// about the text before it.
func (e *Editor) check() tea.Cmd {
	a := e.assist
	if a.Check == nil && a.Tokens == nil {
		return nil
	}
	if e.checking != nil {
		e.checking()
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.checking = cancel
	id, d := e.ID(), e.doc()
	run := func(fn func() (func(), error)) tea.Cmd {
		return func() tea.Msg {
			take, err := fn()
			if ctx.Err() != nil {
				return nil
			}
			return checkedMsg{id: id, err: err, take: take}
		}
	}
	var cmds []tea.Cmd
	if a.Check != nil {
		cmds = append(cmds, run(func() (func(), error) {
			ds, err := a.Check(ctx, d)
			return func() { e.DiagnosticsAt(checks, d.Rev, ds...) }, err
		}))
	}
	if a.Tokens != nil {
		cmds = append(cmds, run(func() (func(), error) {
			lines, err := a.Tokens(ctx, d)
			return func() { e.view.Names(d.Rev, lines) }, err
		}))
	}
	return tea.Batch(cmds...)
}

// Join returns an assistant that asks all of as at once. Completions, diagnostics and
// definitions are those of all of them. Of completions that fit what's typed equally well,
// those of the first come first. For what's at the caret, for signatures and for the edits
// that format the text, the first that has an answer is used. Where tokens overlap, the
// later ones go on top. An error is returned only if none has an answer.
func Join(as ...Assist) Assist {
	var out Assist
	for _, a := range as {
		out.Triggers += a.Triggers
		out.SignatureTriggers += a.SignatureTriggers
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc) error { return a.Changed }); len(fns) > 0 {
		out.Changed = func(ctx context.Context, d Doc) error {
			errs := make([]error, len(fns))
			var all sync.WaitGroup
			for i, fn := range fns {
				all.Go(func() { errs[i] = fn(ctx, d) })
			}
			all.Wait()
			return errors.Join(errs...)
		}
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc) ([]code.Diagnostic, error) { return a.Check }); len(fns) > 0 {
		out.Check = func(ctx context.Context, d Doc) ([]code.Diagnostic, error) { return all(ctx, d, fns) }
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc) ([]Location, error) { return a.Definition }); len(fns) > 0 {
		out.Definition = func(ctx context.Context, d Doc) ([]Location, error) { return all(ctx, d, fns) }
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc, string) ([]Completion, error) { return a.Complete }); len(fns) > 0 {
		out.Complete = func(ctx context.Context, d Doc, trigger string) ([]Completion, error) {
			asks := make([]func(context.Context, Doc) ([]Completion, error), len(fns))
			for i, fn := range fns {
				asks[i] = func(ctx context.Context, d Doc) ([]Completion, error) {
					items, err := fn(ctx, d, trigger)
					items = inOrder(items)
					for k := range items {
						items[k].order = i<<24 + k
					}
					return items, err
				}
			}
			return all(ctx, d, asks)
		}
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc) (string, error) { return a.Hover }); len(fns) > 0 {
		out.Hover = func(ctx context.Context, d Doc) (string, error) {
			return first(ctx, d, fns, func(s string) bool { return strings.TrimSpace(s) != "" })
		}
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc, string) (Signatures, error) { return a.Signatures }); len(fns) > 0 {
		out.Signatures = func(ctx context.Context, d Doc, trigger string) (Signatures, error) {
			asks := make([]func(context.Context, Doc) (Signatures, error), len(fns))
			for i, fn := range fns {
				asks[i] = func(ctx context.Context, d Doc) (Signatures, error) { return fn(ctx, d, trigger) }
			}
			return first(ctx, d, asks, func(s Signatures) bool { return len(s.All) > 0 })
		}
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc) ([]bloom.Edit, error) { return a.Format }); len(fns) > 0 {
		out.Format = func(ctx context.Context, d Doc) ([]bloom.Edit, error) {
			return first(ctx, d, fns, func(es []bloom.Edit) bool { return len(es) > 0 })
		}
	}
	if fns := pick(as, func(a Assist) func(context.Context, Doc) ([][]syntax.Token, error) { return a.Tokens }); len(fns) > 0 {
		out.Tokens = func(ctx context.Context, d Doc) ([][]syntax.Token, error) {
			each := make([]func(context.Context, Doc) ([][][]syntax.Token, error), len(fns))
			for i, fn := range fns {
				each[i] = func(ctx context.Context, d Doc) ([][][]syntax.Token, error) {
					got, err := fn(ctx, d)
					if len(got) == 0 {
						return nil, err
					}
					return [][][]syntax.Token{got}, err
				}
			}
			found, err := all(ctx, d, each)
			lines := make([][]syntax.Token, d.Text.Len())
			for _, got := range found {
				for i := range min(len(got), len(lines)) {
					lines[i] = append(lines[i], got[i]...)
				}
			}
			return lines, err
		}
	}
	return out
}

// pick returns what of returns for those that have it.
func pick[F any](as []Assist, of func(Assist) F) (fns []F) {
	for _, a := range as {
		if fn := of(a); !reflect.ValueOf(fn).IsNil() {
			fns = append(fns, fn)
		}
	}
	return fns
}

// all returns the answers of all of fns, which run at the same time.
func all[T any](ctx context.Context, d Doc, fns []func(context.Context, Doc) ([]T, error)) ([]T, error) {
	answers, errs := make([][]T, len(fns)), make([]error, len(fns))
	var wait sync.WaitGroup
	for i, fn := range fns {
		wait.Go(func() { answers[i], errs[i] = fn(ctx, d) })
	}
	wait.Wait()
	out := slices.Concat(answers...)
	if len(out) > 0 {
		return out, nil
	}
	return nil, errors.Join(errs...)
}

// first returns the first answer of fns, in their order, that's good.
func first[T any](ctx context.Context, d Doc, fns []func(context.Context, Doc) (T, error), good func(T) bool) (out T, err error) {
	for _, fn := range fns {
		got, e := fn(ctx, d)
		if e == nil && good(got) {
			return got, nil
		}
		err = errors.Join(err, e)
	}
	return out, err
}

// DiagnosticsAt shows what's wrong with the text, for diagnostics that were made from
// the text as it was at revision rev (see [Doc]). They move to where their text is now.
// They're ignored if that's too long ago to tell. They replace those of the same owner
// (see [code.View.DiagnosticsOf]).
//
// It's for what finds problems on its own time, such as a build that the program runs.
// [Assist.Check] is simpler where the editor can ask.
func (e *Editor) DiagnosticsAt(owner string, rev uint64, ds ...code.Diagnostic) *Editor {
	if rev != e.buf.Rev() {
		cs, ok := e.buf.Changes(rev)
		if !ok {
			return e
		}
		ds = slices.Clone(ds)
		for i := range ds {
			r := bloom.Range{Anchor: ds[i].From, Head: ds[i].To}
			for _, c := range cs {
				r = c.MapRange(r)
			}
			ds[i].From, ds[i].To = r.Anchor, r.Head
		}
	}
	e.view.DiagnosticsOf(owner, ds...)
	return e
}

// Definition goes to where what's at the caret comes from. For another file, the editor
// sends an [OpenMsg].
func (e *Editor) Definition() tea.Cmd {
	fn := e.assist.Definition
	if fn == nil {
		return nil
	}
	d := e.doc()
	return e.request(&e.asking, d, false, func(ctx context.Context) (func() tea.Cmd, error) {
		at, err := fn(ctx, d)
		return func() tea.Cmd {
			switch {
			case len(at) == 0:
				e.Note("no definition", style.Neutral)
			case at[0].Path == "":
				e.Go(at[0].At)
			default:
				msg := OpenMsg{ID: e.ID(), Location: at[0]}
				return func() tea.Msg { return msg }
			}
			return nil
		}, err
	})
}

// Format formats the text.
func (e *Editor) Format() tea.Cmd {
	fn := e.assist.Format
	if fn == nil || e.readOnly {
		return nil
	}
	d := e.doc()
	cmd := e.request(&e.asking, d, false, func(ctx context.Context) (func() tea.Cmd, error) {
		edits, err := fn(ctx, d)
		return func() tea.Cmd {
			if e.buf.Rev() != d.Rev {
				e.Note("the text changed while it was formatted", style.Warning)
			} else if e.Edit(edits...) {
				e.show(false)
			}
			return nil
		}, err
	})
	e.asking.at.Line = -1 // it's not about the caret
	return cmd
}

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}
