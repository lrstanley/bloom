// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // The names of the protocol are clearest where they're used.
package lsp

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// File is a file that's open in a [Server].
type File struct {
	server         *Server
	path, uri      string
	language       string
	also           editor.Assist
	syncing        sync.Mutex // held while the server is told of a change
	mu             sync.Mutex
	open           bool
	closed         bool
	sent           []version // what the server was told, the newest last
	problems       published
	fresh          bool // there are problems that the program doesn't have yet
	changed, close chan struct{}
}

// version is the text as the server knows it.
type version struct {
	n    int
	rev  uint64
	text bloom.Snapshot
}

// versions is how many of the last versions are kept, for problems that are found late.
const versions = 16

type (
	readyMsg struct {
		file *File
		err  error
	}
	problemsMsg struct {
		file *File
		rev  uint64
		all  []code.Diagnostic
	}
	endedMsg struct{ file *File }
)

// Open opens a file in the server. Path is where it is, though it may not be there yet,
// and language is what the protocol calls its language, such as "go" or
// "typescriptreact". The server sees the editor's text, not what's in the file.
func (s *Server) Open(path, language string) *File {
	f := &File{server: s, path: path, uri: uriOf(path), language: language, changed: make(chan struct{}, 1), close: make(chan struct{})}
	s.mu.Lock()
	s.files[f.uri] = f
	s.mu.Unlock()
	return f
}

// With adds what the program itself knows of the text to what the server does (see
// [editor.Join]). It stays once the server has ended.
func (f *File) With(a editor.Assist) *File { f.also = a; return f }

// Path returns the path of the file.
func (f *File) Path() string { return f.path }

// Init returns the command that waits for the server. Return it from the model's Init, or
// when the file is opened.
func (f *File) Init() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-f.server.ready:
			return readyMsg{f, f.server.err}
		case <-f.close:
			return nil
		}
	}
}

// Update handles a message for the editor that the file is in. Give it every message.
func (f *File) Update(msg tea.Msg, e *editor.Editor) tea.Cmd {
	switch msg := msg.(type) {
	case readyMsg:
		if msg.file != f {
			return nil
		}
		if msg.err != nil {
			e.Note(msg.err.Error(), style.Danger)
			return e.Assist(f.also).Init()
		}
		return tea.Batch(e.Assist(editor.Join(f.Assist(), f.also)).Init(), f.watch())
	case problemsMsg:
		if msg.file == f {
			e.DiagnosticsAt(f.uri, msg.rev, msg.all...)
			return f.watch()
		}
	case endedMsg:
		if msg.file == f {
			e.Assist(f.also).View().DiagnosticsOf(f.uri)
			e.Note(ErrClosed.Error(), style.Warning)
			return e.Init()
		}
	}
	return nil
}

// watch waits for the next problems.
func (f *File) watch() tea.Cmd {
	return func() tea.Msg {
		for {
			select {
			case <-f.changed:
				if msg, ok := f.take(); ok {
					return msg
				}
			case <-f.server.conn.done:
				return endedMsg{f}
			case <-f.close:
				return nil
			}
		}
	}
}

// published keeps what the server found, until the program takes it.
func (f *File) published(p published) {
	f.mu.Lock()
	f.problems, f.fresh = p, true
	f.mu.Unlock()
	select {
	case f.changed <- struct{}{}:
	default:
	}
}

func (f *File) take() (problemsMsg, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.fresh || len(f.sent) == 0 {
		return problemsMsg{}, false
	}
	f.fresh = false
	v := f.sent[len(f.sent)-1]
	if n := f.problems.Version; n != nil {
		found := false
		for _, w := range f.sent {
			if w.n == *n {
				v, found = w, true
			}
		}
		if !found {
			return problemsMsg{}, false // it's too old
		}
	}
	msg := problemsMsg{file: f, rev: v.rev}
	for i := range f.problems.Diagnostics {
		msg.all = append(msg.all, f.server.can.diagnostic(v.text, &f.problems.Diagnostics[i]))
	}
	return msg, true
}

// Assist returns what the server knows, for [editor.Editor.Assist]. [File.Update] sets it
// already. It's for a program that adds to it, or that leaves something out. Before the
// server is ready, the assistant has everything but the characters that trigger something.
func (f *File) Assist() editor.Assist {
	a := editor.Assist{Changed: f.sync, Complete: f.complete, Hover: f.hover, Signatures: f.signatures, Definition: f.definition, Format: f.format, Tokens: f.tokens}
	select {
	case <-f.server.ready:
	default:
		return a
	}
	can := &f.server.can
	a.Triggers, a.SignatureTriggers = can.triggers, can.signatureTriggers
	if !can.complete {
		a.Complete = nil
	}
	if !can.hover {
		a.Hover = nil
	}
	if !can.signatures {
		a.Signatures = nil
	}
	if !can.definition {
		a.Definition = nil
	}
	if !can.formatting {
		a.Format = nil
	}
	if len(can.tokens) == 0 {
		a.Tokens = nil
	}
	return a
}

// sync has the server know the text as it is in d.
func (f *File) sync(ctx context.Context, d editor.Doc) error {
	if err := f.server.wait(ctx); err != nil {
		return err
	}
	f.syncing.Lock()
	defer f.syncing.Unlock()
	f.mu.Lock()
	closed, open := f.closed, f.open
	var last version
	if open {
		last = f.sent[len(f.sent)-1]
	}
	f.mu.Unlock()
	if closed || open && d.Rev <= last.rev {
		return nil
	}
	next := version{n: last.n + 1, rev: d.Rev, text: d.Text}
	// It's kept first, since the server can answer before this goes on.
	f.mu.Lock()
	f.open = true
	f.sent = append(f.sent, next)
	if len(f.sent) > versions {
		f.sent = append(f.sent[:0], f.sent[1:]...)
	}
	f.mu.Unlock()
	if !open {
		return f.server.conn.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
			"uri": f.uri, "languageId": f.language, "version": next.n, "text": valid(d.String()),
		}})
	}
	change := map[string]any{"text": ""}
	if f.server.can.parts {
		change["range"], change["text"] = f.server.can.difference(last.text, d.Text)
	} else {
		change["text"] = valid(d.String())
	}
	return f.server.conn.notify("textDocument/didChange", map[string]any{
		"textDocument": map[string]any{"uri": f.uri, "version": next.n}, "contentChanges": []any{change},
	})
}

// difference returns the lines of old that aren't in next, and what's there instead.
func (a *abilities) difference(old, next lines) (where span, text string) {
	head, tail := common(old, next)
	var b strings.Builder
	for i := head; i < next.Len()-tail; i++ {
		b.WriteString(valid(next.Text(i)))
		b.WriteByte('\n')
	}
	// Every line ends in a newline, so there's always a line after.
	return span{Start: position{Line: head}, End: position{Line: old.Len() - tail}}, b.String()
}

// at has the server know the text, and returns the caret as the parameters of a request.
func (f *File) at(ctx context.Context, d editor.Doc) (map[string]any, error) {
	if err := f.sync(ctx, d); err != nil {
		return nil, err // what the server can do may not be known yet
	}
	return map[string]any{
		"textDocument": map[string]string{"uri": f.uri}, "position": f.server.can.to(d.Text, d.At),
	}, nil
}

// asked returns why a server is asked: for a key, or for a character that was typed.
func asked(trigger string) map[string]any {
	if trigger == "" {
		return map[string]any{"triggerKind": 1}
	}
	return map[string]any{"triggerKind": 2, "triggerCharacter": trigger}
}

func (f *File) complete(ctx context.Context, d editor.Doc, trigger string) ([]editor.Completion, error) {
	p, err := f.at(ctx, d)
	if err != nil {
		return nil, err
	}
	p["context"] = asked(trigger)
	var raw json.RawMessage
	err = f.server.conn.call(ctx, "textDocument/completion", p, &raw)
	if err != nil {
		return nil, err
	}
	var items []completionItem
	if json.Unmarshal(raw, &items) != nil {
		var list struct {
			Items []completionItem `json:"items"`
		}
		err = json.Unmarshal(raw, &list)
		if err != nil {
			return nil, err
		}
		items = list.Items
	}
	out := make([]editor.Completion, 0, len(items))
	for i := range items {
		out = append(out, f.completion(d, &items[i]))
	}
	return out, nil
}

func (f *File) completion(d editor.Doc, it *completionItem) editor.Completion {
	can := &f.server.can
	c := editor.Completion{Label: strings.TrimSpace(it.Label), Detail: it.Detail, Doc: string(it.Documentation), Insert: it.InsertText, Sort: it.SortText, Filter: strings.TrimSpace(it.FilterText), Preselect: it.Preselect}
	if c.Sort == "" {
		c.Sort = it.Label
	}
	if c.Detail == "" {
		c.Detail = strings.TrimSpace(it.LabelDetails.Detail + " " + it.LabelDetails.Description)
	}
	if it.Kind > 0 && it.Kind < len(kinds) {
		c.Kind = kinds[it.Kind]
	}
	if t := it.TextEdit; t != nil {
		c.Insert = t.NewText
		r := t.Range
		if r == nil {
			r = t.Insert
		}
		if r != nil {
			c.From, c.To = can.from(d.Text, r.Start), can.from(d.Text, r.End)
		}
	}
	for i := range it.Additional {
		if e, ok := can.edit(d.Text, &it.Additional[i]); ok {
			c.Also = append(c.Also, e)
		}
	}
	return c
}

func (a *abilities) edit(t lines, e *textEdit) (bloom.Edit, bool) {
	if e.Range == nil {
		return bloom.Edit{}, false
	}
	text := e.NewText
	from, to := a.from(t, e.Range.Start), a.from(t, e.Range.End)
	if e.Range.End.Line >= t.Len() { // past the newline that the text's last line has here
		text = strings.TrimSuffix(text, "\n")
	}
	return bloom.Edit{From: from, To: to, Text: text}, true
}

func (f *File) hover(ctx context.Context, d editor.Doc) (string, error) {
	p, err := f.at(ctx, d)
	if err != nil {
		return "", err
	}
	var res struct {
		Contents markup `json:"contents"`
	}
	err = f.server.conn.call(ctx, "textDocument/hover", p, &res)
	return string(res.Contents), err
}

func (f *File) signatures(ctx context.Context, d editor.Doc, trigger string) (editor.Signatures, error) {
	p, err := f.at(ctx, d)
	if err != nil {
		return editor.Signatures{}, err
	}
	why := asked(trigger)
	why["isRetrigger"] = false
	p["context"] = why
	var res signatureHelp
	err = f.server.conn.call(ctx, "textDocument/signatureHelp", p, &res)
	return res.signatures(), err
}

func (f *File) definition(ctx context.Context, d editor.Doc) ([]editor.Location, error) {
	p, err := f.at(ctx, d)
	if err != nil {
		return nil, err
	}
	var res locations
	err = f.server.conn.call(ctx, "textDocument/definition", p, &res)
	if err != nil {
		return nil, err
	}
	var out []editor.Location
	for _, l := range res {
		if l.TargetURI != "" {
			l.URI, l.Range = l.TargetURI, l.TargetRange
		}
		switch l.URI {
		case "":
		case f.uri:
			out = append(out, editor.Location{At: f.server.can.from(d.Text, l.Range.Start)})
		default:
			path := pathOf(l.URI)
			out = append(out, editor.Location{Path: path, At: f.server.can.inFile(path, l.Range.Start)})
		}
	}
	return out, nil
}

// inFile is from for a file that isn't open.
func (a *abilities) inFile(path string, p position) bloom.Pos {
	out := bloom.Pos{Line: max(p.Line, 0), Col: max(p.Character, 0)}
	if !a.utf16 || out.Col == 0 {
		return out
	}
	file, err := os.Open(path) //nolint:gosec // Only to count the characters of a line.
	if err != nil {
		return out
	}
	defer file.Close()
	const most = 16 << 20
	r := bufio.NewReader(io.LimitReader(file, most))
	for i := 0; ; i++ {
		line, readErr := r.ReadString('\n')
		if i == out.Line {
			out.Col = fromUTF16(line, out.Col)
			return out
		}
		if readErr != nil {
			return out
		}
	}
}

func (f *File) format(ctx context.Context, d editor.Doc) ([]bloom.Edit, error) {
	if err := f.sync(ctx, d); err != nil {
		return nil, err
	}
	size, spaces := cmp.Or(d.Tab, defaultTab), false
	if n := len(d.Indent); n > 0 && d.Indent[0] == ' ' {
		size, spaces = n, true
	}
	var res []textEdit
	err := f.server.conn.call(ctx, "textDocument/formatting", map[string]any{
		"textDocument": map[string]string{"uri": f.uri},
		"options":      map[string]any{"tabSize": size, "insertSpaces": spaces},
	}, &res)
	var out []bloom.Edit
	for i := range res {
		if e, ok := f.server.can.edit(d.Text, &res[i]); ok {
			out = append(out, e)
		}
	}
	return out, err
}

// defaultTab is how wide a tab is for a [editor.Doc] that doesn't say.
const defaultTab = 4

func (f *File) tokens(ctx context.Context, d editor.Doc) ([][]syntax.Token, error) {
	if err := f.sync(ctx, d); err != nil {
		return nil, err
	}
	var res struct {
		Data []int `json:"data"`
	}
	err := f.server.conn.call(ctx, "textDocument/semanticTokens/full", map[string]any{
		"textDocument": map[string]string{"uri": f.uri},
	}, &res)
	if _, refused := errors.AsType[*Error](err); refused {
		return nil, nil // it's busy, or the text changed, and it's asked again then
	}
	return f.server.can.lineTokens(d.Text, res.Data), err
}

// Saved tells the server that the text was saved. Some only check a file then.
func (f *File) Saved() tea.Cmd {
	return func() tea.Msg {
		f.mu.Lock()
		open := f.open && !f.closed
		f.mu.Unlock()
		if open {
			_ = f.server.conn.notify("textDocument/didSave", map[string]any{"textDocument": map[string]string{"uri": f.uri}})
		}
		return nil
	}
}

// Close tells the server that the file is no longer edited.
func (f *File) Close() tea.Cmd {
	return func() tea.Msg {
		f.syncing.Lock()
		defer f.syncing.Unlock()
		f.mu.Lock()
		open, closed := f.open, f.closed
		f.closed = true
		f.mu.Unlock()
		if closed {
			return nil
		}
		close(f.close)
		f.server.mu.Lock()
		if f.server.files[f.uri] == f {
			delete(f.server.files, f.uri)
		}
		f.server.mu.Unlock()
		if open {
			_ = f.server.conn.notify("textDocument/didClose", map[string]any{"textDocument": map[string]string{"uri": f.uri}})
		}
		return nil
	}
}
