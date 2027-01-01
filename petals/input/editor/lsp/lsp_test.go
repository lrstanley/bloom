// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

const all = `{"textDocumentSync":{"openClose":true,"change":2},"hoverProvider":true,"definitionProvider":{},
	"documentFormattingProvider":true,"completionProvider":{"triggerCharacters":[".",":"]},
	"signatureHelpProvider":{"triggerCharacters":["(",","]}}`

// TestSync edits a text at random, and checks that the server always has the same.
func TestSync(t *testing.T) {
	t.Parallel()
	for name, caps := range map[string]string{
		"parts":  all,
		"full":   `{"textDocumentSync":1}`,
		"object": `{"textDocumentSync":{"change":1},"positionEncoding":"utf-8"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, fake := start(t, caps, map[string]string{})
			f := s.Open("/src/a.go", "go")
			b := bloom.NewBuffer("one\ntwo\nthree\n世界 \U0001f680\n")
			rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // A test.
			pick := func() bloom.Pos { return b.PosOf(rnd.IntN(len(b.String()) + 1)) }
			texts := []string{"", "x", "\n", "a\nb\nc", "é\n"}
			for i := range 200 {
				if i > 0 {
					from, to := pick(), pick()
					if to.Before(from) {
						from, to = to, from
					}
					if to.Line-from.Line > 1 {
						to = from
					}
					b.Replace(b.Clamp(from), b.Clamp(to), texts[rnd.IntN(len(texts))])
				}
				if err := f.sync(soon(t), docOf(b, bloom.Pos{})); err != nil {
					t.Fatal(err)
				}
				// Asking something waits until it has read everything before.
				if err := s.Call(soon(t), "ping", nil, nil); err != nil {
					t.Fatal(err)
				}
				if got, _ := fake.has(); got != b.String()+"\n" {
					t.Fatalf("after %d edits, it has %q, want %q", i, got, b.String()+"\n")
				}
			}
		})
	}
}

func TestSyncOnlyGoesForward(t *testing.T) {
	t.Parallel()
	s, fake := start(t, all, map[string]string{})
	f := s.Open("/src/a.go", "go")
	b := bloom.NewBuffer("one")
	old := docOf(b, bloom.Pos{})
	b.Insert(bloom.Pos{}, "x")
	for _, d := range []editor.Doc{docOf(b, bloom.Pos{}), old} {
		if err := f.sync(soon(t), d); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Call(soon(t), "ping", nil, nil)
	if got, n := fake.has(); got != "xone\n" || n != 1 {
		t.Errorf("it has %q as version %d", got, n)
	}
}

func TestComplete(t *testing.T) {
	t.Parallel()
	s, fake := start(t, all, map[string]string{"textDocument/completion": `{"isIncomplete":true,"items":[
		{"label":"Println","kind":3,"detail":"func(a ...any)","documentation":{"kind":"markdown","value":"It prints."},"sortText":"1",
		 "textEdit":{"range":{"start":{"line":1,"character":4},"end":{"line":1,"character":6}},"newText":"Println()"},
		 "additionalTextEdits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"import x\n"}]},
		{"label":"Pi","kind":21,"labelDetails":{"description":"math"},"documentation":"A number.",
		 "textEdit":{"insert":{"start":{"line":1,"character":4},"end":{"line":1,"character":6}},"replace":{},"newText":"Pi"}},
		{"label":" odd","kind":99,"filterText":"odd.name","preselect":true}]}`})
	a := s.Open("/src/a.go", "go").Assist()
	// The rocket is two units of UTF-16, and four bytes.
	b := bloom.NewBuffer("package a\n\U0001f680x.Pr")
	got, err := a.Complete(soon(t), docOf(b, bloom.Pos{Line: 1, Col: 8}), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d completions", len(got))
	}
	c := got[0]
	if c.Insert != "Println()" || c.Detail != "func(a ...any)" || c.Doc != "It prints." || c.Kind != syntax.Function ||
		c.From != (bloom.Pos{Line: 1, Col: 6}) || c.To != (bloom.Pos{Line: 1, Col: 8}) || len(c.Also) != 1 || c.Also[0].Text != "import x\n" {
		t.Errorf("got %+v", c)
	}
	if c = got[1]; c.Detail != "math" || c.Doc != "A number." || c.Kind != syntax.Constant || c.From.Col != 6 {
		t.Errorf("got %+v", c)
	}
	if c = got[2]; c.Label != "odd" || c.Filter != "odd.name" || !c.Preselect {
		t.Errorf("got %+v", c)
	}
	if p := fake.params("textDocument/completion"); !strings.Contains(p, `"triggerCharacter":"."`) || !strings.Contains(p, `"character":6`) {
		t.Errorf("it was asked with %s", p)
	}
}

func TestAnswers(t *testing.T) {
	t.Parallel()
	for contents, want := range map[string]string{
		`{"contents":"plain"}`:                                 "plain",
		`{"contents":{"language":"go","value":"func f()"}}`:    "func f()",
		`{"contents":["one",{"language":"go","value":"two"}]}`: "one\n\ntwo",
		`{"contents":{"kind":"markdown","value":"**bold**"}}`:  "**bold**",
		`null`: "",
	} {
		s, _ := start(t, all, map[string]string{"textDocument/hover": contents})
		got, err := s.Open("/src/a.go", "go").Assist().Hover(soon(t), docOf(bloom.NewBuffer("a"), bloom.Pos{}))
		if err != nil || got != want {
			t.Errorf("%s: got %q and %v, want %q", contents, got, err, want)
		}
	}
	for raw, want := range map[string]editor.Location{
		`{"uri":"file:///src/a.go","range":{"start":{"line":0,"character":1}}}`:                        {At: bloom.Pos{Col: 1}},
		`[{"uri":"file:///src/b%20c.go","range":{"start":{"line":4,"character":1}}}]`:                  {Path: "/src/b c.go", At: bloom.Pos{Line: 4, Col: 1}},
		`[{"targetUri":"file:///src/d.go","targetSelectionRange":{"start":{"line":2,"character":0}}}]`: {Path: "/src/d.go", At: bloom.Pos{Line: 2}},
	} {
		s, _ := start(t, all, map[string]string{"textDocument/definition": raw})
		got, err := s.Open("/src/a.go", "go").Assist().Definition(soon(t), docOf(bloom.NewBuffer("abc"), bloom.Pos{}))
		if err != nil || len(got) != 1 || got[0] != want {
			t.Errorf("%s: got %v and %v, want %v", raw, got, err, want)
		}
	}
}

// A request that's given up before the server is ready doesn't touch what the server can
// do, which isn't known yet. The race detector finds it if one does.
func TestGivenUpBeforeReady(t *testing.T) {
	t.Parallel()
	s, _ := start(t, all, map[string]string{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = s.Open("/src/a.go", "go").Assist().Hover(ctx, docOf(bloom.NewBuffer("a"), bloom.Pos{}))
	if err := s.wait(soon(t)); err != nil {
		t.Fatal(err)
	}
}

func TestSignatures(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]editor.Signatures{
		`null`: {},
		// The names are also in others, and the rocket is two units of UTF-16.
		`{"signatures":[{"label":"f(🚀 a, a int)","documentation":"It does.","parameters":[
			{"label":"a"},{"label":"a int","documentation":{"kind":"markdown","value":"How many."}},{"label":[2,4]},{"label":"none"}]}],
			"activeParameter":1}`: {Param: 1, All: []editor.Signature{{Label: "f(🚀 a, a int)", Doc: "It does.", Params: []editor.Param{
			{From: 7, To: 8}, {From: 10, To: 15, Doc: "How many."}, {From: 2, To: 6}, {},
		}}}},
		`{"signatures":[{"label":"a"},{"label":"b","activeParameter":2}],"activeSignature":1,"activeParameter":0}`: {
			Active: 1, Param: 2, All: []editor.Signature{{Label: "a"}, {Label: "b"}},
		},
		`{"signatures":[{"label":"a"}],"activeSignature":7}`: {All: []editor.Signature{{Label: "a"}}},
	} {
		s, _ := start(t, all, map[string]string{"textDocument/signatureHelp": raw})
		f := s.Open("/src/a.go", "go")
		got, err := f.Assist().Signatures(soon(t), docOf(bloom.NewBuffer("f("), bloom.Pos{Col: 2}), "(")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v and %v, want %+v", raw, got, err, want)
		}
		if a := f.Assist(); a.SignatureTriggers != "(," {
			t.Errorf("the triggers are %q", a.SignatureTriggers)
		}
	}
}

func TestFormat(t *testing.T) {
	t.Parallel()
	s, fake := start(t, all, map[string]string{
		"textDocument/formatting": `[{"range":{"start":{"line":0,"character":0},"end":{"line":2,"character":0}},"newText":"x\n  y\n"}]`,
	})
	b := bloom.NewBuffer("x\n    y")
	d := docOf(b, bloom.Pos{})
	d.Indent = "    "
	edits, err := s.Open("/src/a.py", "python").Assist().Format(soon(t), d)
	if err != nil {
		t.Fatal(err)
	}
	b.Edit(edits...)
	if b.String() != "x\n  y" {
		t.Errorf("got %q", b.String())
	}
	if p := fake.params("textDocument/formatting"); !strings.Contains(p, `"insertSpaces":true`) {
		t.Errorf("it was asked with %s", p)
	}
}

func TestProblems(t *testing.T) {
	t.Parallel()
	s, fake := start(t, all, map[string]string{})
	f := s.Open("/src/a.go", "go")
	e := editor.New("one two")
	step := 0
	messages(t, f.Init(), func(msg tea.Msg) (tea.Cmd, bool) {
		cmd, _ := e.Update(msg, nil)
		cmd = tea.Batch(cmd, f.Update(msg, e))
		switch msg.(type) {
		case problemsMsg:
			return cmd, false
		case readyMsg:
		default:
			_ = s.Call(soon(t), "ping", nil, nil) // it has read everything after this
			if _, n := fake.has(); n == 1 && step == 0 {
				step++
				e.Insert("x\n") // the problems are of the text before
				fake.send(message{Method: "textDocument/publishDiagnostics", Params: json.RawMessage(`{"uri":"file:///src/a.go","version":1,"diagnostics":[
					{"range":{"start":{"line":0,"character":4},"end":{"line":0,"character":7}},"severity":2,"code":"SA1","source":"vet","message":"bad","tags":[1]}]}`)})
			}
		}
		return cmd, true
	})
	got := e.View().Problems()
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	d := got[0]
	if d.From != (bloom.Pos{Line: 1, Col: 4}) || d.To != (bloom.Pos{Line: 1, Col: 7}) || d.Tone != style.Warning || d.Code != "SA1" || d.Source != "vet" || !d.Unused {
		t.Errorf("got %+v", d)
	}
}

func TestTokens(t *testing.T) {
	t.Parallel()
	s, _ := start(t, `{"semanticTokensProvider":{"legend":{"tokenTypes":["string","type","variable","label"],
		"tokenModifiers":["definition","readonly"]},"full":{"delta":true}}}`, map[string]string{
		// "a", the rest of the first line, and after a line, one that's fixed, and some that are of no use.
		"textDocument/semanticTokens/full": `{"data":[0,0,1,2,0, 0,4,2,1,1, 2,1,1,2,2, 0,1,1,0,0, 0,1,1,9,0, 9,0,1,1,0, 1,1]}`,
	})
	f := s.Open("/src/a.go", "go")
	if err := s.wait(soon(t)); err != nil {
		t.Fatal(err)
	}
	a := f.Assist()
	if a.Tokens == nil || a.Hover != nil {
		t.Fatal("it doesn't say what the server can do")
	}
	// The rocket is two units, and four bytes.
	got, err := a.Tokens(soon(t), docOf(bloom.NewBuffer("a \U0001f680xy\n\n bcd"), bloom.Pos{}))
	want := [][]syntax.Token{
		{{Start: 0, End: 1, Kind: syntax.Variable}, {Start: 6, End: 8, Kind: syntax.Type}},
		nil,
		{{Start: 1, End: 2, Kind: syntax.Constant}},
	}
	if err != nil || !slices.EqualFunc(got, want, slices.Equal[[]syntax.Token]) {
		t.Errorf("got %v and %v, want %v", got, err, want)
	}
}

// TestLocal uses a server that's a part of the program, besides what the program knows.
func TestLocal(t *testing.T) {
	t.Parallel()
	f := &fake{t: t, answers: map[string]string{
		"initialize": `{"capabilities":{"textDocumentSync":1,"hoverProvider":true}}`, "textDocument/hover": `{"contents":"from the server"}`,
	}, asked: map[string]json.RawMessage{}}
	ended := make(chan struct{})
	s := Local(func(conn io.ReadWriteCloser) error {
		f.conn = conn
		f.run()
		close(ended)
		return nil
	}, Config{})
	file := s.Open("a.rules", "rules").With(editor.Assist{
		Check: func(context.Context, editor.Doc) ([]code.Diagnostic, error) {
			return []code.Diagnostic{{Message: "from the program"}}, nil
		},
	})
	e := editor.New("a")
	messages(t, file.Init(), func(msg tea.Msg) (tea.Cmd, bool) {
		cmd, _ := e.Update(msg, nil)
		return tea.Batch(cmd, file.Update(msg, e)), len(e.View().Problems()) == 0
	})
	if got, err := file.Assist().Hover(soon(t), docOf(e.Buffer(), bloom.Pos{})); got != "from the server" || err != nil {
		t.Errorf("got %q and %v", got, err)
	}
	_ = s.Close()
	select {
	case <-ended:
	case <-soon(t).Done():
		t.Error("the server still runs")
	}
}

func TestServerRequests(t *testing.T) {
	t.Parallel()
	s, fake := start(t, all, map[string]string{})
	if err := s.Call(soon(t), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}
	for method, want := range map[string]string{
		"workspace/configuration": `[{"fast":true},{"fast":true}]`,
		"workspace/applyEdit":     `{"applied":false,"failureReason":"this editor doesn't change files for a server"}`,
	} {
		res, fail := s.handle(method, json.RawMessage(`{"items":[{},{}]}`))
		if b, _ := json.Marshal(res); fail != nil || string(b) != want {
			t.Errorf("%s: got %s and %v", method, b, fail)
		}
	}
	if _, fail := s.handle("workspace/unknown", nil); fail == nil {
		t.Error("an unknown request has an answer")
	}
	_ = fake
}

func TestServerThatHangsOrEnds(t *testing.T) {
	t.Parallel()
	s, fake := start(t, all, map[string]string{"textDocument/hover": "never", "shutdown": "never"})
	a := s.Open("/src/a.go", "go").Assist()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	d := docOf(bloom.NewBuffer("a"), bloom.Pos{})
	if _, err := a.Hover(ctx, d); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a request that's canceled returns %v", err)
	}
	time.AfterFunc(50*time.Millisecond, func() { _ = fake.conn.Close() })
	if _, err := a.Hover(soon(t), d); !errors.Is(err, ErrClosed) {
		t.Errorf("a request to a server that ends returns %v", err)
	}
}

func TestBadMessages(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"huge":     "Content-Length: 99999999999\r\n\r\n",
		"negative": "Content-Length: -5\r\n\r\n",
		"not JSON": "Content-Length: 3\r\n\r\nabc",
		"no size":  "Hello: there\r\n\r\n",
	} {
		s, fake := start(t, all, map[string]string{})
		_ = s.Call(soon(t), "ping", nil, nil)
		_, _ = fake.conn.Write([]byte(raw))
		if err := s.Call(soon(t), "ping", nil, nil); err == nil {
			t.Errorf("%s: the server is still used", name)
		}
	}
}

func TestMissingProgram(t *testing.T) {
	t.Parallel()
	if _, err := Start(Config{Command: []string{"no-such-language-server"}}); err == nil {
		t.Error("it started")
	}
	if _, err := Start(Config{}); err == nil {
		t.Error("it started nothing")
	}
}

func TestURIs(t *testing.T) {
	t.Parallel()
	for path, uri := range map[string]string{"/a b/ü#1.go": "file:///a%20b/%C3%BC%231.go", "C:/x.go": "file:///C:/x.go"} {
		if got := uriOf(path); got != uri {
			t.Errorf("%s is %s, want %s", path, got, uri)
		}
		if got := pathOf(uri); got != path {
			t.Errorf("%s is %s, want %s", uri, got, path)
		}
	}
}
