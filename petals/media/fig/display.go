// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fig

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Display shows text in large letters or digits: a title, a clock, a counter
// or a metric. Make one with [NewDisplay].
//
//	▄▄▄  ▄    ▄▄▄  ▄▄▄  ▄   ▄
//	█▄▄▀ █   █   █ █  █ █▀▄▀█
//	█▄▄▀ █▄▄ ▀▄▄▄▀ ▀▄▄▀ █   █
//
// It uses the largest letters of its [Look] that fit the space it's given,
// down to the plain text, so it can be put in a layout that changes size. It
// takes its colors from the theme's tones.
//
// It can move in three ways: [Display.To] rolls over the characters that
// change, [Display.Reveal] brings the letters in one at a time, and
// [Display.Start] moves a [Light] over them. For each of these, return the
// command and pass the display every message. A display that's only drawn, or
// changed with [Display.Set], needs neither.
//
//	m.uptime = fig.NewDisplay("99.98%").Look(fig.Segment).Tone(style.Success)
//
// It takes no keys or focus. For text in a FIGlet font that's animated or
// laid out in other ways, use a [TextNode].
type Display struct {
	styles styled.Styles[Styles]
	tones  []style.Tone
	look   Look
	fonts  []*Font
	axis   Axis
	light  Light

	change Morph
	reveal anim.Value
	loop   anim.Sequence

	method ansi.Method // how the terminal measures text, as of the last layout
}

// NewDisplay returns a display of text in the default styles.
func NewDisplay(text string) *Display {
	d := &Display{change: NewMorph(text), reveal: anim.NewValue(1)}
	d.styles = styled.New(d.own)
	return d
}

// own returns the styles made from the display's options.
func (d *Display) own(sc style.Scope) Styles {
	st := StylesFor(sc, d.look, d.tones...)
	st.Light = d.light
	if len(d.fonts) > 0 {
		st.Fonts = append(slices.Clip(d.fonts), plainFont)
	}
	if g, ok := st.Paint.(GradientPaint); ok {
		st.Paint = g.By(d.axis)
	}
	return st
}

// Look sets the style of the letters, such as [Segment] for digits. The
// default is [Block].
func (d *Display) Look(l Look) *Display { d.look = l; return d.restyle() }

// Font sets fonts to use in place of those of the [Look], such as the bundled
// ones in package fonts. They're in order of preference, and the first that
// fits is used. If none does, the text is shown plainly.
func (d *Display) Font(chain ...*Font) *Display { d.fonts = chain; return d.restyle() }

// Tone sets the tone of the letters. Given more than one tone, it colors
// them with a gradient of them. The default is [style.Primary].
func (d *Display) Tone(tones ...style.Tone) *Display { d.tones = tones; return d.restyle() }

// By sets what the gradient of [Display.Tone] runs along, such as [ByGlyph]
// to give each letter one color. The default is [ByColumn].
func (d *Display) By(a Axis) *Display { d.axis = a; return d.restyle() }

// Light sets the light that moves over the letters once [Display.Start] is
// called. The default is [Steady], which is none.
func (d *Display) Light(l Light) *Display { d.light = l; return d.restyle() }

func (d *Display) restyle() *Display { d.styles.Reset(); return d }

// Styles sets how the display looks, whatever the theme. It replaces the
// styles made by the display's options, such as [Display.Look] and
// [Display.Tone].
func (d *Display) Styles(st Styles) *Display { d.styles.Set(st); return d }

// StylesFunc sets fn to return the display's styles, in place of those made
// by its options, such as [Display.Look] and [Display.Tone]. It's called
// each time the display is drawn, with the scope of the theme and layer it's
// drawn on (see [bloom.Context.Theme]).
func (d *Display) StylesFunc(fn func(sc style.Scope) Styles) *Display {
	d.styles.Func(fn)
	return d
}

// Text returns the text that was set last, even while the change to it is
// still animating.
func (d *Display) Text() string { return d.change.Current() }

// Set changes the text at once.
func (d *Display) Set(text string) *Display {
	d.change = NewMorph(text)
	return d
}

// To changes the text, and rolls over the characters that are different.
// Characters are compared by their place in the text, so changing "12:59" to
// "13:00" keeps the "1" and the ":". Return the command, which moves them.
// During a [Display.Reveal] the text just changes, and the reveal goes on.
func (d *Display) To(text string) tea.Cmd {
	st := d.styles.Get()
	if text == d.Text() {
		return nil
	}
	if st.ChangeTime <= 0 || st.level() == anim.Off || d.reveal.Animating() {
		d.Set(text)
		return nil
	}
	d.change = NewMorph(d.Text(), anim.Duration(st.ChangeTime), anim.Ease(anim.OutCubic))
	return d.change.Set(text)
}

// Reveal brings the letters in one after another. Return the command, which
// moves them. To reveal the display when the program starts, return it from
// Init. A change that [Display.To] is still animating ends at once.
func (d *Display) Reveal() tea.Cmd {
	d.Set(d.Text())
	st := d.styles.Get()
	if st.RevealTime <= 0 || st.level() == anim.Off {
		d.reveal = anim.NewValue(1)
		return nil
	}
	// The effects ease each letter, so the letters themselves start evenly.
	d.reveal = anim.NewValue(0, anim.Duration(st.RevealTime), anim.Ease(anim.Linear))
	return d.reveal.Play(0, 1)
}

// Start starts moving the light that [Display.Light] sets, from the start of
// its loop. Return the command, which keeps it moving. It returns nil if
// there's nothing to move: the light is [Steady], or the theme or the
// program allows less than [anim.Full] motion. If one of them comes to allow
// less later, the light stops until it's started again.
func (d *Display) Start() tea.Cmd {
	d.Stop()
	st := d.styles.Get()
	if !d.moves(&st) {
		return nil
	}
	// The light has lightSteps frames, so it needs no more than those.
	fps := max(int(lightSteps/st.Loop.Seconds()+0.5), 1)
	d.loop = anim.NewLoop(st.Loop, anim.FPS(fps))
	return d.loop.Loop()
}

// Stop stops the light, and draws the letters as they're painted.
func (d *Display) Stop() { d.loop.Stop() }

// Started reports whether the light is moving.
func (d *Display) Started() bool { return d.loop.Animating() }

func (d *Display) moves(st *Styles) bool {
	return st.Light != Steady && st.Loop > 0 && st.level() == anim.Full
}

// Update handles the display's own messages, which are the frames of its
// animations, and reports whether it used msg. Pass it every message.
func (d *Display) Update(msg tea.Msg) (tea.Cmd, bool) {
	if d.loop.Animating() {
		if st := d.styles.Get(); st.level() != anim.Full {
			d.loop.Stop()
		}
	}
	before, was := d.frame(), d.animating()
	cmd := anim.Update(msg, &d.change, &d.reveal, &d.loop)
	return cmd, cmd != nil || was != d.animating() || before != d.frame()
}

func (d *Display) animating() bool {
	return d.change.Animating() || d.reveal.Animating() || d.loop.Animating()
}

// frame returns where each animation is.
func (d *Display) frame() [3]float64 {
	return [3]float64{d.change.v.Float(), d.reveal.Float(), d.loop.Float()}
}

// Measure implements [bloom.Measurer].
func (d *Display) Measure(avail bloom.Size) bloom.Size {
	st := d.styles.Get()
	n := d.node(&st)
	if _, f, _ := n.pick(avail); f != nil {
		return n.Measure(avail)
	}
	// It's the plain text, which bloom measures by grapheme clusters here.
	text := n.fallbackChild()
	s := bloom.Measure(0, avail.H, text)
	if t, ok := text.(bloom.TextNode); ok {
		s.W += d.method.StringWidth(t.String()) - ansi.StringWidth(t.String())
	}
	return bloom.Size{W: min(s.W, avail.W), H: min(s.H, avail.H)}
}

// Layout implements [bloom.Child].
func (d *Display) Layout(ctx bloom.Context) bloom.Child {
	st := d.styles.In(ctx)
	d.method = ctx.WidthMethod()
	return d.node(&st)
}

func (d *Display) node(st *Styles) TextNode {
	level := st.level()
	reveal := d.reveal.Float()
	if level == anim.Off {
		reveal = 1 // it may have started before the display knew its theme
	}
	n := d.change.Text().
		Font(st.Fonts...).
		Paint(d.paint(st)).
		Fallback(bloom.Text(d.Text()).Style(st.Plain).Truncate()).
		Key(ByPosition).
		Enter(allowed(level, st.Enter)...).
		Leave(allowed(level, st.Leave)...).
		Each(reveal, allowed(level, st.Reveal)...).
		Spread(st.Spread, st.Order)
	if n.morph.moving() {
		// Characters change from the last to the first, as digits carry.
		n = n.Spread(0.3, Backward)
	}
	return n
}

func (d *Display) paint(st *Styles) Paint {
	p := lit{base: st.Paint, blend: st.Blend, boldLine: st.Plain.GetBold()}
	if d.loop.Animating() && d.moves(st) {
		p.light, p.step = st.Light, int(d.loop.Float()*lightSteps)%lightSteps
		p.hi, p.lo = inkOf(st.Bright), inkOf(st.Dim)
	}
	return p
}
