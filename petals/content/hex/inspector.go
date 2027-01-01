// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"encoding/binary"
	"math"
	"strconv"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Inspector shows what the bytes at the cursor are as numbers of several sizes, and as a
// character. With a selection, they're those at its start. A click on a value copies it, and
// one on the order of the bytes switches that.
//
// Get it from [View.Inspector]. It's as tall as its rows.
type Inspector struct {
	v      *View
	list   *kv.Model
	fields []Field
	shared bool // the list uses the model's focus
}

// Field is a row of an [Inspector].
type Field struct {
	Label string
	// Size is how many bytes the value needs. If there aren't as many, it isn't shown.
	Size int
	// Read returns the value at the start of b, which is the data from there to its end.
	// If it's empty, there's none.
	Read func(b []byte, order binary.ByteOrder) string
}

// DefaultFields returns the rows that an inspector has by default: integers of 1 to 8 bytes
// with and without a sign, floating-point numbers, the character in UTF-8, and the bits.
func DefaultFields() []Field {
	u := func(n uint64) string { return strconv.FormatUint(n, 10) }
	i := func(n int64) string { return strconv.FormatInt(n, 10) }
	return []Field{
		{"u8", 1, func(b []byte, _ binary.ByteOrder) string { return u(uint64(b[0])) }},
		{"i8", 1, func(b []byte, _ binary.ByteOrder) string { return i(int64(int8(b[0]))) }}, //nolint:gosec // its bits are read as signed
		{"u16", 2, func(b []byte, o binary.ByteOrder) string { return u(uint64(o.Uint16(b))) }},
		{"i16", 2, func(b []byte, o binary.ByteOrder) string { return i(int64(int16(o.Uint16(b)))) }}, //nolint:gosec // as above
		{"u32", 4, func(b []byte, o binary.ByteOrder) string { return u(uint64(o.Uint32(b))) }},
		{"i32", 4, func(b []byte, o binary.ByteOrder) string { return i(int64(int32(o.Uint32(b)))) }}, //nolint:gosec // as above
		{"u64", 8, func(b []byte, o binary.ByteOrder) string { return u(o.Uint64(b)) }},
		{"i64", 8, func(b []byte, o binary.ByteOrder) string { return i(int64(o.Uint64(b))) }}, //nolint:gosec // as above
		{"f32", 4, func(b []byte, o binary.ByteOrder) string {
			return strconv.FormatFloat(float64(math.Float32frombits(o.Uint32(b))), 'g', -1, 32)
		}},
		{"f64", 8, func(b []byte, o binary.ByteOrder) string {
			return strconv.FormatFloat(math.Float64frombits(o.Uint64(b)), 'g', -1, 64)
		}},
		{"char", 1, func(b []byte, _ binary.ByteOrder) string {
			if r, n := utf8.DecodeRune(b); r != utf8.RuneError || n > 1 {
				return strconv.QuoteRune(r)
			}
			return ""
		}},
		{"bits", 1, func(b []byte, _ binary.ByteOrder) string {
			s := strconv.FormatUint(uint64(b[0])|1<<8, 2)[1:] // with the zeros before it
			return s[:4] + " " + s[4:]
		}},
	}
}

func newInspector(v *View) *Inspector {
	i := &Inspector{v: v, fields: DefaultFields()}
	i.list = kv.New().OnCopy(func(_, value string) tea.Cmd {
		if !i.shared {
			i.list.Blur() // the click focused it, but the keys are the view's
		}
		return v.onCopy(value)
	})
	i.list.Blur()
	return i
}

// ID returns the ID of the list of values.
func (i *Inspector) ID() bloom.ID { return i.list.ID() }

// Fields sets the rows, in place of those of [DefaultFields].
func (i *Inspector) Fields(fs ...Field) *Inspector {
	i.fields = fs
	return i
}

// FocusFrom has the values take the focus too, from f, the model's focus, so that they can
// be copied with keys. Without it, only clicks copy them.
func (i *Inspector) FocusFrom(f *bloom.Focus) *Inspector {
	i.shared = f != nil
	i.list.FocusFrom(f)
	return i
}

// fill makes the rows.
func (i *Inspector) fill() {
	v := i.v
	at := v.at
	if from, _, ok := v.Selection(); ok {
		at = from
	}
	var order binary.ByteOrder = binary.LittleEndian
	if v.big {
		order = binary.BigEndian
	}
	items := make([]kv.Item, 0, len(i.fields)+2)
	rest := v.data[min(at, len(v.data)):]
	if len(rest) > 0 {
		items = append(items, kv.Item{Key: "hex.offset", Label: "offset", Value: v.address(at)})
	}
	for n, f := range i.fields {
		it := kv.Item{Key: "hex." + strconv.Itoa(n), Label: f.Label}
		if len(rest) >= f.Size {
			it.Value = f.Read(rest, order)
		}
		items = append(items, it)
	}
	if r, ok := v.RangeAt(at); ok && r.Label != "" {
		items = append(items, kv.Item{Key: "hex.range", Label: "in", Value: safe.Line(r.Label), Tone: r.Tone})
	}
	i.list.SetItems(items...)
}

// Layout implements [bloom.Child].
//
// It doesn't change the inspector, apart from the values it read. The handlers it makes do,
// when they run.
func (i *Inspector) Layout(ctx bloom.Context) bloom.Child {
	i.fill()
	v := i.v
	st := v.styles.Ref(ctx)
	order := "little endian"
	if v.big {
		order = "big endian"
	}
	button := bloom.Box(lipgloss.NewStyle(), bloom.Text(order).Style(st.Order).HoverStyle(st.OrderHover).NoWrap()).
		ID(v.id.Sub("order")).Tooltip("Order of the bytes").
		On(on.Click(func() tea.Cmd { v.big = !v.big; return nil }))
	return bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text("Inspector").Style(st.Heading).Truncate()),
			bloom.Auto(button),
		).Gap(1)),
		bloom.Auto(i.list),
	)
}
