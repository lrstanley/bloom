// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"image/color"
	"strconv"

	"github.com/charmbracelet/x/ansi"
)

// Slot is one of the terminal's 16 colors, numbered as in ANSI.
type Slot uint8

// Slots.
const (
	Black Slot = iota
	Red
	Green
	Yellow
	Blue
	Magenta
	Cyan
	White
	BrightBlack
	BrightRed
	BrightGreen
	BrightYellow
	BrightBlue
	BrightMagenta
	BrightCyan
	BrightWhite
)

var slotNames = [...]string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "bright-black",
	"bright-red", "bright-green", "bright-yellow", "bright-blue", "bright-magenta",
	"bright-cyan", "bright-white",
}

// String returns the slot's name, such as "bright-black".
func (s Slot) String() string {
	if int(s) < len(slotNames) {
		return slotNames[s]
	}
	return "slot(" + strconv.Itoa(int(s)) + ")"
}

func (s Slot) normal() Slot { return s & 7 }
func (s Slot) bright() Slot { return s | 8 }

// Colors is what [Derive] builds a palette from: a background color, a text
// color, and the terminal's 16 colors. Any of them may be unknown. They can
// be the colors that the terminal reports as its own, or come from a tint or
// a brand.
type Colors struct {
	// Bg is the background and Fg is the text on it. If either is nil, the
	// palette uses the terminal's 16 colors, because nothing can be shaded
	// from an unknown background.
	Bg, Fg color.Color
	// ANSI holds the 16 colors, by [Slot]. An unknown color (nil) is drawn
	// as the terminal's own slot. Where it has to be mixed, such as into a
	// soft fill, it is estimated.
	ANSI [16]color.Color
	// Primary and Secondary are the slots for the [Primary] and [Secondary]
	// tones. Black, the zero value, means the default, which is blue for
	// Primary and magenta for Secondary.
	Primary, Secondary Slot
	// Paint is whether the page's background is painted with Bg. If it is
	// false, the page keeps the terminal's own background, and only surfaces
	// shaded from it are painted.
	Paint bool
	// Flat draws every surface in the color of the background. Lines then
	// set surfaces apart instead of shades.
	Flat bool
}

// Derive builds a palette from c, fitted to depth d. With no colors at all,
// the palette is the terminal's own 16, which suit both dark and
// light terminals:
//
//	p := style.Derive(style.Colors{}, style.Depth16)
//
// Given the background and text colors, surfaces are shaded from the
// background, in true color or 256 colors. The terminal reports these two
// colors with [tea.BackgroundColorMsg] and [tea.ForegroundColorMsg]. The
// layers are at least as far apart on a light page as on a dark one:
//
//	p := style.Derive(style.Colors{Bg: bg, Fg: fg}, style.DepthTrue)
//
// Text, marks and lines are kept readable against what they are drawn on. To
// do that, a color's lightness is changed but its hue is kept. With 256
// colors, neighboring shades are kept from becoming the same color.
//
// [tea.BackgroundColorMsg]: https://pkg.go.dev/charm.land/bubbletea/v2#BackgroundColorMsg
// [tea.ForegroundColorMsg]: https://pkg.go.dev/charm.land/bubbletea/v2#ForegroundColorMsg
func Derive(c Colors, d Depth) Palette {
	switch {
	case d >= DepthNone:
		return basic(c, true)
	case d == Depth16 || c.Bg == nil || c.Fg == nil:
		return basic(c, false)
	}
	return newDeriver(c, d).palette()
}

// Minimum contrasts, as WCAG contrast ratios. bubbletint's roles use the
// same ones. minStep is a distance instead.
const (
	minFg     = 4.8  // body text, a little over AA so that muted text fits below it
	minText   = 4.5  // muted text: WCAG 2.2 AA
	minColor  = 3.5  // tones as text and marks
	minSubtle = 2.6  // hints, placeholders and disabled text
	minLine   = 1.45 // outlines and dividers
	minInset  = 1.1  // an inset, just visible as its own area
	minStep   = 0.02 // how far a state must differ to show, in OKLab
)

// The minimum distance of each layer from the one under it, in OKLab. A
// light page's shades are a smaller share of the way to its text. Without a
// minimum, the layers of a light theme would be closer together than those
// of a dark one.
const (
	minSurfaceStep = 0.022 // the surface off the background
	minRaisedStep  = 0.022 // raised off the surface
	minOverlayStep = 0.04  // the overlay off raised
)

// slotOf returns the slot for a tone. It returns false for [Neutral], which
// has none.
func (c Colors) slotOf(t Tone) (Slot, bool) {
	switch t {
	case Primary:
		if c.Primary != Black {
			return c.Primary, true
		}
		return Blue, true
	case Secondary:
		if c.Secondary != Black {
			return c.Secondary, true
		}
		return Magenta, true
	case Info:
		return Cyan, true
	case Success:
		return Green, true
	case Warning:
		return Yellow, true
	case Danger:
		return Red, true
	case Neutral:
	}
	return Black, false
}

// noColorAttr holds the attributes that mark a tone where there is no color,
// so that the louder tones still stand out.
var noColorAttr = [numTones]Attr{
	Neutral: Faint, Primary: Bold, Secondary: Italic, Warning: Bold, Danger: Bold | Italic,
}

// basic returns the palette for the terminal's 16 colors, or for no colors
// if mono is set. Nothing is shaded, so every layer is the terminal's
// background. Lines set surfaces apart, and attributes show each state.
func basic(c Colors, mono bool) Palette {
	dark := c.Bg == nil || rgbOf(c.Bg).dark()
	p := Palette{Depth: Depth16, Dark: dark}
	if mono {
		p.Depth = DepthNone
	}
	// toneColor returns a tone's slot as a color, and the same slot in its
	// other brightness, which the tone's fill takes when hovered or pressed.
	// Both are nil if the tone has no color.
	toneColor := func(t Tone) (tc, other color.Color) {
		s, ok := c.slotOf(t)
		if !ok || mono {
			return nil, nil
		}
		// A terminal's palette is designed so that the normal slots are
		// readable on its background. If the background is known to be dark,
		// the bright slots are more readable.
		if c.Bg != nil && dark {
			s = s.bright()
		}
		return ansi.BasicColor(s), ansi.BasicColor(s ^ 8) //nolint:gosec // a slot is 0-15
	}
	var line color.Color = ansi.BrightBlack
	if mono {
		line = nil
	}
	g := Ground{
		Hover:         Swatch{Attr: Underline},
		Active:        Swatch{Attr: Underline | Bold},
		Selected:      Swatch{Attr: Reverse},
		SelectedHover: Swatch{Attr: Reverse | Bold},
		InsetFocus:    Swatch{Attr: pick(mono, Reverse, Bold)},
		Muted:         Swatch{Attr: Faint},
		Subtle:        Swatch{Color: line, Attr: pick(mono, Faint|Italic, 0)},
		Line:          Swatch{Color: line},
		OnControl:     Swatch{Attr: pick(mono, Underline, Reverse)},
	}
	// When pressed, a neutral control is the terminal's gray in reverse
	// video. A toned control takes its other brightness instead.
	g.ControlHover, g.ControlActive = g.Hover, Swatch{}
	g.OnControlHover, g.OnControlActive = g.OnControl, Swatch{Color: line, Attr: Reverse}
	if mono {
		// With no color, a neutral control is underlined, so that it differs
		// from a toned one, which is reversed. When hovered it is reversed
		// too, and when pressed it is also bold.
		g.ControlHover, g.ControlActive = Swatch{Attr: Reverse}, Swatch{Attr: Reverse | Bold}
		g.OnControlActive = Swatch{}
	}
	for _, t := range Tones() {
		tc, other := toneColor(t)
		attr := Attr(0)
		if tc == nil {
			attr = noColorAttr[t]
		}
		onFill := Swatch{Color: tc, Attr: Reverse}
		if mono && t == Neutral {
			// Toned fills are reversed, but a neutral fill is underlined. A
			// dialog's cancel button therefore still differs from its
			// main button.
			onFill = Swatch{Attr: Underline | Bold}
		}
		ts := ToneSet{
			Text:         Swatch{Color: tc, Attr: attr},
			FillHover:    g.Hover,
			FillActive:   g.Active,
			OnFill:       onFill,
			OnFillHover:  onFill,
			OnFillActive: onFill,
			SoftHover:    g.Hover,
			SoftActive:   g.Active,
			OnSoft:       Swatch{Color: tc, Attr: Bold},
		}
		switch {
		case other != nil:
			// When hovered or pressed, the fill takes the color's other
			// brightness, which shows with any terminal's palette.
			ts.FillHover, ts.FillActive = Swatch{}, Swatch{}
			ts.OnFillHover, ts.OnFillActive = reversedStates(other)
		case mono && t != Neutral:
			// When pressed, the fill is no longer reversed, and is
			// underlined. That differs from hover, where the fill is
			// reversed and italic.
			ts.OnFillActive = Swatch{}
		}
		*g.Tone(t) = ts
	}
	g.OnInsetDanger = g.Danger.Text
	for _, l := range Layers() {
		*p.On(l) = g
	}
	// The selected row is reversed. Everything on it is reversed too, so
	// that text doesn't break up the row's fill.
	sel := &p.SelectedRow
	for _, s := range sel.swatches() {
		s.Attr |= Reverse
	}
	// When pressed, a fill on the row isn't reversed, just as on the page.
	// It then differs from a hovered one.
	sel.ControlActive, sel.OnControlActive = g.ControlActive, g.OnControlActive
	for _, t := range Tones() {
		sel.Tone(t).FillActive, sel.Tone(t).OnFillActive = g.Tone(t).FillActive, g.Tone(t).OnFillActive
	}
	if mono {
		// At rest, a neutral control on the row is reversed, which is how a
		// hovered one looks on the page. On the row, a hovered control is
		// therefore not reversed, and a pressed one is only bold.
		sel.ControlHover, sel.OnControlHover = Swatch{}, Swatch{Attr: Underline}
		sel.ControlActive = Swatch{Attr: Bold}
	}
	sel.Selected = sel.Active // as in selectedRow
	return p
}

func pick[T any](cond bool, ifTrue, ifFalse T) T {
	if cond {
		return ifTrue
	}
	return ifFalse
}

// reference holds an estimate of each slot's color. It is used to mix a slot
// that the terminal hasn't reported into a shade. That works because a soft
// fill only needs the approximate hue.
var reference = [16]rgb{
	{0.12, 0.12, 0.12},
	{0.80, 0.24, 0.26},
	{0.35, 0.68, 0.36},
	{0.84, 0.66, 0.26},
	{0.29, 0.50, 0.86},
	{0.69, 0.40, 0.80},
	{0.25, 0.66, 0.72},
	{0.80, 0.80, 0.80},
	{0.45, 0.45, 0.45},
	{0.94, 0.38, 0.40},
	{0.50, 0.82, 0.50},
	{0.95, 0.80, 0.42},
	{0.45, 0.64, 0.98},
	{0.82, 0.56, 0.94},
	{0.40, 0.82, 0.88},
	{0.98, 0.98, 0.98},
}

// toneSrc is the color of a tone. c is the color to derive from. If the
// terminal didn't report the tone's color, slot is the terminal's own slot
// to draw it with.
type toneSrc struct {
	c    rgb
	slot color.Color // nil when c is the tone's real color
	// other is slot in its other brightness, which the tone's fill takes
	// when hovered or pressed.
	other color.Color
	// fill and on are the tone's solid fill and the text on it. Each holds
	// the look at rest, hovered and pressed, in that order. They are the
	// same on every ground.
	fill, on [3]Swatch
}

type deriver struct {
	c      Colors
	depth  Depth
	dark   bool
	bg, fg rgb // the page's background, and its text, made readable on the background
	span   float64
	tones  [numTones]toneSrc
}

func newDeriver(c Colors, d Depth) *deriver {
	bg := rgbOf(c.Bg)
	dr := &deriver{c: c, depth: d, dark: bg.dark(), bg: bg}
	dr.fg = rgbOf(c.Fg).guard(bg, minFg)
	dr.span = bg.distance(dr.fg)
	for _, t := range Tones() {
		src := dr.toneOf(t)
		if src.slot == nil {
			src = dr.filled(src)
		}
		dr.tones[t] = src
	}
	return dr
}

// filled returns src with the solid fills made from its color.
func (d *deriver) filled(src toneSrc) toneSrc {
	for i, c := range [3]rgb{src.c, d.hover(src.c), d.active(src.c)} {
		src.fill[i] = Swatch{Color: c.color()}
		src.on[i] = Swatch{Color: d.textOn(c, minColor).color()}
	}
	return src
}

// byDark returns ifDark on a dark background, and ifLight on a light one.
func (d *deriver) byDark(ifDark, ifLight float64) float64 { return pick(d.dark, ifDark, ifLight) }

// toneOf returns a tone's color. It uses the tone's bright slot, or its
// normal slot if the bright one is gray, as it is in some palettes.
func (d *deriver) toneOf(t Tone) toneSrc {
	s, ok := d.c.slotOf(t)
	if !ok {
		return toneSrc{c: d.fg.mix(d.bg, 0.45).guard(d.bg, minColor)}
	}
	n, b := d.c.ANSI[s.normal()], d.c.ANSI[s.bright()]
	switch {
	case b != nil && (n == nil || rgbOf(b).chroma() >= 0.06):
		return toneSrc{c: rgbOf(b).guard(d.bg, minColor)}
	case n != nil:
		return toneSrc{c: rgbOf(n).guard(d.bg, minColor)}
	}
	return slotSrc(s.normal())
}

// slotSrc returns the source of a tone that is drawn in the terminal's own
// color s.
func slotSrc(s Slot) toneSrc {
	return toneSrc{c: reference[s], slot: ansi.BasicColor(s), other: ansi.BasicColor(s ^ 8)} //nolint:gosec // a slot is 0-15
}

// slotOfColor returns the slot that c is, if it is one of the terminal's 16
// colors.
func slotOfColor(c color.Color) (Slot, bool) {
	switch c := c.(type) {
	case ansi.BasicColor:
		return Slot(c & 15), true
	case ansi.IndexedColor:
		return Slot(c & 15), c < 16
	}
	return Black, false
}

// apart returns c, changed if needed so that it isn't drawn as the same
// color as from. It mixes in more of the color toward until the two differ.
// If they never do, it returns c unchanged.
//
// With 256 colors, two colors differ if they snap to different colors of the
// palette. In true color, they differ if they are still different after
// rounding to 8 bits per channel. A shade just off black can fail that.
func (d *deriver) apart(c, from, toward rgb) rgb {
	key := func(c rgb) color.Color { return c.color() }
	if d.depth == Depth256 {
		key = func(c rgb) color.Color { return index256(c) }
	}
	taken := key(from)
	if key(c) != taken {
		return c
	}
	for i := 1; i <= 50; i++ {
		if out := c.mix(toward, float64(i)/50); key(out) != taken {
			return out
		}
	}
	return c
}

// atLeast returns how far to mix c toward the page's text, as a share of the
// way there. It is t, or more if t would move c by less than least in OKLab.
// A mix in OKLab by some share moves c by that share of the distance.
func (d *deriver) atLeast(c rgb, t, least float64) float64 {
	if dist := c.distance(d.fg); dist > 0 {
		return min(1, max(t, least/dist))
	}
	return t
}

// shade returns base mixed t of the way to toward, kept different from base.
func (d *deriver) shade(base, toward rgb, t float64) rgb {
	return d.apart(base.mix(toward, t), base, toward)
}

// step moves c toward the page's text. amt is a share of the distance
// between the page's background and its text, so a step is as large on a
// tone as on the page. If c is too close to the text for a step to fit, it
// moves toward the background instead. step also returns the color that it
// moved toward.
func (d *deriver) step(c rgb, amt float64) (out, toward rgb) {
	toward = d.fg
	room := d.byDark(0.18, 0.14) * d.span
	if dist := c.distance(d.fg); dist < room && c.distance(d.bg) > dist {
		toward = d.bg
	}
	t := 0.0
	if dist := c.distance(toward); dist > 0 {
		t = min(1, amt*d.span/dist)
	}
	out = c.mix(toward, t)
	if out.distance(c) < minStep && toward != d.bg {
		out = c.mix(d.bg, t)
		toward = d.bg
	}
	return d.apart(out, c, toward), toward
}

// hover returns c as hovered, which is one step toward the text.
func (d *deriver) hover(c rgb) rgb {
	out, _ := d.step(c, d.byDark(0.1, 0.08))
	return out
}

// active returns c as pressed. It is a larger step than hover, in the same
// direction, and is kept different from it.
func (d *deriver) active(c rgb) rgb {
	out, toward := d.step(c, d.byDark(0.18, 0.14))
	return d.apart(out, d.hover(c), toward)
}

// textOn returns text that is readable on fill, with a contrast of at
// least floor.
func (d *deriver) textOn(fill rgb, floor float64) rgb { return d.bestText(fill).guard(fill, floor) }

// bestText returns the page's text color or its background color, whichever
// has more contrast with fill.
func (d *deriver) bestText(fill rgb) rgb {
	if d.bg.contrast(fill) > d.fg.contrast(fill) {
		return d.bg
	}
	return d.fg
}

// selected returns g tinted toward the primary tone, for a selected row. The
// tint is as strong as it can be while text stays readable on it.
func (d *deriver) selected(g rgb) rgb {
	accent, text := d.tones[Primary].c, d.bestText(g)
	floor := min(minText, text.contrast(g))
	amt := d.byDark(0.27, 0.2)
	sel := g.mix(accent, amt)
	for ; amt > 0 && text.contrast(sel) < floor; amt -= 0.02 {
		sel = g.mix(accent, max(amt, 0))
	}
	if sel.distance(g) < minStep {
		return d.active(g)
	}
	return d.apart(sel, g, accent)
}

// sunken returns the color of an inset in g. On a dark ground, the inset is
// darker, toward black. If the ground is too close to black for that to
// show, the inset is lighter instead, toward the text and past the color of
// a hovered row.
//
// On a light ground, the inset is mixed toward the page's background or its
// text, whichever is darker.
func (d *deriver) sunken(g rgb) rgb {
	if d.c.Flat {
		return g
	}
	if !g.dark() {
		darker := d.fg
		if d.bg.luminance() < darker.luminance() {
			darker = d.bg
		}
		in := g.mix(darker, 0.07)
		for amt := 0.08; amt < 0.3 && in.contrast(g) < minInset; amt += 0.01 {
			in = g.mix(darker, amt)
		}
		return d.apart(in, g, darker)
	}
	if in := g.mix(black, 0.32); in.contrast(g) >= minInset {
		return d.apart(in, g, black)
	}
	hover := d.hover(g)
	in := hover
	for amt := 0.1; amt < 0.4 && in.contrast(hover) < minInset; amt += 0.01 {
		in = g.mix(d.fg, amt)
	}
	return d.apart(in, g, d.fg)
}

// control returns the color of a neutral button on g. It stands out clearly
// from g, while its text stays readable.
func (d *deriver) control(g rgb) rgb {
	c, least := g.readable(d.fg, d.fg, d.byDark(0.22, 0.17), minText), g.mix(d.fg, 0.08)
	if c.contrast(g) < least.contrast(g) {
		c = least
	}
	return d.apart(c, g, d.fg)
}

func (d *deriver) palette() Palette {
	bg, fg := d.bg, d.fg
	surface, raised, overlay := bg, bg, bg
	if !d.c.Flat {
		surface = d.shade(bg, fg, d.atLeast(bg, d.byDark(0.05, 0.04), minSurfaceStep))
		// Raised is also kept different from the surface, because a dialog
		// can be drawn on a panel.
		up := bg.distance(surface) + minRaisedStep
		raised = d.apart(d.shade(bg, fg, d.atLeast(bg, d.byDark(0.095, 0.065), up)), surface, fg)
		over := d.atLeast(raised, d.byDark(0.095, 0.065), minOverlayStep)
		overlay = d.apart(raised.readable(fg, fg, over, minColor), raised, fg)
	}
	p := Palette{
		Depth:       d.depth,
		Dark:        d.dark,
		Page:        bg.color(),
		Background:  d.ground(bg),
		Surface:     d.ground(surface),
		Raised:      d.ground(raised),
		Overlay:     d.ground(overlay),
		Inset:       d.ground(d.sunken(bg)),
		SelectedRow: d.selectedRow(),
	}
	if !d.c.Paint {
		// The page keeps the terminal's own background and text color.
		p.Background.Fill, p.Background.Text = Swatch{}, Swatch{}
		// A layer with the same color as the background, as with flat
		// surfaces, uses the terminal's own background too. It then counts
		// as unshaded.
		//
		// The layer's inset is left unset in the same way, but only on such
		// a layer. On any other, an unset inset would show the layer's
		// own fill.
		for _, l := range Layers() {
			g := p.On(l)
			if g.Fill.Color != nil && !same(g.Fill.Color, bg.color()) {
				continue
			}
			g.Fill = Swatch{}
			if same(g.Inset.Color, bg.color()) {
				g.Inset = Swatch{}
			}
		}
	}
	p.snap(p.inks())
	return p
}

// selectedRow returns every color that is drawn on the page's selected row.
func (d *deriver) selectedRow() Ground {
	g := d.ground(d.selected(d.bg))
	// Something selected on the selected row, such as a chosen tab in it,
	// takes the row's pressed shade, which is one step off the row.
	// bubbletint's roles have no such shade, because a selected row can't be
	// selected again there.
	g.Selected = g.Active
	return g
}

// ground returns every color that is drawn on g.
func (d *deriver) ground(g rgb) Ground {
	text := d.bestText(g).guard(g, minFg)
	ctl := d.control(g)
	ctlHover, ctlActive := d.hover(ctl), d.active(ctl)
	inset := d.sunken(g)
	out := Ground{
		Fill:            Swatch{Color: g.color()},
		Hover:           Swatch{Color: d.hover(g).color()},
		Active:          Swatch{Color: d.active(g).color()},
		Selected:        Swatch{Color: d.selected(g).color()},
		SelectedHover:   Swatch{Color: d.hover(d.selected(g)).color()},
		Text:            Swatch{Color: text.color()},
		Muted:           Swatch{Color: text.mix(g, 0.36).guard(g, minText).color()},
		Subtle:          Swatch{Color: text.mix(g, 0.6).guard(g, minSubtle).color()},
		Line:            Swatch{Color: text.mix(g, 0.78).guard(g, minLine).color()},
		LineStrong:      Swatch{Color: text.mix(g, 0.5).color()},
		Control:         Swatch{Color: ctl.color()},
		ControlHover:    Swatch{Color: ctlHover.color()},
		ControlActive:   Swatch{Color: ctlActive.color()},
		OnControl:       Swatch{Color: d.textOn(ctl, minFg).color()},
		OnControlHover:  Swatch{Color: d.textOn(ctlHover, minFg).color()},
		OnControlActive: Swatch{Color: d.textOn(ctlActive, minFg).color()},
		Inset:           Swatch{Color: inset.color()},
		InsetFocus:      d.insetFocus(inset),
		OnInset:         Swatch{Color: d.textOn(inset, minFg).color()},
		OnInsetDanger:   d.dangerOn(inset),
	}
	for _, t := range Tones() {
		*out.Tone(t) = d.toneSet(t, g)
	}
	return out
}

// dangerOn returns the text of an invalid value in an input filled
// with inset.
func (d *deriver) dangerOn(inset rgb) Swatch {
	src := d.tones[Danger]
	if src.slot != nil {
		return Swatch{Color: src.slot}
	}
	return Swatch{Color: src.c.guard(inset, minColor).color()}
}

// insetFocus returns the fill for an input that has focus. inset is the fill
// of the same input without focus.
//
// It is inset's selected shade, moved back toward inset as far as needed. As
// the terminal draws it, the result must differ from inset. The input's text
// and the danger text of an invalid value must also stay as readable as on
// inset, or at least reach their minimum contrast.
//
// If no shade meets these conditions, it returns inset with bold text.
func (d *deriver) insetFocus(inset rgb) Swatch {
	// on returns c as the terminal draws it on under, either in the 256-color
	// palette or rounded to 8 bits per channel. final does so for a fill.
	on := func(c, under rgb, floor float64) rgb {
		if d.depth == Depth256 {
			return rgbOf(index256On(c, under, floor))
		}
		return rgbOf(c.color())
	}
	final := func(c rgb) rgb { return on(c, black, 0) }
	well := final(inset)
	type onWell struct {
		c     rgb
		floor float64
	}
	text := on(d.textOn(inset, minFg), well, minFg)
	inks := []onWell{{text, min(minFg, text.contrast(well))}}
	if src := d.tones[Danger]; src.slot == nil {
		danger := on(src.c.guard(inset, minColor), well, minColor)
		inks = append(inks, onWell{danger, min(minColor, danger.contrast(well))})
	}
	sel := d.selected(inset)
	for k := 10; k > 0; k-- {
		focus := inset.mix(sel, float64(k)/10)
		drawn := final(focus)
		if same(drawn.color(), well.color()) {
			continue
		}
		reads := true
		for _, in := range inks {
			reads = reads && in.c.contrast(drawn) >= in.floor-1e-9
		}
		if reads {
			return Swatch{Color: focus.color()}
		}
	}
	return Swatch{Color: inset.color(), Attr: Bold}
}

// toneSet returns the colors of tone t when drawn on g.
func (d *deriver) toneSet(t Tone, g rgb) ToneSet {
	src := d.tones[t]
	amt := d.byDark(0.17, 0.14)
	if t == Neutral || t == Primary || t == Secondary {
		amt = d.byDark(0.2, 0.16)
	}
	soft := d.shade(g, src.c, amt)
	ts := ToneSet{
		Soft:       Swatch{Color: soft.color()},
		SoftHover:  Swatch{Color: d.hover(soft).color()},
		SoftActive: Swatch{Color: d.active(soft).color()},
	}
	if src.slot != nil {
		// The color is the terminal's own, so it can't be shaded and its
		// contrast can't be checked. The fill is the slot in reverse video,
		// so the fill's text is the terminal's background color. The fill's
		// states are shown as with 16 colors.
		ts.Text = Swatch{Color: src.slot}
		// When hovered or pressed, the fill takes the slot's
		// other brightness.
		ts.OnFill = Swatch{Color: src.slot, Attr: Reverse}
		ts.OnFillHover, ts.OnFillActive = reversedStates(src.other)
		ts.OnSoft = Swatch{Color: src.slot, Attr: Bold}
		return ts
	}
	ts.Text = Swatch{Color: src.c.guard(g, minColor).color()}
	ts.Fill, ts.FillHover, ts.FillActive = src.fill[0], src.fill[1], src.fill[2]
	ts.OnFill, ts.OnFillHover, ts.OnFillActive = src.on[0], src.on[1], src.on[2]
	ts.OnSoft = Swatch{Color: src.c.guard(soft, minColor).color()}
	return ts
}

// reversedStates returns the text swatches of a fill in reverse video when
// it is hovered and pressed. other is the fill's color in its other
// brightness. The pressed fill is underlined as well, which [Scope.Tone]
// draws as italic because the fill is reversed.
func reversedStates(other color.Color) (hover, active Swatch) {
	return Swatch{Color: other, Attr: Reverse}, Swatch{Color: other, Attr: Reverse | Underline}
}
