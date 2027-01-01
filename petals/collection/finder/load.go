// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"sync"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

const (
	// feedFirst is how long the first items are collected before they show, and
	// feedEvery how long those after them are.
	feedFirst = 15 * time.Millisecond
	feedEvery = 80 * time.Millisecond
)

// feed collects what a load sends, until Update takes it. However fast the items
// come, they're taken at most once per feedEvery.
type feed struct {
	mu    sync.Mutex
	items []Item
	wake  chan struct{} // holds a value while there are items
	done  chan struct{} // closed once the load has ended
	err   error         // why it failed, set before done is closed
}

func (f *feed) send(items []Item) {
	if len(items) == 0 {
		return
	}
	f.mu.Lock()
	f.items = append(f.items, items...)
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

func (f *feed) take() []Item {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := f.items
	f.items = nil
	select {
	case <-f.wake:
	default:
	}
	return items
}

// fedMsg has the items that a load sent since the last one. The last one has done
// set. next waits for the one after it.
type fedMsg struct {
	id    bloom.ID
	seq   int
	items []Item
	done  bool
	err   error
	next  tea.Cmd
}

// next returns the command that waits for items, and then collects more for d.
func (f *feed) next(ctx context.Context, id bloom.ID, seq int, d time.Duration) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-f.wake:
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-t.C:
			case <-f.done:
			case <-ctx.Done():
				return nil
			}
		case <-f.done:
		case <-ctx.Done():
			return nil
		}
		msg := fedMsg{id: id, seq: seq}
		select {
		case <-f.done: // look before taking the items, so that none come after
			msg.done, msg.err = true, f.err
		default:
			msg.next = f.next(ctx, id, seq, feedEvery)
		}
		msg.items = f.take()
		return msg
	}
}

// Load replaces the items with those that fn sends, which show as they come. The
// query works on those there are so far. The line of the query says that it's
// still scanning until fn returns. If fn returns an error, the finder keeps
// what it got, and shows the error.
//
// fn runs on its own goroutine, and can call send from any, as often as it
// likes, until it returns. ctx ends when the items are no longer wanted: on
// another Load, on [Model.SetItems], and on [Model.Stop]:
//
//	cmd := m.finder.Load(func(ctx context.Context, send func(...finder.Item)) error {
//		return walk.Walk(ctx, fsys, ".", walk.Options{Skip: walk.Default}, func(found []walk.Entry) error {
//			for _, e := range found {
//				if !e.IsDir() {
//					send(finder.Item{Text: e.Path})
//				}
//			}
//			return nil
//		})
//	})
//
// For files, [bloomfx.dev/petals/walk] leaves out what .gitignore ignores.
//
// Return the command it returns from the program's Update or Init.
func (m *Model) Load(fn func(ctx context.Context, send func(items ...Item)) error) tea.Cmd {
	m.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	m.stopLoad, m.moved = cancel, false
	clear(m.marks)
	f := &feed{wake: make(chan struct{}, 1), done: make(chan struct{})}
	next := f.next(ctx, m.id, m.loadSeq, feedFirst)
	return tea.Batch(m.replace(nil), m.spin(), func() tea.Msg {
		go func() {
			defer close(f.done)
			f.err = fn(ctx, func(items ...Item) {
				if ctx.Err() == nil {
					f.send(items)
				}
			})
		}()
		return next()
	})
}

// Stop ends the load, if there is one, and keeps the items that it has sent. Call
// it when the finder closes before it's done.
func (m *Model) Stop() {
	m.loadSeq++
	if m.stopLoad != nil {
		m.stopLoad()
		m.stopLoad = nil
	}
	m.err = nil
	m.spinner.Finish(feedback.Running)
}

// Loading reports whether a [Model.Load] is still sending items.
func (m *Model) Loading() bool { return m.stopLoad != nil }

// Err returns why the last [Model.Load] failed, or nil.
func (m *Model) Err() error { return m.err }

// fed adds the items of msg.
func (m *Model) fed(msg fedMsg) tea.Cmd {
	if msg.done {
		m.Stop()
		m.err = msg.err
	}
	m.items = append(m.items, msg.items...)
	return tea.Batch(msg.next, m.matchNew())
}
