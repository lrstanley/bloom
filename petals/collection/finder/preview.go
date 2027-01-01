// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
)

const (
	// previewAfter is how long the cursor rests on an item before its preview is made,
	// so that going past items doesn't make one for each.
	previewAfter = 80 * time.Millisecond
	// slowAfter is how long the preview of the item before stays, until the finder
	// says that it's still reading.
	slowAfter = 250 * time.Millisecond
)

// Preview is what the finder shows beside the results about the item under the cursor.
type Preview struct {
	// Title goes above the preview. If it's empty, that's the item's text. Detail goes
	// after it, such as the size of a file.
	Title, Detail string
	// Text is the preview, which the user can scroll. It can have styles, for example
	// those of a syntax highlighter. Other escape sequences show as symbols. To show
	// a file without the styles that are in it, replace "\x1b" with "␛" first.
	Text string
	// Numbers has the lines of Text numbered.
	Numbers bool
	// Child, if set, shows in place of Text. It's up to the program to scroll it, and
	// to give it messages if it needs any.
	Child bloom.Child
}

// preview is the state of the preview pane.
type preview struct {
	at     string // the item that it's for (see Item.tag), or ""
	of     string // the one that got is for, or "" if there is nothing to show
	seq    int    // tells its messages from those of the ones before
	stop   context.CancelFunc
	slow   bool // say that it's still being made
	ready  bool // got and the rest are for the item at, rather than the one before
	got    Preview
	buf    *bloom.Buffer
	failed string
	pos    bloom.ViewportPos
}

type (
	// previewTickMsg comes once the cursor has rested, and previewSlowMsg once making a
	// preview has taken a while.
	previewTickMsg struct {
		id  bloom.ID
		seq int
	}
	previewSlowMsg struct {
		id  bloom.ID
		seq int
	}
	previewMsg struct {
		id     bloom.ID
		seq    int
		got    Preview
		buf    *bloom.Buffer
		failed string
	}
)

// Preview sets fn to make a preview of the item under the cursor, which shows beside the
// results. Nil, the default, is no preview. Without room for both, only the results show.
//
// fn runs on its own goroutine once the cursor has rested on an item for a moment, so it
// can read a file. ctx ends when the cursor moves on. If fn returns an error, that shows
// instead:
//
//	m.finder.Preview(func(_ context.Context, it finder.Item) (finder.Preview, error) {
//		b, err := fs.ReadFile(fsys, it.Text)
//		return finder.Preview{Text: string(b), Numbers: true}, err
//	})
func (m *Model) Preview(fn func(ctx context.Context, it Item) (Preview, error)) *Model {
	m.previewer = fn
	m.dropPreview() // the next Update makes one
	return m
}

// ShowPreview shows the preview or hides it, as the key does.
func (m *Model) ShowPreview(on bool) *Model {
	side := nav.SplitSecond
	if on {
		side = nav.SplitNone
	}
	m.split.SetCollapsed(side)
	return m
}

// PreviewShown reports whether the preview shows, if there's room for it.
func (m *Model) PreviewShown() bool {
	return m.previewer != nil && m.split.Collapsed() != nav.SplitSecond
}

// RefreshPreview makes the preview again, for example because the theme that its text was
// highlighted with has changed. What it shows stays until then.
func (m *Model) RefreshPreview() tea.Cmd {
	m.stopPreview()
	m.pv.at = ""
	return m.syncPreview()
}

// PreviewSplit returns the split between the results and the preview, for example to set
// how wide they are with [nav.Split.SetRatio], or to put the preview below the results
// with [nav.Split.Stacked].
func (m *Model) PreviewSplit() *nav.Split { return m.split }

// dropPreview forgets the preview.
func (m *Model) dropPreview() {
	m.stopPreview()
	m.pv = preview{seq: m.pv.seq}
}

// stopPreview stops making a preview, if one is being made.
func (m *Model) stopPreview() {
	m.pv.seq++
	if m.pv.stop != nil {
		m.pv.stop()
		m.pv.stop = nil
	}
	if !m.pv.ready {
		m.pv.at = ""
	}
}

// syncPreview has a preview made of the item under the cursor, unless there is one.
func (m *Model) syncPreview() tea.Cmd {
	it, ok := m.Cursor()
	switch {
	case !ok:
		m.dropPreview()
		return nil
	case !m.PreviewShown():
		m.stopPreview()
		return nil
	case m.pv.at == it.tag():
		return nil
	case m.pv.at != "" && m.pv.of == it.tag(): // back on the one that shows
		m.stopPreview()
		m.pv.at, m.pv.ready = it.tag(), true
		return nil
	}
	m.stopPreview()
	p := &m.pv
	again := p.ready && p.at == ""
	p.at, p.ready, p.slow = it.tag(), false, false
	if p.of == "" || again {
		return m.makePreview(it)
	}
	msg := previewTickMsg{m.id, p.seq}
	return tea.Tick(previewAfter, func(time.Time) tea.Msg { return msg })
}

// makePreview returns the commands that make a preview of it.
func (m *Model) makePreview(it Item) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.pv.stop = cancel
	id, seq, fn := m.id, m.pv.seq, m.previewer
	return tea.Batch(func() tea.Msg {
		defer cancel()
		got, err := fn(ctx, it)
		msg := previewMsg{id: id, seq: seq, got: got}
		if msg.got.Title == "" {
			msg.got.Title = it.Text
		}
		msg.got.Title, msg.got.Detail = safe.Line(msg.got.Title), safe.Line(msg.got.Detail)
		switch {
		case err != nil:
			msg.failed = safe.Reason(err)
		case got.Child == nil:
			msg.buf = bloom.NewBuffer(safe.Styled(got.Text))
		}
		return msg
	}, tea.Tick(slowAfter, func(time.Time) tea.Msg { return previewSlowMsg{id, seq} }))
}

// updatePreview handles the messages of the preview, and reports whether msg was one.
func (m *Model) updatePreview(msg tea.Msg) (tea.Cmd, bool) {
	p := &m.pv
	switch msg := msg.(type) {
	case previewTickMsg:
		if msg.id != m.id {
			return nil, false
		}
		if it, ok := m.Cursor(); ok && msg.seq == p.seq {
			return m.makePreview(it), true
		}
		return nil, true
	case previewSlowMsg:
		if msg.id != m.id {
			return nil, false
		}
		if msg.seq == p.seq && !p.ready {
			p.slow = true
		}
		return nil, true
	case previewMsg:
		if msg.id != m.id {
			return nil, false
		}
		if msg.seq == p.seq {
			pos := p.pos
			if p.of != p.at {
				pos = bloom.ViewportPos{}
			}
			*p = preview{
				at: p.at, of: p.at, seq: p.seq, ready: true,
				got: msg.got, buf: msg.buf, failed: msg.failed, pos: pos,
			}
		}
		return nil, true
	}
	return nil, false
}

// previewScrolls reports whether the keys can scroll the preview.
func (m *Model) previewScrolls() bool { return m.PreviewShown() && m.pv.buf != nil }

// scrollPreview moves the preview half its height down, or up if dir is negative.
func (m *Model) scrollPreview(dir int) tea.Cmd {
	if m.frame == nil {
		return nil
	}
	if v, ok := m.frame().Viewport(m.textID()); ok {
		if m.pv.pos = v.HalfPageDown(); dir < 0 {
			m.pv.pos = v.HalfPageUp()
		}
	}
	return nil
}

func (m *Model) textID() bloom.ID { return m.id.Sub("preview") }
