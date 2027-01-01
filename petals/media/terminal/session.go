// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"fmt"
	"image"
	"io"
	"runtime/debug"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// chunk is how much is read at once, and chunks how many of those wait to be parsed. With
	// that many, a program that writes faster waits, as in any terminal.
	chunk, chunks = 32 << 10, 4
	// settle is how long after a program wrote something the screen is taken to be complete.
	settle = time.Millisecond
	// hidden is how often a screen that isn't drawn is looked at, for its title and such.
	hidden = 250 * time.Millisecond
	// holding is how often it's checked whether a screen is still being held back, for when
	// the program doesn't write anything more.
	holding = 50 * time.Millisecond
	// redrawing is how long a program gets to draw all it has after its size changed, if the
	// next frame isn't due before.
	redrawing = 15 * time.Millisecond
	// resizing is how long there is between two sizes while the terminal is being resized, for a
	// program that doesn't fill the screen. A shell draws its prompt again for each.
	resizing = 30 * time.Millisecond
	// answering is how long a program that fills the screen gets to draw the last size before it's
	// told the next one. Some wait for a while first, and start over if the size changes again, so
	// they'd never draw while the user drags a border. It's done once it has been quiet for pausing,
	// or has drawn for drawing, as others never pause.
	answering, pausing, drawing = 200 * time.Millisecond, 15 * time.Millisecond, 30 * time.Millisecond
	// draining is how long it takes that nothing comes from a program that has exited for
	// that to be all, and drained how long it's waited for at most. What it left running can
	// still have the terminal open.
	draining, drained = 100 * time.Millisecond, 2 * time.Second
	// typedMost is how many bytes wait for a program that doesn't read them at most. What's
	// typed after that is lost, as in any terminal.
	typedMost = 8 << 20
	// eventsMost is how many events wait to be told at most.
	eventsMost = 64
)

// run is one run of a program, from its start until it's closed.
//
// A goroutine of its own has the emulator, and is the only one that uses it. Others read from
// the program, write to it, and wait for it. The program around it, with its own goroutine,
// only ever takes the lock, which nobody holds for longer than it takes to swap a pointer.
type run struct {
	engine  Engine
	program Program
	config  Config

	wake chan struct{} // has an element if there's something in the fields below for it
	ping chan struct{} // has an element if there's something for the program around it
	done chan struct{} // closed to end it
	end  sync.Once

	mu         sync.Mutex
	todo       []func(*worker)
	cols, rows int
	interval   time.Duration // between two frames
	every      time.Duration // between two sizes, or 0 for as the program keeps up
	seen       bool          // the last frame was drawn
	ready      *frame        // the last frame, or one from before front if fresh isn't set
	fresh      bool
	events     []Event
	exit       *Exit

	front *frame // what the program around it draws
}

func newRun(engine Engine, program Program, config Config, interval time.Duration) *run {
	r := &run{
		engine: engine, program: program, config: config, interval: interval,
		wake: make(chan struct{}, 1), ping: make(chan struct{}, 1), done: make(chan struct{}),
		ready: &frame{}, front: &frame{}, seen: true,
	}
	go r.work()
	return r
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// do has fn run where the emulator is, after all others before it.
func (r *run) do(fn func(*worker)) {
	r.mu.Lock()
	r.todo = append(r.todo, fn)
	r.mu.Unlock()
	signal(r.wake)
}

// resize sets the size. The program starts with the first one.
func (r *run) resize(cols, rows int) {
	cols, rows = min(cols, 1<<12), min(rows, 1<<12)
	if cols < 1 || rows < 1 {
		return
	}
	r.mu.Lock()
	same := cols == r.cols && rows == r.rows
	r.cols, r.rows = cols, rows
	r.mu.Unlock()
	if !same {
		signal(r.wake)
	}
}

// pace sets the time between two frames.
func (r *run) pace(interval time.Duration) {
	r.mu.Lock()
	r.interval = interval
	r.mu.Unlock()
}

// resizeEvery sets the time between two sizes.
func (r *run) resizeEvery(d time.Duration) {
	r.mu.Lock()
	r.every = d
	r.mu.Unlock()
	signal(r.wake) // a size can be waiting
}

// take returns the last frame. It stays as it is until the next call.
func (r *run) take() *frame {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fresh {
		r.front, r.ready, r.fresh = r.ready, r.front, false
	}
	return r.front
}

// drawn has the next frame be made as soon as it's due. Without it, the terminal is out of
// sight, and there's no hurry.
func (r *run) drawn() {
	r.mu.Lock()
	wake := !r.seen
	r.seen = true
	r.mu.Unlock()
	if wake {
		signal(r.wake)
	}
}

// happened returns what the program did since the last call, and how it ended, if it has.
func (r *run) happened() ([]Event, *Exit) {
	r.mu.Lock()
	defer r.mu.Unlock()
	events := r.events
	r.events = nil
	return events, r.exit
}

// close ends the run.
func (r *run) close() { r.end.Do(func() { close(r.done) }) }

// wokeMsg is sent when there's something new from a run.
type wokeMsg struct{ r *run }

// listen waits for something new.
func (r *run) listen() tea.Msg {
	select {
	case <-r.ping:
		return wokeMsg{r}
	case <-r.done:
		return nil
	}
}

// worker is what the goroutine of a run has to itself.
type worker struct {
	*run

	em      Emulator // made before anything is asked of it
	session Session
	hang    func() // ends the session
	typed   *typing
	out     chan []byte // what the program writes, closed at its end, and then nil
	free    chan []byte // what out had, to be read into again
	ended   chan Exit

	size  image.Point // that the emulator has
	sized time.Time   // when it was set
	// When the program first wrote something since then, and when it last did at all.
	answered, wrote time.Time

	back    *frame
	before  *frame    // the last one
	n       uint64    // how many frames there were
	changed bool      // there's something that no frame has yet
	since   time.Time // when the first of that came
	last    time.Time // and the last
	shown   time.Time // when the last frame was made
	told    time.Time // when the last event was told
	prompt  bool      // the next frame needn't wait for more to come
	held    bool
	state   State
	stale   bool // the emulator's state can be another one

	exiting *Exit     // how it ended, while what it wrote before is still being read
	until   time.Time // when that's given up

	selected  selection
	selectedN uint64
	lines     [2]string // the first and the last that are selected
	unselect  uint64

	mouse mouse
}

func (r *run) work() {
	w := &worker{run: r, back: &frame{}, typed: newTyping(), ended: make(chan Exit, 1), stale: true}
	err := guarded(w.live)
	w.stop()
	if c, ok := w.em.(io.Closer); ok {
		_ = guarded(c.Close)
	}
	if err == nil {
		return
	}
	w.em = gone{}
	w.tell(Exit{Code: -1, Err: err})
	for { // it has failed, but is still shown
		select {
		case <-r.wake:
			w.act()
		case <-r.done:
			return
		}
	}
}

// gone is in place of an emulator that failed. What it showed last stays.
type gone struct{}

func (gone) Write(p []byte) (int, error)                { return len(p), nil }
func (gone) Resize(int, int)                            {}
func (gone) Key(tea.KeyMsg)                             {}
func (gone) Colors(Colors)                              {}
func (gone) Scroll(int)                                 {}
func (gone) Text(image.Point, image.Point, bool) string { return "" }
func (gone) State() State                               { return State{} }
func (gone) Draw(uv.Screen, uv.Rectangle)               {}

// guarded returns the error of fn, or what it panics with. An emulator reads what comes from
// anywhere. If it fails at that, it's only this terminal that's gone.
func guarded(fn func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("the emulator failed: %v\n%s", v, debug.Stack())
		}
	}()
	return fn()
}

// stop ends the program, if it runs.
func (w *worker) stop() {
	if w.session != nil {
		w.hang()
		w.session = nil
	}
	w.typed.close()
}

// tell tells how the program ended.
func (w *worker) tell(e Exit) {
	w.mu.Lock()
	w.exit = &e
	w.mu.Unlock()
	signal(w.ping)
}

// live starts the program and goes on until the run is closed, or something failed.
func (w *worker) live() error {
	if !w.measure() {
		return nil
	}
	if err := w.start(); err != nil {
		return err
	}
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		if next := w.turn(time.Now()); next > 0 {
			timer.Reset(next)
		} else {
			timer.Stop()
		}
		select {
		case <-w.done:
			return nil
		case p, ok := <-w.out:
			if !ok {
				w.out = nil
				continue
			}
			_, _ = w.em.Write(p)
			w.free <- p
			now := time.Now()
			if w.wrote = now; w.answered.Before(w.sized) {
				w.answered = now
			}
			w.touch(now)
		case e := <-w.ended:
			w.exiting, w.last = &e, time.Now()
			w.until = w.last.Add(drained)
		case <-w.wake:
		case <-timer.C:
		}
	}
}

// measure waits for the size. It returns false if the run is closed before.
func (w *worker) measure() bool {
	for {
		w.mu.Lock()
		w.size = image.Pt(w.cols, w.rows)
		w.mu.Unlock()
		if w.size.X > 0 {
			return true
		}
		select {
		case <-w.wake:
		case <-w.done:
			return false
		}
	}
}

// start makes the emulator and starts the program.
func (w *worker) start() error {
	c := w.config
	c.Cols, c.Rows = w.size.X, w.size.Y
	c.Reply, c.Event = w.typed.add, w.happen
	em, err := w.engine(c)
	if err != nil {
		return err
	}
	w.em = em
	w.act() // such as for the colors, which the program can ask for
	session, err := w.program.Start(w.size.X, w.size.Y)
	if err != nil {
		return err
	}
	w.session, w.sized, w.hang = session, time.Now(), sync.OnceFunc(func() { _ = session.Close() })
	go func() { // even if the emulator hangs
		<-w.done
		w.hang()
	}()
	go w.typed.writeTo(session)
	go func() { w.ended <- session.Wait() }()
	w.out, w.free = make(chan []byte, chunks), make(chan []byte, chunks)
	for range chunks {
		w.free <- make([]byte, chunk)
	}
	go read(session, w.out, w.free, w.done)
	return nil
}

// read reads what a program writes until it ends.
func read(from io.Reader, out chan<- []byte, free <-chan []byte, done <-chan struct{}) {
	defer close(out)
	for {
		var buf []byte
		select {
		case buf = <-free:
		case <-done:
			return
		}
		n, err := from.Read(buf[:chunk])
		out <- buf[:n] // there's room for all of them
		if err != nil {
			return
		}
	}
}

// happen notes what the program did.
func (w *worker) happen(e Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if n := len(w.events); n >= eventsMost || n > 0 && w.events[n-1] == (Bell{}) && e == (Bell{}) {
		return
	}
	w.events = append(w.events, e)
}

// touch notes that there's something new.
func (w *worker) touch(now time.Time) {
	w.last, w.stale = now, true
	if !w.changed {
		w.changed, w.since = true, now
	}
}

// act runs what there is to do.
func (w *worker) act() {
	w.mu.Lock()
	todo := w.todo
	w.todo = nil
	w.mu.Unlock()
	for _, fn := range todo {
		fn(w)
	}
}

// turn does all that's due by now. It returns how long it is until something else is, or 0 if
// nothing is.
func (w *worker) turn(now time.Time) (next time.Duration) {
	later := func(at time.Time) {
		if d := max(at.Sub(now), time.Microsecond); next == 0 || d < next {
			next = d
		}
	}
	w.act()

	w.mu.Lock()
	size, interval, every, seen, events := image.Pt(w.cols, w.rows), w.interval, w.every, w.seen, len(w.events) > 0
	w.mu.Unlock()
	if size != w.size {
		if at := w.resizable(interval, every); now.Before(at) {
			later(at)
		} else {
			w.size, w.sized = size, now
			w.em.Resize(size.X, size.Y)
			if w.session != nil {
				_ = w.session.Resize(size.X, size.Y)
			}
			w.touch(now.Add(redrawing))
		}
	}
	if events {
		if at := w.told.Add(interval); now.Before(at) {
			later(at)
		} else {
			w.told = now
			signal(w.ping)
		}
	}

	if w.exiting != nil {
		at := minTime(w.last.Add(draining), w.until)
		if w.out == nil || !now.Before(at) {
			if h, ok := w.em.(Holder); ok {
				h.Release()
			}
			w.held = false
			w.show(now)
			w.stop()
			w.tell(*w.exiting)
			w.exiting, w.out = nil, nil
			return next
		}
		later(at)
	}

	if !w.changed {
		return next
	}
	if h, ok := w.em.(Holder); ok {
		held := h.Held()
		w.prompt = w.prompt || w.held && !held // it has just drawn a whole frame
		if w.held = held; held {
			later(now.Add(holding))
			return next
		}
	}
	at := w.since
	if !w.prompt {
		at = minTime(w.last.Add(settle), w.since.Add(interval))
	}
	at = maxTime(at, w.shown.Add(interval))
	if !seen {
		at = maxTime(at, w.shown.Add(hidden))
	}
	if now.Before(at) {
		later(at)
		return next
	}
	w.show(now)
	return next
}

// resizable returns when the program can be told another size.
func (w *worker) resizable(interval, every time.Duration) time.Time {
	switch {
	case every > 0:
		return w.sized.Add(every)
	case !w.now().Alt:
		return w.sized.Add(resizing)
	}
	at := w.sized.Add(answering)
	if !w.answered.Before(w.sized) {
		at = minTime(at, minTime(w.wrote.Add(pausing), w.answered.Add(drawing)))
	}
	return maxTime(at, w.sized.Add(interval))
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// show makes a frame of what the emulator has.
func (w *worker) show(now time.Time) {
	w.changed, w.prompt, w.shown = false, false, now
	if w.watched() {
		w.verify()
	}
	f := w.back
	f.resize(w.size.X, w.size.Y)
	w.em.Draw(f, f.Bounds())
	w.n++
	f.state, f.n, f.unselect = *w.now(), w.n, w.unselect
	f.compare(w.before) // which is only read by then, by whoever has it
	w.before = f
	w.mu.Lock()
	w.back, w.ready = w.ready, f
	w.fresh, w.seen = true, false
	w.mu.Unlock()
	signal(w.ping)
}

// now returns the emulator's state.
func (w *worker) now() *State {
	if w.stale {
		w.state, w.stale = w.em.State(), false
	}
	return &w.state
}

// typing is what's sent to a program but that it didn't read yet.
type typing struct {
	mu     sync.Mutex
	more   sync.Cond
	buf    []byte
	closed bool
}

func newTyping() *typing {
	t := &typing{}
	t.more.L = &t.mu
	return t
}

// add sends p, without waiting for it to be read.
func (t *typing) add(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(p) > 0 && !t.closed && len(t.buf)+len(p) <= typedMost {
		t.buf = append(t.buf, p...)
		t.more.Signal()
	}
}

func (t *typing) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.more.Signal()
}

// writeTo writes what's sent until that fails, or it's closed.
func (t *typing) writeTo(to io.Writer) {
	var buf []byte
	for {
		t.mu.Lock()
		for len(t.buf) == 0 && !t.closed {
			t.more.Wait()
		}
		if t.closed {
			t.mu.Unlock()
			return
		}
		buf, t.buf = t.buf, buf[:0]
		t.mu.Unlock()
		if _, err := to.Write(buf); err != nil {
			t.close()
			return
		}
	}
}
