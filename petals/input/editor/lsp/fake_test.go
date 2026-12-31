// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// fake is a server that keeps the text it's told, and answers with what it's given.
type fake struct {
	t       *testing.T
	conn    io.ReadWriteCloser
	answers map[string]string // by the method, as JSON

	mu      sync.Mutex
	text    string
	version int
	asked   map[string]json.RawMessage // the parameters by the method
}

// start returns a server that's connected to a fake one.
func start(t *testing.T, capabilities string, answers map[string]string) (*Server, *fake) {
	t.Helper()
	here, there := net.Pipe()
	f := &fake{t: t, conn: there, answers: answers, asked: map[string]json.RawMessage{}}
	f.answers["initialize"] = `{"capabilities":` + capabilities + `}`
	go f.run()
	s := Connect(here, Config{Dir: "/src", Options: map[string]any{"fast": true}})
	t.Cleanup(func() { _ = s.Close() })
	return s, f
}

func (f *fake) run() {
	r := bufio.NewReader(f.conn)
	for {
		m, err := read(r)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.asked[m.Method] = m.Params
		switch m.Method {
		case "textDocument/didOpen":
			var p struct {
				TextDocument struct {
					Text    string `json:"text"`
					Version int    `json:"version"`
				} `json:"textDocument"`
			}
			_ = json.Unmarshal(m.Params, &p)
			f.text, f.version = p.TextDocument.Text, p.TextDocument.Version
		case "textDocument/didChange":
			f.change(m.Params)
		}
		f.mu.Unlock()
		if len(m.ID) > 0 && m.Method != "" {
			res := f.answers[m.Method]
			if res == "never" {
				continue
			}
			if res == "" {
				res = "null"
			}
			f.send(message{ID: m.ID, Result: json.RawMessage(res)})
		}
		if m.Method == "exit" {
			_ = f.conn.Close()
		}
	}
}

func (f *fake) change(params json.RawMessage) {
	var p struct {
		TextDocument struct {
			Version int `json:"version"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Range *span  `json:"range"`
			Text  string `json:"text"`
		} `json:"contentChanges"`
	}
	_ = json.Unmarshal(params, &p)
	f.version = p.TextDocument.Version
	for _, c := range p.ContentChanges {
		if c.Range == nil {
			f.text = c.Text
			continue
		}
		at := func(p position) int {
			n := 0
			for range p.Line {
				n += strings.IndexByte(f.text[n:], '\n') + 1
			}
			return n + p.Character
		}
		from, to := at(c.Range.Start), at(c.Range.End)
		f.text = f.text[:from] + c.Text + f.text[to:]
	}
}

func (f *fake) send(m message) {
	c := conn{rw: f.conn}
	_ = c.send(m)
}

func (f *fake) has() (text string, version int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.text, f.version
}

func (f *fake) params(method string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.asked[method])
}

// docOf returns a text as the editor gives it to an assistant.
func docOf(b *bloom.Buffer, at bloom.Pos) editor.Doc {
	return editor.Doc{Text: b.Snapshot(), Rev: b.Rev(), At: at}
}

func soon(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// messages runs commands one after another, for as long as fn wants another message.
func messages(t *testing.T, cmd tea.Cmd, fn func(tea.Msg) (tea.Cmd, bool)) {
	t.Helper()
	got := make(chan tea.Msg, 100)
	var run func(cmd tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			msg := cmd()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, c := range batch {
					run(c)
				}
				return
			}
			if msg != nil {
				got <- msg
			}
		}()
	}
	run(cmd)
	end := time.After(10 * time.Second)
	for {
		select {
		case msg := <-got:
			next, more := fn(msg)
			if !more {
				return
			}
			run(next)
		case <-end:
			t.Fatal("it took too long")
		}
	}
}
