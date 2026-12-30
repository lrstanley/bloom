// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"github.com/charmbracelet/x/ansi"
)

// noColor returns a scope without colors, so that a bar is drawn with its
// glyphs only.
func noColor() style.Scope { return style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope }

// clockedBar returns a bar in st whose clock starts at onEveryPace and
// stands still. The returned func moves the clock on.
func clockedBar(st ProgressStyles) (p *Progress, tick func(time.Duration)) {
	at := onEveryPace
	p = NewProgress().Styles(st)
	p.now = func() time.Time { return at }
	return p, func(d time.Duration) { at = at.Add(d) }
}

// ticks reports whether p asks for beats, with its own styles.
func (p *Progress) ticks() bool {
	st := p.st()
	return p.ticking(&st)
}

// barOf draws only p's bar, w cells wide, without its styles.
func barOf(p *Progress, w int) string {
	return line(p.Readouts(0).Width(w), w)
}

// The end of the fill moves in steps as fine as the bar's partial glyphs:
// eighths of a cell for blocks, halves for a line, and whole cells if there
// are none.
func TestProgressEdge(t *testing.T) {
	t.Parallel()

	whole := BlockBar
	whole.Partial = nil
	for _, tc := range []struct {
		bar  Bar
		f    float64
		want string
	}{
		{BlockBar, 0, "░░░░"},
		{BlockBar, 1.0 / 32, "▏░░░"},
		{BlockBar, 0.5, "██░░"},
		{BlockBar, 0.5 + 3.0/32, "██▍░"},
		{BlockBar, 0.999, "███▉"},
		{BlockBar, 1, "████"},
		{LineBar, 0.25, "━───"},
		{LineBar, 0.375, "━╾──"},
		{LineBar, 0.49, "━╾──"},
		{whole, 0.74, "██░░"},
	} {
		st := DefaultProgressStyles(noColor())
		st.Bar = tc.bar
		p, _ := clockedBar(st)
		if got := barOf(p.Set(tc.f), 4); got != tc.want {
			t.Errorf("%v at %v = %q, want %q", tc.bar.Full, tc.f, got, tc.want)
		}
	}
}

// If its total is a whole number, a segmented bar has a segment for each
// step and is only as wide as they need. If the total isn't whole, or its
// segments don't fit, the bar has as many segments as fit.
func TestProgressSegments(t *testing.T) {
	t.Parallel()

	st := ProgressStylesFor(noColor(), SegmentBar)
	p, _ := clockedBar(st)
	p.Total(5).Set(3).Readouts(Count)
	if got := line(p, 30); got != "■ ■ ■ □ □ 3/5" {
		t.Errorf("5 steps = %q", got)
	}
	p.Total(1).Set(0.5).Readouts(0)
	if got := line(p, 9); got != "■ ■ □ □ □" {
		t.Errorf("as many as fit = %q", got)
	}
	p.Total(100).Set(50)
	if got := line(p, 9); got != "■ ■ □ □ □" {
		t.Errorf("more steps than fit = %q", got)
	}
}

// The percent reads 100% only once everything is done. The percent and the
// count are padded, so what follows them doesn't move.
func TestProgressReadouts(t *testing.T) {
	t.Parallel()

	p, tick := clockedBar(DefaultProgressStyles(noColor()))
	p.Total(10).Readouts(Percent | Count)
	for _, tc := range []struct {
		v    float64
		want string
	}{
		{0, "   0%  0/10"},
		{0.5, "   5% 0.5/10"},
		{9.9, "  99% 9.9/10"},
		{10, " 100% 10/10"},
	} {
		if got := line(p.Set(tc.v), 30); !strings.HasSuffix(got, tc.want) {
			t.Errorf("at %v = %q, want it to end %q", tc.v, got, tc.want)
		}
	}
	// The percent is exact even where the fraction times 100 falls just
	// short of a whole number.
	for _, v := range []float64{29, 57, 58} {
		if got, want := p.Total(100).Set(v).percent(), fmt.Sprintf("%4s", fmt.Sprintf("%.f%%", v)); got != want {
			t.Errorf("%v of 100 = %q", v, got)
		}
	}
	// Setting a total smaller than the value lowers the value to it.
	p.Set(80).Total(10)
	if p.Value() != 10 {
		t.Errorf("a total under the value leaves %v", p.Value())
	}
	p.Total(10)

	// The rate and the times show once the bar has started.
	p.Set(0).Total(100).Readouts(Rate | Elapsed | ETA).Width(4)
	p.Start()
	if got := line(p, 40); got != "░░░░ –/s 0s eta –" {
		t.Errorf("before a rate = %q", got)
	}
	for range 4 {
		tick(time.Second)
		p.Add(10)
	}
	p.fill.Set(p.Fraction()) // finish the spring
	if got := line(p, 40); got != "█▌░░ 10/s 4s eta 6s" {
		t.Errorf("with a rate = %q", got)
	}
	tick(time.Second)
	p.To(100)
	p.fill.Set(1) // finish the spring
	if got := line(p, 40); !strings.HasPrefix(got, "████ ") || !strings.HasSuffix(got, " 5s eta 0s") {
		t.Errorf("done = %q", got)
	}
	tick(time.Minute)
	if got := line(p, 40); !strings.HasSuffix(got, " 5s eta 0s") {
		t.Errorf("its time stops once it's done: %q", got)
	}
}

// A percent drawn inside sits over the middle of the bar, and isn't drawn
// again after it.
func TestProgressInside(t *testing.T) {
	t.Parallel()

	st := DefaultProgressStyles(noColor())
	st.Inside = true
	p, _ := clockedBar(st)
	if got := line(p.Set(0.5), 20); got != "████████50%░░░░░░░░░" {
		t.Errorf("inside = %q", got)
	}
	// If the bar is too narrow for the percent, it's drawn after the bar.
	if got := line(p.Width(2), 20); got != "█░  50%" {
		t.Errorf("too narrow = %q", got)
	}
	// Setting a total after the value moves the fill to match at once.
	if got := line(p.Width(4).Total(2), 20); got != "25%░" || p.shown() != 0.25 {
		t.Errorf("with a total = %q, shown %v", got, p.shown())
	}
}

// As room runs short, the bar shrinks to a few cells first. After that, the
// rate and the times are dropped.
func TestProgressNarrow(t *testing.T) {
	t.Parallel()

	p, _ := clockedBar(DefaultProgressStyles(noColor()))
	p.Set(0.5).Readouts(Percent | Elapsed)
	p.Start()
	for _, tc := range []struct {
		w    int
		want string
	}{
		{20, "██████░░░░░░  50% 0s"},
		{12, "██░░  50% 0s"},
		{9, "██░░  50%"},
	} {
		if got := line(p, tc.w); got != tc.want {
			t.Errorf("at %d = %q, want %q", tc.w, got, tc.want)
		}
	}
}

// The fill springs to a new value with full motion, and jumps to it
// otherwise.
func TestProgressSpring(t *testing.T) {
	st := DefaultProgressStyles(noColor())
	p, tick := clockedBar(st)
	if cmd := p.To(0.5); cmd == nil {
		t.Fatal("To asked for no frame")
	}
	if p.shown() != 0 || !p.fill.Animating() {
		t.Fatalf("it jumped: shown %v", p.shown())
	}
	tick(50 * time.Millisecond)
	p.fill.Advance(p.now())
	if s := p.shown(); s <= 0 || s >= 0.5 {
		t.Errorf("partway, shown %v", s)
	}
	tick(2 * time.Second)
	p.fill.Advance(p.now())
	if p.shown() != 0.5 || p.fill.Animating() {
		t.Errorf("settled at %v, animating %v", p.shown(), p.fill.Animating())
	}
	if p.Fraction() != 0.5 {
		t.Errorf("Fraction() = %v", p.Fraction())
	}

	for _, level := range []anim.MotionLevel{anim.Reduced, anim.Off} {
		st.Motion = level
		q, _ := clockedBar(st)
		if cmd := q.To(0.7); cmd != nil || q.shown() != 0.7 {
			t.Errorf("motion %d: shown %v, asked for a frame %v", level, q.shown(), cmd != nil)
		}
	}
	st.Motion, st.Frequency = anim.Full, 0
	q, _ := clockedBar(st)
	if cmd := q.To(0.7); cmd != nil || q.shown() != 0.7 {
		t.Errorf("without a spring: shown %v", q.shown())
	}
}

// The value stays within the total. While the total isn't known, there's no
// fraction or time left, and only the count shows.
func TestProgressValue(t *testing.T) {
	t.Parallel()

	p, _ := clockedBar(DefaultProgressStyles(noColor()))
	p.Total(10).Set(12)
	if p.Value() != 10 || !p.Done() || p.Fraction() != 1 {
		t.Errorf("past the total: %v done %v", p.Value(), p.Done())
	}
	p.Set(-3)
	if p.Value() != 0 || p.Done() {
		t.Errorf("below 0: %v", p.Value())
	}
	p.Total(0).Set(42)
	if p.Known() || p.Fraction() != 0 || p.Done() || p.Value() != 42 {
		t.Errorf("unknown total: known %v fraction %v", p.Known(), p.Fraction())
	}
	if _, ok := p.ETA(); ok {
		t.Error("an ETA without a total")
	}
	if got := line(p.Readouts(Count|Percent|ETA), 20); !strings.HasSuffix(got, " 42") {
		t.Errorf("unknown total = %q, want only the count", got)
	}
}

func TestRateMeter(t *testing.T) {
	t.Parallel()

	var m rateMeter
	at := onEveryPace
	if _, ok := m.at(at); ok {
		t.Fatal("a rate of nothing")
	}
	m.add(at, 0)
	// At a steady pace, updates a second apart and then a tenth of a second
	// apart give the same rate.
	for i := range 5 {
		at = at.Add(time.Second)
		m.add(at, float64(10*(i+1)))
	}
	for i := range 10 {
		at = at.Add(time.Second / 10)
		m.add(at, 50+float64(i+1))
	}
	if r, ok := m.at(at); !ok || math.Abs(r-10) > 1e-6 {
		t.Errorf("steady rate = %v, want 10", r)
	}
	// An update too soon after the last one is left for the next to count.
	m.add(at.Add(time.Millisecond), 1000)
	if r, _ := m.at(at); math.Abs(r-10) > 1e-6 {
		t.Errorf("rate = %v, after an update too soon", r)
	}
	// The rate fades once there have been no updates for longer than
	// rateWindow.
	if r, _ := m.at(at.Add(rateWindow)); math.Abs(r-10) > 1e-6 {
		t.Errorf("faded too soon: %v", r)
	}
	if r, _ := m.at(at.Add(4 * rateWindow)); r > 1 {
		t.Errorf("didn't fade: %v", r)
	}
	// A lower value starts the meter over.
	m.add(at.Add(time.Second), 0)
	if _, ok := m.at(at); ok {
		t.Error("a rate after starting over")
	}
}

func TestUnits(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		fn   func(float64) string
		n    float64
		want string
	}{
		{Number, 7, "7"},
		{Number, 2.54, "2.5"},
		{Number, 9999, "9999"},
		{Number, 12_345, "12k"},
		{Number, 1_400_000, "1.4M"},
		{Bytes, 512, "512 B"},
		{Bytes, 1500, "1.5 kB"},
		{Bytes, 18_200_000, "18 MB"},
		{Bytes, 4.2e9, "4.2 GB"},
		{Bytes, 3e21, "3000 EB"},
	} {
		if got := tc.fn(tc.n); got != tc.want {
			t.Errorf("(%v) = %q, want %q", tc.n, got, tc.want)
		}
	}
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{{0, "0s"}, {time.Millisecond, "1s"}, {7 * time.Second, "7s"}, {64*time.Second + 1, "1m05s"}} {
		if got := formatETA(tc.d); got != tc.want {
			t.Errorf("formatETA(%s) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestColorFuncs(t *testing.T) {
	t.Parallel()

	sc := truecolor()
	for _, tc := range []struct {
		warn, danger, f float64
		tone            style.Tone
	}{
		{0.7, 0.9, 0, style.Success},
		{0.7, 0.9, 0.95, style.Danger},
		{0.3, 0.1, 0.5, style.Success}, // less is worse
		{0.3, 0.1, 0.2, style.Warning},
		{0.3, 0.1, 0, style.Danger},
	} {
		if got := Thresholds(sc, tc.warn, tc.danger)(tc.f, 0.1); !blend.Same(got, sc.ToneText(tc.tone).GetForeground()) {
			t.Errorf("thresholds %v and %v at %v, not in %s", tc.warn, tc.danger, tc.f, tc.tone)
		}
	}

	a, b := sc.ToneText(style.Primary).GetForeground(), sc.ToneText(style.Secondary).GetForeground()
	// With [Gradient], the last color is at the end of the fill, however
	// much is done.
	g := Gradient(a, b)
	if !blend.Same(g(0.4, 0), a) || !blend.Same(g(0.4, 0.4), b) || !blend.Same(g(0, 0), a) {
		t.Error("a gradient across what's done doesn't end at its edge")
	}
	// With [GradientAcross], each place keeps its color.
	across := GradientAcross(a, b)
	if !blend.Same(across(0.4, 0.4), across(0.9, 0.4)) || blend.Same(across(0.4, 0.4), b) || !blend.Same(across(1, 1), b) {
		t.Error("a gradient across the bar moves with how much is done")
	}
	// Where colors can't be mixed, each place takes the nearest.
	sc16 := style.New(style.Derive(style.Colors{}, style.Depth16)).Scope
	a16, b16 := sc16.ToneText(style.Primary).GetForeground(), sc16.ToneText(style.Secondary).GetForeground()
	if g16 := Gradient(a16, b16); !blend.Same(g16(1, 0.3), a16) || !blend.Same(g16(1, 0.7), b16) {
		t.Error("16 colors are mixed")
	}
}

// Where colors can be mixed, a fill whose color changes along the bar is
// drawn with two colors in each cell. A fill of one color is drawn in full
// blocks. The track of a block bar is drawn as a fill, which is also the
// background of the partial cell at the end of the bar's fill.
func TestProgressHalves(t *testing.T) {
	t.Parallel()

	sc := truecolor()
	p, _ := clockedBar(ProgressStylesFor(sc, BlockBar, style.Primary, style.Secondary))
	if got := barOf(p.Set(0.5+1.0/32), 8); got != "▌▌▌▌▎" {
		t.Errorf("a gradient = %q", got)
	}
	st := DefaultProgressStyles(sc)
	if !st.TrackFill {
		t.Fatal("a block bar's track isn't a fill")
	}
	q, _ := clockedBar(st)
	out := bloom.Render(8, 1, q.Set(0.5+1.0/32).Readouts(0))
	if got := strings.TrimRight(ansi.Strip(out), " "); got != "████▎" {
		t.Errorf("one color = %q", got)
	}
	if !strings.Contains(out, "48;2") {
		t.Errorf("the track isn't filled: %q", out)
	}
	// Without TrackFill, the track is drawn with its glyph.
	st.TrackFill = false
	r, _ := clockedBar(st)
	if got := barOf(r.Set(0.5), 8); got != "████░░░░" {
		t.Errorf("without a track fill = %q", got)
	}
}

// A bar can have only one of the thresholds, and zero for both takes them away.
func TestProgressThresholds(t *testing.T) {
	t.Parallel()

	sc := truecolor()
	for _, tc := range []struct {
		warn, danger float64
		tone         style.Tone
	}{{0.7, 0, style.Warning}, {0, 0.7, style.Danger}, {0.7, 0.9, style.Warning}, {0.9, 0.8, style.Danger}} {
		st := NewProgress().Thresholds(tc.warn, tc.danger).look.styles(sc)
		if !blend.Same(st.Color(0.75, 0.1), sc.ToneText(tc.tone).GetForeground()) || !st.TintPercent {
			t.Errorf("a bar at 75%% with thresholds %v and %v isn't in %s", tc.warn, tc.danger, tc.tone)
		}
	}
	if st := NewProgress().Thresholds(0.7, 0.9).Thresholds(0, 0).look.styles(sc); st.TintPercent {
		t.Error("the thresholds weren't taken away")
	}
}

// TintPercent draws the percent in the color at the end of the fill.
func TestProgressTintPercent(t *testing.T) {
	t.Parallel()

	sc := truecolor()
	st := DefaultProgressStyles(sc)
	st.Color = Thresholds(sc, 0.7, 0.9)
	p, _ := clockedBar(st)
	plain := bloom.Render(20, 1, p.Set(0.95))
	st.TintPercent = true
	tinted := bloom.Render(20, 1, p.Styles(st))
	if plain == tinted {
		t.Error("the percent isn't tinted")
	}
	r, g, b, _ := sc.ToneText(style.Danger).GetForeground().RGBA()
	if want := fmt.Sprintf("38;2;%d;%d;%d;1m 95%%", r>>8, g>>8, b>>8); !strings.Contains(tinted, want) {
		t.Errorf("the percent isn't in the danger tone: %q", tinted)
	}
}

// A glint passes over the fill from the left until everything is done, and
// only with full motion.
func TestProgressGlint(t *testing.T) {
	t.Parallel()

	st := DefaultProgressStyles(truecolor())
	st.Glint = 2 * time.Second
	p, tick := clockedBar(st)
	p.Set(0.8).Readouts(0)
	if p.ticks() {
		t.Error("it glints before it starts")
	}
	p.Start()
	if !p.ticks() {
		t.Fatal("a bar that glints asks for no beats")
	}
	var frames []string
	for range 4 {
		frames = append(frames, bloom.Render(20, 1, p))
		tick(st.Glint / 6)
	}
	if frames[0] == frames[1] || frames[1] == frames[2] {
		t.Error("the glint doesn't move")
	}
	if ansi.Strip(frames[1]) != ansi.Strip(frames[0]) {
		t.Error("the glint changes the glyphs, not their colors")
	}
	p.Set(1)
	if p.ticks() {
		t.Error("a bar that's done glints")
	}
	// A bar started with nothing done glints once something is.
	r, _ := clockedBar(st)
	if r.Readouts(0).Start() != nil {
		t.Error("it asks for beats with nothing to glint over")
	}
	r.To(0.3)
	if !r.metronome().armed() {
		t.Error("moving on doesn't start the glint")
	}
	st.Motion = anim.Reduced
	q, qtick := clockedBar(st)
	q.Set(0.8).Readouts(0).Start()
	a := bloom.Render(20, 1, q)
	qtick(st.Glint / 3)
	if q.ticks() || bloom.Render(20, 1, q) != a {
		t.Error("it glints with motion reduced")
	}
}

// While the total isn't known, a band sweeps across a started bar from the
// left. Before the bar starts, or if motion isn't full, the band stands in
// the middle.
func TestProgressSweep(t *testing.T) {
	t.Parallel()

	st := DefaultProgressStyles(noColor())
	p, tick := clockedBar(st)
	p.Total(0)
	still := barOf(p, 20)
	if still != "░░░░░░░██████░░░░░░░" {
		t.Errorf("before it starts = %q", still)
	}
	p.Start()
	at := []string{barOf(p, 20)}
	for range 3 {
		tick(st.Sweep / 4)
		at = append(at, barOf(p, 20))
	}
	if at[0] != strings.Repeat("░", 20) {
		t.Errorf("it starts from the left: %q", at[0])
	}
	for i := 1; i < len(at); i++ {
		if strings.Index(at[i], "█") <= strings.Index(at[i-1], "█") && i > 1 {
			t.Errorf("it doesn't move right: %q then %q", at[i-1], at[i])
		}
	}

	st.Motion = anim.Reduced
	q, qtick := clockedBar(st)
	q.Total(0).Start()
	a := barOf(q, 20)
	qtick(st.Sweep / 3)
	if b := barOf(q, 20); a != b || a != still {
		t.Errorf("with motion reduced, it moves: %q then %q", a, b)
	}
}

// A bar asks for beats only while something it draws moves with time.
func TestProgressBeats(t *testing.T) {
	t.Parallel()

	p, _ := clockedBar(DefaultProgressStyles(noColor()))
	if cmd := p.Start(); cmd != nil {
		t.Error("a bar showing only its percent asked for a beat")
	}
	p.Total(0)
	if cmd := p.Start(); cmd == nil {
		t.Fatal("a bar that sweeps asked for no beat")
	}
	m := p.metronome()
	cmd, used := p.Update(beatMsg{m: m, gen: m.gen})
	if !used || cmd == nil {
		t.Errorf("its beat: used %v, asked for another %v", used, cmd != nil)
	}
	p.Total(1).Set(1)
	if _, used = p.Update(beatMsg{m: m, gen: m.gen}); used {
		t.Error("a bar that's done used its beat")
	}

	// A bar doesn't use a frame that belongs to another animation.
	q, _ := clockedBar(DefaultProgressStyles(noColor()))
	if _, used = q.Update(anim.FrameMsg{}); used {
		t.Error("used a frame that isn't its own")
	}
}
