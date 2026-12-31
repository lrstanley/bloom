// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"strconv"
	"sync"
)

// maxMessage is how large a message from the server can be.
const maxMessage = 64 << 20

// ErrClosed is what requests return once the server has ended.
var ErrClosed = errors.New("the language server has ended")

// Error is what a server answers if it can't do something.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error implements error.
func (e *Error) Error() string { return e.Message }

// codeNoMethod says that there's no such method.
const codeNoMethod = -32601

// message is any message of JSON-RPC: a request, a notification or an answer.
type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// conn sends messages to a server and takes those from it.
type conn struct {
	rw io.ReadWriteCloser

	writing sync.Mutex

	mu      sync.Mutex
	last    int64
	waiting map[int64]chan message
	err     error
	done    chan struct{} // closed once the server has ended

	// handle takes the requests and notifications of the server. What it returns is
	// the answer to a request.
	handle func(method string, params json.RawMessage) (any, *Error)
}

func newConn(rw io.ReadWriteCloser, handle func(string, json.RawMessage) (any, *Error)) *conn {
	return &conn{rw: rw, waiting: map[int64]chan message{}, done: make(chan struct{}), handle: handle}
}

// run reads messages until the server ends.
func (c *conn) run() {
	r := bufio.NewReader(c.rw)
	var err error
	for err == nil {
		var m message
		if m, err = read(r); err == nil {
			c.take(m)
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
		err = ErrClosed
	}
	c.mu.Lock()
	c.err = err
	c.mu.Unlock()
	close(c.done)
	_ = c.rw.Close() // nothing is read anymore, so writing could wait forever
}

// read reads a message, which comes after headers that say how long it is.
func read(r *bufio.Reader) (m message, err error) {
	head, err := textproto.NewReader(r).ReadMIMEHeader()
	if err != nil {
		return m, err
	}
	n, err := strconv.Atoi(head.Get("Content-Length"))
	if err != nil || n < 0 || n > maxMessage {
		return m, fmt.Errorf("the language server sent a message of length %q", head.Get("Content-Length"))
	}
	b := make([]byte, n)
	if _, err = io.ReadFull(r, b); err != nil {
		return m, err
	}
	if err = json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("the language server sent a message that isn't JSON: %w", err)
	}
	return m, nil
}

func (c *conn) take(m message) {
	if m.Method == "" { // an answer
		id, err := strconv.ParseInt(string(m.ID), 10, 64)
		if err != nil {
			return
		}
		c.mu.Lock()
		ch := c.waiting[id]
		delete(c.waiting, id)
		c.mu.Unlock()
		if ch != nil {
			ch <- m
		}
		return
	}
	res, fail := c.handle(m.Method, m.Params)
	if len(m.ID) == 0 {
		return
	}
	answer := message{ID: m.ID, Error: fail}
	if fail == nil {
		answer.Result, _ = json.Marshal(res)
	}
	// The server may not read before what it writes is read.
	go func() { _ = c.send(answer) }()
}

func (c *conn) send(m message) error {
	m.Version = "2.0"
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	b = append([]byte("Content-Length: "+strconv.Itoa(len(b))+"\r\n\r\n"), b...)
	if _, err = c.rw.Write(b); err != nil {
		return ErrClosed
	}
	return nil
}

func (c *conn) notify(method string, params any) error {
	p, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.send(message{Method: method, Params: p})
}

// call sends a request and waits for the answer, which goes to result unless that's nil.
func (c *conn) call(ctx context.Context, method string, params, result any) error {
	m := message{Method: method}
	if params != nil {
		p, err := json.Marshal(params)
		if err != nil {
			return err
		}
		m.Params = p
	}
	ch := make(chan message, 1)
	c.mu.Lock()
	c.last++
	id := c.last
	c.waiting[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
	}()
	m.ID = strconv.AppendInt(nil, id, 10)
	if err := c.send(m); err != nil {
		return err
	}
	select {
	case m = <-ch:
	case <-ctx.Done():
		go func() { _ = c.notify("$/cancelRequest", map[string]int64{"id": id}) }()
		return ctx.Err()
	case <-c.done:
		select {
		case m = <-ch: // it answered first
		default:
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.err
		}
	}
	if m.Error != nil {
		return m.Error
	}
	if result == nil || len(m.Result) == 0 {
		return nil
	}
	return json.Unmarshal(m.Result, result)
}
