// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"math"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/limit"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Readout is a set of the values a [Progress] bar shows after the bar.
// Combine [Percent], [Count], [Rate], [Elapsed] and [ETA] with |. They're
// always shown in that order.
type Readout uint8

// Readouts.
const (
	// Percent is how much is done, such as " 62%". It reads 100% only once
	// everything is done.
	Percent Readout = 1 << iota
	// Count is how much is done of the total, such as "7/10", or
	// "4.2 MB/12 MB" in [Bytes]. While the total isn't known, it's only how
	// much is done.
	Count
	// Rate is how much is done a second, such as "18 MB/s".
	Rate
	// Elapsed is the time spent since the bar started, such as "12s".
	Elapsed
	// ETA is the time left at the current rate, such as "eta 7s". It's
	// "eta –" until there's a rate.
	ETA
)

var readoutNames = [...]string{"percent", "count", "rate", "elapsed", "eta"}

// String returns the readouts' names joined by "|", such as "percent|eta",
// or "none".
func (r Readout) String() string {
	if r == 0 {
		return "none"
	}
	var names []string
	for i, n := range readoutNames {
		if bit := Readout(1) << i; r&bit != 0 {
			names = append(names, n)
			r &^= bit
		}
	}
	if r != 0 { // bits that aren't a readout
		names = append(names, "readout("+strconv.Itoa(int(r))+")")
	}
	return strings.Join(names, "|")
}

// rateWindow is how far back the rate looks. A rate from that long ago has
// faded to about a third of its weight. Once there has been no update for
// longer than that, the rate itself fades.
const rateWindow = 3 * time.Second

// Progress is a bar that shows how much of something is done. Readouts after
// the bar show, for example, the percent, the rate and the time left. Make
// one with [NewProgress].
//
//	████████▋░░░░░  62% 18 MB/s eta 7s
//
// It has no label of its own. Put a label beside it in a row, for example in
// a column of its own to line up several bars. The bar fills the room it's
// given, so give it a Fill slot:
//
//	bloom.Row(bloom.Fixed(12, bloom.Text("Downloading").Truncate()), bloom.Fill(p)).Gap(1)
//
// While its total isn't known, a band of light sweeps across the bar to show
// that it's working.
//
// It takes no keys or focus. Pass it every message, because its own messages
// move the fill to each new value, the sweep and the glint. Start it if it
// shows anything that moves with time: the sweep, the glint, or the time
// spent and left.
type Progress struct {
	beats

	styles   styled.Styles[ProgressStyles]
	look     progressLook
	width    int
	readouts Readout
	unit     func(float64) string

	total, value float64
	fill         anim.Value // the fraction the fill is drawn at, from 0 to 1, as it springs
	spring       [2]float64 // the frequency and damping that fill was made with

	now     func() time.Time
	started time.Time
	ended   time.Time // when everything was done, or zero
	rate    rateMeter
}

// NewProgress returns a progress bar with nothing done, the default styles,
// and the percent after it. Its total is 1, so values are fractions until
// [Progress.Total] sets another.
func NewProgress() *Progress {
	p := &Progress{
		total:    1,
		readouts: Percent,
		unit:     Number,
		now:      time.Now,
	}
	p.fill = anim.NewValue(0)
	p.look.bar = BlockBar
	p.styles = styled.New(p.look.styles)
	return p
}

// glintEvery is the time between passes of the band of light set by
// [Progress.Glint].
const glintEvery = 2400 * time.Millisecond

// progressLook holds the options of a bar that its styles are made from.
type progressLook struct {
	bar                   Bar
	tones                 []style.Tone
	across, inside, glint bool
	limits                limit.Limits
}

// styles returns the styles made from the options in l, for drawing on sc.
func (l *progressLook) styles(sc style.Scope) ProgressStyles {
	st := ProgressStylesFor(sc, l.bar, l.tones...)
	switch {
	case l.limits != limit.Limits{}:
		st.Color, st.TintPercent = Thresholds(sc, l.limits.Warn, l.limits.Danger), true
	case l.across && len(l.tones) > 1:
		st.Color = GradientAcross(blend.Tones(sc, l.tones)...)
	}
	st.Inside = l.inside
	if l.glint {
		st.Glint = glintEvery
	}
	return st
}

// Bar sets the glyphs the bar is drawn with: [BlockBar], [LineBar],
// [SegmentBar], or one of the program's own. The default is [BlockBar].
func (p *Progress) Bar(b Bar) *Progress { p.look.bar = b; return p.restyle() }

// Tone sets the tone of the fill, the part that's done. Given more
// than one tone, it colors the fill with a gradient of them. The
// default is [style.Primary].
func (p *Progress) Tone(tones ...style.Tone) *Progress { p.look.tones = tones; return p.restyle() }

// Across sets whether the gradient of [Progress.Tone] spans the whole bar
// rather than only the fill. The last tone then shows only once everything
// is done. Use it, for example, for a gauge that runs from cool to hot.
func (p *Progress) Across(enabled bool) *Progress { p.look.across = enabled; return p.restyle() }

// Thresholds colors the bar and its percent by how much is done. Use it for
// something that fills up, such as a disk. They're in the success tone at
// first, in the warning tone from warn, and in the danger tone from danger.
// Both are fractions from 0 to 1, and zero leaves one out.
//
// If danger is less than warn, less is worse, such as for a battery: with 0.3
// and 0.1, the bar is in the warning tone at 30% or less.
func (p *Progress) Thresholds(warn, danger float64) *Progress {
	p.look.limits = limit.Limits{Warn: warn, Danger: danger}
	return p.restyle()
}

// Inside sets whether the percent goes in the middle of the bar rather than
// after it. If the bar shows the count but not the percent, the count goes
// there instead.
func (p *Progress) Inside(enabled bool) *Progress { p.look.inside = enabled; return p.restyle() }

// Glint sets whether a band of light passes over the fill every few seconds
// until everything is done, to show that work is still going on.
func (p *Progress) Glint(enabled bool) *Progress { p.look.glint = enabled; return p.restyle() }

func (p *Progress) restyle() *Progress { p.styles.Reset(); return p }

// Styles sets how the bar looks, whatever the theme. It replaces the styles
// made by the bar's other options, such as [Progress.Bar] and
// [Progress.Tone].
func (p *Progress) Styles(st ProgressStyles) *Progress { p.styles.Set(st); return p }

// StylesFunc sets fn to return the bar's styles, in place of those made by
// its other options, such as [Progress.Bar] and [Progress.Tone]. It's called
// each time the bar is drawn, with the scope of the theme and layer the bar
// is drawn on (see [bloom.Context.Theme]). If the styles are slow to make,
// have fn keep them until what they're made from changes.
func (p *Progress) StylesFunc(fn func(sc style.Scope) ProgressStyles) *Progress {
	p.styles.Func(fn)
	return p
}

func (p *Progress) st() ProgressStyles { return p.styles.Get() }

// Width sets the width of the bar in cells, without its readouts. Zero, the
// default, fills the room the bar is given.
func (p *Progress) Width(cells int) *Progress { p.width = max(cells, 0); return p }

// Readouts sets what's shown after the bar, such as [Percent] | [ETA]. Zero
// shows nothing. The default is [Percent].
func (p *Progress) Readouts(r Readout) *Progress { p.readouts = r; return p }

// Unit sets the function that formats amounts in the count and the rate,
// such as [Bytes]. The default is [Number].
func (p *Progress) Unit(fn func(float64) string) *Progress {
	if fn == nil {
		fn = Number
	}
	p.unit = fn
	return p
}

// Metronome makes the bar move on m's beats. It then shares beats only with
// the spinners and bars that were also given m, not with the rest of the
// program's. Nil goes back to sharing the program's beats. Set it before the
// bar starts.
func (p *Progress) Metronome(m *Metronome) *Progress { p.setMetronome(m); return p }

// Total sets how much there is to do, such as a file's size in bytes. The
// fill jumps to the fraction of it that's done. If n is zero or less, the
// total isn't known, and a band of light sweeps across the bar until one
// is set.
func (p *Progress) Total(n float64) *Progress {
	p.total = max(n, 0)
	if p.total > 0 {
		p.value = min(p.value, p.total)
	}
	p.fill.Set(p.Fraction())
	p.noteDone()
	return p
}

// Known reports whether the total is known.
func (p *Progress) Known() bool { return p.total > 0 }

// Start starts the bar's clock, with the time spent at zero. The clock moves
// the time spent and left, the glint, and the sweep shown while the total
// isn't known. Return the command, which keeps them moving.
func (p *Progress) Start() tea.Cmd {
	p.begin()
	return p.wake()
}

// begin starts the bar's clock, without asking for a beat.
func (p *Progress) begin() {
	p.started, p.ended = p.now(), time.Time{}
	p.rate = rateMeter{}
	p.rate.add(p.started, p.value)
	p.noteDone()
}

// wake returns a command for the next beat if something in the bar moves
// with time and no beat is on its way. That's needed when the bar starts.
// It's also needed when a new value starts the glint, or when the bar was
// done and no longer is.
func (p *Progress) wake() tea.Cmd {
	if st := p.st(); !p.ticking(&st) {
		return nil
	}
	return p.metronome().want()
}

// Set sets how much is done to n, and the fill jumps there. Use it, for
// example, to start over. While the bar is started, use [Progress.To] or
// [Progress.Add] instead, because the command they return keeps the glint,
// sweep and times moving.
func (p *Progress) Set(n float64) *Progress {
	p.move(n)
	p.fill.Set(p.Fraction())
	return p
}

// To sets how much is done to n, and the fill springs there from where it
// is. Return the command, which moves the fill.
func (p *Progress) To(n float64) tea.Cmd {
	p.move(n)
	if st := p.st(); !p.springs(&st) {
		return p.wake()
	}
	return tea.Batch(p.fill.To(p.Fraction()), p.wake())
}

// springs reports whether the fill springs to the fraction that's done, and
// gives it the spring that st sets, unless it's moving. If st doesn't let the
// fill spring, it jumps there.
func (p *Progress) springs(st *ProgressStyles) bool {
	if st.Frequency <= 0 || motion(st.Motion) != anim.Full {
		p.fill.Set(p.Fraction())
		return false
	}
	if spring := [2]float64{st.Frequency, st.Damping}; spring != p.spring && !p.fill.Animating() {
		p.spring = spring
		p.fill = anim.NewValue(p.fill.Float(), anim.Spring(spring[0], spring[1]),
			anim.Clock(func() time.Time { return p.now() }))
	}
	return true
}

// Add adds n to how much is done, and moves the fill as [Progress.To] does.
func (p *Progress) Add(n float64) tea.Cmd { return p.To(p.value + n) }

// move sets the value to n and records it for the rate. n is limited to
// between 0 and the total, if the total is known.
func (p *Progress) move(n float64) {
	n = max(n, 0)
	if p.total > 0 {
		n = min(n, p.total)
	}
	p.value = n
	p.rate.add(p.now(), n)
	p.noteDone()
}

// noteDone records when everything was done, or clears that time if
// something is left to do.
func (p *Progress) noteDone() {
	switch {
	case !p.Done():
		p.ended = time.Time{}
	case p.ended.IsZero():
		p.ended = p.now()
	}
}

// Value returns how much is done.
func (p *Progress) Value() float64 { return p.value }

// Fraction returns how much is done as a fraction from 0 to 1. It's 0 while
// the total isn't known.
func (p *Progress) Fraction() float64 {
	if p.total <= 0 {
		return 0
	}
	return min(max(p.value/p.total, 0), 1)
}

// Done reports whether everything is done. It's false while the total
// isn't known.
func (p *Progress) Done() bool { return p.total > 0 && p.value >= p.total }

// Elapsed returns the time from when the bar started to now, or to when
// everything was done. It's 0 if the bar never started.
func (p *Progress) Elapsed() time.Duration {
	switch {
	case p.started.IsZero():
		return 0
	case !p.ended.IsZero():
		return max(p.ended.Sub(p.started), 0)
	}
	return p.now().Sub(p.started)
}

// Rate returns how much is being done a second, and whether that's known
// yet. Updates from the last few seconds count most. If there are none for a
// while, the rate fades, because the work may have stalled. Once everything
// is done, it's the average rate since the start.
func (p *Progress) Rate() (float64, bool) {
	if el := p.Elapsed(); p.Done() && el > 0 {
		return p.value / el.Seconds(), true
	}
	return p.rate.at(p.now())
}

// ETA returns the time left at the current [Progress.Rate], and whether
// that's known. It's known once there's a total and a rate above zero. Once
// everything is done, it's 0.
func (p *Progress) ETA() (time.Duration, bool) {
	switch {
	case p.Done():
		return 0, true
	case p.total <= 0:
		return 0, false
	}
	r, ok := p.Rate()
	if !ok || r <= 0 {
		return 0, false
	}
	secs := (p.total - p.value) / r
	if secs > float64(math.MaxInt64/int64(time.Second)) {
		return 0, false
	}
	return time.Duration(secs * float64(time.Second)), true
}

// ticking reports whether the bar needs beats because something it draws
// changes with time. It does once it's started and until it's done, while it
// sweeps or glints, or shows a time or a rate.
func (p *Progress) ticking(st *ProgressStyles) bool {
	if p.started.IsZero() || p.Done() {
		return false
	}
	return p.total <= 0 || p.readouts&(Rate|Elapsed|ETA) != 0 || p.glints(st)
}

// glints reports whether a glint passes over the fill. It does if the styles
// have one, motion is full, the bar has started, and something is done but
// not everything.
func (p *Progress) glints(st *ProgressStyles) bool {
	return st.Glint > 0 && motion(st.Motion) == anim.Full && !p.started.IsZero() && p.Known() && !p.Done() &&
		p.value > 0
}

// Update handles the bar's own messages, and reports whether it used msg.
// Those are its beats and the frames of its fill as it springs. Pass it
// every message.
func (p *Progress) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg.(type) {
	case anim.FrameMsg:
		before, was := p.fill.Float(), p.fill.Animating()
		cmd := p.fill.Update(msg)
		return cmd, cmd != nil || was != p.fill.Animating() || before != p.fill.Float()
	case tea.FocusMsg, tea.BlurMsg:
		p.fill.Update(msg)
	}
	if st := p.st(); !p.beat(msg) || !p.ticking(&st) {
		return nil, false
	}
	return p.metronome().want(), true
}

// shown returns the fraction the fill is drawn at, from 0 to 1. While the
// fill springs, it differs from [Progress.Fraction].
func (p *Progress) shown() float64 {
	return min(max(p.fill.Float(), 0), 1)
}

// rateMeter computes a rate from values given over time. It's a moving
// average weighted by time, so the rate doesn't depend on how often values
// are given.
type rateMeter struct {
	last  time.Time // when v was given
	v     float64
	r     float64
	known bool
}

// add records value v at now. A value less than the last one starts the
// meter over. A value within a tenth of a second of the last one recorded is
// skipped, and its change is counted with the next one.
func (m *rateMeter) add(now time.Time, v float64) {
	if m.last.IsZero() || v < m.v {
		*m = rateMeter{last: now, v: v}
		return
	}
	dt := now.Sub(m.last)
	if dt < time.Second/10 {
		return
	}
	r := (v - m.v) / dt.Seconds()
	if m.known {
		a := 1 - math.Exp(-dt.Seconds()/rateWindow.Seconds())
		r = m.r + a*(r-m.r)
	}
	m.last, m.v, m.r, m.known = now, v, r, true
}

// at returns the rate at now, and whether there is one yet. The rate fades
// once no value has been recorded for longer than rateWindow.
func (m *rateMeter) at(now time.Time) (float64, bool) {
	if !m.known {
		return 0, false
	}
	if quiet := now.Sub(m.last) - rateWindow; quiet > 0 {
		return m.r * math.Exp(-quiet.Seconds()/rateWindow.Seconds()), true
	}
	return m.r, true
}

// Number formats n as a count, rounded to a tenth, such as "7" or
// "2.5". From 10,000, it uses thousands, millions and so on, such as
// "12k" or "1.4M".
func Number(n float64) string {
	if math.Abs(n) < 10_000 {
		return trimFloat(n)
	}
	return scaled(n, 1000, "", []string{"k", "M", "G", "T", "P", "E"})
}

// Bytes formats n bytes in decimal units, as download sizes usually are,
// such as "512 B", "18 MB" or "4.2 GB".
func Bytes(n float64) string {
	if math.Abs(n) < 1000 {
		return strconv.Itoa(int(math.Round(n))) + " B"
	}
	return scaled(n, 1000, " ", []string{"kB", "MB", "GB", "TB", "PB", "EB"})
}

// scaled formats n in the largest of units that n is at least one of, with
// sep between the number and the unit. The first unit is base, and each
// other unit is base times the one before. Numbers below 10 are rounded to a
// tenth, and others to a whole number.
func scaled(n, base float64, sep string, units []string) string {
	u := -1
	for math.Abs(n) >= base && u < len(units)-1 {
		n /= base
		u++
	}
	if u < 0 {
		return trimFloat(n)
	}
	if math.Abs(n) >= 10 {
		return strconv.Itoa(int(math.Round(n))) + sep + units[u]
	}
	return trimFloat(n) + sep + units[u]
}

// trimFloat formats n rounded to a tenth, without a trailing ".0".
func trimFloat(n float64) string {
	n = math.Round(n*10) / 10
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// formatETA formats the time left, such as "7s", "1m04s" or "1h02m". It
// rounds up to the second, so it reads 0s only once no time is left.
func formatETA(d time.Duration) string {
	return formatElapsed((d + time.Second - 1).Truncate(time.Second))
}
