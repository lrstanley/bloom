// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr

import (
	"fmt"
	"image/color"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Look is what the modules of a [Code] are drawn with.
type Look uint8

const (
	// Half draws two rows of modules on each line, with half blocks. It's the
	// smallest.
	Half Look = iota
	// Full draws each module as two whole cells. It takes four times the room, and
	// its modules are the same size as each other in any font, also in one whose
	// half blocks aren't quite half. Where there's no room for it, the code is
	// drawn as [Half].
	Full
)

var lookNames = [...]string{"half", "full"}

// String returns the look's name, such as "half".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Half, Full} }

// The quiet zone around a code, in modules.
const (
	quiet      = 4 // what the standard asks for
	quietLeast = 2 // what phones still scan
)

// Code shows text as a QR code. Make one with [New].
//
//	█▀▀▀▀▀█ ▄▀ ▄▀ █▀▀▀▀▀█
//	█ ███ █ ▄▀▄ ▀ █ ███ █
//	█ ▀▀▀ █ ▀ ▄▄█ █ ▀▀▀ █
type Code struct {
	id       bloom.ID
	text     string
	level    Level
	look     Look
	inverted bool
	styles   styled.Styles[Styles]

	matrix *Matrix // nil with an err
	err    error
}

// New returns a QR code of text, at level [L].
func New(text string) *Code {
	c := &Code{id: bloom.NewID("qr"), text: text, styles: styled.New(DefaultStyles)}
	return c.encode()
}

func (c *Code) encode() *Code {
	c.matrix, c.err = Encode(c.text, c.level)
	return c
}

// ID returns the ID of the code's node in the frame.
func (c *Code) ID() bloom.ID { return c.id }

// SetID replaces the ID that [New] made.
func (c *Code) SetID(id bloom.ID) *Code { c.id = id; return c }

// Text returns the text that the code holds.
func (c *Code) Text() string { return c.text }

// SetText changes the text that the code holds.
func (c *Code) SetText(text string) *Code {
	if text == c.text {
		return c
	}
	c.text = text
	return c.encode()
}

// Level sets how much of the code can be unreadable. The default is [L].
func (c *Code) Level(l Level) *Code {
	if l == c.level {
		return c
	}
	c.level = l
	return c.encode()
}

// Look sets what the code is drawn with. The default is [Half].
func (c *Code) Look(l Look) *Code { c.look = l; return c }

// Inverted sets whether to draw the code light on dark. Not every scanner reads
// that.
func (c *Code) Inverted(on bool) *Code { c.inverted = on; return c }

// Matrix returns the modules of the code, or nil if the text is too long for one.
func (c *Code) Matrix() *Matrix { return c.matrix }

// Err returns [ErrTooLong] if the text is too long for a QR code at its level, or
// nil. The code then says so in its place.
func (c *Code) Err() error { return c.err }

// Styles sets how the code looks, whatever the theme.
func (c *Code) Styles(s Styles) *Code { c.styles.Set(s); return c }

// StylesFunc sets fn to return the styles for the theme and layer the code is drawn
// on (see [bloom.Context.Theme]).
func (c *Code) StylesFunc(fn func(sc style.Scope) Styles) *Code { c.styles.Func(fn); return c }

// Measure implements [bloom.Measurer]. It returns the size of the code in avail, or
// of the message in its place if it doesn't fit.
func (c *Code) Measure(avail bloom.Size) bloom.Size {
	if g, ok := c.fit(avail); ok {
		return g.size()
	}
	return bloom.Measure(avail.W, avail.H, c.message(avail, c.styles.Get()))
}

// Layout implements [bloom.Child].
func (c *Code) Layout(ctx bloom.Context) bloom.Child {
	st := c.styles.In(ctx)
	g, ok := c.fit(ctx.Size())
	if !ok {
		return bloom.Centered(c.message(ctx.Size(), st)).ID(c.id)
	}
	dark, light := st.Code.GetForeground(), st.Code.GetBackground()
	if style.HasColor(dark) && style.HasColor(light) && ctx.ImageSupport().Depth != style.DepthNone {
		g.ink, g.ground = dark, light
		if c.inverted {
			g.ink, g.ground = light, dark
		}
	} else {
		// What's behind the code is either its dark modules or its light ones.
		g.lightInk = ctx.Theme().Theme().Dark() != c.inverted
		if style.HasColor(dark) {
			g.ink = dark
		}
	}
	return bloom.Centered(bloom.Drawable(g).ID(c.id))
}

// fit returns the code as it's drawn in a room, or false if it doesn't fit.
func (c *Code) fit(room bloom.Size) (g grid, ok bool) {
	if c.matrix == nil {
		return grid{}, false
	}
	for _, full := range [...]bool{c.look == Full, false} {
		side := min(room.W, 2*room.H) // how many modules there's room for
		if full {
			side = min(room.W/2, room.H)
		}
		if q := min((side-c.matrix.size)/2, quiet); q >= quietLeast {
			return grid{m: c.matrix, quiet: q, full: full}, true
		}
	}
	return grid{}, false
}

// message returns what shows in place of a code that can't.
func (c *Code) message(room bloom.Size, st Styles) bloom.Child {
	line := func(look lipgloss.Style, long, short string) bloom.Child {
		if lipgloss.Width(long) > room.W {
			long = short
		}
		return bloom.Centered(bloom.Text(long).Style(look).Truncate())
	}
	if c.err != nil {
		return line(st.Error, "Too long for a QR code", "Too long")
	}
	need := grid{m: c.matrix, quiet: quietLeast}.size()
	size := fmt.Sprintf("%d×%d", need.W, need.H)
	return bloom.Column(
		line(st.Message, "Too small for the QR code", "Too small"),
		line(st.Message, "It needs "+size, size),
	)
}

// grid draws a matrix with its quiet zone.
type grid struct {
	m     *Matrix
	quiet int
	full  bool // each module is two cells, rather than half of one

	// ink is the color of the blocks, or nil for that of text. ground is the color
	// around them, or nil for what's behind the code. The blocks are the dark
	// modules, or the light ones if lightInk is set.
	ink, ground color.Color
	lightInk    bool
}

// size returns how many cells the grid takes. The number of modules on a side is
// odd, so with half blocks, the quiet zone is one larger at the bottom.
func (g grid) size() bloom.Size {
	n := g.m.size + 2*g.quiet
	if g.full {
		return bloom.Size{W: 2 * n, H: n}
	}
	return bloom.Size{W: n, H: (n + 1) / 2}
}

// Measure implements [bloom.Measurer].
func (g grid) Measure(bloom.Size) bloom.Size { return g.size() }

// Draw implements [uv.Drawable].
func (g grid) Draw(scr uv.Screen, area uv.Rectangle) {
	var cell uv.Cell // one for all, because it escapes
	for y := range area.Dy() {
		for x := range area.Dx() {
			var top, bottom bool
			if g.full {
				top = g.m.Dark(x/2-g.quiet, y-g.quiet)
				bottom = top
			} else {
				top = g.m.Dark(x-g.quiet, 2*y-g.quiet)
				bottom = g.m.Dark(x-g.quiet, 2*y+1-g.quiet)
			}
			top, bottom = top != g.lightInk, bottom != g.lightInk
			cell = uv.Cell{Content: glyph(top, bottom), Width: 1}
			cell.Style.Fg, cell.Style.Bg = g.ink, g.ground
			if top && bottom && g.ink != nil {
				cell.Style.Bg = g.ink // some terminals leave gaps between blocks
			}
			scr.SetCell(area.Min.X+x, area.Min.Y+y, &cell)
		}
	}
}

// glyph returns the block that fills the halves of a cell that are inked.
func glyph(top, bottom bool) string {
	switch {
	case top && bottom:
		return "█"
	case top:
		return "▀"
	case bottom:
		return "▄"
	}
	return " "
}
