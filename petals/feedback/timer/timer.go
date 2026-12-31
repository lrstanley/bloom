// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/gauge"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/media/fig"
	tea "charm.land/bubbletea/v2"
)

// DoneMsg is sent when a timer without an [Timer.OnDone] has no time left.
type DoneMsg struct {
	// ID is the ID of the [Timer].
	ID bloom.ID
}

// State is whether the time of a [Timer] moves.
type State uint8

// States.
const (
	// Ready hasn't started: ○.
	Ready State = iota
	// Running is under way: ●.
	Running
	// Paused is stopped, and goes on from there once it's resumed: ■.
	Paused
	// Done has no time left. A countdown is then done, ✓, and an expiry has
	// expired, ✗. A stopwatch never is.
	Done
)

var stateNames = [...]string{"ready", "running", "paused", "done"}

// String returns the state's name, such as "paused".
func (s State) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return "state(" + strconv.Itoa(int(s)) + ")"
}

// Look is how a [Timer] is laid out. Set it with [Timer.Look].
type Look uint8

// Looks.
const (
	// Inline is one row: the time, and the bar of a countdown. It's the default.
	Inline Look = iota
	// Digits shows the time in large digits, with the bar of a countdown or the
	// laps of a stopwatch under them. The digits are as large as fits.
	Digits
	// Ring shows the time inside a circle, which empties as a countdown does. For
	// a stopwatch, it fills once a minute. It's as large as fits.
	Ring
)

var lookNames = [...]string{"inline", "digits", "ring"}

// String returns the look's name, such as "digits".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Lap is a lap of a stopwatch (see [Timer.Lap]).
type Lap struct {
	// Time is how long the lap took, and Total is the time on the stopwatch when
	// it ended.
	Time, Total time.Duration
	// Delta is how much longer it took than the lap before it. It's less than zero
	// for a lap that was faster, and zero for the first.
	Delta time.Duration
	// Best is set for the fastest lap, once there are two.
	Best bool
}

// Timer shows time that passes: a stopwatch, a countdown, or how long until
// something expires. Make one with [NewStopwatch], [New] or [NewExpiry].
//
// Start it, return the command, and pass it every message. The program is then
// drawn again when the timer looks different, which is once a second for most. A
// bar or a ring that moves is drawn again more often, at most 20 times a second.
//
// The time comes from the system's clock, so it includes any time that the
// computer sleeps.
type Timer struct {
	id    bloom.ID
	title string
	boxed bool

	look     Look
	format   Format
	width    int
	maxLaps  int
	controls bool

	styles styled.Styles[Styles]
	tone   style.Tone
	bar    feedback.Bar
	keys   key.Keys[KeyMap]

	focus    *bloom.Focus
	focused  bool
	onDone   func() tea.Cmd
	onChange func() tea.Cmd

	up    bool          // it's a stopwatch
	from  time.Duration // what a countdown starts at
	total time.Duration // that, or what an expiry had left at first, and what was added since
	begun bool
	spent time.Duration // the time before since
	since time.Time     // when it last started or resumed, or zero while it stands still

	until time.Time     // when an expiry ends, or zero for the other kinds
	life  time.Duration // from Lifetime, or 0 for total

	laps []Lap
	best int // the index of the fastest

	warn, danger time.Duration // from Thresholds
	limited      bool          // whether they were set

	run     int  // counts the ticks asked for, so that only the last one counts
	steps   int  // how many places the end of the bar or ring had when it was last laid out
	blurred bool // whether the terminal has lost the focus

	// What the time is drawn with. They're kept because they're costly to make for
	// each frame, and are given all that they show each time.
	progress *feedback.Progress
	display  *fig.Display
	arc      *gauge.Arc
}

// tickMsg says that timer t looks different, or is done.
type tickMsg struct {
	t   *Timer
	run int
}

func newTimer(f Format, tone style.Tone) *Timer {
	t := &Timer{
		id:     bloom.NewID("timer"),
		format: f,
		tone:   tone,
		bar:    feedback.BlockBar,
		keys:   key.NewKeys(DefaultKeyMap()),

		progress: feedback.NewProgress().Readouts(0),
		display:  fig.NewDisplay(""),
		arc:      gauge.NewArc("").Sweep(360),
	}
	t.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, t.bar, t.tone) })
	return t
}

// NewStopwatch returns a timer that counts up from zero, in [Tenths], and that
// can take laps.
func NewStopwatch() *Timer {
	t := newTimer(Tenths, style.Neutral)
	t.up = true
	return t
}

// New returns a timer that counts down from d, as a [Clock]. Its bar empties as
// the time runs out.
func New(d time.Duration) *Timer { return newTimer(Clock, style.Success).Set(d) }

// NewExpiry returns a timer that counts down to at, in [Units], such as when a
// token expires. It can't be paused, takes no keys, and shows the right time
// even before it's started.
//
// Its bar is full for the time that's left now. If at was set earlier, say for
// how long with [Timer.Lifetime].
func NewExpiry(at time.Time) *Timer {
	t := newTimer(Units, style.Success)
	t.expire(at)
	return t
}

// expire makes the timer count down to at.
func (t *Timer) expire(at time.Time) {
	t.up, t.begun, t.spent, t.since, t.laps, t.best = false, false, 0, time.Time{}, nil, 0
	t.until = at.Round(0)
	t.total = max(t.until.Sub(clock()), 0)
}

// clock returns the time now. It leaves out the monotonic reading, which stops
// while the computer sleeps.
func clock() time.Time { return time.Now().Round(0) }

// ID returns the ID of the timer's node in the frame, which takes focus.
func (t *Timer) ID() bloom.ID { return t.id }

// SetID replaces the ID that the timer was made with, for example to focus it by
// an ID that the program knows.
func (t *Timer) SetID(id bloom.ID) *Timer { t.id = id; return t }

// Title sets what the time is of, such as "Session". [Digits] and [Ring] have it
// above them, beside the timer's state. [Inline] has it before the time. With
// [Timer.Boxed], it's on the border. Empty, the default, leaves it out.
func (t *Timer) Title(s string) *Timer { t.title = s; return t }

// Boxed sets whether the timer is in a box, with its title and its state on the
// border.
func (t *Timer) Boxed(enabled bool) *Timer { t.boxed = enabled; return t }

// Look sets how the timer is laid out. The default is [Inline].
func (t *Timer) Look(l Look) *Timer { t.look = l; return t }

// Format sets how the time is written: [Clock], [Tenths], [Units], or one of the
// program's own.
func (t *Timer) Format(f Format) *Timer { t.format = f; return t }

// Width sets how many cells wide the bar or the ring is. With zero, the default,
// an [Inline] bar fills the room it's given, one under [Digits] is as wide as
// they are, and a [Ring] is as large as fits.
func (t *Timer) Width(cells int) *Timer { t.width = max(cells, 0); return t }

// Bar sets what the bar of a countdown is drawn with, such as
// [feedback.LineBar]. The default is [feedback.BlockBar]. The zero Bar leaves it
// out.
func (t *Timer) Bar(b feedback.Bar) *Timer { t.bar = b; return t.restyle() }

// Tone sets the tone of the time, until a countdown gets close to zero (see
// [Timer.Thresholds]). The default is [style.Success] for a countdown, and
// [style.Neutral] for a stopwatch, which is the color of text.
func (t *Timer) Tone(tone style.Tone) *Timer { t.tone = tone; return t.restyle() }

func (t *Timer) restyle() *Timer { t.styles.Reset(); return t }

// Styles sets how the timer looks, whatever the theme. It replaces the styles of
// [Timer.Bar] and [Timer.Tone].
func (t *Timer) Styles(st Styles) *Timer { t.styles.Set(st); return t }

// StylesFunc sets fn to return the styles, in place of those of [Timer.Bar] and
// [Timer.Tone]. fn runs each time the timer is drawn, with the scope of the theme
// and layer it's drawn on (see [bloom.Context.Theme]).
func (t *Timer) StylesFunc(fn func(sc style.Scope) Styles) *Timer { t.styles.Func(fn); return t }

// Thresholds sets how much time is left when a countdown turns to the warning
// tone, and then to the danger tone. Zero leaves one out.
//
// Without it, that's the last minute and the last ten seconds, or the last
// quarter and tenth of a countdown for which that's less.
func (t *Timer) Thresholds(warn, danger time.Duration) *Timer {
	t.warn, t.danger, t.limited = warn, danger, true
	return t
}

func (t *Timer) thresholds() (warn, danger time.Duration) {
	if t.limited {
		return t.warn, t.danger
	}
	full := t.full()
	return min(time.Minute, full/4), min(10*time.Second, full/10)
}

// MaxLaps limits how many rows of laps show. Zero, the default, shows as many as
// there's height for. The last row counts those that are left out.
func (t *Timer) MaxLaps(n int) *Timer { t.maxLaps = max(n, 0); return t }

// Controls sets whether the timer shows what can be done with it, such as
// "pause", to click on. While it has focus, they have their keys too. A box has
// them on its border. The default is false.
func (t *Timer) Controls(enabled bool) *Timer { t.controls = enabled; return t }

// OnDone sets fn to run once no time is left. Without it, the timer sends a
// [DoneMsg].
func (t *Timer) OnDone(fn func() tea.Cmd) *Timer { t.onDone = fn; return t }

// OnChange sets fn to run after the user starts, pauses, resumes or resets the
// timer, or takes a lap, with a key or a click. [Timer.State] says which it is
// now.
func (t *Timer) OnChange(fn func() tea.Cmd) *Timer { t.onChange = fn; return t }

// KeyMap sets the keys the timer handles while it has focus.
func (t *Timer) KeyMap(km KeyMap) *Timer { t.keys.Set(km); return t }

// Rebind makes the timer take its keys from lk, such as the user's keymap, by the
// IDs of its [KeyMap].
func (t *Timer) Rebind(lk key.Lookup) *Timer { t.keys.Use(lk); return t }

// FocusFrom makes the timer take its focus from f, the model's focus. With
// [bloom.WithFocus], the tab key and a click then focus it. An expiry takes no
// focus.
//
// Without FocusFrom, the timer keeps its own focus, which only [Timer.Focus] and
// [Timer.Blur] change.
func (t *Timer) FocusFrom(f *bloom.Focus) *Timer { t.focus = f; return t }

// Focus focuses the timer.
func (t *Timer) Focus() tea.Cmd {
	if t.focus != nil {
		t.focus.Set(t.id)
	}
	t.focused = true
	return nil
}

// Blur takes the focus from the timer.
func (t *Timer) Blur() {
	if t.focus != nil && t.focus.Is(t.id) {
		t.focus.Clear()
	}
	t.focused = false
}

// Focused reports whether the timer has focus.
func (t *Timer) Focused() bool {
	if t.focus != nil {
		return t.focus.Is(t.id)
	}
	return t.focused
}

func (t *Timer) shownFocused(ctx bloom.Context) bool {
	return !t.expires() && drawfocus.Shown(ctx, t.Focused(), t.focus)
}

// expires reports whether the timer counts down to a time, rather than for one.
func (t *Timer) expires() bool { return !t.until.IsZero() }

// full returns the time that a full bar is for.
func (t *Timer) full() time.Duration {
	if t.expires() && t.life > 0 {
		return t.life
	}
	return t.total
}

// Lifetime sets how long an expiry has in all, which is what its full bar is for.
// Use it for something that was already under way, such as a token that was issued
// a while ago. Zero goes back to the time that was left when it was made.
func (t *Timer) Lifetime(d time.Duration) *Timer { t.life = max(d, 0); return t }

// Set makes a countdown start at d, and stops it there until it's started.
func (t *Timer) Set(d time.Duration) *Timer {
	t.until, t.up = time.Time{}, false
	t.from = max(d, 0)
	return t.Reset()
}

// Until makes the timer an expiry that counts down to at, such as once a token
// has been renewed. Return the command, as for [Timer.Start].
func (t *Timer) Until(at time.Time) tea.Cmd {
	t.expire(at)
	return t.tick()
}

// Add adds d to the time that's left, or takes from it if d is less than zero. A
// countdown that was done goes on. It does nothing to a stopwatch. Return the
// command, as for [Timer.Start].
func (t *Timer) Add(d time.Duration) tea.Cmd {
	switch {
	case t.up, d <= 0 && t.State() == Done:
		return nil
	case t.expires():
		t.until = t.until.Add(d)
		t.total = max(t.total+d, 0)
		if t.life > 0 {
			t.life = max(t.life+d, 0)
		}
		return t.tick()
	}
	if t.State() == Done {
		t.spent, t.since = t.total, clock()
	}
	t.total = max(t.total+d, 0)
	if t.State() == Done {
		t.spent, t.since = t.total, clock() // so that one that was paused is finished too
	}
	return t.tick()
}

// Start starts the timer from the beginning, without any laps. Return the
// command, which keeps the time moving. An expiry has no beginning, so it only
// starts to move.
func (t *Timer) Start() tea.Cmd {
	if !t.expires() {
		if t.begun {
			t.Reset() // but keep what was added before the start
		}
		t.begun, t.since = true, clock()
	}
	return t.tick()
}

// Pause stops the timer until it's resumed. It does nothing to an expiry.
func (t *Timer) Pause() *Timer {
	if t.State() == Running && !t.expires() {
		t.spent, t.since = t.Elapsed(), time.Time{}
		t.run++ // the tick on its way is for nothing
	}
	return t
}

// Resume goes on from where the timer was paused. It starts one that hasn't been.
// Return the command, as for [Timer.Start].
func (t *Timer) Resume() tea.Cmd {
	switch t.State() {
	case Ready:
		return t.Start()
	case Paused:
		t.since = clock()
		return t.tick()
	case Running, Done:
	}
	return nil
}

// Toggle pauses the timer if it's running, and otherwise resumes it. If it's done,
// it starts again. This is what its key does. Return the command, as for
// [Timer.Start].
func (t *Timer) Toggle() tea.Cmd {
	switch t.State() {
	case Running:
		t.Pause()
		return nil
	case Done:
		return t.Start()
	case Ready, Paused:
	}
	return t.Resume()
}

// Reset stops the timer at the beginning, and clears its laps. It does nothing to
// an expiry.
func (t *Timer) Reset() *Timer {
	if !t.expires() {
		t.total, t.begun, t.spent, t.since, t.laps, t.best = t.from, false, 0, time.Time{}, nil, 0
		t.run++
	}
	return t
}

// Lap ends a lap of a stopwatch that's running, and starts the next one. [Digits]
// and [Ring] list the laps.
func (t *Timer) Lap() *Timer {
	if !t.up || t.State() != Running {
		return t
	}
	// Laps are rounded as they show, so that they add up.
	lap := Lap{Total: t.format.floor(t.Elapsed())}
	n := len(t.laps)
	lap.Time = lap.Total - t.lapped()
	if n > 0 {
		lap.Delta = lap.Time - t.laps[n-1].Time
	}
	t.laps = append(t.laps, lap)
	if n > 0 {
		t.laps[t.best].Best = false
		if lap.Time < t.laps[t.best].Time {
			t.best = n
		}
		t.laps[t.best].Best = true
	}
	return t
}

// lapped returns the time on the stopwatch when the last lap ended.
func (t *Timer) lapped() time.Duration {
	if len(t.laps) == 0 {
		return 0
	}
	return t.laps[len(t.laps)-1].Total
}

// Laps returns the laps that have ended, from the first.
func (t *Timer) Laps() []Lap { return slices.Clone(t.laps) }

// reading is what a timer shows at one time.
type reading struct {
	state         State
	elapsed, left time.Duration
}

// read returns what the timer shows now.
func (t *Timer) read() reading {
	now := clock()
	if t.expires() {
		r := reading{state: Running, left: max(t.until.Sub(now), 0)}
		r.elapsed = max(t.full()-r.left, 0)
		if r.left == 0 {
			r.state = Done
		}
		return r
	}
	r := reading{state: Running, elapsed: t.spent}
	if !t.since.IsZero() {
		r.elapsed += max(now.Sub(t.since), 0)
	}
	if !t.up {
		r.elapsed = min(r.elapsed, t.total)
		r.left = t.total - r.elapsed
	}
	switch {
	case !t.begun:
		r.state = Ready
	case !t.up && r.left == 0:
		r.state = Done
	case t.since.IsZero():
		r.state = Paused
	}
	return r
}

// State returns whether the time moves.
func (t *Timer) State() State { return t.read().state }

// Elapsed returns the time that has passed, without any that the timer was paused
// for. For a countdown, it's never more than what that counted down from.
func (t *Timer) Elapsed() time.Duration { return t.read().elapsed }

// Left returns the time that's left, or 0 for a stopwatch.
func (t *Timer) Left() time.Duration { return t.read().left }

// Text returns the time as it shows, such as "04:12.3". A countdown is rounded up,
// so it's at zero only once no time is left.
func (t *Timer) Text() string { return t.text(t.read()) }

func (t *Timer) text(r reading) string {
	if t.up {
		return t.format.text(t.format.floor(r.elapsed))
	}
	return t.format.text(t.format.ceil(r.left))
}

// Update handles the timer's ticks, and reports whether it used msg. Pass it every
// message. It ignores key presses, which reach the timer through
// [bloom.Root.Update] or [Timer.HandleKey].
func (t *Timer) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case tea.FocusMsg:
		t.blurred = false
	case tea.BlurMsg:
		t.blurred = true
	case tickMsg:
		if m.t != t || m.run != t.run {
			return nil, false
		}
		if t.State() == Done {
			return t.finish(), true
		}
		return t.tick(), true
	}
	return nil, false
}

// finish stops a timer that has no time left, and tells the program.
func (t *Timer) finish() tea.Cmd {
	t.run++
	if !t.expires() {
		t.spent, t.since = t.total, time.Time{}
	}
	if t.onDone != nil {
		return t.onDone()
	}
	msg := DoneMsg{ID: t.id}
	return func() tea.Msg { return msg }
}

// Timers are drawn again at multiples of beat, or of slowBeat while the terminal
// has no focus. So those that change at about the same time are written to the
// terminal once, rather than once for each.
const (
	beat     = time.Second / 20
	slowBeat = time.Second / 5
)

// tick returns a command for when the timer next looks different or is done, or
// nil if its time stands still.
func (t *Timer) tick() tea.Cmd {
	t.run++
	if !t.expires() && t.since.IsZero() {
		return nil
	}
	msg := tickMsg{t: t, run: t.run}
	return tea.Tick(t.next(), func(time.Time) tea.Msg { return msg })
}

// step returns how long the end of the bar or ring takes to move by one step, if
// it's full after d. It returns 0 if it only moves when the text changes.
func (t *Timer) step(d time.Duration) time.Duration {
	if t.steps <= 0 {
		return 0
	}
	return d / time.Duration(t.steps)
}

// next returns how long until the timer looks different or is done.
func (t *Timer) next() time.Duration {
	now, grid := clock(), beat
	if t.blurred {
		grid = slowBeat
	}
	aligned := func(d time.Duration) time.Duration {
		at := now.Add(d).Truncate(grid)
		if at.Before(now.Add(d)) {
			at = at.Add(grid)
		}
		return at.Sub(now)
	}
	if t.up {
		el := t.Elapsed()
		d := t.format.untilUp(el)
		if step := t.step(time.Minute); step > 0 {
			d = min(d, step-el%step)
		}
		return aligned(d)
	}
	left := t.Left()
	if left <= 0 {
		return 0
	}
	d := t.format.untilDown(left)
	if step := t.step(t.full()); step > 0 {
		// Past where the step ends, for it to be drawn in the next one.
		d = min(d, left%step+time.Millisecond)
	}
	warn, danger := t.thresholds()
	for _, at := range []time.Duration{warn, danger} {
		if left > at {
			d = min(d, left-at)
		}
	}
	return min(aligned(d), left)
}
